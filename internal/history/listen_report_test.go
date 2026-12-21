package history

import (
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestWeekBoundariesAndFormatting(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		la = time.FixedZone("PST", -8*60*60)
	}
	sat := time.Date(2026, 11, 28, 7, 59, 0, 0, la)
	if got := WeekStartOf(sat); !got.Equal(time.Date(2026, 11, 22, 0, 0, 0, 0, Beijing)) {
		t.Fatalf("week of %v: %v", sat, got)
	}
	if got := WeekStartOf(sat.Add(time.Minute)); !got.Equal(time.Date(2026, 11, 29, 0, 0, 0, 0, Beijing)) {
		t.Fatalf("a minute later: %v", got)
	}
	if WeekRange(WeekStartOf(sat)) != "11.22 – 11.28" || WeekdayOf(sat) != 6 || WeekdayOf(sat.Add(time.Minute)) != 0 {
		t.Fatalf("range=%q weekday=%d", WeekRange(WeekStartOf(sat)), WeekdayOf(sat))
	}
	if n := WeekNumber(WeekStartOf(sat)); n != 48 {
		t.Fatalf("WeekNumber=%d, want 48", n)
	}
	if WeekLength(380*60) != "6 小时 20 分" || WeekLength(35*60) != "35 分钟" || WeekLength(120*60) != "2 小时" {
		t.Fatalf("WeekLength mismatch")
	}
	if GroupDigits(10016) != "10,016" || GroupDigits(999) != "999" {
		t.Fatalf("GroupDigits mismatch: %q %q", GroupDigits(10016), GroupDigits(999))
	}
}

func TestBuildReportAndStreaks(t *testing.T) {
	ar := func(name string) []model.Artist { return []model.Artist{{ID: int64(len(name)), Name: name}} }
	x := model.Track{ID: 1, Name: "Crucified", Artists: ar("Army of Lovers"), Album: model.Album{ID: 11, Name: "Big Battle of Egos"}, Duration: 213000}
	y := model.Track{ID: 2, Name: "Cruel Summer", Artists: ar("Taylor Swift"), Album: model.Album{ID: 12, Name: "Lover"}, Duration: 178000}
	sun := time.Date(2026, 11, 22, 0, 0, 0, 0, Beijing)
	plays := []ListenEntry{
		playAt(y, sun.Add(-time.Minute), 178, ""),
		{Track: x, At: sun.Add(9 * time.Hour).UnixMilli(), Secs: 213, Src: "daily"},
		{Track: x, At: sun.Add(10 * time.Hour).UnixMilli(), Secs: 213, Src: "playlist"},
		playAt(x, sun.Add(26*time.Hour), 100, "android"),
		playAt(y, sun.Add(30*time.Hour), 178, "iphone"),
		playAt(y, sun.AddDate(0, 0, 7), 178, ""),
	}
	SortPlays(plays)

	r := BuildReport(plays, sun, 1)
	if r.Count != 4 || r.Secs != 213+213+100+178 || len(r.Songs) != 2 || r.Songs[0].Track.ID != 1 || r.Songs[0].Plays != 3 {
		t.Fatalf("report mismatch: %+v", r)
	}
	if r.Days[0] != 426 || r.Days[1] != 278 || r.Phone != 2 || r.Computer != 2 {
		t.Fatalf("days=%v phone=%d computer=%d", r.Days, r.Phone, r.Computer)
	}
	if r.Artists[0].Name != "Army of Lovers" || r.Albums[0].Name != "Big Battle of Egos" {
		t.Fatalf("artists=%+v albums=%+v", r.Artists, r.Albums)
	}
	if r.Loop.Track.ID != 1 || r.Loop.Plays != 2 || !r.LoopDay.Equal(sun) {
		t.Fatalf("loop=%+v day=%v", r.Loop, r.LoopDay)
	}
	if !r.FreshKnown || r.Fresh != 1 {
		t.Fatalf("freshKnown=%v fresh=%d, want true and 1 (only x is new)", r.FreshKnown, r.Fresh)
	}
	if TopArtists(r, 2) != "Army of Lovers、Taylor Swift" {
		t.Fatalf("TopArtists=%q", TopArtists(r, 2))
	}
	if DevicesLine(r) != "手机 50% · 电脑 50%" {
		t.Fatalf("DevicesLine=%q", DevicesLine(r))
	}
	if len(r.Tracks()) != 2 || r.Tracks()[0].ID != 1 {
		t.Fatalf("Tracks=%+v", r.Tracks())
	}

	days := ListenDays(plays)
	if n, from := StreakTo(days, sun.Add(41*time.Hour)); n != 3 || !from.Equal(sun.AddDate(0, 0, -1)) {
		t.Fatalf("StreakTo=%d from %v", n, from)
	}
	if LongestStreak(days) != 3 {
		t.Fatalf("LongestStreak=%d", LongestStreak(days))
	}

	// SameSpanChange check.
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, Beijing)
	curSun := WeekStartOf(now)
	lastSun := curSun.AddDate(0, 0, -7)
	spanPlays := []ListenEntry{
		playAt(model.Track{ID: 7}, lastSun, 300, ""),
		playAt(model.Track{ID: 7}, now.AddDate(0, 0, -7), 400, ""),
		playAt(model.Track{ID: 7}, curSun, 600, ""),
	}
	cur, prev := BuildReport(spanPlays, curSun, 1), BuildReport(spanPlays, lastSun, 1)
	if got := SameSpanChange(cur, prev, now); got != "比上周同期 +100%" {
		t.Fatalf("SameSpanChange=%q", got)
	}
	if got := SameSpanChange(cur, prev, curSun); got != "" {
		t.Fatalf("SameSpanChange at week start=%q", got)
	}
}
