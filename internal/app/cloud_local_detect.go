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
	online    bool
	checking  bool
	checkedAt time.Time
	dir       string
}

func defaultCloudServerDir() (string, bool) {
	// An isolated player's companion must never see the user's location
	// override, control socket or service, even on the same Windows account.
	if profile := os.Getenv("CLOUDY_MCP_PROFILE"); profile != "" {
		if !filepath.IsAbs(profile) {
			return "", false
		}
		return filepath.Join(profile, "Cloudy Server", "data"), true
	}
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
	_, online, err := cloud.CallLocalStatus(dir)
	if !online || err != nil {
		return localCloudServer{checkedAt: time.Now()}
	}
	return localCloudServer{
		online:    true,
		checkedAt: time.Now(),
		dir:       dir,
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
	if s.localServer.checking || s.device.Token != "" || a.win == nil && !s.requestLocalPreview {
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
	if srvDir == "" {
		return
	}
	a.cloudJob(func(ctx context.Context, n *privateCloudState) error {
		// Query membership only after an explicit connection request.
		users, ok, err := cloud.LocalUsers(srvDir)
		if !ok || err != nil {
			return errors.New("无法读取本机 Cloudy Server 用户列表")
		}
		target := localAdminID(users)
		if target == "" {
			return errors.New("未找到可用的管理员账号，请使用成员邀请连接")
		}
		p, ok, err := cloud.LocalInviteUser(srvDir, target)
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

func localAdminID(users []cloud.User) string {
	for _, u := range users {
		if u.Admin && !u.Disabled && u.ID != "" {
			return u.ID
		}
	}
	return ""
}
