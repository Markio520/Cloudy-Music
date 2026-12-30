package serverui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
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
	return publishBytes(dir, raw, confirm)
}
func publishBytes(dir string, raw []byte, confirm func(sourcepack.Preview) bool) (bool, error) {
	p, e := sourcepack.Parse(raw)
	if e != nil {
		return false, fmt.Errorf("音源包验证未通过：%w", e)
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

// shareActions sit beside the page title.
func (w *window) shareActions(k *kit) {
	if k.action("publish", "导入音源包", nil, w.busy, false).Clicked() {
		w.importPack()
	}
	if k.primaryAction("new-pack", "新建音源包", iconPlus, w.busy).Clicked() {
		w.packDraft = &packDraft{}
	}
}

func (w *window) importPack() {
	w.perform(func() (func(), error) {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.win, Title: "共享音源", Filters: []mygo.FileFilter{{Name: "签名音源包", Extensions: []string{"cloudysource"}}}})
		if e != nil || len(paths) == 0 {
			return nil, e
		}
		ok, e := publish(w.dir, paths[0], func(p sourcepack.Preview) bool {
			answer, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: w.win, Type: mygo.MessageQuestion, Title: "共享音源", Message: "允许全部成员下载此音源包？", Detail: fmt.Sprintf("%s  ·  %s\n签名指纹 %s\n请先确认发布者可信，且包中不含私人配置或凭据。", p.ID, p.Version, p.Fingerprint), Buttons: []string{"取消", "共享"}, DefaultButton: 0, CancelButton: 0})
			return e == nil && answer.Button == 1
		})
		if !ok {
			return nil, e
		}
		invalidateDiskUsageCache(w.dir)
		return func() { w.setNotice("音源已共享") }, nil
	})
}

func (w *window) share(k *kit) {
	if w.packDraft != nil {
		w.newPackView(k)
		return
	}
	ui.Box(k.ctx()).Height(14)
	k.card(func() {
		if len(w.files) == 0 {
			k.detailRow("暂未共享音源包", "可新建或导入签名音源包（.cloudysource）共享给全部成员。", nil)
		}
		for _, name := range w.files {
			pkgName := name
			k.row(pkgName, "停止共享会保留文件副本", func() {
				if k.action("export-"+pkgName, "导出…", nil, w.busy, false).Clicked() {
					w.exportPack(pkgName)
				}
				k.confirm("stop"+pkgName, "停止共享", w.busy, func() {
					w.do("已停止共享，文件副本保留在原目录", func() error {
						path := filepath.Join(w.dir, "packages", pkgName)
						if err := os.Rename(path, path+"."+cloud.ID()+".disabled"); err != nil {
							return err
						}
						invalidateDiskUsageCache(w.dir)
						return nil
					})
				})
			})
		}
		if k.linkRow("foldershared", "管理共享文件", "", "在资源管理器中查看", false, w.busy).Clicked() {
			w.openFolder("packages")
		}
	})
}
