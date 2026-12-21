package history

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// SongStat summarizes plays and listened seconds for one song in a report.
type SongStat struct {
	Track model.Track
	Plays int
	Secs  int
}

// NameStat summarizes plays, distinct songs, and cover art for an artist,
// album, or playback source in a report.
type NameStat struct {
	ID    int64
	Name  string
	Plays int
	Songs int
	Cover string
}

// WeekReport is one Sunday-to-Saturday (Beijing time) listening report.
type WeekReport struct {
	Start           time.Time // Sunday, Beijing midnight
	Plays           []ListenEntry
	Secs            int
	Count           int
	Songs           []SongStat
	Artists         []NameStat
	Albums          []NameStat
	Days            [7]int  // seconds heard each day (Sunday=0)
	Hours           [24]int // plays by local hour they started
	Phone, Computer int
	Sources         []NameStat
	Late            *ListenEntry // latest play after 22:00 local time
	Loop            SongStat     // song played most in one day (if >= 2)
	LoopDay         time.Time
	Fresh           int
	FreshKnown      bool
	Partial         bool
}

// End returns the Sunday midnight immediately following the week.
func (r *WeekReport) End() time.Time { return r.Start.AddDate(0, 0, 7) }

// Tracks returns the week's songs ordered most-played first.
func (r *WeekReport) Tracks() []model.Track {
	out := make([]model.Track, len(r.Songs))
	for i := range r.Songs {
		out[i] = r.Songs[i].Track
	}
	return out
}

// SecsUntil returns total seconds heard in the week before at.
func (r *WeekReport) SecsUntil(at time.Time) int {
	n := 0
	for i := range r.Plays {
		if r.Plays[i].Time().Before(at) {
			n += r.Plays[i].Secs
		}
	}
	return n
}

// IsPhone reports whether dev names a phone or tablet device.
func IsPhone(dev string) bool {
	switch dev {
	case "phone", "android", "iphone", "ios", "ipad", "harmony", "harmonyos", "wp", "aphone":
		return true
	}
	return false
}

// PlayKey identifies a song in a report: preferring its stable source key,
// then falling back to legacy numeric ID or local file path.
func PlayKey(t *model.Track) string {
	if t == nil {
		return ""
	}
	if k, ok := t.Key(); ok {
		return k.String()
	}
	if t.ID > 0 {
		return "id:" + strconv.FormatInt(t.ID, 10)
	}
	if t.LocalPath != "" {
		return "file:" + t.LocalPath
	}
	return ""
}

// WeekPlays returns the subslice of sorted plays all within [start, end).
func WeekPlays(all []ListenEntry, start, end time.Time) []ListenEntry {
	from, to := start.UnixMilli(), end.UnixMilli()
	if to <= from || len(all) == 0 {
		return nil
	}
	i, _ := slices.BinarySearchFunc(all, from, func(e ListenEntry, t int64) int { return cmpInt64(e.At, t) })
	j, _ := slices.BinarySearchFunc(all, to, func(e ListenEntry, t int64) int { return cmpInt64(e.At, t) })
	if j <= i {
		return nil
	}
	return all[i:j]
}

func cmpInt64(x, y int64) int {
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}

