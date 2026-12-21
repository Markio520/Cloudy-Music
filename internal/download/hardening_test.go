package download

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestLayoutFillNeutralizesTraversalAndReservedNames(t *testing.T) {
	tr := model.Track{Name: "晴天", Artists: []model.Artist{{Name: "周杰伦"}}}
	for _, l := range []Layout{
		{Folder: "../../{artist}", Name: "../../{title}"},
		{Folder: `..\..\{artist}`, Name: `C:\Windows\{title}`},
		{Folder: "../..", Name: ".."},
		{Folder: "CON/NUL", Name: "{title}"},
	} {
		rel := l.RelPath(tr, "mp3")
		if !isSafeRelPath(rel) {
			t.Fatalf("unsafe RelPath(%+v) = %q", l, rel)
		}
		if strings.Contains(rel, "..") {
			t.Fatalf("RelPath(%+v) still contains '..': %q", l, rel)
		}
	}
	// Reserved device names guarded in FileName & LyricFileName.
	if got := LyricFileName(model.Track{Name: "CON"}, "", "lrc"); got != "CON_.lrc" {
		t.Fatalf("LyricFileName(CON) = %q, want CON_.lrc", got)
	}
	if got := LyricFileName(model.Track{Name: "CON.1"}, "orig", "lrc"); got != "CON_.1-orig.lrc" {
		t.Fatalf("LyricFileName(CON.1) = %q, want CON_.1-orig.lrc", got)
	}
	if got := guardReservedName("NUL"); got != "NUL_" {
		t.Fatalf("guardReservedName(NUL) = %q", got)
	}
	if got := guardReservedName("COM1.txt"); got != "COM1_.txt" {
		t.Fatalf("guardReservedName(COM1.txt) = %q", got)
	}
}

func TestFetchChunkedIgnoresMetadataSizeHintMismatch(t *testing.T) {
	old := resolveDownload
	defer func() { resolveDownload = old }()

	payload := append([]byte("ID3"), bytes.Repeat([]byte{0x44}, 1024)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Force Transfer-Encoding: chunked (no Content-Length) by flushing headers early.
		fl, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("ResponseWriter does not support Flusher")
		}
		w.WriteHeader(http.StatusOK)
		fl.Flush()
		_, _ = w.Write(payload)
		fl.Flush()
	}))
	defer srv.Close()

	// Metadata st.Size deliberately differs from actual chunked body size.
	resolveDownload = func(ctx context.Context, id int64, level string) (*model.Stream, error) {
		return &model.Stream{URL: srv.URL + "/song.mp3", Type: "mp3", Level: "exhigh", Size: int64(len(payload) + 999)}, nil
	}
	item, err := Fetch(context.Background(), testTrack(), "exhigh", t.TempDir(), nil)
	if err != nil {
		t.Fatalf("chunked download with differing st.Size failed: %v", err)
	}
	if item.Size != int64(len(payload)) {
		t.Fatalf("item.Size = %d, want %d", item.Size, len(payload))
	}
}

func TestTrimDirContinuesPastLockedFile(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, 100), 0o600); err != nil {
			t.Fatal(err)
		}
		mt := now.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
		return p
	}
	pLocked := write("1-oldest-locked.bin", 5*time.Minute)
	pSecond := write("2-second.bin", 4*time.Minute)
	pThird := write("3-newest.bin", 1*time.Minute)

	if runtime.GOOS == "windows" {
		// Hold an exclusive handle so os.Remove fails on pLocked on Windows.
		f, err := os.OpenFile(pLocked, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()

		removed, freed, trimErr := TrimDir(dir, 200, nil)
		if trimErr == nil {
			t.Log("Windows allowed removing open file; skipping lock assertion")
		} else {
			if removed != 1 || freed != 100 {
				t.Fatalf("TrimDir stopped at locked file instead of continuing: removed=%d freed=%d err=%v", removed, freed, trimErr)
			}
			if _, err := os.Stat(pSecond); !os.IsNotExist(err) {
				t.Fatal("expected second oldest unlocked file to be removed")
			}
			if _, err := os.Stat(pThird); err != nil {
				t.Fatal("expected newest file to be kept")
			}
		}
	}
}

func TestJobQueueClearsTailCancelsAndRestoresLinearly(t *testing.T) {
	var q JobQueue[ptrJob, ptrJobKey]
	a, b, c := 1, 2, 3
	q.Add(ptrJob{"a", &a})
	q.Add(ptrJob{"b", &b})
	q.Add(ptrJob{"c", &c})

	backing := q.Waiting[:cap(q.Waiting)]
	it, ok := q.Next()
	if !ok || it.key != "a" {
		t.Fatalf("Next = (%+v, %v)", it, ok)
	}
	if backing[0].buf != nil {
		t.Fatal("Next did not clear dequeued element reference")
	}

	if _, removed := q.Unqueue("b"); !removed {
		t.Fatal("Unqueue(b) failed")
	}
	if backing[2].buf != nil {
		t.Fatal("Unqueue did not clear tail slot reference")
	}

	// Run cancels previous context if called again, and Finish cancels active context.
	ctx1Ch := make(chan context.Context, 1)
	done1 := make(chan struct{})
	q.Run(ptrJob{"a", &a}, func(fn func()) { fn() }, func(fn func()) { fn() }, func(ctx context.Context, _ func(int64, int64)) func() {
		ctx1Ch <- ctx
		return func() { close(done1) }
	})
	ctx1 := <-ctx1Ch
	<-done1
	q.Finish()
	select {
	case <-ctx1.Done():
	default:
		t.Fatal("Finish did not cancel job context")
	}

	// Restore deduplication and failed precedence.
	var q2 JobQueue[string, strKey]
	q2.Restore(
		[]string{"k1", "k2", "k1"},
		[]FailedJob[string]{
			{Item: "k2", Reason: "superseded"},
			{Item: "k3", Reason: "first"},
			{Item: "k3", Reason: "latest"},
		},
	)
	if len(q2.Waiting) != 2 || q2.Waiting[0] != "k1" || q2.Waiting[1] != "k2" {
		t.Fatalf("Restore Waiting = %v", q2.Waiting)
	}
	if len(q2.Failed) != 1 || q2.Failed[0].Item != "k3" || q2.Failed[0].Reason != "latest" {
		t.Fatalf("Restore Failed = %+v", q2.Failed)
	}
	if n := q2.Retry(); n != 1 || len(q2.Failed) != 0 || len(q2.Waiting) != 3 {
		t.Fatalf("Retry = %d, waiting=%v failed=%v", n, q2.Waiting, q2.Failed)
	}
}

type ptrJob struct {
	key string
	buf *int
}

type ptrJobKey struct{}

func (ptrJobKey) Key(j ptrJob) string {
	return j.key
}

func TestTagFLACHugeVendorLenDoesNotPanic(t *testing.T) {
	// StreamInfo (type 0) + Comment block (type 4) with vendor len 0xffffffff.
	info := make([]byte, 34)
	comment := make([]byte, 8)
	binary.LittleEndian.PutUint32(comment[0:4], 0xffffffff)
	src := []byte("fLaC")
	src = append(src, flacBlock(0, info)...)
	b4 := flacBlock(4, comment)
	b4[0] |= 0x80
	src = append(src, b4...)

	if _, err := tagFLAC(src, Tags{Title: "ok"}); err != nil {
		t.Fatalf("tagFLAC with huge vendor len failed: %v", err)
	}
}
