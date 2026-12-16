package netease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The public NetEase Cloud Music API, as the web player calls it, without
// an account: what anyone may listen to.

var apiBase string // Legacy requests have no base URL in Cloudy Music.

const UserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"

var httpClient = &http.Client{Timeout: 20 * time.Second}

type Artist struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Album struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	PicURL string `json:"picUrl"`
	// Mark is NetEase's flags of the album; markExplicit among them. The
	// lists of an artist's albums carry it, an album's own page often 0.
	Mark int64 `json:"mark,omitempty"`
	// TagArtist is the album artist a file's tags name (TPE2, ALBUMARTIST),
	// for files only: it keeps an album of songs with guests one (#347).
	TagArtist string `json:"tagArtist,omitempty"`
}

// markExplicit is the flag of mark NetEase sets on a song, or an album, of
// explicit content: the clean version of the same album has it not (#87).
const markExplicit = 1 << 20

// Explicit reports whether NetEase marks the album explicit.
func (al *Album) Explicit() bool { return al.Mark&markExplicit != 0 }

type Track struct {
	SourceKey    string                   `json:"sourceKey,omitempty"`
	Candidates   []customsource.Candidate `json:"candidates,omitempty"`
	PinnedSource string                   `json:"pinnedSource,omitempty"`
	CustomLyrics string                   `json:"customLyrics,omitempty"`
	SourceID     string                   `json:"sourceId,omitempty"`
	Downloadable bool                     `json:"downloadable,omitempty"`
	ID           int64                    `json:"id"`
	Name         string                   `json:"name"`
	Artists      []Artist                 `json:"ar"`
	Album        Album                    `json:"al"`
	Duration     int64                    `json:"dt"` // milliseconds
	Fee          int                      `json:"fee"`
	// Mark is NetEase's flags of the song, a 64-bit number; markExplicit
	// among them.
	Mark int64 `json:"mark,omitempty"`
	// No and Cd are where the track sits in its album: its number, and
	// the disc's; 0 where unknown.
	No    Num      `json:"no,omitempty"`
	Cd    Num      `json:"cd,omitempty"`
	Alias []string `json:"alia"`
	// Reason says why a daily recommendation was picked.
	Reason string `json:"reason"`
	// Privilege is what the listener may do with the track, if known.
	Privilege *Privilege `json:"privilege"`
	// A podcast's episode plays as a track of its audio, ID, with the
	// episode's ProgramID, the PodcastID it is in, and what it is about.
	ProgramID   int64  `json:"programId,omitempty"`
	PodcastID   int64  `json:"podcastId,omitempty"`
	Description string `json:"description,omitempty"`
	// LocalPath is where a downloaded or otherwise local song is, rather
	// than streamed from NetEase: its cover is a file too, in PicURL.
	LocalPath string `json:"localPath,omitempty"`
	// Origin is the song this one covers, where NetEase knows it (#484).
	Origin *struct {
		ID int64 `json:"songId"`
	} `json:"originSongSimpleData,omitempty"`
}

// Privilege is what NetEase lets the listener signed in, or nobody, do
// with a track.
type Privilege struct {
	ID int64 `json:"id"`
	St int   `json:"st"` // below 0: taken down
	Pl int   `json:"pl"` // the best bit rate the listener may play; 0 for none
	// Cs is whether the listener uploaded the track to their cloud drive,
	// which they play from whatever its rights.
	Cs bool `json:"cs"`
}

// withPrivileges gives tracks their privileges, matched by ID.
func withPrivileges(tracks []Track, privileges []Privilege) {
	byID := make(map[int64]*Privilege, len(privileges))
	for i := range privileges {
		byID[privileges[i].ID] = &privileges[i]
	}
	for i := range tracks {
		if p := byID[tracks[i].ID]; p != nil {
			tracks[i].Privilege = p
		}
	}
}

// Explicit reports whether NetEase marks the song explicit (#87).
func (t *Track) Explicit() bool { return t.Mark&markExplicit != 0 }

