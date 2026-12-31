//go:build !android

package privatecloud

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const controlFileName = "control.json"
const backupTimeout = 5 * time.Minute

type controlDescriptor struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

// LocalStatus summarizes a running server's status returned over the local control channel.
type LocalStatus struct {
	Revision   int64  `json:"revision"`
	Changes    int    `json:"changes"`
	AdminAddr  string `json:"admin_addr,omitempty"`
	Library    string `json:"library"`
	Devices    int    `json:"devices"`
	Backups    int    `json:"backups"`
	Version    string `json:"version,omitempty"`
	LastSyncAt string `json:"last_sync_at,omitempty"`
	// The automatic backup this process runs with; empty from older servers.
	// The address LAN devices use; empty when off or without a usable adapter.
	LANAddr        string `json:"lan_addr,omitempty"`
	BackupInterval string `json:"backup_interval,omitempty"`
	BackupKeep     int    `json:"backup_keep,omitempty"`
}

type localControl struct {
	srv     *Server
	token   string
	path    string
	httpSrv *http.Server
	pid     int
}

func startLocalControl(srv *Server) (*localControl, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	token := ID()
	pid := os.Getpid()
	ctrlPath := filepath.Join(srv.dir, controlFileName)
	desc := controlDescriptor{
		Addr:  ln.Addr().String(),
		Token: token,
		PID:   pid,
	}
	raw, err := json.Marshal(desc)
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	tmpPath := fmt.Sprintf("%s.%d.tmp", ctrlPath, pid)
	if err := os.WriteFile(tmpPath, raw, 0600); err != nil {
		_ = ln.Close()
		return nil, err
	}
	if err := os.Rename(tmpPath, ctrlPath); err != nil {
		_ = os.Remove(tmpPath)
		_ = ln.Close()
		return nil, err
	}

	lc := &localControl{
		srv:   srv,
		token: token,
		path:  ctrlPath,
		pid:   pid,
	}
	lc.httpSrv = &http.Server{
		Handler:        lc,
		ErrorLog:       log.New(io.Discard, "", 0),
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   60 * time.Second,
		IdleTimeout:    15 * time.Second,
		MaxHeaderBytes: 4096,
	}
	go lc.httpSrv.Serve(ln)
	return lc, nil
}

func (lc *localControl) Shutdown() {
	if lc == nil {
		return
	}
	if lc.httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := lc.httpSrv.Shutdown(ctx); err != nil {
			_ = lc.httpSrv.Close()
		}
		cancel()
	}
}

func (lc *localControl) RemoveFile() {
	if lc == nil {
		return
	}
	// Only remove control.json if it still belongs to this process & token.
	if raw, err := os.ReadFile(lc.path); err == nil {
		var desc controlDescriptor
		if json.Unmarshal(raw, &desc) == nil && desc.PID == lc.pid && desc.Token == lc.token {
			_ = os.Remove(lc.path)
		}
	}
}

func (lc *localControl) Close() {
	lc.Shutdown()
	lc.RemoveFile()
}

