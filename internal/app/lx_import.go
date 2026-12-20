package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/lxhost"
	"github.com/Markio520/Cloudy-Music/internal/lxwire"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

const lxScriptBytes = lxwire.MaxScript

type lxImport struct {
	// Populated only by the player. A script cannot self-subscribe.
	address     string
	subscribe   bool
	update      *lxReplacement
	spec        customsource.SourceConfig
	digest      string
	fixedOrigin bool
}

func lxReview(spec customsource.SourceConfig) *lxImport {
	return &lxImport{spec: spec, digest: fmt.Sprintf("%x", sha256.Sum256([]byte(spec.Script))), fixedOrigin: spec.Endpoint != ""}
}

func safeLXName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 48 && strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) < 0
}

// Read only leading comment metadata. Import never evaluates JavaScript or
// infers permissions from the URL that delivered the file.
func readLXImport(r io.Reader) (*lxImport, error) {
	b, err := io.ReadAll(io.LimitReader(r, lxScriptBytes+1))
	if err != nil || len(b) > lxScriptBytes || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 || len(bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))) == 0 {
		return nil, errors.New("请选择不超过 256 KiB 的 UTF-8 脚本")
	}
	webPage := errors.New("收到网页内容，请使用 JavaScript 脚本文件或直链")
	spec := customsource.SourceConfig{Type: "lx", Script: string(b)}
	block := false
	for line := range strings.SplitSeq(strings.TrimPrefix(spec.Script, "\uFEFF"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !block {
			switch {
			case strings.HasPrefix(line, "<"):
				return nil, webPage
			case strings.HasPrefix(line, "//"):
				line = line[2:]
			case strings.HasPrefix(line, "/*"):
				block = true
				line = line[2:]
			default:
				return lxReview(spec), nil
			}
		}
		stop := false
		if block {
			if head, tail, closed := strings.Cut(line, "*/"); closed {
				line = head
				block = false
				if strings.HasPrefix(strings.TrimSpace(tail), "<") {
					return nil, webPage
				}
				stop = strings.TrimSpace(tail) != ""
			}
		}
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "*"))
		fields := strings.Fields(line)
		if len(fields) > 0 {
			value := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
			switch fields[0] {
			case "@name":
				if safeLXName(value) {
					spec.Name = value
				}
			case "@cloudy-origin":
				if spec.Endpoint != "" || lxhost.ValidateOrigin(value) != nil {
					return nil, errors.New("脚本只能声明一个不含路径、参数和凭据的许可地址")
				}
				spec.Endpoint = value
			}
		}
		if stop {
			break
		}
	}
	return lxReview(spec), nil
}

func fetchLXImport(ctx context.Context, address string, transport http.RoundTripper) (*lxImport, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(address) > 2048 || strings.ContainsAny(address, "?#\\") {
		return nil, errors.New("请填写不含凭据、参数或片段的 HTTPS 直链")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("脚本地址无效")
	}
	origin := u.Scheme + "://" + u.Host
	if transport == nil && lxhost.ValidateOrigin(origin) != nil {
		return nil, errors.New("请使用公网 HTTPS 脚本直链")
	}
	client := lxhost.Client(origin)
	if transport != nil {
		client.Transport = transport
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("下载失败，请检查连接和证书")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("下载失败，请使用不跳转的 HTTPS 直链")
	}
	contentType, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "text/html", "application/xhtml+xml":
		return nil, errors.New("链接返回了网页，请使用 JavaScript 脚本直链")
	}
	return readLXImport(resp.Body)
}

func localLXImport(path string) (*lxImport, error) {
	if !strings.EqualFold(filepath.Ext(path), ".js") {
		return nil, errors.New("请选择 .js 文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("无法打开脚本文件")
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("请选择普通脚本文件")
	}
	return readLXImport(f)
}

func (a *app) previewLX(path string) {
	s := &a.sources
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		a.say("sources", "脚本导入仅支持 Windows x64")
		return
	}
	if s.saving || s.loading || s.invalid || s.packs.invalid {
		return
	}
	remote := s.open && s.packs.dialog.mode == "lx-link"
	address := s.packs.dialog.address
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.saving = true
	s.packs.cancelPreview = cancel
	s.importing = true
	win, post := a.win, s.post
	go func() {
		var review *lxImport
		var err error
		if remote {
			review, err = fetchLXImport(ctx, address, nil)
			if err == nil {
				review.address = strings.TrimSpace(address)
			}
		} else {
			if path == "" {
				paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "导入 LX 脚本", Filters: []mygo.FileFilter{{Name: "JavaScript", Extensions: []string{"js"}}}})
				if e != nil {
					err = errors.New("无法选择脚本文件")
				} else if len(paths) == 1 {
					path = paths[0]
				}
			}
			if path != "" {
				review, err = localLXImport(path)
			}
		}
		post(func() {
			defer cancel()
			s.saving = false
			s.packs.cancelPreview = nil
			s.importing = false
			if !a.settingsView.open || a.settingsView.tab != settingsAccount || ctx.Err() == context.Canceled || remote && !s.open {
				return
			}
			if err != nil {
				if remote {
					s.failed, s.message = true, err.Error()
				} else {
					a.say("sources", err.Error())
				}
				return
			}
			if review != nil {
				s.openPack("lx-review", sourcepack.Preview{})
				s.packs.dialog.lx = review
			}
		})
	}()
}

func (a *app) confirmLX(review *lxImport) {
	s := &a.sources
	if s.saving || s.loading || s.invalid || s.packs.invalid || review == nil {
		return
	}
	spec := review.spec
	spec.Name = strings.TrimSpace(spec.Name)
	spec.Endpoint = strings.TrimSpace(spec.Endpoint)
	spec.Enabled = false
	if review.subscribe && review.address != "" {
		spec.ScriptURL = review.address
		spec.ScriptAuto = true
	}
	s.failed = true
	switch {
	case !safeLXName(spec.Name):
		s.message = "请填写 1 至 48 个字符的名称"
	case spec.Endpoint == "":
		s.message = "请指定唯一允许访问的服务地址"
	case lxhost.ValidateOrigin(spec.Endpoint) != nil || customsource.ValidateSource(spec) != nil:
		s.message = "请检查脚本和许可地址，只填 HTTPS 域名或本机回环地址与端口"
	case manualConflict(s.config, spec) || s.packs.conflict(spec, ""):
		s.message = "已有同名音源或相同许可地址，请先核对"
	default:
		cfg := s.copyConfig()
		cfg.Sources = append(cfg.Sources, spec)
		s.failed, s.message = false, ""
		a.saveSourceConfig(cfg, "已添加 LX 脚本，确认后可在全部音源中启用")
	}
}
