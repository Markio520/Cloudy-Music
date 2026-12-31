// Package privatecloud exchanges only library operations. Media, credentials
// for audio providers and device file paths are deliberately absent.
package privatecloud

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/netproxy"
)

type Song struct {
	Source, Key, Title, Artist, Album string
	Duration                          int64
}

// PortableMetadata drops locations copied into display tags by file
// importers. The opaque identity (including device-file keys) stays intact.
func (s Song) PortableMetadata() Song {
	clean := func(value string) string {
		if !strings.ContainsAny(value, "/\\") {
			return value
		}
		v := strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
		if devicePath(v) || strings.Contains(v, "://") {
			return ""
		}
		return value
	}
	s.Title, s.Artist, s.Album = clean(s.Title), clean(s.Artist), clean(s.Album)
	return s
}

type Change struct {
	ID, Kind, List, Name string
	Song                 Song
}
type Batch struct {
	After   int64
	Changes []Change
}
type Device struct {
	Base, Token, Library string
}

// MaxSyncRequest is the largest body /v1/sync and /v1/order read.
const MaxSyncRequest = 2 << 20

// MaxOrderUpdates is how many playlist orders one /v1/order request carries.
const MaxOrderUpdates = 64

// maxSongText bounds a song's title, artist and album together, in bytes.
const maxSongText = 4096

func ID() string             { var b [24]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func digest(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func validID(v string) bool  { _, err := hex.DecodeString(v); return len(v) == 48 && err == nil }
func validLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
func validBase(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#\\") {
		return false
	}
	if strings.HasPrefix(u.Path, pinPrefix) {
		// A fingerprint replaces public certificate checks, so it is only
		// accepted for an address on the local network.
		_, rest, ok := cutPin(u.Path)
		ip, err := netip.ParseAddr(u.Hostname())
		return ok && rest == "" && u.Scheme == "https" && err == nil && lanAddr(ip)
	}
	return u.Scheme == "https" || u.Scheme == "http" && netproxy.Loopback(u.Hostname())
}

// Check both Windows and Unix paths on every host. Opaque catalogue keys
// such as "catalog:123" have no drive root and remain valid.
func devicePath(value string) bool {
	v := strings.TrimSpace(value)
	if strings.HasPrefix(v, "/") || strings.HasPrefix(strings.ToLower(v), "file:/") {
		return true
	}
	return len(v) >= 3 && v[1:3] == ":/" && (v[0] >= 'A' && v[0] <= 'Z' || v[0] >= 'a' && v[0] <= 'z')
}

func (c Change) Validate() error {
	if !validID(c.ID) {
		return fmt.Errorf("操作 ID 无效")
	}
	if c.List != "likes" && !validID(c.List) {
		return fmt.Errorf("歌单 ID 无效")
	}
	if len(c.Name) > 1024 {
		return fmt.Errorf("歌单名称过长（最多 1024 字节），请改短")
	}
	switch c.Kind {
	case "create", "rename":
		if c.List == "likes" || c.Name == "" || c.Song != (Song{}) {
			return fmt.Errorf("歌单操作不完整")
		}
	case "delete":
		if c.List == "likes" || c.Song != (Song{}) {
			return fmt.Errorf("歌单操作不完整")
		}
	case "add", "remove":
		s := c.Song
		if s.Source == "" || s.Key == "" {
			return fmt.Errorf("曲目缺少来源标识或来源内键")
		}
		if len(s.Source) > 128 {
			return fmt.Errorf("来源标识过长（最多 128 字节）")
		}
		if len(s.Key) > 512 {
			return fmt.Errorf("来源内曲目键过长（最多 512 字节）")
		}
		if devicePath(s.Source) || devicePath(s.Key) || strings.ContainsAny(s.Source+s.Key, "?\\#") || strings.Contains(s.Source+s.Key, "://") {
			return fmt.Errorf("来源标识含有不支持的字符")
		}
		for _, v := range []string{s.Source, s.Key, s.Title, s.Artist, s.Album} {
			if !utf8.ValidString(v) || strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0 {
				return fmt.Errorf("来源键或元数据含控制字符")
			}
		}
		if len(s.Artist)+len(s.Title)+len(s.Album) > maxSongText || s.Duration < 0 {
			return fmt.Errorf("曲目元数据过长或时长无效")
		}
	default:
		return fmt.Errorf("未知的同步操作")
	}
	return nil
}

// ValidateChange is the single validation rule shared by the client (before a
// change enters the pending queue) and the server (before it stores a batch).
// It returns a readable reason so callers can tell the listener what is wrong.
func ValidateChange(c Change) error { return c.Validate() }

// CleanChange repairs the display fields of a song change so that a recording
// with an odd tag still syncs: control characters become spaces, bidirectional
// marks go, long names are shortened. The source, key and playlist name are
// left alone: changing those would make it another song or rename the list.
func CleanChange(c Change) Change {
	if c.Kind != "add" && c.Kind != "remove" {
		return c
	}
	s := &c.Song
	s.Title, s.Artist, s.Album = cleanText(s.Title), cleanText(s.Artist), cleanText(s.Album)
	*s = s.PortableMetadata()
	if len(s.Title)+len(s.Artist)+len(s.Album) > maxSongText {
		s.Title = cutText(s.Title, maxSongText/2)
		s.Artist = cutText(s.Artist, maxSongText/4)
		s.Album = cutText(s.Album, maxSongText/4)
	}
	s.Duration = max(s.Duration, 0)
	return c
}

func cleanText(v string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case unicode.In(r, unicode.Bidi_Control):
			return -1
		case unicode.IsControl(r):
			return ' '
		}
		return r
	}, strings.ToValidUTF8(v, "")))
}

