package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// With NM_SHOTS set to a directory, the app walks through its views and
// saves what each window shows there, for checking the design.
func init() {
	dir := os.Getenv("NM_SHOTS")
	if dir == "" {
		return
	}
	shotHook = func(a *app) {
		// The scenes change settings to measure them: keep the
		// listener's own as they were.
		a.settings.path = ""
		go func() {
			shot := func(name string, w *mygo.Window) {
				if w == nil {
					return
				}
				png, err := w.CapturePage()
				if err == nil {
					os.WriteFile(filepath.Join(dir, name+".png"), png, 0o644)
				}
			}
			step := func(d time.Duration, fn func()) {
				time.Sleep(d)
				mygo.RunOnMain(func() { fn(); a.redraw() })
			}
			mygo.RunOnMain(func() { a.win.Show(); a.win.Focus() })
			if os.Getenv("NM_SCENE") == "perf" {
				// Muted, marks on stderr where each part begins, for the
				// frame log of MYGO_FRAME_STATS.
				// With the process's CPU time so far, in ms, all its threads.
				mark := func(s string) {
					println("mark", time.Now().Format("15:04:05.000"), s, "cpu", cpuTime())
				}
				// Above other windows: a covered window draws no frames.
				mygo.RunOnMain(func() {
					a.win.SetAlwaysOnTop(true)
					a.win.Show()
					// NM_SMOKE=0 and NM_NOTCH=0 turn them off, to measure them.
					a.settings.Smoke = os.Getenv("NM_SMOKE") != "0"
					a.settings.Notch = os.Getenv("NM_NOTCH") != "0"
					if a.notch != nil {
						a.notch.setEnabled(a.settings.Notch)
					}
				})
				waitForSceneTrack(a)
				time.Sleep(4 * time.Second)
				if os.Getenv("NM_DAILY") != "" {
					// Compare the library and daily recommendations.
					step(0, func() { a.open(route{page: pageDaily}) })
					time.Sleep(6 * time.Second)
					step(0, func() { a.open(route{page: pageHome}) })
					time.Sleep(2 * time.Second)
					if f, err := os.Create(filepath.Join(dir, "daily.pprof")); err == nil {
						pprof.StartCPUProfile(f)
						go func() {
							time.Sleep(5 * time.Second)
							pprof.StopCPUProfile()
							f.Close()
						}()
					}
					mark("home")
					time.Sleep(10 * time.Second)
					mark("daily")
					step(0, func() { a.open(route{page: pageDaily}) })
					time.Sleep(10 * time.Second)
					mark("end")
					mygo.RunOnMain(mygo.App.Quit)
					return
				}
				if long := os.Getenv("NM_LONG"); long != "" {
					// Each pane for a while, as one listens: a mark every 5 s.
					// NM_LONG=stage shows only the stage.
					panes := []int{paneLyrics, paneStage}
					if long == "stage" {
						panes = panes[1:]
					}
					for _, pane := range panes {
						step(0, func() { a.nowPlaying, a.npPane = a.pl.Current() != nil, pane })
						for i := range 4 {
							mark(fmt.Sprint("pane", pane, "-", i))
							time.Sleep(5 * time.Second)
						}
					}
					mark("end")
					mygo.RunOnMain(mygo.App.Quit)
					return
				}
				for round := range 2 {
					if round == 0 {
						// A CPU profile of the opening, for go tool pprof.
						if f, err := os.Create(filepath.Join(dir, "open.pprof")); err == nil {
							pprof.StartCPUProfile(f)
							go func() {
								time.Sleep(1500 * time.Millisecond)
								pprof.StopCPUProfile()
								f.Close()
							}()
						}
					}
					mark(fmt.Sprint("open", round))
					step(0, func() { a.nowPlaying, a.npPane = a.pl.Current() != nil, paneLyrics })
					time.Sleep(3 * time.Second)
					mark(fmt.Sprint("close", round))
					step(0, func() { a.nowPlaying = false })
					time.Sleep(2 * time.Second)
				}
				for round := range 2 {
					if round == 0 {
						// And one of the stage, for its character animation.
						if f, err := os.Create(filepath.Join(dir, "stage.pprof")); err == nil {
							pprof.StartCPUProfile(f)
							go func() {
								time.Sleep(4 * time.Second)
								pprof.StopCPUProfile()
								f.Close()
							}()
						}
					}
					mark(fmt.Sprint("stage", round))
					step(0, func() { a.nowPlaying, a.npPane = a.pl.Current() != nil, paneStage })
					time.Sleep(4 * time.Second)
					mark(fmt.Sprint("shut", round))
					step(0, func() { a.nowPlaying = false })
					time.Sleep(2 * time.Second)
				}
				mark("end")
				mygo.RunOnMain(mygo.App.Quit)
				return
			}
			if os.Getenv("NM_SCENE") == "mem" {
				// Now Playing opened and closed a few times over what plays,
				// then left closed while it plays on, the Go heap marked on
				// stderr every few seconds: what memory the closed view
				// keeps, and for how long.
				// NM_WINDOW=max maximizes the window; =full takes Now Playing to
				// full screen (F11) each time it opens.
				window := os.Getenv("NM_WINDOW")
				mygo.RunOnMain(func() {
					a.win.SetAlwaysOnTop(true)
					a.win.Show()
					if window == "max" {
						a.win.Maximize()
					}
				})
				openNP := func() {
					a.nowPlaying, a.npPane = a.pl.Current() != nil, paneLyrics
					if window == "full" {
						a.setNpFull(true)
					}
				}
				closeNP := func() {
					a.setNpFull(false)
					a.nowPlaying = false
				}
				memMark := func(s string) {
					var m runtime.MemStats
					runtime.ReadMemStats(&m)
					println("mem", time.Now().Format("15:04:05"), s, "inuse", m.HeapInuse>>20, "idle", m.HeapIdle>>20, "released", m.HeapReleased>>20, "sys", m.Sys>>20, "gc", m.NumGC)
				}
				waitForSceneTrack(a)
				memMark("start")
				for round := range 6 {
					step(0, openNP)
					time.Sleep(4 * time.Second)
					memMark(fmt.Sprint("open", round))
					step(0, closeNP)
					time.Sleep(3 * time.Second)
					memMark(fmt.Sprint("closed", round))
				}
				for round := range 6 {
					step(0, a.toggleDeskLyrics)
					time.Sleep(2500 * time.Millisecond)
					step(0, a.toggleDeskLyrics)
					time.Sleep(2500 * time.Millisecond)
					memMark(fmt.Sprint("desk", round))
				}
				for round := range 6 {
					step(0, a.showMini)
					time.Sleep(3 * time.Second)
					step(0, a.closeMini)
					time.Sleep(3 * time.Second)
					memMark(fmt.Sprint("mini", round))
				}
				// All of them in quick turns, as a listener trying them does.
				for round := range 8 {
					step(0, openNP)
					time.Sleep(1500 * time.Millisecond)
					step(0, closeNP)
					time.Sleep(800 * time.Millisecond)
					step(0, a.toggleDeskLyrics)
					time.Sleep(1200 * time.Millisecond)
					step(0, a.showMini)
					time.Sleep(1500 * time.Millisecond)
					step(0, a.closeMini)
					time.Sleep(1500 * time.Millisecond)
					step(0, a.toggleDeskLyrics)
					time.Sleep(1000 * time.Millisecond)
					memMark(fmt.Sprint("mixed", round))
				}
				// Minimized with Now Playing open, as one leaves it playing.
				step(0, openNP)
				time.Sleep(3 * time.Second)
				memMark("npopen")
				mygo.RunOnMain(a.win.Minimize)
				for i := range 6 {
					time.Sleep(5 * time.Second)
					memMark(fmt.Sprint("npmin", i))
				}
				mygo.RunOnMain(a.win.Restore)
				time.Sleep(3 * time.Second)
				step(0, closeNP)
				time.Sleep(3 * time.Second)
				memMark("idle")
				for {
					time.Sleep(5 * time.Second)
					memMark("after")
				}
			}
			if os.Getenv("NM_SCENE") == "browse" {
				// Browse library pages and searches while recording heap usage.
				mygo.RunOnMain(func() {
					a.win.SetAlwaysOnTop(true)
					a.win.Show()
				})
				memMark := func(s string) {
					var m runtime.MemStats
					runtime.ReadMemStats(&m)
					var pages, released int
					mygo.RunOnMain(func() {
						pages = len(a.localPlaylists())
						released = a.mem.count
					})
					println("mem", time.Now().Format("15:04:05"), s, "inuse", m.HeapInuse>>20, "idle", m.HeapIdle>>20, "released", m.HeapReleased>>20, "sys", m.Sys>>20, "gc", m.NumGC, "pages", pages, "freed", released)
				}
				waitForSceneTrack(a)
				memMark("start")
				visit := func(r route) {
					step(0, func() { a.open(r) })
					time.Sleep(2500 * time.Millisecond)
					step(0, func() { a.pageScroll.ScrollTo(0, 100000, ui.Smooth) })
					time.Sleep(1500 * time.Millisecond)
				}
				routes := []route{{page: pageDaily}, {page: pageLocal}, {page: pageDownloads}, {page: pageRecent}, {page: pagePlaylist, id: likedCollection}}
				mygo.RunOnMain(func() {
					for _, pl := range a.localPlaylists() {
						routes = append(routes, route{page: pagePlaylist, id: pl.ID})
					}
				})
				routes = routes[:min(len(routes), 70)]
				for i, r := range routes {
					visit(r)
					if i%10 == 9 {
						memMark(fmt.Sprint("pages", i+1))
					}
				}
				for i, q := range []string{"周杰伦", "陈奕迅", "林俊杰", "邓紫棋", "五月天", "钢琴", "lofi", "爵士"} {
					step(0, func() { a.search(q) })
					time.Sleep(3 * time.Second)
					step(0, func() { a.pageScroll.ScrollTo(0, 100000, ui.Smooth) })
					time.Sleep(1500 * time.Millisecond)
					memMark(fmt.Sprint("search", i))
				}
				step(0, func() { a.open(route{page: pageHome}) })
				memMark("home")
				for {
					time.Sleep(5 * time.Second)
					memMark("idle")
				}
			}
			if os.Getenv("NM_SCENE") == "np" {
				time.Sleep(5 * time.Second)
				shot("q-home", a.win)
				step(0, func() { a.open(route{page: pageDaily}) })
				time.Sleep(2 * time.Second)
				shot("q-daily", a.win)
				waitForSceneTrack(a)
				time.Sleep(4 * time.Second)
				step(0, func() { a.nowPlaying = a.pl.Current() != nil })
				time.Sleep(4 * time.Second)
				shot("q-np", a.win)
				mygo.RunOnMain(mygo.App.Quit)
				return
			}
			time.Sleep(5 * time.Second)
			var notchWin *mygo.Window
			mygo.RunOnMain(func() {
				if a.notch != nil {
					notchWin = a.notch.win
				}
			})
			shot("1-home", a.win)
			shot("1-notch-idle", notchWin)
			step(0, func() { a.open(route{page: pageDaily}) })
			time.Sleep(time.Second)
			shot("2-daily", a.win)
			step(0, func() { a.open(route{page: pagePlaylist, id: likedCollection}) })
			time.Sleep(4 * time.Second)
			shot("3-playlist", a.win)
			waitForSceneTrack(a)
			time.Sleep(5 * time.Second)
			shot("4-playing", a.win)
			if notchWin != nil {
				shot("4-notch-compact", notchWin)
				step(0, func() { a.notch.open = true; a.notch.lastInside = time.Now().Add(time.Hour) })
				time.Sleep(2 * time.Second)
				shot("5-notch-open", notchWin)
			}
			step(0, func() { a.nowPlaying = a.pl.Current() != nil })
			time.Sleep(4 * time.Second)
			shot("6-now-playing", a.win)
			step(0, func() { a.npPane = paneQueue })
			time.Sleep(2 * time.Second)
			shot("7-queue", a.win)
			step(0, func() { a.search("周杰伦") })
			time.Sleep(4 * time.Second)
			shot("8-search", a.win)
			mygo.RunOnMain(mygo.App.Quit)
		}()
	}
}

// A scene can use an existing queue, local files or already configured
// sources. An empty profile still supports navigation and screenshots.
func waitForSceneTrack(a *app) {
	for range 40 {
		ready := false
		mygo.RunOnMain(func() {
			a.volume = 0
			a.pl.SetVolume(0)
			if a.pl.Current() != nil {
				if !a.pl.Playing() {
					a.pl.TogglePlay()
				}
				ready = true
				return
			}
			tracks := a.catalogTracks("")
			if len(tracks) == 0 {
				tracks = a.localLikes()
			}
			if len(tracks) > 0 {
				a.pl.PlayQueue(tracks, 0)
				ready = true
			}
		})
		if ready {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}
