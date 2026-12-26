package player

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"

	"github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// preloadLead is how long before a track's end the next one starts
// loading: its address, the first of its audio, its lyrics and cover, so
// that it plays the moment this one ends.
const preloadLead = 20 * time.Second

// A preload is the next track, loading while this one plays. Each of its
// parts closes its channel once in; whoever takes it from Player.pre owns
// its stream.
type preload struct {
	at     int
	id     int64
	track  model.Track
	level  string
	cancel context.CancelFunc

	audio chan struct{}
	info  *model.Stream
	s     stream
	err   error

	failedAt time.Time // when audio closed, for one that failed

	words *lyricsLoad

	art         chan struct{}
	cover       []byte
	coverErr    error
	coverSize   int32
	cancelCover context.CancelFunc

	// How the song begins, measured for a smart transition into it, known
	// once started closes; starting ends as the preload is taken or
	// dropped.
	started      chan struct{}
	start        songStart
	startOK      bool
	stems        *stemJob
	starting     context.Context
	stopStarting context.CancelFunc
}

// stopMeasure stops measuring how the song begins, if it is.
func (n *preload) stopMeasure() {
	if n.stopStarting != nil {
		n.stopStarting()
	}
}

// ready reports whether the preload's audio is in.
func (n *preload) ready() bool {
	select {
	case <-n.audio:
		return true
	default:
		return false
	}
}

// preloadRetry is how long a preload that failed is left before the song is
// tried again: past the ten seconds sources leave a song that failed alone.
const preloadRetry = 12 * time.Second

func (n *preload) stale() bool {
	return n.ready() && n.err != nil && time.Since(n.failedAt) >= preloadRetry
}

// discard stops the preload, and closes its stream once it opened.
func (n *preload) discard() {
	n.cancel()
	n.words.stop()
	if n.cancelCover != nil {
		n.cancelCover()
	}
	n.stopMeasure()
	go func() {
		<-n.audio
		if n.s != nil {
			n.s.Close()
		}
	}()
}

// startPreload loads the track at order[at] for what follows.
func (p *Player) startPreload(at int) {
	t := p.queue[p.order[at]]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	n := &preload{at: at, id: t.ID, track: t, level: p.level(), cancel: cancel,
		audio: make(chan struct{}), words: p.startLyrics(t), art: make(chan struct{}), started: make(chan struct{})}
	n.starting, n.stopStarting = context.WithCancel(context.Background())
	p.pre = n
	if p.smart() {
		go n.measureStart(p.Beats, p.Stems)
	} else {
		close(n.started)
	}
	go func() {
		defer close(n.audio)
		defer cancel()
		n.info, n.s, n.err = p.openContext(ctx, t, n.level)
		n.failedAt = time.Now()
	}()
	coverCtx, cancelCover := context.WithCancel(context.Background())
	n.coverSize = CoverSize.Load()
	n.cancelCover = cancelCover
	go func() {
		defer cancelCover()
		defer close(n.art)
		n.cover, n.coverErr = p.trackCover(coverCtx, t)
	}()
}

// Audio, lyrics and artwork were fetched together for this selection.
func (n *preload) matches(t *model.Track) bool {
	return n.id == t.ID && n.track.ProgramID == t.ProgramID && n.track.LocalPath == t.LocalPath &&
		n.track.SourceID == t.SourceID && n.track.SourceKey == t.SourceKey && n.track.PinnedSource == t.PinnedSource
}

// takePreload returns the preload of the track at order[at], as level,
// played from its start, and drops any other (or one whose background
// download already failed).
func (p *Player) takePreload(at int, level string, from time.Duration, retries int) *preload {
	n := p.pre
	p.pre = nil
	if n == nil {
		return nil
	}
	if n.at == at && at >= 0 && at < len(p.order) && n.matches(&p.queue[p.order[at]]) &&
		n.level == level && from == 0 && retries == 0 {
		if n.ready() && n.err != nil {
			// It could not be opened then; it may be now.
			n.discard()
			return nil
		}
		if n.ready() && n.s != nil {
			if dl, _ := n.s.source(); dl != nil && dl.errSnapshot() != nil {
				n.discard()
				return nil
			}
		}
		n.stopMeasure()
		return n
	}
	n.discard()
	return nil
}

