package player

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// skipPlayer 播放队列，posted 的回调由 run 在测试里依次执行。
func skipPlayer(t *testing.T, p *Player, tracks []model.Track) (skipped *[]string, run func(what string, done func() bool)) {
	t.Helper()
	ch := make(chan func(), 1024)
	p.post, p.at, p.gain, p.Independent = func(fn func()) { ch <- fn }, -1, 1, true
	p.Cue(tracks)
	t.Cleanup(p.stop)
	var names []string
	p.Skipped = func(t model.Track) { names = append(names, t.Name) }
	return &names, func(what string, done func() bool) {
		t.Helper()
		limit := time.After(20 * time.Second)
		for !done() {
			select {
			case fn := <-ch:
				fn()
			case <-limit:
				t.Fatalf("timed out waiting for %s: err=%q", what, p.err)
			}
		}
	}
}

func skipFiles(t *testing.T, n int, missing ...int) []model.Track {
	t.Helper()
	dir := t.TempDir()
	var tracks []model.Track
	for i := range n {
		path := filepath.Join(dir, string(rune('a'+i))+".wav")
		if err := os.WriteFile(path, wavFile(2, 16, false, false, 44100), 0600); err != nil {
			t.Fatal(err)
		}
		tracks = append(tracks, model.Track{ID: int64(i + 1), Name: string(rune('a' + i)), LocalPath: path, Duration: 1000})
	}
	for _, i := range missing {
		if err := os.Remove(tracks[i].LocalPath); err != nil {
			t.Fatal(err)
		}
	}
	return tracks
}

// PLAY-01：队列中间一首文件没了，第一首自然播完后接着播第三首。
func TestMissingFileIsSkipped(t *testing.T) {
	p := &Player{}
	skipped, run := skipPlayer(t, p, skipFiles(t, 3, 1))
	p.load(0)
	run("the first song", func() bool { return p.stream != nil })
	p.ended()
	run("the third song", func() bool { return p.stream != nil || !p.playing })
	if !p.playing || p.track.Name != "c" || p.err != "" || len(*skipped) != 1 || (*skipped)[0] != "b" {
		t.Fatalf("at %q playing=%v err=%q skipped=%v", p.track.Name, p.playing, p.err, *skipped)
	}
}

// 连续失败有上限；暂停、单曲循环、列表最后一首都不往下跳。
func TestSkippingIsBounded(t *testing.T) {
	missing := []int{0, 1, 2, 3, 4, 5, 6, 7, 8}
	p := &Player{}
	skipped, run := skipPlayer(t, p, skipFiles(t, 10, missing...))
	p.load(0)
	run("the limit", func() bool { return !p.loading })
	if p.playing || p.err == "" || len(*skipped) != skipLimit {
		t.Fatalf("playing=%v err=%q skipped=%v", p.playing, p.err, *skipped)
	}
	for name, set := range map[string]func(*Player){
		"paused": func(p *Player) { p.playing = false },
		"one":    func(p *Player) { p.repeat = RepeatOne },
		"last":   func(p *Player) { p.at = 1 },
	} {
		p := &Player{}
		skipped, run := skipPlayer(t, p, skipFiles(t, 2, 0, 1))
		at := 0
		if name == "last" {
			at = 1
		}
		p.loadSkipping(at, 0, name != "paused", 0, 1)
		set(p)
		run(name, func() bool { return !p.loading })
		if p.playing || p.at != at || len(*skipped) != 0 || p.err == "" {
			t.Errorf("%s: at=%d playing=%v skipped=%v err=%q", name, p.at, p.playing, *skipped, p.err)
		}
	}
}

