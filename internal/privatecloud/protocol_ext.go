package privatecloud

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	CapOrderV1  = "order-v1"
	CapExtrasV1 = "extras-v1"
)

// OrderSong identifies a track inside a playlist order vector without carrying
// mutable display metadata or device-local paths.
type OrderSong struct {
	Source string `json:"source"`
	Key    string `json:"key"`
}

// OrderUpdate submits a local playlist order snapshot to the server.
type OrderUpdate struct {
	ID          string      `json:"id"`
	List        string      `json:"list"`
	BaseVersion int64       `json:"baseVersion"`
	Songs       []OrderSong `json:"songs"`
}

// OrderRecord is the server's authoritative order snapshot for one playlist.
type OrderRecord struct {
	List      string      `json:"list"`
	Version   int64       `json:"version"`
	UpdatedAt int64       `json:"updatedAt"`
	Songs     []OrderSong `json:"songs"`
}

// OrderBatch exchanges playlist track order updates since After.
type OrderBatch struct {
	After   int64         `json:"after"`
	Updates []OrderUpdate `json:"updates,omitempty"`
	Records []OrderRecord `json:"records,omitempty"`
}

// Validate reports why the song cannot be part of a playlist order.
func (s OrderSong) Validate() error { return validSongKey(s.Source, s.Key) }

func validSongKey(source, key string) error {
	if source == "" || key == "" {
		return errors.New("曲目缺少来源标识或来源内键")
	}
	if len(source) > 128 || len(key) > 512 {
		return errors.New("来源标识或曲目键过长")
	}
	if devicePath(source) || devicePath(key) || strings.ContainsAny(source+key, "?\\#") || strings.Contains(source+key, "://") {
		return errors.New("来源标识含有不支持的字符")
	}
	for _, v := range []string{source, key} {
		if !utf8.ValidString(v) || strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0 {
			return errors.New("来源键含控制字符")
		}
	}
	return nil
}

// Validate checks a playlist order update before queueing or storing.
func (u OrderUpdate) Validate() error {
	if !validID(u.ID) {
		return errors.New("排序操作 ID 无效")
	}
	if u.List != "likes" && !validID(u.List) {
		return errors.New("歌单 ID 无效")
	}
	if u.BaseVersion < 0 || len(u.Songs) > 50000 {
		return errors.New("排序数据超出范围")
	}
	seen := make(map[OrderSong]struct{}, len(u.Songs))
	for _, s := range u.Songs {
		if err := validSongKey(s.Source, s.Key); err != nil {
			return err
		}
		if _, dup := seen[s]; dup {
			return errors.New("排序列表中存在重复曲目")
		}
		seen[s] = struct{}{}
	}
	return nil
}

// ExtraItem carries one opt-in user state item (history, progress, queue, lyric_offset).
// Audio files, local file paths, source credentials, and temp URLs are forbidden.
type ExtraItem struct {
	Kind      string          `json:"kind"`
	Version   int64           `json:"version"`
	UpdatedAt int64           `json:"updatedAt"`
	Clear     bool            `json:"clear,omitempty"`
	Payload   json.RawMessage `json:"payload"`
	// Age and Own are set in replies only: how many seconds ago the server
	// took this item, and whether this very device had sent it. Devices compare
	// ages instead of their clocks, which may be wrong.
	Age int64 `json:"age,omitempty"`
	Own bool  `json:"own,omitempty"`
}

type ExtrasBatch struct {
	After int64       `json:"after"`
	Items []ExtraItem `json:"items,omitempty"`
}

type ProgressExtra struct {
	Song       Song   `json:"song"`
	PositionMS int64  `json:"positionMs"`
	UpdatedAt  int64  `json:"updatedAt"`
	DeviceName string `json:"deviceName,omitempty"`
}

type HistoryExtra struct {
	Songs     []Song `json:"songs"`
	UpdatedAt int64  `json:"updatedAt"`
}

