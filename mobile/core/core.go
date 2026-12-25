package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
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

// callTimeout bounds one call. Requests to a source or the cloud have shorter
// limits of their own.
const callTimeout = 20 * time.Second

// Invoke runs one command that cannot be canceled. See InvokeCall.
func Invoke(method, payload string) string {
	return string(InvokeCall(0, method, []byte(payload)))
}

// InvokeCall dispatches a JSON-encoded command to the shared Cloudy Music Go
// core and returns a UTF-8 JSON Envelope. It never panics. Cancel with the
// same id, unless that is 0, ends the call early with code "cancelled".
func InvokeCall(id int64, method string, payload []byte) (result []byte) {
	defer func() {
		if r := recover(); r != nil {
			result = marshalEnvelope(Envelope{
				OK:    false,
				Code:  "panic",
				Error: fmt.Sprintf("核心模块异常: %v", r),
			})
		}
	}()

	raw := bytes.TrimSpace(payload)
	if len(raw) == 0 {
		raw = []byte("{}")
	}

	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	defer calls.start(id, cancel)()

	data, err := dispatch(ctx, strings.TrimSpace(method), raw)
	if errors.Is(ctx.Err(), context.Canceled) {
		return marshalEnvelope(Envelope{OK: false, Code: "cancelled", Error: "已取消"})
	}
	if err != nil {
		return marshalError(err)
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return marshalEnvelope(Envelope{OK: false, Code: "encode_error", Error: err.Error()})
	}
	return marshalEnvelope(Envelope{OK: true, Data: encoded})
}

func marshalEnvelope(e Envelope) []byte {
	b, err := json.Marshal(e)
	if err != nil {
		return []byte(`{"ok":false,"code":"encode_error","error":"failed to encode response"}`)
	}
	return b
}

// codedError is an error whose code the Android side acts on.
type codedError struct{ code, message string }

func (e *codedError) Error() string { return e.message }

func marshalError(err error) []byte {
	var coded *codedError
	if errors.As(err, &coded) {
		return marshalEnvelope(Envelope{OK: false, Code: coded.code, Error: coded.message})
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return marshalEnvelope(Envelope{OK: false, Code: "timeout", Error: "请求超时，请稍后重试"})
	}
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
	case errors.Is(err, privatecloud.ErrServerBusy), errors.Is(err, privatecloud.ErrWorkersBusy):
		code = "server_busy"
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
	case errors.Is(err, privatecloud.ErrProfileConflict):
		code = "profile_conflict"
	case errors.Is(err, privatecloud.ErrProfileUnsupported):
		code = "profile_unsupported"
	case errors.Is(err, privatecloud.ErrStorageFull):
		code = "storage_full"
	case errors.Is(err, privatecloud.ErrCursorRollback):
		code = "cursor_rollback"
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
	case "playlist.match":
		return handlePlaylistMatch(ctx, raw)
	case "text.decode":
		return handleTextDecode(raw)
	case "track.read_tags":
		return handleReadTags(raw)
	case "track.write_tags":
		return handleWriteTags(raw)

	case "cloud.new_id":
		return map[string]string{"id": privatecloud.ID()}, nil
	case "cloud.new_ids":
		return handleNewIDs(raw)
	case "cloud.check_changes":
		return handleCheckChanges(raw)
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
	case "cloud.exchange_extras":
		return handleCloudExchangeExtras(ctx, raw)
	case "net.set_proxy":
		return handleSetProxy(raw)
	case "cloud.sync_imports":
		return handleCloudSyncImports(ctx, raw)
	case "cloud.load_profile":
		return handleCloudLoadProfile(ctx, raw)
	case "cloud.save_profile":
		return handleCloudSaveProfile(ctx, raw)
	case "cloud.preview_restore":
		return handleCloudPreviewRestore(ctx, raw)

	case "source.preview_url":
		return handleSourcePreviewURL(ctx, raw)
	case "source.preview_bytes":
		return handleSourcePreviewBytes(raw)
	case "source.search":
		return handleSourceSearch(ctx, raw)
	case "source.resolve":
		return handleSourceResolve(ctx, raw)
	case "source.resolve_download":
		return handleSourceResolveDownload(ctx, raw)
	case "source.status":
		return handleSourceStatus(raw)
	case "source.reset_status":
		sourceSets.forgive()
		return map[string]bool{"reset": true}, nil
	case "source.lyrics":
		return handleSourceLyrics(ctx, raw)

	case "download.safe_filename":
		return handleDownloadSafeFilename(raw)
	case "download.validate_header":
		return handleDownloadValidateHeader(raw)
	case "playlist.export":
		return handlePlaylistExport(raw)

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
		Text        string `json:"text"`
		LRC         string `json:"lrc"`
		Translation string `json:"translation"`
		YRC         string `json:"yrc"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("歌词参数解析失败")
	}
	// Text is lyrics of an unknown kind, as a file or a source gives them: what
	// kind is told here only. The parts of a source that sends them apart
	// are put together by Build.
	var lines []lyrics.Line
	if req.Text != "" {
		lines = lyrics.FromText(req.Text)
	} else {
		lines = lyrics.Build(req.LRC, req.Translation, req.YRC)
	}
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
	return map[string]any{"lines": out, "plain": lyrics.IsPlain(lines)}, nil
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
		return nil, connectAdvice(req.Invite, err)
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
		return nil, connectAdvice(req.Base, err)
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

func handleCloudExchangeExtras(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device  deviceDTO                `json:"device"`
		After   int64                    `json:"after"`
		Items   []privatecloud.ExtraItem `json:"items"`
		Cursors map[string]int64         `json:"cursors"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("扩展同步参数解析失败")
	}
	res, err := syncclient.ExchangeExtrasSince(ctx, req.Device.toDevice(), req.After, req.Items, req.Cursors)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"supported":   res.Supported,
		"after":       res.After,
		"history":     res.History,
		"progress":    res.Progress,
		"queue":       res.Queue,
		"lyricOffset": res.LyricOffset,
		"origin":      res.Origin,
	}, nil
}