func (p *Player) level() string {
	if p.Quality != nil {
		return p.Quality()
	}
	return "exhigh"
}

// A lyricsLoad is a track's lyrics on their way, in lines once done closes.
type lyricsLoad struct {
	done   chan struct{}
	lines  []lyrics.Line
	own    bool
	cancel context.CancelFunc
}

func (l *lyricsLoad) stop() {
	if l != nil && l.cancel != nil {
		l.cancel()
	}
}

func (p *Player) startLyrics(t model.Track) *lyricsLoad {
	l := &lyricsLoad{done: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	l.cancel = cancel
	m := p.CustomSources.Load()
	// Snapshot providers on the player thread. A reload may replace them
	// while this request is still reading the previous selection.
	own, of, independent := OwnLyrics, source.lyrics, p.Independent
	go func() {
		defer cancel()
		defer close(l.done)
		if own != nil {
			if lines := own(t); len(lines) > 0 {
				l.lines, l.own = lines, true
				return
			}
		}
		if independent {
			l.lines = independentLyrics(ctx, t, m)
			return
		}
		l.lines, _ = providerLyrics(t, of)
	}()
	return l
}

// IndependentLyrics shares playback's local-first lookup with lyric exports.
func IndependentLyrics(ctx context.Context, t model.Track, m *customsource.Manager) []lyrics.Line {
	if lines := ownLyrics(t); len(lines) > 0 {
		return lines
	}
	return independentLyrics(ctx, t, m)
}

func independentLyrics(ctx context.Context, t model.Track, m *customsource.Manager) []lyrics.Line {
	if lines := fileLyrics(t); len(lines) > 0 {
		return lines
	}
	lines := lyrics.FromText(t.CustomLyrics)
	if len(lines) == 0 && t.LocalPath == "" && m != nil {
		return lyrics.FromText(m.Lyrics(ctx, sourceTrack(t, "")))
	}
	return lines
}

// showLyrics shows the lyrics of t, what plays, as from has them, then ones
// sung word by word in their place if another source has them: unless t
// plays no more, or its lyrics are asked for again meanwhile.
func (p *Player) showLyrics(t model.Track, from *lyricsLoad) {
	p.currentLyrics.stop()
	p.currentLyrics = from
	p.lyricsGen++
	gen, load := p.gen, p.lyricsGen
	moreWords, independent := MoreWords, p.Independent
	show := func(lines []lyrics.Line, tell bool) {
		p.post(func() {
			if gen != p.gen || load != p.lyricsGen {
				return
			}
			p.lyrics, p.lyricsLoaded = lines, true
			if tell && p.Changed != nil {
				p.Changed()
			}
		})
	}
	again := p.lyricsLoaded
	shown := false
	select {
	case <-from.done:
		// What a preload has in already shows at once.
		p.lyrics, p.lyricsLoaded, shown = from.lines, true, true
	default:
	}
	go func() {
		<-from.done
		lines := from.lines
		if !shown {
			show(lines, again)
		}
		if independent || from.own || moreWords == nil {
			return
		}
		if wantsMoreWords(t, lines) || wantsFoundLyrics(t, lines) {
			// Lyrics found of another song or version are left out:
			// their words and existing translations would not agree (#221).
			if more := moreWords(t); len(more) > 0 && lyrics.Agrees(more, lines) {
				show(lyrics.KeepTranslations(more, lines), true)
			}
		}
	}()
}

// ReloadLyrics fetches again the lyrics of what plays, and of what is loaded
// to play next, if changed says so of them: the listener chose lyrics of
// their own for it or put them away.
func (p *Player) ReloadLyrics(changed func(model.Track) bool) {
	if n := p.pre; n != nil && changed(n.track) {
		n.words.stop()
		n.words = p.startLyrics(n.track)
	}
	if p.track != nil && changed(*p.track) {
		p.showLyrics(*p.track, p.startLyrics(*p.track))
	}
}

func fetchLyrics(t model.Track) []lyrics.Line {
	lines, _ := FetchLyrics(t, source.lyrics)
	return lines
}

// FetchLyrics prefers user-selected lyrics and source text. A missing
// or failed lookup falls back to sidecar and embedded lyrics.
func FetchLyrics(t model.Track, of func(id int64) (LyricTexts, error)) ([]lyrics.Line, error) {
	if lines := ownLyrics(t); len(lines) > 0 {
		return lines, nil
	}
	return providerLyrics(t, of)
}

func providerLyrics(t model.Track, of func(id int64) (LyricTexts, error)) ([]lyrics.Line, error) {
	if lines := lyrics.FromText(t.CustomLyrics); len(lines) > 0 {
		return lines, nil
	}
	var err error
	if t.ID > 0 {
		if of == nil {
			of = UnavailableLyrics
		}
		var got LyricTexts
		if got, err = of(t.ID); err == nil {
			if lines := lyrics.AddRoman(lyrics.Build(got.LRC, got.Translation, got.YRC), got.Roman); len(lines) > 0 {
				return lines, nil
			}
		}
	}
	if lines := fileLyrics(t); len(lines) > 0 {
		return lines, nil
	}
	return nil, err
}

func fileLyrics(t model.Track) []lyrics.Line {
	if t.LocalPath != "" {
		if b, e := os.ReadFile(strings.TrimSuffix(t.LocalPath, filepath.Ext(t.LocalPath)) + ".lrc"); e == nil {
			if lines := lyrics.FromText(lyrics.Decode(b)); len(lines) > 0 {
				return lines
			}
		}
		// Lyrics a tagging app wrote into the file itself.
		if lines := lyrics.FromText(local.LyricsOf(t.LocalPath)); len(lines) > 0 {
			return lines
		}
	}
	return nil
}

// OwnLyrics, if set, returns the lyrics the listener chose for t, an .lrc
// file of their own (1.4.0): they go before any other, and are not swapped
// for words found elsewhere. None if none was chosen.
var OwnLyrics func(t model.Track) []lyrics.Line

func ownLyrics(t model.Track) []lyrics.Line {
	if OwnLyrics == nil {
		return nil
	}
	return OwnLyrics(t)
}

// MoreWords, if set, finds word-timed lyrics of t elsewhere, for songs
// with only line-timed lyrics; none if it finds none.
var MoreWords func(t model.Track) []lyrics.Line

// wantsMoreWords reports whether lines of t are timed only by line, their
// words running at one pace, and so worth looking for elsewhere.
func wantsMoreWords(t model.Track, lines []lyrics.Line) bool {
	return t.ID > 0 && t.ProgramID == 0 && len(lines) > 0 && !lyrics.IsPlain(lines) && !anyTimed(lines)
}

// wantsFoundLyrics reports whether t, a song of the listener's cloud drive
// with no lyrics in the catalog or the drive, is
// worth looking for elsewhere by its name, artists and length.
func wantsFoundLyrics(t model.Track, lines []lyrics.Line) bool {
	return t.ID > 0 && t.ProgramID == 0 && len(lines) == 0 && t.Privilege != nil && t.Privilege.Cs
}

func anyTimed(lines []lyrics.Line) bool {
	for _, l := range lines {
		if l.Timed {
			return true
		}
	}
	return false
}

// CoverSize is how many pixels across the cover the system's media
// controls get is (Windows' SMTC, and the wallpapers and widgets that read
// it): 0 for original size, which may be thousands across.
var CoverSize atomic.Int32

func init() { CoverSize.Store(600) }

// coverURL is where the cover of t for the media controls is, at CoverSize.
func coverURL(t model.Track) string {
	return cover.Sized(t.Album.PicURL, int(CoverSize.Load()))
}

// watchEnd tells nearEnd, while out plays its last stretch, how much of it
// is left, until stop closes done.
func (p *Player) watchEnd(gen int, out *audio.Player, length time.Duration, done chan struct{}) {
	lead := preloadLead + p.crossfade()
	if p.smart() {
		lead = smartLead
		if p.Stems != nil {
			lead += stemLead
		}
		if p.Beats != nil {
			// Its plan wanted before the song ending starts to slide to
			// the next one's tempo, not as the join starts.
			lead += glideLead
		}
	}
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			if !out.Playing() {
				continue
			}
			total := out.Duration()
			if total <= 0 {
				total = length
			}
			if total <= 0 {
				continue
			}
			left := total - out.Position()
			if left > lead {
				continue
			}
			p.post(func() {
				if gen == p.gen && p.out == out {
					p.nearEnd(left)
				}
			})
		}
	}()
}