// cutText keeps at most n bytes of v, on a rune boundary.
func cutText(v string, n int) string {
	if len(v) <= n {
		return v
	}
	for n > 0 && !utf8.RuneStart(v[n]) {
		n--
	}
	return strings.TrimSpace(v[:n])
}

func (c Change) valid() bool { return c.Validate() == nil }

// replayChange makes a change read from existing server history readable by
// the strict new-write validation. Only plain presentation metadata (title,
// artist, album) may contain the newline or tab characters allowed by an old
// server: they become a space. Operation id, kind, playlist id, source key,
// duration and order are never changed.
func replayChange(c Change) (Change, bool) {
	if c.Validate() == nil {
		return c, true
	}
	if c.Kind != "add" && c.Kind != "remove" {
		return c, false
	}
	clean := func(v string) (string, bool) {
		changed := false
		for _, r := range v {
			switch r {
			case '\n', '\r', '\t':
				changed = true
			default:
				if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) {
					return "", false
				}
			}
		}
		if !changed {
			return v, true
		}
		return strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == '\t' {
				return ' '
			}
			return r
		}, v), true
	}
	title, ok := clean(c.Song.Title)
	if !ok {
		return c, false
	}
	artist, ok := clean(c.Song.Artist)
	if !ok {
		return c, false
	}
	album, ok := clean(c.Song.Album)
	if !ok {
		return c, false
	}
	c.Song.Title, c.Song.Artist, c.Song.Album = title, artist, album
	if c.Validate() != nil {
		return c, false
	}
	return c, true
}

// 授权与数据错误分开报告，客户端可据此显示不同的提示并决定是否重试。
var (
	ErrUnauthorized = errors.New("授权已失效或配对已过期")
	// ErrAddress marks a server address that is not HTTPS or this device itself.
	ErrAddress       = errors.New("请使用 https:// 开头的完整服务器地址")
	ErrInvalidChange = errors.New("同步内容不合法")
	// ErrUnsupported marks an endpoint a newer client knows but an older
	// server does not serve; callers fall back to the older protocol.
	ErrUnsupported = errors.New("服务器版本过旧，不支持此功能")
	// ErrCursorRollback marks a server whose history no longer contains this
	// device's sync position, usually after an older backup was restored.
	ErrCursorRollback = errors.New("云端同步版本早于本机，已保留原数据")
	ErrStorageFull    = errors.New("私人云容量已满，请联系管理员调整容量")
)

