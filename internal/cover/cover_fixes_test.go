package cover

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSizedIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "art.jpg")
	once := Sized(path, 96)
	twice := Sized(once, 96)
	if twice != once {
		t.Fatalf("Sized not idempotent: %q vs %q", twice, once)
	}
	resized := Sized(once, 256)
	if gotPath, n := LocalSize(resized); gotPath != path || n != 256 {
		t.Fatalf("re-sized LocalSize(%q) = (%q, %d), want (%q, 256)", resized, gotPath, n, path)
	}
}

func TestLocalPathFileURI(t *testing.T) {
	if runtime.GOOS == "windows" {
		cases := []struct {
			uri  string
			want string
		}{
			{"file:///C:/Music/cover.jpg", `C:\Music\cover.jpg`},
			{"file://localhost/C:/Music/cover.jpg", `C:\Music\cover.jpg`},
			{"file://C:/Music/cover.jpg", `C:\Music\cover.jpg`},
			{"file://fileserver/share/cover.jpg", `\\fileserver\share\cover.jpg`},
			{"file:////fileserver/share/cover.jpg", `\\fileserver\share\cover.jpg`},
		}
		for _, tc := range cases {
			got, ok := localPath(tc.uri)
			if !ok || got != tc.want {
				t.Errorf("localPath(%q) = (%q, %v), want (%q, true)", tc.uri, got, ok, tc.want)
			}
		}
	} else {
		got, ok := localPath("file:///tmp/cover.jpg")
		if !ok || got != "/tmp/cover.jpg" {
			t.Errorf("localPath unix = (%q, %v)", got, ok)
		}
		if _, ok := localPath("file://remote/share/cover.jpg"); ok {
			t.Error("expected remote file:// host rejected on non-Windows")
		}
	}
	if _, ok := localPath("file://"); ok {
		t.Error("empty file:// URI should not be accepted")
	}
}

func TestFetchLimitedStatRejectsOversized(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.bin")
	if err := os.WriteFile(path, make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := FetchLimited(path, 32); got != nil || !errors.Is(err, errFetchTooLarge) {
		t.Fatalf("FetchLimited oversized = (%v, %v), want errFetchTooLarge", got, err)
	}
}
