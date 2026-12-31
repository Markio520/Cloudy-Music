package app

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// plView is how a list of songs is looked at: what it is searched for and how
// it is sorted, for as long as its page stays open.
type plView struct {
	route       route
	query       string
	filterFocus bool
	hasFilter   bool
	sort        int
	desc        bool // the other way round: chosen again
	// What these gave last, sorting and searching a thousand songs being more
	// than a frame should do each time.
	of      *model.Track
	n       int
	asked   string
	sorted  int
	turned  bool // desc, as sorted
	tracks  []model.Track
	matched bool
	whole   []model.Track // the list searched, whose songs tracks are
	album   string        // the album chosen in the album index, by albumKey: only its songs show
	only    string        // the album the songs shown were kept to
	// groups are the albums the songs shown fall in, sorted by album; all,
	// those of every song matched, for the album index.
	groups, all []albumGroup
	// The album index: whether it is open, and what it is searched for.
	indexOpen  bool
	indexQuery string
	// backRow is the row the albums showed at the top as one opened, to go
	// back to (ui_album_open.go).
	backRow int
	// move is an album to open or close as the list builds next.
	move *albumMove
	// Cached total duration for listTools to avoid re-summing large lists every frame.
	durOf  *model.Track
	durN   int
	durVal time.Duration
	// Cached source-filtered catalog slice on pageSearch.
	catOf     *model.Track
	catN      int
	catFilter string
	catTracks []model.Track
	// Cached trackRowsGrouped index maps to avoid O(N) rebuilds per frame.
	rowsValid           bool
	rowsRoute           route
	rowsTracksOf        *model.Track
	rowsTracksN         int
	rowsGroupsOf        *albumGroup
	rowsGroupsN         int
	rowsFirstGroupStart int
	rowsLastGroupStart  int
	rowsItems           []int
	rowsTrackRow        []int
	rowsGroupRow        []int
	locatedKey          trackKey
	locatedAt           int
	located             bool
}

// albumGroup is an album's songs, together in a list sorted by album: from
// start, n of them.
type albumGroup struct {
	key                 string // albumKey of its songs
	name, artist, cover string
	id                  int64 // the album's, when the source supplies one
	artistID            int64 // the artist's, for a group of an artist's songs
	start, n            int
	length              time.Duration
}

// Where 按歌手 and 按专辑 are among plSorts: those whose songs show under
// a title for each artist or album.
const (
	sortTitle  = 1
	sortArtist = 2
	sortLength = 3
	sortAlbum  = 4
)

// artistGroups finds the artists of tracks, sorted by their first artist.
func artistGroups(tracks []model.Track) []albumGroup {
	var groups []albumGroup
	albums := map[string]bool{}
	for i := range tracks {
		t := &tracks[i]
		name := firstArtist(t)
		if name == "" {
			name = "未知歌手"
		}
		if n := len(groups); n > 0 && groups[n-1].name == name {
			g := &groups[n-1]
			g.n++
			g.length += t.Length()
			if g.cover == "" {
				g.cover = t.Album.PicURL
			}
			albums[albumKey(t)] = true
			g.artist = fmt.Sprintf("%d 张专辑", len(albums))
			continue
		}
		clear(albums)
		albums[albumKey(t)] = true
		var id int64
		if len(t.Artists) > 0 {
			id = t.Artists[0].ID
		}
		groups = append(groups, albumGroup{key: "artist\x1f" + name, name: name, artist: "1 张专辑", cover: t.Album.PicURL,
			artistID: id, start: i, n: 1, length: t.Length()})
	}
	return groups
}

// chooseSort sorts the list by the i-th of plSorts, or, sorted by it
// already, turns it round: not the list's own order, nor the albums, whose
// songs go by their numbers.
func (v *plView) chooseSort(i int) {
	v.desc = i == v.sort && !v.desc && i != 0 && i != sortAlbum
	v.sort = i
}

// sortLabel names how the list is sorted.
func (v *plView) sortLabel() string {
	if v.desc {
		return plSorts[v.sort] + " · 倒序"
	}
	return plSorts[v.sort]
}

// How a list of songs can be sorted.
var plSorts = []string{"默认排序", "按歌名", "按歌手", "按时长", "按专辑"}

// albumArtist tells apart albums of one name without an ID,
// as files of the listener's: by their artist, as albumLead names it, in
// any case. Catalog albums are told apart by their ID, and keep
// their songs of several artists together.
func albumArtist(t *model.Track) string {
	if t.Album.ID != 0 {
		return ""
	}
	return strings.ToLower(albumLead(t))
}

// albumLead is the artist of t's album: its file's album artist, or else
// the first of the artists its song names. A file names them all in one,
// "Lil Tjay / Polo G" or "Lil Tjay feat. Polo G": the songs of one album
// with guests were albums of their own (#347).
func albumLead(t *model.Track) string {
	if a := strings.TrimSpace(t.Album.TagArtist); a != "" {
		return a
	}
	if t.LocalPath != "" && len(t.Artists) > 0 && t.Artists[0].ID == 0 {
		// A tag can contain multiple artist names.
		return leadArtist(firstArtist(t))
	}
	return firstArtist(t)
}

