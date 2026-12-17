package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// What the ledger tells of a week, and of all of it.

// songStat is a song of a week, and how often and long it was heard.
type songStat struct {
	Track model.Track
	Plays int
	Secs  int
}

// nameStat is a singer, an album or a source of a week: how often its
// songs were played, how many of them, and a cover to show it by.
type nameStat struct {
	ID    int64
	Name  string
	Plays int
	Songs int
	Cover string
}

// weekReport is one week of the ledger, Sunday to Saturday by Beijing's
// clock.
type weekReport struct {
	start time.Time // Sunday, Beijing's midnight
	plays []listenEntry

	secs  int // heard, all told
	count int // plays
	songs []songStat
	// artists and albums, the most played first.
	artists, albums []nameStat
	days            [7]int  // seconds heard each day
	hours           [24]int // plays by the hour they started, on this computer's clock
	phone, computer int
	sources         []nameStat // where Cloudy's plays came from, the most first
	// late is the play that started latest at night, if one did after 22:00.
	late *listenEntry
	// loop is the song played most in one day, on loopDay, if twice or more.
	loop    songStat
	loopDay time.Time
	// fresh is how many songs were heard the first time that week, known
	// once the ledger reaches a month before it.
	fresh      int
	freshKnown bool
	// partial says the ledger cannot establish full coverage for the week.
	partial bool
}

// end is the Sunday after the week.
func (r *weekReport) end() time.Time { return r.start.AddDate(0, 0, 7) }

// tracks is the week's songs, the most played first.
func (r *weekReport) tracks() []model.Track {
	out := make([]model.Track, len(r.songs))
	for i := range r.songs {
		out[i] = r.songs[i].Track
	}
	return out
}

// isPhone reports whether a device name is a phone's or a tablet's.
func isPhone(dev string) bool {
	switch dev {
	case "phone", "android", "iphone", "ios", "ipad", "harmony", "harmonyos", "wp", "aphone":
		return true
	}
	return false
}

// playKey tells songs apart in a report: by a stored ID, or a file's path.
func playKey(t *model.Track) string {
	if t.ID > 0 {
		return "id:" + idText(t.ID)
	}
	return "file:" + t.LocalPath
}

func idText(n int64) string { return strconv.FormatInt(n, 10) }

// weekPlays is the plays of all within [start, end), all being the
// earliest first.
func weekPlays(all []listenEntry, start, end time.Time) []listenEntry {
	from, to := start.UnixMilli(), end.UnixMilli()
	i, _ := slices.BinarySearchFunc(all, from, func(e listenEntry, t int64) int { return cmpInt(e.At, t) })
	j, _ := slices.BinarySearchFunc(all, to, func(e listenEntry, t int64) int { return cmpInt(e.At, t) })
	return all[i:j]
}

func cmpInt(x, y int64) int {
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}