// crossfade is how long songs fade into each other, as the settings say:
// 0 for not at all.
func (p *Player) crossfade() time.Duration {
	if p.Crossfade == nil {
		return 0
	}
	return p.Crossfade()
}

// Manual Next wraps, but automatic playback in order stops at the end.
// Don't fetch or fade into a song that won't play. A mode switch or a
// queue edit may also have invalidated an already prepared transition.
func (p *Player) stopsAtQueueEnd() bool {
	return p.repeat == RepeatOff && p.feed == nil && p.at+1 >= len(p.order)
}

func (p *Player) cancelUnusedNext() {
	if p.stopsAtQueueEnd() || p.repeat == RepeatOne || len(p.order) == 0 {
		if n := p.pre; n != nil {
			p.pre = nil
			n.discard()
		}
		if p.isArmed() {
			p.disarm()
		}
		if p.endFade != 0 && p.endFade == p.gen {
			p.endFade, p.fadeInNext, p.startAt = 0, 0, 0
			if p.playing {
				p.fade.fade(1, fadeIn, nil)
			}
		}
		return
	}
	if n := p.pre; n != nil {
		at := p.nextPosition()
		if at < 0 || at >= len(p.order) || n.at != at || !n.matches(&p.queue[p.order[at]]) || n.level != p.level() {
			p.pre = nil
			n.discard()
			// A regular crossfade has no smart plan or preload pointer.
			if p.isArmed() && (p.armed.pre == nil || p.armed.pre == n) {
				p.disarm()
			}
		}
	}
}