// ArtistNames joins the track's artists as the credits read.
func (t *Track) ArtistNames() string {
	names := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// Playable reports whether the listener can play the whole track: as their
// privilege says, or else as its fee does for anyone, VIP songs (1) and
// paid albums (4) giving only a preview.
func (t *Track) Playable() bool {
	if t.ProgramID > 0 {
		// An episode's audio has no privilege: whether it streams, as a
		// paid one bought, is up to its stream.
		return true
	}
	if t.Privilege != nil {
		if t.Privilege.Cs {
			return true
		}
		return t.Privilege.St >= 0 && t.Privilege.Pl > 0
	}
	return t.Fee != 1 && t.Fee != 4
}

func (t *Track) Length() time.Duration { return time.Duration(t.Duration) * time.Millisecond }

// URL is the track's page on the NetEase website.
func (t *Track) URL() string {
	if t.ProgramID > 0 {
		return apiBase + "/program?id=" + strconv.FormatInt(t.ProgramID, 10)
	}
	return apiBase + "/song?id=" + strconv.FormatInt(t.ID, 10)
}

// Thread names the track's comments, and what NetEase likes it by, for an
// episode: the episode's, not its audio's.
func (t *Track) Thread() string {
	if t.ProgramID > 0 {
		return programThread(t.ProgramID)
	}
	return "R_SO_4_" + strconv.FormatInt(t.ID, 10)
}

type Playlist struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	CoverURL    string  `json:"coverImgUrl"`
	PicURL      string  `json:"picUrl"`
	Description string  `json:"description"`
	PlayCount   float64 `json:"playCount"`
	TrackCount  int     `json:"trackCount"`
	UpdateFreq  string  `json:"updateFrequency"`
	SpecialType int     `json:"specialType"` // 5: the listener's liked songs
	Privacy     int     `json:"privacy"`     // 10: only its creator sees it
	Subscribed  bool    `json:"subscribed"`  // the listener saved it
	// How many saved it, commented on it and shared it, on its page.
	SubscribedCount int `json:"subscribedCount"`
	CommentCount    int `json:"commentCount"`
	ShareCount      int `json:"shareCount"`
	Creator         struct {
		UserID   int64  `json:"userId"`
		Nickname string `json:"nickname"`
	} `json:"creator"`
	Tracks   []Track `json:"tracks"`
	TrackIDs []struct {
		ID int64 `json:"id"`
	} `json:"trackIds"`
	// Preview holds a chart's top songs, as its card shows them.
	Preview []ChartLine `json:"-"`
}

// ChartLine is a song at the top of a chart: its name and its artist.
type ChartLine struct {
	First  string `json:"first"`
	Second string `json:"second"`
}

// PlaylistCover, if set, gives the cover the listener chose in Cloudy for
// the playlist with id, or "" for its own.
var PlaylistCover func(id int64) string

func (p *Playlist) Cover() string {
	if PlaylistCover != nil {
		if own := PlaylistCover(p.ID); own != "" {
			return own
		}
	}
	if p.CoverURL != "" {
		return p.CoverURL
	}
	return p.PicURL
}

// URL is the playlist's page on the NetEase site.
func (p *Playlist) URL() string {
	return apiBase + "/playlist?id=" + strconv.FormatInt(p.ID, 10)
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Msg     string `json:"msg"`
}

func get(path string, query url.Values, out any) error {
	return getContext(context.Background(), path, query, out)
}

func getContext(ctx context.Context, path string, query url.Values, out any) error {
	u := apiBase + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	return do(req, out)
}