// artistSeparators part the artists a file names in one: the first of them
// leads.
var artistSeparators = []string{" feat. ", " feat ", " ft. ", " ft ", " Feat. ", " Ft. ", " FEAT. ", "(feat.", "(ft.", "/", ";", "；", "、", ",", "，"}

// leadArtist is the first of the artists names says in one.
func leadArtist(names string) string {
	lead := names
	for _, sep := range artistSeparators {
		if i := strings.Index(lead, sep); i > 0 {
			lead = lead[:i]
		}
	}
	if lead = strings.TrimSpace(lead); lead != "" {
		return lead
	}
	return strings.TrimSpace(names)
}

// joinKnownAlbums groups files with a uniquely matching catalog album (#347).
func joinKnownAlbums(tracks []model.Track) {
	type known struct {
		id      int64
		pic     string
		artists map[string]bool
	}
	albums := map[string][]*known{}
	for i := range tracks {
		t := &tracks[i]
		if t.Album.ID == 0 || t.Album.Name == "" {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(t.Album.Name))
		var k *known
		for _, c := range albums[name] {
			if c.id == t.Album.ID {
				k = c
			}
		}
		if k == nil {
			k = &known{id: t.Album.ID, pic: t.Album.PicURL, artists: map[string]bool{}}
			albums[name] = append(albums[name], k)
		}
		k.artists[strings.ToLower(albumLead(t))] = true
		for _, ar := range t.Artists {
			k.artists[strings.ToLower(ar.Name)] = true
		}
	}
	if len(albums) == 0 {
		return
	}
	for i := range tracks {
		t := &tracks[i]
		if t.Album.ID != 0 || t.Album.Name == "" {
			continue
		}
		cands := albums[strings.ToLower(strings.TrimSpace(t.Album.Name))]
		lead := strings.ToLower(albumLead(t))
		var to *known
		for _, c := range cands {
			if c.artists[lead] {
				to = c
				break
			}
		}
		if to == nil && len(cands) == 1 && (lead == "" || lead == "未知歌手") {
			to = cands[0]
		}
		if to != nil {
			t.Album.ID = to.id
			if t.Album.PicURL == "" {
				t.Album.PicURL = to.pic
			}
		}
	}
}

// byAlbum orders songs so that each album's keep together: by the album's
// name, then which album of that name it is, and within it as the album
// numbers them (albumOrder). Songs of no album come last.
func byAlbum(x, y model.Track) int {
	if (x.Album.Name == "") != (y.Album.Name == "") {
		if x.Album.Name == "" {
			return 1
		}
		return -1
	}
	if c := strings.Compare(x.Album.Name, y.Album.Name); c != 0 {
		return c
	}
	if x.Album.ID != y.Album.ID {
		if x.Album.ID < y.Album.ID {
			return -1
		}
		return 1
	}
	if c := strings.Compare(albumArtist(&x), albumArtist(&y)); c != 0 {
		return c
	}
	return albumOrder(&x, &y)
}

// albumGroups finds the albums of tracks, sorted by byAlbum.
func albumGroups(tracks []model.Track) []albumGroup {
	var groups []albumGroup
	for i := range tracks {
		t := &tracks[i]
		if n := len(groups); n > 0 && byAlbumOnly(&tracks[groups[n-1].start], t) {
			g := &groups[n-1]
			g.n++
			g.length += t.Length()
			if g.cover == "" {
				g.cover = t.Album.PicURL
			}
			if g.artist != albumLead(t) {
				g.artist = "多位歌手"
			}
			continue
		}
		name := t.Album.Name
		if name == "" {
			name = "未知专辑"
		}
		groups = append(groups, albumGroup{key: albumKey(t), name: name, artist: albumLead(t), cover: t.Album.PicURL, id: t.Album.ID,
			start: i, n: 1, length: t.Length()})
	}
	return groups
}

// byAlbumOnly reports whether x and y are of one album.
func byAlbumOnly(x, y *model.Track) bool {
	return albumKey(x) == albumKey(y)
}

// albumKey names the album of t, as byAlbum tells albums apart.
func albumKey(t *model.Track) string {
	return fmt.Sprintf("%s\x1f%d\x1f%s", t.Album.Name, t.Album.ID, albumArtist(t))
}

