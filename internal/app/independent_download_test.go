package app

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func offlineWAV(rate uint32) []byte {
	b := make([]byte, 44+4*rate)
	copy(b, "RIFF")
	le := binary.LittleEndian
	le.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 2)
	le.PutUint32(b[24:], rate)
	le.PutUint32(b[28:], 4*rate)
	le.PutUint16(b[32:], 4)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], 4*rate)
	return b
}

func offlineManager(t *testing.T, handler http.HandlerFunc) *customsource.Manager {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cfg := customsource.DefaultConfig()
	cfg.Enabled = true
	cfg.Sources = []customsource.SourceConfig{{Type: "http", Name: "test", Endpoint: srv.URL + "/resolve", Enabled: true}}
	m, err := customsource.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// A successful download survives the resolver's cancellation and keeps a same-named file intact.
func TestIndependentDownload(t *testing.T) {
	data := offlineWAV(44100)
	m := offlineManager(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/resolve":
			var q customsource.Track
			if json.NewDecoder(r.Body).Decode(&q) != nil || q.ID != 17 || q.Title != "歌曲" || len(q.Artists) != 1 || q.Artists[0] != "作者" || q.DurationMS != 1000 {
				t.Errorf("metadata: %+v", q)
			}
			json.NewEncoder(w).Encode(customsource.Result{URL: "http://" + r.Host + "/audio", Size: int64(len(data)), Downloadable: true})
		case "/audio":
			w.Write(data[:12])
			w.(http.Flusher).Flush()
			w.Write(data[12:])
		default:
			t.Errorf("unexpected request %v", r.URL)
		}
	})
	dir := t.TempDir()
	old := filepath.Join(dir, "作者 - 歌曲.wav")
	if err := os.WriteFile(old, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	tr := model.Track{ID: 17, Name: "歌曲", Artists: []model.Artist{{Name: "作者"}}, Duration: 1000, Downloadable: true}
	if err := saveIndependent(t.Context(), m, tr, dir); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(old); err != nil || string(b) != "keep" {
		t.Fatal("replaced an existing song")
	}
	path := filepath.Join(dir, "作者 - 歌曲 (2).wav")
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, data) {
		t.Fatalf("saved %d bytes: %v", len(b), err)
	}
	if song, err := local.Read(path); err != nil || song.Artist != "作者" || song.Title != "歌曲 (2)" {
		t.Fatalf("local song: %+v, %v", song, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("unexpected files: %v %v", entries, err)
	}
}

// Neither missing permission, a redirect nor invalid audio may leave files on disk.
func TestIndependentDownloadRejected(t *testing.T) {
	for _, tc := range []string{"catalogue", "service", "redirect", "spoof", "low rate", "duration", "truncated", "size"} {
		t.Run(tc, func(t *testing.T) {
			m := offlineManager(t, func(w http.ResponseWriter, r *http.Request) {
				if tc == "catalogue" {
					t.Error("contacted resolver without catalogue permission")
				}
				switch r.URL.Path {
				case "/resolve":
					res := customsource.Result{URL: "http://" + r.Host + "/audio", Downloadable: tc != "service", Format: "wav"}
					if tc == "size" {
						res.Size = 10
					}
					json.NewEncoder(w).Encode(res)
				case "/audio":
					switch tc {
					case "service":
						t.Error("opened unauthorized audio")
					case "redirect":
						http.Redirect(w, r, "/next", http.StatusFound)
					case "spoof":
						w.Write([]byte("RIFF1234WAVEnot audio"))
					case "low rate":
						w.Write(offlineWAV(22050))
					case "truncated":
						w.Write(offlineWAV(44100)[:100])
					default:
						w.Write(offlineWAV(44100))
					}
				default:
					t.Error("followed redirect")
				}
			})
			tr := model.Track{ID: 17, Duration: 1000, Downloadable: tc != "catalogue"}
			if tc == "duration" {
				tr.Duration = 30000
			}
			dir := t.TempDir()
			if err := saveIndependent(t.Context(), m, tr, dir); err == nil {
				t.Error("accepted invalid download")
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Fatalf("unexpected files: %v %v", entries, err)
			}
		})
	}
}

// Local tracks and repeated clicks cannot start a second request.
func TestIndependentDownloadGuards(t *testing.T) {
	a := newTestApp()
	a.pl.CustomSources.Store(offlineManager(t, func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected request")
	}))
	a.offline = independentDownloadState{"offline:7/0": {}}
	a.downloadIndependent(model.Track{ID: 7, Downloadable: true})
	a.downloadIndependent(model.Track{ID: 8, Downloadable: true, LocalPath: "local.wav"})
	a.downloadIndependent(model.Track{ID: 9})
	a.pl.CustomSources.Store(nil)
	a.downloadIndependent(model.Track{ID: 10, Downloadable: true})
	if len(a.offline) != 1 || a.offline["offline:7/0"] == nil {
		t.Fatalf("unexpected downloads: %v", a.offline)
	}
}

// A lossless FLAC from a service with no size hint is saved byte for byte.
func TestIndependentDownloadFLAC(t *testing.T) {
	data, err := os.ReadFile("../player/testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	m := offlineManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/resolve" {
			json.NewEncoder(w).Encode(customsource.Result{URL: "http://" + r.Host + "/audio", Downloadable: true, Format: "flac"})
			return
		}
		w.Write(data)
	})
	dir := t.TempDir()
	tr := model.Track{ID: 18, Name: "录音", Downloadable: true}
	if err := saveIndependent(t.Context(), m, tr, dir); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(dir, "未知歌手 - 录音.flac"))
	if err != nil || !bytes.Equal(saved, data) {
		t.Fatalf("saved %d bytes: %v", len(saved), err)
	}
}

// Finishing a download releases the pending ID and indexes the file as a local song.
func TestIndependentDownloadRefresh(t *testing.T) {
	a := testDownloadApp(t)
	a.dl.artDir = t.TempDir()
	dir, err := a.ensureDownloadFolder()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Artist - Local.wav")
	if err := os.WriteFile(path, offlineWAV(44100), 0600); err != nil {
		t.Fatal(err)
	}
	a.offline = independentDownloadState{"offline:17/0": {}}
	a.finishIndependentDownload(model.Track{ID: 17, Name: "Local"}, dir, nil)
	tracks := a.downloadTracks()
	if a.offline["offline:17/0"] != nil || len(tracks) != 1 || tracks[0].ID != downloadFileID(path) || tracks[0].LocalPath != path {
		t.Fatalf("pending %v, tracks %+v", a.offline, tracks)
	}
}
