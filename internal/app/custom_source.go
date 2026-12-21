package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/diag"
	"github.com/Markio520/Cloudy-Music/internal/player"
)

// The editor owns a draft. Playback sees only a validated snapshot after its
// file has been replaced successfully. No changes leak out on Cancel.
type sourceSettings struct {
	username, secret         string
	credentials              []libraryLogin
	credentialErr            error
	importing                bool            // file or link preview scoped to the sources page
	initialReady             <-chan struct{} // assigned once before the automation listener starts
	lx                       lxUpdateState
	packs                    packSettings
	config                   customsource.Config
	path                     string
	rev                      int
	runtimeRev               int // Playback changes only, including package-only edits.
	post                     func(func())
	loading, invalid, saving bool

	open, removing, listOpen                 bool
	qualityAdvOpen                           bool
	maintAdvOpen                             bool
	bridgeOpen, bridgeDetails, bridgeUpdates bool
	libPickOpen                              bool
	packOpen                                 map[string]bool
	index                                    int
	draft                                    customsource.SourceConfig
	fields                                   [4]ui.Handle
	message                                  string
	failed                                   bool

	cancel        context.CancelFunc
	checkingDraft bool
	fullCancel    context.CancelFunc
	fullTarget    int
	fullGen       int
	status        map[int]string
}

func (a *app) initSources() {
	s := &a.sources
	s.post = a.post
	path, err := settingsPath()
	if err != nil {
		s.invalid = true
		a.sourcesChanged()
		return
	}
	s.path = filepath.Join(filepath.Dir(path), "custom-sources.json")
	s.credentials, s.credentialErr = readLibraryLogins(s.path)
	if s.credentialErr == nil && len(s.credentials) > 0 {
		s.credentialErr = publishLogins(s.credentials)
	}
	a.loadInitialSources()
}

func readSources(path string) (customsource.Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return customsource.Config{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return customsource.Config{}, err
	}
	return customsource.Parse(b)
}

func (a *app) loadInitialSources() {
	ready := make(chan struct{})
	a.sources.initialReady = ready
	a.loadSources(ready)
}

func (a *app) reloadSources() { a.loadSources(nil) }

func (a *app) loadSources(ready chan struct{}) {
	s := &a.sources
	if s.saving || s.loading {
		if ready != nil {
			close(ready)
		}
		return
	}
	s.packs.stop()
	s.lx.stop()
	store := s.packStore()
	s.loading = true
	path, post := s.path, s.post
	go func() {
		cfg, err := readSources(path)
		if errors.Is(err, os.ErrNotExist) {
			cfg, err = customsource.DefaultConfig(), nil
			cfg.MinKbps, cfg.TimeoutMS, cfg.TotalTimeoutMS = 1, 20000, 30000
		}
		entries, packErr := store.List()
		m, validationErr := customsource.New(withPacks(cfg, entries), diag.Note)
		post(func() {
			if ready != nil {
				defer close(ready)
			}
			s.loading, s.invalid = false, err != nil
			previous := s.runtimeConfig()
			s.packs.entries, s.packs.invalid = entries, packErr != nil
			if s.invalid {
				diag.Note("[customsource] cannot load custom-sources.json")
				s.stopTest()
				s.stopFullTest()
				s.config, s.status, s.packs.entries = customsource.Config{}, nil, nil
				s.rev++
				a.pl.CustomSources.Store(nil)
				a.sourcesChanged()
				return
			}
			if validationErr != nil {
				// Preserve the entries so the listener can repair their addresses.
				cfg.Enabled = false
				m, _ = customsource.New(withPacks(cfg, entries), diag.Note)
				a.say("sources", "音源地址有误，请在音源管理中修改后启用")
			}
			a.publishSourceSnapshot(cfg, m, previous)
			a.schedulePacks()
		})
	}()
}

// Match the enabled source order seen by customsource.New after merging
// packages. Subscription metadata and rollback copies never reach playback.
func playbackConfig(cfg customsource.Config) customsource.Config {
	sources := cfg.Sources
	cfg.Sources = nil
	if cfg.Enabled {
		for _, spec := range sources {
			if spec.Enabled {
				spec.ScriptURL, spec.ScriptAuto, spec.PreviousScript = "", false, ""
				cfg.Sources = append(cfg.Sources, spec)
			}
		}
	}
	return cfg
}

// sourceTopologyConfig isolates the enabled source set, order, endpoints,
// scripts and pack/mapping restrictions from non-interrupting runtime policy
// and diagnostic preferences.
func sourceTopologyConfig(cfg customsource.Config) customsource.Config {
	cfg = playbackConfig(cfg)
	cfg.LogEnabled = false
	cfg.DisableFailover = false
	cfg.TimeoutMS = 0
	cfg.TotalTimeoutMS = 0
	cfg.StrictLossless = false
	cfg.PreferLossy = false
	cfg.PreferHiRes = false
	cfg.MinKbps = 0
	cfg.MinAACKbps = 0
	cfg.RejectUnknown = false
	return cfg
}

