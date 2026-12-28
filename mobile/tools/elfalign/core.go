package main

import (
	"archive/zip"
	"crypto/sha256"
	"debug/elf"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const coreName = "libcloudycore.so"

var coreABIs = []struct {
	name    string
	machine elf.Machine
}{
	{"arm64-v8a", elf.EM_AARCH64},
	{"x86_64", elf.EM_X86_64},
}

type coreObject struct {
	sum  [sha256.Size]byte
	size uint64
}

// Alignment alone says nothing about the ABI, exported methods or whether
// Gradle picked up this build's object rather than an old intermediate.
func nativeCore(file string, machine elf.Machine) (coreObject, error) {
	f, err := os.Open(file)
	if err != nil {
		return coreObject{}, err
	}
	defer f.Close()
	image, err := elf.NewFile(f)
	if err != nil {
		return coreObject{}, err
	}
	if image.Type != elf.ET_DYN || image.Class != elf.ELFCLASS64 || image.Data != elf.ELFDATA2LSB || image.Machine != machine {
		return coreObject{}, fmt.Errorf("%s: expected a little-endian ELF64 shared object for %s", file, machine)
	}
	exports, err := image.DynamicSymbols()
	if err != nil {
		return coreObject{}, err
	}
	const bridge = "Java_com_markio520_cloudymusic_core_NativeBridge_"
	for _, method := range []string{"nativeInvoke", "nativeCancel"} {
		found := false
		for _, s := range exports {
			if s.Name == bridge+method && s.Section != elf.SHN_UNDEF && elf.ST_TYPE(s.Info) == elf.STT_FUNC &&
				elf.ST_BIND(s.Info) == elf.STB_GLOBAL && elf.ST_VISIBILITY(s.Other) == elf.STV_DEFAULT {
				found = true
				break
			}
		}
		if !found {
			return coreObject{}, fmt.Errorf("%s: no exported %s", file, method)
		}
	}
	if _, err := checkLibrary(f); err != nil {
		return coreObject{}, err
	}
	return fingerprint(f)
}

func fingerprint(r io.Reader) (coreObject, error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	return coreObject{[sha256.Size]byte(h.Sum(nil)), uint64(n)}, err
}

func verifyCore(dir string, paths []string) error {
	expected := make(map[string]coreObject)
	for _, abi := range coreABIs {
		object, err := nativeCore(filepath.Join(dir, abi.name, coreName), abi.machine)
		if err != nil {
			return fmt.Errorf("%s: %w", abi.name, err)
		}
		expected[abi.name] = object
		fmt.Printf("%s  %s  %d bytes  %x\n", abi.name, abi.machine, object.size, object.sum)
	}
	archives := map[string]string{".apk": "lib", ".aar": "jni"}
	for _, name := range paths {
		ext := strings.ToLower(filepath.Ext(name))
		prefix, ok := archives[ext]
		if !ok {
			return fmt.Errorf("expected one APK and one AAR, got %s", name)
		}
		delete(archives, ext)
		if err := compareArchive(name, prefix, expected); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if len(archives) != 0 {
		return fmt.Errorf("expected one APK and one AAR")
	}
	return nil
}

func compareArchive(file, prefix string, expected map[string]coreObject) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	seen := make(map[string]bool)
	for _, entry := range z.File {
		if !strings.EqualFold(path.Base(strings.ReplaceAll(entry.Name, "\\", "/")), coreName) {
			continue
		}
		abi := path.Base(path.Dir(entry.Name))
		want, ok := expected[abi]
		if !ok || entry.Name != prefix+"/"+abi+"/"+coreName || seen[abi] || !entry.Mode().IsRegular() {
			return fmt.Errorf("unexpected or repeated JNI object %s", entry.Name)
		}
		if entry.UncompressedSize64 != want.size {
			return fmt.Errorf("wrong size for %s", entry.Name)
		}
		r, err := entry.Open()
		if err != nil {
			return err
		}
		got, err := fingerprint(r)
		r.Close()
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("JNI content differs for %s", entry.Name)
		}
		seen[abi] = true
	}
	if len(seen) != len(expected) {
		return fmt.Errorf("missing JNI object, found %d of %d", len(seen), len(expected))
	}
	return nil
}
