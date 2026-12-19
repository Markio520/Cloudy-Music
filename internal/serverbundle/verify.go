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

const Manifest = "SHA256SUMS.txt"

// Only these files may be launched or exported. The manifest is copied
// byte-for-byte and never supplies paths to the exporter.
func FileNames() [6]string {
	return [6]string{"Cloudy Server.exe", "cloudyd.exe", "cloudyd-ctl.exe", "README.txt", "LICENSE", Manifest}
}

var ErrIntegrity = errors.New("Cloudy Server 安装文件缺失、被占用或校验失败，请重新解压完整安装包")

// WithVerified keeps the Windows directory and allowlisted payload locked
// against replacement from before verification through export or CreateProcess.
// The caller must not move work to a goroutine outliving use.
func WithVerified(dir string, use func() error) error {
	release, err := pinDeployment(dir)
	if err != nil {
		return ErrIntegrity
	}
	defer release()
	if err := Verify(dir); err != nil {
		return ErrIntegrity
	}
	return use()
}

// The installation manifest only provides a consistency check. It is never
// a source of paths to open and is not a substitute for a release signature.
func Verify(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrIntegrity
	}
	files := make(map[string]bool)
	for _, name := range FileNames() {
		if name != Manifest {
			files[name] = false
		}
	}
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
		f, e := root.Open(name)
		if e != nil {
			return nil, e
		}
		opened, e := f.Stat()
		if e != nil || !os.SameFile(stat, opened) {
			f.Close()
			return nil, ErrIntegrity
		}
		return f, nil
	}
	list, e := open(Manifest)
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
