package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Existing ledgers are partitioned by numeric folder and by week.
// Keep historical device and reporting fields when rewriting a week.
type listenEntry struct {
	Track model.Track `json:"t"`
	At    int64       `json:"at"` // Unix milliseconds
	Secs  int         `json:"s"`
	Dev   string      `json:"d,omitempty"` // empty for this computer
	DevID string      `json:"di,omitempty"`
	Src   string      `json:"src,omitempty"`
	Told  bool        `json:"n,omitempty"`
}

func (e *listenEntry) at() time.Time { return time.UnixMilli(e.At) }

type listenState struct {
	uid     int64
	loaded  bool
	plays   []listenEntry // earliest first
	since   int64         // start of known coverage, Unix milliseconds
	gen     int
	src     string
	reports map[int64]*weekReport
	repGen  int
}

const listenAfter = 30 * time.Second

// Weeks begin on Sunday at midnight in Beijing.
func weekStartOf(t time.Time) time.Time {
	b := t.In(beijing)
	y, m, d := b.Date()
	return time.Date(y, m, d-int(b.Weekday()), 0, 0, 0, 0, beijing)
}

// dayStartOf is Beijing's midnight starting the day t is in.
func dayStartOf(t time.Time) time.Time {
	y, m, d := t.In(beijing).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, beijing)
}

// listenDir is where the accounts' ledgers are kept; tests replace it.
var listenDir = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "listening"), nil
}

// openLedger selects an existing ledger namespace explicitly, without a login.
func (a *app) openLedger(uid int64) *listenState {
	l := &a.listen
	if l.loaded && l.uid == uid {
		return l
	}
	was := l.uid
	*l = listenState{uid: uid, loaded: true}
	plays, since := readLedger(uid)
	ledgerNote(uid, "load (account was %d): %s", was, weekSummary(plays, time.Now()))
	if since == 0 {
		// Keep the weeks already on disk. Their plays may predate full
		// coverage, so start coverage at repair time when the date is lost.
		// history.json is shared and cannot identify whose plays it kept.
		since = time.Now().UnixMilli()
		writeLedgerMeta(uid, since)
	}
	l.plays, l.since = plays, since
	l.gen++
	return l
}

// readLedger reads an account's plays, the earliest first, and when the
// ledger began, 0 if there is no valid metadata.
func readLedger(uid int64) ([]listenEntry, int64) {
	dir, err := listenDir()
	if err != nil {
		return nil, 0
	}
	dir = filepath.Join(dir, strconv.FormatInt(uid, 10))
	var meta struct {
		Since int64 `json:"since"`
	}
	if b, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		if err := json.Unmarshal(b, &meta); err != nil || meta.Since < 0 {
			meta.Since = 0
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "week-*.json"))
	var plays []listenEntry
	have := map[playID]bool{}
	var old []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var week []listenEntry
		if json.Unmarshal(b, &week) != nil {
			continue
		}
		// A file of the weeks before Sunday began them, or one an older
		// Cloudy on the same data wrote since: its plays go into the weeks
		// they are in now.
		if !isWeekFile(filepath.Base(f)) {
			old = append(old, f)
		}
		for i := range week {
			if id := idOf(&week[i]); !have[id] {
				have[id] = true
				plays = append(plays, week[i])
			}
		}
	}
	sortPlays(plays)
	if len(old) > 0 {
		moveWeeks(uid, dir, plays, old)
	}
	return plays, meta.Since
}

