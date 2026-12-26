package cover

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReserveLargeCancellationAndReuse(t *testing.T) {
	first, err := ReserveLarge(t.Context(), 3<<20)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ReserveLarge(t.Context(), 3<<20)
	if err != nil {
		first()
		t.Fatal(err)
	}
	defer second()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReserveLarge(ctx, 3<<20); err != context.Canceled {
		t.Errorf("canceled request: %v", err)
	}
	first()
	release, err := ReserveLarge(t.Context(), 3<<20)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestHugeCoverReservation(t *testing.T) {
	const huge = 4096 * 4096
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	acquire := func(pixels int) func() {
		t.Helper()
		release, err := ReserveLarge(ctx, pixels)
		if err != nil {
			t.Fatal(err)
		}
		return release
	}
	blocked := func() {
		t.Helper()
		short, stop := context.WithTimeout(ctx, 25*time.Millisecond)
		defer stop()
		release, err := ReserveLarge(short, huge)
		if err == nil {
			release()
			t.Fatal("admitted a huge image with no room")
		}
		if err != context.DeadlineExceeded {
			t.Fatal(err)
		}
	}

	first := acquire(huge)
	blocked() // only one huge decode, even with the second ordinary slot free
	second := acquire(huge - 1)
	acquire(2 << 20)() // small covers bypass both queues
	first()
	third := acquire(huge - 1)
	blocked() // cancellation after obtaining the huge slot must release it
	second()
	third()
	acquire(huge)()
}

// A local cover asked for at a size is marked with it, and Fetch still
// reads the file whole.
func TestSizedLocalCover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover #1.jpg")
	if err := os.WriteFile(path, []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	sized := Sized(path, 96)
	if back, n := LocalSize(sized); back != path || n != 96 {
		t.Fatalf("LocalSize(%q) = %q, %d", sized, back, n)
	}
	if b, err := Fetch(sized); err != nil || string(b) != "jpeg" {
		t.Fatalf("Fetch = %q, %v", b, err)
	}
	if got := Sized("bar-cover", 96); got != "bar-cover" {
		t.Fatalf("a name that is no path became %q", got)
	}
	if _, n := LocalSize(Sized("https://art.example/a.jpg", 96)); n != 0 {
		t.Fatal("a CDN cover is marked as local")
	}
}
