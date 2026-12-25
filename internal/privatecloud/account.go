package privatecloud

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MinPasswordLength is the minimum rune length for personal family cloud account passwords.
const MinPasswordLength = 8

// New-device approval policy modes.
const (
	ApprovalAdmin  = "admin"  // 管理员审批
	ApprovalDevice = "device" // 已授权设备确认（新成员默认）
	ApprovalSelf   = "self"   // 成员自主管理
)

// Approval request kinds and lifecycle states.
const (
	ApprovalKindDeviceAuth    = "device_auth"
	ApprovalKindQuotaIncrease = "quota_increase"

	ApprovalStatusPending  = "pending"
	ApprovalStatusApproved = "approved"
	ApprovalStatusRejected = "rejected"
	ApprovalStatusExpired  = "expired"
	ApprovalStatusClaimed  = "claimed"
)

// Accounts create a new device grant on login, never an administrator session.
type accountRequest struct {
	Name       string
	Password   string
	DeviceName string
	Nickname   string `json:",omitempty"`
	Platform   string `json:",omitempty"`
}

type accountReply struct {
	Token   string
	Library string
}

type accountSelfRequest struct {
	Action          string `json:"action"`
	Nickname        string `json:"nickname,omitempty"`
	Username        string `json:"username,omitempty"`
	Password        string `json:"password,omitempty"`
	CurrentPassword string `json:"currentPassword,omitempty"`
	NewPassword     string `json:"newPassword,omitempty"`
	Hash            string `json:"hash,omitempty"`
	DeviceName      string `json:"deviceName,omitempty"`
	ApprovalID      string `json:"approvalId,omitempty"`
	RequestedLimit  int    `json:"requestedLimit,omitempty"`
	Reason          string `json:"reason,omitempty"`
}

type accountRecoveryRequest struct {
	Action         string `json:"action"`
	PollToken      string `json:"pollToken,omitempty"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	ResetCode      string `json:"resetCode,omitempty"`
	NewPassword    string `json:"newPassword,omitempty"`
	RequestedLimit int    `json:"requestedLimit,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

func isDeviceHash(s string) bool { _, err := hex.DecodeString(s); return len(s) == 64 && err == nil }

type AccountDevice struct {
	Hash, Name string
	Current    bool
	Platform   string `json:"platform,omitempty"`
	CreatedAt  int64  `json:"createdAt,omitempty"`
	LastSeenAt int64  `json:"lastSeenAt,omitempty"`
	Online     bool   `json:"online,omitempty"`
}

type accountDevicesRequest struct{ Action, Hash string }

// ServerDefaults defines the global defaults applied to newly joined members.
type ServerDefaults struct {
	PublicRegistration     bool   `json:"publicRegistration"` // always false
	DefaultDeviceLimit     int    `json:"defaultDeviceLimit"` // 0 = unlimited, default 2
	DefaultApprovalMode    string `json:"defaultApprovalMode"`
	DefaultAllowSelfRemove bool   `json:"defaultAllowSelfRemove"`
	DefaultAllowPassword   bool   `json:"defaultAllowPassword"`
}

// UserPolicy holds per-member device quota and approval settings.
type UserPolicy struct {
	DeviceLimit     int    `json:"deviceLimit"` // 0 = unlimited
	ApprovalMode    string `json:"approvalMode"`
	AllowSelfRemove bool   `json:"allowSelfRemove"`
	AllowPassword   bool   `json:"allowPassword"`
}

// MemberInviteOptions customizes an admin-issued new member invitation.
type MemberInviteOptions struct {
	Nickname      string `json:"nickname,omitempty"`
	DeviceLimit   *int   `json:"deviceLimit,omitempty"`
	AllowPassword *bool  `json:"allowPassword,omitempty"`
	ApprovalMode  string `json:"approvalMode,omitempty"`
}

// PasswordReset carries an admin-issued one-time password reset authorization.
type PasswordReset struct {
	UserID   string `json:"userId"`
	UserName string `json:"userName"`
	Code     string `json:"code"`
	Link     string `json:"link"`
	Expires  int64  `json:"expires"`
}

// ApprovalRequest describes a device authorization or device-quota increase request.
type ApprovalRequest struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Owner          string `json:"owner"`
	UserName       string `json:"userName"`
	Nickname       string `json:"nickname,omitempty"`
	Status         string `json:"status"`
	ApproverScope  string `json:"approverScope"`
	DeviceName     string `json:"deviceName,omitempty"`
	Platform       string `json:"platform,omitempty"`
	CurrentDevices int    `json:"currentDevices"`
	DeviceLimit    int    `json:"deviceLimit"`
	RequestedLimit int    `json:"requestedLimit,omitempty"`
	Reason         string `json:"reason,omitempty"`
	CreatedAt      int64  `json:"createdAt"`
	ExpiresAt      int64  `json:"expiresAt"`
	ResolvedAt     int64  `json:"resolvedAt,omitempty"`
	ResolvedBy     string `json:"resolvedBy,omitempty"`
}

