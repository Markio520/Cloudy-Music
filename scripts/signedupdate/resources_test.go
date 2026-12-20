package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStagedResourcesExcludePrivateFiles(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	names := strings.Fields(runtimeResources + " icon-dev.png")
	for _, name := range append(names, "personal.db", "licenses/local-config.json", "windows-amd64/Server/cloudyd.exe") {
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := stageResources(os.DirFS(src), dst); err != nil {
		t.Fatal(err)
	}
	count := 0
	err := filepath.WalkDir(dst, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			count++
		}
		return nil
	})
	if err != nil || count != len(names) {
		t.Fatal("unexpected resource set", count, err)
	}
	for _, name := range names {
		if data, err := os.ReadFile(filepath.Join(dst, name)); err != nil || string(data) != name {
			t.Fatal(name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, names[0]), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if stageResources(os.DirFS(src), t.TempDir()) == nil {
		t.Fatal("empty resource accepted")
	}
}
