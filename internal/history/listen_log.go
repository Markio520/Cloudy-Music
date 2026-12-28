package history

import (
	"bufio"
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

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Beijing is UTC+8, used as the calendar boundary for weekly listening ledgers.
var Beijing = time.FixedZone("CST", 8*60*60)

// ListenAfter is the minimum playback duration for a song to be recorded in
// the listening ledger (unless played to completion).
const ListenAfter = 30 * time.Second

// LedgerLogMax is the size threshold after which ledger.log is truncated.
const LedgerLogMax = 256 << 10

// ListenEntry is one recorded play in a listening ledger.
// Historical device and reporting fields are preserved when rewriting a week.
type ListenEntry struct {
	Track model.Track `json:"t"`
	At    int64       `json:"at"` // Unix milliseconds
	Secs  int         `json:"s"`
	Dev   string      `json:"d,omitempty"` // empty for this computer
	DevID string      `json:"di,omitempty"`
	Src   string      `json:"src,omitempty"`
	Told  bool        `json:"n,omitempty"`
}

// Time returns the start time of the play.
func (e *ListenEntry) Time() time.Time { return time.UnixMilli(e.At) }

// PlayID uniquely identifies a play: the same song, started at the same
// moment, on the same device.
type PlayID struct {
	Song string
	At   int64
	Dev  string
}

// IDOf returns the PlayID for e.
func IDOf(e *ListenEntry) PlayID { return PlayID{PlayKey(&e.Track), e.At, e.Dev} }

// WeekStartOf returns the Sunday 00:00 Beijing time starting the week of t.
func WeekStartOf(t time.Time) time.Time {
	b := t.In(Beijing)
	y, m, d := b.Date()
	return time.Date(y, m, d-int(b.Weekday()), 0, 0, 0, 0, Beijing)
}

// DayStartOf returns Beijing's midnight starting the day of t.
func DayStartOf(t time.Time) time.Time {
	y, m, d := t.In(Beijing).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, Beijing)
}

// WeekFile returns the weekly ledger filename for a week starting at start.
func WeekFile(start time.Time) string {
	return "week-" + start.Format("2006-01-02") + ".json"
}

// IsWeekFile reports whether name is a valid Sunday-aligned weekly ledger file.
func IsWeekFile(name string) bool {
	day, err := time.ParseInLocation("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(name, "week-"), ".json"), Beijing)
	return err == nil && day.Weekday() == time.Sunday
}

// SortPlays sorts plays in ascending order of start timestamp.
func SortPlays(plays []ListenEntry) {
	slices.SortStableFunc(plays, func(x, y ListenEntry) int {
		switch {
		case x.At < y.At:
			return -1
		case x.At > y.At:
			return 1
		}
		return 0
	})
}

// CountsAsSong reports whether t is a song recorded by the ledger (excluding
// podcast episodes).
func CountsAsSong(t *model.Track) bool {
	if t == nil || t.ProgramID != 0 {
		return false
	}
	return (t.SourceID != "" && t.SourceKey != "") || t.ID > 0 || t.LocalPath != ""
}

// StripTrackForLedger removes transient or bulky fields from t before storing
// it in a listening ledger.
func StripTrackForLedger(t model.Track) model.Track {
	t.Privilege, t.Reason, t.Description = nil, "", ""
	return t
}

// ListenSources maps internal playback source keys to display labels.
var ListenSources = map[string]string{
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

// ReadLedger reads an account's plays (earliest first) and its ledger start
// timestamp (0 if metadata is missing or invalid) from baseDir/<uid>.
// Non-Sunday legacy week files are automatically migrated to Sunday-aligned files.
func ReadLedger(baseDir string, uid int64) ([]ListenEntry, int64) {
	dir := filepath.Join(baseDir, strconv.FormatInt(uid, 10))
	var meta struct {
		Since int64 `json:"since"`
	}
	if b, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		if err := json.Unmarshal(b, &meta); err != nil || meta.Since < 0 {
			meta.Since = 0
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "week-*.json"))
	var plays []ListenEntry
	have := map[PlayID]bool{}
	var old []string
	complete := true
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			complete = false
			continue
		}
		var week []ListenEntry
		if json.Unmarshal(b, &week) != nil {
			complete = false
			continue
		}
		if !IsWeekFile(filepath.Base(f)) {
			old = append(old, f)
		}
		for i := range week {
			if id := IDOf(&week[i]); !have[id] {
				have[id] = true
				plays = append(plays, week[i])
			}
		}
	}
	SortPlays(plays)
	// Migration replaces Sunday files. A partial read must never overwrite
	// an unreadable destination or remove the original Monday files.
	if complete && len(old) > 0 {
		MoveWeeks(baseDir, uid, plays, old)
	}
	return plays, meta.Since
}

// MoveWeeks rewrites plays into Sunday-aligned week files and removes old
// non-Sunday week files once all new files are written successfully.
func MoveWeeks(baseDir string, uid int64, plays []ListenEntry, old []string) {
	dir := filepath.Join(baseDir, strconv.FormatInt(uid, 10))
	byWeek := map[time.Time][]ListenEntry{}
	for i := range plays {
		w := WeekStartOf(plays[i].Time())
		byWeek[w] = append(byWeek[w], plays[i])
	}
	for w, week := range byWeek {
		b, err := json.Marshal(week)
		if err == nil {
			err = writeFileAtomic(filepath.Join(dir, WeekFile(w)), b, 0o600)
		}
		if err != nil {
			log.Printf("listening: moving the weeks to Sunday: %v", err)
			return
		}
	}
	for _, f := range old {
		os.Remove(f)
	}
	LedgerNote(baseDir, uid, "weeks now begin on Sunday: %d plays moved out of %d files", len(plays), len(old))
}