func handleCloudLoadProfile(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("个人配置参数解析失败")
	}
	profile, err := req.Device.toDevice().LoadProfile(ctx)
	if err != nil {
		if errors.Is(err, privatecloud.ErrProfileUnsupported) {
			return map[string]any{"supported": false}, nil
		}
		return nil, err
	}
	return map[string]any{
		"supported": true,
		"profile":   profile,
	}, nil
}

func handleCloudSaveProfile(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device  deviceDTO            `json:"device"`
		Profile privatecloud.Profile `json:"profile"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("个人配置保存参数解析失败")
	}
	saved, err := req.Device.toDevice().SaveProfile(ctx, req.Profile)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"supported": true,
		"profile":   saved,
	}, nil
}

func handleCloudPreviewRestore(ctx context.Context, raw []byte) (any, error) {
	var req struct {
		Device deviceDTO `json:"device"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("恢复预览参数解析失败")
	}
	snap, err := syncclient.ReadRestoreSnapshot(ctx, req.Device.toDevice(), nil)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"library":       snap.Library,
		"extraFailed":   snap.ExtraFailed,
		"profileFailed": snap.ProfileFailed,
		"extras": map[string]any{
			"supported":   snap.Extra.Supported,
			"after":       snap.Extra.After,
			"history":     snap.Extra.History,
			"progress":    snap.Extra.Progress,
			"queue":       snap.Extra.Queue,
			"lyricOffset": snap.Extra.LyricOffset,
		},
		"profile": snap.Profile,
	}, nil
}

// --- Download Helpers ---

func handleDownloadSafeFilename(raw []byte) (any, error) {
	var req struct {
		Title  string `json:"title"`
		Artist string `json:"artist"`
		Album  string `json:"album"`
		Ext    string `json:"ext"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("文件名参数解析失败")
	}
	ext := strings.TrimSpace(strings.TrimPrefix(req.Ext, "."))
	if ext == "" {
		ext = "mp3"
	}
	tr := model.Track{
		Name:  strings.TrimSpace(req.Title),
		Album: model.Album{Name: strings.TrimSpace(req.Album)},
	}
	if a := strings.TrimSpace(req.Artist); a != "" {
		tr.Artists = []model.Artist{{Name: a}}
	}
	name := download.FileName(tr, ext)
	return map[string]string{"filename": name}, nil
}

func detectAudioHeader(head []byte) (bool, string, string) {
	if len(head) < 4 {
		return false, "", "文件过小，不是有效音频"
	}
	trimmed := bytes.TrimSpace(head)
	if len(trimmed) > 0 {
		low := bytes.ToLower(trimmed)
		if bytes.HasPrefix(low, []byte("<!doctype")) ||
			bytes.HasPrefix(low, []byte("<html")) ||
			bytes.HasPrefix(low, []byte("<?xml")) ||
			bytes.HasPrefix(low, []byte("{")) ||
			bytes.HasPrefix(low, []byte("[")) {
			return false, "", "返回内容为网页或接口错误，不是音频文件"
		}
	}
	switch {
	case bytes.HasPrefix(head, []byte("fLaC")):
		return true, "FLAC", ""
	case len(head) >= 12 && bytes.HasPrefix(head, []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WAVE")):
		return true, "WAV", ""
	case bytes.HasPrefix(head, []byte("ID3")):
		return true, "MP3", ""
	case head[0] == 0xFF && (head[1]&0xE0) == 0xE0:
		return true, "MP3", ""
	case len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		return true, "M4A", ""
	case bytes.HasPrefix(head, []byte("OggS")):
		return true, "OGG", ""
	case bytes.HasPrefix(head, []byte("MAC ")):
		return true, "APE", ""
	case bytes.HasPrefix(head, []byte("DSD ")):
		return true, "DSF", ""
	case bytes.HasPrefix(head, []byte("FRM8")):
		return true, "DFF", ""
	case len(head) >= 12 && bytes.HasPrefix(head, []byte("FORM")) && bytes.Equal(head[8:12], []byte("AIFF")):
		return true, "AIFF", ""
	default:
		return false, "", "未识别的音频文件头，可能不是有效音频"
	}
}

func handleDownloadValidateHeader(raw []byte) (any, error) {
	var req struct {
		HeaderBase64 string `json:"headerBase64"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("音频头校验参数解析失败")
	}
	head, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.HeaderBase64))
	if err != nil {
		return nil, errors.New("音频头数据编码无效")
	}
	valid, format, reason := detectAudioHeader(head)
	return map[string]any{
		"valid":  valid,
		"format": format,
		"reason": reason,
	}, nil
}