func (lc *localControl) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	tok := r.Header.Get("X-Cloudy-Control-Token")
	if len(tok) == 0 || subtle.ConstantTimeCompare([]byte(tok), []byte(lc.token)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/control/register-invite", "/control/device-names", "/control/users", "/control/create-user", "/control/delete-user", "/control/disable-user", "/control/user-devices", "/control/invite-user", "/control/storage", "/control/quota", "/control/backup-user",
		"/control/defaults", "/control/set-defaults", "/control/user-policy", "/control/user-device-details", "/control/invite-member", "/control/approvals", "/control/resolve-approval", "/control/reset-password":
		var req userRequest
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		var out any
		var err error
		switch r.URL.Path {
		case "/control/storage":
			var s SpaceUsage
			s.Used, s.Limit, err = lc.srv.UserStorage(req.ID)
			out = s
		case "/control/quota":
			if req.Quota == nil {
				w.WriteHeader(400)
				return
			}
			err = lc.srv.SetUserQuota(req.ID, *req.Quota)
		case "/control/backup-user":
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(backupTimeout))
			out, err = lc.srv.BackupUser(req.ID)
		case "/control/device-names":
			out, err = lc.srv.deviceNames()
		case "/control/users":
			out, err = lc.srv.Users()
		case "/control/create-user":
			out, err = lc.srv.CreateUser(req.Name)
		case "/control/delete-user":
			err = lc.srv.DeleteUser(req.ID, req.Name)
		case "/control/disable-user":
			err = lc.srv.SetUserDisabled(req.ID, req.Disabled)
		case "/control/user-devices":
			out, err = lc.srv.UserDevices(req.ID)
		case "/control/user-device-details":
			out, err = lc.srv.UserDeviceDetails(req.ID)
		case "/control/register-invite":
			out, err = lc.srv.InviteRegistration()
		case "/control/invite-member":
			if req.Invite == nil {
				out, err = lc.srv.InviteMember(MemberInviteOptions{})
			} else {
				out, err = lc.srv.InviteMember(*req.Invite)
			}
		case "/control/invite-user":
			out, err = lc.srv.InviteUser(req.ID)
		case "/control/defaults":
			out, err = lc.srv.ServerDefaults()
		case "/control/set-defaults":
			if req.Defaults == nil {
				w.WriteHeader(400)
				return
			}
			if req.DefaultsWas != nil {
				err = lc.srv.ChangeServerDefaults(*req.DefaultsWas, *req.Defaults, false)
			} else {
				err = lc.srv.SetServerDefaults(*req.Defaults)
			}
		case "/control/user-policy":
			if req.Policy == nil {
				w.WriteHeader(400)
				return
			}
			if req.PolicyWas != nil {
				err = lc.srv.ChangeUserPolicy(req.ID, *req.PolicyWas, *req.Policy, false)
			} else {
				err = lc.srv.SetUserPolicy(req.ID, *req.Policy)
			}
		case "/control/approvals":
			out, err = lc.srv.ListApprovals(req.Status)
		case "/control/resolve-approval":
			err = lc.srv.ResolveApproval(req.ID, req.Approve, "admin")
		case "/control/reset-password":
			out, err = lc.srv.IssuePasswordReset(req.ID)
		}
		if err != nil {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]string{"error": ErrorText(err)})
			return
		}
		json.NewEncoder(w).Encode(out)
	case "/control/reset-admin-2fa":
		if err := lc.srv.resetAdminTwoFactor(); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "无法重置二次验证"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	case "/control/unlock-admin":
		if err := lc.srv.unlockAdminLogin(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": ErrorText(err)})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	case "/control/backup":
		var req struct {
			Keep *int `json:"keep"`
		}
		keep := lc.srv.backupKeep // the running server's own setting
		err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		if req.Keep != nil {
			keep = *req.Keep
		}
		if keep < 0 || (err != nil && !errors.Is(err, io.EOF)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(backupTimeout))
		lc.srv.releaseMemNow()
		path, err := lc.srv.BackupWithRetention(keep)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": ErrorText(err)})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"path": path})
	case "/control/status":
		devs, err := lc.srv.Devices()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": ErrorText(err)})
			return
		}
		backups, _ := ListBackups(lc.srv.dir)
		var revision int64
		var changes int
		var lastSyncTS int64
		lc.srv.dbRW.RLock()
		err = lc.srv.db.QueryRow("SELECT COALESCE(MAX(seq),0),COUNT(*) FROM changes").Scan(&revision, &changes)
		if err == nil {
			lastSyncTS = lc.srv.lastSyncUnix.Load()
			if lastSyncTS == 0 {
				_ = lc.srv.db.QueryRow("SELECT COALESCE(MAX(ts),0) FROM (SELECT MAX(updated_at) AS ts FROM playlist_orders UNION ALL SELECT MAX(updated_at) AS ts FROM extras)").Scan(&lastSyncTS)
			}
		}
		lc.srv.dbRW.RUnlock()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		var lastSyncAt string
		if lastSyncTS > 0 {
			lastSyncAt = time.Unix(lastSyncTS, 0).UTC().Format(time.RFC3339)
		}
		_ = json.NewEncoder(w).Encode(LocalStatus{
			Revision:   revision,
			Changes:    changes,
			AdminAddr:  lc.srv.localAdminAddr,
			Library:    lc.srv.Library,
			Devices:    len(devs),
			Backups:    len(backups),
			Version:    ServerVersion,
			LastSyncAt: lastSyncAt,

			LANAddr:        lc.srv.LANAddress(),
			BackupInterval: lc.srv.backupEvery.String(),
			BackupKeep:     lc.srv.backupKeep,
		})
	case "/control/devices":
		ids, err := lc.srv.Devices()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": ErrorText(err)})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string][]string{"devices": ids})
	case "/control/revoke":
		var req struct {
			Hash string `json:"hash"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Hash == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := lc.srv.Revoke(req.Hash); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": ErrorText(err)})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	case "/control/rename-device":
		var req struct {
			Hash string `json:"hash"`
			Name string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := lc.srv.RenameDeviceBy("", req.Hash, req.Name, "local-control"); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": ErrorText(err)})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	case "/control/shutdown":
		// Shutdown immediately closes the listener and all open connections.
		// Finish the fixed-size reply before signaling the daemon.
		const ack = `{"ok":true}`
		w.Header().Set("Content-Length", strconv.Itoa(len(ack)))
		_, _ = io.WriteString(w, ack)
		_ = http.NewResponseController(w).Flush()
		lc.srv.requestShutdown()
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func readControlDescriptor(dir string) (controlDescriptor, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, controlFileName))
	if err != nil {
		return controlDescriptor{}, false
	}
	var desc controlDescriptor
	if json.Unmarshal(raw, &desc) != nil || desc.Addr == "" || desc.Token == "" {
		return controlDescriptor{}, false
	}
	host, _, err := net.SplitHostPort(desc.Addr)
	if err != nil || host != "127.0.0.1" {
		return controlDescriptor{}, false
	}
	return desc, true
}

func callLocalControl(dir, endpoint string, body, out any) (bool, error) {
	timeout := 45 * time.Second
	if endpoint == "/control/backup-user" || endpoint == "/control/backup" {
		timeout = backupTimeout
	}
	return callLocalControlWithin(dir, endpoint, timeout, body, out)
}

func callLocalControlWithin(dir, endpoint string, timeout time.Duration, body, out any) (bool, error) {
	desc, ok := readControlDescriptor(dir)
	if !ok {
		return false, nil
	}
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return true, err
		}
	}
	conn, err := net.DialTimeout("tcp", desc.Addr, 2*time.Second)
	if err != nil {
		// Server is not listening on the stale control descriptor; allow offline fallback.
		return false, nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	var reqBuf bytes.Buffer
	reqBuf.WriteString("POST ")
	reqBuf.WriteString(endpoint)
	reqBuf.WriteString(" HTTP/1.1\r\nHost: ")
	reqBuf.WriteString(desc.Addr)
	reqBuf.WriteString("\r\nConnection: close\r\nContent-Type: application/json\r\nX-Cloudy-Control-Token: ")
	reqBuf.WriteString(desc.Token)
	reqBuf.WriteString("\r\nContent-Length: ")
	reqBuf.WriteString(strconv.Itoa(len(payload)))
	reqBuf.WriteString("\r\n\r\n")
	reqBuf.Write(payload)
	if _, err := conn.Write(reqBuf.Bytes()); err != nil {
		return false, nil
	}

	br := bufio.NewReaderSize(conn, 4096)
	response, err := http.ReadResponse(br, nil)
	if err != nil {
		return true, err
	}
	defer response.Body.Close()
	statusCode := response.StatusCode
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return true, err
	}
	if statusCode != http.StatusOK {
		var errBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &errBody) == nil && errBody.Error != "" {
			return true, errors.New(errBody.Error)
		}
		return true, fmt.Errorf("本机管理通道返回状态 %d", statusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return true, err
		}
	}
	return true, nil
}

// CallLocalBackup asks a running cloudyd instance for dir to perform an in-process backup.
// A negative keep leaves the retention to the running server's own setting.
// Returns (path, true, err) if handled by a running server, or ("", false, nil) if offline.
func CallLocalBackup(dir string, keep int) (string, bool, error) {
	// Lightweight stack-buffered path without encoding/json or bufio to minimize
	// short-lived CLI process memory when overlapping with a busy server.
	rawDesc, err := os.ReadFile(filepath.Join(dir, controlFileName))
	if err != nil {
		return "", false, nil
	}
	addr := extractJSONString(string(rawDesc), `"addr":"`)
	token := extractJSONString(string(rawDesc), `"token":"`)
	if addr == "" || token == "" || !strings.HasPrefix(addr, "127.0.0.1:") {
		return "", false, nil
	}
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return "", false, nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(backupTimeout))

	body := "{}"
	if keep >= 0 {
		body = `{"keep":` + strconv.Itoa(keep) + `}`
	}
	req := "POST /control/backup HTTP/1.0\r\nHost: " + addr +
		"\r\nConnection: close\r\nContent-Type: application/json\r\nX-Cloudy-Control-Token: " + token +
		"\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
	if _, err := io.WriteString(conn, req); err != nil {
		return "", false, nil
	}
	var respBuf [8192]byte
	total := 0
	for total < len(respBuf) {
		n, rErr := conn.Read(respBuf[total:])
		total += n
		if rErr != nil {
			break
		}
	}
	if total == len(respBuf) {
		var extra [1]byte
		if n, _ := conn.Read(extra[:]); n > 0 {
			return "", true, errors.New("本机管理通道响应过大")
		}
	}
	resp := string(respBuf[:total])
	head, respBody, ok := strings.Cut(resp, "\r\n\r\n")
	if !ok {
		return "", true, errors.New("本机管理通道响应格式无效")
	}
	statusLine, _, _ := strings.Cut(head, "\r\n")
	fields := strings.SplitN(statusLine, " ", 3)
	if len(fields) < 2 || !strings.HasPrefix(fields[0], "HTTP/1.") || fields[1] != "200" {
		var errBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(respBody)), &errBody) == nil && errBody.Error != "" {
			return "", true, errors.New(errBody.Error)
		}
		if msg := unescapeJSONString(extractJSONString(respBody, `"error":"`)); msg != "" {
			return "", true, errors.New(msg)
		}
		return "", true, errors.New("本机管理通道备份失败")
	}
	// Unescape JSON string path (handles \\ and \u0026 on Windows).
	var reply struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(respBody)), &reply); err != nil {
		return "", true, err
	}
	return reply.Path, true, nil
}

