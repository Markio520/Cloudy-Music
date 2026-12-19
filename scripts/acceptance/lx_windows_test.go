package acceptance

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

// TestPackagedLX uses only generated media and scripts. It starts the selected
// Windows binary hidden, with a new muted profile and an empty executable PATH.
func TestPackagedLX(t *testing.T) {
	exe := os.Getenv("CLOUDY_TEST_LX_PLAYER")
	if exe == "" {
		t.Skip("set CLOUDY_TEST_LX_PLAYER to the built Cloudy Music.exe")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	exe, e := filepath.Abs(exe)
	check(e)
	_, e = os.Stat(exe)
	check(e)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("NODE_PATH", "")
	t.Setenv("NODE_OPTIONS", "")
	if _, e = exec.LookPath("node.exe"); e == nil {
		t.Fatal("node executable unexpectedly available")
	}
	if _, e = os.Stat(filepath.Join(filepath.Dir(exe), "node.exe")); !os.IsNotExist(e) {
		t.Fatal("player directory must not supply node.exe")
	}

	const title = "云朵测试旋律"
	const key = "cloudy-tone-01"
	const duration = 3000
	const rate = 44100
	pcm := make([]byte, 44+rate*4*duration/1000)
	copy(pcm, "RIFF")
	copy(pcm[8:], "WAVEfmt ")
	copy(pcm[36:], "data")
	for off, n := range map[int]int{4: len(pcm) - 8, 16: 16, 20: 1 | 2<<16, 24: rate, 28: 4 * rate, 32: 4 | 16<<16, 40: len(pcm) - 44} {
		binary.LittleEndian.PutUint32(pcm[off:], uint32(n))
	}
	for i := 0; i < (len(pcm)-44)/4; i++ {
		v := uint16(int16(500 * math.Sin(2*math.Pi*440*float64(i)/rate)))
		binary.LittleEndian.PutUint16(pcm[44+4*i:], v)
		binary.LittleEndian.PutUint16(pcm[46+4*i:], v)
	}

	var brokenHits, searchHits, resolveHits, mediaHits, unexpected atomic.Int32
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fail" || r.URL.Query().Get("q") != title {
			unexpected.Add(1)
			http.NotFound(w, r)
			return
		}
		brokenHits.Add(1)
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer broken.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			if r.URL.Query().Get("q") != title {
				unexpected.Add(1)
				http.NotFound(w, r)
				return
			}
			searchHits.Add(1)
			fmt.Fprintf(w, `[{"id":"%s","title":"%s","artist":"Cloudy Lab","codec":"wav","durationMs":%d}]`, key, title, duration)
		case "/resolve":
			if r.URL.Query().Get("id") != key {
				unexpected.Add(1)
				http.NotFound(w, r)
				return
			}
			resolveHits.Add(1)
			fmt.Fprintf(w, `{"url":"http://%s/tone.wav","format":"wav","size":%d,"durationMs":%d}`, r.Host, len(pcm), duration)
		case "/tone.wav":
			mediaHits.Add(1)
			http.ServeContent(w, r, "tone.wav", time.Time{}, bytes.NewReader(pcm))
		default:
			unexpected.Add(1)
			http.NotFound(w, r)
		}
	}))
	defer origin.Close()
	const init = `lx.send("inited",{status:true,sources:{fixture:{actions:["search","musicUrl"],qualitys:["wav"]}}});`
	const failed = init + `
 lx.on("request",({info})=>!info.keyword?[]:new Promise((resolve,reject)=>{
   lx.request(lx.base+"/fail?q="+encodeURIComponent(info.keyword),{},()=>reject(new Error("fixture failure")))
 }));`
	const valid = init + `
 lx.on("request",({action,info,source})=>{
   if(typeof process!=="undefined"||typeof require!=="undefined"||source!=="fixture") throw Error("runtime");
   if(action==="search"&&!info.keyword) return [];
   const path=action==="search"?"/search?q="+encodeURIComponent(info.keyword):"/resolve?id="+encodeURIComponent(info.musicInfo.id);
   return new Promise((resolve,reject)=>lx.request(lx.base+path,{},(err,res)=>err?reject(err):resolve(res.body)));
 });`
	cfg := customsource.DefaultConfig()
	cfg.Sources = []customsource.SourceConfig{
		{Name: "故障样本", Type: "lx", Endpoint: broken.URL, Script: failed, Enabled: true},
		{Name: "回环样本", Type: "lx", Endpoint: origin.URL, Script: valid, Enabled: true},
	}
	raw, e := json.Marshal(cfg)
	check(e)
	profile := t.TempDir()
	appDir := filepath.Join(profile, "app")
	check(os.MkdirAll(appDir, 0700))
	check(os.WriteFile(filepath.Join(appDir, "custom-sources.json"), raw, 0600))
	a := bootPackagedApp(t, exe, profile)
	hello := a.call("hello", nil)
	if hello.App == nil || !hello.App.Isolated || hello.App.PID != a.cmd.Process.Pid || hello.State == nil || hello.State.Volume != 0 || hello.State.LastEnded != nil || hello.State.QueueCount != 0 {
		t.Fatal("expected fresh isolated muted profile")
	}
	start := time.Now()
	search := a.callRaw("search", map[string]any{"query": title})
	elapsed := time.Since(start)
	t.Logf("packaged LX pid=%d version=%s isolated=true muted=true node_on_path=false search=%s rejected_script_hits=%d search_hits=%d resolve_hits=%d media_hits=%d", hello.App.PID, hello.App.Version, elapsed, brokenHits.Load(), searchHits.Load(), resolveHits.Load(), mediaHits.Load())
	if search.Error != "" || search.State == nil || len(search.State.SearchResults) != 1 || search.State.SearchResults[0].Name != title || brokenHits.Load() < 1 || searchHits.Load() < 1 {
		t.Fatalf("expected exact search hit despite failed script: %s", search.Error)
	}
	id := search.State.SearchResults[0].ID
	start = time.Now()
	a.call("play_song", map[string]any{"args": map[string]any{"id": id}})
	var first time.Duration
	var source string
	var ended bool
	var length int64
	for time.Since(start) < 20*time.Second {
		st := a.call("state", nil).State
		if st == nil || st.Volume != 0 {
			t.Fatal("lost muted playback state")
		}
		if st.PlaybackError != "" {
			t.Fatal(st.PlaybackError)
		}
		if end := st.LastEnded; end != nil {
			if end.ID != id || end.Source != source || end.Key != key {
				t.Fatal("wrong natural end identity")
			}
			ended = true
			break
		}
		if st.Track != nil && st.Track.ID != "" {
			if st.Track.ID != id || st.Track.Key != key || st.Track.Source == "" {
				t.Fatal("unexpected playback source")
			}
			source = st.Track.Source
			if st.DurationMS > 0 {
				length = st.DurationMS
			}
			if first == 0 && st.Ready && st.Playing && st.PositionMS > 0 {
				first = time.Since(start)
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
	total := time.Since(start)
	if !ended || length != duration || first == 0 || fmt.Sprint(customsource.GlobalID(source, key)) != id {
		t.Fatalf("playback first=%v duration=%d naturalEnd=%t", first, length, ended)
	}
	full := a.call("check_full", map[string]any{"args": map[string]any{"source": source, "key": key, "title": title, "artists": []string{"Cloudy Lab"}, "duration_ms": duration}})
	info, _ := full.Extra["info"].(string)
	if !strings.Contains(info, "3000 ms") || full.Extra["source"] != source || full.Extra["key"] != key || resolveHits.Load() < 1 || mediaHits.Load() < 1 || unexpected.Load() != 0 {
		t.Fatalf("full decode=%q resolve=%d media=%d unexpected=%d", info, resolveHits.Load(), mediaHits.Load(), unexpected.Load())
	}
	t.Logf("LX firstObservedFrame=%s poll=40ms fullDecode=%q naturalEnd=true durationMS=%d elapsed=%s resolve_hits=%d media_hits=%d unexpected=%d", first, info, length, total, resolveHits.Load(), mediaHits.Load(), unexpected.Load())
	a.quit()
}