var client = &http.Client{Transport: newTransport(), Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (d Device) post(ctx context.Context, path string, body, out any) error {
	_, err := d.postStatus(ctx, path, body, out)
	return err
}

// postStatus is post but also returns the HTTP status for callers that need
// to tell an old server (404 on a new endpoint) from other failures.
func (d Device) postStatus(ctx context.Context, path string, body, out any) (int, error) {
	if !validBase(d.Base) {
		return 0, ErrAddress
	}
	if !validID(d.Token) && !(path == "pair" && shortCode(d.Token)) && !(path == "login" && d.Token == "") {
		return 0, errors.New("无效的配对信息")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", d.Base+"/v1/"+path, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	if d.Token != "" {
		req.Header.Set("Authorization", "Bearer "+d.Token)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return 0, connectError(d.Base, err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		switch res.StatusCode {
		case 400:
			return res.StatusCode, fmt.Errorf("%w: 请检查本地记录", ErrInvalidChange)
		case http.StatusInsufficientStorage:
			return res.StatusCode, ErrStorageFull
		case http.StatusConflict:
			return res.StatusCode, ErrCursorRollback
		case 401, 403:
			return res.StatusCode, fmt.Errorf("%w: 请重新配对或检查设备授权", ErrUnauthorized)
		default:
			if workersBusy(res) {
				return res.StatusCode, ErrWorkersBusy
			}
			return res.StatusCode, fmt.Errorf("私人云服务返回状态 %d", res.StatusCode)
		}
	}
	b, err := readReply(res.Body)
	if err != nil {
		return res.StatusCode, err
	}
	return res.StatusCode, json.Unmarshal(b, out)
}

// readReply reads a whole reply and tells a lost connection or a timeout from
// a reply that really is too large.
func readReply(body io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(body, 4<<20+1))
	var timeout interface{ Timeout() bool }
	switch {
	case errors.As(err, &timeout) && timeout.Timeout():
		return nil, errors.New("服务器响应超时，请稍后重试")
	case err != nil:
		return nil, errors.New("与服务器的连接中断，请稍后重试")
	case len(b) > 4<<20:
		return nil, errors.New("同步响应过大")
	}
	return b, nil
}

func Pair(ctx context.Context, invite string) (Device, error) {
	return PairNamed(ctx, invite, "")
}

type pairRequest struct {
	DeviceName string
	Platform   string `json:",omitempty"`
}

func validDeviceName(name string) bool {
	return utf8.ValidString(name) && utf8.RuneCountInString(name) <= 48 &&
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) < 0
}

func validPlatform(s string) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= 32 &&
		strings.IndexFunc(s, func(c rune) bool { return unicode.IsControl(c) || unicode.In(c, unicode.Bidi_Control) }) < 0
}

// PairNamed optionally supplies a user-chosen, portable label. Do not derive
// this from the host or account name. An empty label sends legacy JSON null.
func PairNamed(ctx context.Context, invite, name string) (Device, error) {
	res, err := PairDetailed(ctx, invite, name, "")
	if err != nil {
		return Device{}, err
	}
	return res.Device, nil
}

