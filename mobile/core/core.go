package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

const CoreVersion = "1.0.0"

// Envelope is the uniform JSON response returned by Invoke across JNI and host tests.
type Envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data,omitempty"`
	Error string          `json:"error,omitempty"`
	Code  string          `json:"code,omitempty"`
	Meta  any             `json:"meta,omitempty"`
}

// Invoke dispatches a JSON-encoded command to the shared Cloudy Music Go core.
// Every call is self-contained, panic-safe, and returns a UTF-8 JSON Envelope.
func Invoke(method, payload string) (result string) {
	defer func() {
		if r := recover(); r != nil {
			result = marshalEnvelope(Envelope{
				OK:    false,
				Code:  "panic",
				Error: fmt.Sprintf("核心模块异常: %v", r),
			})
		}
	}()

	raw := []byte(strings.TrimSpace(payload))
	if len(raw) == 0 {
		raw = []byte("{}")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	data, err := dispatch(ctx, strings.TrimSpace(method), raw)
	if err != nil {
		return marshalError(err)
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return marshalEnvelope(Envelope{OK: false, Code: "encode_error", Error: err.Error()})
	}
	return marshalEnvelope(Envelope{OK: true, Data: encoded})
}

func marshalEnvelope(e Envelope) string {
	b, err := json.Marshal(e)
	if err != nil {
		return `{"ok":false,"code":"encode_error","error":"failed to encode response"}`
	}
	return string(b)
}

func marshalError(err error) string {
	var limitErr *privatecloud.DeviceLimitError
	if errors.As(err, &limitErr) {
		return marshalEnvelope(Envelope{
			OK:    false,
			Code:  "device_limit_reached",
			Error: limitErr.Error(),
			Meta: map[string]any{
				"current": limitErr.Current,
				"limit":   limitErr.Limit,
				"user":    limitErr.User,
			},
		})
	}
	var pendingErr *privatecloud.PendingApprovalError
	if errors.As(err, &pendingErr) {
		return marshalEnvelope(Envelope{
			OK:    false,
			Code:  "pending_approval",
			Error: pendingErr.Error(),
			Meta: map[string]any{
				"approvalId":   pendingErr.ApprovalID,
				"approvalMode": pendingErr.ApprovalMode,
				"pollToken":    pendingErr.PollToken,
				"expires":      pendingErr.Expires,
				"current":      pendingErr.Current,
				"limit":        pendingErr.Limit,
			},
		})
	}
	code := "error"
	switch {
	case errors.Is(err, privatecloud.ErrUnauthorized):
		code = "unauthorized"
	case errors.Is(err, privatecloud.ErrAccountDenied):
		code = "account_denied"
	case errors.Is(err, privatecloud.ErrAccountBusy):
		code = "account_busy"
	case errors.Is(err, privatecloud.ErrAccountUnsupported):
		code = "account_unsupported"
	case errors.Is(err, privatecloud.ErrNameTaken):
		code = "name_taken"
	case errors.Is(err, privatecloud.ErrSelfRemoveDisabled):
		code = "self_remove_disabled"
	case errors.Is(err, privatecloud.ErrPasswordAlreadySet):
		code = "password_already_set"
	case errors.Is(err, privatecloud.ErrPasswordNotAllowed):
		code = "password_not_allowed"
	case errors.Is(err, privatecloud.ErrResetInvalid):
		code = "reset_invalid"
	case errors.Is(err, privatecloud.ErrUnsupported):
		code = "unsupported"
	case errors.Is(err, privatecloud.ErrInvalidChange):
		code = "invalid_change"
	}
	return marshalEnvelope(Envelope{OK: false, Code: code, Error: err.Error()})
}

func dispatch(ctx context.Context, method string, raw []byte) (any, error) {
	switch method {
	case "version":
		return map[string]any{
			"version":          CoreVersion,
			"platform":         "android",
			"lxSupported":      false,
			"minPasswordChars": privatecloud.MinPasswordLength,
		}, nil

	case "lyrics.parse":
		return handleLyricsParse(raw)
	case "track.identity":
		return handleTrackIdentity(raw)
	case "playlist.parse":
		return handlePlaylistParse(raw)

	case "cloud.new_id":
		return map[string]string{"id": privatecloud.ID()}, nil
	case "cloud.validate_change":
		return handleValidateChange(raw)
	case "cloud.pair":
		return handleCloudPair(ctx, raw)
	case "cloud.login":
		return handleCloudLogin(ctx, raw)
	case "cloud.poll_approval":
		return handleCloudPollApproval(ctx, raw)
	case "cloud.account_info":
		return handleCloudAccountInfo(ctx, raw)
	case "cloud.update_nickname":
		return handleCloudUpdateNickname(ctx, raw)
	case "cloud.set_initial_password":
		return handleCloudSetInitialPassword(ctx, raw)
	case "cloud.change_password":
		return handleCloudChangePassword(ctx, raw)
	case "cloud.reset_password":
		return handleCloudResetPassword(ctx, raw)
	case "cloud.my_devices":
		return handleCloudMyDevices(ctx, raw)
	case "cloud.rename_device":
		return handleCloudRenameDevice(ctx, raw)
	case "cloud.remove_device":
		return handleCloudRemoveDevice(ctx, raw)
	case "cloud.invite_device":
		return handleCloudInviteDevice(ctx, raw)
	case "cloud.logout":
		return handleCloudLogout(ctx, raw)
	case "cloud.pending_approvals":
		return handleCloudPendingApprovals(ctx, raw)
	case "cloud.resolve_approval":
		return handleCloudResolveApproval(ctx, raw)
	case "cloud.request_quota":
		return handleCloudRequestQuota(ctx, raw)
	case "cloud.request_quota_login":
		return handleCloudRequestQuotaLogin(ctx, raw)
	case "cloud.exchange":
		return handleCloudExchange(ctx, raw)
	case "cloud.exchange_order":
		return handleCloudExchangeOrder(ctx, raw)

	case "source.preview_url":
		return handleSourcePreviewURL(ctx, raw)
	case "source.preview_bytes":
		return handleSourcePreviewBytes(raw)
	case "source.search":
		return handleSourceSearch(ctx, raw)
	case "source.resolve":
		return handleSourceResolve(ctx, raw)
	case "source.lyrics":
		return handleSourceLyrics(ctx, raw)

	default:
		return nil, fmt.Errorf("未知核心指令: %s", method)
	}
}

// --- Lyrics ---

type lyricsWordDTO struct {
	Text    string `json:"text"`
	StartMS int64  `json:"startMs"`
	EndMS   int64  `json:"endMs"`
}

type lyricsLineDTO struct {
	StartMS     int64           `json:"startMs"`
	EndMS       int64           `json:"endMs"`
	Text        string          `json:"text"`
	Translation string          `json:"translation,omitempty"`
	Roman       string          `json:"roman,omitempty"`
	Timed       bool            `json:"timed"`
	Words       []lyricsWordDTO `json:"words,omitempty"`
}

func handleLyricsParse(raw []byte) (any, error) {
	var req struct {
		LRC         string `json:"lrc"`
		Translation string `json:"translation"`
		YRC         string `json:"yrc"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("歌词参数解析失败")
	}
	lines := lyrics.Build(req.LRC, req.Translation, req.YRC)
	out := make([]lyricsLineDTO, 0, len(lines))
	for _, l := range lines {
		dto := lyricsLineDTO{
			StartMS:     l.At.Milliseconds(),
			EndMS:       l.End.Milliseconds(),
			Text:        l.Text,
			Translation: l.Translation,
			Roman:       l.Roman,
			Timed:       l.Timed,
		}
		if len(l.Words) > 0 {
			dto.Words = make([]lyricsWordDTO, 0, len(l.Words))
			for _, w := range l.Words {
				dto.Words = append(dto.Words, lyricsWordDTO{
					Text:    w.Text,
					StartMS: w.Start.Milliseconds(),
					EndMS:   w.End.Milliseconds(),
				})
			}
		}
		out = append(out, dto)
	}
	return map[string]any{"lines": out}, nil
}

// --- Track Identity ---

func handleTrackIdentity(raw []byte) (any, error) {
	var req struct {
		SourceID  string `json:"sourceId"`
		SourceKey string `json:"sourceKey"`
		LocalPath string `json:"localPath"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("曲目标识参数解析失败")
	}
	tr := &model.Track{
		SourceID:  strings.TrimSpace(req.SourceID),
		SourceKey: strings.TrimSpace(req.SourceKey),
		LocalPath: strings.TrimSpace(req.LocalPath),
	}
	return map[string]string{"identityKey": tr.IdentityKey()}, nil
}

// --- Playlist Import ---

func handlePlaylistParse(raw []byte) (any, error) {
	var req struct {
		Input string `json:"input"`
		Name  string `json:"name"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("歌单导入参数解析失败")
	}
	preview, err := playlistimport.ParseWithName(req.Input, req.Name)
	if err != nil {
		return nil, err
	}
	return preview, nil
}

// --- Private Cloud ---

type deviceDTO struct {
	Base    string `json:"base"`
	Token   string `json:"token"`
	Library string `json:"library"`
}

func (d deviceDTO) toDevice() privatecloud.Device {
	return privatecloud.Device{
		Base:    strings.TrimRight(strings.TrimSpace(d.Base), "/"),
		Token:   strings.TrimSpace(d.Token),
		Library: strings.TrimSpace(d.Library),
	}
}

func handleValidateChange(raw []byte) (any, error) {
	var ch privatecloud.Change
	if err := json.Unmarshal(raw, &ch); err != nil {
		return nil, errors.New("变更数据格式错误")
	}
	if err := privatecloud.ValidateChange(ch); err != nil {
		return nil, err
	}
	return map[string]bool{"valid": true}, nil
}

func handleCloudPair(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Invite     string `json:"invite"`
		DeviceName string `json:"deviceName"`
		Platform   string `json:"platform"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("配对参数解析失败")
	}
	platform := strings.TrimSpace(req.Platform)
	if platform == "" {
		platform = "android"
	}
	res, err := privatecloud.PairDetailed(ctx, strings.TrimSpace(req.Invite), strings.TrimSpace(req.DeviceName), platform)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"base":           res.Base,
		"token":          res.Token,
		"library":        res.Library,
		"firstJoin":      res.FirstJoin,
		"canSetPassword": res.CanSetPassword,
		"hasPassword":    res.HasPassword,
		"nickname":       res.Nickname,
		"username":       res.Username,
	}, nil
}