func extractJSONString(s, prefix string) string {
	i := strings.Index(s, prefix)
	if i < 0 {
		return ""
	}
	rest := s[i+len(prefix):]
	var out strings.Builder
	escaped := false
	for idx := 0; idx < len(rest); idx++ {
		ch := rest[idx]
		if escaped {
			out.WriteByte('\\')
			out.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			return out.String()
		}
		out.WriteByte(ch)
	}
	return ""
}

func unescapeJSONString(s string) string {
	if s == "" {
		return ""
	}
	v, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		return ""
	}
	return v
}

// CallLocalStatus queries a running cloudyd instance for dir over the local control channel.
func CallLocalStatus(dir string) (LocalStatus, bool, error) {
	var reply LocalStatus
	ok, err := callLocalControl(dir, "/control/status", nil, &reply)
	return reply, ok, err
}

// CallLocalStatusWithin is CallLocalStatus with a limit of its own, for when
// another program may be listening on the port of a service that crashed.
func CallLocalStatusWithin(dir string, timeout time.Duration) (LocalStatus, bool, error) {
	var reply LocalStatus
	ok, err := callLocalControlWithin(dir, "/control/status", timeout, nil, &reply)
	return reply, ok, err
}

// CallLocalDevices queries authorized device hashes from a running cloudyd instance.
func CallLocalDevices(dir string) ([]string, bool, error) {
	var reply struct {
		Devices []string `json:"devices"`
	}
	ok, err := callLocalControl(dir, "/control/devices", nil, &reply)
	return reply.Devices, ok, err
}