// listShown returns the songs of tracks that show, in the order they show.
func (a *app) listShown(tracks []model.Track) []model.Track {
	v := &a.plView
	if v.route != a.route {
		*v = plView{route: a.route}
	}
	q := strings.ToLower(strings.TrimSpace(v.query))
	if len(tracks) == 0 || q == "" && v.sort == 0 {
		// What was sorted before goes with its groups: sorted by album
		// again, it was found here without them, and the switch and the
		// album index were gone (the user, 1.3.2-test.4).
		v.groups, v.all, v.matched = nil, nil, false
		return tracks
	}
	if v.matched && v.of == &tracks[0] && v.n == len(tracks) && v.asked == q && v.sorted == v.sort && v.turned == v.desc && v.only == v.album {
		return v.tracks
	}
	var out []model.Track
	for _, tr := range tracks {
		if q == "" || strings.Contains(trackWords(&tr), q) {
			out = append(out, tr)
		}
	}
	a.sortShown(out)
	v.groups, v.all = nil, nil
	switch {
	case v.sort == sortAlbum:
		v.all = albumGroups(out)
	case v.sort == sortArtist:
		v.all = artistGroups(out)
	}
	if v.all != nil {
		v.groups = v.all
		// Kept to the album chosen in the index, if the songs matched have it.
		if v.album != "" {
			if k := slices.IndexFunc(v.all, func(g albumGroup) bool { return g.key == v.album }); k >= 0 {
				g := v.all[k]
				out = out[g.start : g.start+g.n]
				g.start = 0
				v.groups = []albumGroup{g}
			}
		}
	}
	v.of, v.n, v.asked, v.sorted, v.turned, v.tracks, v.matched, v.only = &tracks[0], len(tracks), q, v.sort, v.desc, out, true, v.album
	v.whole = tracks
	return out
}

// sortShown sorts tracks as the list is sorted.
func (a *app) sortShown(tracks []model.Track) {
	desc := a.plView.desc
	switch a.plView.sort {
	case sortTitle:
		sortByWords(tracks, desc, func(t *model.Track) string { return t.Name }, nil)
	case sortArtist:
		sortByWords(tracks, desc, firstArtist, readSurname)
	case sortLength:
		slices.SortStableFunc(tracks, func(x, y model.Track) int {
			if desc {
				x, y = y, x
			}
			return cmp.Compare(y.Length(), x.Length())
		})
	case sortAlbum:

		joinKnownAlbums(tracks) // tracks are the list's copies
		sortByAlbum(tracks)
	}
}

// sortByWords sorts tracks by what words says of each: Chinese by its
// pinyin, after the Latin, whose case does not count. Those of the same
// words stay in their order, desc or not. read, if any, spells the words as
// they are read.
func sortByWords(tracks []model.Track, desc bool, words func(*model.Track) string, read func(string) string) {
	sortKeyed(tracks, words, read, func(x, y keyedTrack) int {
		if desc {
			x, y = y, x
		}
		// Told apart by their letters at last, for an artist's songs to
		// stay together.
		return cmp.Or(strings.Compare(x.key, y.key), strings.Compare(x.words, y.words))
	})
}

// sortByAlbum sorts tracks as byAlbum, the albums' names in the order of
// sortByWords.
func sortByAlbum(tracks []model.Track) {
	sortKeyed(tracks, func(t *model.Track) string { return t.Album.Name }, nil, func(x, y keyedTrack) int {
		if x.words != "" && y.words != "" && x.key != y.key {
			return strings.Compare(x.key, y.key)
		}
		return byAlbum(x.track, y.track)
	})
}

// keyedTrack is a track with the words it is sorted by, and their key.
type keyedTrack struct {
	key, words string
	track      model.Track
}

// sortKeyed sorts tracks by compare, their keys made once.
func sortKeyed(tracks []model.Track, words func(*model.Track) string, read func(string) string, compare func(x, y keyedTrack) int) {
	by := collate.New(language.Chinese, collate.IgnoreCase)
	var buf collate.Buffer
	rows := make([]keyedTrack, len(tracks))
	for i := range tracks {
		w := words(&tracks[i])
		as := w
		if read != nil {
			as = read(w)
		}
		rows[i] = keyedTrack{string(by.KeyFromString(&buf, as)), w, tracks[i]}
		buf.Reset()
	}
	slices.SortStableFunc(rows, compare)
	for i := range rows {
		tracks[i] = rows[i].track
	}
}

// surnames gives words read another way as a surname, each a word that
// always reads that way: the collation knows one reading of each.
var surnames = map[rune]rune{
	'曾': '增', // zēng
	'单': '善', // shàn
	'仇': '求', // qiú
	'解': '谢', // xiè
	'区': '欧', // ōu
	'查': '渣', // zhā
	'朴': '瓢', // piáo
	'盖': '葛', // gě
	'缪': '妙', // miào
	'翟': '宅', // zhái
	'乐': '悦', // yuè
	'尉': '卫', // wèi
}

// notSurnames are the singers whose first word reads as it mostly does.
var notSurnames = []string{"朴树", "查理", "查尔", "查克", "查斯", "乐队", "单身", "单色", "解放", "解忧"}

// readSurname is a singer's name with its surname spelled as it is read.
func readSurname(name string) string {
	first, n := utf8.DecodeRuneInString(name)
	read, ok := surnames[first]
	if !ok || slices.ContainsFunc(notSurnames, func(s string) bool { return strings.HasPrefix(name, s) }) {
		return name
	}
	for _, r := range name {
		if !unicode.Is(unicode.Han, r) {
			return name
		}
	}
	return string(read) + name[n:]
}