type QueueExtra struct {
	Songs      []Song `json:"songs"`
	Index      int    `json:"index"`
	PositionMS int64  `json:"positionMs"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type LyricOffsetExtra struct {
	Offsets   map[string]int `json:"offsets"`
	UpdatedAt int64          `json:"updatedAt"`
}

// PlaylistImportEntry is one original row of an imported playlist manifest.
// Only the original input identity is carried: match state, choices, lock
// flags and local paths stay on the device that owns them.
type PlaylistImportEntry struct {
	Pos        int      `json:"pos"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists,omitempty"`
	Album      string   `json:"album,omitempty"`
	DurationMS int64    `json:"durationMs,omitempty"`
	SourceID   string   `json:"sourceId,omitempty"`
	SourceKey  string   `json:"sourceKey,omitempty"`
}

// PlaylistImportList is the original entry list of one imported playlist.
type PlaylistImportList struct {
	Kind     string `json:"kind,omitempty"`
	Platform string `json:"platform,omitempty"`
	OriginID string `json:"originId,omitempty"`
	// Rev is the per-list content revision (bumped by every local content
	// change), Hash is the sha256 hex of the canonical entry list. Higher Rev
	// wins; equal Rev with a different Hash is a conflict kept local.
	Rev     int64                 `json:"rev,omitempty"`
	Hash    string                `json:"hash,omitempty"`
	Entries []PlaylistImportEntry `json:"entries"`
}

// PlaylistImportExtra lets a paired device rebuild the import rows of a
// playlist that crossed the cloud song list (which cannot carry duplicates).
// Lists is keyed by the cloud playlist id (48 hex) or "likes".
type PlaylistImportExtra struct {
	Lists     map[string]PlaylistImportList `json:"lists"`
	UpdatedAt int64                         `json:"updatedAt"`
}

const (
	playlistImportExtraMaxEntries = 20000
	playlistImportExtraMaxLists   = 2000
	playlistImportExtraMaxDecoded = 1 << 20
	playlistImportExtraMaxTitle   = 1024
	playlistImportExtraMaxArtist  = 256
	playlistImportExtraMaxAlbum   = 1024
	playlistImportExtraMaxArtists = 64
)

type playlistImportExtraEnvelope struct {
	Data string `json:"data"`
}

// EncodePlaylistImportExtra encodes the manifest as {"data":"<base64(gzip(json))>"}.
// The "data" string only contains the base64 alphabet, so the raw payload
// cannot carry "://" or Windows path separators.
func EncodePlaylistImportExtra(v PlaylistImportExtra) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return json.Marshal(playlistImportExtraEnvelope{Data: base64.StdEncoding.EncodeToString(buf.Bytes())})
}

func playlistImportExtraText(v string, max int) bool {
	if len(v) > max || !utf8.ValidString(v) || devicePath(v) || strings.Contains(v, "://") || strings.Contains(v, "\\") {
		return false
	}
	if len(v) >= 2 && v[1] == ':' {
		if c := v[0]; (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			return false
		}
	}
	return strings.IndexFunc(v, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control)
	}) < 0
}

func playlistImportHashTextOK(h string) bool {
	if len(h) > 128 {
		return false
	}
	for i := 0; i < len(h); i++ {
		c := h[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') {
			continue
		}
		return false
	}
	return true
}

