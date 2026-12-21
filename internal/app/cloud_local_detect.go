package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type localCloudServer struct {
	online      bool
	checking    bool
	checkedAt   time.Time
	dir         string
	status      cloud.LocalStatus
	adminUserID string
}

func defaultCloudServerDir() (string, bool) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", false
	}
	root := filepath.Join(base, "Cloudy Server")
	file := filepath.Join(root, "location.json")
	if raw, err := os.ReadFile(file); err == nil {
		var custom string
		if json.Unmarshal(raw, &custom) == nil && filepath.IsAbs(custom) && (runtime.GOOS != "windows" || len(filepath.VolumeName(custom)) == 2) {
			return filepath.Clean(custom), true
		}
		return "", false
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	return filepath.Join(root, "data"), true
}

func probeLocalCloudServer() localCloudServer {
	dir, ok := defaultCloudServerDir()
	if !ok {
		return localCloudServer{checkedAt: time.Now()}
	}
	status, online, err := cloud.CallLocalStatus(dir)
	if !online || err != nil {
		return localCloudServer{checkedAt: time.Now()}
	}
	var adminID string
	if users, ok, err := cloud.LocalUsers(dir); ok && err == nil {
		for _, u := range users {
			if u.Admin && !u.Disabled {
				adminID = u.ID
				break
			}
		}
		if adminID == "" && len(users) > 0 && !users[0].Disabled {
			adminID = users[0].ID
		}
	}
	return localCloudServer{
		online:      true,
		checkedAt:   time.Now(),
		dir:         dir,
		status:      status,
		adminUserID: adminID,
	}
}

const localCloudFlag = "--preview-local-cloud"

// The companion passes no URL or token. Discover the local service again
// and go through the same read-only preview as the in-player button.
func (a *app) openLocalCloud() {
	s := &a.privateCloud
	a.openSettingsAt(settingsHome)
	if s.busy || s.device.Token != "" {
		return
	}
	s.localServer.checkedAt = time.Time{}
	s.requestLocalPreview = true
	a.ensureLocalServerChecked()
}

func (a *app) ensureLocalServerChecked() {
	s := &a.privateCloud
	if s.localServer.checking || s.device.Token != "" {
		return
	}
	if !s.localServer.checkedAt.IsZero() && time.Since(s.localServer.checkedAt) < 5*time.Second {
		return
	}
	s.localServer.checking = true
	go func() {
		found := probeLocalCloudServer()
		a.cloudPost(func() {
			s.localServer = found
			if !s.requestLocalPreview {
				return
			}
			s.requestLocalPreview = false
			if !a.settingsView.open || a.settingsView.tab != settingsHome || s.busy || s.device.Token != "" {
				return
			}
			dir, err := a.cloudDataDir()
			if err != nil || !found.online {
				a.say("cloud", "未发现本机服务，请在服务端确认启动状态")
				return
			}
			a.connectLocalCloudServer(dir)
		})
	}()
}

// connectLocalCloudServer requests a 5-minute one-time pairing credential from
// the running local Cloudy Server and routes it through the standard preview
// confirmation flow. It never silently overwrites or merges the local library.
func (a *app) connectLocalCloudServer(dir string) {
	s := &a.privateCloud
	if s.busy || s.device.Token != "" {
		return
	}
	srvDir := s.localServer.dir
	userID := s.localServer.adminUserID
	if srvDir == "" {
		return
	}
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		var p cloud.Pairing
		var ok bool
		var err error
		if userID != "" {
			p, ok, err = cloud.LocalInviteUser(srvDir, userID)
		} else {
			users, uok, uerr := cloud.LocalUsers(srvDir)
			if !uok || uerr != nil || len(users) == 0 {
				return errors.New("无法读取本机 Cloudy Server 用户列表")
			}
			target := users[0].ID
			for _, u := range users {
				if u.Admin && !u.Disabled {
					target = u.ID
					break
				}
			}
			p, ok, err = cloud.LocalInviteUser(srvDir, target)
		}
		if !ok || err != nil {
			if err != nil {
				return err
			}
			return errors.New("本机 Cloudy Server 未响应，请确认服务正在运行")
		}
		n.invite = ""
		n.code = nil
		return n.pair(ctx, dir, p.Link)
	})
}
