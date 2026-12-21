package app

import (
	"time"

	"github.com/Markio520/Cloudy-Music/internal/history"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// What the ledger tells of a week, and of all of it.

// songStat is a song of a week, and how often and long it was heard.
type songStat = history.SongStat

// nameStat is a singer, an album or a source of a week: how often its
// songs were played, how many of them, and a cover to show it by.
type nameStat = history.NameStat

// weekReport is one week of the ledger, Sunday to Saturday by Beijing's
// clock.
type weekReport struct {
	raw             *history.WeekReport
	start           time.Time // Sunday, Beijing's midnight
	plays           []listenEntry
	secs            int // heard, all told
	count           int // plays
	songs           []songStat
	artists, albums []nameStat
	days            [7]int  // seconds heard each day
	hours           [24]int // plays by the hour they started, on this computer's clock
	phone, computer int
	sources         []nameStat // where Cloudy's plays came from, the most first
	late            *listenEntry
	loop            songStat
	loopDay         time.Time
	fresh           int
	freshKnown      bool
	partial         bool
}

func wrapWeekReport(hr *history.WeekReport) *weekReport {
	if hr == nil {
		return nil
	}
	return &weekReport{
		raw:        hr,
		start:      hr.Start,
		plays:      hr.Plays,
		secs:       hr.Secs,
		count:      hr.Count,
		songs:      hr.Songs,
		artists:    hr.Artists,
		albums:     hr.Albums,
		days:       hr.Days,
		hours:      hr.Hours,
		phone:      hr.Phone,
		computer:   hr.Computer,
		sources:    hr.Sources,
		late:       hr.Late,
		loop:       hr.Loop,
		loopDay:    hr.LoopDay,
		fresh:      hr.Fresh,
		freshKnown: hr.FreshKnown,
		partial:    hr.Partial,
	}
}

func (r *weekReport) unwrap() *history.WeekReport {
	if r == nil {
		return nil
	}
	if r.raw != nil {
		return r.raw
	}
	return &history.WeekReport{
		Start:      r.start,
		Plays:      r.plays,
		Secs:       r.secs,
		Count:      r.count,
		Songs:      r.songs,
		Artists:    r.artists,
		Albums:     r.albums,
		Days:       r.days,
		Hours:      r.hours,
		Phone:      r.phone,
		Computer:   r.computer,
		Sources:    r.sources,
		Late:       r.late,
		Loop:       r.loop,
		LoopDay:    r.loopDay,
		Fresh:      r.fresh,
		FreshKnown: r.freshKnown,
		Partial:    r.partial,
	}
}

// end is the Sunday after the week.
func (r *weekReport) end() time.Time { return r.start.AddDate(0, 0, 7) }

// tracks is the week's songs, the most played first.
func (r *weekReport) tracks() []model.Track { return r.unwrap().Tracks() }

// secsUntil is how long was heard in the week before at.
func (r *weekReport) secsUntil(at time.Time) int { return r.unwrap().SecsUntil(at) }

// isPhone reports whether a device name is a phone's or a tablet's.
func isPhone(dev string) bool { return history.IsPhone(dev) }

// playKey tells songs apart in a report: by a stored ID, or a file's path.
func playKey(t *model.Track) string { return history.PlayKey(t) }

// weekPlays is the plays of all within [start, end), all being the
// earliest first.
func weekPlays(all []listenEntry, start, end time.Time) []listenEntry {
	return history.WeekPlays(all, start, end)
}

// buildReport works out the week starting at start from all the ledger's
// plays, the earliest first; since is when the ledger began.
func buildReport(all []listenEntry, start time.Time, since int64) *weekReport {
	return wrapWeekReport(history.BuildReport(all, start, since))
}

// report is the week starting at start, worked out once per change of the
// ledger.
func (a *app) report(start time.Time) *weekReport {
	l := &a.listen
	if l.reports == nil || l.repGen != l.gen {
		l.reports, l.repGen = map[int64]*weekReport{}, l.gen
	}
	if r := l.reports[start.Unix()]; r != nil {
		return r
	}
	r := buildReport(l.plays, start, l.since)
	l.reports[start.Unix()] = r
	return r
}

// listenWeeks is the weeks the ledger has plays in, from its first to the
// one now is in, the earliest first.
func listenWeeks(all []listenEntry, now time.Time) []time.Time {
	return history.ListenWeeks(all, now)
}

// listenDays is the seconds heard each of Beijing's days, by its start.
func listenDays(all []listenEntry) map[int64]int {
	return history.ListenDays(all)
}

// streakTo is how many days in a row up to now's had plays, counting from
// yesterday when today has none yet, and the first of them.
func streakTo(days map[int64]int, now time.Time) (int, time.Time) {
	return history.StreakTo(days, now)
}

// longestStreak is the most days in a row that had plays.
func longestStreak(days map[int64]int) int {
	return history.LongestStreak(days)
}

// weekLength says seconds heard as "2 小时 47 分" or "35 分钟".
func weekLength(secs int) string { return history.WeekLength(secs) }

// weekRange names the week starting at start, as "11.23 – 11.29".
func weekRange(start time.Time) string { return history.WeekRange(start) }

// weekNumber is the ISO week of the year the week from start is mostly in:
// that of its Monday, the week starting the Sunday before.
func weekNumber(start time.Time) int { return history.WeekNumber(start) }

// weekdayOf is t's day of the week, 0 for Sunday, by Beijing's clock.
func weekdayOf(t time.Time) int { return history.WeekdayOf(t) }

// topArtists names the singers of r, the most played first, n of them at most.
func topArtists(r *weekReport, n int) string { return history.TopArtists(r.unwrap(), n) }

// percentChange says how secs compares with before, as "+18%", or "" when
// there is nothing to compare with.
func percentChange(secs, before int) string { return history.PercentChange(secs, before) }

// devicesLine says how a week's plays split between phones and computers.
func devicesLine(r *weekReport) string { return history.DevicesLine(r.unwrap()) }

// groupDigits writes n with commas, as 10,016.
func groupDigits(n int) string { return history.GroupDigits(n) }

// weekdayShort names t's day of the week in one character, 一 to 日.
func weekdayShort(t time.Time) string { return history.WeekdayShort(t) }

// sameSpanChange compares the elapsed part of this week with last week's.
func sameSpanChange(r, last *weekReport, now time.Time) string {
	return history.SameSpanChange(r.unwrap(), last.unwrap(), now)
}
