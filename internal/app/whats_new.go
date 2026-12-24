package app

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

// updateNotes are the release notes of an update the app installed, kept
// for the first launch of it.
type updateNotes struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
}

// whatsNewState is the pane that says, at the first launch after an
// update and only then, what the version brought.
type whatsNewState struct {
	open           bool
	version, notes string
}

// sameVersion reports whether a and b name one version, with or without
// the v of a tag.
func sameVersion(a, b string) bool {
	a, b = strings.TrimPrefix(strings.TrimSpace(a), "v"), strings.TrimPrefix(strings.TrimSpace(b), "v")
	return a != "" && a == b
}

// Show only notes saved by the installer, once the new executable starts.
func (a *app) noteVersion(current string) {
	n := a.settings.UpdateNotes
	if n == nil || !sameVersion(n.Version, current) {
		return
	}
	a.settings.UpdateNotes = nil
	a.settings.save()
	a.whatsNew = whatsNewState{open: true, version: current, notes: n.Notes}
}

func (a *app) whatsNewDialog(c *ui.Context) {
	w := &a.whatsNew
	p, ink := a.pal, a.inkOn(false)
	a.dialog(c, "whats-new", 0.35, &w.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(560).TextColor(ink.text).Label("更新内容")
		title := "已更新到 "
		dialogHeader(c, ink, title+strings.TrimPrefix(w.version, "v"), "本次更新内容", func() { w.open = false })
		ui.Column(c).Shrink(1).MinHeight(0).Padding(0, 28).Gap(12).Children(func() {
			a.notesBoxSized(c, w.version, w.notes, ink, 340, 13)
		})
		dialogFooter(c, func() {
			if primaryButton(c.Key("ok"), "知道了", nil, p, false).Clicked() {
				w.open = false
			}
		})
	})
}
