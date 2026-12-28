package main

import (
	"archive/zip"
	"debug/elf"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreArchiveMustMatchEveryNativeBuild(t *testing.T) {
	const arm, x86 = "jni/arm64-v8a/" + coreName, "jni/x86_64/" + coreName
	expected := map[string]coreObject{}
	for key, contents := range map[string]string{"arm64-v8a": "arm", "x86_64": "x86"} {
		expected[key], _ = fingerprint(strings.NewReader(contents))
	}
	for _, tc := range []struct {
		name string
		rows [][2]string
		good bool
	}{
		{"pair", [][2]string{{arm, "arm"}, {x86, "x86"}}, true},
		{"missing", [][2]string{{arm, "arm"}}, false},
		{"old", [][2]string{{arm, "arm"}, {x86, "old"}}, false},
		{"swapped", [][2]string{{arm, "x86"}, {x86, "arm"}}, false},
		{"repeated", [][2]string{{arm, "arm"}, {x86, "x86"}, {arm, "arm"}}, false},
		{"alias", [][2]string{{arm, "arm"}, {x86, "x86"}, {"jni/./arm64-v8a/" + coreName, "arm"}}, false},
		{"other", [][2]string{{arm, "arm"}, {x86, "x86"}, {"jni/x86/" + coreName, "bad"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "core.aar")
			f, err := os.Create(file)
			if err != nil {
				t.Fatal(err)
			}
			z := zip.NewWriter(f)
			for _, row := range tc.rows {
				w, err := z.Create(row[0])
				if err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write([]byte(row[1])); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			if err := compareArchive(file, "jni", expected); (err == nil) != tc.good {
				t.Fatal(err)
			}
		})
	}
}

func TestAlignedButWrongOrUnboundObject(t *testing.T) {
	p := filepath.Join(t.TempDir(), coreName)
	if err := os.WriteFile(p, library(elf.ELFCLASS64, pageSize), 0600); err != nil {
		t.Fatal(err)
	}
	for _, machine := range []elf.Machine{elf.EM_AARCH64, elf.EM_X86_64} {
		if _, err := nativeCore(p, machine); err == nil {
			t.Fatalf("accepted empty %v library", machine)
		}
	}
}
