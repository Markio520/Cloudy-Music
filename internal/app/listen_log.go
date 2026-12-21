package app

import (
	"log"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/history"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// Existing ledgers are partitioned by numeric folder and by week.
// Keep historical device and reporting fields when rewriting a week.
type listenEntry = history.ListenEntry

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

const listenAfter = history.ListenAfter

// Weeks begin on Sunday at midnight in Beijing.
func weekStartOf(t time.Time) time.Time { return history.WeekStartOf(t) }

// dayStartOf is Beijing's midnight starting the day t is in.
func dayStartOf(t time.Time) time.Time { return history.DayStartOf(t) }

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
	return history.ReadLedger(dir, uid)
}

// isWeekFile reports whether name is the file of a week as weeks are now:
// one starting on a Sunday.
func isWeekFile(name string) bool { return history.IsWeekFile(name) }

func sortPlays(plays []listenEntry) { history.SortPlays(plays) }

// countsAsSong reports whether t is a song the ledger keeps: not a
// podcast's episode.
func countsAsSong(t *model.Track) bool { return history.CountsAsSong(t) }

// keptTrack is t as the ledger keeps it, without what changes or is long.
func keptTrack(t model.Track) model.Track {
	return history.StripTrackForLedger(persistentTrack(t))
}

func weekFile(start time.Time) string { return history.WeekFile(start) }

// ledgerWriter keeps each file to the latest version written, writes
// running off the main thread.
var ledgerWriter history.LedgerWriter

// writeLedgerWeeks writes the weeks of plays named, off the main thread.
func writeLedgerWeeks(uid int64, plays []listenEntry, weeks map[int64]bool) {
	dir, err := listenDir()
	if err != nil {
		return
	}
	ledgerWriter.WriteWeeks(dir, uid, plays, weeks)
}

func writeLedgerMeta(uid int64, since int64) {
	dir, err := listenDir()
	if err != nil {
		return
	}
	if err := history.WriteLedgerMeta(dir, uid, since); err != nil {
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
	a.saveLedgerWeeks(map[int64]bool{weekStartOf(e.Time()).Unix(): true})
}

// playID tells plays apart: the same song, started at the same moment, on
// the same device, is the one play.
type playID = history.PlayID

func idOf(e *listenEntry) playID { return history.IDOf(e) }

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
	return history.MissingFromWeeks(dir, uid, plays, weeks)
}

// weekSummary says how many plays the ledger has, and how many and how
// long in the week at is in, for ledger.log.
func weekSummary(plays []listenEntry, at time.Time) string {
	return history.WeekSummary(plays, at)
}

// ledgerLogMax is how long ledger.log grows before it starts again.
const ledgerLogMax = history.LedgerLogMax

// ledgerNote adds a line to the account's ledger.log: when the ledger was
// read and written, and how much this week held each time, so that a week
// that shrinks shows how.
func ledgerNote(uid int64, format string, args ...any) {
	dir, err := listenDir()
	if err != nil || uid == 0 {
		return
	}
	history.LedgerNote(dir, uid, format, args...)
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
var listenSources = history.ListenSources