// WriteLedgerMeta atomically writes meta.json for uid under baseDir.
func WriteLedgerMeta(baseDir string, uid int64, since int64) error {
	b, err := json.Marshal(map[string]int64{"since": since})
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(baseDir, strconv.FormatInt(uid, 10), "meta.json"), b, 0o600)
}

// MissingFromWeeks returns plays present on disk in the named weeks that are
// absent from plays, preventing concurrent instances from losing each other's plays.
func MissingFromWeeks(baseDir string, uid int64, plays []ListenEntry, weeks map[int64]bool) []ListenEntry {
	dir := filepath.Join(baseDir, strconv.FormatInt(uid, 10))
	have := map[PlayID]bool{}
	for i := range plays {
		have[IDOf(&plays[i])] = true
	}
	var out []ListenEntry
	for w := range weeks {
		b, err := os.ReadFile(filepath.Join(dir, WeekFile(time.Unix(w, 0).In(Beijing))))
		if err != nil {
			continue
		}
		var week []ListenEntry
		if json.Unmarshal(b, &week) != nil {
			continue
		}
		for i := range week {
			if id := IDOf(&week[i]); !have[id] {
				have[id] = true
				out = append(out, week[i])
			}
		}
	}
	return out
}

// WeekSummary formats a short diagnostic summary of plays and the week of at.
func WeekSummary(plays []ListenEntry, at time.Time) string {
	start := WeekStartOf(at)
	week := WeekPlays(plays, start, start.AddDate(0, 0, 7))
	secs := TotalSeconds(week)
	return fmt.Sprintf("%d plays; week %s: %d plays, %d s", len(plays), start.Format("01-02"), len(week), secs)
}

// LedgerNote appends a timestamped diagnostic line to baseDir/<uid>/ledger.log.
func LedgerNote(baseDir string, uid int64, format string, args ...any) {
	if baseDir == "" || uid == 0 {
		return
	}
	path := filepath.Join(baseDir, strconv.FormatInt(uid, 10), "ledger.log")
	line := time.Now().Format("2006-01-02 15:04:05 ") + fmt.Sprintf(format, args...) + "\n"
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(path); err == nil && fi.Size() > LedgerLogMax {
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

// LedgerWriter serializes asynchronous weekly ledger writes per file path so
// an older write never overwrites a newer one, even if a newer write fails.
type LedgerWriter struct {
	mu        sync.Mutex
	gen       int64
	latestGen map[string]int64
	last      map[string]int64
	pending   sync.WaitGroup
}

// WriteWeeks writes the specified weeks of plays for uid under baseDir off the
// caller's goroutine.
func (lw *LedgerWriter) WriteWeeks(baseDir string, uid int64, plays []ListenEntry, weeks map[int64]bool) {
	dir := filepath.Join(baseDir, strconv.FormatInt(uid, 10))
	byWeek := map[int64][]ListenEntry{}
	for i := range plays {
		w := WeekStartOf(plays[i].Time()).Unix()
		if weeks[w] {
			byWeek[w] = append(byWeek[w], plays[i])
		}
	}
	for w := range weeks {
		b, err := json.Marshal(byWeek[w])
		if err != nil {
			continue
		}
		path := filepath.Join(dir, WeekFile(time.Unix(w, 0).In(Beijing)))
		lw.mu.Lock()
		lw.gen++
		gen := lw.gen
		if lw.latestGen == nil {
			lw.latestGen = map[string]int64{}
		}
		lw.latestGen[path] = gen
		lw.mu.Unlock()
		lw.pending.Add(1)
		go func() {
			defer lw.pending.Done()
			lw.mu.Lock()
			defer lw.mu.Unlock()
			if gen < lw.latestGen[path] || gen <= lw.last[path] {
				return
			}
			if err := writeFileAtomic(path, b, 0o600); err != nil {
				log.Printf("listening: %v", err)
				return
			}
			if lw.last == nil {
				lw.last = map[string]int64{}
			}
			lw.last[path] = gen
		}()
	}
}

// Wait blocks until all pending background week writes have finished.
func (lw *LedgerWriter) Wait() {
	lw.pending.Wait()
}

// AppendNDJSON appends a single ListenEntry as a JSON line to path, creating
// parent directories as needed.
func AppendNDJSON(path string, e ListenEntry) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// ReadNDJSON reads ListenEntry records from an NDJSON file at path, skipping
// empty or malformed lines, deduplicated by PlayID and sorted earliest first.
func ReadNDJSON(path string) ([]ListenEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var plays []ListenEntry
	have := map[PlayID]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e ListenEntry
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if id := IDOf(&e); !have[id] {
			have[id] = true
			plays = append(plays, e)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	SortPlays(plays)
	return plays, nil
}

// FilterByTimeRange returns plays whose start timestamp falls in [start, end).
// Plays need not be pre-sorted; the returned slice preserves input order.
func FilterByTimeRange(plays []ListenEntry, start, end time.Time) []ListenEntry {
	from, to := start.UnixMilli(), end.UnixMilli()
	var out []ListenEntry
	for i := range plays {
		if plays[i].At >= from && plays[i].At < to {
			out = append(out, plays[i])
		}
	}
	return out
}

// TotalSeconds returns the sum of listened seconds across plays.
func TotalSeconds(plays []ListenEntry) int {
	total := 0
	for i := range plays {
		total += plays[i].Secs
	}
	return total
}