// AccountInfo summarizes the signed-in member's account, device quota, policy and pending device confirmations.
type AccountInfo struct {
	UserID            string            `json:"userId"`
	Nickname          string            `json:"nickname"`
	Username          string            `json:"username,omitempty"`
	HasPassword       bool              `json:"hasPassword"`
	Admin             bool              `json:"admin"`
	JoinedAt          int64             `json:"joinedAt"`
	DeviceLimit       int               `json:"deviceLimit"`
	DeviceCount       int               `json:"deviceCount"`
	OnlineCount       int               `json:"onlineCount"`
	ApprovalMode      string            `json:"approvalMode"`
	AllowSelfRemove   bool              `json:"allowSelfRemove"`
	AllowPassword     bool              `json:"allowPassword"`
	CurrentDeviceHash string            `json:"currentDeviceHash"`
	CurrentDeviceName string            `json:"currentDeviceName"`
	PendingApprovals  []ApprovalRequest `json:"pendingApprovals,omitempty"`
}

// ApprovalPollResult is returned when polling a pending device authorization request.
type ApprovalPollResult struct {
	Status       string `json:"status"`
	ApprovalMode string `json:"approvalMode,omitempty"`
	Expires      int64  `json:"expires,omitempty"`
	Token        string `json:"token,omitempty"`
	Library      string `json:"library,omitempty"`
}

// PairResult extends Device with first-join onboarding flags while keeping pairing anti-takeover strict.
type PairResult struct {
	Device
	FirstJoin      bool   `json:"firstJoin,omitempty"`
	CanSetPassword bool   `json:"canSetPassword,omitempty"`
	HasPassword    bool   `json:"hasPassword,omitempty"`
	Nickname       string `json:"nickname,omitempty"`
	Username       string `json:"username,omitempty"`
}

var (
	ErrAccountDenied      = errors.New("用户名、密码或邀请无效，请核对后重试")
	ErrAccountBusy        = errors.New("尝试次数过多，请稍后再试")
	ErrAccountUnsupported = errors.New("此服务器暂不支持账号功能")
	ErrNameTaken          = errors.New("用户名已被使用，请换一个名称")
	ErrDeviceLimitReached = errors.New("已达到设备数量上限，请先移除旧设备或申请增加额度")
	ErrApprovalPending    = errors.New("新设备等待授权确认")
	ErrApprovalRejected   = errors.New("新设备授权申请已被拒绝")
	ErrSelfRemoveDisabled = errors.New("管理员未开启自行移除旧设备权限")
	ErrPasswordAlreadySet = errors.New("该账号已设置登录密码，请使用修改密码")
	ErrPasswordNotAllowed = errors.New("管理员未开启此账号的密码登录权限")
	ErrResetInvalid       = errors.New("密码重置码无效或已过期")
)

// DeviceLimitError carries structured counts when device authorization hits the member's limit.
type DeviceLimitError struct {
	Current int
	Limit   int
	User    string
}

func (e *DeviceLimitError) Error() string {
	if e.Limit > 0 {
		return fmt.Sprintf("已达到设备数量上限（%d / %d 台），请先移除旧设备或申请增加额度", e.Current, e.Limit)
	}
	return ErrDeviceLimitReached.Error()
}

