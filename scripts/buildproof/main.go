// Command buildproof verifies the provenance of a staged Windows candidate.
package main

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/buildproof"
)

const module = "github.com/Markio520/Cloudy-Music"

type artifact struct {
	Path, SHA256, Package, Version string
	Settings                       map[string]string
	Dependencies                   []*debug.Module
}
type evidence struct {
	SourceMode                         string   `json:"source_mode,omitempty"`
	BaseCommit                         string   `json:"base_commit,omitempty"`
	ChangedFiles                       []string `json:"changed_files,omitempty"`
	Revision, GoVersion, ArchiveSHA256 string
	Files                              []artifact
	Notices                            map[string]string
}

func verify(b *debug.BuildInfo, pkg, rev, toolchain, sums, credits string) (map[string]string, error) {
	return verifyWithOptions(b, pkg, rev, toolchain, sums, credits, false)
}

func verifyWithOptions(b *debug.BuildInfo, pkg, rev, toolchain, sums, credits string, allowWorkingTree bool) (map[string]string, error) {
	if b.Path != module+pkg || b.Main.Path != module || b.Main.Replace != nil || b.GoVersion != toolchain || rev == "" {
		return nil, fmt.Errorf("unexpected build identity for %s", pkg)
	}
	want := map[string]string{"GOOS": "windows", "GOARCH": "amd64", "GOAMD64": "v1", "CGO_ENABLED": "0", "-trimpath": "true", "vcs": "git", "vcs.revision": rev, "vcs.modified": "false", "-buildmode": "exe", "-tags": "mygo_noinspector"}
	if pkg != "" {
		want["GOFIPS140"] = "v1.0.0-c2097c7c"
		want["-tags"] = "fips140v1.0"
	}
	got := map[string]string{}
	for _, kv := range b.Settings {
		if _, ok := want[kv.Key]; ok {
			got[kv.Key] = kv.Value
		}
	}
	for k, v := range want {
		if k == "vcs.modified" && allowWorkingTree {
			if got[k] != "true" && got[k] != "false" {
				return nil, fmt.Errorf("%s: unexpected %s", pkg, k)
			}
			continue
		}
		if got[k] != v {
			return nil, fmt.Errorf("%s: unexpected %s", pkg, k)
		}
	}
	// The control utility links only the standard library and this module.
	if len(b.Deps) == 0 && pkg != "/cmd/cloudyd-ctl" {
		return nil, fmt.Errorf("no dependencies in %s", pkg)
	}
	for _, dep := range b.Deps {
		actual := dep
		if dep.Replace != nil {
			actual = dep.Replace
		}
		id := actual.Path + " " + actual.Version
		if actual.Version == "" || !strings.HasPrefix(actual.Sum, "h1:") || !strings.Contains(sums, "\n"+id+" "+actual.Sum+"\n") {
			return nil, fmt.Errorf("unverified dependency for %s", dep.Path)
		}
		if !strings.Contains(credits, id+"\n") && !strings.Contains(credits, id+" ") {
			return nil, fmt.Errorf("missing attribution for %s", id)
		}
	}
	return got, nil
}

func read(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return data
}

