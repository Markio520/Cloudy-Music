package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const defaultBridgeAddr = "127.0.0.1:18100"

type bridgeStatusKind int

const (
	bridgeUnknown bridgeStatusKind = iota
	bridgeStopped
	bridgeRunningExternal
	bridgeRunningManaged
	bridgeWrongService
	bridgeError
)

type cappedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func newCappedBuffer(max int) *cappedBuffer {
	return &cappedBuffer{max: max}
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		return len(p), nil
	}
	remain := b.max - b.buf.Len()
	if remain > 0 {
		if len(p) > remain {
			_, _ = b.buf.Write(p[:remain])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *cappedBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Len()
}

func (b *cappedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type bridgeProc struct {
	mu        sync.Mutex
	cmd       *exec.Cmd
	pid       int
	done      chan struct{}
	run       uint64
	activeGen int
}

type bridgeState struct {
	proc               *bridgeProc
	status             bridgeStatusKind
	addr               string
	version            string
	protocol           string
	detail             string
	checking           bool
	starting           bool
	confirm, technical bool
	pendingPath        string
	pendingSHA         string
	gen                int
	opCancel           context.CancelFunc
	recovering         bool
	recoveries         int
	readyAt            time.Time // when the managed process last became ready
	recoverGen         int
	comp               bridgeComponentState
	post               func(func()) // Test hook; nil dispatches through a.post.
}

func (b *bridgeState) advanceGen() int {
	if b.opCancel != nil {
		b.opCancel()
		b.opCancel = nil
	}
	b.gen++
	p := b.ensureProc()
	p.mu.Lock()
	p.activeGen = b.gen
	p.mu.Unlock()
	return b.gen
}

// bridgeRecoveryDelay is how long an unexpected managed exit waits before the
// verified bridge is started again; tests shorten it.
var bridgeRecoveryDelay = 3 * time.Second

// bridgeMaxRecoveries bounds automatic restarts after an unexpected exit.
const bridgeMaxRecoveries = 2

// bridgeStableRun is how long a bridge must run for an exit to be a new
// incident, with retries of its own.
const bridgeStableRun = time.Minute

func (a *app) postBridge(fn func()) {
	if a.bridge.post != nil {
		a.bridge.post(fn)
		return
	}
	a.post(fn)
}

func (b *bridgeState) ensureProc() *bridgeProc {
	if b.proc == nil {
		b.proc = &bridgeProc{}
	}
	return b.proc
}

// hasManagedBridge reports whether this instance currently holds a child
// process it spawned itself.
func (a *app) hasManagedBridge() bool {
	p := a.bridge.proc
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cmd != nil && p.pid > 0
}

// bridgeHTTP uses an explicit Transport so disableImplicitNetwork() in
// independent mode never blocks explicit loopback bridge health probes.
var bridgeHTTP = &http.Client{
	Transport: &http.Transport{
		Proxy: nil,
	},
	Timeout: 2 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func (a *app) bridgeTargetAddr() string {
	// Prioritize enabled loopback sources (manual then pack children) before disabled fallbacks.
	if a.sources.config.Enabled {
		for _, spec := range a.sources.config.Sources {
			if spec.Enabled {
				if addr := loopbackHostPort(spec.Endpoint); addr != "" {
					return addr
				}
			}
		}
	}
	for _, entry := range a.sources.packs.entries {
		if !entry.Enabled {
			continue
		}
		for _, ch := range entry.Sources {
			if ch.Source.Enabled {
				if addr := loopbackHostPort(ch.Origin); addr != "" {
					return addr
				}
			}
		}
	}
	for _, spec := range a.sources.config.Sources {
		if addr := loopbackHostPort(spec.Endpoint); addr != "" {
			return addr
		}
	}
	for _, entry := range a.sources.packs.entries {
		for _, ch := range entry.Sources {
			if addr := loopbackHostPort(ch.Origin); addr != "" {
				return addr
			}
		}
	}
	return defaultBridgeAddr
}

func loopbackHostPort(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	if h != "127.0.0.1" && h != "localhost" {
		return ""
	}
	port := u.Port()
	if port == "" {
		return ""
	}
	return "127.0.0.1:" + port
}

func (a *app) hasLoopbackBridgeSource() bool {
	for _, spec := range a.sources.config.Sources {
		if spec.Enabled && loopbackHostPort(spec.Endpoint) != "" {
			return true
		}
	}
	for _, entry := range a.sources.packs.entries {
		if !entry.Enabled {
			continue
		}
		for _, ch := range entry.Sources {
			if ch.Source.Enabled && loopbackHostPort(ch.Origin) != "" {
				return true
			}
		}
	}
	return false
}

func verifyBridgeBinary(path string) (string, error) {
	clean := strings.TrimSpace(path)
	if clean == "" {
		return "", errors.New("未选择桥接组件路径")
	}
	info, err := os.Stat(clean)
	if err != nil {
		return "", errors.New("无法访问桥接程序，请检查文件路径和权限")
	}
	const maxBridgeBinarySize = 128 << 20
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxBridgeBinarySize {
		return "", errors.New("桥接程序不是有效的常规可执行文件")
	}
	f, err := os.Open(clean)
	if err != nil {
		return "", errors.New("无法打开桥接程序，请检查文件读取权限")
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxBridgeBinarySize+1))
	if err != nil {
		return "", errors.New("读取桥接程序失败，请检查文件权限后重试")
	}
	if n > maxBridgeBinarySize {
		return "", errors.New("桥接程序体积超过上限（128 MB）")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func probeBridgeHealth(ctx context.Context, addr string) (bridgeStatusKind, string, string, string) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		return bridgeError, "", "", "仅允许连接本机 127.0.0.1 桥接地址"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/health", nil)
	if err != nil {
		return bridgeError, "", "", "桥接地址格式无效"
	}
	connected := false
	req = req.WithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected = true },
	}))
	res, err := bridgeHTTP.Do(req)
	if err != nil && connected && !errors.Is(ctx.Err(), context.Canceled) {
		return bridgeWrongService, "", "", fmt.Sprintf("端口 %s 可能已被其他程序占用（已连接但没有正常回应）", addr)
	}
	if err != nil {
		return bridgeStopped, "", "", "未运行"
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNoContent || res.Header.Get("X-Cloudy-Bridge") != "cloudy-sources-bridge" {
		return bridgeWrongService, "", "", fmt.Sprintf("端口 %s 已被其他服务占用（状态 %d）", addr, res.StatusCode)
	}
	ver := res.Header.Get("X-Cloudy-Bridge-Version")
	proto := res.Header.Get("X-Cloudy-Bridge-Protocol")
	if proto != "" && proto != "http-v1" {
		return bridgeWrongService, ver, proto, "桥接协议版本不兼容: " + proto
	}
	infoReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/bridge-info", nil)
	if err == nil {
		if infoRes, err := bridgeHTTP.Do(infoReq); err == nil {
			defer infoRes.Body.Close()
			if infoRes.StatusCode == http.StatusOK {
				const maxInfoSize = 32 << 10
				if raw, rErr := io.ReadAll(io.LimitReader(infoRes.Body, maxInfoSize+1)); rErr == nil && len(raw) <= maxInfoSize {
					var info struct {
						Component string `json:"component"`
						Version   string `json:"version"`
						Protocol  string `json:"protocol"`
					}
					if json.Unmarshal(raw, &info) == nil && info.Component == "cloudy-sources-bridge" {
						ver, proto = info.Version, info.Protocol
					}
				}
			}
		}
	}
	if proto != "" && proto != "http-v1" {
		return bridgeWrongService, ver, proto, "桥接协议版本不兼容: " + proto
	}
	return bridgeRunningExternal, ver, proto, "运行中"
}

