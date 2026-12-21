package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

func packNotifyEntries(names ...string) []byte {
	const headerSize = int(unsafe.Offsetof(windows.FileNotifyInformation{}.FileName))
	var out []byte
	for i, name := range names {
		u16 := utf16.Encode([]rune(name))
		nameBytes := len(u16) * 2
		entryLen := headerSize + nameBytes
		// Align to 4-byte boundary as Windows ReadDirectoryChangesW does.
		if rem := entryLen % 4; rem != 0 {
			entryLen += 4 - rem
		}
		entry := make([]byte, entryLen)
		nextOff := uint32(0)
		if i+1 < len(names) {
			nextOff = uint32(entryLen)
		}
		binary.LittleEndian.PutUint32(entry[0:4], nextOff)
		binary.LittleEndian.PutUint32(entry[4:8], windows.FILE_ACTION_MODIFIED)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(nameBytes))
		for j, r := range u16 {
			binary.LittleEndian.PutUint16(entry[headerSize+j*2:], r)
		}
		out = append(out, entry...)
	}
	return out
}

func TestWatchNotifyRelevant(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Vol.2"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.xyz"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}

	ignored := []string{
		"track.tmp",
		"download.part",
		"album.crdownload",
		"desktop.ini",
		"Thumbs.db",
		"~$temp.doc",
		"backup~",
		"cover.jpg",
		"lyric.lrc",
		"notes.xyz",
	}
	for _, name := range ignored {
		if watchNotifyRelevant(dir, packNotifyEntries(name)) {
			t.Errorf("expected non-audio entry %q to be ignored", name)
		}
	}

	relevant := []string{
		"song.flac",
		"sub\\track.mp3",
		"track.WAV",
		"New Album",
		"Vol.2",
	}
	for _, name := range relevant {
		if !watchNotifyRelevant(dir, packNotifyEntries(name)) {
			t.Errorf("expected relevant entry %q to trigger rescan", name)
		}
	}

	if !watchNotifyRelevant(dir, packNotifyEntries("ignored.tmp", "real.flac")) {
		t.Error("expected batch containing an audio file to be relevant")
	}
	if !watchNotifyRelevant(dir, nil) {
		t.Error("expected empty/truncated notify buffer to conservatively return true")
	}
}

func TestCaptureWindowBehindGuards(t *testing.T) {
	crop := captureBehind()
	if crop == nil {
		t.Fatal("captureBehind returned nil function")
	}
	if img := crop(0); img != nil {
		t.Fatalf("expected nil image for hwnd=0, got %v", img)
	}
	if img := crop(0xDEADBEEF); img != nil {
		t.Fatalf("expected nil image for invalid hwnd, got %v", img)
	}
}

func TestSwitcherWindowClassAndHookLifecycle(t *testing.T) {
	allocs := testing.AllocsPerRun(50, func() {
		if cls := switcherWindowClass(0); cls != "" {
			t.Fatalf("expected empty class for hwnd=0, got %q", cls)
		}
	})
	if allocs != 0 {
		t.Fatalf("switcherWindowClass allocated %.1f times/op, want 0", allocs)
	}

	a := newTestApp()
	a.watchAltTab()
	a.unwatchAltTab()
	for i, h := range a.altTabHooks {
		if h != 0 {
			t.Fatalf("altTabHooks[%d] was not cleared after unwatchAltTab: %#x", i, h)
		}
	}
	if altTabTarget == a {
		t.Fatal("altTabTarget still points to app after unwatchAltTab")
	}
}
