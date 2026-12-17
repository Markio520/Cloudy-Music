package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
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
		fmt.Printf("SHA-256 %x\n", sha256.Sum256(pub))
	case len(args) == 4 && args[0] == "sign":
		seed, err := read(args[1], ed25519.SeedSize)
		if err != nil || len(seed) != ed25519.SeedSize {
			return errors.New("签名密钥须为 32 字节种子")
		}
		b, err := read(args[2], sourcepack.MaxSize)
		if err != nil {
			return err
		}
		raw, err := sourcepack.Sign(b, ed25519.NewKeyFromSeed(seed))
		if err != nil {
			return err
		}
		return create(args[3], raw)
	case len(args) == 2 && args[0] == "verify":
		p, err := sourcepack.ReadFile(args[1])
		if err != nil {
			return err
		}
		fmt.Printf("%s %s · v%d\nSHA-256 %s\n", p.ID, p.Version, p.Format, p.Fingerprint)
		for _, child := range p.Sources {
			fmt.Printf("%s %q %q %v %v\n", child.ID, child.Source.Name, child.Origin, child.Permissions, child.Codecs)
		}
	default:
		return errors.New("sourcepack keygen KEY | sign KEY MANIFEST OUT.cloudysource | verify FILE.cloudysource")
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
