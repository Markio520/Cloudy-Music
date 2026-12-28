package app

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/download"
)

// Append a single ID3v2.3 APIC frame to synthetic PCM silence.
func recoveryWAV(pic []byte) []byte {
	body := append([]byte("\x00image/png\x00\x03\x00"), pic...)
	frame := binary.BigEndian.AppendUint32([]byte("APIC"), uint32(len(body)))
	frame = append(append(frame, 0, 0), body...)
	n := len(frame)
	tag := append([]byte("ID3\x03\x00\x00\x00\x00"), byte(n>>7), byte(n&127))
	tag = append(tag, frame...)
	wav := binary.LittleEndian.AppendUint32(append(offlineWAV(44100), "id3 "...), uint32(len(tag)))
	wav = append(wav, tag...)
	if len(wav)%2 != 0 {
		wav = append(wav, 0)
	}
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	return wav
}

// W23: interrupt reset after publishing own-covers.json but before either
// music index can be saved. Each restart has independent in-memory state.
func TestCoverIndexRecoveryMatrix(t *testing.T) {
	pic := testPNG(t)
	wav := recoveryWAV(pic)
	modes := []string{"native", "legacy", "rewritten", "rescan", "corrupt", "unwritable", "shared"}
	if runtime.GOOS == "windows" {
		modes = append(modes, "readonly")
	}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			dir, music := t.TempDir(), t.TempDir()
			path := filepath.Join(music, "demo.wav")
			must(os.WriteFile(path, wav, 0600))
			start := func() *app {
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.path = filepath.Join(dir, "settings.json")
				a.settings.LocalFolders = []string{music}
				a.settings.DownloadFolder = music
				a.lib.index = filepath.Join(dir, "local-music.json")
				a.lib.artDir = filepath.Join(dir, "local-covers")
				a.dl.index = filepath.Join(dir, "downloads.json")
				a.dl.artDir = filepath.Join(dir, "download-covers")
				return a
			}
			check := func(items []download.Item, want string) {
				t.Helper()
				if len(items) != 1 || items[0].Track.Album.PicURL != want {
					t.Fatalf("want cover %q, got %+v", want, items)
				}
			}
			a := start()
			a.scanLibraryLater()
			if len(a.lib.items) != 1 {
				t.Fatal("initial scan", a.lib.err)
			}
			orig := a.lib.items[0].Track.Album.PicURL
			checkPic := func() {
				t.Helper()
				got, err := os.ReadFile(orig)
				must(err)
				if !bytes.Equal(got, pic) {
					t.Fatal("cached image differs from embedded picture")
				}
			}
			checkPic()
			a.dl.items = slices.Clone(a.lib.items)
			key := ownSongKey(path)
			must(a.setOwnCover(key, path, pic, ".png"))
			custom := a.lib.items[0].Track.Album.PicURL
			check(a.dl.items, custom)
			verify := func(want string) {
				t.Helper()
				for _, store := range []download.Store{a.libraryStore(), a.downloadStore()} {
					items, err := store.Load()
					must(err)
					check(items, want)
				}
			}
			verify(orig)
			if mode != "native" {
				// Old versions persisted the displayed image verbatim.
				must(a.libraryStore().Save(a.lib.items))
				must(a.downloadStore().Save(a.dl.items))
			}
			b := start()
			b.scanLibraryLater()
			b.loadDownloads(false)
			check(b.lib.items, custom)
			check(b.dl.items, custom)
			if mode == "rewritten" {
				b.saveLibraryIndex()
				must(b.saveDownloads())
			}
			if mode == "native" || mode == "rewritten" {
				verify(orig)
			} else {
				verify(custom)
			}
			next, err := b.editOwnCovers()
			must(err)
			delete(next, key)
			if mode == "shared" {
				next[ownPlaylistKey(7)] = ownCover{Path: custom}
			}
			must(b.saveOwnCovers(next, key))
			if _, err := os.Stat(custom); mode != "shared" && !os.IsNotExist(err) {
				t.Fatal("copy was not retired")
			}
			switch mode {
			case "corrupt":
				must(os.WriteFile(orig, make([]byte, len(pic)), 0600))
			case "unwritable", "readonly":
				if mode == "readonly" {
					must(os.WriteFile(orig, nil, 0600))
					must(os.Chmod(orig, 0400))
					t.Cleanup(func() { os.Chmod(orig, 0600) })
				} else {
					// A file occupying the directory blocks even privileged writers.
					must(os.Rename(a.lib.artDir, a.lib.artDir+".saved"))
					must(os.WriteFile(a.lib.artDir, nil, 0600))
				}
				blocked := start()
				blocked.scanLibraryLater()
				blocked.loadDownloads(false)
				check(blocked.lib.items, custom)
				check(blocked.dl.items, custom)
				verify(custom)
				if mode == "readonly" {
					must(os.Chmod(orig, 0600))
				} else {
					must(os.Remove(a.lib.artDir))
				}
			}
			c := start()
			c.scanLibraryLater()
			c.loadDownloads(mode == "rescan")
			if b.lib.stats.reused != 1 || c.lib.stats.reused != 1 {
				t.Fatal("expected a cached song on each restart")
			}
			check(c.lib.items, orig)
			check(c.dl.items, orig)
			if mode == "shared" {
				data, err := os.ReadFile(custom)
				must(err)
				if !bytes.Equal(data, pic) || c.ownCoverMap()[ownPlaylistKey(7)].Path != custom {
					t.Fatal("another playlist lost its copy")
				}
			}
			checkPic()
			rebuilt, err := scanLibrary([]string{music}, nil, c.lib.artDir, nil)
			must(err)
			check(rebuilt, orig)
			got, err := os.ReadFile(path)
			must(err)
			if !bytes.Equal(wav, got) {
				t.Fatal("original audio changed")
			}
		})
	}
}
