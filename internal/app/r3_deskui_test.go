package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/playlistimport"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// The desktop interface's third audit, each finding by its number.

// R3-DUI-01: on a laptop's screen zoomed in, the window is only 340 to 364
// tall as designed; every dialog keeps its close button and its foot in it.
func TestDialogsKeepFootWhenShort(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	for _, d := range []struct {
		name  string
		setup func(a *app)
		draw  func(a *app, c *ui.Context)
		want  []string
	}{
		{"picker", func(a *app) {
			a.library.lists = []model.Playlist{{ID: 7, Name: "目标"}}
			a.lib.tracks = auditTracks(40)
			a.openPlaylistPicker(7)
		}, (*app).libraryDialog, []string{"取消", "添加"}},
		{"picker-none", func(a *app) {
			a.library.lists = []model.Playlist{{ID: 7, Name: "目标"}}
			a.openPlaylistPicker(7)
		}, (*app).libraryDialog, []string{"取消", "添加"}},
		{"picker-nomatch", func(a *app) {
			a.library.lists = []model.Playlist{{ID: 7, Name: "目标"}}
			a.lib.tracks = auditTracks(40)
			a.openPlaylistPicker(7)
			a.library.edit.pickerQuery = "没有这首"
		}, (*app).libraryDialog, []string{"取消", "添加"}},
		{"playlist-new", func(a *app) {
			a.library.lists = []model.Playlist{{ID: 7, Name: "同名"}}
			a.library.edit.open, a.library.edit.command = true, libraryCommand{kind: "create", name: "同名"}
		}, (*app).libraryDialog, []string{"取消", "创建"}},
		{"playlist-delete", func(a *app) {
			a.library.edit.open, a.library.edit.command = true, libraryCommand{kind: "delete", name: strings.Repeat("很长的歌单名", 12)}
		}, (*app).libraryDialog, []string{"取消", "删除"}},
		{"import-input", func(a *app) {
			a.playlistImport = playlistImportState{open: true, auto: true, text: "x", previewErr: "读取失败"}
		}, (*app).playlistImportDialog, []string{"取消", "预览"}},
		{"import-preview", func(a *app) {
			p := playlistimport.Preview{Name: "歌单", Warnings: []string{"一", "二", "三"}, Partial: true, LimitNote: "只读取到一部分"}
			for i := range 300 {
				p.Entries = append(p.Entries, playlistimport.Entry{Pos: i + 1, Title: fmt.Sprintf("歌曲 %d", i)})
			}
			for i := range 5 {
				p.Duplicates = append(p.Duplicates, playlistimport.Duplicate{Title: fmt.Sprint(i), Positions: []int{1, 2}, Count: 1})
				p.Missing = append(p.Missing, playlistimport.Missing{Pos: i + 1})
			}
			a.playlistImport = playlistImportState{open: true, step: 1, preview: p}
		}, (*app).playlistImportDialog, []string{"取消", "返回", "确认导入 300 首"}},
		{"import-status", func(a *app) {
			s := playlistImportState{open: true, step: 2, notice: "已保存", syncNotice: "已同步", matching: true}
			for i := range 300 {
				s.rows = append(s.rows, playlistImportRow{Pos: i + 1, Title: fmt.Sprintf("歌曲 %d", i)})
			}
			a.playlistImport = s
		}, (*app).playlistImportDialog, []string{"关闭"}},
		{"bridge-install", func(a *app) {
			a.bridge.comp.confirm = true
			a.bridge.comp.target = bridgecomponent.Preview{Fingerprint: hash}
			a.bridge.comp.target.SHA256, a.bridge.comp.target.Notes = hash, "组件说明"
		}, (*app).bridgeInstallDialog, []string{"取消", "确认下载并安装"}},
		{"bridge-confirm", func(a *app) {
			a.bridge.confirm, a.bridge.technical, a.bridge.pendingSHA = true, true, hash
			a.bridge.pendingPath = `C:\Users\someone\AppData\Roaming\Cloudy\bridge\1.2.0\cloudy-sources-bridge.exe`
		}, (*app).bridgeConfirmDialog, []string{"取消", "确认启动"}},
		{"invite", func(a *app) {
			a.settingsView.tab = settingsMyAccount
			a.privateCloud.own = ownDeviceState{pairing: cloud.Pairing{Code: "123456", Link: "https://cloud.example#123456", Expires: time.Now().Add(time.Hour).Unix()}}
		}, (*app).cloudInvitationDialog, []string{"完成", "复制邀请链接"}},
		{"first-join", func(a *app) {
			a.privateCloud.firstJoinPrompt = &firstJoinPrompt{open: true, err: "用户名已被使用"}
		}, (*app).firstJoinSetupDialog, []string{"暂时跳过", "设置并继续"}},
		{"password", func(a *app) {
			a.privateCloud.passwordModal = &accountPasswordModal{open: true, err: "当前密码不对"}
		}, (*app).accountPasswordDialog, []string{"取消", "保存"}},
		{"reset", func(a *app) {
			a.privateCloud.resetModal = &passwordResetModal{open: true, err: "重置码无效"}
		}, (*app).passwordResetDialog, []string{"取消", "重置密码"}},
		{"device-limit", func(a *app) {
			a.privateCloud.own.devices = make([]cloud.AccountDevice, 3)
			a.privateCloud.limitModal = &deviceLimitModal{open: true, loggedIn: true, current: 3, limit: 3, requestedLimit: 4, err: "网络错误"}
		}, (*app).deviceLimitDialog, []string{"管理设备", "关闭", "申请增加额度"}},
		{"pending", func(a *app) {
			a.privateCloud.pendingApproval = &pendingApprovalModal{open: true, limit: 3, current: 3, message: "等待中"}
		}, (*app).pendingApprovalDialog, []string{"取消"}},
		{"approve", func(a *app) {
			a.privateCloud.approveModal = &deviceApproveModal{open: true, requests: make([]cloud.ApprovalRequest, 2), err: "网络错误"}
		}, (*app).deviceApproveDialog, []string{"拒绝", "允许"}},
		{"automix", func(a *app) { a.automix.asking = true }, (*app).automixDownloadDialog, []string{"取消", "下载"}},
		{"lyrics", func(a *app) {
			a.openLyricDownload(model.Track{Name: "歌"})
			a.lyricDownload.separate = true
		}, (*app).lyricDownloadDialog, []string{"取消", "选择保存位置"}},
		{"queue", func(a *app) {
			a.dl.queue.Waiting = auditTracks(30)
			a.openDownloadQueue()
		}, (*app).downloadQueueDialog, []string{"全选", "取消全部下载"}},
		{"download-confirm", func(a *app) {
			a.dl.confirm = downloadConfirm{open: true, album: "专辑", fresh: auditTracks(2), chosen: 9, have: 3, pending: 2, locked: 2}
		}, (*app).downloadConfirmDialog, []string{"取消", "下载 2 首"}},
		{"accent", func(a *app) { a.settingsView.accentDraft.open = true }, (*app).accentDialog, []string{"完成"}},
		{"glass", func(a *app) { a.settingsView.confirmGlass = true }, (*app).globalGlassDialog, []string{"取消", "确认开启"}},
		{"update", func(a *app) {
			a.update.open, a.update.downloading = true, false
			a.update.up = &mygo.Update{Version: "9.9.9", Notes: strings.Repeat("- 一条更新\n", 40)}
		}, (*app).updateDialog, []string{"稍后", "下载并安装"}},
		{"whats-new", func(a *app) {
			a.whatsNew = whatsNewState{open: true, version: "9.9.9", notes: strings.Repeat("- 一条更新\n", 40)}
		}, (*app).whatsNewDialog, []string{"知道了"}},
		{"font", func(a *app) { a.settingsView.fontPick.open = true }, (*app).fontPickerDialog, nil},
		{"source-new", func(a *app) {
			a.sources.open, a.sources.index = true, -1
		}, (*app).sourceDialog, []string{"测试连接", "取消", "仅保存", "保存并启用"}},
		{"source-library", func(a *app) {
			a.sources.open, a.sources.index, a.sources.draft.Type = true, -1, "webdav"
		}, (*app).sourceDialog, []string{"测试连接", "取消", "保存"}},
		{"source-choice", func(a *app) {
			a.sources.open, a.sources.packs.dialog.mode, a.sources.message = true, importChoice, "无法打开文件，请检查读取权限后重试。"
		}, (*app).sourceDialog, []string{"取消"}},
		{"json-review", func(a *app) {
			a.sources.open = true
			a.sources.packs.dialog = packDialog{mode: "json-review", manual: make([]customsource.SourceConfig, 6)}
		}, (*app).sourceDialog, []string{"取消"}},
		{"pack-install", func(a *app) {
			a.sources.open, a.sources.message = true, "安装失败，请重试。"
			a.sources.packs.dialog = packDialog{mode: "install", preview: sourcepack.Preview{Fingerprint: hash}}
		}, (*app).sourceDialog, []string{"取消", "已核对指纹，安装"}},
		{"pack-remove", func(a *app) {
			a.sources.open, a.sources.message = true, "卸载失败，请重试。"
			a.sources.packs.dialog = packDialog{mode: "remove", preview: sourcepack.Preview{Fingerprint: hash}}
		}, (*app).sourceDialog, []string{"取消", "确认卸载"}},
		{"lx", func(a *app) {
			a.sources.open, a.sources.message = true, "检查失败，请重试。"
			a.sources.packs.dialog = packDialog{mode: "lx-review", lx: &lxImport{}}
		}, (*app).sourceDialog, []string{"取消", "确认导入"}},
	} {
		t.Run(d.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.motion = motionOff
			a.settingsView.open = true
			a.privateCloud.device = cloud.Device{Base: "https://cloud.example", Token: "tok", Library: "lib-1"}
			d.setup(a)
			const w, h = 640, 340
			tt := ui.NewTester(func(c *ui.Context) {
				a.pal = paletteFor(c.Theme())
				d.draw(a, c)
			}, w, h)
			tt.Frame()
			tt.Frame()
			for _, name := range append([]string{"关闭"}, d.want...) {
				if !inWindow(tt, name, w, h) {
					r, ok := tt.Find(name)
					t.Errorf("“%s”不在 %d×%d 的窗口里：%v %v", name, w, h, r, ok)
				}
			}
		})
	}
}

