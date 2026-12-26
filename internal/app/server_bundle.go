package app

import (
	"archive/zip"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/serverbundle"
)

const serverProgram = "Cloudy Server.exe"

func serverDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "Server"), nil
}

func launchServer() error {
	dir, err := serverDir()
	if err != nil {
		return err
	}
	return launchBundledServer(dir)
}

func launchBundledServer(dir string) error {
	return serverbundle.WithVerified(dir, func() error {
		cmd := exec.Command(filepath.Join(dir, serverProgram))
		if isolatedProfile {
			data, ok := defaultCloudServerDir()
			if !ok || os.Getenv("CLOUDY_MCP_PROFILE") == "" {
				return errors.New("隔离测试缺少服务端数据目录")
			}
			cmd.Args = append(cmd.Args, "-dir", data)
		}
		cmd.Env = childEnvironment()
		cmd.Dir = dir
		if e := cmd.Start(); e != nil {
			return e
		}
		return cmd.Process.Release()
	})
}

// Never walk the installation directory. Even a portable copy can be next to
// personal databases, logs, credentials and administrator-created files.
func exportServer(dir, dest string) error {
	return serverbundle.WithVerified(dir, func() error { return archiveServer(dir, dest) })
}

func archiveServer(dir, dest string) (err error) {
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(dest)
		}
	}()
	z := zip.NewWriter(out)
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	for _, name := range serverbundle.FileNames() {
		f, e := root.Open(name)
		if e != nil {
			return e
		}
		w, e := z.Create(name)
		if e == nil {
			_, e = io.Copy(w, f)
		}
		if e = errors.Join(e, f.Close()); e != nil {
			return e
		}
	}
	return z.Close()
}

func (a *app) serverSettings(k *settingsKit) {
	if runtime.GOOS != "windows" {
		return
	}
	s := &a.privateCloud
	k.cloudSection("server", "自建与部署服务端", &s.serverOpen, func() {
		k.rowOf(settingRow{
			label:    "本机管理",
			desc:     "关闭播放器后服务仍可运行",
			keywords: "打开 Cloudy Server 服务端管理 自建服务端",
		}, func() {
			if k.button("server-open", "打开 Cloudy Server", nil, s.server != nil || s.busy || a.update.downloading || a.exportingServer, false).Clicked() {
				a.openServerManager()
			}
		})
		k.rowOf(settingRow{
			label:    "部署到其他电脑",
			desc:     "导出 Windows 服务端和部署说明，不含个人数据。解压后打开 Cloudy Server",
			keywords: "导出独立服务端 离线部署 自建服务端",
		}, func() {
			if k.button("server-export", "导出独立服务端", nil, a.exportingServer || a.update.downloading, false).Clicked() {
				a.exportingServer = true
				win := a.win
				go func() {
					path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: "导出独立服务端", DefaultPath: "Cloudy-Server-Windows.zip", Filters: []mygo.FileFilter{{Name: "ZIP", Extensions: []string{"zip"}}}, CreateDirectories: true})
					if err == nil && path != "" {
						if filepath.Ext(path) == "" {
							path += ".zip"
						}
						var dir string
						dir, err = serverDir()
						if err == nil {
							err = exportServer(dir, path)
						}
					}
					a.cloudPost(func() {
						a.exportingServer = false
						switch {
						case errors.Is(err, serverbundle.ErrIntegrity):
							a.say("cloud", serverbundle.ErrIntegrity.Error())
						case errors.Is(err, os.ErrExist):
							a.say("cloud", "文件已存在，请换一个名称")
						case err != nil:
							a.say("cloud", "导出失败，请检查安装文件和目录写入权限")
						case path != "":
							a.say("cloud", "已导出独立服务端与部署说明")
						}
					})
				}()
			}
		})
	})
}

func shortInvitation(base, code string) (string, error) {
	base, err := validateCloudPublicBase(base)
	u, e := url.Parse(base)
	code = strings.TrimSpace(code)
	if err != nil || e != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || strings.ContainsAny(base, "?#") {
		return "", errors.New("请填写可信的 HTTPS 服务器根地址")
	}
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return "", errors.New("请输入六位数字配对码")
	}
	return base + "#" + code, nil
}

func (a *app) openServerManager() {
	if a.exportingServer || a.update.downloading || a.privateCloud.busy || a.privateCloud.server != nil {
		return
	}
	a.exportingServer = true
	go func() {
		err := launchServer()
		a.cloudPost(func() {
			a.exportingServer = false
			if errors.Is(err, serverbundle.ErrIntegrity) {
				a.say("cloud", serverbundle.ErrIntegrity.Error())
			} else if err != nil {
				a.say("cloud", "无法启动 Cloudy Server，请检查执行权限")
			}
		})
	}()
}
