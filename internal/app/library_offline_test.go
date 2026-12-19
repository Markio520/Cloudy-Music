package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLibraryOfflineRecovery(t *testing.T) {
	base := t.TempDir()
	first, second := filepath.Join(base, "移动音乐"), filepath.Join(base, "移动音乐副本")
	data, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.flac"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{first, second} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "track.flac"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	boot := func(dirs ...string) *app {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.LocalFolders = dirs
		a.lib.index = filepath.Join(base, "music.json")
		a.lib.artDir = filepath.Join(base, "art")
		a.loadLibrary(false)
		return a
	}
	verify := func(a *app, visible, stored int) {
		t.Helper()
		items, err := a.libraryStore().Load()
		if err != nil || len(items) != stored || len(a.lib.tracks) != visible {
			t.Fatalf("visible=%d stored=%d wanted=%d/%d err=%v", len(a.lib.tracks), len(items), visible, stored, err)
		}
	}
	a := boot(first, second)
	verify(a, 2, 2)
	// A simulated disconnected drive stays indexed. A genuine deletion from
	// the similarly named, accessible sibling must still be honored.
	parked := filepath.Join(base, "parked")
	if err := os.Rename(first, parked); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(second, "track.flac")); err != nil {
		t.Fatal(err)
	}
	a.scanLibraryLater()
	verify(a, 0, 1)
	if strings.Contains(a.lib.err, base) || a.lib.err == "" {
		t.Fatal("no safe offline notice")
	}
	a = boot(first, second)
	verify(a, 0, 1)
	if err := os.Rename(parked, first); err != nil {
		t.Fatal(err)
	}
	a.scanLibraryLater()
	verify(a, 1, 1)
	if a.lib.err != "" || a.lib.tracks[0].LocalPath != filepath.Join(first, "track.flac") {
		t.Fatal("reconnect failed")
	}
	if err := os.Rename(first, parked); err != nil {
		t.Fatal(err)
	}
	a.scanLibraryLater()
	verify(a, 0, 1)
	a.settings.LocalFolders = []string{second}
	a.libraryFoldersChanged()
	verify(a, 0, 0)
	if _, err := os.Stat(filepath.Join(parked, "track.flac")); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryOfflineInteraction(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			root := t.TempDir()
			folder := filepath.Join(root, "移动曲库")
			parked := filepath.Join(root, "disconnected")
			data, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.flac"))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.Mkdir(folder, 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(folder, "音乐样本.flac"), data, 0600); err != nil {
				t.Fatal(err)
			}
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.Appearance = theme
			a.settings.LocalFolders = []string{folder}
			a.lib.index = filepath.Join(root, "index.json")
			a.lib.artDir = filepath.Join(root, "art")
			a.route = route{page: pageLocal}
			a.loadLibrary(false)
			if err = os.Rename(folder, parked); err != nil {
				t.Fatal(err)
			}
			a.scanLibraryLater()
			tt := ui.NewTester(a.view, 880, 650)
			tt.SetDark(theme == "dark")
			settle(tt)
			if !tt.HasText("本地音乐暂时不可用") || !tt.HasText("重新扫描") {
				t.Fatalf("missing retry: %v", tt.Texts())
			}
			if dir := os.Getenv("NM_FRAMES"); dir != "" {
				f, err := os.Create(filepath.Join(dir, "library-offline-"+theme+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err = png.Encode(f, tt.Image()); err != nil {
					f.Close()
					t.Fatal(err)
				}
				if err = f.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if err = os.Rename(parked, folder); err != nil {
				t.Fatal(err)
			}
			tt.Click("重新扫描")
			settle(tt)
			if len(a.lib.tracks) != 1 || a.lib.err != "" || tt.HasText("本地音乐暂时不可用") {
				t.Fatal("rescan did not restore local playback list")
			}
		})
	}
}

func TestLibraryUnreadableIndexAndUnavailableFolder(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "music.json")
	damaged := []byte("[{")
	if err := os.WriteFile(index, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.lib.index = index
	a.lib.artDir = filepath.Join(root, "art")
	folder := filepath.Join(root, "unavailable")
	a.settings.LocalFolders = []string{folder}
	a.loadLibrary(false)
	a.saveLibraryIndex()
	b, err := os.ReadFile(index)
	if err != nil || string(b) != string(damaged) || a.lib.err == "" {
		t.Fatal("partially recoverable index overwritten", err)
	}
	if err = os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	a.scanLibraryLater()
	if _, err = a.libraryStore().Load(); err != nil || a.lib.err != "" {
		t.Fatal("full rescan could not rebuild index", err)
	}
}

func TestLibraryWriteOrdering(t *testing.T) {
	w := &libraryWrites{}
	began, release := make(chan struct{}), make(chan struct{})
	var saved []int
	failed := func(_ uint64, err error) { t.Error(err) }
	w.submit(func() error { close(began); <-release; saved = append(saved, 1); return nil }, failed)
	<-began
	for i := 2; i <= 20; i++ {
		w.submit(func() error { saved = append(saved, i); return nil }, failed)
	}
	close(release)
	w.pending.Wait()
	if len(saved) != 2 || saved[0] != 1 || saved[1] != 20 {
		t.Fatal(saved)
	}
}
