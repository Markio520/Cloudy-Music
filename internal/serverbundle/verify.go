package serverbundle

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// The installation manifest only provides a consistency check. It is never
// a source of paths to open and is not a substitute for a release signature.
func Verify(dir string) error {
	files := map[string]bool{"Cloudy Server.exe": false, "cloudyd.exe": false, "cloudyd-ctl.exe": false, "README.txt": false, "LICENSE": false}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return errors.New("无法打开部署目录")
	}
	defer root.Close()
	open := func(name string) (*os.File, error) {
		stat, e := root.Lstat(name)
		if e != nil || !stat.Mode().IsRegular() {
			return nil, fmt.Errorf("缺少正常文件 %s，请重新解压完整部署包", name)
		}
		return root.Open(name)
	}
	list, e := open("SHA256SUMS.txt")
	if e != nil {
		return e
	}
	defer list.Close()
	scan := bufio.NewScanner(list)
	invalid := errors.New("摘要清单格式不正确或包含重复文件，请核对部署包")
	for scan.Scan() {
		hash, name, ok := strings.Cut(scan.Text(), "  ")
		done, known := files[name]
		if !ok || !known || done || len(hash) != 64 {
			return invalid
		}
		f, e := open(name)
		if e != nil {
			return e
		}
		sum := sha256.New()
		n, e := io.Copy(sum, f)
		f.Close()
		if e != nil || n == 0 || !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), hash) {
			return fmt.Errorf("%s 校验失败，请先核对原始部署包", name)
		}
		files[name] = true
	}
	if scan.Err() != nil {
		return invalid
	}
	for _, done := range files {
		if !done {
			return invalid
		}
	}
	return nil
}