// nearEnd readies what plays next, left before the track playing ends:
// loads it, and as the end comes, fades one into the other.
func (p *Player) nearEnd(left time.Duration) {
	if !p.playing || p.out == nil || p.seeking || p.track == nil {
		return
	}
	if p.stopsAtQueueEnd() {
		p.cancelUnusedNext()
		return
	}
	at := p.nextPosition()
	if at < 0 || p.StopAfterSong || p.Again() {
		return
	}
	smart := p.smart() && p.track.ProgramID == 0 && p.Duration() >= smartLeast
	if p.repeat == RepeatOne {
		if smart {
			p.smartEnd(at)
		}
		return
	}
	next := p.queue[p.order[at]]
	if n := p.pre; n == nil || n.at != at || !n.matches(&next) || n.level != p.level() || n.stale() {
		if n != nil {
			n.discard()
		}
		p.startPreload(at)
	}
	d := p.crossfade()
	if p.smart() {
		if smart && next.ProgramID == 0 && next.Length() >= smartLeast && p.smartEnd(at) {
			return
		}
		// Not measured: a plain fade, but within an album.
		d = plainFade
		if nextOnAlbum(p.track, &next) {
			d = 0
		}
	}
	// Episodes play on as they are. A fade takes at most a quarter of
	// either song, so a short interlude is not half fading; one cut that
	// short is no fade at all, and the songs change as they would.
	if p.track.ProgramID != 0 || next.ProgramID != 0 {
		return
	}
	if d = fadeRoom(d, p.Duration(), next.Length()); d <= 0 {
		return
	}
	if left > d+armLead || p.endFade == p.gen {
		return
	}
	// Its end set to fade out, well before the frames are decoded; the
	// next comes in under it a moment before, lined up on the frame.
	if !p.isArmed() {
		p.arm(p.out.Duration()-d, d, nil)
	}
	if left > d+crossLead {
		return
	}
	p.endFade = p.gen
	if n := p.pre; n.ready() && n.err == nil {
		p.crossTo(at, d, d)
		return
	}
	// The next is not in yet: this one fades out as it ends, as its end
	// is set to, the next in as it starts.
	p.fadeInNext = d
	p.crossNext = nil
}