func (a *app) checkBridgeStatus() {
	b := &a.bridge
	if b.checking || b.starting {
		return
	}
	addr := a.bridgeTargetAddr()
	b.checking = true
	b.addr = addr
	gen := b.advanceGen()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	b.opCancel = cancel
	go func() {
		defer cancel()
		status, ver, proto, detail := probeBridgeHealth(ctx, addr)
		a.postBridge(func() {
			if gen != a.bridge.gen {
				return
			}
			b.checking = false
			b.opCancel = nil
			p := b.ensureProc()
			p.mu.Lock()
			managed := p.cmd != nil && p.pid > 0
			p.mu.Unlock()
			if status == bridgeRunningExternal && managed {
				status = bridgeRunningManaged
				detail = "运行中（本程序按需启动）"
			} else if status == bridgeRunningExternal {
				detail = "运行中（外部实例）"
			}
			b.status, b.version, b.protocol, b.detail = status, ver, proto, detail
		})
	}()
}

func bridgeBinaryDisplayName() string {
	if runtime.GOOS == "windows" {
		return "cloudy-sources-bridge.exe"
	}
	return "cloudy-sources-bridge"
}

func (a *app) pickBridgeBinary() {
	win := a.win
	opts := mygo.OpenDialogOptions{
		Parent: win,
		Title:  "选择独立桥接组件 " + bridgeBinaryDisplayName(),
	}
	if runtime.GOOS == "windows" {
		opts.Filters = []mygo.FileFilter{{
			Name:       "可执行程序",
			Extensions: []string{"exe"},
		}}
	}
	go func() {
		paths, err := mygo.Dialog.Open(opts)
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		sum, err := verifyBridgeBinary(path)
		a.post(func() {
			if err != nil {
				a.say("bridge", err.Error())
				return
			}
			a.stopManagedBridge()
			a.settings.BridgePath = path
			a.settings.BridgeSHA256 = ""
			a.settings.BridgeComponentVersion = ""
			a.settings.BridgePrevPath, a.settings.BridgePrevVersion, a.settings.BridgePrevSHA256 = "", "", ""
			a.settings.BridgeAutoStart = false
			a.settings.save()
			a.bridge.pendingPath = path
			a.bridge.pendingSHA = sum
			a.bridge.addr = a.bridgeTargetAddr()
			a.bridge.confirm = true
			a.bridge.technical = false
		})
	}()
}

