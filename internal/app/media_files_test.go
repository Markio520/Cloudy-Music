package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestOwnCoverIndexWriteFailureKeepsPreviousChoice(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	key := ownPlaylistKey(42)
	data := testPNG(t)
	if err := a.setOwnCover(key, "", data, ".png"); err != nil {
		t.Fatal(err)
	}
	previous := a.ownCoverMap()[key]
	// A directory in place of the index refuses the final atomic rename.
	file := a.ownCoversFile()
	if err := os.Rename(file, file+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		if current := a.ownCoverMap()[key]; current != previous {
			t.Errorf("choice lost after failed save: %+v", current)
		}
		if b, err := os.ReadFile(previous.Path); err != nil || !bytes.Equal(b, data) {
			t.Errorf("previous artwork lost: %v", err)
		}
		if files, err := os.ReadDir(a.ownCoversDir()); err != nil || len(files) != 1 {
			t.Errorf("unexpected cover copies: %v %v", files, err)
		}
	}
	if err := a.setOwnCover(key, "", data, ".png"); err == nil {
		t.Error("reported success on failed index write")
	}
	check()
	a.resetOwnCover(key, "")
	check()
	if !strings.Contains(a.toast, "失败") {
		t.Fatalf("reset did not report a failed save: %s", a.toast)
	}
}

func TestOwnCoverUnreadableIndexIsPreserved(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	index := a.ownCoversFile()
	damaged := []byte("{\"playlist:7\":")
	if err := os.WriteFile(index, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.setOwnCover(ownPlaylistKey(8), "", testPNG(t), ".png"); err == nil {
		t.Error("unreadable index replaced")
	}
	if b, err := os.ReadFile(index); err != nil || !bytes.Equal(b, damaged) {
		t.Fatal("did not preserve the original file")
	}
	if err := os.WriteFile(index, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.setOwnCover(ownPlaylistKey(8), "", testPNG(t), ".png"); err != nil {
		t.Fatal("could not retry after recovery", err)
	}
}

func TestArtworkRemovalProtectsOriginals(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	external := filepath.Join(t.TempDir(), pageImageName+"-photo.png")
	key := ownPlaylistKey(7)
	data := testPNG(t)
	for _, op := range []string{"replace", "reset", "gallery"} {
		t.Run(op, func(t *testing.T) {
			if err := os.WriteFile(external, data, 0600); err != nil {
				t.Fatal(err)
			}
			a.ownCoverMap()[key] = ownCover{Path: external}
			switch op {
			case "replace":
				if err := a.setOwnCover(key, "", data, ".png"); err != nil {
					t.Fatal(err)
				}
			case "reset":
				a.resetOwnCover(key, "")
			case "gallery":
				a.settings.PageImages = []pageImageItem{{Path: external}}
				a.deletePageImage(external)
			}
			if b, err := os.ReadFile(external); err != nil || !bytes.Equal(b, data) {
				t.Fatal("original image changed", err)
			}
		})
	}
}

func TestDownloadDeleteRejectsFilesOutsideCurrentFolder(t *testing.T) {
	a := testDownloadApp(t)
	if err := os.MkdirAll(a.downloadFolder(), 0700); err != nil {
		t.Fatal(err)
	}
	oldSong := filepath.Join(t.TempDir(), "原来的文件.wav")
	if err := os.WriteFile(oldSong, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	a.dl.items = []download.Item{{Path: oldSong, Track: model.Track{ID: -1}}}
	a.deleteDownloadItems(a.dl.items)
	if b, err := os.ReadFile(oldSong); err != nil || string(b) != "untouched" || len(a.dl.items) != 1 {
		t.Fatal("removed a song outside the active download folder", err)
	}
}

func TestQueueNeverCoveredByFirstUseHint(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.fullHintAt = time.Time{}
	a.npPane = paneQueue
	settle(tt)
	if tt.HasText("按 F11 全屏，Esc 退出") || !tt.HasText("停止并清空队列") {
		t.Fatal("full screen hint competes with queue actions")
	}
	a.npPane = paneLyrics
	settle(tt)
	if !tt.HasText("按 F11 全屏，Esc 退出") {
		t.Fatal("first-use hint not available after leaving the queue")
	}
}

func TestMissingDownloadLeavesUnrelatedLyrics(t *testing.T) {
	a := testDownloadApp(t)
	if err := os.MkdirAll(a.downloadFolder(), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a.downloadFolder(), "removed.wav")
	lrc := download.LyricsPath(path)
	if err := os.WriteFile(lrc, []byte("user lyrics"), 0600); err != nil {
		t.Fatal(err)
	}
	a.dl.items = []download.Item{{Path: path}}
	a.deleteDownloadItems(a.dl.items)
	if b, err := os.ReadFile(lrc); err != nil || string(b) != "user lyrics" || len(a.dl.items) != 0 {
		t.Fatal("removing a stale entry affected a separate file", err)
	}
}

func TestUndoGalleryDeleteKeepsReplacementFile(t *testing.T) {
	a, _, items := galleryWith(t, "old")
	now := time.Now()
	a.startPageDelete(items[0], 24, now)
	a.settlePageLeave(now, true)
	path := items[0].Path
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	a.undoPageDelete(now)
	if b, err := os.ReadFile(path); err != nil || string(b) != "replacement" || len(a.pageImages()) != 0 {
		t.Fatal("undo overwrote a replacement file", err)
	}
}