func validatePlaylistImportExtra(x PlaylistImportExtra) error {
	if x.UpdatedAt < 0 || len(x.Lists) > playlistImportExtraMaxLists {
		return errors.New("导入清单超出范围")
	}
	total := 0
	for id, l := range x.Lists {
		if id != "likes" && !validID(id) {
			return errors.New("导入清单歌单 ID 无效")
		}
		if !playlistImportExtraText(l.Kind, 64) || !playlistImportExtraText(l.Platform, 64) || !playlistImportExtraText(l.OriginID, 256) {
			return errors.New("导入清单来源字段无效")
		}
		if l.Rev < 0 {
			return errors.New("导入清单修订号无效")
		}
		if !playlistImportHashTextOK(l.Hash) {
			return errors.New("导入清单内容哈希无效")
		}
		for i, e := range l.Entries {
			total++
			if total > playlistImportExtraMaxEntries {
				return errors.New("导入清单条目超出上限")
			}
			if e.Pos != i+1 {
				return errors.New("导入清单位置无效")
			}
			if !playlistImportExtraText(e.Title, playlistImportExtraMaxTitle) || !playlistImportExtraText(e.Album, playlistImportExtraMaxAlbum) {
				return errors.New("导入条目元数据无效")
			}
			if e.DurationMS < 0 || e.DurationMS > 24*60*60*1000 {
				return errors.New("导入条目的时长无效")
			}
			if len(e.Artists) > playlistImportExtraMaxArtists {
				return errors.New("导入条目歌手过多")
			}
			for _, a := range e.Artists {
				if !playlistImportExtraText(a, playlistImportExtraMaxArtist) {
					return errors.New("导入条目歌手无效")
				}
			}
			if (e.SourceID == "") != (e.SourceKey == "") {
				return errors.New("导入条目的来源键不完整")
			}
			if e.SourceID != "" && (!playlistImportExtraText(e.SourceID, 128) || !playlistImportExtraText(e.SourceKey, 512) ||
				strings.ContainsAny(e.SourceID+e.SourceKey, "?\\#")) {
				return errors.New("导入条目的来源键无效")
			}
		}
	}
	return nil
}

// DecodePlaylistImportExtra decodes and validates one playlist_import payload.
func DecodePlaylistImportExtra(payload []byte) (PlaylistImportExtra, error) {
	var env playlistImportExtraEnvelope
	d := json.NewDecoder(bytes.NewReader(payload))
	d.DisallowUnknownFields()
	if err := d.Decode(&env); err != nil || d.Decode(new(any)) != io.EOF {
		return PlaylistImportExtra{}, errors.New("导入清单格式无效")
	}
	compressed, err := base64.StdEncoding.DecodeString(env.Data)
	if err != nil {
		return PlaylistImportExtra{}, errors.New("导入清单编码无效")
	}
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return PlaylistImportExtra{}, errors.New("导入清单压缩数据无效")
	}
	defer zr.Close()
	raw, err := io.ReadAll(io.LimitReader(zr, playlistImportExtraMaxDecoded+1))
	if err != nil || len(raw) > playlistImportExtraMaxDecoded {
		return PlaylistImportExtra{}, errors.New("导入清单过大")
	}
	var out PlaylistImportExtra
	d2 := json.NewDecoder(bytes.NewReader(raw))
	d2.DisallowUnknownFields()
	if err := d2.Decode(&out); err != nil || d2.Decode(new(any)) != io.EOF {
		return PlaylistImportExtra{}, errors.New("导入清单内容无效")
	}
	if err := validatePlaylistImportExtra(out); err != nil {
		return PlaylistImportExtra{}, err
	}
	return out, nil
}

func validateExtraSong(s Song) error {
	if err := validSongKey(s.Source, s.Key); err != nil {
		return err
	}
	for _, v := range []string{s.Title, s.Artist, s.Album} {
		if !utf8.ValidString(v) || devicePath(v) || strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0 {
			return errors.New("附加曲目元数据不合法")
		}
	}
	if len(s.Title)+len(s.Artist)+len(s.Album) > 4096 || s.Duration < 0 {
		return errors.New("附加曲目元数据过长")
	}
	return nil
}

// ValidateExtra checks an optional extra sync payload so paths, media URLs, and credentials never enter the server.
func ValidateExtra(item ExtraItem) error {
	_, err := validateExtraDecoded(item)
	return err
}