// On a 1366×768 screen at 200%, songs are chosen and added with the pointer.
func TestPickerAddsAtDoubleZoom(t *testing.T) {
	a := auditListApp(40, pageHome)
	a.settings.Motion, a.settings.UIZoom = "off", 2
	a.library.lists = []model.Playlist{{ID: 7, Name: "目标"}}
	a.lib.tracks = auditTracks(40)
	a.library.commands = make(chan libraryCommand, 1)
	a.openPlaylistPicker(7)
	tt := ui.NewTester(a.view, 1366, 728)
	settle(tt)
	// The first song, under the search: the library behind shows it too.
	r, ok := tt.Find("搜索曲库歌曲")
	if !ok {
		t.Fatal("no search")
	}
	tt.ClickAt(r.X+60, r.Y+r.H/2+100)
	tt.Frame()
	if !inWindow(tt, "添加 (1)", 1366, 728) {
		t.Fatalf("“添加 (1)”不在窗口里，已选 %d", len(a.library.edit.pickerSel))
	}
	if err := tt.Click("添加 (1)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.library.edit.open || len(a.library.commands) != 1 {
		t.Fatal("添加 was not pressed")
	}
}

// R3-DUI-03: a double click on 取消全部下载 asks, and does not answer: what
// confirms takes its place at once.
func TestCancelDownloadsDoubleClick(t *testing.T) {
	a := queueTestApp()
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal, a.motion = paletteFor(c.Theme()), motionOff
		a.downloadQueueDialog(c)
	}, 1200, 800)
	tt.Frame()
	left := func() int { return len(a.downloadQueueEntries()) }
	r, ok := tt.Find("取消全部下载")
	if !ok || left() != 3 {
		t.Fatalf("button %v, %d songs", ok, left())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	for range 3 {
		tt.ClickAt(x, y)
		tt.Advance(120 * time.Millisecond)
	}
	if left() != 3 || !tt.HasText("确认取消下载") {
		t.Fatalf("clicked in a row, it left %d of 3 songs", left())
	}
	tt.Advance(confirmGuard)
	if err := tt.Click("确认取消下载"); err != nil {
		t.Fatal(err)
	}
	if left() != 0 {
		t.Fatalf("confirmed, it left %d songs", left())
	}
}