// BuildReport computes the listening report for the week starting at start
// from all plays (sorted earliest first), where since is when the ledger began.
func BuildReport(all []ListenEntry, start time.Time, since int64) *WeekReport {
	r := &WeekReport{Start: start}
	r.Plays = WeekPlays(all, start, r.End())
	r.Partial = since > start.UnixMilli()
	r.FreshKnown = since > 0 && since <= start.AddDate(0, 0, -28).UnixMilli()
	songs := map[string]*SongStat{}
	var order []string
	type dayKey struct {
		song string
		day  int
	}
	perDay := map[dayKey]int{}
	artists := map[string]*NameStat{}
	artistSongs := map[string]map[string]bool{}
	albums := map[string]*NameStat{}
	albumSongs := map[string]map[string]bool{}
	sources := map[string]int{}
	lateScore := -1
	for i := range r.Plays {
		e := &r.Plays[i]
		k := PlayKey(&e.Track)
		s := songs[k]
		if s == nil {
			s = &SongStat{Track: e.Track}
			songs[k] = s
			order = append(order, k)
		}
		s.Plays++
		s.Secs += e.Secs
		r.Count++
		r.Secs += e.Secs
		day := int(e.Time().Sub(start) / (24 * time.Hour))
		if day >= 0 && day < 7 {
			r.Days[day] += e.Secs
		}
		perDay[dayKey{k, day}]++
		local := e.Time().In(time.Local)
		r.Hours[local.Hour()]++
		// Minutes after 18:00 until 06:00: later at night scores higher; >= 22:00 is late.
		if score := (local.Hour()*60 + local.Minute() - 18*60 + 1440) % 1440; score < 12*60 && score > lateScore {
			lateScore = score
			if score >= 4*60 {
				r.Late = e
			}
		}
		if IsPhone(e.Dev) {
			r.Phone++
		} else {
			r.Computer++
		}
		if e.Dev == "" && e.Src != "" {
			sources[e.Src]++
		}
		if len(e.Track.Artists) > 0 && e.Track.Artists[0].Name != "" {
			ar := e.Track.Artists[0]
			n := artists[ar.Name]
			if n == nil {
				n = &NameStat{ID: ar.ID, Name: ar.Name, Cover: e.Track.Album.PicURL}
				artists[ar.Name] = n
				artistSongs[ar.Name] = map[string]bool{}
			}
			n.Plays++
			artistSongs[ar.Name][k] = true
		}
		if al := e.Track.Album; al.Name != "" {
			key := al.Name + "\x00" + strconv.FormatInt(al.ID, 10)
			n := albums[key]
			if n == nil {
				n = &NameStat{ID: al.ID, Name: al.Name, Cover: al.PicURL}
				albums[key] = n
				albumSongs[key] = map[string]bool{}
			}
			n.Plays++
			albumSongs[key][k] = true
		}
	}
	for _, k := range order {
		r.Songs = append(r.Songs, *songs[k])
	}
	slices.SortStableFunc(r.Songs, func(x, y SongStat) int {
		if x.Plays != y.Plays {
			return y.Plays - x.Plays
		}
		return y.Secs - x.Secs
	})
	for name, n := range artists {
		n.Songs = len(artistSongs[name])
		r.Artists = append(r.Artists, *n)
	}
	for key, n := range albums {
		n.Songs = len(albumSongs[key])
		r.Albums = append(r.Albums, *n)
	}
	byPlays := func(x, y NameStat) int {
		if x.Plays != y.Plays {
			return y.Plays - x.Plays
		}
		if x.Songs != y.Songs {
			return y.Songs - x.Songs
		}
		return strings.Compare(x.Name, y.Name)
	}
	slices.SortFunc(r.Artists, byPlays)
	slices.SortFunc(r.Albums, byPlays)
	byLabel := make(map[string]int, len(sources))
	for src, n := range sources {
		label := ListenSources[src]
		if label == "" {
			label = ListenSources["other"]
		}
		byLabel[label] += n
	}
	for label, n := range byLabel {
		r.Sources = append(r.Sources, NameStat{Name: label, Plays: n})
	}
	slices.SortFunc(r.Sources, byPlays)
	var loopKey string
	for k, n := range perDay {
		if n < 2 {
			continue
		}
		dayTime := start.AddDate(0, 0, k.day)
		cand := songs[k.song]
		better := n > r.Loop.Plays
		if !better && n == r.Loop.Plays {
			if dayTime.After(r.LoopDay) {
				better = true
			} else if dayTime.Equal(r.LoopDay) {
				if cand.Secs != r.Loop.Secs {
					better = cand.Secs > r.Loop.Secs
				} else {
					better = loopKey == "" || k.song < loopKey
				}
			}
		}
		if better {
			r.Loop = *cand
			r.Loop.Plays = n
			r.LoopDay = dayTime
			loopKey = k.song
		}
	}
	if r.FreshKnown {
		before := map[string]bool{}
		for i := range all {
			if all[i].At >= start.UnixMilli() {
				break
			}
			before[PlayKey(&all[i].Track)] = true
		}
		for _, k := range order {
			if !before[k] {
				r.Fresh++
			}
		}
	}
	return r
}

