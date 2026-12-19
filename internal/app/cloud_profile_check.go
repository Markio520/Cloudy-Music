package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type boundProfileCheck struct {
	cancel context.CancelFunc
	tab    settingsCategory
	query  string
}

// A transition away invalidates the approval even if this page is visible
// again by the time the HTTP completion reaches the main thread.
func (a *app) cancelProfileCheckOnLeave() {
	v := &a.settingsView
	if check := a.privateCloud.profileCheck; check != nil && (!v.open || v.tab != check.tab || v.query != check.query) {
		check.cancel()
	}
}

// Refresh only the preview. Any old confirmation or permission dialog
// belongs to the previous version, even when its source ID still exists.
func (a *app) showChangedProfile(fresh cloud.Profile, review *profilePackReview) {
	s := &a.privateCloud
	s.profile = &fresh
	a.settingsView.confirming = ""
	s.profileNotice = fmt.Sprintf("云端配置已变化，已刷新至版本 %d。请核对后重新确认，本机配置未修改。", fresh.Version)
	if review != nil && a.sources.packs.dialog.restore == review {
		a.sources.open = false
	}
}

// Confirmation is scoped to the exact displayed profile. A read-only request
// rechecks authorization, but never writes to the server or fetches a new
// package behind the permission dialog.
func (a *app) confirmBoundProfile(preview *cloud.Profile, review *profilePackReview, apply func()) {
	s := &a.privateCloud
	if s.busy || s.profileCheck != nil || !s.canUpload() || preview == nil || s.profile != preview {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	check := &boundProfileCheck{cancel: cancel, tab: a.settingsView.tab, query: a.settingsView.query}
	dev, gen := s.device, s.gen
	s.profileCheck, s.busy, s.cancel = check, true, cancel
	s.profileNotice = ""
	go func() {
		fresh, err := dev.LoadProfile(ctx)
		a.cloudPost(func() {
			defer cancel()
			if !s.owns(dev, gen) || s.profileCheck != check {
				return
			}
			s.profileCheck, s.busy, s.cancel = nil, false, nil
			defer a.afterCloudBusy()
			if errors.Is(err, cloud.ErrUnauthorized) {
				a.noteCloudError(err)
				if review != nil && a.sources.packs.dialog.restore == review {
					a.sources.open = false
				}
				return
			}
			if s.profile != preview || !s.canUpload() || !a.settingsView.open || check.tab != a.settingsView.tab || check.query != a.settingsView.query {
				return
			}
			if review != nil && (!a.sources.open || a.sources.packs.dialog.restore != review || a.sources.packs.dialog.mode != "profile-install") {
				return
			}
			switch {
			case ctx.Err() == context.Canceled:
				s.profileNotice = "已取消核对，本机配置未修改。"
			case err != nil || ctx.Err() != nil:
				s.profileNotice = "无法核对云端版本。已保留预览，请检查连接后重新确认。"
				if review != nil {
					a.sources.failed, a.sources.message = true, s.profileNotice
				}
			case !reflect.DeepEqual(fresh, *preview):
				a.showChangedProfile(fresh, review)
			default:
				apply()
			}
		})
	}()
}