func (a *app) publishSources(cfg customsource.Config, m *customsource.Manager) {
	a.publishSourceSnapshot(cfg, m, a.sources.runtimeConfig())
}

func (a *app) publishSourceSnapshot(cfg customsource.Config, m *customsource.Manager, previous customsource.Config) {
	s := &a.sources
	s.stopTest()
	s.config = cfg
	s.config.Sources = slices.Clone(cfg.Sources)
	s.rev++
	s.status = nil
	a.scheduleLX()
	if previous.Version != 0 && (a.pl.CustomSources.Load() == nil) == (m == nil) {
		current := s.runtimeConfig()
		if reflect.DeepEqual(playbackConfig(previous), playbackConfig(current)) {
			return
		}
		if reflect.DeepEqual(sourceTopologyConfig(previous), sourceTopologyConfig(current)) {
			a.pl.CustomSources.Store(m)
			a.pl.SourcesPolicyChanged()
			return
		}
	}
	s.stopFullTest()
	a.pl.CustomSources.Store(m)
	a.sourcesChanged()
}

func (s *sourceSettings) copyConfig() customsource.Config {
	cfg := s.config
	cfg.Sources = slices.Clone(cfg.Sources)
	return cfg
}

func (a *app) saveSources(cfg customsource.Config) {
	a.saveSourceConfig(cfg, "")
}

func writeSources(path string, cfg customsource.Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > 1<<20 {
		return errors.New("source configuration exceeds 1 MiB")
	}
	return writeFileAtomic(path, append(data, '\n'), 0o600)
}

func (a *app) saveSourceConfig(cfg customsource.Config, notice string) {
	a.saveSourceChange(cfg, notice, -1)
}

// Only an explicit toggle may initialize a newly enabled script. Importing,
// moving, disabling and editing unrelated sources never evaluate scripts.
func (a *app) saveSourceChange(cfg customsource.Config, notice string, enabling int) {
	s := &a.sources
	if s.saving || s.invalid || s.loading {
		return
	}
	m, err := customsource.New(withPacks(cfg, s.packs.entries), diag.Note)
	if err != nil {
		a.say("sources", "音源地址有误，请先修改再启用")
		return
	}
	s.stopTest()
	s.saving = true
	logins, update := s.nextLogins(cfg)
	if update && s.credentialErr != nil {
		s.saving = false
		s.message, s.failed = "无法解密原凭据，已保留原文件", true
		return
	}
	previous := s.credentials
	var publishErr error
	path, post := s.path, s.post
	go func() {
		if enabling >= 0 && cfg.Sources[enabling].Type == "lx" {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			err := customsource.CheckSource(ctx, cfg.Sources[enabling], 8000)
			cancel()
			if err != nil {
				post(func() {
					s.saving = false
					s.status = map[int]string{enabling: "脚本初始化失败"}
					a.say("sources", "脚本初始化失败，仍保持停用。请确认脚本支持搜索和播放")
				})
				return
			}
		}
		var err error
		if update {
			err = writeLibraryLogins(path, logins)
		}
		if err == nil {
			err = writeSources(path, cfg)
			if err != nil && update {
				_ = writeLibraryLogins(path, previous)
			}
		}

		if err == nil && update {
			publishErr = publishLogins(logins)
		}
		post(func() {
			s.saving = false
			if err != nil {
				if s.open {
					s.message, s.failed = "保存失败，请检查文件大小和目录写入权限", true
				} else {
					a.say("sources", "保存音源失败，已保留上次的配置")
				}
				return
			}
			if update {
				s.credentials = logins
				if publishErr != nil {
					a.say("sources", "凭据加载失败，请检查系统环境配置")
				}
			}
			s.open = false
			s.username, s.secret = "", ""
			a.publishSources(cfg, m)
			if notice != "" {
				a.say("sources", notice)
			}
		})
	}()
}

func (s *sourceSettings) edit(index int, remove bool) {
	if s.saving {
		return
	}
	s.stopTest()
	s.packs.dialog = packDialog{}
	s.open, s.index, s.removing = true, index, remove
	s.message, s.failed = "", false
	s.fields = [4]ui.Handle{}
	s.username, s.secret = "", ""
	s.draft = customsource.SourceConfig{Type: "http", Enabled: false}
	if index >= 0 {
		s.draft = s.config.Sources[index]
		for _, l := range s.credentials {
			if l.matches(s.draft) {
				s.username = l.Username
				break
			}
		}
	}
}