func (a *app) requestBridgeStart() {
	b := &a.bridge
	if b.starting || b.checking {
		return
	}
	if a.settings.BridgePath == "" {
		a.say("bridge", "请先选择本机 "+bridgeBinaryDisplayName())
		return
	}
	b.recovering, b.recoveries = false, 0
	b.recoverGen++
	path := a.settings.BridgePath
	if b.pendingPath == path && b.pendingSHA != "" {
		b.addr = a.bridgeTargetAddr()
		b.confirm = true
		return
	}
	b.checking = true
	gen := b.advanceGen()
	go func() {
		sum, err := verifyBridgeBinary(path)
		a.postBridge(func() {
			if gen != b.gen {
				return
			}
			b.checking = false
			if a.settings.BridgePath != path {
				return
			}
			if err != nil {
				b.status, b.detail = bridgeError, err.Error()
				a.say("bridge", b.detail)
				return
			}
			b.pendingPath, b.pendingSHA, b.addr = path, sum, a.bridgeTargetAddr()
			b.confirm, b.technical = true, false
		})
	}()
}

// maybeAutoStartBridge starts the already-authorized bridge binary on demand
// ONLY when BridgeAutoStart is enabled and the current binary's full SHA-256
// matches the previously user-confirmed BridgeSHA256.
func (a *app) maybeAutoStartBridge() {
	b := &a.bridge
	if b.starting || b.checking || !a.settings.BridgeAutoStart {
		return
	}
	if a.settings.BridgePath == "" || a.settings.BridgeSHA256 == "" {
		return
	}
	a.launchVerifiedBridge(a.settings.BridgePath, a.settings.BridgeSHA256)
}

func (a *app) startManagedBridgeConfirmed() {
	b := &a.bridge
	b.confirm = false
	if b.starting {
		return
	}
	binPath := a.settings.BridgePath
	if binPath == "" || b.pendingPath == "" || binPath != b.pendingPath || b.pendingSHA == "" {
		b.status, b.detail = bridgeError, "桥接程序路径已变更，请重新检查并确认完整指纹"
		a.say("bridge", b.detail)
		return
	}
	a.launchVerifiedBridge(binPath, b.pendingSHA)
}