// buildReport works out the week starting at start from all the ledger's
// plays, the earliest first; since is when the ledger began.
func buildReport(all []listenEntry, start time.Time, since int64) *weekReport {
	r := &weekReport{start: start}
	r.plays = weekPlays(all, start, r.end())
	r.partial = since > start.UnixMilli()
	r.freshKnown = since <= start.AddDate(0, 0, -28).UnixMilli()
	songs := map[string]*songStat{}
	var order []string
	type dayKey struct {
		song string
		day  int
	}
	perDay := map[dayKey]int{}
	artists := map[string]*nameStat{}
	artistSongs := map[string]map[string]bool{}
	albums := map[string]*nameStat{}
	albumSongs := map[string]map[string]bool{}
	sources := map[string]int{}
	lateScore := -1
	for i := range r.plays {
		e := &r.plays[i]
		k := playKey(&e.Track)
		s := songs[k]
		if s == nil {
			s = &songStat{Track: e.Track}
			songs[k] = s
			order = append(order, k)
		}
		s.Plays++
		s.Secs += e.Secs
		r.count++
		r.secs += e.Secs
		day := int(e.at().Sub(start) / (24 * time.Hour))
		if day >= 0 && day < 7 {
			r.days[day] += e.Secs
		}
		perDay[dayKey{k, day}]++
		local := e.at().In(time.Local)
		r.hours[local.Hour()]++
		// Minutes after six in the evening, until six in the morning: the
		// later at night, the more; from ten it is late.
		if score := (local.Hour()*60 + local.Minute() - 18*60 + 1440) % 1440; score < 12*60 && score > lateScore {
			lateScore = score
			if score >= 4*60 {
				r.late = e
			}
		}
		if isPhone(e.Dev) {
			r.phone++
		} else {
			r.computer++
		}
		if e.Dev == "" && e.Src != "" {
			sources[e.Src]++
		}
		if len(e.Track.Artists) > 0 && e.Track.Artists[0].Name != "" {
			ar := e.Track.Artists[0]
			n := artists[ar.Name]
			if n == nil {
				n = &nameStat{ID: ar.ID, Name: ar.Name, Cover: e.Track.Album.PicURL}
				artists[ar.Name] = n
				artistSongs[ar.Name] = map[string]bool{}
			}
			n.Plays++
			artistSongs[ar.Name][k] = true
		}
		if al := e.Track.Album; al.Name != "" {
			key := al.Name + "\x00" + idText(al.ID)
			n := albums[key]
			if n == nil {
				n = &nameStat{ID: al.ID, Name: al.Name, Cover: al.PicURL}
				albums[key] = n
				albumSongs[key] = map[string]bool{}
			}
			n.Plays++
			albumSongs[key][k] = true
		}
	}
	for _, k := range order {
		r.songs = append(r.songs, *songs[k])
	}
	slices.SortStableFunc(r.songs, func(x, y songStat) int {
		if x.Plays != y.Plays {
			return y.Plays - x.Plays
		}
		return y.Secs - x.Secs
	})
	for name, n := range artists {
		n.Songs = len(artistSongs[name])
		r.artists = append(r.artists, *n)
	}
	for key, n := range albums {
		n.Songs = len(albumSongs[key])
		r.albums = append(r.albums, *n)
	}
	byPlays := func(x, y nameStat) int {
		if x.Plays != y.Plays {
			return y.Plays - x.Plays
		}
		if x.Songs != y.Songs {
			return y.Songs - x.Songs
		}
		return strings.Compare(x.Name, y.Name)
	}
	slices.SortFunc(r.artists, byPlays)
	slices.SortFunc(r.albums, byPlays)
	for src, n := range sources {
		label := listenSources[src]
		if label == "" {
			label = listenSources["other"]
		}
		r.sources = append(r.sources, nameStat{Name: label, Plays: n})
	}
	slices.SortFunc(r.sources, byPlays)
	for k, n := range perDay {
		if n >= 2 && (n > r.loop.Plays || n == r.loop.Plays && start.AddDate(0, 0, k.day).After(r.loopDay)) {
			r.loop = *songs[k.song]
			r.loop.Plays = n
			r.loopDay = start.AddDate(0, 0, k.day)
		}
	}
	if r.freshKnown {
		before := map[string]bool{}
		for i := range all {
			if all[i].At >= start.UnixMilli() {
				break
			}
			before[playKey(&all[i].Track)] = true
		}
		for _, k := range order {
			if !before[k] {
				r.fresh++
			}
		}
	}
	return r
}

// secsUntil is how long was heard in the week before at.
func (r *weekReport) secsUntil(at time.Time) int {
	n := 0
	for i := range r.plays {
		if r.plays[i].at().Before(at) {
			n += r.plays[i].Secs
		}
	}
	return n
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
	last := weekStartOf(now)
	if len(all) == 0 {
		return []time.Time{last}
	}
	var out []time.Time
	for w := weekStartOf(all[0].at()); !w.After(last); w = w.AddDate(0, 0, 7) {
		out = append(out, w)
	}
	return out
}