// toolRows lists tracks as trackRows does, with listTools under the header,
// and footer, if any, after them.
func (a *app) toolRows(c *ui.Context, tracks []model.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	if a.plView.route == a.route {
		a.albumMoved(c.Now())
	}
	shown := a.listShown(tracks)
	a.plView.hasFilter = len(tracks) > 0 && !(a.route.page == pagePlaylist && a.ordering(a.route.id))
	var foot []func(c *ui.Context)
	if len(shown) == 0 && len(tracks) > 0 {
		foot = append(foot, func(c *ui.Context) { a.empty(c, "没有匹配的歌曲") })
	}
	foot = append(foot, footer...)
	groups := a.plView.groups
	g, open := a.albumOpen()
	if open {
		// The album's own head says which it is: no title over its songs.
		groups = nil
	}
	withTools := func(c *ui.Context) {
		if open {
			a.albumHead(c, g, shown)
		} else {
			header(c)
		}
		a.listTools(c, tracks, shown)
	}
	a.trackRowsGrouped(c, shown, groups, covers, withTools, foot...)
}

// pageArt is the picture a page opens under, if it has one: a cover held from
// the card that opened it, until the page has loaded.
func (a *app) pageArt() string {
	id := a.route.id
	switch a.route.page {
	case pagePlaylist:
		if pl := a.localPlaylist(id); pl != nil {
			return pl.Cover()
		}
	case pageDownloads:
		return a.downloadArtURL()
	case pageLocal:
		if a.lib.firstCover != "" {
			return a.lib.firstCover
		}
	default:
		return ""
	}
	return a.heldCover()
}

// headCover is the cover in a page's header, which a flight lands on and
// leaves from. From the top: the words beside it grow down, or a long name
// would push it from where its skeleton and the flight to it put it.
func (a *app) headCover(c *ui.Context, url string, size float32) {
	cover := ui.Box(c).Size(size, size).Radius(14).Shadow(0, 14, 32, -10, a.pal.cardShade).AlignSelf(ui.Start)
	a.headAt = cover.LayoutBounds()
	a.landCover(c, cover)
	cover.Children(func() { a.pageCover(c, url) })
}

// trackWords is what a song can be found by, in lower case.
func trackWords(tr *model.Track) string {
	words := []string{tr.Name, tr.Album.Name}
	words = append(words, tr.Alias...)
	for _, ar := range tr.Artists {
		words = append(words, ar.Name)
	}
	return strings.ToLower(strings.Join(words, "\n"))
}

func firstArtist(tr *model.Track) string {
	if len(tr.Artists) == 0 {
		return ""
	}
	return tr.Artists[0].Name
}