func (e *DeviceLimitError) Unwrap() error { return ErrDeviceLimitReached }

// ErrServerBusy means that too many sign-ins are being checked right now. It is
// a kind of ErrAccountBusy, but nobody was locked out.
var ErrServerBusy error = serverBusyError{}

type serverBusyError struct{}

func (serverBusyError) Error() string { return "服务器正忙，请稍后重试" }
func (serverBusyError) Unwrap() error { return ErrAccountBusy }

// PairLockedError reports that six-digit codes are suspended after too many
// wrong entries. Invitation links and QR codes keep working.
type PairLockedError struct{ Seconds int }

func (e *PairLockedError) Error() string {
	return fmt.Sprintf("配对码输错次数过多，请改用邀请链接或二维码，或在 %d 分钟后重试", max(1, (e.Seconds+59)/60))
}

func (e *PairLockedError) Unwrap() error { return ErrUnauthorized }

// PendingApprovalError is returned when the server requires approval before issuing a device token.
type PendingApprovalError struct {
	ApprovalID   string
	ApprovalMode string // "admin" | "device"
	PollToken    string
	Expires      int64
	Current      int
	Limit        int
}

func (e *PendingApprovalError) Error() string {
	if e.ApprovalMode == ApprovalAdmin {
		return "已提交新设备授权申请，请等待管理员审批"
	}
	return "已发送登录请求，请在已授权的电脑或手机上确认"
}

func (e *PendingApprovalError) Unwrap() error { return ErrApprovalPending }

func validPassword(pw string) bool {
	return utf8.ValidString(pw) && utf8.RuneCountInString(pw) >= MinPasswordLength && len(pw) <= 256 && strings.TrimSpace(pw) != ""
}

func (r accountRequest) valid() bool {
	return strings.TrimSpace(r.Name) != "" && validDeviceName(r.Name) && strings.IndexFunc(r.Name, func(c rune) bool { return unicode.In(c, unicode.Bidi_Control) }) < 0 &&
		validDeviceName(r.DeviceName) && validPassword(r.Password) &&
		(r.Nickname == "" || (validDeviceName(r.Nickname) && strings.IndexFunc(r.Nickname, func(c rune) bool { return unicode.In(c, unicode.Bidi_Control) }) < 0)) &&
		(r.Platform == "" || validPlatform(r.Platform))
}

func RegistrationBase(link string) (string, error) {
	base, code, ok := strings.Cut(strings.TrimSpace(link), "#register-")
	if !ok || !validID(code) || !accountBase(base) {
		return "", errors.New("请使用管理员发送的新用户邀请链接")
	}
	return base, nil
}

// ResetBase parses an admin-issued one-time password reset link (#reset-<token>).
func ResetBase(link string) (base, token string, ok bool) {
	base, code, found := strings.Cut(strings.TrimSpace(link), "#reset-")
	if !found || !validID(code) || !accountBase(base) {
		return "", "", false
	}
	return base, code, true
}

func accountBase(base string) bool {
	u, e := url.Parse(base)
	return e == nil && validBase(base) && (u.Path == "" || Pinned(base)) && !u.ForceQuery
}

// Register accepts only a dedicated account invitation. Pairing links can
// never select the owner of an account or set an existing user's password.
func Register(ctx context.Context, link, name, password, deviceName string) (Device, error) {
	base, e := RegistrationBase(link)
	if e != nil {
		return Device{}, e
	}
	_, token, _ := strings.Cut(strings.TrimSpace(link), "#register-")
	return requestAccount(ctx, Device{Base: base, Token: token}, "register", name, password, deviceName, "", "")
}

func Login(ctx context.Context, base, name, password, deviceName string) (Device, error) {
	return LoginDetailed(ctx, base, name, password, deviceName, "")
}

// LoginDetailed authenticates with username and password and reports structured
// *DeviceLimitError or *PendingApprovalError when authorization is blocked or pending.
func LoginDetailed(ctx context.Context, base, name, password, deviceName, platform string) (Device, error) {
	return requestAccount(ctx, Device{Base: strings.TrimRight(strings.TrimSpace(base), "/")}, "login", name, password, deviceName, "", platform)
}

