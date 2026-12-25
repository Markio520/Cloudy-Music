package playlistimport

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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

// pureParseAllowlist 是本包非测试源码允许 import 的“纯解析”标准库白名单。
//
// 只有不碰文件系统、不碰网络、不执行命令、不做反射/链接的纯文本/压缩/编码库
// 才能进来。新增 import 必须先在这里显式登记；没登记的会被测试打回。
var pureParseAllowlist = map[string]bool{
	"archive/zip":   true, // 读 XLSX 的 ZIP 容器（只解内存里的字节）
	"bytes":         true,
	"encoding/csv":  true,
	"encoding/json": true,
	"encoding/xml":  true, // 读 XLSX 的 XML 部件
	"errors":        true,
	"io":            true,
	"net/url":       true, // 只做 URL 文本解析（links.go），绝不请求
	"regexp":        true,
	"slices":        true,
	"sort":          true,
	"strconv":       true,
	"strings":       true,
	"unicode":       true,
	"unicode/utf8":  true,

	// 同样纯：只有一张繁体到简体的字表。
	"github.com/Markio520/Cloudy-Music/internal/hanzi": true,
}

// pureParseAllowPrefixes 是允许的库族前缀（纯压缩算法）。
var pureParseAllowPrefixes = []string{"compress/"}

// pureParseDeny 是明确禁止的 import（即便误加进白名单也不允许）。
var pureParseDeny = map[string]bool{
	"os": true, "os/exec": true, "os/signal": true, "syscall": true,
	"net": true, "net/http": true, "net/rpc": true, "net/smtp": true,
	"io/ioutil": true, "unsafe": true, "plugin": true,
}

func pureParseImportAllowed(imp string) bool {
	if pureParseDeny[imp] {
		return false
	}
	for _, p := range pureParseAllowPrefixes {
		if strings.HasPrefix(imp, p) {
			return true
		}
	}
	return pureParseAllowlist[imp]
}

// TestPlaylistImportPurityWhitelist 逐个检查非测试源码的 import：只许白名单里的
// 纯解析库（archive/zip、encoding/xml、compress/* 等）。
func TestPlaylistImportPurityWhitelist(t *testing.T) {
	files, err := packageFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("没找到非测试源文件")
	}
	for _, f := range files {
		for _, imp := range f.imports {
			if pureParseImportAllowed(imp) {
				continue
			}
			t.Errorf("%s import %q 不在纯解析白名单里（purity_test.go 的 pureParseAllowlist）", f.name, imp)
		}
	}
}

// TestPlaylistImportPurityDenyList 确保危险包即便有人加进白名单也过不去。
func TestPlaylistImportPurityDenyList(t *testing.T) {
	for _, imp := range []string{"os", "os/exec", "net", "net/http", "io/ioutil", "syscall", "unsafe", "plugin"} {
		if pureParseImportAllowed(imp) {
			t.Errorf("%q 必须被禁止", imp)
		}
	}
	if !pureParseImportAllowed("compress/flate") || !pureParseImportAllowed("archive/zip") || !pureParseImportAllowed("encoding/xml") {
		t.Error("纯解析白名单少了 archive/zip / encoding/xml / compress/*")
	}
}
