package main

import (
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed resources.txt
var runtimeResources string

// A development resource directory can contain private configuration or
// unpacked adapters. Only known release files may enter a signed update.
func stageResources(src fs.FS, dst string) error {
	for _, name := range strings.Fields(runtimeResources + " icon-dev.png") {
		if !filepath.IsLocal(name) {
			return fmt.Errorf("invalid resource path %q", name)
		}
		st, err := fs.Lstat(src, name)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Size() == 0 {
			return fmt.Errorf("invalid release resource %q", name)
		}
		data, err := fs.ReadFile(src, name)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err = os.WriteFile(target, data, 0600); err != nil {
			return err
		}
	}
	return nil
}
