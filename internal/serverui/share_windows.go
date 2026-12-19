package serverui

import (
	"errors"
	"fmt"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const sourceSuffix = ".cloudysource"

func sharedFiles(dir string) []string {
	entries, _ := os.ReadDir(filepath.Join(dir, "packages"))
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), sourceSuffix) {
			names = append(names, entry.Name())
		}
	}
	return names
}

// Publish exactly the verified bytes after confirmation. Never overwrite an existing source.
func publish(dir, path string, confirm func(sourcepack.Preview) bool) (bool, error) {
	f, e := os.Open(path)
	if e != nil {
		return false, e
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, sourcepack.MaxSize+1))
	if e != nil || len(raw) > sourcepack.MaxSize {
		return false, errors.New("音源包过大或读取失败")
	}
	p, e := sourcepack.Parse(raw)
	if e != nil {
		return false, errors.New("音源包格式或签名验证未通过")
	}
	if !confirm(p) {
		return false, nil
	}
	root := filepath.Join(dir, "packages")
	if e = os.MkdirAll(root, 0700); e != nil {
		return false, e
	}
	tmp := filepath.Join(root, "."+cloud.ID())
	if e = os.WriteFile(tmp, raw, 0600); e != nil {
		return false, e
	}
	defer os.Remove(tmp)
	if e = os.Link(tmp, filepath.Join(root, p.ID+sourceSuffix)); e != nil {
		if errors.Is(e, os.ErrExist) {
			return false, errors.New("已有同名音源包，请先停止旧包的共享")
		}
		return false, e
	}
	return true, nil
}

func (w *window) share(c *ui.Context) {
	heading(c, "共享音源目录")
	hint(c, "已授权设备可以获取签名验证通过且文件名与包标识一致的音源。停止共享会保留文件副本。")
	line(c, func() {
		if w.pressed(c, "publish", "选择音源包", true) {
			w.perform(func() (func(), error) {
				paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.win, Title: "共享音源", Filters: []mygo.FileFilter{{Name: "签名音源包", Extensions: []string{"cloudysource"}}}})
				if e != nil || len(paths) == 0 {
					return nil, e
				}
				ok, e := publish(w.dir, paths[0], func(p sourcepack.Preview) bool {
					answer, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: w.win, Type: mygo.MessageQuestion, Title: "共享音源", Message: "允许所有用户下载此音源包？", Detail: fmt.Sprintf("%s  ·  %s\n签名指纹 %s\n请先确认发布者可信，且包中不含私人配置或凭据。", p.ID, p.Version, p.Fingerprint), Buttons: []string{"取消", "共享"}, DefaultButton: 0, CancelButton: 0})
					return e == nil && answer.Button == 1
				})
				if !ok {
					return nil, e
				}
				return func() { w.notice = "音源已共享" }, nil
			})
		}
		w.folder(c, "packages", "管理共享文件")
	})
	if len(w.files) == 0 {
		hint(c, "暂无音源包")
	}
	for _, name := range w.files {
		ui.Row(c.Key(name)).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, name).Grow(1).MinWidth(0).SingleLine().Tooltip(name)
			if w.confirmed(c, "stop"+name, "停止共享") {
				w.do("已停止共享，文件副本保留在原目录", func() error {
					path := filepath.Join(w.dir, "packages", name)
					return os.Rename(path, path+"."+cloud.ID()+".disabled")
				})
			}
		})
	}
}
