package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed resources.txt
var runtimeResources string

// A development resource directory can contain private configuration or
// unpacked adapters. Only known release files may enter a signed update.
func stageResources(src, dst string) error {
	root, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, name := range strings.Fields(runtimeResources + " icon-dev.png") {
		if !filepath.IsLocal(name) {
			return fmt.Errorf("invalid resource path %q", name)
		}
		st, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Size() == 0 {
			return fmt.Errorf("invalid release resource %q", name)
		}
		data, err := root.ReadFile(name)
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