// isWeekFile reports whether name is the file of a week as weeks are now:
// one starting on a Sunday.
func isWeekFile(name string) bool {
	day, err := time.ParseInLocation("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(name, "week-"), ".json"), beijing)
	return err == nil && day.Weekday() == time.Sunday
}

// moveWeeks writes plays into the files of the weeks they are in, then
// takes away the old files, of weeks that began on another day. A week
// that fails to write keeps the old files, to try again the next time.
func moveWeeks(uid int64, dir string, plays []listenEntry, old []string) {
	byWeek := map[time.Time][]listenEntry{}
	for i := range plays {
		w := weekStartOf(plays[i].at())
		byWeek[w] = append(byWeek[w], plays[i])
	}
	for w, week := range byWeek {
		b, err := json.Marshal(week)
		if err == nil {
			err = writeFileAtomic(filepath.Join(dir, weekFile(w)), b, 0o600)
		}
		if err != nil {
			log.Printf("listening: moving the weeks to Sunday: %v", err)
			return
		}
	}
	for _, f := range old {
		os.Remove(f)
	}
	ledgerNote(uid, "weeks now begin on Sunday: %d plays moved out of %d files", len(plays), len(old))
}

func sortPlays(plays []listenEntry) {
	slices.SortStableFunc(plays, func(x, y listenEntry) int {
		switch {
		case x.At < y.At:
			return -1
		case x.At > y.At:
			return 1
		}
		return 0
	})
}

// countsAsSong reports whether t is a song the ledger keeps: not a
// podcast's episode.
func countsAsSong(t *model.Track) bool {
	return t.ProgramID == 0 && (t.ID > 0 || t.LocalPath != "")
}

// keptTrack is t as the ledger keeps it, without what changes or is long.
func keptTrack(t model.Track) model.Track {
	t = persistentTrack(t)
	t.Privilege, t.Reason, t.Description = nil, "", ""
	return t
}

func weekFile(start time.Time) string {
	return "week-" + start.Format("2006-01-02") + ".json"
}

// ledgerWrites keeps each file to the latest version written, writes
// running off the main thread.
var ledgerWrites struct {
	sync.Mutex
	gen  int64
	last map[string]int64
	// pending counts the writes not done yet, for tests to wait on.
	pending sync.WaitGroup
}

// writeLedgerWeeks writes the weeks of plays named, off the main thread.
func writeLedgerWeeks(uid int64, plays []listenEntry, weeks map[int64]bool) {
	dir, err := listenDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, strconv.FormatInt(uid, 10))
	byWeek := map[int64][]listenEntry{}
	for i := range plays {
		w := weekStartOf(plays[i].at()).Unix()
		if weeks[w] {
			byWeek[w] = append(byWeek[w], plays[i])
		}
	}
	for w := range weeks {
		b, err := json.Marshal(byWeek[w])
		if err != nil {
			continue
		}
		path := filepath.Join(dir, weekFile(time.Unix(w, 0).In(beijing)))
		ledgerWrites.Lock()
		ledgerWrites.gen++
		gen := ledgerWrites.gen
		ledgerWrites.Unlock()
		ledgerWrites.pending.Add(1)
		go func() {
			defer ledgerWrites.pending.Done()
			w := &ledgerWrites
			w.Lock()
			defer w.Unlock()
			if w.last == nil {
				w.last = map[string]int64{}
			}
			if gen <= w.last[path] {
				return
			}
			if err := writeFileAtomic(path, b, 0o600); err != nil {
				log.Printf("listening: %v", err)
				return
			}
			w.last[path] = gen
		}()
	}
}

func writeLedgerMeta(uid int64, since int64) {
	dir, err := listenDir()
	if err != nil {
		return
	}
	b, _ := json.Marshal(map[string]int64{"since": since})
	if err := writeFileAtomic(filepath.Join(dir, strconv.FormatInt(uid, 10), "meta.json"), b, 0o600); err != nil {
		log.Printf("listening: %v", err)
	}
}

// keepPlay adds a play to the ledger, and writes its week.
func (a *app) keepPlay(e listenEntry) {
	l := &a.listen
	l.plays = append(l.plays, e)
	if n := len(l.plays); n > 1 && l.plays[n-2].At > e.At {
		sortPlays(l.plays)
	}
	l.gen++
	a.saveLedgerWeeks(map[int64]bool{weekStartOf(e.at()).Unix(): true})
}

// playID tells plays apart: the same song, started at the same moment, on
// the same device, is the one play.
type playID struct {
	song string
	at   int64
	dev  string
}

func idOf(e *listenEntry) playID { return playID{playKey(&e.Track), e.At, e.Dev} }

