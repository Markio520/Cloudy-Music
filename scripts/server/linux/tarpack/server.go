package main

import (
	"bytes"
	"debug/buildinfo"
	"debug/elf"
	"errors"
	"fmt"
	"os"

	"github.com/Markio520/Cloudy-Music/internal/buildproof"
)

var serverPayload = []string{
	"cloudyd", "cloudyd-ctl", "manage-server.sh", "cloudy-server.service",
	"cloudy-server.env.example", "Caddyfile.example", "nginx.conf.example", "README-LINUX.txt", "LICENSE",
}

func serverLicense() ([]byte, error) {
	data, err := buildproof.ServerLicense(".")
	if err != nil {
		return nil, err
	}
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), nil
}

func writeServerLicense(name string) error {
	data, err := serverLicense()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func verifyServerFile(name string, data []byte, arch string) error {
	switch name {
	case "LICENSE":
		want, err := serverLicense()
		if err != nil {
			return err
		}
		if !bytes.Equal(data, want) {
			return errors.New("license or attribution mismatch")
		}
		return nil
	case "cloudyd", "cloudyd-ctl":
		// Inspect the bytes inside the archive. Never start the target.
	default:
		if len(bytes.TrimSpace(data)) == 0 || !isLikelyText(data) {
			return errors.New("expected nonempty text")
		}
		return nil
	}
	r := bytes.NewReader(data)
	f, err := elf.NewFile(r)
	if err != nil {
		return err
	}
	defer f.Close()
	machine := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[arch]
	if f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Type != elf.ET_EXEC || f.Machine != machine {
		return fmt.Errorf("expected Linux %s ELF64 executable", arch)
	}
	info, err := buildinfo.Read(r)
	if err != nil {
		return err
	}
	const module = "github.com/Markio520/Cloudy-Music"
	if info.Main.Path != module || info.Path != module+"/cmd/"+name {
		return fmt.Errorf("unexpected Go package %q", info.Path)
	}
	want := map[string]string{"GOOS": "linux", "GOARCH": arch, "CGO_ENABLED": "0"}
	for _, kv := range info.Settings {
		if value, ok := want[kv.Key]; ok && kv.Value == value {
			delete(want, kv.Key)
		}
	}
	if len(want) != 0 {
		return fmt.Errorf("missing or incorrect Go settings: %v", want)
	}
	return nil
}