func post(path string, form url.Values, out any) error {
	req, err := http.NewRequest("POST", apiBase+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return do(req, out)
}

func do(req *http.Request, out any) error {
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", apiBase+"/")
	start := time.Now()
	res, err := httpClient.Do(req)
	if err != nil {
		diagReply(req.Method, req.URL.Path, start, nil, nil, err)
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		diagReply(req.Method, req.URL.Path, start, nil, nil, err)
		return err
	}
	var status apiError
	if err := json.Unmarshal(body, &status); err != nil {
		diagReply(req.Method, req.URL.Path, start, res, nil, fmt.Errorf("http %d, not JSON: %q", res.StatusCode, diagPrefix(body)))
		return fmt.Errorf("netease: %s: %w", req.URL.Path, err)
	}
	diagReply(req.Method, req.URL.Path, start, res, &status, nil)
	for _, c := range res.Cookies() {
		if c.Name == "MUSIC_U" {
			diagf("session now %s", diagSession())
			break
		}
	}
	if status.Code != 200 {
		msg := status.Message
		if msg == "" {
			msg = status.Msg
		}
		return fmt.Errorf("netease: %s: code %d %s", req.URL.Path, status.Code, msg)
	}
	return json.Unmarshal(body, out)
}

// FeaturedPlaylists returns the playlists the home page recommends.
func FeaturedPlaylists(limit int) ([]Playlist, error) {
	var res struct {
		Result []Playlist `json:"result"`
	}
	err := get("/api/personalized/playlist", url.Values{"limit": {strconv.Itoa(limit)}}, &res)
	return res.Result, err
}

// DailySongs returns the day's recommended songs: chosen for the listener
// once signed in, and what many listen to before.
func DailySongs() ([]Track, error) {
	var res struct {
		Data struct {
			DailySongs []Track `json:"dailySongs"`
		} `json:"data"`
	}
	if err := get("/api/v3/discovery/recommend/songs", nil, &res); err != nil {
		return nil, err
	}
	// They come without privileges: the songs' details have them.
	songs := res.Data.DailySongs
	detailPrivileges(songs)
	return songs, nil
}

// songDetails is SongDetails, through a variable so tests can answer
// without the eapi, which they cannot reach.
var songDetails = SongDetails

// detailPrivileges gives songs the privileges their details carry for the
// listener, which are right where other lists have none, or wrong ones.
func detailPrivileges(songs []Track) {
	ids := make([]int64, len(songs))
	for i := range songs {
		ids[i] = songs[i].ID
	}
	details, _ := songDetails(ids) // as many as came
	var privileges []Privilege
	for _, d := range details {
		if d.Privilege != nil {
			privileges = append(privileges, *d.Privilege)
		}
	}
	withPrivileges(songs, privileges)
}

// Charts returns the charts, each with its top three songs.
func Charts() ([]Playlist, error) {
	var res struct {
		List []struct {
			Playlist
			Tracks []ChartLine `json:"tracks"`
		} `json:"list"`
	}
	if err := get("/api/toplist/detail", nil, &res); err != nil {
		return nil, err
	}
	out := make([]Playlist, len(res.List))
	for i, l := range res.List {
		out[i] = l.Playlist
		out[i].Tracks = nil
		out[i].Preview = l.Tracks
	}
	return out, nil
}

// playlistTrackLimit is far above what an ordinary listener keeps in one
// playlist; NetEase itself may still cap a list below it.
const playlistTrackLimit = 10000

// PlaylistSummary returns a playlist without its tracks: its name, cover
// and who made it.
func PlaylistSummary(id int64) (*Playlist, error) {
	var res struct {
		Playlist Playlist `json:"playlist"`
	}
	q := url.Values{"id": {strconv.FormatInt(id, 10)}, "n": {"0"}}
	if err := get("/api/v6/playlist/detail", q, &res); err != nil {
		return nil, err
	}
	res.Playlist.Tracks = nil
	return &res.Playlist, nil
}

// PlaylistDetail returns a playlist with up to playlistTrackLimit of its
// tracks.
func PlaylistDetail(id int64) (*Playlist, error) {
	var res struct {
		Playlist   Playlist    `json:"playlist"`
		Privileges []Privilege `json:"privileges"`
	}
	q := url.Values{"id": {strconv.FormatInt(id, 10)}, "n": {strconv.Itoa(playlistTrackLimit)}}
	if err := get("/api/v6/playlist/detail", q, &res); err != nil {
		return nil, err
	}
	p := &res.Playlist
	withPrivileges(p.Tracks, res.Privileges)
	// Its privileges mark VIP songs as taken down that a subscriber may
	// play, as Stan's: the songs' details say right. Long playlists list
	// only their first tracks in full, the rest by id: one round of
	// details, its batches side by side, does both.
	ids := make([]int64, len(p.Tracks))
	for i := range p.Tracks {
		ids[i] = p.Tracks[i].ID
	}
	if len(p.Tracks) < len(p.TrackIDs) {
		for _, t := range p.TrackIDs[len(p.Tracks):min(len(p.TrackIDs), playlistTrackLimit)] {
			ids = append(ids, t.ID)
		}
	}
	details, _ := SongDetails(ids)
	var privileges []Privilege
	for _, d := range details {
		if d.Privilege != nil {
			privileges = append(privileges, *d.Privilege)
		}
	}
	withPrivileges(p.Tracks, privileges)
	// Those that came of the rest, as many as did: a batch that failed
	// leaves its songs out, not all of them.
	listed := make(map[int64]bool, len(p.Tracks))
	for _, t := range p.Tracks {
		listed[t.ID] = true
	}
	for _, d := range details {
		if !listed[d.ID] {
			listed[d.ID] = true
			p.Tracks = append(p.Tracks, d)
		}
	}
	return p, nil
}

// SongDetails returns the tracks of ids, in their order. It goes through
// the eapi: the web API's privileges call some VIP songs taken down for
// subscribers, whom the eapi streams them to. Batches go a few at a time;
// one that fails leaves its songs out of those returned, with its error.
func SongDetails(ids []int64) ([]Track, error) {
	var batches [][]int64
	for len(ids) > 0 {
		batch := ids[:min(len(ids), songDetailBatch)]
		ids = ids[len(batch):]
		batches = append(batches, batch)
	}
	got := make([][]Track, len(batches))
	errs := make([]error, len(batches))
	var wg sync.WaitGroup
	slots := make(chan struct{}, songDetailsAtOnce)
	for i, batch := range batches {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			got[i], errs[i] = songDetailBatchOf(batch)
		}()
	}
	wg.Wait()
	var out []Track
	for i := range batches {
		out = append(out, got[i]...)
	}
	return out, errors.Join(errs...)
}