func validateExtraDecoded(item ExtraItem) (*PlaylistImportExtra, error) {
	if len(item.Payload) == 0 || len(item.Payload) > 256<<10 || !utf8.Valid(item.Payload) {
		return nil, errors.New("附加同步项大小超出限制")
	}
	raw := string(item.Payload)
	if strings.Contains(raw, "://") || strings.Contains(raw, "file:/") || strings.Contains(raw, "\\\\") {
		return nil, errors.New("附加同步项禁止包含 URL 或本地路径")
	}
	dec := func(out any) error {
		d := json.NewDecoder(bytes.NewReader(item.Payload))
		d.DisallowUnknownFields()
		if err := d.Decode(out); err != nil || d.Decode(new(any)) != io.EOF {
			return errors.New("附加同步项格式无效")
		}
		return nil
	}
	switch item.Kind {
	case "progress":
		var p ProgressExtra
		if err := dec(&p); err != nil {
			return nil, err
		}
		if p.PositionMS < 0 || len(p.DeviceName) > 128 || devicePath(p.DeviceName) ||
			!utf8.ValidString(p.DeviceName) || strings.Contains(p.DeviceName, "\\") ||
			strings.IndexFunc(p.DeviceName, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0 {
			return nil, errors.New("播放进度字段无效")
		}
		return nil, validateExtraSong(p.Song)
	case "history":
		var h HistoryExtra
		if err := dec(&h); err != nil {
			return nil, err
		}
		if len(h.Songs) > 100 {
			return nil, errors.New("历史记录超出 100 条上限")
		}
		for _, s := range h.Songs {
			if err := validateExtraSong(s); err != nil {
				return nil, err
			}
		}
		return nil, nil
	case "queue":
		var q QueueExtra
		if err := dec(&q); err != nil {
			return nil, err
		}
		if len(q.Songs) > 500 || q.PositionMS < 0 || q.Index < -1 || q.Index >= max(1, len(q.Songs)) {
			return nil, errors.New("播放队列超出范围")
		}
		for _, s := range q.Songs {
			if err := validateExtraSong(s); err != nil {
				return nil, err
			}
		}
		return nil, nil
	case "lyric_offset":
		var l LyricOffsetExtra
		if err := dec(&l); err != nil {
			return nil, err
		}
		if len(l.Offsets) > 2000 {
			return nil, errors.New("歌词偏移条数超出上限")
		}
		for k, v := range l.Offsets {
			if len(k) == 0 || len(k) > 640 || devicePath(k) || strings.Contains(k, "://") || strings.Contains(k, "\\") ||
				!utf8.ValidString(k) || strings.Count(k, "\x00") > 1 ||
				strings.IndexFunc(k, func(r rune) bool { return (r != '\x00' && unicode.IsControl(r)) || unicode.In(r, unicode.Bidi_Control) }) >= 0 ||
				v < -600000 || v > 600000 {
				return nil, errors.New("歌词偏移项无效")
			}
		}
		return nil, nil
	case "playlist_import":
		decoded, err := DecodePlaylistImportExtra(item.Payload)
		if err != nil {
			return nil, err
		}
		return &decoded, nil
	default:
		return nil, errors.New("未知的附加同步类型")
	}
}

func playlistImportEqual(a, b PlaylistImportExtra) bool {
	if len(a.Lists) != len(b.Lists) {
		return false
	}
	for id, la := range a.Lists {
		lb, ok := b.Lists[id]
		if !ok || la.Kind != lb.Kind || la.Platform != lb.Platform || la.OriginID != lb.OriginID ||
			la.Rev != lb.Rev || la.Hash != lb.Hash || len(la.Entries) != len(lb.Entries) {
			return false
		}
		for i := range la.Entries {
			ea, eb := la.Entries[i], lb.Entries[i]
			if ea.Pos != eb.Pos || ea.Title != eb.Title || ea.Album != eb.Album ||
				ea.DurationMS != eb.DurationMS || ea.SourceID != eb.SourceID || ea.SourceKey != eb.SourceKey ||
				!slices.Equal(ea.Artists, eb.Artists) {
				return false
			}
		}
	}
	return true
}

func (d Device) postOptional(ctx context.Context, path string, body, out any) (bool, http.Header, error) {
	if !validBase(d.Base) || !validID(d.Token) {
		return false, nil, errors.New("无效的配对信息")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return false, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", d.Base+"/v1/"+path, bytes.NewReader(data))
	if err != nil {
		return false, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+d.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return false, nil, connectError(d.Base, err)
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return false, res.Header, nil
	}
	if res.StatusCode != 200 {
		switch res.StatusCode {
		case 400:
			return true, res.Header, fmt.Errorf("%w: 请检查本地记录", ErrInvalidChange)
		case http.StatusConflict:
			if path == "profile" {
				return true, res.Header, ErrProfileConflict
			}
			return true, res.Header, ErrCursorRollback
		case http.StatusInsufficientStorage:
			return true, res.Header, ErrStorageFull
		case 401, 403:
			return true, res.Header, fmt.Errorf("%w: 请重新配对或检查设备授权", ErrUnauthorized)
		default:
			if workersBusy(res) {
				return true, res.Header, ErrWorkersBusy
			}
			return true, res.Header, fmt.Errorf("私人云服务返回状态 %d", res.StatusCode)
		}
	}
	b, err := readReply(res.Body)
	if err != nil {
		return true, res.Header, err
	}
	return true, res.Header, json.Unmarshal(b, out)
}

// Capabilities queries supported server extensions. Old v1 servers return
// supported=false (HTTP 404) without error so callers can degrade safely.
func (d Device) Capabilities(ctx context.Context) ([]string, bool, error) {
	var reply struct {
		Capabilities []string `json:"capabilities"`
	}
	ok, _, err := d.postOptional(ctx, "capabilities", struct{}{}, &reply)
	if err != nil || !ok {
		return nil, ok, err
	}
	return reply.Capabilities, true, nil
}

// ExchangeOrder exchanges playlist order snapshots with a capable server.
// If the server is an older v1 server (HTTP 404), supported is false and err is nil.
func (d Device) ExchangeOrder(ctx context.Context, in OrderBatch) (OrderBatch, bool, error) {
	for _, update := range in.Updates {
		if err := update.Validate(); err != nil {
			return OrderBatch{}, false, fmt.Errorf("%w: %v", ErrInvalidChange, err)
		}
	}
	var out OrderBatch
	ok, _, err := d.postOptional(ctx, "order", in, &out)
	if err != nil || !ok {
		return OrderBatch{}, ok, err
	}
	if out.After < in.After {
		return OrderBatch{}, true, errors.New("排序同步版本有误")
	}
	for _, rec := range out.Records {
		if rec.List != "likes" && !validID(rec.List) {
			return OrderBatch{}, true, errors.New("排序记录歌单 ID 无效")
		}
		for _, s := range rec.Songs {
			if err := validSongKey(s.Source, s.Key); err != nil {
				return OrderBatch{}, true, err
			}
		}
	}
	return out, true, nil
}

// ExchangeExtras exchanges opt-in extra state items (history, progress, queue, lyric_offset).
// Returns supported=false, err=nil when talking to an older v1 server.
func (d Device) ExchangeExtras(ctx context.Context, in ExtrasBatch) (ExtrasBatch, bool, error) {
	for _, item := range in.Items {
		if err := ValidateExtra(item); err != nil {
			return ExtrasBatch{}, false, fmt.Errorf("%w: %v", ErrInvalidChange, err)
		}
	}
	var out ExtrasBatch
	ok, _, err := d.postOptional(ctx, "extras", in, &out)
	if err != nil || !ok {
		return ExtrasBatch{}, ok, err
	}
	if out.After < in.After {
		return ExtrasBatch{}, true, errors.New("附加同步版本有误")
	}
	for _, item := range out.Items {
		if err := ValidateExtra(item); err != nil {
			return ExtrasBatch{}, true, err
		}
	}
	return out, true, nil
}
