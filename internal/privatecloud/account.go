package privatecloud

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Accounts create a new device grant on login, never an administrator session.
type accountRequest struct{ Name, Password, DeviceName string }
type accountReply struct{ Token, Library string }

func isDeviceHash(s string) bool { _, err := hex.DecodeString(s); return len(s) == 64 && err == nil }

type AccountDevice struct {
	Hash, Name string
	Current    bool
}
type accountDevicesRequest struct{ Action, Hash string }

var (
	ErrAccountDenied      = errors.New("用户名、密码或邀请无效，请核对后重试")
	ErrAccountBusy        = errors.New("尝试次数过多，请稍后再试")
	ErrAccountUnsupported = errors.New("此服务器暂不支持账号功能")
	ErrNameTaken          = errors.New("用户名已被使用，请换一个名称")
)

func (r accountRequest) valid() bool {
	return strings.TrimSpace(r.Name) != "" && validDeviceName(r.Name) && strings.IndexFunc(r.Name, func(c rune) bool { return unicode.In(c, unicode.Bidi_Control) }) < 0 &&
		validDeviceName(r.DeviceName) && utf8.ValidString(r.Password) && utf8.RuneCountInString(r.Password) >= 12 && len(r.Password) <= 256 && strings.TrimSpace(r.Password) != ""
}

func RegistrationBase(link string) (string, error) {
	base, code, ok := strings.Cut(strings.TrimSpace(link), "#register-")
	if !ok || !validID(code) || !accountBase(base) {
		return "", errors.New("请使用管理员发送的新用户邀请链接")
	}
	return base, nil
}
func accountBase(base string) bool {
	u, e := url.Parse(base)
	return e == nil && validBase(base) && u.Path == "" && !u.ForceQuery
}

// Register accepts only a dedicated account invitation. Pairing links can
// never select the owner of an account or set an existing user's password.
func Register(ctx context.Context, link, name, password, deviceName string) (Device, error) {
	base, e := RegistrationBase(link)
	if e != nil {
		return Device{}, e
	}
	_, token, _ := strings.Cut(strings.TrimSpace(link), "#register-")
	return requestAccount(ctx, Device{Base: base, Token: token}, "register", name, password, deviceName)
}

func Login(ctx context.Context, base, name, password, deviceName string) (Device, error) {
	return requestAccount(ctx, Device{Base: strings.TrimRight(strings.TrimSpace(base), "/")}, "login", name, password, deviceName)
}
func requestAccount(ctx context.Context, d Device, path, name, password, deviceName string) (Device, error) {
	req := accountRequest{strings.TrimSpace(name), password, strings.TrimSpace(deviceName)}
	if !accountBase(d.Base) || !req.valid() {
		return Device{}, errors.New("请核对服务器根地址、用户名、设备名和至少 12 个字符的密码")
	}
	var reply accountReply
	status, e := d.postStatus(ctx, path, req, &reply)
	if e != nil {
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
		return Device{}, e
	}
	if !validID(reply.Token) || !validID(reply.Library) {
		return Device{}, errors.New("账号响应无效")
	}
	return Device{Base: d.Base, Token: reply.Token, Library: reply.Library}, nil
}

func (d Device) accountDevices(ctx context.Context, action, hash string, reply any) error {
	status, e := d.postStatus(ctx, "my-devices", accountDevicesRequest{action, hash}, reply)
	if status == 404 {
		return ErrAccountUnsupported
	}
	return e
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
	p.Link = d.Base + "#" + token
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

type Pairing struct {
	Link, Code string
	Expires    int64
}
