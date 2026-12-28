package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The synthetic installer is a ZIP. Production uses 7-Zip for the NSIS file.
func extractZipArchive(zipPath, dest string) error {
	z, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer z.Close()
	return os.CopyFS(dest, &z.Reader)
}

func writeTestRootManifest(t *testing.T, root string) {
	t.Helper()
	var manifest strings.Builder
	for _, dir := range []string{"Player", "Server", "Installer", "Portable"} {
		hashes, err := collectFiles(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		for file, hash := range hashes {
			fmt.Fprintf(&manifest, "%s  %s\r\n", hash, strings.ReplaceAll(dir+"/"+file, "/", "\\"))
		}
	}
	if err := os.WriteFile(filepath.Join(root, "SHA256SUMS.txt"), []byte(manifest.String()), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCandidateRejectsIncompleteInventories(t *testing.T) {
	for _, name := range []string{"SHA256SUMS.txt", "Server/SHA256SUMS.txt", "Player/Server/SHA256SUMS.txt"} {
		t.Run(name, func(t *testing.T) {
			root := buildTestCandidate(t, testCandidateSpec{})
			file := filepath.Join(root, name)
			valid, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			line, rest, _ := strings.Cut(string(valid), "\r\n")
			hash, path, _ := strings.Cut(line, "  ")
			for label, content := range map[string]string{
				"missing line":            rest,
				"duplicate":               string(valid) + line + "\r\n",
				"duplicate replaces file": line + "\r\n" + line + "\r\n" + strings.SplitN(rest, "\r\n", 2)[1],
				"trailing space":          hash + "  " + path + " \n" + rest,
				"parent path":             hash + "  ../" + path + "\n" + rest,
				"second newline":          string(valid) + "\n",
				"wrong digest":            strings.Repeat("0", 64) + "  " + path + "\n" + rest,
			} {
				t.Run(label, func(t *testing.T) {
					if err := os.WriteFile(file, []byte(content), 0600); err != nil {
						t.Fatal(err)
					}
					if name == "SHA256SUMS.txt" {
						assertRejectedBeforeExtraction(t, root)
					} else {
						hashes, err := collectFiles(filepath.Dir(file))
						if err != nil {
							t.Fatal(err)
						}
						if err := verifyServerSumsFile(file, hashes, ""); err == nil {
							t.Fatal("invalid internal manifest accepted")
						}
					}
				})
			}
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			assertRejectedBeforeExtraction(t, root)
		})
	}
}

func assertRejectedBeforeExtraction(t *testing.T, root string) {
	t.Helper()
	err := verifyCandidatePayload(root, payloadVerifyOptions{ExtractInstaller: func(string, string) error {
		t.Fatal("unexpected installer extraction")
		return nil
	}})
	if err == nil {
		t.Fatal("invalid payload accepted")
	}
}

func TestCandidateRejectsExtraStandaloneFiles(t *testing.T) {
	for _, dir := range []string{"Installer", "Portable"} {
		root := buildTestCandidate(t, testCandidateSpec{})
		if err := os.WriteFile(filepath.Join(root, dir, "stale"), []byte("extra"), 0600); err != nil {
			t.Fatal(err)
		}
		assertRejectedBeforeExtraction(t, root)
	}
}

func TestCandidateZipRequiresExactOriginalEntries(t *testing.T) {
	for _, tc := range []struct {
		label, name string
		attrs       uint32
	}{
		{"duplicate", "icon.png", 0},
		{"case alias", "ICON.png", 0},
		{"directory alias", "./icon.png", 0},
		{"parent path", "a/../icon.png", 0},
		{"backslash", "fonts\\OFL.txt", 0},
		{"trailing dot", "icon.png.", 0},
		{"directory", "extra/", 0},
		{"symlink", "icon.png", 0xa000 << 16},
		{"reparse", "icon.png", 0x400},
		{"device", "icon.png", 0x40},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := buildTestCandidate(t, testCandidateSpec{})
			path := filepath.Join(root, "Portable", "Cloudy-Music-Portable.zip")
			z, err := zip.OpenReader(path)
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			w := zip.NewWriter(&buf)
			for _, f := range z.File {
				if tc.attrs != 0 && f.Name == tc.name {
					f.ExternalAttrs = tc.attrs
				}
				if err := w.Copy(f); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			if tc.attrs == 0 {
				out, err := w.Create(tc.name)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasSuffix(tc.name, "/") {
					if _, err = out.Write([]byte("png-icon-bytes")); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			writeTestRootManifest(t, root)
			assertRejectedBeforeExtraction(t, root)
		})
	}
}

func TestCandidateRejectsUnknownOrMissingNSISPlugin(t *testing.T) {
	for _, extra := range []bool{false, true} {
		root := buildTestCandidate(t, testCandidateSpec{})
		err := verifyCandidatePayload(root, payloadVerifyOptions{ExtractInstaller: func(src, dest string) error {
			if err := extractZipArchive(src, dest); err != nil {
				return err
			}
			if extra {
				return os.WriteFile(filepath.Join(dest, "$PLUGINSDIR", "extra.dll"), []byte("fixture"), 0600)
			}
			return os.Remove(filepath.Join(dest, "$PLUGINSDIR", "nsDialogs.dll"))
		}})
		if err == nil || !strings.Contains(err.Error(), "$PLUGINSDIR/") {
			t.Fatalf("wrong NSIS inventory result %v", err)
		}
	}
}
