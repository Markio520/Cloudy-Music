// Command signedupdate builds signed Windows releases without editing the checkout.
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const githubRepo = "Markio520/Cloudy-Music"

type channel struct {
	url    string
	github bool
	deltas int
}

func (c channel) updates(pub string) (map[string]any, error) {
	if c.deltas < 0 || c.github && c.url != "" || !c.github && !validFeed(c.url) {
		return nil, fmt.Errorf("choose either -github or -url HTTPS and a non-negative -deltas count")
	}
	u := map[string]any{"publicKey": pub, "deltas": c.deltas}
	if c.github {
		// MyGo resolves the manifest from latest and each archive from its
		// own version tag, including the bases for subsequent delta builds.
		u["github"] = githubRepo
	} else {
		u["url"] = strings.TrimRight(c.url, "/")
	}
	return u, nil
}

func main() {
	feed := flag.String("url", "", "HTTPS directory for signed releases")
	github := flag.Bool("github", false, "build for public GitHub Releases of "+githubRepo+" (does not upload)")
	deltas := flag.Int("deltas", 3, "number of previous signed releases to build patches from (0 skips network lookup)")
	pub := flag.String("pub", "", "path to mygo-update.pub")
	out := flag.String("out", "", "new output directory")
	flag.Parse()
	ch := channel{url: *feed, github: *github, deltas: *deltas}
	if *pub == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	key, e := os.ReadFile(*pub)
	if e != nil {
		log.Fatal(e)
	}
	if e = build(ch, strings.TrimSpace(string(key)), os.Getenv("MYGO_UPDATER_PRIVATE_KEY"), *out, "", nil); e != nil {
		log.Fatal(e)
	}
}

func validFeed(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(s, "?#\\ \t\r\n")
}

// Compare only to detect an uncommitted version bump. No checkout field
// is used to populate the staged configuration.
func checkReleaseVersion(committed string) error {
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		return err
	}
	var local struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &local); err != nil {
		return fmt.Errorf("read checkout mygo.json version: %w", err)
	}
	if strings.TrimSpace(committed) == "" || local.Version != committed {
		return fmt.Errorf("mygo.json version mismatch: checkout %q, HEAD %q; commit the intended version before signing", local.Version, committed)
	}
	return nil
}

func build(ch channel, pub, key, out, version string, probe []byte) error {
	return buildRelease(ch, pub, key, out, version, probe, true)
}

func buildRelease(ch channel, pub, key, out, version string, probe []byte, includeServer bool) error {
	if !includeServer && probe == nil {
		return fmt.Errorf("server-free staging is restricted to migration tests")
	}
	updates, err := ch.updates(pub)
	if err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid MYGO_UPDATER_PRIVATE_KEY")
	}
	derived := ed25519.NewKeyFromSeed(raw[:ed25519.SeedSize])
	if !derived.Equal(ed25519.PrivateKey(raw)) || base64.StdEncoding.EncodeToString(derived[ed25519.SeedSize:]) != pub {
		return fmt.Errorf("missing or mismatched MYGO_UPDATER_PRIVATE_KEY")
	}
	stage, err := os.MkdirTemp("", "cloudy-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = stageReleaseSource(".", stage); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(stage, "mygo.json"))
	if err != nil {
		return err
	}
	var cfg map[string]any
	if err = json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if probe == nil {
		committed, _ := cfg["version"].(string)
		if err := checkReleaseVersion(committed); err != nil {
			return err
		}
	} else if version != "" {
		cfg["version"] = version
	}
	cfg["updates"] = updates
	data, err = json.Marshal(cfg)
	if err != nil {
		return err
	}
	// Never reuse executable files from the resource tree. The server belongs
	// in the signed archive and delta as well as the first-install bundle.
	if includeServer {
		if err := stageServer(stage); err != nil {
			return err
		}
	}
	if probe != nil {
		if err = os.WriteFile(filepath.Join(stage, "internal", "app", "upgradeprobe.go"), probe, 0600); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(stage, "mygo.json"), data, 0600); err != nil {
		return err
	}
	dest, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dest, 0700); err != nil {
		return err
	}
	cmd := exec.Command("go", "tool", "mygo", "build", "-platform", "windows/amd64", "-skip-build-command", "-o", dest)
	cmd.Dir = stage
	cmd.Env = append(buildEnvironment(os.Environ()), "MYGO_UPDATER_PRIVATE_KEY="+strings.TrimSpace(key))
	if probe != nil {
		// TestUpgrade serves its own archive history over an ephemeral loopback endpoint.
		cmd.Env = append(cmd.Env, "MYGO_UPDATER_DELTA_FEEDS="+os.Getenv("MYGO_UPDATER_DELTA_FEEDS"))
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err = cmd.Run(); err != nil {
		return err
	}
	_, err = os.Stat(filepath.Join(dest, "windows-amd64", "update-windows-amd64.json"))
	return err
}
