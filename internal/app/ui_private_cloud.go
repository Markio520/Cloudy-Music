package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type privateCloudState struct {
	mode     int
	server   *cloud.Server
	device   cloud.Device
	invite   string
	code     *qr.Code
	devices  []string
	packages []string
	summary  string
	busy     bool
}

// SQLite takes a consistent snapshot even when playback history is being written.
func backupLibrary(dir string) (string, error) {
	target := filepath.Join(dir, "backups")
	if err := os.MkdirAll(target, 0700); err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "library.sqlite"))
	if err != nil {
		return "", err
	}
	defer db.Close()
	path := filepath.Join(target, "library-"+time.Now().Format("20060102-150405.000000000")+".sqlite")
	// Stage outside the ordinary backup directory. A failed migration
	// leaves the active database intact, possibly with private cover URLs.
	if _, err := libraryVersion(db); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".snapshot-")
	if err != nil {
		return "", err
	}
	defer os.Remove(stage)
	tmp := filepath.Join(stage, "library.sqlite")
	defer os.Remove(tmp)
	if _, err = db.Exec("VACUUM INTO ?", tmp); err != nil {
		return "", err
	}
	snapshot, err := sql.Open("sqlite", tmp)
	if err != nil {
		return "", err
	}
	dirty, err := hasTemporaryCovers(snapshot)
	closeErr := snapshot.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if dirty {
		return "", fmt.Errorf("曲库封面尚未完成清理，已取消备份")
	}
	if err = os.Rename(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}