func handleCloudLogin(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Base       string `json:"base"`
		Username   string `json:"username"`
		Password   string `json:"password"`
		DeviceName string `json:"deviceName"`
		Platform   string `json:"platform"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("登录参数解析失败")
	}
	platform := strings.TrimSpace(req.Platform)
	if platform == "" {
		platform = "android"
	}
	dev, err := privatecloud.LoginDetailed(ctx, req.Base, req.Username, req.Password, req.DeviceName, platform)
	if err != nil {
		return nil, err
	}
	return deviceDTO{Base: dev.Base, Token: dev.Token, Library: dev.Library}, nil
}

func handleCloudPollApproval(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Base      string `json:"base"`
		PollToken string `json:"pollToken"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("轮询参数解析失败")
	}
	return privatecloud.PollDeviceApproval(ctx, req.Base, req.PollToken)
}

func handleCloudAccountInfo(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("账号请求参数解析失败")
	}
	return req.Device.toDevice().AccountInfo(ctx)
}

func handleCloudUpdateNickname(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device   deviceDTO `json:"device"`
		Nickname string    `json:"nickname"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	if err := req.Device.toDevice().UpdateNickname(ctx, req.Nickname); err != nil {
		return nil, err
	}
	return map[string]bool{"updated": true}, nil
}

func handleCloudSetInitialPassword(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device   deviceDTO `json:"device"`
		Username string    `json:"username"`
		Password string    `json:"password"`
		Nickname string    `json:"nickname"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	if err := req.Device.toDevice().SetInitialPassword(ctx, req.Username, req.Password, req.Nickname); err != nil {
		return nil, err
	}
	return map[string]bool{"updated": true}, nil
}