func (a *app) launchVerifiedBridge(binPath, expectedSHA string) {
	b := &a.bridge
	if b.starting {
		return
	}
	addr := a.bridgeTargetAddr()
	lrclib := a.settings.BridgeLRCLIB
	b.starting = true
	b.addr = addr
	gen := b.advanceGen()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	b.opCancel = cancel
	p := b.ensureProc()

	go func() {
		defer cancel()

		curStatus, ver, proto, detail := probeBridgeHealth(ctx, addr)
		if curStatus == bridgeRunningExternal {
			a.postBridge(func() {
				if gen != a.bridge.gen {
					return
				}
				b.starting = false
				b.opCancel = nil
				b.recovering, b.recoveries = false, 0
				b.recoverGen++
				b.status, b.version, b.protocol, b.detail = bridgeRunningExternal, ver, proto, "运行中（外部实例）"
				a.say("bridge", "桥接组件已在运行")
			})
			return
		}
		if curStatus == bridgeWrongService {
			a.postBridge(func() {
				if gen != a.bridge.gen {
					return
				}
				b.starting = false
				b.opCancel = nil
				b.recovering, b.recoveries = false, 0
				b.recoverGen++
				b.status, b.detail = bridgeWrongService, detail
				a.say("bridge", detail)
			})
			return
		}

		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			dir = filepath.Dir(binPath)
		}
		sampleDir := filepath.Join(filepath.Dir(binPath), "samples", "media")
		indexFile := filepath.Join(dir, "bridge-keys.json")
		args := []string{"-listen", addr, "-sample-dir", sampleDir, "-index-file", indexFile}
		if lrclib {
			args = append(args, "-lrclib=true")
		}
		cmd := exec.Command(binPath, args...)
		cmd.Env = childEnvironment()
		hideBridgeWindow(cmd)
		stderr := newCappedBuffer(8 << 10)
		cmd.Stderr = stderr
		// The preview fingerprint is cached. Never trust that cache for execution.
		actual, verifyErr := verifyBridgeBinary(binPath)
		if verifyErr != nil || actual != expectedSHA {
			a.postBridge(func() {
				if gen != b.gen {
					return
				}
				b.starting, b.recovering = false, false
				b.opCancel = nil
				b.status, b.detail = bridgeError, "启动前指纹校验失败，已拒绝启动，请重新选择程序"
				b.pendingPath, b.pendingSHA = "", ""
				if a.settings.BridgePath == binPath {
					a.settings.BridgeAutoStart = false
					a.settings.BridgeSHA256 = ""
					a.settings.save()
				}
				a.say("bridge", b.detail)
			})
			return
		}
		// Abort before spawning if this launch was already superseded or stopped.
		p.mu.Lock()
		staleBeforeStart := p.activeGen != gen || ctx.Err() != nil
		p.mu.Unlock()
		if staleBeforeStart {
			return
		}
		if err := cmd.Start(); err != nil {
			a.postBridge(func() {
				if gen != a.bridge.gen {
					return
				}
				b.starting = false
				b.opCancel = nil
				b.status, b.detail = bridgeError, "启动桥接程序失败，请检查可执行权限或安全软件拦截"
				a.say("bridge", b.detail)
				if b.recovering {
					a.scheduleBridgeRecovery()
				}
			})
			return
		}
		pid := cmd.Process.Pid
		done := make(chan struct{})
		var waitErr error
		go func() {
			waitErr = cmd.Wait()
			close(done)
		}()

		// Re-check generation right after Start under lock; kill orphan immediately if superseded.
		p.mu.Lock()
		if p.activeGen != gen || ctx.Err() != nil {
			p.mu.Unlock()
			_ = cmd.Process.Kill()
			<-done
			return
		}
		p.cmd, p.pid, p.done = cmd, pid, done
		p.run++
		run := p.run
		p.mu.Unlock()

		a.postBridge(func() {
			if gen == b.gen && a.settings.BridgePath == binPath && a.settings.BridgeSHA256 != expectedSHA {
				a.settings.BridgeSHA256 = expectedSHA
				a.settings.save()
			}
		})

		clearProc := func() {
			p.mu.Lock()
			if p.run == run && p.pid == pid {
				p.cmd, p.pid, p.done = nil, 0, nil
			}
			p.mu.Unlock()
		}
		earlyExit := func() {
			clearProc()
			msg := "桥接程序提前退出"
			if waitErr != nil && stderr.Len() > 0 {
				msg += "：" + strings.TrimSpace(stderr.String())
			}
			a.postBridge(func() {
				if gen != a.bridge.gen {
					return
				}
				b.starting = false
				b.opCancel = nil
				b.status, b.detail = bridgeError, msg
				a.say("bridge", "启动桥接组件失败")
				if b.recovering {
					a.scheduleBridgeRecovery()
				}
			})
		}

		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case <-done:
				earlyExit()
				return
			case <-ctx.Done():
				_ = cmd.Process.Kill()
				<-done
				clearProc()
				a.postBridge(func() {
					if gen != a.bridge.gen {
						return
					}
					b.starting = false
					b.opCancel = nil
					b.status, b.detail = bridgeError, "等待桥接组件就绪超时"
					a.say("bridge", b.detail)
					if b.recovering {
						a.scheduleBridgeRecovery()
					}
				})
				return
			default:
			}
			st, v, pr, _ := probeBridgeHealth(ctx, addr)
			if st == bridgeRunningExternal {
				select {
				case <-done:
					earlyExit()
					return
				default:
				}
				a.postBridge(func() {
					if gen != a.bridge.gen {
						return
					}
					p.mu.Lock()
					alive := p.run == run && p.pid == pid
					p.mu.Unlock()
					b.starting = false
					b.opCancel = nil
					if !alive {
						b.status, b.detail = bridgeStopped, "桥接程序已退出"
						if b.recovering {
							a.scheduleBridgeRecovery()
						}
						return
					}
					a.managedBridgeReady(v, pr)
				})
				a.watchManagedBridge(gen, p, run, pid, done)
				return
			}
			if st == bridgeWrongService {
				_ = cmd.Process.Kill()
				<-done
				clearProc()
				a.postBridge(func() {
					if gen != a.bridge.gen {
						return
					}
					b.starting = false
					b.opCancel = nil
					b.recovering, b.recoveries = false, 0
					b.recoverGen++
					b.status, b.detail = bridgeWrongService, "端口被其他程序占用"
					a.say("bridge", b.detail)
				})
				return
			}
			time.Sleep(120 * time.Millisecond)
		}
		_ = cmd.Process.Kill()
		<-done
		clearProc()
		a.postBridge(func() {
			if gen != a.bridge.gen {
				return
			}
			b.starting = false
			b.opCancel = nil
			b.status, b.detail = bridgeError, "等待桥接组件就绪超时"
			a.say("bridge", b.detail)
			if b.recovering {
				a.scheduleBridgeRecovery()
			}
		})
	}()
}