// saveLedgerWeeks writes the weeks named of the signed-in account's ledger.
// What a week's file holds that the ledger has not, another copy of Cloudy
// on the same data wrote it: it comes into the ledger first, so that no
// write takes a play off the disk.
func (a *app) saveLedgerWeeks(weeks map[int64]bool) {
	l := &a.listen
	if lost := missingFromWeeks(l.uid, l.plays, weeks); len(lost) > 0 {
		ledgerNote(l.uid, "week files held %d plays the ledger had not; kept", len(lost))
		l.plays = append(l.plays, lost...)
		sortPlays(l.plays)
		l.gen++
	}
	writeLedgerWeeks(l.uid, l.plays, weeks)
	for w := range weeks {
		ledgerNote(l.uid, "write: %s", weekSummary(l.plays, time.Unix(w, 0)))
	}
}

// missingFromWeeks is the plays the files of weeks hold that plays has not.
func missingFromWeeks(uid int64, plays []listenEntry, weeks map[int64]bool) []listenEntry {
	dir, err := listenDir()
	if err != nil {
		return nil
	}
	dir = filepath.Join(dir, strconv.FormatInt(uid, 10))
	have := map[playID]bool{}
	for i := range plays {
		have[idOf(&plays[i])] = true
	}
	var out []listenEntry
	for w := range weeks {
		b, err := os.ReadFile(filepath.Join(dir, weekFile(time.Unix(w, 0).In(beijing))))
		if err != nil {
			continue
		}
		var week []listenEntry
		if json.Unmarshal(b, &week) != nil {
			continue
		}
		for i := range week {
			if id := idOf(&week[i]); !have[id] {
				have[id] = true
				out = append(out, week[i])
			}
		}
	}
	return out
}

// weekSummary says how many plays the ledger has, and how many and how
// long in the week at is in, for ledger.log.
func weekSummary(plays []listenEntry, at time.Time) string {
	start := weekStartOf(at)
	week := weekPlays(plays, start, start.AddDate(0, 0, 7))
	secs := 0
	for i := range week {
		secs += week[i].Secs
	}
	return fmt.Sprintf("%d plays; week %s: %d plays, %d s", len(plays), start.Format("01-02"), len(week), secs)
}

// ledgerLogMax is how long ledger.log grows before it starts again.
const ledgerLogMax = 256 << 10

// ledgerNote adds a line to the account's ledger.log: when the ledger was
// read and written, and how much this week held each time, so that a week
// that shrinks shows how.
func ledgerNote(uid int64, format string, args ...any) {
	dir, err := listenDir()
	if err != nil || uid == 0 {
		return
	}
	path := filepath.Join(dir, strconv.FormatInt(uid, 10), "ledger.log")
	line := time.Now().Format("2006-01-02 15:04:05 ") + fmt.Sprintf(format, args...) + "\n"
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(path); err == nil && fi.Size() > ledgerLogMax {
		flags |= os.O_TRUNC
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return
	}
	f.WriteString(line)
	f.Close()
}

// keepListened keeps a song played in Cloudy, once heard long enough.
func (a *app) keepListened(t model.Track, played time.Duration, ended bool, now time.Time) {
	if !countsAsSong(&t) || (!ended && played < listenAfter) {
		return
	}
	secs := int(played.Seconds())
	if ended && t.Duration > 0 {
		secs = int(t.Duration / 1000)
	}
	a.keepPlay(listenEntry{Track: keptTrack(t), At: now.Add(-time.Duration(secs) * time.Second).UnixMilli(), Secs: secs, Src: a.listen.src})
}

// Where the queue playing came from, as the ledger keeps it, and what the
// report calls it.
var listenSources = map[string]string{
	"fm":       "私人 FM",
	"heart":    "心动模式",
	"style":    "风格推荐",
	"daily":    "每日推荐",
	"playlist": "歌单",
	"liked":    "我喜欢",
	"album":    "专辑",
	"artist":   "歌手页",
	"search":   "搜索",
	"local":    "本地",
	"recent":   "最近播放",
	"week":     "听歌周报",
	"home":     "首页",
	"other":    "其他",
}