func (s *sourceSettings) validated() (customsource.SourceConfig, bool) {
	d := s.draft
	d.Name, d.Endpoint = strings.TrimSpace(d.Name), strings.TrimSpace(d.Endpoint)
	d.HealthEndpoint, d.SearchEndpoint = strings.TrimSpace(d.HealthEndpoint), strings.TrimSpace(d.SearchEndpoint)
	if d.Type == "" {
		d.Type = "http"
	}
	switch {
	case d.Name == "":
		s.message = "请填写音源名称"
	case len([]rune(d.Name)) > 48:
		s.message = "音源名称最多 48 个字符"
	case d.Endpoint == "":
		s.message = "请填写解析地址"
	case customsource.ValidateSource(d) != nil:
		s.message = "请使用同一服务的 HTTPS 地址，本机可使用 HTTP"
	default:
		s.failed = false
		return d, true
	}
	s.failed = true
	return d, false
}

func (a *app) saveSourceDraft() {
	a.saveSourceDraftAs(nil)
}

func (a *app) saveSourceDraftAs(enabled *bool) {
	s := &a.sources
	cfg := s.copyConfig()
	i := s.index
	if s.removing {
		cfg.Sources = slices.Delete(cfg.Sources, i, i+1)
		if len(cfg.Sources) == 0 {
			cfg.Enabled = false
		}
	} else {
		d, ok := s.validated()
		if !ok {
			return
		}
		if enabled != nil {
			d.Enabled = *enabled
		}
		if s.secret != "" && (d.Type == "webdav" || d.Type == "navidrome") && strings.TrimSpace(s.username) == "" {
			s.message, s.failed = "请填写用户名", true
			return
		}
		if s.packs.conflict(d, "") {
			s.message, s.failed = "此名称或解析地址已被音源包使用", true
			return
		}
		for j, other := range cfg.Sources {
			if j != i && (strings.EqualFold(d.Name, other.Name) || d.Endpoint == other.Endpoint) {
				s.message, s.failed = "此名称或解析地址已在音源列表中", true
				return
			}
		}
		if i < 0 {
			if d.Enabled && !slices.ContainsFunc(cfg.Sources, func(v customsource.SourceConfig) bool { return v.Enabled }) {
				cfg.Enabled = true
			}
			cfg.Sources = append(cfg.Sources, d)
		} else {
			if d.Enabled && !cfg.Sources[i].Enabled && !slices.ContainsFunc(cfg.Sources, func(v customsource.SourceConfig) bool { return v.Enabled }) {
				cfg.Enabled = true
			}
			cfg.Sources[i] = d
		}
	}
	a.saveSources(cfg)
}

func (s *sourceSettings) stopTest() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.checkingDraft = false
	}
}

func (s *sourceSettings) stopFullTest() {
	s.fullGen++
	if s.fullCancel != nil {
		s.fullCancel()
		s.fullCancel = nil
	}
}

func (s *sourceSettings) cancelFullTest() {
	if s.fullCancel == nil {
		return
	}
	target := s.fullTarget
	s.stopFullTest()
	if s.status == nil {
		s.status = map[int]string{}
	}
	s.status[target] = "已取消解码测试"
}

// A check of the draft never publishes it or sends track information.
// Editing the form or replacing the configuration invalidates late replies.
func (s *sourceSettings) check(index int) {
	specs := s.config.Sources
	draft := s.open
	if draft {
		d, ok := s.validated()
		if !ok {
			return
		}
		specs = []customsource.SourceConfig{d}
		s.message = "正在测试连接…"
	} else {
		s.status = make(map[int]string)
	}
	s.stopTest()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.checkingDraft = draft
	timeout, post := s.config.TimeoutMS, s.post
	var login libraryLogin
	if draft && s.secret != "" {
		login = s.login(specs[0])
	}
	go func() {
		for i, spec := range specs {
			if !draft && (index >= 0 && i != index || index < 0 && !spec.Enabled) {
				continue
			}
			start := time.Now()
			err := checkWithLogin(ctx, spec, timeout, login)
			if ctx.Err() != nil {
				return
			}
			text := fmt.Sprintf("连接正常 · %d ms", max(1, time.Since(start).Milliseconds()))
			if err != nil {
				text = "连接失败"
				if errors.Is(err, context.DeadlineExceeded) {
					text = "连接超时"
				} else if strings.HasPrefix(err.Error(), "HTTP ") {
					text += " · " + err.Error()
				}
			}
			post(func() {
				if ctx.Err() != nil {
					return
				}
				if draft {
					s.message, s.failed = text, err != nil
				} else {
					s.status[i] = text
				}
			})
		}
		post(func() {
			if ctx.Err() == nil {
				s.stopTest()
			}
		})
	}()
}