// watchManagedBridge keeps observing a managed process after startup so a
// later exit or crash clears the stale handle and returns the UI to stopped.
func (a *app) watchManagedBridge(gen int, p *bridgeProc, run uint64, pid int, done <-chan struct{}) {
	go func() {
		<-done
		a.postBridge(func() {
			p.mu.Lock()
			current := p.run == run && p.pid == pid
			if current {
				p.cmd, p.pid, p.done = nil, 0, nil
				p.run++
			}
			p.mu.Unlock()
			if !current {
				return
			}
			if gen != a.bridge.gen && a.bridge.starting {
				return
			}
			a.managedBridgeExited()
		})
	}()
}

// managedBridgeReady notes that the started process answers. The retries
// made so far still count until it has run for bridgeStableRun: a bridge that
// starts well and crashes soon after must not be restarted for ever.
func (a *app) managedBridgeReady(version, protocol string) {
	b := &a.bridge
	b.recovering, b.readyAt = false, time.Now()
	b.recoverGen++
	b.status, b.version, b.protocol, b.detail = bridgeRunningManaged, version, protocol, "运行中（本程序按需启动）"
	a.say("bridge", "桥接组件已就绪")
}

// managedBridgeExited restarts a process that ended unasked, within limits.
func (a *app) managedBridgeExited() {
	b := &a.bridge
	if time.Since(b.readyAt) >= bridgeStableRun {
		b.recoveries = 0
	}
	b.status, b.detail = bridgeStopped, "桥接程序已退出"
	a.scheduleBridgeRecovery()
}