// 在线歌曲：音源明确没有才跳；服务出错、断网、没有音源都停在本曲。
func TestOnlineSkipOnlyWhenSourcesHaveNone(t *testing.T) {
	for _, c := range []struct {
		name string
		h    http.HandlerFunc
		skip bool
	}{
		{"not found", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }, true},
		{"not audio", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/audio" {
				w.Write([]byte(strings.Repeat("not audio ", 100)))
				return
			}
			w.Write([]byte(`{"url":"http://` + r.Host + `/audio"}`))
		}, true},
		{"audio gone", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/audio" {
				w.WriteHeader(404)
				return
			}
			w.Write([]byte(`{"url":"http://` + r.Host + `/audio"}`))
		}, true},
		{"server error", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }, false},
		{"login refused", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }, false},
		{"outage", nil, false},
		{"no source", nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(c.h)
			url := srv.URL + "/resolve"
			if c.name == "outage" {
				srv.Close()
			} else {
				defer srv.Close()
			}
			p := fallbackPlayer(t, ErrUnavailable, url)
			if c.name == "no source" {
				p.CustomSources.Store(nil)
			}
			tracks := skipFiles(t, 1)
			tracks[0].ID = 9
			tracks = append([]model.Track{{ID: 1, Name: "online"}}, tracks...)
			skipped, run := skipPlayer(t, p, tracks)
			p.load(0)
			run("the outcome", func() bool { return !p.loading })
			if got := p.at == 1 && p.playing && len(*skipped) == 1; got != c.skip {
				t.Fatalf("skipped=%v at=%d playing=%v err=%q", *skipped, p.at, p.playing, p.err)
			}
			if !c.skip && (p.playing || p.at != 0 || p.err == "") {
				t.Fatalf("did not stop on the song: at=%d playing=%v err=%q", p.at, p.playing, p.err)
			}
			if c.name == "not found" {
				// 冷却期内再放这首，也认得出是没有，而不是断网。
				if _, _, err := p.open(tracks[0], ""); !errors.Is(err, ErrUnavailable) {
					t.Fatalf("while cooling: %v", err)
				}
			}
		})
	}
}

// PLAY-02：预加载失败过，文件恢复后切歌会重新打开。
func TestFailedPreloadIsOpenedAgain(t *testing.T) {
	tracks := skipFiles(t, 2)
	saved := tracks[1].LocalPath + ".away"
	if err := os.Rename(tracks[1].LocalPath, saved); err != nil {
		t.Fatal(err)
	}
	p := &Player{}
	skipped, run := skipPlayer(t, p, tracks)
	p.load(0)
	run("the first song", func() bool { return p.stream != nil })
	p.startPreload(1)
	failed := p.pre
	<-failed.audio
	if failed.err == nil || failed.stale() {
		t.Fatal("the preload should have just failed")
	}
	if err := os.Rename(saved, tracks[1].LocalPath); err != nil {
		t.Fatal(err)
	}
	// 临近结尾再检查时，隔够时间就换一个新的预加载。
	p.nearEnd(5 * time.Second)
	if p.pre != failed {
		t.Fatal("tried again at once")
	}
	failed.failedAt = time.Now().Add(-preloadRetry)
	p.nearEnd(5 * time.Second)
	if p.pre == failed || p.pre == nil {
		t.Fatal("a failed preload was kept")
	}
	<-p.pre.audio
	p.pre.discard()
	p.pre = failed
	p.ended()
	run("the second song", func() bool { return !p.loading })
	if !p.playing || p.track.Name != "b" || p.stream == nil || len(*skipped) != 0 {
		t.Fatalf("playing=%v at %q err=%q", p.playing, p.track.Name, p.err)
	}
}

// PLAY-10：画波形不再读文件信息：文件拿走了也照样有波形。
func TestWaveDoesNotAskTheDisk(t *testing.T) {
	tracks := skipFiles(t, 1)
	p := &Player{}
	_, run := skipPlayer(t, p, tracks)
	p.load(0)
	run("the song", func() bool { return p.stream != nil })
	p.Wave()
	if len(p.waves) != 1 {
		t.Fatalf("no waveform started: %v", p.loudKeys)
	}
	if err := os.Chtimes(tracks[0].LocalPath, time.Now(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	p.Wave()
	if len(p.waves) != 1 {
		t.Fatal("the file was looked at again while drawing")
	}
}

// PLAY-09：没有输出设备时说得出原因，暂停或恢复后就没有。
func TestOutputErrOnlyWhilePlaying(t *testing.T) {
	old := outputErr
	t.Cleanup(func() { outputErr = old })
	gone := errors.New("no device")
	outputErr = func() error { return gone }
	p := &Player{}
	_, run := skipPlayer(t, p, skipFiles(t, 1))
	if p.OutputErr() != nil {
		t.Fatal("nothing plays yet")
	}
	p.load(0)
	run("the song", func() bool { return p.stream != nil })
	if p.OutputErr() != gone {
		t.Fatal("missing output not told")
	}
	outputErr = func() error { return nil }
	if p.OutputErr() != nil {
		t.Fatal("still told once the output is back")
	}
}