// songDetailBatch is how many songs one request of details asks for, and
// songDetailsAtOnce how many such requests go at once.
const (
	songDetailBatch   = 400
	songDetailsAtOnce = 4
)

// songDetailBatchOf returns the details of one batch of ids.
func songDetailBatchOf(batch []int64) ([]Track, error) {
	c := make([]map[string]int64, len(batch))
	for i, id := range batch {
		c[i] = map[string]int64{"id": id}
	}
	b, _ := json.Marshal(c)
	var res struct {
		Code       int         `json:"code"`
		Songs      []Track     `json:"songs"`
		Privileges []Privilege `json:"privileges"`
	}
	if err := eapiPost("/api/v3/song/detail", map[string]any{"c": string(b)}, &res); err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("netease: song detail: code %d", res.Code)
	}
	withPrivileges(res.Songs, res.Privileges)
	return res.Songs, nil
}

// ArtistProfile is who an artist is, as their page shows them, with the
// songs they are best known for.
type ArtistProfile struct {
	Artist
	Avatar    string   `json:"img1v1Url"` // square
	PicURL    string   `json:"picUrl"`    // wide
	Alias     []string `json:"alias"`
	Trans     string   `json:"trans"`
	BriefDesc string   `json:"briefDesc"`
	MusicSize int      `json:"musicSize"`
	AlbumSize int      `json:"albumSize"`
	Followed  bool     `json:"followed"` // by the listener signed in
	// AccountID is the artist's own account, which posts their events, or 0.
	AccountID int64   `json:"accountId"`
	Songs     []Track `json:"-"`
}

// ArtistDetail returns an artist with their 50 most popular songs.
func ArtistDetail(id int64) (*ArtistProfile, error) {
	var res struct {
		Artist   ArtistProfile `json:"artist"`
		HotSongs []Track       `json:"hotSongs"`
	}
	if err := get("/api/v1/artist/"+strconv.FormatInt(id, 10), nil, &res); err != nil {
		return nil, err
	}
	ar := &res.Artist
	ar.Songs = res.HotSongs
	detailPrivileges(ar.Songs)
	return ar, nil
}

