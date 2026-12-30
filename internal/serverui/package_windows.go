package serverui

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
	"github.com/Markio520/Cloudy-Music/internal/winsecret"
	"github.com/egoist/mygo"
)

type packDraft struct {
	name, endpoint, search, mapping string
	kind                            int
}

// The publisher belongs to this Windows user. Never place its key in the
// library, in a shared package, or in the portable server directory.
func publisherKey(root string) (ed25519.PrivateKey, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(root, "publisher.protected")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		var key ed25519.PrivateKey
		_, key, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		data, err = winsecret.Protect(key.Seed())
		if err != nil {
			return nil, err
		}
		tmp, err := os.CreateTemp(root, ".publisher-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(data)
		if err = errors.Join(err, tmp.Close()); err != nil {
			return nil, err
		}
		if err = os.Link(tmp.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	seed, err := winsecret.Unprotect(data)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("无法读取此 Windows 账号的音源签名密钥")
	}
	defer clear(seed)
	return ed25519.NewKeyFromSeed(seed), nil
}

func (d packDraft) signed(root string) ([]byte, error) {
	spec := customsource.SourceConfig{Name: strings.TrimSpace(d.name), Type: "http", Endpoint: strings.TrimSpace(d.endpoint), SearchEndpoint: strings.TrimSpace(d.search)}
	u, err := url.Parse(spec.Endpoint)
	if spec.Name == "" || err != nil || u.Host == "" || u.User != nil {
		return nil, errors.New("请填写名称和不含账号信息的接口地址")
	}
	if d.kind == 1 {
		spec.Type = "mapped"
		var m customsource.Mapping
		if json.Unmarshal([]byte(d.mapping), &m) != nil {
			return nil, errors.New("请填写包含 search 和 resolve 的映射 JSON")
		}
		spec.Mapping = &m
	}
	manifest := sourcepack.Manifest{Format: 1, ID: "library-" + cloud.ID()[:16], Version: "1.0.0", MinClient: sourcepack.ClientVersion, Origin: u.Scheme + "://" + u.Host, Permissions: []string{"network"}, Source: spec}
	b, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	key, err := publisherKey(root)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	raw, err := sourcepack.Sign(b, key)
	if err != nil {
		return nil, err
	}
	if _, err := sourcepack.Parse(raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// newPackView is the form for a new source pack, on a page of its own.
func (w *window) newPackView(k *kit) {
	d := w.packDraft
	c := k.ctx()
	ui.Box(c).Height(14)
	k.card(func() {
		k.row("音源名称", "显示在成员的音源列表中", func() { k.input("pack-name", "音源名称", "例如，家庭音乐库", &d.name, 210, false) })
		k.row("音源类型", "账号凭据不随包分发", func() { k.pick("pack-type", "音源类型", &d.kind, w.busy, "HTTP 接口", "映射接口") })
		k.row("接口地址", "填写实际播放解析接口", func() { k.input("pack-endpoint", "接口地址", "https://…/resolve", &d.endpoint, 230, false) })
		k.row("搜索地址", "可选，与接口地址同源", func() { k.input("pack-search", "搜索地址", "可选，https://…/search", &d.search, 230, false) })
		if d.kind == 1 {
			k.row("字段映射", "JSON 字段映射规则，请勿包含账号凭据", func() {
				c := k.ctx()
				ui.TextArea(c.Key("pack-map"), &d.mapping).Label("字段映射").Placeholder("映射 JSON").Font("Cascadia Mono, Consolas, monospace").FontSize(13).Width(min(420, max(160, w.contentWidth(c)-280))).Height(142).Disabled(w.busy)
			})
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(12, 4, 0, 4).Children(func() {
		ui.Text(c, "保存后共享给全部成员。仅填写无凭据的公开接口；私人曲库请在播放器中单独连接。").FontSize(12.5).TextColor(k.p.muted).LineHeight(1.45).Grow(1).Shrink(1).MinWidth(0)
		if k.action("cancel-pack", "取消", nil, w.busy, false).Clicked() {
			w.packDraft = nil
			return
		}
		if k.primaryAction("create-pack", "保存并共享", nil, w.busy).Clicked() {
			copyDraft := *d
			w.perform(func() (func(), error) {
				base, err := os.UserConfigDir()
				if err != nil {
					return nil, err
				}
				raw, err := copyDraft.signed(filepath.Join(base, "Cloudy Server"))
				if err != nil {
					return nil, err
				}
				ok, err := publishBytes(w.dir, raw, func(p sourcepack.Preview) bool {
					answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: w.win, Type: mygo.MessageQuestion, Title: "共享音源", Message: p.Source.Name + " · " + p.Source.Endpoint, Detail: "签名指纹 " + p.Fingerprint + "\n请确认全部成员均可使用此接口，且地址中不包含私人凭据。", Buttons: []string{"取消", "共享"}, DefaultButton: 0, CancelButton: 0})
					return err == nil && answer.Button == 1
				})
				if !ok || err != nil {
					return nil, err
				}
				invalidateDiskUsageCache(w.dir)
				return func() { w.packDraft = nil; w.setNotice("音源已签名并共享，成员可在私人云中查看。") }, nil
			})
		}
	})
}

func (w *window) exportPack(name string) {
	w.perform(func() (func(), error) {
		f, err := os.Open(filepath.Join(w.dir, "packages", name))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, sourcepack.MaxSize+1))
		if err != nil {
			return nil, err
		}
		p, err := sourcepack.Parse(b)
		if err != nil {
			return nil, fmt.Errorf("音源包校验未通过，取消导出：%w", err)
		}
		if p.ID+sourceSuffix != name {
			return nil, errors.New("音源包名称与清单不匹配，取消导出")
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w.win, Title: "导出音源包", DefaultPath: name, Filters: []mygo.FileFilter{{Name: "签名音源包", Extensions: []string{"cloudysource"}}}})
		if err != nil || path == "" {
			return nil, err
		}
		if !strings.EqualFold(filepath.Ext(path), sourceSuffix) {
			path += sourceSuffix
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, fmt.Errorf("请另选未占用的文件名：%w", err)
		}
		_, err = out.Write(b)
		if err = errors.Join(err, out.Close()); err != nil {
			os.Remove(path)
			return nil, err
		}
		return func() { w.setNotice("已导出音源包") }, nil
	})
}