// CallLocalRevoke revokes a device hash on a running cloudyd instance.
func CallLocalRevoke(dir, hash string) (bool, error) {
	return callLocalControl(dir, "/control/revoke", map[string]string{"hash": hash}, nil)
}

// LocalRenameDevice renames an authorized device on a running cloudyd instance.
func LocalRenameDevice(dir, hash, name string) (bool, error) {
	return callLocalControl(dir, "/control/rename-device", map[string]string{"hash": hash, "name": name}, nil)
}

// CallLocalShutdown requests a running cloudyd instance to exit gracefully.
func CallLocalShutdown(dir string) (bool, error) {
	return callLocalControl(dir, "/control/shutdown", nil, nil)
}

type userRequest struct {
	ID, Name string
	Disabled bool
	Quota    *int64
	Defaults *ServerDefaults      `json:"defaults,omitempty"`
	Policy   *UserPolicy          `json:"policy,omitempty"`
	Invite   *MemberInviteOptions `json:"invite,omitempty"`
	Status   string               `json:"status,omitempty"`
	Approve  bool                 `json:"approve,omitempty"`
	// What the editor saw. Without them the whole policy is written, as
	// older managers expect.
	DefaultsWas *ServerDefaults `json:"defaultsWas,omitempty"`
	PolicyWas   *UserPolicy     `json:"policyWas,omitempty"`
}