// ArtistLatestSongs returns up to limit of an artist's songs, the newest
// first, after the first offset of them, whether more follow, and how many
// they have in all, 0 when NetEase does not say.
func ArtistLatestSongs(id int64, limit, offset int) ([]Track, bool, int, error) {
	var res struct {
		Songs []struct {
			ID int64 `json:"id"`
		} `json:"songs"`
		More  bool `json:"more"`
		Total int  `json:"total"`
	}
	form := url.Values{"id": {strconv.FormatInt(id, 10)}, "order": {"time"}, "limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
	if err := post("/api/v1/artist/songs", form, &res); err != nil {
		return nil, false, 0, err
	}
	more := len(res.Songs) > 0 && (res.More || offset+len(res.Songs) < res.Total)
	// Some artists' songs come in the old shape (artists, album, duration)
	// that Track doesn't read: their details have them in the new one, as
	// the listener's privileges.
	ids := make([]int64, len(res.Songs))
	for i, s := range res.Songs {
		ids[i] = s.ID
	}
	songs, err := SongDetails(ids)
	return songs, more, res.Total, err
}

var ErrUnavailable = errors.New("this song isn't available to stream")

// ErrNoCopyright is ErrUnavailable for a song NetEase has no rights to,
// which no account plays.
var ErrNoCopyright = fmt.Errorf("%w: no copyright", ErrUnavailable)

// StreamError means the address request failed, not that the song cannot play.
type StreamError struct {
	Code  int
	Cause error
	// Song is set when the service answered for the song itself, with no
	// address and no reason: a few retries may get one, endless retries
	// leave the listener stuck on it.
	Song bool
}

func (e *StreamError) Error() string {
	if e.Cause != nil {
		return "获取播放地址失败：" + e.Cause.Error()
	}
	if e.Code == 0 || e.Code == 200 {
		return "暂未获取到播放地址"
	}
	return fmt.Sprintf("获取播放地址失败（%d）", e.Code)
}

func (e *StreamError) Unwrap() error { return e.Cause }

// Stream is where a track streams from, and what it is.
type Stream struct {
	SourceName    string `json:"-"`
	SourceQuality string `json:"-"`
	URL           string `json:"-"`
	// Path is the file the song plays from, a downloaded or the
	// listener's own, or "" for a stream of NetEase's.
	Path string `json:"-"`
	Size int64  `json:"size"` // in bytes
	// Type is the format: mp3, or flac for the lossless levels.
	Type string `json:"type"`
	// Level is the level served, which may be below the one asked for.
	Level string `json:"level"`
	// Gain is how many dB to change the track by to sound as loud as
	// others, and Peak its loudest sample, 1 at full scale, or 0 if
	// unknown.
	Gain float64 `json:"gain"`
	Peak float64 `json:"peak"`
}

// Levels are the stream levels, from the lowest.
var Levels = []string{"standard", "higher", "exhigh", "lossless", "hires", "jymaster"}

// Lossless reports whether level streams FLAC.
func Lossless(level string) bool {
	return level == "lossless" || level == "hires" || level == "jymaster"
}

// StreamTypes are the types of audio the player takes from NetEase: MP3,
// FLAC and the cloud drive's WAV (#54) at any level; AAC, in an M4A or
// bare, and WMA, which listeners upload to the cloud drive (#88), below
// lossless only, as a song of the catalog asked for losslessly is better
// heard as the exhigh MP3 than as the M4A it is sometimes answered with.
var StreamTypes = []string{"mp3", "flac", "wav", "m4a", "aac", "wma"}

// UnsupportedFormatError describes an audio type the player cannot open.
type UnsupportedFormatError struct{ Type string }

func (e *UnsupportedFormatError) Error() string { return "unsupported format " + e.Type }

// Older player and download call sites must never resolve an unscoped
// numeric ID. Only a user-configured customsource may supply a stream.
func SongURLContext(ctx context.Context, _ int64, _ string) (*Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, ErrUnavailable
}

// Lyrics returns a track's timed lyrics, their translation if any, and
// its word-timed lyrics (YRC) where NetEase has them, which only the
// desktop client's API serves. The web API answers some songs with no
// lyrics that the desktop client's has: their lines come from it then.
func Lyrics(id int64) (lrc, translation, yrc string, err error) {
	t, err := LyricsWithRoman(id)
	return t.LRC, t.Translation, t.YRC, err
}

// LyricTexts are what Lyrics returns, and the romanization of the lines,
// an LRC, where NetEase has one: Japanese, Korean and the like read out in
// Latin letters, syllable by syllable.
type LyricTexts struct {
	LRC, Translation, YRC, Roman string
}

// Legacy numeric IDs have no lyric service. Use local or configured lyrics.
func LyricsWithRoman(int64) (LyricTexts, error) { return LyricTexts{}, errNoCatalog }

// Sized asks the image CDN for a picture of n×n pixels. A local cover is
// marked with the size wanted (LocalSize), which the cover cache makes it
// down to: a song's embedded cover is often thousands of pixels, decoded
// whole for a row's 40 (the local music stuttered, a viewer, 1.3.1).
func Sized(pic string, n int) string {
	if pic == "" {
		return ""
	}
	if !strings.HasPrefix(pic, "http://") && !strings.HasPrefix(pic, "https://") {
		if _, ok := localPath(pic); ok && n > 0 {
			return fmt.Sprintf("%s%s%d", pic, localSizeMark, n)
		}
		return pic
	}
	if IndependentCover != nil {
		return pic
	}
	pic = strings.Replace(pic, "http://", "https://", 1)
	return fmt.Sprintf("%s?param=%dy%d", pic, n, n)
}

// localSizeMark parts a local cover's path from the size Sized asked for,
// which no path holds.
const localSizeMark = "\x00px="

// LocalSize returns the local cover raw names and the size Sized asked
// for it at, or 0 when raw is no local cover of a size.
func LocalSize(raw string) (string, int) {
	path, size, ok := strings.Cut(raw, localSizeMark)
	if !ok {
		return raw, 0
	}
	n, _ := strconv.Atoi(size)
	return path, n
}

// Fetch returns what is at raw, a cover the image CDN serves or a local
// file, whole, whatever the size Sized asked for.
func Fetch(raw string) ([]byte, error) {
	return FetchLimited(raw, 0)
}

var errFetchTooLarge = errors.New("image exceeds byte limit")

// IndependentCover is installed at startup. Custom covers use their original
// (possibly signed) URL and a client separate from the account cookie jar.
var IndependentCover func(string, int64) ([]byte, error)

// FetchLimited uses the same cover source as Fetch with an optional byte
// limit. A non-positive limit leaves the read unbounded.
func FetchLimited(raw string, limit int64) ([]byte, error) {
	raw, _ = LocalSize(raw)
	if path, ok := localPath(raw); ok {
		if limit <= 0 {
			return os.ReadFile(path)
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		return readImageBytes(file, limit)
	}
	if IndependentCover != nil {
		return IndependentCover(raw, limit)
	}
	req, err := http.NewRequest("GET", raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	if limit > 0 && res.ContentLength > limit {
		return nil, errFetchTooLarge
	}
	return readImageBytes(res.Body, limit)
}

func readImageBytes(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		return io.ReadAll(r)
	}
	data, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) == limit {
		var extra [1]byte
		if _, err := io.ReadFull(r, extra[:]); err == nil {
			return nil, errFetchTooLarge
		} else if err != io.EOF {
			return nil, err
		}
	}
	return data, nil
}

// localPath returns the file raw names, if it names one rather than a
// picture on the image CDN.
func localPath(raw string) (string, bool) {
	if strings.HasPrefix(raw, "file://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", false
		}
		path := u.Path
		if runtime.GOOS == "windows" {
			path = strings.TrimPrefix(path, "/")
		}
		return filepath.FromSlash(path), true
	}
	if strings.Contains(raw, "://") {
		return "", false
	}
	return raw, filepath.IsAbs(raw)
}
