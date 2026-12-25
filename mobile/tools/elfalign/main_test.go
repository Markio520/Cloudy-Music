package main

import (
	"archive/zip"
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// library is the smallest ELF file with one LOAD segment aligned to align.
func library(class elf.Class, align uint64) []byte {
	var b bytes.Buffer
	ident := [elf.EI_NIDENT]byte{0x7f, 'E', 'L', 'F', byte(class), byte(elf.ELFDATA2LSB), 1}
	if class == elf.ELFCLASS32 {
		_ = binary.Write(&b, binary.LittleEndian, elf.Header32{Ident: ident, Type: 3, Machine: 40, Version: 1, Phoff: 52, Ehsize: 52, Phentsize: 32, Phnum: 1})
		_ = binary.Write(&b, binary.LittleEndian, elf.Prog32{Type: uint32(elf.PT_LOAD), Align: uint32(align)})
		return b.Bytes()
	}
	_ = binary.Write(&b, binary.LittleEndian, elf.Header64{Ident: ident, Type: 3, Machine: 183, Version: 1, Phoff: 64, Ehsize: 64, Phentsize: 56, Phnum: 1})
	_ = binary.Write(&b, binary.LittleEndian, elf.Prog64{Type: uint32(elf.PT_LOAD), Align: align})
	return b.Bytes()
}

func archive(t *testing.T, name string, method uint16, lead int, lib []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	const entry = "lib/arm64-v8a/x.so"
	// The first entry's data starts after its 30-byte header, name and extra.
	w, err := z.CreateRaw(&zip.FileHeader{Name: entry, Method: method, Extra: make([]byte, max(0, lead-30-len(entry))),
		UncompressedSize64: uint64(len(lib)), CompressedSize64: uint64(len(lib))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(lib); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAlignment(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good, bad := library(elf.ELFCLASS64, 16<<10), library(elf.ELFCLASS64, 4<<10)
	for _, tt := range []struct {
		name, path string
		checked    int
		problem    string
	}{
		{"16 KB", write("good.so", good), 1, ""},
		{"64 KB", write("more.so", library(elf.ELFCLASS64, 64<<10)), 1, ""},
		{"4 KB", write("bad.so", bad), 1, "0x1000"},
		{"32 位", write("old.so", library(elf.ELFCLASS32, 4<<10)), 0, ""},
		{"文件夹", filepath.Dir(write("d/arm64-v8a/y.so", bad)), 1, "y.so"},
		{"AAR", archive(t, "a.aar", zip.Store, 0, good), 1, ""},
		{"APK 位置对", archive(t, "a.apk", zip.Store, 16<<10, good), 1, ""},
		{"APK 位置不对", archive(t, "b.apk", zip.Store, 4<<10, good), 1, "在包里的位置"},
		{"APK 里的库不对", archive(t, "c.apk", zip.Store, 16<<10, bad), 1, "x.so"},
	} {
		n, err := check(tt.path)
		if n != tt.checked || (err == nil) != (tt.problem == "") || err != nil && !strings.Contains(err.Error(), tt.problem) {
			t.Errorf("%s: %d, %v", tt.name, n, err)
		}
	}
}