func (d Device) postRaw(ctx context.Context, path string, body any) (int, []byte, error) {
	allowUnauth := (path == "login" || path == "account-recovery") && d.Token == ""
	allowShortPair := path == "pair" && (shortCode(d.Token) || strings.HasPrefix(d.Token, "register-") && validID(strings.TrimPrefix(d.Token, "register-")))
	if !validBase(d.Base) {
		return 0, nil, ErrAddress
	}
	if !validID(d.Token) && !allowShortPair && !allowUnauth {
		return 0, nil, errors.New("无效的配对信息")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", d.Base+"/v1/"+path, bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	if d.Token != "" {
		req.Header.Set("Authorization", "Bearer "+d.Token)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, connectError(d.Base, err)
	}
	defer res.Body.Close()
	b, err := readReply(res.Body)
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, b, nil
}

func parseStructuredCloudError(status int, body []byte) error {
	if status == http.StatusAccepted {
		var p struct {
			Status       string `json:"status"`
			ApprovalID   string `json:"approvalId"`
			ApprovalMode string `json:"approvalMode"`
			PollToken    string `json:"pollToken"`
			Expires      int64  `json:"expires"`
			Current      int    `json:"current"`
			Limit        int    `json:"limit"`
		}
		if json.Unmarshal(body, &p) == nil && p.Status == "pending_approval" && validID(p.ApprovalID) && validID(p.PollToken) {
			return &PendingApprovalError{
				ApprovalID:   p.ApprovalID,
				ApprovalMode: p.ApprovalMode,
				PollToken:    p.PollToken,
				Expires:      p.Expires,
				Current:      p.Current,
				Limit:        p.Limit,
			}
		}
	}
	var e struct {
		Code    string `json:"code"`
		Error   string `json:"error"`
		Current int    `json:"current"`
		Limit   int    `json:"limit"`
		User    string `json:"user"`
		Seconds int    `json:"seconds"`
	}
	if json.Unmarshal(body, &e) == nil && e.Code != "" {
		switch e.Code {
		case "device_limit_reached":
			return &DeviceLimitError{Current: e.Current, Limit: e.Limit, User: e.User}
		case "self_remove_disabled":
			return ErrSelfRemoveDisabled
		case "password_already_set":
			return ErrPasswordAlreadySet
		case "password_not_allowed":
			return ErrPasswordNotAllowed
		case "reset_invalid":
			return ErrResetInvalid
		case "name_taken":
			return ErrNameTaken
		case "denied":
			return ErrAccountDenied
		case "busy":
			return ErrAccountBusy
		case "server_busy":
			return ErrServerBusy
		case "pair_locked":
			return &PairLockedError{Seconds: e.Seconds}
		}
		if e.Error != "" {
			return errors.New(e.Error)
		}
	}
	return nil
}

func requestAccount(ctx context.Context, d Device, path, name, password, deviceName, nickname, platform string) (Device, error) {
	req := accountRequest{
		Name:       strings.TrimSpace(name),
		Password:   password,
		DeviceName: strings.TrimSpace(deviceName),
		Nickname:   strings.TrimSpace(nickname),
		Platform:   strings.TrimSpace(platform),
	}
	if !validBase(d.Base) {
		return Device{}, ErrAddress
	}
	if !accountBase(d.Base) || !req.valid() {
		return Device{}, errors.New("请核对服务器根地址、用户名、设备名和至少 8 个字符的密码")
	}
	status, raw, err := d.postRaw(ctx, path, req)
	if err != nil {
		return Device{}, err
	}
	if status != http.StatusOK {
		if structured := parseStructuredCloudError(status, raw); structured != nil {
			return Device{}, structured
		}
		switch status {
		case http.StatusTooManyRequests:
			return Device{}, ErrAccountBusy
		case http.StatusNotFound:
			return Device{}, ErrAccountUnsupported
		case http.StatusConflict:
			return Device{}, ErrNameTaken
		case http.StatusUnauthorized, http.StatusForbidden:
			return Device{}, ErrAccountDenied
		}
		return Device{}, fmt.Errorf("私人云服务返回状态 %d", status)
	}
	var reply accountReply
	if err := json.Unmarshal(raw, &reply); err != nil || !validID(reply.Token) || !validID(reply.Library) {
		return Device{}, errors.New("账号响应无效")
	}
	return Device{Base: d.Base, Token: reply.Token, Library: reply.Library}, nil
}