func handleCloudChangePassword(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device          deviceDTO `json:"device"`
		CurrentPassword string    `json:"currentPassword"`
		NewPassword     string    `json:"newPassword"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	if err := req.Device.toDevice().ChangePassword(ctx, req.CurrentPassword, req.NewPassword); err != nil {
		return nil, err
	}
	return map[string]bool{"updated": true}, nil
}

func handleCloudResetPassword(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Base        string `json:"base"`
		Username    string `json:"username"`
		ResetCode   string `json:"resetCode"`
		NewPassword string `json:"newPassword"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	if err := privatecloud.ResetPasswordWithCode(ctx, req.Base, req.Username, req.ResetCode, req.NewPassword); err != nil {
		return nil, err
	}
	return map[string]bool{"reset": true}, nil
}

func handleCloudMyDevices(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	list, err := req.Device.toDevice().MyDevices(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"devices": list}, nil
}

func handleCloudRenameDevice(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
		Hash   string    `json:"hash"`
		Name   string    `json:"name"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	if err := req.Device.toDevice().RenameDevice(ctx, req.Hash, req.Name); err != nil {
		return nil, err
	}
	return map[string]bool{"renamed": true}, nil
}

func handleCloudRemoveDevice(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
		Hash   string    `json:"hash"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	if err := req.Device.toDevice().RemoveDevice(ctx, req.Hash); err != nil {
		return nil, err
	}
	return map[string]bool{"removed": true}, nil
}