// ListenWeeks returns the week starts from the earliest play in all through
// the week containing now, earliest first.
func ListenWeeks(all []ListenEntry, now time.Time) []time.Time {
	last := WeekStartOf(now)
	if len(all) == 0 {
		return []time.Time{last}
	}
	first := WeekStartOf(all[0].Time())
	if first.After(last) {
		return []time.Time{last}
	}
	const maxWeeks = 5200 // ~100 years upper guard against corrupt timestamps
	if earliest := last.AddDate(0, 0, -7*(maxWeeks-1)); first.Before(earliest) {
		first = earliest
	}
	var out []time.Time
	for w := first; !w.After(last); w = w.AddDate(0, 0, 7) {
		out = append(out, w)
	}
	return out
}

// ListenDays aggregates listened seconds per Beijing day (keyed by day start Unix seconds).
func ListenDays(all []ListenEntry) map[int64]int {
	days := map[int64]int{}
	for i := range all {
		days[DayStartOf(all[i].Time()).Unix()] += all[i].Secs
	}
	return days
}

// StreakTo returns the consecutive-day listening streak up to now (falling
// back to yesterday when today has no plays yet) and the first day of that streak.
func StreakTo(days map[int64]int, now time.Time) (int, time.Time) {
	day := DayStartOf(now)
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

// LongestStreak returns the longest consecutive-day listening streak in days.
func LongestStreak(days map[int64]int) int {
	best := 0
	for d := range days {
		day := time.Unix(d, 0).In(Beijing)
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

// WeekLength formats listened seconds as "2 小时 47 分" or "35 分钟".
func WeekLength(secs int) string {
	m := secs / 60
	switch {
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	case m%60 == 0:
		return fmt.Sprintf("%d 小时", m/60)
	}
	return fmt.Sprintf("%d 小时 %d 分", m/60, m%60)
}

// WeekRange formats a week starting at start as "11.23 – 11.29".
func WeekRange(start time.Time) string {
	s := start.In(Beijing)
	e := s.AddDate(0, 0, 6)
	return fmt.Sprintf("%d.%02d – %d.%02d", s.Month(), s.Day(), e.Month(), e.Day())
}

// WeekNumber returns the ISO week number of the Monday in the week starting at start.
func WeekNumber(start time.Time) int {
	_, n := start.In(Beijing).AddDate(0, 0, 1).ISOWeek()
	return n
}

var weekdays = [7]string{"日", "一", "二", "三", "四", "五", "六"}

// WeekdayOf returns t's weekday (0=Sunday) in Beijing time.
func WeekdayOf(t time.Time) int {
	return int(t.In(Beijing).Weekday())
}

// TopArtists joins up to n top artist names from r with "、".
func TopArtists(r *WeekReport, n int) string {
	if r == nil || n <= 0 {
		return ""
	}
	var names []string
	for i := range r.Artists[:min(n, len(r.Artists))] {
		names = append(names, r.Artists[i].Name)
	}
	return strings.Join(names, "、")
}

// PercentChange formats the percentage change from before to secs, or "" if before <= 0.
func PercentChange(secs, before int) string {
	if before <= 0 {
		return ""
	}
	p := (secs - before) * 100 / before
	if p >= 0 {
		return fmt.Sprintf("+%d%%", p)
	}
	return fmt.Sprintf("%d%%", p)
}

// DevicesLine describes how a week's plays split between phones and computers.
func DevicesLine(r *WeekReport) string {
	if r == nil {
		return ""
	}
	n := r.Phone + r.Computer
	switch {
	case n == 0:
		return ""
	case r.Phone == 0:
		return "全在电脑上听"
	case r.Computer == 0:
		return "全在手机上听"
	}
	p := (r.Phone*100 + n/2) / n
	return fmt.Sprintf("手机 %d%% · 电脑 %d%%", p, 100-p)
}

// GroupDigits formats n with thousands separators (e.g. "10,016").
func GroupDigits(n int) string {
	neg := n < 0
	s := fmt.Sprint(n)
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// WeekdayShort returns the single-character Chinese weekday name for t in Beijing time.
func WeekdayShort(t time.Time) string {
	return weekdays[t.In(Beijing).Weekday()]
}

// SameSpanChange compares the elapsed part of r with the same elapsed span in last.
func SameSpanChange(r, last *WeekReport, now time.Time) string {
	if r == nil || last == nil {
		return ""
	}
	if d := PercentChange(r.SecsUntil(now), last.SecsUntil(now.AddDate(0, 0, -7))); d != "" {
		return "比上周同期 " + d
	}
	return ""
}
