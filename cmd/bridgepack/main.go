// Command bridgepack signs, verifies and stages trusted bridge component
// manifests for private-cloud distribution. It is a publisher tool: the
// signing seed stays outside the repository, and only the signed manifest and
// the matching executable are copied to the server's bridge directory.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
)

func create(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func read(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(b)) > max {
		return nil, errors.New("文件读取失败或过大")
	}
	return b, nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// manifestName is the flat server-side file name for a signed manifest.
func manifestName(m bridgecomponent.Manifest) string {
	return fmt.Sprintf("%s-%s-%s-%s.cloudybridge", m.Component, m.Version, m.OS, m.Arch)
}

func stage(manifestPath, binaryPath, dir string) error {
	raw, err := read(manifestPath, bridgecomponent.MaxManifest)
	if err != nil {
		return err
	}
	p, err := bridgecomponent.Parse(raw)
	if err != nil {
		return err
	}
	bin, err := read(binaryPath, bridgecomponent.MaxBinary)
	if err != nil {
		return err
	}
	if int64(len(bin)) != p.Size {
		return fmt.Errorf("可执行文件大小 %d 与清单 %d 不一致", len(bin), p.Size)
	}
	if got := sha256Hex(bin); got != p.SHA256 {
		return fmt.Errorf("可执行文件摘要 %s 与清单不一致", got)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := create(filepath.Join(dir, p.SHA256+".exe"), bin); err != nil && !os.IsExist(err) {
		return err
	}
	if err := create(filepath.Join(dir, manifestName(p.Manifest)), p.Raw()); err != nil && !os.IsExist(err) {
		return err
	}
	fmt.Printf("staged %s %s/%s %s\n", p.Component, p.OS, p.Arch, p.Version)
	return nil
}

func run(args []string) error {
	switch {
	case len(args) == 2 && args[0] == "keygen":
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		if err = create(args[1], key.Seed()); err != nil {
			return err
		}
		fmt.Printf("public-key %s\nSHA-256 %s\n", base64.StdEncoding.EncodeToString(pub), bridgecomponent.FingerprintOf(pub))
	case len(args) == 4 && args[0] == "sign":
		seed, err := read(args[1], ed25519.SeedSize)
		if err != nil || len(seed) != ed25519.SeedSize {
			return errors.New("签名密钥须为 32 字节种子")
		}
		b, err := read(args[2], bridgecomponent.MaxManifest)
		if err != nil {
			return err
		}
		raw, err := bridgecomponent.Sign(b, ed25519.NewKeyFromSeed(seed))
		if err != nil {
			return err
		}
		return create(args[3], raw)
	case len(args) == 2 && args[0] == "verify":
		raw, err := read(args[1], bridgecomponent.MaxManifest)
		if err != nil {
			return err
		}
		p, err := bridgecomponent.Parse(raw)
		if err != nil {
			return err
		}
		fmt.Printf("%s %s %s/%s %s size=%d\nsha256 %s\nsigner %s\n", p.Component, p.Version, p.OS, p.Arch, p.Protocol, p.Size, p.SHA256, p.Fingerprint)
		if p.MinClient != "" {
			fmt.Printf("minClient %s\n", p.MinClient)
		}
		if p.Notes != "" {
			fmt.Printf("notes %s\n", p.Notes)
		}
	case len(args) == 4 && args[0] == "stage":
		return stage(args[1], args[2], args[3])
	default:
		return errors.New("bridgepack keygen SEED | sign SEED MANIFEST.json OUT.cloudybridge | verify FILE.cloudybridge | stage FILE.cloudybridge BRIDGE.exe SERVER_BRIDGE_DIR")
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