func (a *app) fullCheckQueries() []string {
	var out []string
	add := func(q string) {
		q = strings.TrimSpace(q)
		if q == "" || len(out) >= 3 || slices.Contains(out, q) {
			return
		}
		out = append(out, q)
	}
	if a.route.page == pageSearch {
		add(a.route.query)
	}
	for _, q := range a.settings.SearchHistory {
		add(q)
		if len(out) >= 2 {
			break
		}
	}
	for _, tr := range a.lib.tracks {
		if tr.Name != "" {
			add(tr.Name)
			break
		}
	}
	add("晴天")
	add("love")
	return out
}

func fullCheckCandidates(tracks []customsource.Track) []customsource.Track {
	const limit = 5
	var preferred, fallback []customsource.Track
	for _, tr := range tracks {
		if tr.DurationMS > 600000 {
			continue
		}
		if tr.DurationMS == 0 || tr.DurationMS >= 30000 {
			preferred = append(preferred, tr)
			if len(preferred) >= limit {
				return preferred
			}
		} else if len(fallback) < limit {
			fallback = append(fallback, tr)
		}
	}
	if len(preferred) > 0 {
		return preferred
	}
	return fallback
}

func (a *app) checkFull(i int) {
	a.checkFullSpec(i, a.sources.config.Sources[i])
}

func (a *app) checkFullSpec(i int, spec customsource.SourceConfig) {
	s := &a.sources
	s.stopFullTest()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	s.fullCancel = cancel
	s.fullTarget = i
	gen := s.fullGen
	if s.status == nil {
		s.status = map[int]string{}
	}
	s.status[i] = "正在检测连接…"
	cfg := s.copyConfig()
	cfg.Enabled = true
	spec.Enabled = true
	cfg.Sources = []customsource.SourceConfig{spec}
	fallbackQueries := a.fullCheckQueries()
	post := s.post
	setStatus := func(text string) {
		if post == nil {
			return
		}
		post(func() {
			if s.fullGen != gen {
				return
			}
			if s.status == nil {
				s.status = map[int]string{}
			}
			s.status[i] = text
		})
	}
	go func() {
		defer cancel()
		msg := "音源配置无效"
		m, err := customsource.New(cfg, nil)
		if err == nil && m != nil {
			checkTimeout := time.Duration(max(cfg.TimeoutMS, 5000)) * time.Millisecond
			checkCtx, checkCancel := context.WithTimeout(ctx, checkTimeout)
			checkErr := m.Check(checkCtx, nil)
			checkCancel()
			connected := checkErr == nil
			if connected {
				setStatus("连接正常 · 正在搜索曲目…")
			}

			tracks, emptyErr := m.Search(ctx, "")
			if len(tracks) == 0 && ctx.Err() == nil {
				for _, q := range fallbackQueries {
					if ctx.Err() != nil {
						break
					}
					found, qErr := m.Search(ctx, q)
					if qErr == nil && len(found) > 0 {
						tracks = found
						break
					}
				}
			}

			switch {
			case ctx.Err() != nil:
			case len(tracks) == 0:
				switch {
				case !connected && checkErr != nil && !strings.Contains(checkErr.Error(), "does not support checks"):
					if errors.Is(checkErr, context.DeadlineExceeded) {
						msg = "连接超时"
					} else {
						msg = "连接失败"
					}
				case emptyErr != nil:
					if connected {
						msg = "连接正常 · 该音源不支持空关键词浏览，请先在搜索中测试"
					} else {
						msg = "该音源不支持空关键词浏览，请先在搜索中测试"
					}
				default:
					if connected {
						msg = "连接正常 · 暂无可测曲目"
					} else {
						msg = "无可测曲目"
					}
				}
			default:
				setStatus("搜索成功 · 正在检测首帧解码…")
				candidates := fullCheckCandidates(tracks)
				if len(candidates) == 0 {
					msg = "搜索成功 · 无可测曲目"
				} else {
					firstFrameOK := false
					passed := false
					for _, tr := range candidates {
						if ctx.Err() != nil {
							break
						}
						_, err := player.CheckFullSourceProgress(ctx, m, tr, func() {
							firstFrameOK = true
							setStatus("首帧可解码 · 正在完整解码…")
						})
						if err == nil {
							passed = true
							break
						}
					}
					switch {
					case passed:
						msg = "完整解码通过"
					case firstFrameOK:
						msg = "首帧可解码 · 完整解码未通过"
					default:
						msg = "搜索成功 · 首帧解码未通过"
					}
				}
			}
		}
		ctxErr := ctx.Err()
		if post == nil {
			return
		}
		post(func() {
			if s.fullGen != gen || errors.Is(ctxErr, context.Canceled) {
				return
			}
			if errors.Is(ctxErr, context.DeadlineExceeded) {
				msg = "解码超时"
			}
			if s.status == nil {
				s.status = map[int]string{}
			}
			s.status[i] = msg
			s.fullCancel = nil
		})
	}()
}