// How long before a crossing the end of the track playing is set to fade
// out: more than the second the audio player decodes ahead. And how long
// before it the next is loaded to come in: enough to open what was
// preloaded and decode its first frames, which PlayWith then starts on
// the frame planned.
const (
	armLead   = 2500 * time.Millisecond
	crossLead = 500 * time.Millisecond
)

// An armed end is the track playing set to fade out from at, over d, of
// its load gen, shaped as a smart transition's join says, if one is.
type armed struct {
	gen   int
	at, d time.Duration
	frame int64
	join  *shape
	in    *stemPlan // how the next one's stems come in, nil for none
	// A smart join's plan as armed, and the next song it is for: the
	// crossing keeps to it, the next song changed it is let go.
	plan  *transition
	pre   *preload
	known bool // the plan knew where the next song starts
}

// A crossing is a track coming in under another: from the moment that
// one reaches frame of its deck, shaped as join says, if anything does.
type crossing struct {
	with  *audio.Player
	frame int64
	join  *shape
	stems *stemPlan
}

// isArmed reports whether the end of the track playing is set to fade.
func (p *Player) isArmed() bool { return p.armed != nil && p.armed.gen == p.gen }

// arm sets the track playing to go out from at, over d: in power, or as
// the join of a smart transition shapes it, if one does.
func (p *Player) arm(at, d time.Duration, join *shape) {
	dk := p.deck
	if dk == nil {
		return
	}
	m := deckMix{from: dk.frame(at), n: dk.frames(d), gain: powerOut, speed: 1}
	if join != nil {
		// Slid to its speed by the join's start, at heard.
		m.speed, m.glide = join.stretch, dk.frames(join.slid())
	}
	if join != nil && join.stems {
		// The stems hand over; the deck plays whole to the join's end.
		m.gain = stemsOut
	} else if join != nil {
		m.gain = joinOut(join.together)
		m.tones, _ = joinTones(*join)
		if join.echo {
			m.repeat = throwRepeat(bentBeat(join))
		}
	}
	actualFrom := dk.join(m)
	actualAt := at
	if actualFrom != m.from && dk.rate > 0 {
		actualAt = time.Duration(float64(actualFrom) / dk.rate * float64(time.Second))
	}
	p.armed = &armed{gen: p.gen, at: actualAt, frame: actualFrom, d: d, join: join}
}

// bentBeat is how long a beat of the song ending is as it plays, bent.
func bentBeat(j *shape) time.Duration {
	if j.stretch <= 0 {
		return j.beat
	}
	return time.Duration(float64(j.beat) / j.stretch)
}

// comeIn shapes the deck of a track coming in from frame from, over n, as
// the join of the crossing says, or in power.
func (dk *deck) comeIn(from, n int64, join *shape) {
	m := deckMix{from: from, n: n, gain: powerIn, speed: 1}
	if join != nil && join.stems {
		m.gain = stemsIn
	} else if join != nil {
		m.gain = joinIn(join.together)
		_, m.tones = joinTones(*join)
	}
	dk.join(m)
}

// disarm lets the track playing play on as it is: no end set to fade, no
// beginning fading in.
func (p *Player) disarm() {
	p.armed = nil
	if p.deck != nil {
		p.deck.unshape()
	}
	if p.layer != nil {
		p.layer.use(nil)
	}
}

var (
	softClipMu  sync.Mutex
	activeTails int
)

func retainTailClip() {
	softClipMu.Lock()
	activeTails++
	if activeTails == 1 {
		audio.SetSoftClip(true)
	}
	softClipMu.Unlock()
}

func releaseTailClip() {
	softClipMu.Lock()
	if activeTails > 0 {
		activeTails--
		if activeTails == 0 {
			audio.SetSoftClip(false)
		}
	}
	softClipMu.Unlock()
}

// A tail is a track faded out on its own, under the next fading in.
type tail struct {
	fade     fader
	out      *audio.Player
	s        stream
	clipping bool
	closed   bool
}

