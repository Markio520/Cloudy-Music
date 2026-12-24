package serverui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo"
)

// pollEvery is how often a visible window asks whether the service still runs
// and whether anything waits for approval. A hidden one asks nothing.
const pollEvery = 20 * time.Second

type pulse struct {
	status    cloud.LocalStatus
	online    bool
	approvals []cloud.ApprovalRequest
	known     bool
}

func readPulse(dir string) (p pulse) {
	var err error
	p.status, p.online, err = localStatus(dir)
	p.known = err == nil
	if p.known && p.online {
		p.approvals, p.online, err = cloud.LocalApprovals(dir, cloud.ApprovalStatusPending)
		p.known = err == nil
	}
	return p
}

// applyPulse takes over what changed in place, and reports a service that came
// or went, which needs the whole state read again.
func (w *window) applyPulse(p pulse) (reload bool) {
	if !p.known {
		return false
	}
	if p.online != w.online || p.status.Library != w.status.Library {
		return true
	}
	if p.online {
		w.status = p.status
		if !slices.Equal(w.approvals, p.approvals) {
			w.approvals = p.approvals
		}
	}
	return false
}

func (w *window) pollNow() {
	if w.win == nil || w.closed || w.polling {
		return
	}
	if w.pollTimer != nil {
		w.pollTimer.Stop()
		w.pollTimer = nil
	}
	if !w.win.IsVisible() || w.win.IsMinimized() {
		return
	}
	if w.busy {
		w.pollLater()
		return
	}
	w.polling = true
	dir := w.dir
	go func() {
		p := readPulse(dir)
		mygo.RunOnMain(func() {
			w.polling = false
			if w.closed {
				return
			}
			w.pollLater()
			if w.busy || dir != w.dir {
				return
			}
			if was := w.online; w.applyPulse(p) {
				w.perform(func() (func(), error) {
					return func() {
						if was && !w.online {
							w.setNotice("服务已停止运行")
						}
					}, nil
				})
				return
			}
			w.win.Invalidate()
		})
	}()
}

func (w *window) pollLater() {
	w.pollTimer = time.AfterFunc(pollEvery, func() { mygo.RunOnMain(w.pollNow) })
}

// firstSize fits the window into the work area, which a high display scale
// can make smaller than the usual size.
func firstSize(work mygo.Rectangle) (width, height int) {
	width, height = 1040, 700
	if work.Width > 0 && work.Height > 0 {
		width, height = min(width, work.Width), min(height, work.Height)
	}
	return width, height
}

// windowSize remembers the window beside the other manager preferences.
type windowSize struct{ path string }

func (s windowSize) LoadWindowStates() (map[string]mygo.WindowState, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]mygo.WindowState
	return states, json.Unmarshal(raw, &states)
}

func (s windowSize) SaveWindowStates(states map[string]mygo.WindowState) error {
	raw, err := json.Marshal(states)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// requestedDir is the -dir a second start of the manager asked for.
func requestedDir(args []string, cwd string) string {
	for i, arg := range args {
		name, value, joined := strings.Cut(arg, "=")
		if name != "-dir" && name != "--dir" {
			continue
		}
		if !joined && i+1 < len(args) {
			value = args[i+1]
		}
		if value == "" {
			return ""
		}
		if !filepath.IsAbs(value) {
			value = filepath.Join(cwd, value)
		}
		return filepath.Clean(value)
	}
	return ""
}