func (a *app) cloudSettings(k *settingsKit) {
	s := &a.privateCloud
	k.group("音乐库", func() {
		k.row("使用方式", "仅在主动连接或启动后使用私人云", func() {
			k.choose("cloud-mode", "选择使用方式", []string{"本地模式", "连接服务器", "创建服务器"}[s.mode], []string{"本地模式", "连接服务器", "创建服务器"}, func(i int) {
				if !s.busy && i != s.mode {
					if s.server != nil {
						srv := s.server
						s.server = nil
						go srv.Close()
					}
					*s = privateCloudState{mode: i}
				}
			})
		})
		k.row("备份音乐库", "保存歌单、收藏与最近播放的 SQLite 快照，不包含音频文件", func() {
			if k.button("backup-library", "立即备份", nil, s.busy, false).Clicked() {
				dir, err := mygo.App.Path(mygo.PathUserData)
				if err != nil {
					a.say("cloud", "无法打开数据目录")
					return
				}
				s.busy = true
				go func() {
					file, err := backupLibrary(dir)
					a.post(func() {
						s.busy = false
						if err != nil {
							a.say("cloud", "备份失败")
							return
						}
						mygo.Shell.ShowItemInFolder(file)
					})
				}()
			}
		})
	})

	if s.mode == 0 {
		return
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return
	}
	button := func(key, label, desc, action string, fn func()) {
		k.row(label, desc, func() {
			if k.button("cloud-"+key, action, nil, s.busy, false).Clicked() {
				fn()
			}
		})
	}
	// A worker builds the next immutable view. While busy no other action
	// or mode switch may overwrite the result.
	run := func(job func(*privateCloudState) error) {
		next := *s
		s.busy = true
		go func() {
			err := job(&next)
			a.post(func() {
				s.busy = false
				if err != nil {
					a.say("cloud", "操作失败，请检查地址、授权或目录权限")
					return
				}
				*s = next
			})
		}()
	}
	if s.mode == 2 {
		k.group("私人服务器", func() {
			status := "未启动"
			srv := s.server
			if srv != nil {
				status = srv.Base
			}
			k.stateRow("监听地址", status, func() {})
			if srv == nil {
				button("start", "本机服务", "仅监听本机。跨设备需另行配置 HTTPS 反向代理", "创建并启动", func() {
					run(func(n *privateCloudState) error {
						host, err := cloud.Start(filepath.Join(dir, "private-cloud"), "127.0.0.1:19763", os.Getenv("CLOUDY_MUSIC_PUBLIC_BASE"))
						if err != nil {
							return err
						}
						n.server = host
						return nil
					})
				})
				return
			}
			button("stop", "本机服务", "停止后保留已授权设备和音乐库", "停止", func() {
				run(func(n *privateCloudState) error { srv.Close(); *n = privateCloudState{mode: 2}; return nil })
			})
			button("pair", "授权新设备", "二维码和邀请链接仅可用一次，五分钟内有效。重新生成将使上次邀请失效", "生成配对码", func() {
				run(func(n *privateCloudState) error {
					link, err := srv.Invite()
					if err != nil {
						return err
					}
					n.invite = link
					n.code, err = qr.Encode(link, qr.M)
					return err
				})
			})
			if code := s.code; code != nil {
				k.block("配对二维码", func() {
					ui.Row(k.context()).Center().Padding(10).Children(func() {
						ui.Box(k.context()).Size(200, 200).Radius(14).Background(white).Draw(func(p *ui.Painter, r ui.Rect) { drawQR(p, r, code, 14) })
					})
				})
				button("copy", "一次性邀请", "五分钟内使用，请勿分享给其他人", "复制链接", func() {
					if copyText(s.invite) == nil {
						a.say("cloud", "已复制配对链接")
					}
				})
			}
			button("devices", "授权设备", "刷新设备列表，可按设备指纹撤销授权", "刷新列表", func() {
				run(func(n *privateCloudState) error { list, err := srv.Devices(); n.devices = list; return err })
			})
			for _, hash := range s.devices {
				k.row("设备 "+hash[:12], "撤销后该设备需重新配对", func() {
					k.confirm("revoke"+hash, "撤销授权", s.busy, func() {
						run(func(n *privateCloudState) error {
							if err := srv.Revoke(hash); err != nil {
								return err
							}
							list, err := srv.Devices()
							n.devices = list
							return err
						})
					})
				})
			}
			button("package-dir", "分发音源包", "放入以包标识命名的签名文件，仅授权设备能下载", "打开目录", func() { go mygo.Shell.OpenPath(srv.PackageDir()) })
			button("server-backup", "云端数据", "生成包含授权记录与变更历史的服务器快照", "备份", func() {
				run(func(n *privateCloudState) error {
					path, err := srv.Backup()
					if err == nil {
						a.post(func() { mygo.Shell.ShowItemInFolder(path) })
					}
					return err
				})
			})
		})
	}
	if s.mode == 1 || s.server != nil {
		k.group("收藏与歌单", func() {
			saved := filepath.Join(dir, "cloud-device.json")
			if s.device.Token == "" {
				if srv := s.server; srv != nil {
					button("self", "此电脑", "为当前电脑创建一份独立授权", "授权本机", func() {
						run(func(n *privateCloudState) error {
							link, err := srv.Invite()
							if err != nil {
								return err
							}
							n.invite = ""
							n.code = nil
							return n.pair(saved, link)
						})
					})
				} else {
					button("paste", "配对设备", "从剪贴板读取受信任服务器的一次性邀请链接", "粘贴邀请并配对", func() {
						b, err := mygo.Clipboard.ReadFormat(transfer.Text)
						if err != nil {
							a.say("cloud", "无法读取剪贴板")
							return
						}
						run(func(n *privateCloudState) error { return n.pair(saved, string(b)) })
					})
				}
				button("load", "已有授权", "仅从本机读取上次配对的设备凭据", "读取授权", func() {
					run(func(n *privateCloudState) error {
						b, err := os.ReadFile(saved)
						if err != nil {
							return err
						}
						return json.Unmarshal(b, &n.device)
					})
				})
				return
			}
			k.stateRow("已授权服务器", s.device.Base, func() {})
			k.stateRow("本地内容", fmt.Sprintf("%d 首收藏 · %d 张歌单", len(a.library.likes.Tracks), len(a.library.lists)), func() {})
			button("packages", "私人音源包", "仅下载你选择的包。搜索和播放由本机直连音源", "获取列表", func() {
				run(func(n *privateCloudState) error {
					ids, err := n.device.Packages(context.Background())
					n.packages = ids
					if err == nil && len(ids) == 0 {
						a.post(func() { a.say("cloud", "服务器没有可用音源包") })
					}
					return err
				})
			})
			for _, id := range s.packages {
				button("download-"+id, id, "下载并预览来源、权限和指纹", "查看音源包…", func() {
					if a.sources.loading || a.sources.saving || a.sources.invalid || a.sources.packs.invalid {
						a.say("cloud", "请先检查音源管理")
						return
					}
					device := s.device
					s.busy = true
					go func() {
						p, err := device.Package(context.Background(), id)
						a.post(func() {
							s.busy = false
							if err != nil || manualConflict(a.sources.config, p.Source) || a.sources.packs.conflict(p.Source, p.ID) {
								a.say("cloud", "包校验失败或音源冲突")
								return
							}
							if a.settingsView.open && a.settingsView.tab == settingsHome && !a.sources.open && !a.sources.saving {
								a.sources.openPack("install", p)
							}
						})
					}()
				})
			}
			button("preview", "云端内容", "只读取服务器上的曲目数量，不发送本地曲库", "预览", func() {
				run(func(n *privateCloudState) error {
					summary, err := previewCloud(n.device)
					n.summary = summary
					return err
				})
			})
			if s.summary != "" {
				k.stateRow("上次预览", s.summary, func() {})
			}
			button("sync", "合并收藏和歌单", "先备份，再同步音乐库元数据。音频文件不上传", "立即同步", func() {
				if a.library.commands == nil {
					return
				}
				s.busy = true
				go func() {
					_, err := backupLibrary(dir)
					a.post(func() {
						if err != nil {
							s.busy = false
							a.say("cloud", "无法备份，已取消同步")
							return
						}
						select {
						case <-a.library.done:
							s.busy = false
						case a.library.commands <- libraryCommand{kind: "sync", device: s.device}:
						default:
							s.busy = false
							a.say("cloud", "音乐库正忙")
						}
					})
				}()
			})
		})
	}
}

func previewCloud(device cloud.Device) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r := replica{Lists: map[string]*sharedList{"likes": {}}}
	for {
		out, err := device.Exchange(ctx, cloud.Batch{After: r.Revision})
		if err != nil {
			return "", err
		}
		for _, op := range out.Changes {
			r.apply(op)
		}
		r.Revision = out.After
		if len(out.Changes) < 100 {
			break
		}
	}
	count := 0
	for id, l := range r.Lists {
		if id != "likes" && !l.Deleted {
			count++
		}
	}
	return fmt.Sprintf("%d 首收藏 · %d 张歌单", len(r.Lists["likes"].Songs), count), nil
}

func (s *privateCloudState) pair(path, link string) error {
	d, err := cloud.Pair(context.Background(), link)
	if err != nil {
		return err
	}
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err = writeFileAtomic(path, b, 0600); err != nil {
		return err
	}
	s.device = d
	return nil
}