// longTime says how long a list plays.
func longTime(d time.Duration) string {
	if d > 0 && d < time.Minute {
		return fmt.Sprintf("%d 秒", max(1, int(d/time.Second)))
	}
	m := int(d.Round(time.Minute) / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%d 分钟", m)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// playPicked plays the song at i of a list it was clicked in: the list as
// the queue, or, as the settings choose, the song alone after the one
// playing, as a song searched for always does.
func (a *app) playPicked(tracks []model.Track, i int) {
	a.markCloudExtraDirty("queue")
	if a.settings.ClickAdds {
		a.pl.PlayNow(tracks[i])
		return
	}
	a.pl.PlayQueue(tracks, i)
}

// queueShown is what plays as the song at i of the songs the page lists is
// chosen, and where that song is in it: the songs listed, or, found by a
// search of the list, all of the list, sorted as it is, rather than the
// songs found replacing the queue (#213). An album the list is kept to
// stays that album.
func (a *app) queueShown(tracks []model.Track, i int) ([]model.Track, int) {
	v := &a.plView
	searched := v.matched && v.route == a.route && v.asked != "" &&
		len(v.tracks) == len(tracks) && &v.tracks[0] == &tracks[0]
	kept := v.album != "" && len(v.groups) == 1 && v.groups[0].key == v.album
	if !searched || kept {
		return tracks, i
	}
	// Which of the same songs it is: a list may have one twice.
	nth := 0
	for j := range i {
		if sameSong(&tracks[j], &tracks[i]) {
			nth++
		}
	}
	whole := slices.Clone(v.whole)
	a.sortShown(whole)
	for at := range whole {
		if !sameSong(&whole[at], &tracks[i]) {
			continue
		}
		if nth == 0 {
			return whole, at
		}
		nth--
	}
	return tracks, i
}

// sameSong reports whether x and y are one song: a catalog entry or a file.
func sameSong(x, y *model.Track) bool {
	return keyOfTrack(x) == keyOfTrack(y)
}

// playList plays tracks from the first that can, shuffled or not.
func (a *app) playList(tracks []model.Track, shuffled bool) {
	a.markCloudExtraDirty("queue")
	if shuffled {
		// Shuffled, from any song that plays: not always the first.
		a.pl.SetMode(player.ModeShuffle)
		a.pl.PlayQueue(tracks, randomPlayable(tracks))
		return
	}
	if a.pl.Shuffle() {
		a.pl.ToggleShuffle()
	}
	a.pl.PlayQueue(tracks, firstPlayable(tracks))
}

// randomPlayable returns where a song that plays is in tracks, picked at
// random, or 0 when none does.
func randomPlayable(tracks []model.Track) int {
	var ok []int
	for i := range tracks {
		if tracks[i].Playable() {
			ok = append(ok, i)
		}
	}
	if len(ok) == 0 {
		return 0
	}
	return ok[rand.IntN(len(ok))]
}

// pageAura fills the top of a page with a cover, blurred, fading
// into the page: it stays as the header scrolls away, fainter, for the songs
// to read over. It is drawn on the page, under all of it.
func (a *app) pageAura(page ui.Element, url string) {
	bmp := backdrop(a.art.get(coverfile.Sized(url, 600), true))
	in := artIn(page, bmp)
	if in <= 0 {
		return
	}
	bg := a.pal.bg
	strength := float32(0.42)
	if a.pal.dark {
		strength = 0.6
	}
	page.Draw(func(p *ui.Painter, r ui.Rect) {
		gone := clamp01(a.headGone / 420)
		area := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: min(r.H, 620)}
		p.ImageRegion(bmp, ui.Rect{}, area, ui.ImageOptions{Tint: white.Alpha(strength * in * (1 - 0.6*gone))})
		p.FillGradient(area, ui.LinearGradient{Angle: 180, Oklab: true, From: bg.Alpha(0.08), To: bg}, 0)
	})
}

type stackCover struct {
	key any
	url string
}

// coverStack piles the covers of the first songs beside what a playlist says,
// and fans them out under the pointer, as the daily card's. A narrow window
// has no room for it, nor a list of a single album.
func (a *app) coverStack(c *ui.Context, pl *model.Playlist) {
	var items []stackCover
	for i := range pl.Tracks {
		url := pl.Tracks[i].Album.PicURL
		if url == "" || slices.ContainsFunc(items, func(it stackCover) bool { return it.url == url }) {
			continue
		}
		items = append(items, stackCover{key: a.trackCoverIdentity(&pl.Tracks[i]), url: url})
		if len(items) == 3 {
			break
		}
	}
	if !a.stackFits(c) {
		return // the buttons need the room
	}
	a.coverStackItems(c, items)
}

func (a *app) coverStackItems(c *ui.Context, items []stackCover) {
	if a.pageWidth(c) < 860 {
		return
	}
	if len(items) < 3 {
		return
	}
	stack := ui.Box(c.Key("stack")).Size(204, 164).Shrink(0).AlignSelf(ui.Center).Label("页面中的封面")
	if a.motion != motionOff {
		stack.Transition(ui.ElementTransition{Animation: &motionFade, Colors: true, Enter: &ui.Motion{}, Exit: &ui.Motion{}})
	}
	fanned := stack.Hovered()
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.18}}
	stack.Children(func() {
		for i := 2; i >= 0; i-- {
			k := float32(i)
			pose := ui.Pose{Rotate: -6 * k, X: -20 * k}
			if fanned {
				pose = ui.Pose{Rotate: -11 * k, X: -36 * k, Y: -4 * k}
			}
			cov := ui.Box(c.Key(i)).Absolute().Right(0).Top(16).Size(132, 132).Radius(14).
				Opacity(1-0.14*k).Shadow(0, 10, 22, -6, ui.RGBA(0, 0, 0, 0.4))
			if a.motion == motionOff {
				cov.Rotate(pose.Rotate).Translate(pose.X, pose.Y)
			} else {
				anim := spring
				if a.motion == motionLite {
					anim = motionHover
				}
				cov.AnimatePose(pose, anim)
			}
			cov.Children(func() { a.coverFillBox(c, items[i].key, items[i].url, 240, 96, 14) })
		}
	})
}

// listFiltered reports whether the current list view has an active in-list
// query or album filter narrowing the displayed tracks.
func (a *app) listFiltered() bool {
	v := &a.plView
	return v.route == a.route && (strings.TrimSpace(v.query) != "" || v.album != "")
}

// listPlayLabel returns the primary play button text for the current list,
// reflecting an active filter when present.
func (a *app) listPlayLabel(shown []model.Track) string {
	if a.listFiltered() {
		return fmt.Sprintf("只播放筛选结果（%d）", len(shown))
	}
	return "播放全部"
}

