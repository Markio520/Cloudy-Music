package buildproof

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestServerLicenseVerbatim(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	license, credits := read("LICENSE"), read("resources/licenses/credits.md")
	if !bytes.Contains(license, []byte("GNU AFFERO GENERAL PUBLIC LICENSE")) || !bytes.Contains(credits, []byte("github.com/nya-owo/mygo")) {
		t.Fatal("missing project license or dependency attribution")
	}
	combined, err := ServerLicense(root)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(combined, license) || !bytes.HasSuffix(combined, credits) || bytes.Count(combined, license) != 1 || bytes.Count(combined, credits) != 1 {
		t.Fatal("source documents must survive packaging intact and in order")
	}
	if !bytes.Contains(combined[len(license):len(combined)-len(credits)], []byte("仅供播放器使用的依赖")) {
		t.Fatal("missing scope of attribution")
	}
}

func TestServerLicenseRejectsIncompleteInputs(t *testing.T) {
	for _, bad := range []string{"LICENSE", "resources/licenses/credits.md"} {
		for _, kind := range []string{"missing", "empty", "whitespace", "directory"} {
			t.Run(bad+"/"+kind, func(t *testing.T) {
				root := t.TempDir()
				if err := os.MkdirAll(filepath.Join(root, "resources/licenses"), 0700); err != nil {
					t.Fatal(err)
				}
				for _, path := range []string{"LICENSE", "resources/licenses/credits.md"} {
					data := "test license"
					dest := filepath.Join(root, path)
					if path == bad {
						switch kind {
						case "missing":
							continue
						case "empty":
							data = ""
						case "whitespace":
							data = " \r\n\t"
						case "directory":
							if err := os.Mkdir(dest, 0700); err != nil {
								t.Fatal(err)
							}
							continue
						}
					}
					if err := os.WriteFile(dest, []byte(data), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if data, err := ServerLicense(root); err == nil || data != nil {
					t.Fatal("incomplete license accepted")
				}
			})
		}
	}
}
