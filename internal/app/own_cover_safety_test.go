package app

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOwnCoverRejectsBrokenPixels(t *testing.T) {
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	for ext, data := range map[string][]byte{".png": testPNG(t), ".jpg": jpg.Bytes()} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cover"+ext)
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if got, typ, err := ownCoverImage(path); err != nil || typ != ext || !bytes.Equal(got, data) {
				t.Fatalf("valid cover changed: %s %v", typ, err)
			}
			broken := data[:len(data)-8]
			if _, _, err := image.DecodeConfig(bytes.NewReader(broken)); err != nil {
				t.Fatalf("fixture must have a valid header: %v", err)
			}
			if err := os.WriteFile(path, broken, 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := ownCoverImage(path); err == nil {
				t.Fatal("truncated cover accepted")
			}
		})
	}
}

func TestOwnCoverRetiresOnlyUnreferencedCopies(t *testing.T) {
	const valid = "1798250000000000000.png"
	for _, tc := range []struct {
		name, suffix string
		remove       bool
	}{
		{"copy", valid, true},
		{"wrong type", "1798250000000000000.txt", false},
		{"not timestamp", "backup.png", false},
		{"short number", "42.jpg", false},
		{"overflow", "9999999999999999999.png", false},
		{"directory", valid, false},
		{"shared", valid, false},
		{"original", valid, false},
		{"restoring", valid, false},
		{"case", valid, runtime.GOOS != "windows"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			dir := a.ownCoversDir()
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			key, other := ownPlaylistKey(1), ownPlaylistKey(2)
			path := filepath.Join(dir, ownCoverPrefix(key)+tc.suffix)
			if tc.name == "directory" {
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, testPNG(t), 0600); err != nil {
				t.Fatal(err)
			}
			m := a.ownCoverMap()
			m[key] = ownCover{Path: path}
			switch tc.name {
			case "shared":
				m[other] = ownCover{Path: dir + string(filepath.Separator) + "." + string(filepath.Separator) + filepath.Base(path)}
			case "original":
				m[other] = ownCover{Orig: path}
			case "restoring":
				m[key] = ownCover{Path: path, Orig: path}
			case "case":
				m[other] = ownCover{Path: strings.ToUpper(path)}
			}
			a.resetOwnCover(key, "")
			if _, ok := a.ownCoverMap()[key]; ok {
				t.Fatal("reset failed")
			}
			_, err := os.Stat(path)
			if tc.remove && !os.IsNotExist(err) || !tc.remove && err != nil {
				t.Fatalf("remove=%t, stat: %v", tc.remove, err)
			}
		})
	}
}