// close stops the tail's player and its download, once.
func (t *tail) close() {
	if t.closed {
		return
	}
	t.closed = true
	if t.clipping {
		t.clipping = false
		releaseTailClip()
	}
	t.out.Pause()
	s, out := t.s, t.out
	time.AfterFunc(100*time.Millisecond, func() {
		if s != nil {
			if dl, _ := s.source(); dl != nil {
				dl.Close()
			}
		}
		out.Close()
	})
}

// crossTo plays the track at order[at], loaded, fading in over in, while
// the one playing fades out under it over d.
func (p *Player) crossTo(at int, d, in time.Duration) {
	p.tellListened(true)
	if !p.isArmed() {
		// Late: it fades from the next frame decoded.
		p.arm(p.out.Position(), d, nil)
	}
	a := p.armed
	out, s := p.out, p.stream
	level, gain := p.fade.detach()
	p.out, p.outDec, p.stream, p.deck, p.armed = nil, nil, nil, nil, nil
	p.fadeInNext = in
	p.crossNext = &crossing{with: out, frame: a.frame, join: a.join, stems: a.in}
	p.loadAttempt(at, 0, true, 0, 1, 0)
	// Two songs together may pass full scale where neither does alone.
	retainTailClip()
	t := &tail{out: out, s: s, clipping: true}
	t.fade.gain = gain
	t.fade.attach(out, level)
	p.tail = t
	if !p.playing {
		p.cutTail()
		return
	}
	// Its deck takes it down; it goes once that is done, and its echo,
	// if it is thrown into one, has rung out.
	left := a.at + a.d - out.Position() + 200*time.Millisecond
	if j := a.join; j != nil && j.echo {
		left += throwShut + throwRepeats*throwRepeat(bentBeat(j))
	}
	time.AfterFunc(max(left, 0), func() {
		p.post(func() {
			if p.tail == t {
				p.tail = nil
				t.close()
			}
		})
	})
}

// skipFade is how long a song moved on from by hand fades out, and the one
// moved to fades in, where songs go into each other: a moment, not a
// transition, which a press asks to be over.
const skipFade = 800 * time.Millisecond

// skipFades reports whether moving by hand to the track at order[at] fades
// the song playing out under it: both songs, one playing, songs set to go
// into each other.
func (p *Player) skipFades(at int) bool {
	if p.out == nil || !p.playing || !p.out.Playing() || p.track == nil || p.track.ProgramID != 0 {
		return false
	}
	if p.crossfade() <= 0 && !p.smart() {
		return false
	}
	if at < 0 || at >= len(p.order) {
		return false
	}
	next := p.queue[p.order[at]]
	return next.ProgramID == 0 && QueueIdentity(&next) != QueueIdentity(p.track)
}

// leave takes the track playing from the player as a tail, playing on as
// it is, for stop to leave alone.
func (p *Player) leave() *tail {
	p.cutTail()
	level, gain := p.fade.detach()
	t := &tail{out: p.out, s: p.stream}
	t.fade.gain = gain
	t.fade.attach(t.out, level)
	p.out, p.outDec, p.stream, p.deck, p.armed = nil, nil, nil, nil, nil
	return t
}

// fadeAway fades the tail t out over d under what plays next, and closes it.
func (p *Player) fadeAway(t *tail, d time.Duration) {
	p.tail = t
	if !t.clipping {
		t.clipping = true
		retainTailClip()
	}
	t.fade.fade(0, d, func() {
		p.post(func() {
			if p.tail == t {
				p.tail = nil
			}
			t.close()
		})
	})
}

// cutTail fades out quickly what still fades out under the track playing.
func (p *Player) cutTail() {
	t := p.tail
	if t == nil {
		return
	}
	p.tail = nil
	t.fade.fade(0, fadeOut, func() { p.post(t.close) })
}

// leastFade is the shortest fade worth one: under it two songs just change.
const leastFade = 800 * time.Millisecond

// fadeRoom is how long songs of lengths out and in fade into each other,
// asked to for d: no more than a quarter of either, so a short song is not
// half fading, and 0 where that leaves less than leastFade.
func fadeRoom(d, out, in time.Duration) time.Duration {
	if out > 0 {
		d = min(d, out/4)
	}
	if in > 0 {
		d = min(d, in/4)
	}
	if d < leastFade {
		return 0
	}
	return d
}
