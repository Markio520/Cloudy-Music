package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func queueTestApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.dl.queue.Running = &model.Track{ID: 1, Name: "正在下载", Artists: []model.Artist{{Name: "歌手甲"}}, Duration: 200000}
	a.dl.queue.Done, a.dl.queue.Size = 50, 100
	a.dl.queue.Waiting = []model.Track{
		{ID: 2, Name: "等待一", Artists: []model.Artist{{Name: "歌手乙"}}, Duration: 210000},
		{ID: 3, Name: "等待二", Artists: []model.Artist{{Name: "歌手丙"}}, Duration: 220000},
	}
	a.openDownloadQueue()
	return a
}

// The queue window lists what downloads and what waits, and cancels the
// chosen songs in one go.
func TestDownloadQueueWindow(t *testing.T) {
	a := queueTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("下载队列") || !tt.HasText("正在下载") || !tt.HasText("等待中") {
		t.Fatalf("queue texts %q", tt.Texts())
	}
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if chosen := a.dl.view.chosen(a.downloadQueueEntries()); chosen != 3 {
		t.Fatalf("chosen %d", chosen)
	}
	if err := tt.Click("取消全部下载"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.dl.view.confirmClear {
		t.Fatal("missing confirmation")
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(a.downloadQueueEntries()) != 3 || !a.dl.view.all(a.downloadQueueEntries()) {
		t.Fatal("cancel changed tasks or selection")
	}
	if err := tt.Click("清除选择"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(a.downloadQueueEntries()) != 3 || a.dl.view.chosen(a.downloadQueueEntries()) != 0 {
		t.Fatal("clear selection lost tasks")
	}
	if err := tt.Click("取消全部下载"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("确认取消下载"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.dl.queue.Running != nil || len(a.dl.queue.Waiting) != 0 {
		t.Fatalf("job %+v, queue %+v", a.dl.queue.Running, a.dl.queue.Waiting)
	}
	if !tt.HasText("下载队列是空的") {
		t.Fatalf("empty queue texts %q", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.dl.view.open {
		t.Fatal("queue window stayed open")
	}
}

// With NM_FRAMES set, saves the queue window in both appearances.
func TestDownloadQueueFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	a := queueTestApp()
	for _, dark := range []bool{false, true} {
		tt := ui.NewTester(a.view, 1180, 780)
		tt.SetDark(dark)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		name := "queue-light.png"
		if dark {
			name = "queue-dark.png"
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
}
