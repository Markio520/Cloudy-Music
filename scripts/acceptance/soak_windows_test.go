package acceptance

import (
	"fmt"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"os"
	"strings"
	"testing"
	"time"
)

// Use the exported daemon, fresh synthetic identities, and an OS-assigned
// loopback port. Longer runs can reuse the same checks with a larger duration.
func TestWindowsUserSoak(t *testing.T) {
	duration, err := time.ParseDuration(os.Getenv("CLOUDY_SOAK_DURATION"))
	if err != nil || duration <= 0 {
		t.Skip("set CLOUDY_SOAK_DURATION")
	}
	exe := os.Getenv("CLOUDYD_EXE")
	if exe == "" {
		t.Fatal("set CLOUDYD_EXE")
	}
	dir := t.TempDir()
	cmd, link := startCloudyd(t, exe, dir, freePort(t))
	defer stopCloudyd(cmd)
	base, _, _ := strings.Cut(link, "#")
	user, ok, err := cloud.LocalCreateUser(dir, "测试用户")
	if err != nil || !ok {
		t.Fatal("create", err)
	}
	var devices [2][2]cloud.Device
	for i, id := range []string{"admin", user.ID} {
		for j := range 2 {
			p, ok, err := cloud.LocalInviteUser(dir, id)
			if err != nil || !ok {
				t.Fatal("invite", err)
			}
			d, err := cloud.PairNamed(t.Context(), base+"#"+p.Code, fmt.Sprintf("隔离设备%d", j))
			if err != nil {
				t.Fatal(err)
			}
			devices[i][j] = d
		}
	}
	start := time.Now()
	var rounds, backups int
	for time.Since(start) < duration {
		op := cloud.ID()
		for i, pair := range devices {
			name := fmt.Sprintf("空间%d", i)
			d, other := pair[rounds%2], pair[1-rounds%2]
			change := cloud.Change{ID: op, List: op, Kind: "create", Name: name}
			if _, err := d.Exchange(t.Context(), cloud.Batch{After: int64(rounds), Changes: []cloud.Change{change}}); err != nil {
				t.Fatal(err)
			}
			result, err := other.Exchange(t.Context(), cloud.Batch{After: int64(rounds)})
			if err != nil || len(result.Changes) != 1 || result.Changes[0].Name != name || result.Changes[0].ID != op {
				t.Fatal("isolation or convergence", err)
			}
			if rounds%20 == 0 {
				profile, err := d.LoadProfile(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				profile.Preferences = &cloud.Preferences{Motion: []string{"lite", "off"}[i]}
				saved, err := d.SaveProfile(t.Context(), profile)
				if err != nil {
					t.Fatal(err)
				}
				read, err := other.LoadProfile(t.Context())
				if err != nil || read.Version != saved.Version || read.Preferences == nil || *read.Preferences != *profile.Preferences {
					t.Fatal("profile", err)
				}
			}
		}
		rounds++
		if rounds%40 == 0 {
			path, ok, err := cloud.CallLocalBackup(dir, 3)
			if err != nil || !ok {
				t.Fatal("backup", err)
			}
			info, err := cloud.VerifyBackup(path)
			if err != nil || info.Devices != 4 || info.Changes != rounds*2 {
				t.Fatal("integrity", err)
			}
			backups++
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Logf("duration=%v two users four devices rounds=%d sync_requests=%d verified_backups=%d", time.Since(start), rounds, 4*rounds, backups)
}
