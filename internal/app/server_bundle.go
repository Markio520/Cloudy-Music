package app

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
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
	cmd := exec.Command(filepath.Join(dir, serverProgram))
	cmd.Dir = dir
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Never walk the installation directory. Even a portable copy can be next to
// personal databases, logs, credentials and administrator-created files.
func exportServer(dir, dest string) (err error) {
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
	var sums strings.Builder
	for _, name := range []string{serverProgram, "cloudyd.exe", "cloudyd-ctl.exe", "README.txt", "LICENSE"} {
		path := filepath.Join(dir, name)
		info, e := os.Lstat(path)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.New("服务端文件异常")
		}
		w, e := z.Create(name)
		if e != nil {
			return e
		}
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		h := sha256.New()
		n, e := io.Copy(io.MultiWriter(w, h), f)
		f.Close()
		if e != nil {
			return e
		}
		if n != info.Size() {
			return io.ErrUnexpectedEOF
		}
		fmt.Fprintf(&sums, "%x  %s\n", h.Sum(nil), name)
	}
	w, err := z.Create("SHA256SUMS.txt")
	if err != nil {
		return err
	}
	if _, err = io.WriteString(w, sums.String()); err != nil {
		return err
	}
	return z.Close()
}

func (a *app) serverSettings(k *settingsKit) {
	if runtime.GOOS != "windows" {
		return
	}
	s := &a.privateCloud
	k.group("独立私人云", func() {
		k.row("在此电脑上创建或管理", "关闭播放器后服务仍可运行。下方旧版内置服务使用独立数据库", func() {
			if k.button("server-open", "打开 Cloudy Server", nil, s.server != nil || s.busy || a.update.downloading, false).Clicked() {
				if launchServer() != nil {
					a.say("cloud", "无法启动，请检查安装目录中的 Server 文件夹")
				}
			}
		})
		k.row("部署到其他电脑", "导出 Windows 服务端和部署说明，不含个人数据。解压后打开 Cloudy Server", func() {
			if k.button("server-export", "导出独立服务端", nil, a.exportingServer, false).Clicked() {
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