// scheduleBridgeRecovery retries the verified bridge after an unexpected exit
// (not a user stop) only when auto start is on, the binary still matches the
// confirmed digest and at most two retries were made.
func (a *app) scheduleBridgeRecovery() {
	b := &a.bridge
	s := &a.settings
	if !s.BridgeAutoStart || s.BridgePath == "" || s.BridgeSHA256 == "" {
		b.recovering, b.recoveries = false, 0
		return
	}
	if b.recoveries >= bridgeMaxRecoveries {
		b.recovering, b.recoveries = false, 0
		b.recoverGen++
		b.status, b.detail = bridgeStopped, "桥接程序多次异常退出，自动恢复已停止，请检查后手动启动"
		a.say("bridge", b.detail)
		return
	}
	b.recoveries++
	b.recovering = true
	b.status, b.detail = bridgeStopped, "桥接程序异常退出，正在恢复…"
	gen := b.recoverGen
	delay := bridgeRecoveryDelay
	if delay <= 0 {
		delay = time.Millisecond
	}
	time.AfterFunc(delay, func() {
		a.postBridge(func() {
			if gen != a.bridge.recoverGen || !a.bridge.recovering || a.bridge.starting {
				return
			}
			if !a.settings.BridgeAutoStart || a.settings.BridgePath == "" || a.settings.BridgeSHA256 == "" {
				a.bridge.recovering, a.bridge.recoveries = false, 0
				a.bridge.status, a.bridge.detail = bridgeStopped, "桥接程序已退出"
				return
			}
			a.launchVerifiedBridge(a.settings.BridgePath, a.settings.BridgeSHA256)
		})
	})
}

// stopManagedBridge terminates ONLY the child process spawned by this Cloudy instance.
func (a *app) stopManagedBridge() {
	b := &a.bridge
	b.advanceGen()
	b.recoverGen++
	b.checking, b.starting = false, false
	b.recovering, b.recoveries = false, 0
	p := b.ensureProc()
	p.mu.Lock()
	cmd, pid, done := p.cmd, p.pid, p.done
	p.cmd, p.pid, p.done = nil, 0, nil
	p.run++
	p.mu.Unlock()
	stopped := cmd != nil && cmd.Process != nil && pid > 0 && cmd.Process.Pid == pid
	if stopped {
		_ = cmd.Process.Kill()
		if done != nil {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		}
	}
	if !stopped && b.status == bridgeRunningExternal {
		// An external instance was not spawned here: never report it stopped.
		return
	}
	b.status, b.detail = bridgeStopped, "已停止"
}