func digest(path string) string {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		log.Fatal(err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func main() {
	archive := flag.String("archive", "", "git archive ZIP for source verification")
	target := flag.String("server-license", "", "write combined server license")
	root := flag.String("candidate", "", "directory with packaged Windows binaries")
	rev := flag.String("revision", "", "expected Git revision")
	allowWorkingTree := flag.Bool("allow-working-tree", false, "allow working-tree snapshot build metadata (vcs.modified=true)")
	changedFilesPath := flag.String("changed-files", "", "optional file listing working-tree changed files (one per line)")
	verifyCandidate := flag.String("verify-candidate", "", "verify staged Windows candidate directory, ZIPs and NSIS installer payload")
	sevenZip := flag.String("sevenzip", "", "optional path to 7z.exe for installer extraction")
	packSnapshotDir := flag.String("pack-snapshot", "", "pack a staged working-tree snapshot directory into -archive with -revision comment")
	flag.Parse()

	if *packSnapshotDir != "" {
		if *archive == "" || *rev == "" {
			log.Fatal("archive and revision required for -pack-snapshot")
		}
		if err := packSnapshot(*packSnapshotDir, *archive, *rev); err != nil {
			log.Fatal(err)
		}
		return
	}

	if *verifyCandidate != "" {
		if err := verifyCandidatePayload(*verifyCandidate, payloadVerifyOptions{SevenZip: *sevenZip}); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Verified candidate payload and NSIS installer: %s\n", *verifyCandidate)
		return
	}

	if *archive == "" || *rev == "" {
		log.Fatal("archive and revision required")
	}
	if err := verifySource(*archive, *rev, os.DirFS("."), *target == ""); err != nil {
		log.Fatal(err)
	}
	license, err := buildproof.ServerLicense(".")
	if err != nil {
		log.Fatal(err)
	}
	if *target != "" {
		if err = os.WriteFile(*target, license, 0644); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *root == "" || *rev == "" {
		log.Fatal("candidate and revision required")
	}
	sourceMode := "git-archive"
	var changedFiles []string
	if *allowWorkingTree {
		sourceMode = "working-tree-snapshot"
		if *changedFilesPath != "" {
			raw := strings.ReplaceAll(string(read(*changedFilesPath)), "\r\n", "\n")
			for _, line := range strings.Split(raw, "\n") {
				if trimmed := strings.TrimSpace(line); trimmed != "" {
					changedFiles = append(changedFiles, trimmed)
				}
			}
		}
	}
	proof := evidence{
		SourceMode:    sourceMode,
		BaseCommit:    *rev,
		ChangedFiles:  changedFiles,
		ArchiveSHA256: digest(*archive),
		Revision:      *rev,
		GoVersion:     "go" + strings.TrimSpace(string(read(".go-version"))),
		Notices:       map[string]string{},
	}
	sums := "\n" + strings.ReplaceAll(string(read("go.sum")), "\r\n", "\n") + "\n"
	var credits string
	for _, name := range []string{"licenses/LICENSE", "licenses/credits.md", "licenses/lx-runtime.txt", "licenses/beat.txt", "licenses/flacframe.txt", "fonts/OFL.txt", "Server/LICENSE"} {
		rel := "Player/" + name
		path := filepath.Join(*root, rel)
		data := read(path)
		expected := license
		if name != "Server/LICENSE" {
			expected = read("resources/" + name)
			credits += string(data) + "\n"
		}
		if !bytes.Equal(data, expected) {
			log.Fatalf("notice mismatch: %s", rel)
		}
		proof.Notices[rel] = digest(path)
	}
	for _, item := range []struct{ name, pkg string }{
		{"Cloudy Music.exe", ""}, {"Server/Cloudy Server.exe", "/cmd/cloudy-server"}, {"Server/cloudyd.exe", "/cmd/cloudyd"}, {"Server/cloudyd-ctl.exe", "/cmd/cloudyd-ctl"},
	} {
		rel := "Player/" + item.name
		path := filepath.Join(*root, rel)
		info, err := buildinfo.ReadFile(path)
		if err != nil {
			log.Fatal(err)
		}
		notices := credits
		if item.pkg != "" {
			notices = string(license)
		}
		settings, err := verifyWithOptions(info, item.pkg, *rev, proof.GoVersion, sums, strings.ReplaceAll(notices, "\r\n", "\n"), *allowWorkingTree)
		if err != nil {
			log.Fatal(err)
		}
		proof.Files = append(proof.Files, artifact{rel, digest(path), info.Path, info.Main.Version, settings, info.Deps})
	}
	out, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(*root, "Evidence", "build-info.json"), append(out, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}
