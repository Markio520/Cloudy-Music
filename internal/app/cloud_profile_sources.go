package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// Keep the selection scoped to the exact preview and pairing. No credentials
// or unsigned URLs are persisted in the dialog or the portable layout.
type profilePackReview struct {
	profile *cloud.Profile
	item    cloud.ProfileSource
	gen     int
}

func profileLayout(p *cloud.Profile) []sourcepack.Layout {
	out := make([]sourcepack.Layout, 0, len(p.Sources))
	for _, src := range p.Sources {
		item := sourcepack.Layout{ID: src.ID, Fingerprint: src.Fingerprint, Off: !src.Enabled}
		for _, c := range src.Children {
			item.Children = append(item.Children, sourcepack.Switch{ID: c.ID, Enabled: src.Enabled && c.Enabled})
		}
		out = append(out, item)
	}
	return out
}

func (a *app) profileSourceRows(k *settingsKit, p *cloud.Profile, blocked bool) {
	entries := a.sources.packs.entries
	matched := 0
	for _, src := range p.Sources {
		i := slices.IndexFunc(entries, func(e sourcepack.Entry) bool { return e.ID == src.ID })
		if i >= 0 {
			if entries[i].Fingerprint == src.Fingerprint {
				matched++
				continue
			}
			k.rowOf(settingRow{label: src.ID, desc: "本机发布者不同，保留本机包并跳过", warn: true}, func() {})
			continue
		}
		k.stateRow(src.ID, "本机缺少", func() {
			if k.button("restore-pack-"+src.ID, "核对并补齐…", nil, blocked, false).Clicked() {
				a.previewProfilePack(&profilePackReview{profile: p, item: src, gen: a.privateCloud.gen})
			}
		})
	}
	k.rowOf(settingRow{label: "恢复音源配置", keep: true, desc: fmt.Sprintf("匹配 %d / %d 个包。合并顺序和停用状态，保留本机停用", matched, len(p.Sources))}, func() {
		k.confirmSafe("restore-layout", "备份并合并", blocked || matched == 0, func() {
			a.confirmBoundProfile(p, nil, func() {
				layout := profileLayout(p)
				a.changePack(func(store sourcepack.Store) error { return store.RestoreLayout(layout) }, "已合并音源顺序和停用状态")
			})
		})
	})
}

func (a *app) profileReviewCurrent(review *profilePackReview) bool {
	c := &a.privateCloud
	return review != nil && review.profile != nil && c.profile == review.profile && c.canUpload() && c.gen == review.gen
}

func (a *app) profilePackProblem(review *profilePackReview, p sourcepack.Preview) string {
	if !a.profileReviewCurrent(review) {
		return "绑定或预览已变化，请重新读取"
	}
	if p.ID != review.item.ID || p.Fingerprint != review.item.Fingerprint {
		return "发布者或包标识与备份不同，无法补齐"
	}
	if slices.ContainsFunc(a.sources.packs.entries, func(e sourcepack.Entry) bool { return e.ID == p.ID }) {
		return "本机已安装同名包，请重新读取"
	}
	return a.sources.packProblem(p)
}

func (a *app) previewProfilePack(review *profilePackReview) {
	s := &a.sources
	if s.saving || s.loading || s.invalid || s.packs.invalid {
		return
	}
	if !a.profileReviewCurrent(review) {
		s.message, s.failed = "绑定或预览已变化，请重新读取", true
		return
	}
	s.openPack("profile-fetch", sourcepack.Preview{})
	s.packs.dialog.restore = review
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	s.packs.cancelPreview = cancel
	s.saving = true
	device, post := a.privateCloud.device, s.post
	go func() {
		remote, err := device.LoadProfile(ctx)
		var p sourcepack.Preview
		var changed bool
		if err == nil {
			if remote.Version != review.profile.Version || !slices.ContainsFunc(remote.Sources, func(src cloud.ProfileSource) bool {
				return src.ID == review.item.ID && src.Fingerprint == review.item.Fingerprint
			}) {
				changed = true
			} else {
				p, err = device.Package(ctx, review.item.ID)
			}
		}
		post(func() {
			defer cancel()
			s.saving = false
			s.packs.cancelPreview = nil
			if !s.open || !a.settingsView.open || ctx.Err() == context.Canceled || s.packs.dialog.restore != review {
				return
			}
			if !a.profileReviewCurrent(review) {
				s.open = false
				return
			}
			if changed {
				a.showChangedProfile(remote, review)
				return
			}
			if err != nil {
				a.noteCloudError(err)
				s.failed = true
				s.message = "未取得有效签名包，请检查共享目录和连接后重试"
				if errors.Is(err, cloud.ErrProfileConflict) {
					s.message = "无法读取新版本。已保留原预览，请重试。"
				}
				if errors.Is(err, cloud.ErrUnauthorized) {
					s.message = "设备授权已失效，请重新配对"
				}
				return
			}
			if msg := a.profilePackProblem(review, p); msg != "" {
				s.message, s.failed = msg, true
				return
			}
			s.openPack("profile-install", p)
			s.packs.dialog.restore = review
		})
	}()
}

func (a *app) confirmProfilePack(review *profilePackReview, p sourcepack.Preview) {
	if msg := a.profilePackProblem(review, p); msg != "" {
		a.sources.message, a.sources.failed = msg, true
		return
	}
	a.confirmBoundProfile(review.profile, review, func() {
		if msg := a.profilePackProblem(review, p); msg != "" {
			a.sources.message, a.sources.failed = msg, true
			return
		}
		layout := profileLayout(review.profile)
		a.changePack(func(store sourcepack.Store) error { return store.RestoreMissing(layout, p) }, "音源包已补齐，确认后可在音源管理启用")
	})
}
