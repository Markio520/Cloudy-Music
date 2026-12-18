//go:build !android

package privatecloud

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const controlFileName = "control.json"

type controlDescriptor struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

// LocalStatus summarizes a running server's status returned over the local control channel.
type LocalStatus struct {
	Library string `json:"library"`
	Devices int    `json:"devices"`
	Backups int    `json:"backups"`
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
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   60 * time.Second,
		IdleTimeout:    15 * time.Second,
		MaxHeaderBytes: 4096,
	}
	go lc.httpSrv.Serve(ln)
	return lc, nil
}

func (lc *localControl) Close() {
	if lc == nil {
		return
	}
	if lc.httpSrv != nil {
		_ = lc.httpSrv.Close()
	}
	// Only remove control.json if it still belongs to this process & token.
	if raw, err := os.ReadFile(lc.path); err == nil {
		var desc controlDescriptor
		if json.Unmarshal(raw, &desc) == nil && desc.PID == lc.pid && desc.Token == lc.token {
			_ = os.Remove(lc.path)
		}
	}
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
	case "/control/backup":
		var req struct {
			Keep int `json:"keep"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		path, err := lc.srv.BackupWithRetention(req.Keep)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"path": path})
	case "/control/status":
		devs, err := lc.srv.Devices()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		backups, _ := ListBackups(lc.srv.dir)
		_ = json.NewEncoder(w).Encode(LocalStatus{
			Library: lc.srv.Library,
			Devices: len(devs),
			Backups: len(backups),
		})
	case "/control/devices":
		ids, err := lc.srv.Devices()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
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
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	case "/control/shutdown":
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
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
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+desc.Addr+endpoint, bytes.NewReader(payload))
	if err != nil {
		return false, nil
	}
	req.Header.Set("X-Cloudy-Control-Token", desc.Token)
	req.Header.Set("Content-Type", "application/json")
	hc := &http.Client{
		Transport: &http.Transport{Proxy: nil},
		Timeout:   45 * time.Second,
	}
	res, err := hc.Do(req)
	if err != nil {
		// Server is not listening on the stale control descriptor; allow offline fallback.
		return false, nil
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return true, err
	}
	if res.StatusCode != http.StatusOK {
		var errBody struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &errBody) == nil && errBody.Error != "" {
			return true, errors.New(errBody.Error)
		}
		return true, fmt.Errorf("本机管理通道返回状态 %d", res.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return true, err
		}
	}
	return true, nil
}

// CallLocalBackup asks a running cloudyd instance for dir to perform an in-process backup.
// Returns (path, true, err) if handled by a running server, or ("", false, nil) if offline.
func CallLocalBackup(dir string, keep int) (string, bool, error) {
	var reply struct {
		Path string `json:"path"`
	}
	ok, err := callLocalControl(dir, "/control/backup", map[string]int{"keep": keep}, &reply)
	return reply.Path, ok, err
}

// CallLocalStatus queries a running cloudyd instance for dir over the local control channel.
func CallLocalStatus(dir string) (LocalStatus, bool, error) {
	var reply LocalStatus
	ok, err := callLocalControl(dir, "/control/status", nil, &reply)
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

// CallLocalShutdown requests a running cloudyd instance to exit gracefully.
func CallLocalShutdown(dir string) (bool, error) {
	return callLocalControl(dir, "/control/shutdown", nil, nil)
}