func handleCloudInviteDevice(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	return req.Device.toDevice().InviteDevice(ctx)
}

func handleCloudLogout(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	if err := req.Device.toDevice().Logout(ctx); err != nil {
		return nil, err
	}
	return map[string]bool{"loggedOut": true}, nil
}

func handleCloudPendingApprovals(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	list, err := req.Device.toDevice().PendingDeviceApprovals(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"approvals": list}, nil
}

func handleCloudResolveApproval(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device     deviceDTO `json:"device"`
		ApprovalID string    `json:"approvalId"`
		Approve    bool      `json:"approve"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	if err := req.Device.toDevice().ResolveDeviceApproval(ctx, req.ApprovalID, req.Approve); err != nil {
		return nil, err
	}
	return map[string]bool{"resolved": true}, nil
}

func handleCloudRequestQuota(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device         deviceDTO `json:"device"`
		RequestedLimit int       `json:"requestedLimit"`
		Reason         string    `json:"reason"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	return req.Device.toDevice().RequestQuotaIncrease(ctx, req.RequestedLimit, req.Reason)
}

func handleCloudRequestQuotaLogin(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Base           string `json:"base"`
		Username       string `json:"username"`
		Password       string `json:"password"`
		RequestedLimit int    `json:"requestedLimit"`
		Reason         string `json:"reason"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("参数解析失败")
	}
	return privatecloud.RequestQuotaWithLogin(ctx, req.Base, req.Username, req.Password, req.RequestedLimit, req.Reason)
}

func handleCloudExchange(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device  deviceDTO             `json:"device"`
		After   int64                 `json:"after"`
		Changes []privatecloud.Change `json:"changes"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("同步参数解析失败")
	}
	return req.Device.toDevice().Exchange(ctx, privatecloud.Batch{
		After:   req.After,
		Changes: req.Changes,
	})
}

