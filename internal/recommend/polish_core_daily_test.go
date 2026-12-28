package recommend

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/history"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func polishDailyInput(n int) DailyInput {
	pool := make([]model.Track, n)
	for i := range pool {
		key := fmt.Sprint(i)
		pool[i] = makeTestTrack(int64(i+1), "晴天 Mix "+key, fmt.Sprintf("歌手 %02d", i%32), fmt.Sprintf("专辑 %02d", i%64), "test", key)
	}
	in := DailyInput{Day: 2026361, Groups: [][]model.Track{pool}, Limit: 30}
	if n >= 64 {
		in.Likes = pool[:6]
		var plays []history.PlayedSong
		for i := range 48 {
			plays = history.AddPlayed(plays, pool[10+i%28], time.Unix(int64(i*180), 0))
		}
		in.Recent = history.RecentTracks(nil, plays)
		in.DislikedTracks = []string{TrackRecKey(&pool[32]), TrackRecKey(&pool[33])}
		in.DislikedArtists = []string{pool[31].Artists[0].Name}
	}
	return in
}

func TestPolishCoreDailyHistory(t *testing.T) {
	for _, cold := range []bool{false, true} {
		in := polishDailyInput(256)
		if cold {
			in.Likes = nil
			in.Recent = nil
		}
		coverage := map[string]bool{}
		var prev map[string]bool
		overlap, blocked, adjacent, peak, less, repeats := 0, 0, 0, 0, 0, 0
		for day := range 7 {
			in.Day = DailySeed(time.Date(2026, 12, 27+day, 12, 0, 0, 0, time.UTC))
			picks, m := RankDaily(in)
			if m.ColdStart != cold || len(picks) != 30 || !reflect.DeepEqual(picks, RankDailyTracks(in)) {
				t.Fatalf("cold=%t metrics=%+v", cold, m)
			}
			seen, count := map[string]bool{}, map[string]int{}
			last := ""
			for i := range picks {
				k := TrackRecKey(&picks[i])
				if seen[k] {
					repeats++
				}
				if prev[k] {
					overlap++
				}
				if k == in.DislikedTracks[0] || k == in.DislikedTracks[1] {
					blocked++
				}
				seen[k], coverage[k] = true, true
				a := picks[i].Artists[0].Name
				if a == last {
					adjacent++
				}
				if a == in.DislikedArtists[0] {
					less++
				}
				count[a]++
				peak = max(peak, count[a])
				last = a
			}
			prev = seen
		}
		t.Logf("cold=%t history=%d within-day duplicates=%d/210 consecutive-day overlap=%d/180 adjacent artist=%d/203 peak artist=%d/30 disliked tracks=%d/210 less artist=%d/210 coverage=%d/254", cold, len(in.Recent), repeats, overlap, adjacent, peak, blocked, less, len(coverage))
		if repeats != 0 || peak > 4 || blocked != 0 || less != 0 || len(coverage) <= 30 {
			t.Error("diversity or feedback regression")
		}
		fm := FMState{}
		in.Limit = 9
		req := FMEnsureInput{Daily: in, LibRev: 1}
		fm.Ensure(req)
		played := map[string]bool{}
		for fm.Current() != nil {
			k := TrackRecKey(fm.Current())
			if played[k] || k == in.DislikedTracks[0] || k == in.DislikedTracks[1] {
				t.Fatalf("unexpected FM recording %q", k)
			}
			played[k] = true
			tracks, exhausted := fm.Next(req)
			if !exhausted && (len(tracks) == 0 || !tracks[0].SameRecording(fm.Current())) {
				t.Fatal("FM discontinuity")
			}
		}
		if len(played) != 254 || !fm.Exhausted {
			t.Fatalf("FM played=%d exhausted=%t", len(played), fm.Exhausted)
		}
		t.Logf("FM unique until exhaustion=%d/254", len(played))
	}
}

func TestPolishCoreAlbumAffinity(t *testing.T) {
	like := makeTestTrack(1, "云", "甲", "精选", "s", "a")
	guest := makeTestTrack(2, "水", "乙 / 丙", "精选", "s", "b")
	unrelated := makeTestTrack(3, "光", "丁", "精选", "s", "c")
	like.Album.TagArtist = "甲"
	guest.Album.TagArtist = "甲"
	unrelated.Album.TagArtist = "丁"
	for _, tagged := range []bool{true, false} {
		if !tagged {
			like.Album.TagArtist = ""
			guest.Album.TagArtist = ""
			guest.Artists[0].Name = "甲"
			unrelated.Album.TagArtist = ""
		}
		in := DailyInput{Day: 2026361, Likes: []model.Track{like}, Groups: [][]model.Track{{guest, unrelated}}}
		got := RankDailyTracks(in)
		if len(got) != 3 {
			t.Fatal(len(got))
		}
		for _, p := range got {
			if strings.Contains(p.Reason, "同专辑") != (p.ID != 3) {
				t.Errorf("tagged=%t track=%s reason=%s", tagged, p.Name, p.Reason)
			}
		}
	}
}

func TestPolishCoreFMRefresh(t *testing.T) {
	first := makeTestTrack(1, "晴天", "甲", "晴", "s", "a")
	copyOfFirst := makeTestTrack(2, "晴天", "甲", "晴", "other", "b")
	live := makeTestTrack(3, "晴天 (Live)", "甲", "晴", "s", "c")
	excluded := makeTestTrack(4, "晴天", "乙", "晴", "s", "d")
	fm := FMState{Queue: []model.Track{first}}
	in := DailyInput{Day: 2026361, Groups: [][]model.Track{{copyOfFirst, live, excluded}}, ExcludeKeys: map[string]bool{excluded.IdentityKey(): true}}
	fm.Ensure(FMEnsureInput{Daily: in, LibRev: 1})
	if len(fm.Queue) != 2 || fm.Queue[0].ID != 1 || fm.Queue[1].ID != 3 {
		for _, p := range fm.Queue {
			t.Log(p.ID, p.Name)
		}
		t.Fatal("refresh must keep current only once, retain the live version and respect exclusions")
	}
}

func BenchmarkPolishCoreDaily(b *testing.B) {
	for _, n := range []int{0, 1000, 10000, 50000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			in := polishDailyInput(n)
			b.ReportAllocs()
			for b.Loop() {
				if rows, _ := RankDaily(in); len(rows) != min(30, n) {
					b.Fatal(len(rows))
				}
			}
		})
	}
}
