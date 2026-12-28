// Command elfalign checks that the 64-bit native libraries in its arguments,
// each a .so, a folder, an .apk or an .aar, load on Android devices with 16 KB
// memory pages. It fails when one does not, or when there is none to check.
package main

import (
	"archive/zip"
	"bytes"
	"debug/elf"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const pageSize = 16 << 10

func main() {
	jni := flag.String("jni", "", "compare packaged Cloudy JNI objects to this fresh arm64-v8a and x86_64 build")
	flag.Parse()
	checked := 0
	var problems []error
	for _, path := range flag.Args() {
		n, err := check(path)
		checked += n
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
		}
	}
	if *jni != "" {
		if err := verifyCore(*jni, flag.Args()); err != nil {
			problems = append(problems, err)
		}
	}
	if checked == 0 && len(problems) == 0 {
		problems = append(problems, errors.New("没有找到要检查的 64 位 .so"))
	}
	if err := errors.Join(problems...); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("16 KB 对齐检查通过：%d 个 64 位库\n", checked)
}

// check returns how many 64-bit libraries path holds and what is wrong.
func check(path string) (checked int, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	switch ext := strings.ToLower(filepath.Ext(path)); {
	case info.IsDir():
		var problems []error
		err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(p) != ".so" {
				return err
			}
			n, err := check(p)
			checked += n
			if err != nil {
				problems = append(problems, fmt.Errorf("%s: %w", p, err))
			}
			return nil
		})
		return checked, errors.Join(append(problems, err)...)
	case ext == ".apk" || ext == ".aar":
		return checkArchive(path, ext == ".apk")
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return checkLibrary(f)
}

// checkArchive also looks at where a library stands in an APK: one stored
// uncompressed is mapped from there directly.
func checkArchive(path string, mapped bool) (checked int, err error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return 0, err
	}
	defer z.Close()
	var problems []error
	for _, entry := range z.File {
		if !strings.HasSuffix(entry.Name, ".so") {
			continue
		}
		r, err := entry.Open()
		if err != nil {
			return checked, err
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return checked, err
		}
		n, err := checkLibrary(bytes.NewReader(data))
		if n > 0 && err == nil && mapped && entry.Method == zip.Store {
			var at int64
			if at, err = entry.DataOffset(); err == nil && at%pageSize != 0 {
				err = fmt.Errorf("在包里的位置 %#x 没有按 16 KB 对齐", at)
			}
		}
		checked += n
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", entry.Name, err))
		}
	}
	return checked, errors.Join(problems...)
}

// checkLibrary returns 1 for a 64-bit library, 0 for a 32-bit one: no 32-bit
// device has 16 KB pages.
func checkLibrary(r io.ReaderAt) (int, error) {
	f, err := elf.NewFile(r)
	if err != nil {
		return 0, err
	}
	if f.Class != elf.ELFCLASS64 {
		return 0, nil
	}
	loads := 0
	for _, p := range f.Progs {
		if p.Type != elf.PT_LOAD {
			continue
		}
		loads++
		if p.Align%pageSize != 0 || p.Align == 0 || p.Off%pageSize != p.Vaddr%pageSize {
			return 1, fmt.Errorf("LOAD 段按 %#x 对齐，要求 16 KB", p.Align)
		}
	}
	if loads == 0 {
		return 1, errors.New("没有 LOAD 段")
	}
	return 1, nil
}