func (d Device) accountDevices(ctx context.Context, action, hash string, reply any) error {
	status, raw, err := d.postRaw(ctx, "my-devices", accountDevicesRequest{action, hash})
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		// A denied operation (403) does not imply that this authorization
		// has been revoked. Only 401 proves that the login is no longer valid.
		if status == http.StatusUnauthorized {
			return fmt.Errorf("%w: 请重新配对或检查设备授权", ErrUnauthorized)
		}
		if structured := parseStructuredCloudError(status, raw); structured != nil {
			return structured
		}
		switch status {
		case http.StatusNotFound:
			return ErrAccountUnsupported
		case http.StatusForbidden:
			return ErrAccountDenied
		case http.StatusBadRequest:
			return fmt.Errorf("%w: 请检查本地记录", ErrInvalidChange)
		}
		return fmt.Errorf("私人云服务返回状态 %d", status)
	}
	if reply == nil {
		return nil
	}
	return json.Unmarshal(raw, reply)
}

func (d Device) MyDevices(ctx context.Context) ([]AccountDevice, error) {
	var list []AccountDevice
	if err := d.accountDevices(ctx, "list", "", &list); err != nil {
		return nil, err
	}
	for _, dev := range list {
		if !isDeviceHash(dev.Hash) || !validDeviceName(dev.Name) {
			return nil, errors.New("设备信息无效")
		}
	}
	return list, nil
}

func (d Device) InviteDevice(ctx context.Context) (Pairing, error) {
	var p Pairing
	if err := d.accountDevices(ctx, "invite", "", &p); err != nil {
		return Pairing{}, err
	}
	_, token, _ := strings.Cut(p.Link, "#")
	if !validID(token) || !shortCode(p.Code) {
		return Pairing{}, errors.New("配对响应无效")
	}
	// Only ever share the address that this client verified.
	p.Link = CurrentBase(d.Base) + "#" + token
	return p, nil
}

func (d Device) RemoveDevice(ctx context.Context, hash string) error {
	if !isDeviceHash(hash) {
		return errors.New("设备标识无效")
	}
	return d.accountDevices(ctx, "remove", hash, &struct{}{})
}

func (d Device) Logout(ctx context.Context) error {
	return d.accountDevices(ctx, "logout", "", &struct{}{})
}