// PairDetailed pairs using a device invite or a member first-join invite and returns
// first-join onboarding flags alongside structured limit or approval-pending errors.
func PairDetailed(ctx context.Context, invite, name, platform string) (PairResult, error) {
	name = strings.TrimSpace(name)
	platform = strings.TrimSpace(platform)
	if !validDeviceName(name) {
		return PairResult{}, errors.New("设备名称最多 48 个字符，不能包含控制字符")
	}
	if platform != "" && !validPlatform(platform) {
		return PairResult{}, errors.New("设备平台名称无效")
	}
	var in *pairRequest
	if name != "" || platform != "" {
		in = &pairRequest{DeviceName: name, Platform: platform}
	}
	base, code, _ := strings.Cut(strings.TrimSpace(invite), "#")
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	code = strings.TrimSpace(code)
	d := Device{Base: base, Token: code}
	status, raw, err := d.postRaw(ctx, "pair", in)
	if err != nil {
		return PairResult{}, err
	}
	if status != http.StatusOK {
		if structured := parseStructuredCloudError(status, raw); structured != nil {
			return PairResult{}, structured
		}
		switch status {
		case 400:
			return PairResult{}, fmt.Errorf("%w: 请检查本地记录", ErrInvalidChange)
		case 401, 403:
			return PairResult{}, fmt.Errorf("%w: 请重新配对或检查设备授权", ErrUnauthorized)
		default:
			return PairResult{}, fmt.Errorf("私人云服务返回状态 %d", status)
		}
	}
	var reply struct {
		Token          string
		Library        string
		FirstJoin      bool   `json:"firstJoin"`
		CanSetPassword bool   `json:"canSetPassword"`
		HasPassword    bool   `json:"hasPassword"`
		Nickname       string `json:"nickname"`
		Username       string `json:"username"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || !validID(reply.Token) || !validID(reply.Library) {
		return PairResult{}, errors.New("配对响应有误")
	}
	return PairResult{
		Device:         Device{Base: base, Token: reply.Token, Library: reply.Library},
		FirstJoin:      reply.FirstJoin,
		CanSetPassword: reply.CanSetPassword,
		HasPassword:    reply.HasPassword,
		Nickname:       reply.Nickname,
		Username:       reply.Username,
	}, nil
}
func (d Device) Exchange(ctx context.Context, in Batch) (Batch, error) {
	// Older pending batches have not necessarily passed today's checks.
	// Keep the caller's local metadata, and only copy on redaction.
	copied := false
	for i, op := range in.Changes {
		if err := op.Validate(); err != nil {
			return Batch{}, fmt.Errorf("%w: %v", ErrInvalidChange, err)
		}
		if song := op.Song.PortableMetadata(); song != op.Song {
			if !copied {
				in.Changes = slices.Clone(in.Changes)
				copied = true
			}
			in.Changes[i].Song = song
		}
	}
	var out Batch
	if err := d.post(ctx, "sync", in, &out); err != nil {
		return Batch{}, err
	}
	if out.After < in.After || int64(len(out.Changes)) != out.After-in.After {
		return Batch{}, errors.New("同步版本有误")
	}
	for i := range out.Changes {
		op := out.Changes[i]
		if err := op.Validate(); err != nil {
			fixed, ok := replayChange(op)
			if !ok {
				return Batch{}, fmt.Errorf("%w: 第 %d 条历史同步记录无法读取: %v", ErrInvalidChange, i+1, err)
			}
			out.Changes[i] = fixed
		}
		out.Changes[i].Song = out.Changes[i].Song.PortableMetadata()
	}
	return out, nil
}

func shortCode(v string) bool {
	if len(v) != 6 {
		return false
	}
	for _, c := range v {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// Identity is optional on older servers. Never use display fields to authorize requests.
type Identity struct {
	ServerID, UserID, UserName, DeviceName, Library string
	Nickname                                        string `json:"nickname,omitempty"`
	Username                                        string `json:"username,omitempty"`
	HasPassword                                     bool   `json:"hasPassword,omitempty"`
	Admin                                           bool   `json:"admin,omitempty"`
	JoinedAt                                        int64  `json:"joinedAt,omitempty"`
	DeviceLimit                                     int    `json:"deviceLimit,omitempty"`
	DeviceCount                                     int    `json:"deviceCount,omitempty"`
	OnlineCount                                     int    `json:"onlineCount,omitempty"`
	ApprovalMode                                    string `json:"approvalMode,omitempty"`
	AllowSelfRemove                                 bool   `json:"allowSelfRemove,omitempty"`
	AllowPassword                                   bool   `json:"allowPassword,omitempty"`
}

func (d Device) Identity(ctx context.Context) (Identity, error) {
	var reply struct{ Identity Identity }
	ok, _, err := d.postOptional(ctx, "capabilities", struct{}{}, &reply)
	if err != nil || !ok {
		return Identity{}, err
	}
	id := reply.Identity
	if id != (Identity{}) && (!validID(id.ServerID) || id.Library != d.Library || !validDeviceName(id.DeviceName) || !validDeviceName(id.UserName)) {
		return Identity{}, errors.New("服务器返回的身份信息不匹配")
	}
	return id, nil
}