// SpaceUsage counts payload and operation ID bytes. A zero limit is unlimited.
type SpaceUsage struct{ Used, Limit int64 }

func LocalUserStorage(dir, id string) (out SpaceUsage, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/storage", userRequest{ID: id}, &out)
	return
}
func LocalSetUserQuota(dir, id string, quota int64) (bool, error) {
	return callLocalControl(dir, "/control/quota", userRequest{ID: id, Quota: &quota}, nil)
}
func LocalBackupUser(dir, id string) (out string, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/backup-user", userRequest{ID: id}, &out)
	return
}

func LocalUsers(dir string) (out []User, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/users", userRequest{}, &out)
	return
}
func LocalCreateUser(dir, name string) (out User, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/create-user", userRequest{Name: name}, &out)
	return
}
func LocalDeleteUser(dir, id, confirmation string) (bool, error) {
	return callLocalControl(dir, "/control/delete-user", userRequest{ID: id, Name: confirmation}, nil)
}

func LocalSetUserDisabled(dir, id string, disabled bool) (bool, error) {
	return callLocalControl(dir, "/control/disable-user", userRequest{ID: id, Disabled: disabled}, nil)
}
func LocalUserDevices(dir, id string) (out []string, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/user-devices", userRequest{ID: id}, &out)
	return
}
func LocalInviteUser(dir, id string) (out Pairing, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/invite-user", userRequest{ID: id}, &out)
	return
}

func LocalDeviceNames(dir string) (out map[string]string, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/device-names", userRequest{}, &out)
	return
}

func LocalServerDefaults(dir string) (out ServerDefaults, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/defaults", userRequest{}, &out)
	return
}

func LocalSetServerDefaults(dir string, d ServerDefaults) (bool, error) {
	return callLocalControl(dir, "/control/set-defaults", userRequest{Defaults: &d}, nil)
}

func LocalSetUserPolicy(dir, id string, p UserPolicy) (bool, error) {
	return callLocalControl(dir, "/control/user-policy", userRequest{ID: id, Policy: &p}, nil)
}

// LocalChangeServerDefaults writes only the fields that differ from was, and
// fails if one of those was changed elsewhere meanwhile.
func LocalChangeServerDefaults(dir string, was, d ServerDefaults) (bool, error) {
	return callLocalControl(dir, "/control/set-defaults", userRequest{Defaults: &d, DefaultsWas: &was}, nil)
}

// LocalChangeUserPolicy is LocalChangeServerDefaults for one member.
func LocalChangeUserPolicy(dir, id string, was, p UserPolicy) (bool, error) {
	return callLocalControl(dir, "/control/user-policy", userRequest{ID: id, Policy: &p, PolicyWas: &was}, nil)
}

func LocalUserDeviceDetails(dir, id string) (out []AccountDevice, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/user-device-details", userRequest{ID: id}, &out)
	return
}

func LocalInviteMember(dir string, opts MemberInviteOptions) (out Pairing, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/invite-member", userRequest{Invite: &opts}, &out)
	return
}

func LocalApprovals(dir, status string) (out []ApprovalRequest, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/approvals", userRequest{Status: status}, &out)
	return
}

func LocalResolveApproval(dir, id string, approve bool) (bool, error) {
	return callLocalControl(dir, "/control/resolve-approval", userRequest{ID: id, Approve: approve}, nil)
}

func LocalIssuePasswordReset(dir, userID string) (out PasswordReset, ok bool, err error) {
	ok, err = callLocalControl(dir, "/control/reset-password", userRequest{ID: userID}, &out)
	return
}