// listDuration returns the cached total duration of tracks for the current list view.
func (a *app) listDuration(tracks []model.Track) time.Duration {
	if len(tracks) == 0 {
		return 0
	}
	v := &a.plView
	if v.route == a.route && v.durOf == &tracks[0] && v.durN == len(tracks) {
		return v.durVal
	}
	var total time.Duration
	for i := range tracks {
		total += tracks[i].Length()
	}
	if v.route == a.route {
		v.durOf, v.durN, v.durVal = &tracks[0], len(tracks), total
	}
	return total
}

// filterCatalogBySource filters search results by source scope and caches the
// resulting slice per snapshot/filter to avoid per-frame allocations.
func (a *app) filterCatalogBySource(tracks []model.Track, id string) []model.Track {
	if id == "" || len(tracks) == 0 {
		return tracks
	}
	v := &a.plView
	if v.route != a.route {
		*v = plView{route: a.route}
	}
	if v.catOf == &tracks[0] && v.catN == len(tracks) && v.catFilter == id {
		return v.catTracks
	}
	var filtered []model.Track
	for _, t := range tracks {
		if id == "local" && t.LocalPath != "" {
			filtered = append(filtered, t)
			continue
		}
		for _, cand := range t.Candidates {
			if cand.SourceID == id {
				t.PinnedSource = id
				filtered = append(filtered, t)
				break
			}
		}
	}
	v.catOf, v.catN, v.catFilter, v.catTracks = &tracks[0], len(tracks), id, filtered
	return filtered
}

// listBatchButton renders the 32px batch-selection trigger in listTools,
// collapsing to an icon-only capsule on narrow pages to prevent truncation.
func (a *app) listBatchButton(c *ui.Context, compact bool) {
	if a.rowsBatchActive() {
		return
	}
	p := a.pal
	b := actionBase(c.Key("batch-start")).Height(32).Radius(999).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Label("批量操作").Tooltip("批量操作")
	if compact {
		b.Width(32)
	} else {
		b.PaddingX(12).Gap(6)
	}
	bg := p.hover
	if b.Pressed() || b.Hovered() || b.FocusVisible() {
		bg = p.press
	}
	b.Background(a.animColor(b, "bg", bg))
	b.Children(func() {
		ui.Icon(c, iconCheck).Size(13, 13).TextColor(p.muted)
		if !compact {
			ui.Text(c, "批量操作").FontSize(12.5).TextColor(p.text).SingleLine()
		}
	})
	if b.Clicked() {
		switch a.route.page {
		case pageDownloads:
			a.startDownloadBatch()
		case pagePlaylist:
			if pl := a.localPlaylist(a.route.id); pl != nil {
				a.startBatch(pl)
			}
		default:
			a.startSongsBatch()
		}
		// The header and the two floating bars can take the full height.
		// Present the first selectable row as batch mode opens.
		if _, h := c.Size(); a.rowsBatchActive() && h < 420 {
			a.trackList.ScrollTo(1, ui.Start)
		}
	}
}

// listCount says how many songs the list has and how long they play, or how
// many of them a search found; in full, and in brief.
func (a *app) listCount(tracks, shown []model.Track) (line, brief string) {
	if strings.TrimSpace(a.plView.query) != "" {
		return fmt.Sprintf("找到 %d 首 / 共 %d 首", len(shown), len(tracks)), fmt.Sprintf("%d/%d", len(shown), len(tracks))
	}
	return fmt.Sprintf("共 %d 首 · %s", len(tracks), longTime(a.listDuration(tracks))), fmt.Sprintf("%d 首", len(tracks))
}