// R3-DUI-04: nor does one on 停止并清空队列, wherever on it.
func TestClearQueueDoubleClick(t *testing.T) {
	for i := range 5 {
		a := newTestApp()
		a.settings = defaultSettings()
		a.pl.Cue(auditTracks(3))
		var list ui.ListState
		at := -1
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal, a.motion = paletteFor(c.Theme()), motionOff
			ui.Column(c).Width(360).Height(600).Children(func() {
				a.queueRows(c, &list, &at, queueLook{text: a.pal.text, head: a.pal.muted, artist: a.pal.muted, time: a.pal.muted, on: a.pal.hover, hover: a.pal.hover, pill: a.pal.hover}, 56, 40)
			})
		}, 400, 600)
		tt.Frame()
		r, ok := tt.Find("停止并清空队列")
		if !ok {
			t.Fatalf("no button: %q", tt.Texts())
		}
		x, y := r.X+r.W*(float32(i)+0.5)/5, r.Y+r.H/2
		for range 2 {
			tt.ClickAt(x, y)
			tt.Advance(120 * time.Millisecond)
		}
		if len(a.pl.Queue()) != 3 {
			t.Fatalf("a double click at %d/5 cleared the queue", i)
		}
	}
}

// R3-DUI-05: a singer's first word is read as a surname, and albums go by
// pinyin as the songs and singers do, each album's songs together.
func TestSortBySurnameAndAlbum(t *testing.T) {
	order := func(by int, tracks []model.Track, name func(model.Track) string) string {
		a := auditListApp(0, pageHome)
		a.plView.sort = by
		a.sortShown(tracks)
		var out []string
		for _, tr := range tracks {
			out = append(out, name(tr))
		}
		return strings.Join(out, " ")
	}
	artist := func(tr model.Track) string { return firstArtist(&tr) }
	for _, c := range []struct{ in, want string }{
		{"张三 曾轶可 周深 郁可唯", "郁可唯 曾轶可 张三 周深"},
		{"宋冬野 单依纯 邓紫棋 沙宝亮", "邓紫棋 沙宝亮 单依纯 宋冬野"},
		{"任贤齐 仇志 陈奕迅 潘玮柏", "陈奕迅 潘玮柏 仇志 任贤齐"},
		{"许巍 解晓东 黄品源 江蕙", "黄品源 江蕙 解晓东 许巍"},
		{"潘玮柏 区瑞强 那英 齐秦", "那英 区瑞强 潘玮柏 齐秦"},
		{"周深 查可欣 陈奕迅 王菲", "陈奕迅 王菲 查可欣 周深"},
		// Not surnames: a band, a name spelled from another language, and
		// one read as it mostly is.
		{"周深 查理 陈奕迅 白举纲", "白举纲 查理 陈奕迅 周深"},
		{"宋冬野 朴树 齐秦 潘玮柏", "潘玮柏 朴树 齐秦 宋冬野"},
	} {
		var tracks []model.Track
		for _, n := range strings.Fields(c.in) {
			tracks = append(tracks, model.Track{Name: n, Artists: []model.Artist{{Name: n}}})
		}
		if got := order(sortArtist, tracks, artist); got != c.want {
			t.Errorf("artists %s, want %s", got, c.want)
		}
	}
	// Two singers read the same keep their songs apart.
	if got := order(sortArtist, []model.Track{{Artists: []model.Artist{{Name: "谢东"}}}, {Artists: []model.Artist{{Name: "解东"}}}, {Artists: []model.Artist{{Name: "谢东"}}}}, artist); got != "解东 谢东 谢东" {
		t.Errorf("same reading: %s", got)
	}
	song := func(album string, id int64, no int) model.Track {
		return model.Track{Name: fmt.Sprintf("%s%d", album, no), No: model.Num(no), Album: model.Album{ID: id, Name: album}, Artists: []model.Artist{{Name: "甲"}}}
	}
	tracks := []model.Track{song("", 0, 1), song("叶惠美", 1, 2), song("Zoo", 2, 1), song("范特西", 3, 1), song("apple", 4, 1), song("叶惠美", 1, 1), song("八度空间", 5, 1), song("Apple", 6, 1), song("apple", 4, 2)}
	got := order(sortAlbum, tracks, func(tr model.Track) string { return tr.Name })
	if want := "Apple1 apple1 apple2 Zoo1 八度空间1 范特西1 叶惠美1 叶惠美2 1"; got != want {
		t.Errorf("albums %s, want %s", got, want)
	}
	if n := len(albumGroups(tracks)); n != 7 {
		t.Errorf("%d groups, want 7", n)
	}
}

// R3-DUI-06: what is said between two frames shows all, the last of a kind
// in its place, and what is said of none takes no other's.
func TestToastsKeepEachOther(t *testing.T) {
	a := auditListApp(3, pageHome)
	a.settings.Motion = "off"
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	a.say("settings", "保存设置失败")
	a.say("order", "旧的顺序提示")
	a.say("order", "新的顺序提示")
	a.toast = "正在播放：歌"
	tt.Frame()
	tt.Frame()
	for _, want := range []string{"保存设置失败", "新的顺序提示", "正在播放：歌"} {
		if !tt.HasText(want) {
			t.Errorf("“%s”没有显示", want)
		}
	}
	if tt.HasText("旧的顺序提示") {
		t.Error("同类的旧提示还在")
	}
	if a.toast != "" || a.toastAs != "" {
		t.Errorf("shown, it still holds %q %q", a.toast, a.toastAs)
	}
}