func (d Device) callAccountSelf(ctx context.Context, req accountSelfRequest, out any) error {
	status, raw, err := d.postRaw(ctx, "account", req)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		if structured := parseStructuredCloudError(status, raw); structured != nil {
			return structured
		}
		switch status {
		case http.StatusNotFound:
			return ErrAccountUnsupported
		case http.StatusUnauthorized:
			return ErrUnauthorized
		case http.StatusForbidden:
			return ErrAccountDenied
		case http.StatusConflict:
			return ErrNameTaken
		case http.StatusTooManyRequests:
			return ErrAccountBusy
		case http.StatusBadRequest:
			return errors.New("请求参数无效，请核对输入")
		}
		return fmt.Errorf("私人云服务返回状态 %d", status)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (d Device) AccountInfo(ctx context.Context) (AccountInfo, error) {
	var out AccountInfo
	err := d.callAccountSelf(ctx, accountSelfRequest{Action: "info"}, &out)
	return out, err
}

func (d Device) UpdateNickname(ctx context.Context, nickname string) error {
	return d.callAccountSelf(ctx, accountSelfRequest{Action: "update-profile", Nickname: strings.TrimSpace(nickname)}, nil)
}

func (d Device) SetInitialPassword(ctx context.Context, username, password, nickname string) error {
	if !validPassword(password) {
		return errors.New("登录密码至少需要 8 个字符")
	}
	return d.callAccountSelf(ctx, accountSelfRequest{
		Action:   "set-password",
		Username: strings.TrimSpace(username),
		Password: password,
		Nickname: strings.TrimSpace(nickname),
	}, nil)
}

func (d Device) ChangePassword(ctx context.Context, currentPassword, newPassword string) error {
	if !validPassword(newPassword) {
		return errors.New("新密码至少需要 8 个字符")
	}
	return d.callAccountSelf(ctx, accountSelfRequest{
		Action:          "change-password",
		CurrentPassword: currentPassword,
		NewPassword:     newPassword,
	}, nil)
}

func (d Device) RenameDevice(ctx context.Context, hash, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || !validDeviceName(name) {
		return errors.New("设备名称需为 1 到 48 个字符")
	}
	if hash != "" && !isDeviceHash(hash) {
		return errors.New("设备标识无效")
	}
	return d.callAccountSelf(ctx, accountSelfRequest{Action: "rename-device", Hash: hash, DeviceName: name}, nil)
}

func (d Device) PendingDeviceApprovals(ctx context.Context) ([]ApprovalRequest, error) {
	var list []ApprovalRequest
	err := d.callAccountSelf(ctx, accountSelfRequest{Action: "approvals"}, &list)
	return list, err
}

func (d Device) ResolveDeviceApproval(ctx context.Context, approvalID string, approve bool) error {
	action := "reject-device"
	if approve {
		action = "approve-device"
	}
	return d.callAccountSelf(ctx, accountSelfRequest{Action: action, ApprovalID: approvalID}, nil)
}

func (d Device) RequestQuotaIncrease(ctx context.Context, requestedLimit int, reason string) (ApprovalRequest, error) {
	var out ApprovalRequest
	err := d.callAccountSelf(ctx, accountSelfRequest{
		Action:         "request-quota",
		RequestedLimit: requestedLimit,
		Reason:         strings.TrimSpace(reason),
	}, &out)
	return out, err
}

func callAccountRecovery(ctx context.Context, base string, req accountRecoveryRequest, out any) error {
	d := Device{Base: strings.TrimRight(strings.TrimSpace(base), "/")}
	if !validBase(d.Base) {
		return ErrAddress
	}
	if !accountBase(d.Base) {
		return errors.New("请核对服务器根地址")
	}
	status, raw, err := d.postRaw(ctx, "account-recovery", req)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		if structured := parseStructuredCloudError(status, raw); structured != nil {
			return structured
		}
		switch status {
		case http.StatusNotFound:
			return ErrAccountUnsupported
		case http.StatusTooManyRequests:
			return ErrAccountBusy
		case http.StatusForbidden, http.StatusUnauthorized:
			return ErrAccountDenied
		case http.StatusConflict:
			return ErrNameTaken
		case http.StatusBadRequest:
			return errors.New("请核对输入信息，密码至少 8 个字符")
		}
		return fmt.Errorf("私人云服务返回状态 %d", status)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func PollDeviceApproval(ctx context.Context, base, pollToken string) (ApprovalPollResult, error) {
	var out ApprovalPollResult
	err := callAccountRecovery(ctx, base, accountRecoveryRequest{Action: "poll", PollToken: pollToken}, &out)
	return out, err
}

func ResetPasswordWithCode(ctx context.Context, base, username, resetCode, newPassword string) error {
	if !validPassword(newPassword) {
		return errors.New("新密码至少需要 8 个字符")
	}
	return callAccountRecovery(ctx, base, accountRecoveryRequest{
		Action:      "reset-password",
		Username:    strings.TrimSpace(username),
		ResetCode:   strings.TrimSpace(resetCode),
		NewPassword: newPassword,
	}, nil)
}

func RequestQuotaWithLogin(ctx context.Context, base, username, password string, requestedLimit int, reason string) (ApprovalRequest, error) {
	var out ApprovalRequest
	err := callAccountRecovery(ctx, base, accountRecoveryRequest{
		Action:         "request-quota",
		Username:       strings.TrimSpace(username),
		Password:       password,
		RequestedLimit: requestedLimit,
		Reason:         strings.TrimSpace(reason),
	}, &out)
	return out, err
}

type Pairing struct {
	Link, Code string
	Expires    int64
}