// listTools are over a list of songs: how many there are and how long they
// play, a search among them, and how they are sorted.
func (a *app) listTools(c *ui.Context, tracks, shown []model.Track) {
	if len(tracks) == 0 {
		return
	}
	p, v := a.pal, &a.plView
	width := a.pageWidth(c)
	narrow := width < 760
	tools := ui.Row(c.Key("tools")).MinHeight(32).Gap(8).AlignItems(ui.Center).Margin(0, 12, 10, 12)
	if width < 320 {
		tools.Gap(4).Margin(0, 6, 8, 6)
	}
	ordering := a.route.page == pagePlaylist && a.ordering(a.route.id)
	short := a.shortHead(c)
	small := false // no room for the words of the buttons
	if !short {
		tools.Wrap()
	} else if width < 400 {
		small = true
		tools.Gap(4).Margin(0, 6, 3, 6)
	} else {
		tools.Margin(0, 12, 3, 12)
	}
	tools.Children(func() {
		// An album open counts its own songs (ui_album_open.go).
		_, open := a.albumOpen()
		counted := tracks
		if open {
			counted = shown
		}
		if !short || ordering {
			line, _ := a.listCount(counted, shown)
			count := ui.Text(c, line).FontSize(12.5).TextColor(p.muted).Grow(1).Shrink(1).MinWidth(100).SingleLine()
			if a.orderable(tracks) != nil {
				count.Tooltip("拖动歌曲可调整顺序")
			} else {
				count.Tooltip(line)
			}
		}
		if ordering {
			// In its own order, all of it: nothing to search or sort.
			return
		}
		// Back to the song playing is a button floating over the list
		// (listFloats), as it scrolls out of view.
		if len(shown) > 0 {
			a.listBatchButton(c, narrow)
		}
		filterW := float32(210)
		if narrow {
			filterW = 160
		}
		if width < 320 {
			filterW = width - 54 - 12 - 4 - 32
		}
		// Keyed: the button before it goes as the results come to none, and
		// the field, told apart by its place, would lose the focus.
		field := ui.Row(c.Key("filter-field")).Width(filterW).Shrink(1).MinWidth(100).Height(32).PaddingX(12).Gap(7).Radius(999).AlignItems(ui.Center)
		if short {
			// All on one line: the field has what the buttons leave.
			field.Grow(1).Basis(0).MinWidth(0).MaxWidth(360)
		}
		if c.Focused(a.filterBox) {
			field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
		} else {
			field.Background(p.hover).Border(1, p.hairline)
		}
		field.Children(func() {
			ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
			input := a.editor(ui.TextInputBase(c.Key("filter"), &v.query)).Bind(&a.filterBox).FocusBind(&v.filterFocus, true).Grow(1).MinWidth(0).
				Placeholder("筛选当前列表").FontSize(12.5).Label("筛选当前列表")
			input.OnShortcut(0, ui.KeyEscape, func() {
				if v.query != "" {
					v.query = ""
				} else {
					v.filterFocus = false
					a.filterBox.CancelFocus(c)
				}
			})
			if v.query != "" && iconButton(c.Key("clear"), iconX, 11, p.muted, "清除列表筛选").Size(20, 20).Clicked() {
				v.query = ""
			}
		})
		sort := actionBase(c.Key("sort")).Height(32).PaddingX(12).Gap(6).Radius(999).AlignItems(ui.Center).Shrink(0).Label("排序")
		bg := p.hover
		if sort.Hovered() || sort.FocusVisible() {
			bg = p.press
		}
		sort.Background(a.animColor(sort, "bg", bg))
		sort.Children(func() {
			if width < 320 || small {
				sort.Width(32).PaddingX(0).Justify(ui.Center).Tooltip("排序：" + v.sortLabel())
				ui.Icon(c, iconOrder).Size(14, 14).TextColor(p.muted)
				return
			}
			ui.Text(c, v.sortLabel()).FontSize(12.5).SingleLine()
			ui.Icon(c, iconDown).Size(12, 12).TextColor(p.muted)
		})
		// A search in use takes the place of these two where there is no more.
		if len(v.all) > 1 && !(small && (v.query != "" || c.Focused(a.filterBox))) {
			a.albumIndexButton(c, v, short && width < 620)
			if v.sort == sortAlbum && a.albumGridPage() && !open {
				a.albumViewSwitch(c, short && width < 620)
			}
		}
		if sort.Clicked() {
			acts := make([]menuAction, len(plSorts))
			for i, label := range plSorts {
				acts[i] = menuAction{label: label, checked: i == v.sort, do: func() { v.chooseSort(i) }}
			}
			a.menuBelow(sort, false, [][]menuAction{acts}, nil)
		}
	})
}

// playlistTop is a playlist over the page once its header has scrolled away,
// in the strip along the window's top, by the back button: a click goes back
// to the header, and the button plays it.
func (a *app) playlistTop(c *ui.Context) {
	pl := a.localPlaylist(a.route.id)
	if a.route.page != pagePlaylist || pl == nil {
		return
	}
	if a.batchActive(pl.ID) {
		return
	}
	k := easeRange(a.headGone, 220, 280)
	if a.motion == motionOff {
		k = b2f(a.headGone > 250)
	}
	if k <= 0 {
		return
	}
	// Reserve the window controls, both navigation buttons when present,
	// and the playlist's own cover and play button before fitting its text.
	room := a.pageWidth(c) - a.titleBarRight(c) - 20 - 80 - 84
	if len(a.history) > 0 || len(a.forward) > 0 {
		room -= 42
		if len(a.forward) > 0 {
			room -= 34
		}
	}
	if room < 0 {
		return
	}
	p := a.pal
	bar := ui.Row(c.Key("list-top")).Gap(10).AlignItems(ui.Center).Padding(4, 4, 4, 4)
	if len(a.history) > 0 || len(a.forward) > 0 {
		bar.Margin(0, 0, 0, 8)
	}
	// On a pane of its own: the songs scroll under it.
	a.pane(bar, 20, false).Opacity(k)
	if a.motion == motionFull {
		bar.Translate(0, 6*(1-k))
	}
	shown := a.listShown(pl.Tracks)
	maxNameW := min(float32(320), max(120, a.pageWidth(c)-280))
	maxNameW = min(maxNameW, room)
	bar.Children(func() {
		up := actionBase(c.Key("up")).Gap(10).AlignItems(ui.Center).Label("回到歌单开头").Tooltip("回到歌单开头")
		up.Children(func() {
			a.cover(c, pl.Cover(), 96, 28, 8)
			if maxNameW >= 28 {
				ui.Text(c, pl.Name).FontSize(13.5).FontWeight(700).SingleLine().MaxWidth(maxNameW).Tooltip(pl.Name)
			} else {
				up.Tooltip(pl.Name + " · 回到歌单开头")
			}
		})
		if up.Clicked() {
			a.trackList.ScrollTo(0, ui.Start)
		}
		if len(shown) > 0 {
			play := iconButton(c.Key("list-play"), iconPlay, 13, p.onAccent, a.listPlayLabel(shown)).Size(28, 28).Background(p.accent)
			if play.Clicked() {
				a.playList(shown, false)
			}
		}
	})
}