func (a *app) bridgeInnerRows(k *settingsKit) {
	b, s := &a.bridge, &a.settings
	status := "未配置"
	if s.BridgePath != "" {
		status = "未启动"
	}
	switch b.status {
	case bridgeRunningManaged:
		status = "运行中"
	case bridgeRunningExternal:
		status = "由其他程序运行"
	case bridgeStopped:
		status = "已停止"
	case bridgeWrongService:
		status = "端口被占用"
	case bridgeError:
		status = "启动异常"
	}
	if b.version != "" {
		status += " · v" + b.version
	}
	if b.checking {
		status = "正在检测…"
	} else if b.starting {
		status = "正在启动…"
	}
	busy := b.checking || b.starting || b.comp.downloading
	k.stateRow("运行状态", status, func() {
		switch {
		case b.status == bridgeRunningManaged:
			if k.button("bridge-stop", "停止", nil, busy, false).Clicked() {
				a.stopManagedBridge()
				a.say("bridge", "已停止本机辅助程序")
			}
		case b.status == bridgeRunningExternal || b.status == bridgeWrongService:
			if k.button("bridge-check", "重新检测", nil, busy, false).Clicked() {
				a.checkBridgeStatus()
			}
		case s.BridgePath != "":
			if k.button("bridge-start", "启动…", nil, busy, false).Clicked() {
				a.requestBridgeStart()
			}
		default:
			if k.button("bridge-pick", "选择程序…", nil, busy, false).Clicked() {
				a.pickBridgeBinary()
			}
		}
	})
	if b.status == bridgeWrongService || b.status == bridgeError {
		k.rowOf(settingRow{label: "连接提示", desc: b.detail, warn: true}, func() {})
	}
	if s.BridgePath != "" {
		k.row("需要时自动启动", "仅启动指纹与上次授权一致的辅助程序", func() {
			k.toggle("bridge-autostart", "需要时自动启动", &s.BridgeAutoStart, busy || s.BridgeSHA256 == "", nil)
		})
		k.row("启用音源时检查连接", "启用依赖本机服务的音源时检查辅助程序", func() {
			k.toggle("bridge-prompt", "启用音源时检查连接", &s.BridgeAutoPrompt, busy, nil)
		})
		k.row("辅助匹配歌词", "下次启动辅助程序时使用 LRCLIB", func() {
			k.toggle("bridge-lrclib", "辅助匹配歌词", &s.BridgeLRCLIB, busy, nil)
		})
		k.cloudSection("bridge-details", "程序与授权详情", &a.sources.bridgeDetails, func() {
			k.row("程序位置", s.BridgePath, func() {
				k.actionMenu("bridge-path", "桥接程序", filepath.Base(s.BridgePath), []string{"检测状态", "更换程序…", "清除路径"}, true, func(i int) {
					if busy {
						return
					}
					switch i {
					case 0:
						a.checkBridgeStatus()
					case 1:
						a.pickBridgeBinary()
					case 2:
						a.stopManagedBridge()
						b.pendingPath, b.pendingSHA, b.confirm = "", "", false
						s.BridgePath, s.BridgeSHA256, s.BridgeComponentVersion = "", "", ""
						s.BridgePrevPath, s.BridgePrevVersion, s.BridgePrevSHA256 = "", "", ""
						s.BridgeAutoStart = false
						s.save()
					}
				})
			})
			if s.BridgeSHA256 != "" {
				k.block("已授权 SHA-256 "+s.BridgeSHA256, func() {
					c := k.context()
					ui.Column(c).Padding(10, 16).Gap(7).Children(func() {
						ui.Text(c, "已授权程序指纹 · SHA-256").FontSize(12.5).TextColor(k.ink.muted)
						fingerprintBlock(c, k.ink, s.BridgeSHA256)
					})
				})
			}
		})
	}
	_, keyErr := bridgeTrustedPublicKey()
	available := keyErr == nil && a.privateCloud.canUpload()
	if available || s.BridgeComponentVersion != "" {
		k.cloudSection("bridge-updates", "安装与更新", &a.sources.bridgeUpdates, func() {
			if s.BridgeComponentVersion != "" {
				k.stateRow("已安装组件", "v"+s.BridgeComponentVersion, func() {})
			}
			if available {
				a.bridgeComponentInnerRows(k)
			}
			a.bridgeLocalMaintenance(k)
		})
	}
}

func (a *app) bridgeConfirmDialog(c *ui.Context) {
	b := &a.bridge
	if !a.settingsView.open {
		b.confirm = false
	}
	a.dialog(c, "bridge-confirm", 0.3, &b.confirm, func(panel ui.Element) {
		ink := a.inkOn(false)
		w, _ := c.Size()
		panel.Width(min(500, w-40)).TextColor(ink.text).Label("确认启动桥接组件")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "按需启动本机桥接组件？", "仅监听本机回环地址，退出 Cloudy 时将自动停止本次启动的实例。", func() { b.confirm = false })
			dialogBody(c).Padding(4, 28).Gap(6).Children(func() {
				ui.Text(c, "程序路径："+b.pendingPath).FontSize(12.5).LineHeight(1.4)
				ui.Text(c, "监听地址："+b.addr).FontSize(12.5).TextColor(ink.muted)
				if settingButton(c.Key("technical"), ink, "查看技术详情", nil, false, false).Clicked() {
					b.technical = !b.technical
				}
				if b.technical && b.pendingSHA != "" {
					ui.Text(c, "完整 SHA-256：").FontSize(12).TextColor(ink.muted)
					fingerprintBlock(c, ink, b.pendingSHA)
				}
			})
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					b.confirm = false
				}
				if primaryButton(c.Key("confirm"), "确认启动", nil, a.pal, b.starting).Clicked() {
					a.startManagedBridgeConfirmed()
				}
			})
		})
	})
}