// listenDays is the seconds heard each of Beijing's days, by its start.
func listenDays(all []listenEntry) map[int64]int {
	days := map[int64]int{}
	for i := range all {
		days[dayStartOf(all[i].at()).Unix()] += all[i].Secs
	}
	return days
}

// streakTo is how many days in a row up to now's had plays, counting from
// yesterday when today has none yet, and the first of them.
func streakTo(days map[int64]int, now time.Time) (int, time.Time) {
	day := dayStartOf(now)
	if days[day.Unix()] == 0 {
		day = day.AddDate(0, 0, -1)
	}
	n := 0
	first := day
	for days[day.Unix()] > 0 {
		n++
		first = day
		day = day.AddDate(0, 0, -1)
	}
	return n, first
}

// longestStreak is the most days in a row that had plays.
func longestStreak(days map[int64]int) int {
	best := 0
	for d := range days {
		day := time.Unix(d, 0).In(beijing)
		if days[day.AddDate(0, 0, -1).Unix()] > 0 {
			continue
		}
		n := 0
		for days[day.Unix()] > 0 {
			n++
			day = day.AddDate(0, 0, 1)
		}
		best = max(best, n)
	}
	return best
}

// weekLength says seconds heard as "2 小时 47 分" or "35 分钟".
func weekLength(secs int) string {
	m := secs / 60
	switch {
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	case m%60 == 0:
		return fmt.Sprintf("%d 小时", m/60)
	}
	return fmt.Sprintf("%d 小时 %d 分", m/60, m%60)
}

// weekRange names the week starting at start, as "11.23 – 11.29".
func weekRange(start time.Time) string {
	s := start.In(beijing)
	e := s.AddDate(0, 0, 6)
	return fmt.Sprintf("%d.%02d – %d.%02d", s.Month(), s.Day(), e.Month(), e.Day())
}

// weekNumber is the ISO week of the year the week from start is mostly in:
// that of its Monday, the week starting the Sunday before.
func weekNumber(start time.Time) int {
	_, n := start.In(beijing).AddDate(0, 0, 1).ISOWeek()
	return n
}

var weekdays = [7]string{"日", "一", "二", "三", "四", "五", "六"}

// weekdayOf is t's day of the week, 0 for Sunday, by Beijing's clock.
func weekdayOf(t time.Time) int {
	return int(t.In(beijing).Weekday())
}

// topArtists names the singers of r, the most played first, n of them at
// most.
func topArtists(r *weekReport, n int) string {
	var names []string
	for i := range r.artists[:min(n, len(r.artists))] {
		names = append(names, r.artists[i].Name)
	}
	return strings.Join(names, "、")
}

// percentChange says how secs compares with before, as "+18%", or "" when
// there is nothing to compare with.
func percentChange(secs, before int) string {
	if before <= 0 {
		return ""
	}
	p := (secs - before) * 100 / before
	if p >= 0 {
		return fmt.Sprintf("+%d%%", p)
	}
	return fmt.Sprintf("%d%%", p)
}

// devicesLine says how a week's plays split between phones and computers.
func devicesLine(r *weekReport) string {
	n := r.phone + r.computer
	switch {
	case n == 0:
		return ""
	case r.phone == 0:
		return "全在电脑上听"
	case r.computer == 0:
		return "全在手机上听"
	}
	p := (r.phone*100 + n/2) / n
	return fmt.Sprintf("手机 %d%% · 电脑 %d%%", p, 100-p)
}

// groupDigits writes n with commas, as 10,016.
func groupDigits(n int) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// weekdayShort names t's day of the week in one character, 一 to 日.
func weekdayShort(t time.Time) string {
	return weekdays[t.Weekday()]
}

// sameSpanChange compares the elapsed part of this week with last week's.
func sameSpanChange(r, last *weekReport, now time.Time) string {
	if d := percentChange(r.secsUntil(now), last.secsUntil(now.AddDate(0, 0, -7))); d != "" {
		return "比上周同期 " + d
	}
	return ""
}