// How the visible rows of a list come in, one after another, once it opens.
const (
	rowStep   = 24 * time.Millisecond
	rowTime   = 280 * time.Millisecond
	rowSpread = 360 * time.Millisecond
	// rowsWaitMost is how long the rows wait for the list's first layout
	// before showing without their entrance: a list that is built but not
	// laid out, as in a minimized window, would otherwise keep them hidden
	// and ask for frames on end.
	rowsWaitMost = 250 * time.Millisecond
)

// rowsWaitedOut drops the entrance once the rows have waited for the
// list's layout too long.
func (a *app) rowsWaitedOut(c *ui.Context) bool {
	if a.rowsPending && c.Now().Sub(a.rowsWaited) > rowsWaitMost {
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		return true
	}
	return false
}

// listOpened prepares the one-time entrance for the tracks visible when this
// page's list first lays out: a cover on its way gets a head start, and back
// to a list, it is there already.
func (a *app) listOpened(c *ui.Context, items []int, grid bool) {
	if a.rowsRoute != a.route {
		if len(items) == 0 {
			return
		}
		a.rowsRoute = a.route
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		if grid || a.pageDir < 0 || a.motion != motionFull {
			a.rowsAt = time.Time{}
			return
		}
		a.rowsAt = c.Now()
		if a.flight.url != "" {
			a.rowsAt = a.rowsAt.Add(180 * time.Millisecond)
		}
		// An empty list shown earlier on this route may already have laid out
		// trackList; reset it so Visible waits for these tracks to lay out.
		if first, last := a.trackList.Visible(); last >= first {
			a.trackList = ui.ListState{}
			a.trackList.Visible()
		}
		a.rowsPending, a.rowsWaited = true, c.Now()
		c.AnimationFrame()
		return
	}
	if !a.rowsPending || a.rowsWaitedOut(c) {
		return
	}
	if grid || len(items) == 0 || a.motion != motionFull {
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		return
	}
	first, last := a.trackList.Visible()
	if last < first {
		c.AnimationFrame()
		return
	}
	a.rowsPending = false
	a.rowsStart, a.rowsCount = visibleTrackRange(items, first, last)
}

// visibleTrackRange maps trackList's visible row range [first, last] to the
// contiguous song indices it covers, skipping the header, group titles, and
// footers.
func visibleTrackRange(items []int, first, last int) (start, count int) {
	if last < first || len(items) == 0 {
		return 0, 0
	}
	lo := max(0, first-1)
	hi := min(len(items)-1, last-1)
	end := -1
	for slot := lo; slot <= hi; slot++ {
		if idx := items[slot]; idx >= 0 {
			if end < 0 {
				start = idx
			}
			end = idx
		}
	}
	if end < 0 {
		return 0, 0
	}
	return start, end - start + 1
}

// rowIn returns how far song i has come in, from 0 to 1.
func (a *app) rowIn(c *ui.Context, i int) float32 {
	if a.motion != motionFull {
		return 1
	}
	if a.rowsPending && !a.rowsWaitedOut(c) {
		c.AnimationFrame()
		return 0
	}
	if a.rowsCount <= 0 || i < a.rowsStart || i >= a.rowsStart+a.rowsCount {
		return 1
	}
	intervals := time.Duration(a.rowsCount - 1)
	step := min(rowStep, rowSpread/max(1, intervals))
	elapsed := c.Now().Sub(a.rowsAt)
	if elapsed >= rowTime+intervals*step {
		a.rowsCount = 0
		return 1
	}
	t := float32(elapsed-time.Duration(i-a.rowsStart)*step) / float32(rowTime)
	if t >= 1 {
		return 1
	}
	c.AnimationFrame()
	t = 1 - clamp01(t)
	return 1 - t*t*t
}

// rowTint is the color of a song's cover for its row under the pointer, if
// the cover is here and has one.
func (a *app) rowTint(url string) (ui.Color, bool) {
	art := a.art.peek(coverfile.Sized(url, 96))
	if art == nil || art.failed {
		return ui.Color{}, false
	}
	h, s, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
	if s < 0.15 {
		return ui.Color{}, false
	}
	v := 0.55
	if a.pal.dark {
		v = 0.8
	}
	return hsvColor(h, min(s, 0.65), v), true
}
