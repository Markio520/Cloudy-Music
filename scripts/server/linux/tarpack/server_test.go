package main

import (
	"archive/tar"
	"bytes"
	"debug/elf"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

// Only an ELF header, sections and Go metadata. This fixture has no code.
func syntheticServerELF(t *testing.T, name, arch string, machine elf.Machine) []byte {
	t.Helper()
	const module = "github.com/Markio520/Cloudy-Music"
	info := debug.BuildInfo{Path: module + "/cmd/" + name, Main: debug.Module{Path: module, Version: "(devel)"},
		Settings: []debug.BuildSetting{{Key: "GOOS", Value: "linux"}, {Key: "GOARCH", Value: arch}, {Key: "CGO_ENABLED", Value: "0"}}}
	blob := make([]byte, 32)
	copy(blob, "\xff Go buildinf:")
	blob[14], blob[15] = 8, 2
	for _, s := range []string{"go1.27.5", string(make([]byte, 16)) + info.String() + string(make([]byte, 16))} {
		blob = binary.AppendUvarint(blob, uint64(len(s)))
		blob = append(blob, s...)
	}
	const start = 384
	const names = "\x00.go.buildinfo\x00"
	size := uint64(len(blob))
	h := elf.Header64{Type: uint16(elf.ET_EXEC), Machine: uint16(machine), Version: 1, Ehsize: 64,
		Phoff: 64, Phentsize: 56, Phnum: 1, Shoff: 120, Shentsize: 64, Shnum: 3, Shstrndx: 1}
	copy(h.Ident[:], "\x7fELF\x02\x01\x01")
	var buf bytes.Buffer
	for _, v := range []any{h, elf.Prog64{Type: uint32(elf.PT_LOAD), Vaddr: start, Off: start, Filesz: size, Memsz: size},
		elf.Section64{}, elf.Section64{Type: uint32(elf.SHT_STRTAB), Off: 312, Size: uint64(len(names))},
		elf.Section64{Type: uint32(elf.SHT_PROGBITS), Name: 1, Off: start, Addr: start, Size: size}} {
		if err := binary.Write(&buf, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	buf.WriteString(names)
	buf.Write(make([]byte, start-buf.Len()))
	buf.Write(blob)
	return buf.Bytes()
}

func TestStrictServerTargets(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("resources/licenses", 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"LICENSE": "AGPL\r\n", "resources/licenses/credits.md": "Fixture credits\r\n"} {
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeServerLicense("combined"); err != nil {
		t.Fatal(err)
	}
	license, err := os.ReadFile("combined")
	if err != nil || !bytes.HasPrefix(license, []byte("AGPL\n")) || !bytes.HasSuffix(license, []byte("Fixture credits\n")) || bytes.ContainsRune(license, '\r') {
		t.Fatal("missing attribution or incorrect license endings")
	}

	for arch, machine := range map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64} {
		t.Run(arch, func(t *testing.T) {
			root := "cloudy-server-linux-" + arch
			files := map[string][]byte{"LICENSE": license, "manage-server.sh": []byte("#!/bin/sh\n"),
				"cloudyd":     syntheticServerELF(t, "cloudyd", arch, machine),
				"cloudyd-ctl": syntheticServerELF(t, "cloudyd-ctl", arch, machine)}
			for _, name := range []string{"cloudy-server.service", "cloudy-server.env.example", "Caddyfile.example", "nginx.conf.example", "README-LINUX.txt"} {
				files[name] = []byte("fixture\n")
			}
			verify := func(root string, files map[string][]byte) error {
				p := filepath.Join(t.TempDir(), "candidate.tar.gz")
				entries := []rawTarEntry{{root + "/", tar.TypeDir, 0755, nil}}
				var sums string
				exec := parseExecSet(defaultExecNames)
				for name, data := range files {
					mode := int64(0644)
					if exec[name] {
						mode = 0755
					}
					entries = append(entries, rawTarEntry{root + "/" + name, tar.TypeReg, mode, data})
					sums += sha256Hex(data) + "  " + name + "\n"
				}
				entries = append(entries, rawTarEntry{root + "/SHA256SUMS.txt", tar.TypeReg, 0644, []byte(sums)})
				writeRawTarGz(t, p, entries)
				return verifyTarget(p, exec, arch)
			}
			if err := verify(root, files); err != nil {
				t.Fatal(err)
			}
			if err := verify("wrong-root", files); err == nil {
				t.Fatal("accepted wrong root")
			}
			for label, change := range map[string]func(map[string][]byte){
				"missing template":     func(f map[string][]byte) { delete(f, "Caddyfile.example") },
				"extra file":           func(f map[string][]byte) { f["extra"] = []byte("extra") },
				"substituted template": func(f map[string][]byte) { delete(f, "README-LINUX.txt"); f["readme"] = []byte("text") },
				"no credits":           func(f map[string][]byte) { f["LICENSE"] = []byte("AGPL\n") },
				"wrong machine":        func(f map[string][]byte) { f["cloudyd"] = syntheticServerELF(t, "cloudyd", arch, elf.EM_386) },
				"wrong package":        func(f map[string][]byte) { f["cloudyd-ctl"] = f["cloudyd"] },
				"wrong GOARCH":         func(f map[string][]byte) { f["cloudyd-ctl"] = syntheticServerELF(t, "cloudyd-ctl", "386", machine) },
				"truncated ELF":        func(f map[string][]byte) { f["cloudyd"] = f["cloudyd"][:32] },
			} {
				t.Run(label, func(t *testing.T) {
					changed := maps.Clone(files)
					change(changed)
					if err := verify(root, changed); err == nil {
						t.Fatal("accepted invalid package with matching checksums")
					}
				})
			}
		})
	}
}

func TestArchiveCannotReplacePreviousOutput(t *testing.T) {
	out := filepath.Join(t.TempDir(), "existing.tar.gz")
	if err := os.WriteFile(out, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := packDir(t.TempDir(), out, "pkg", nil); err == nil {
		t.Fatal("accepted an existing archive")
	}
	if b, err := os.ReadFile(out); err != nil || string(b) != "previous" {
		t.Fatal("changed previous archive")
	}
}