func handleCloudExchangeOrder(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device  deviceDTO                  `json:"device"`
		After   int64                      `json:"after"`
		Updates []privatecloud.OrderUpdate `json:"updates"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("排序同步参数解析失败")
	}
	batch, supported, err := req.Device.toDevice().ExchangeOrder(ctx, privatecloud.OrderBatch{
		After:   req.After,
		Updates: req.Updates,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"supported": supported,
		"after":     batch.After,
		"records":   batch.Records,
	}, nil
}

// --- Declarative Sources (Explicitly excludes Windows LX Script Engine) ---

type sourcePreviewDTO struct {
	ID           string                      `json:"id"`
	Version      string                      `json:"version"`
	Format       int                         `json:"format"`
	Origin       string                      `json:"origin"`
	Permissions  []string                    `json:"permissions"`
	Fingerprint  string                      `json:"fingerprint"`
	Subscription string                      `json:"subscription,omitempty"`
	Sources      []customsource.SourceConfig `json:"sources"`
}

func buildPreviewDTO(p sourcepack.Preview) (sourcePreviewDTO, error) {
	sources := make([]customsource.SourceConfig, 0, len(p.Sources))
	for _, child := range p.Sources {
		sc := child.Source
		if strings.EqualFold(sc.Type, "lx") || sc.HasScriptData() {
			return sourcePreviewDTO{}, errors.New("Android 端仅支持声明式音源，不支持 Windows 专属 LX 脚本引擎")
		}
		sources = append(sources, sc)
	}
	if len(sources) == 0 {
		return sourcePreviewDTO{}, errors.New("音源包内没有可用的声明式音源")
	}
	origin := p.Origin
	if origin == "" && len(p.Sources) > 0 {
		origin = p.Sources[0].Origin
	}
	perms := p.Permissions
	if len(perms) == 0 && len(p.Sources) > 0 {
		perms = p.Sources[0].Permissions
	}
	return sourcePreviewDTO{
		ID:           p.ID,
		Version:      p.Version,
		Format:       p.Format,
		Origin:       origin,
		Permissions:  perms,
		Fingerprint:  p.Fingerprint,
		Subscription: p.Subscription,
		Sources:      sources,
	}, nil
}

func handleSourcePreviewURL(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("订阅地址参数解析失败")
	}
	p, err := sourcepack.Fetch(ctx, strings.TrimSpace(req.URL))
	if err != nil {
		return nil, err
	}
	return buildPreviewDTO(p)
}

func handleSourcePreviewBytes(raw []byte) (any, error) {
	var req struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("音源包内容解析失败")
	}
	p, err := sourcepack.Parse([]byte(req.Content))
	if err != nil {
		return nil, err
	}
	return buildPreviewDTO(p)
}

func buildDeclarativeManager(sources []customsource.SourceConfig) (*customsource.Manager, error) {
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.TimeoutMS = 8000
	cfg.TotalTimeoutMS = 14000
	for _, sc := range sources {
		if strings.EqualFold(sc.Type, "lx") || sc.HasScriptData() {
			return nil, errors.New("Android 端不支持 Windows 专属 LX 脚本音源")
		}
		sc.Enabled = true
		cfg.Sources = append(cfg.Sources, sc)
	}
	if len(cfg.Sources) == 0 {
		return nil, errors.New("尚未启用任何声明式音源")
	}
	return customsource.New(cfg, nil)
}

func handleSourceSearch(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Query   string                      `json:"query"`
		Sources []customsource.SourceConfig `json:"sources"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("搜索参数解析失败")
	}
	mgr, err := buildDeclarativeManager(req.Sources)
	if err != nil {
		return nil, err
	}
	tracks, err := mgr.Search(ctx, strings.TrimSpace(req.Query))
	if err != nil {
		return nil, err
	}
	return map[string]any{"tracks": tracks}, nil
}

func handleSourceResolve(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Track   customsource.Track          `json:"track"`
		Sources []customsource.SourceConfig `json:"sources"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("解析播放地址参数失败")
	}
	mgr, err := buildDeclarativeManager(req.Sources)
	if err != nil {
		return nil, err
	}
	var resolved customsource.Result
	err = mgr.Try(ctx, req.Track, func(_ context.Context, r customsource.Result) error {
		if strings.TrimSpace(r.URL) == "" {
			return errors.New("音源未返回可播放地址")
		}
		resolved = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"url":          resolved.URL,
		"format":       resolved.Format,
		"size":         resolved.Size,
		"durationMs":   resolved.DurationMS,
		"sourceName":   resolved.SourceName,
		"downloadable": resolved.Downloadable,
	}, nil
}

func handleSourceLyrics(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Track   customsource.Track          `json:"track"`
		Sources []customsource.SourceConfig `json:"sources"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("歌词请求参数失败")
	}
	mgr, err := buildDeclarativeManager(req.Sources)
	if err != nil {
		return nil, err
	}
	text := mgr.Lyrics(ctx, req.Track)
	return map[string]string{"lrc": text}, nil
}
