package acceptance

import (
	"fmt"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"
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
	interval, backupEvery := 250*time.Millisecond, 40
	if duration >= time.Hour {
		// Bound cumulative disk writes during unattended runs.
		interval, backupEvery = time.Second, 900
	}
	dir := t.TempDir()
	cmd, link := startCloudyd(t, exe, dir, freePort(t))
	defer stopCloudyd(cmd)
	guardSoak(t, uint32(cmd.Process.Pid))
	t.Logf("started=%s daemon_pid=%d duration=%v interval=%v backup_every=%d", time.Now().UTC().Format(time.RFC3339), cmd.Process.Pid, duration, interval, backupEvery)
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
	nextReport := start.Add(time.Minute)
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
		if rounds%backupEvery == 0 {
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
		if time.Now().After(nextReport) {
			t.Logf("elapsed=%v rounds=%d sync_requests=%d verified_backups=%d", time.Since(start).Round(time.Second), rounds, 4*rounds, backups)
			nextReport = time.Now().Add(time.Minute)
		}
		time.Sleep(interval)
	}
	t.Logf("duration=%v two users four devices rounds=%d sync_requests=%d verified_backups=%d", time.Since(start), rounds, 4*rounds, backups)
}

// Real packaged clients, separate DPAPI credentials and SQLite stores.
// Simulate an abrupt stop, edit offline, reconnect, then check both second
// devices. No shared external endpoint or live account is used.
func TestPackagedFourProfiles(t *testing.T) {
	exe, player := os.Getenv("CLOUDYD_EXE"), os.Getenv("CLOUDY_MUSIC_TEST_EXE")
	if exe == "" || player == "" {
		t.Skip("requires isolated packaged Windows binaries")
	}
	dir, addr := t.TempDir(), freePort(t)
	cmd := startCloudydWait(t, exe, dir, addr)
	defer func() {
		if cmd != nil {
			stopCloudyd(cmd)
		}
	}()
	user, ok, err := cloud.LocalCreateUser(dir, "独立空间")
	if err != nil || !ok {
		t.Fatal("create", err)
	}
	names := []string{"隔离歌单甲", "隔离歌单乙"}
	owners := []string{"admin", user.ID}
	for round := range 2 {
		for i, owner := range owners {
			p, ok, err := cloud.LocalInviteUser(dir, owner)
			if err != nil || !ok {
				t.Fatal("invite", err)
			}
			link := p.Link
			if round == 1 {
				base, _, _ := strings.Cut(link, "#")
				link = base + "#" + p.Code
			}
			a := bootPackagedApp(t, player, t.TempDir())
			paired := a.call("cloud_pair", map[string]any{"args": map[string]any{"invite": link}})
			if !stateTrue(paired.Extra, "pending_bind") {
				t.Fatal("missing bind preview")
			}
			a.call("cloud_sync", nil)
			state := a.cloudState("first sync", 30*time.Second, func(v map[string]any) bool {
				return !stateTrue(v, "busy") && !stateTrue(v, "pending_bind") && v["last_success"] != ""
			})
			if !stateTrue(state, "auto_sync") {
				t.Fatal("missing automatic sync")
			}
			lists := extraStrings(state, "playlists")
			if slices.Contains(lists, names[1-i]) {
				t.Fatal("cross-user playlist")
			}
			if round == 0 {
				stopCloudyd(cmd)
				cmd = nil
				path := filepath.Join(t.TempDir(), names[i]+".csv")
				if err = os.WriteFile(path, []byte(importCSV), 0600); err != nil {
					t.Fatal(err)
				}
				a.call("playlist_import_file", map[string]any{"args": map[string]any{"path": path, "auto_match": false}})
				a.cloudState("offline import", 20*time.Second, func(v map[string]any) bool { return slices.Contains(extraStrings(v, "playlists"), names[i]) })
				cmd = startCloudydWait(t, exe, dir, addr)
				a.cloudState("automatic reconnect", 75*time.Second, func(v map[string]any) bool {
					return !stateTrue(v, "busy") && v["last_success"] != state["last_success"] && v["pending_ops"] == float64(0)
				})
			} else if !slices.Contains(lists, names[i]) {
				t.Fatal("missing playlist")
			}
			a.quit()
			if _, ok, err := cloud.CallLocalStatus(dir); err != nil || !ok {
				t.Fatal("server did not survive player", err)
			}
			t.Logf("user %d device %d isolated, server alive after player exit", i+1, round+1)
		}
	}
}

// A test timeout or host termination cannot leave an unattended daemon behind.
func guardSoak(t *testing.T, pid uint32) {
	t.Helper()
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { windows.CloseHandle(job) })
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); e != nil {
		t.Fatal(e)
	}
	proc, e := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if e != nil {
		t.Fatal(e)
	}
	defer windows.CloseHandle(proc)
	if e = windows.AssignProcessToJobObject(job, proc); e != nil {
		t.Fatal(e)
	}
}
