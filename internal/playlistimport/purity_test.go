package playlistimport

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
)

type pkgSourceFile struct {
	name    string
	imports []string
}

// packageFiles 读出本包的非测试源文件及它们 import 的路径（静态检查用）。
func packageFiles() ([]pkgSourceFile, error) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var out []pkgSourceFile
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}
		var imps []string
		for _, s := range f.Imports {
			v, err := strconv.Unquote(s.Path.Value)
			if err == nil {
				imps = append(imps, v)
			}
		}
		out = append(out, pkgSourceFile{name: p, imports: imps})
	}
	return out, nil
}
