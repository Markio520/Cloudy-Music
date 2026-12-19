package acceptance

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

const testSigner = "VXncwVNH66dLthBo9GCljrj88YZhS6fLmD0LgBs8CbU="
const sampleID = "cloudy-sample-studio"

type rehearsal struct {
	t                                                    *testing.T
	m                                                    *meter
	root, dir, addr, front, base, exe, ctl, old, c3, out string
	server, proxy                                        *serviceProcess
	observer                                             cloud.Device
}

func requireD(t *testing.T, ok bool, msg string) {
	t.Helper()
	if !ok {
		t.Fatal(msg)
	}
}

func putD(t *testing.T, path string, b []byte) {
	t.Helper()
	requireD(t, os.WriteFile(path, b, 0600) == nil, "cannot write temporary fixture")
}

func readD(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	requireD(t, err == nil, "cannot read fixture")
	return b
}

func (r *rehearsal) certificates() {
	t := r.t
	key := func() *ecdsa.PrivateKey {
		k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		requireD(t, e == nil, "test key")
		return k
	}
	ca, leaf := key(), key()
	now := time.Now()
	root := &x509.Certificate{SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour)}
	root.Subject.CommonName = "Temporary D root"
	cert := &x509.Certificate{SerialNumber: big.NewInt(2), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, NotBefore: root.NotBefore, NotAfter: root.NotAfter}
	issue := func(name string, c *x509.Certificate, k *ecdsa.PrivateKey) []byte {
		der, err := x509.CreateCertificate(rand.Reader, c, root, &k.PublicKey, ca)
		requireD(t, err == nil, "test certificate")
		b := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
		putD(t, filepath.Join(r.root, name), b)
		return b
	}
	pool := x509.NewCertPool()
	requireD(t, pool.AppendCertsFromPEM(issue("root.pem", root, ca)), "test trust")
	issue("leaf.pem", cert, leaf)
	der, err := x509.MarshalECPrivateKey(leaf)
	requireD(t, err == nil, "test leaf")
	putD(t, filepath.Join(r.root, "leaf.key"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))
	t.Setenv("GODEBUG", "x509usefallbackroots=1")
	t.Setenv("D_LOCAL_CA", filepath.Join(r.root, "root.pem"))
	x509.SetFallbackRoots(pool)
}

func (r *rehearsal) startProxy() {
	_, p, _ := net.SplitHostPort(r.front)
	_, b, _ := net.SplitHostPort(r.addr)
	cmd := exec.Command(os.Getenv("D_PYTHON"), "-I", "-S", "-B", os.Getenv("D_PROXY"), p, b)
	cmd.Dir = r.root
	f, e := os.OpenFile(filepath.Join(r.out, "routes.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	requireD(r.t, e == nil, "route output")
	defer f.Close()
	cmd.Stdout = f
	r.proxy = r.m.start("proxy", cmd)
	for i := 0; i < 100; i++ {
		c, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", r.front, &tls.Config{MinVersion: tls.VersionTLS12})
		if err == nil {
			c.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	r.t.Fatal("verified TLS not ready")
}

func (r *rehearsal) stopProxy() {
	requireD(r.t, r.proxy.cmd.Process.Kill() == nil, "proxy stop")
	_ = r.m.wait(r.proxy)
	r.proxy = nil
}

func (r *rehearsal) start(exe string, invite bool) string {
	args := []string{"-dir", r.dir, "-listen", r.addr, "-base", r.base, "-backup-interval", "12h", "-backup-keep", "7", "-mem-limit", "10"}
	if invite {
		args = append(args, "-invite")
	}
	role := "cloudyd"
	if exe == r.old {
		role = "B4"
	}
	r.server = r.m.start(role, exec.Command(exe, args...))
	for i := 0; i < 200; i++ {
		time.Sleep(25 * time.Millisecond)
		var ctrl struct {
			PID  int
			Addr string
		}
		b, _ := os.ReadFile(filepath.Join(r.dir, "control.json"))
		if json.Unmarshal(b, &ctrl) != nil || ctrl.PID != r.server.cmd.Process.Pid || !strings.HasPrefix(ctrl.Addr, "127.0.0.1:") {
			continue
		}
		if !invite {
			return ""
		}
		data, _ := os.ReadFile(filepath.Join(r.dir, "invite.txt"))
		if strings.HasPrefix(string(data), r.base+"#") {
			return strings.TrimSpace(string(data))
		}
	}
	r.t.Fatal("server startup")
	return ""
}

func (r *rehearsal) manage(action string, args ...string) string {
	var out bytes.Buffer
	cmd := exec.Command(r.ctl, append([]string{"-dir", r.dir, action}, args...)...)
	cmd.Stdout = &out
	p := r.m.start("ctl"+action, cmd)
	requireD(r.t, r.m.wait(p) == nil, "control command "+action)
	return strings.TrimSpace(out.String())
}

func (r *rehearsal) stop() {
	r.manage("-stop")
	requireD(r.t, r.m.wait(r.server) == nil, "shutdown")
	r.server = nil
}

func (r *rehearsal) nextInvite() string {
	r.stop()
	return r.start(r.exe, true)
}

func (r *rehearsal) devices() []string {
	var res struct{ Devices []string }
	requireD(r.t, json.Unmarshal([]byte(r.manage("-devices")), &res) == nil, "device list")
	return res.Devices
}

func (r *rehearsal) checkTLS(invite string) {
	t := r.t
	for _, cfg := range []*tls.Config{{RootCAs: x509.NewCertPool()}, {ServerName: "wrong.invalid"}} {
		c, err := tls.Dial("tcp", r.front, cfg)
		if c != nil {
			c.Close()
		}
		var failure *tls.CertificateVerificationError
		requireD(t, errors.As(err, &failure), "untrusted root or name accepted")
	}
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	for _, tc := range []struct {
		method, path string
		size, want   int
	}{
		{"GET", "/admin", 0, 405}, {"POST", "/admin/login", 2, 404}, {"POST", "/admin/invite", 2, 404},
		{"POST", "/admin", 2, 404}, {"POST", "/control/status", 2, 404}, {"POST", "/control/backup", 2, 404},
		{"POST", "/control/shutdown", 2, 404}, {"POST", "/v1/sync?x", 2, 404}, {"POST", "/audio", 2, 404},
		{"GET", "/v1/sync", 0, 405}, {"POST", "/v1/sync", 2, 401}, {"POST", "/v1/bridge", 1025, 413},
		{"POST", "/v1/order", 2<<20 + 1, 413}, {"POST", "/v1/sync", 2<<20 + 1, 413}, {"POST", "/v1/extras", 1<<20 + 1, 413},
		{"POST", "/v1/sync", 2 << 20, 401},
	} {
		req, _ := http.NewRequest(tc.method, r.base+tc.path, bytes.NewReader(make([]byte, tc.size)))
		res, err := c.Do(req)
		requireD(t, err == nil, "TLS probe "+tc.path)
		res.Body.Close()
		requireD(t, res.StatusCode == tc.want, fmt.Sprintf("%s expected %d got %d", tc.path, tc.want, res.StatusCode))
	}
	t.Log("TLS verified, unknown CA and wrong name rejected; admin/control/audio/query 404, GET 405, missing auth 401, size boundaries 401/413")
	stock := bootPackagedApp(t, filepath.Join(r.c3, "package", "windows-amd64", "Cloudy Music.exe"), t.TempDir())
	deny := stock.callRaw("cloud_pair", map[string]any{"args": map[string]any{"invite": invite}})
	requireD(t, deny.Error != "" && !stateTrue(stock.call("cloud_state", nil).Extra, "paired") && len(r.devices()) == 0, "stock accepted temporary CA")
	stock.quit()
	var err error
	r.observer, err = cloud.Pair(t.Context(), invite)
	requireD(t, err == nil, "protocol observer pair")
	_, err = cloud.Pair(t.Context(), invite)
	requireD(t, errors.Is(err, cloud.ErrUnauthorized), "invite replay")
	caps, ok, err := r.observer.Capabilities(t.Context())
	requireD(t, ok && err == nil && len(caps) == 2, "capabilities")
	t.Log("C3 stock refused local HTTPS pair; same invite consumed by trusted protocol observer, replay rejected")
}

func (r *rehearsal) verifyBridge() bool {
	d, ctx := r.observer, r.t.Context()
	key, _ := base64.StdEncoding.DecodeString(testSigner)
	items, e := d.BridgeManifests(ctx)
	if e != nil || len(items) != 1 {
		return false
	}
	v, e := bridgecomponent.VerifyTrusted(items[0], key)
	if e != nil {
		return false
	}
	bin, e := d.BridgeBinary(ctx, v.SHA256)
	return e == nil && int64(len(bin)) == v.Size && fmt.Sprintf("%x", sha256.Sum256(bin)) == v.SHA256
}

// Exercise concurrent writes, distribution and the real short-lived online CLI.
func (r *rehearsal) load() {
	t, d, ctx := r.t, r.observer, r.t.Context()
	r.m.stage("load")

	var wg sync.WaitGroup
	var counts [4]int
	until := time.Now().Add(7 * time.Second)
	worker := func(i int, fn func() bool) {
		wg.Go(func() {
			for time.Now().Before(until) {
				if !fn() {
					t.Errorf("load worker %d failed", i)
					return
				}
				counts[i]++
				time.Sleep(40 * time.Millisecond)
			}
		})
	}
	worker(0, func() bool {
		op := cloud.Change{ID: cloud.ID(), List: cloud.ID(), Kind: "create", Name: "synthetic"}
		_, err := d.Exchange(ctx, cloud.Batch{Changes: []cloud.Change{op}})
		return err == nil
	})
	worker(1, func() bool {
		_, ok, e := d.ExchangeOrder(ctx, cloud.OrderBatch{})
		_, ok2, e2 := d.ExchangeExtras(ctx, cloud.ExtrasBatch{})
		return ok && ok2 && e == nil && e2 == nil
	})
	worker(2, func() bool {
		list, e := d.PackageInfos(ctx)
		p, err := d.Package(ctx, sampleID)
		return e == nil && len(list) == 1 && err == nil && p.ID == sampleID
	})
	worker(3, r.verifyBridge)
	for range 6 {
		time.Sleep(850 * time.Millisecond)
		path := r.manage("-backup")
		_, err := os.Stat(path)
		requireD(t, err == nil && filepath.Dir(path) == r.dir, "online snapshot")
	}
	wg.Wait()
	t.Logf("7s TLS load: sync writes=%d order+extras=%d package info+verify=%d signed bridge+digest=%d online backup=6", counts[0], counts[1], counts[2], counts[3])
	requireD(t, slices.Min(counts[:]) >= 2 && !t.Failed(), "insufficient concurrency")
	r.m.stage("idle")
	time.Sleep(3 * time.Second)
}

// Exercise the Windows service binaries and two isolated players behind a real TLS socket.
func TestWindowsHTTPSRehearsal(t *testing.T) {
	c3 := os.Getenv("D_C3")
	if c3 == "" {
		t.Skip("use scripts/server/rehearsal/run.ps1")
	}
	requireD(t, os.Getenv("LIVE") == "" && portClosed("127.0.0.1:18100"), "LIVE or busy sample port")
	t.Setenv("GOMAXPROCS", "2")
	root := t.TempDir()
	bin := filepath.Join(c3, "server", "windows-x64")
	r := &rehearsal{
		t: t, c3: c3, root: root, dir: filepath.Join(root, "data"),
		addr: freePort(t), front: freePort(t), out: os.Getenv("D_OUTPUT"),
		exe: filepath.Join(bin, "cloudyd.exe"), ctl: filepath.Join(bin, "cloudyd-ctl.exe"), old: os.Getenv("D_OLD"),
	}
	for r.addr == r.front {
		r.front = freePort(t)
	}
	r.base = "https://" + r.front
	r.certificates()
	r.m = newMeter(t, filepath.Join(r.out, "samples.csv"))
	requireD(t, os.MkdirAll(filepath.Join(r.dir, "packages"), 0700) == nil, "stage mkdir")
	putD(t, filepath.Join(r.dir, "packages", sampleID+".cloudysource"), readD(t, filepath.Join(c3, "packs", sampleID+"-1.1.0.cloudysource")))
	requireD(t, os.CopyFS(filepath.Join(r.dir, "bridge"), os.DirFS(filepath.Join(c3, "bridge"))) == nil, "stage bridge")
	invite := r.start(r.exe, true)
	r.startProxy()
	t.Logf("loopback only: cloudyd=%s TLS=%s control=dynamic bridge=127.0.0.1:18100", r.addr, r.front)
	r.checkTLS(invite)
	r.clients()
	r.load()
	r.recover()
}

func (r *rehearsal) clients() {
	t := r.t
	r.m.stage("clients")
	boot := func(profile string) *packagedApp {
		a := bootPackagedApp(t, os.Getenv("D_PLAYER"), profile)
		h := a.call("hello", nil)
		requireD(t, h.App != nil && h.App.Isolated && a.call("state", nil).State.Volume == 0, "not isolated or muted")
		return a
	}
	pair := func(app *packagedApp, first bool) {
		link := r.nextInvite()
		s := app.call("cloud_pair", map[string]any{"args": map[string]any{"invite": link}}).Extra
		requireD(t, stateTrue(s, "paired") && stateTrue(s, "pending_bind") && (!first || !stateTrue(s, "auto_sync")), "pending bind")
		if !first {
			time.Sleep(2 * time.Second)
			requireD(t, !hasPlaylist(serverChanges(t, r.observer), "retained"), "uploaded before rebind")
		}
		app.call("cloud_sync", nil)
		s = app.cloudState("bind", 15*time.Second, func(x map[string]any) bool {
			return !stateTrue(x, "pending_bind") && !stateTrue(x, "busy") && !stateTrue(x, "revoked") && x["last_success"] != "" && stateTrue(x, "auto_sync")
		})
		optional := s["extra_sync"].(map[string]any)
		for _, k := range []string{"history", "queue", "progress", "lyric_offset"} {
			requireD(t, optional[k] == false, "extra range enabled")
		}
	}
	importList := func(app *packagedApp, name string) {
		path := filepath.Join(r.root, name+".csv")
		putD(t, path, []byte(importCSV))
		s := app.call("playlist_import_file", map[string]any{"args": map[string]any{"path": path, "auto_match": false}})
		requireD(t, s.Extra["count"] == float64(5), "offline import")
	}
	pa, pb := t.TempDir(), t.TempDir()
	a := boot(pa)
	pair(a, true)
	b := boot(pb)
	pair(b, true)
	ids := r.devices()
	requireD(t, len(ids) == 3, "two clients plus observer")
	t.Log("A and B isolated/muted; first pair pending -> explicit bind -> automatic on, four optional ranges off")
	enableSampleSource(t, a)
	t.Log("A installed disabled v2 pack, selected sample-lossless; trusted bridge 1.3.0 installed stopped then explicitly started")
	r.m.stage("offline")
	r.stopProxy()
	const song = "Cloudy Resonance"
	hit := a.call("search", map[string]any{"query": song + " Cover Ensemble"}).State
	requireD(t, len(hit.SearchResults) > 0 && hit.SearchResults[0].Name == song, "local source search")
	a.call("play_song", map[string]any{"args": map[string]any{"id": hit.SearchResults[0].ID}})
	id := waitCurrentTrack(t, a)
	like := func(on bool) { a.call("set_liked", map[string]any{"enabled": on, "args": map[string]any{"id": id}}) }
	like(true)
	importList(a, "on-air")
	ended := false
	for i := 0; i < 120; i++ {
		st := a.call("state", nil).State
		if end := st.LastEnded; end != nil {
			requireD(t, end.ID == id && end.Key == "1003" && end.Source == "pack-cloudy-sample-studio.sample-lossless", "wrong end event")
			ended = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	requireD(t, ended && portClosed(r.front), "playback with proxy down")
	a.cloudState("offline failure", 15*time.Second, func(s map[string]any) bool {
		return s["last_error"] != "" && !stateTrue(s, "revoked") && !stateTrue(s, "busy")
	})
	t.Log("proxy stopped before search; local sample 1003 ended naturally, cloud sync failed without revocation")
	r.startProxy()
	r.m.stage("retry")
	restored := time.Now()
	waitServer(t, r.observer, "automatic retry", 50*time.Second, func(ch []cloud.Change) bool { return hasLikeChange(ch, song, true) && hasPlaylist(ch, "on-air") })
	t.Logf("A automatically retried after proxy restart in %s", time.Since(restored))
	b.cloudState("B pull", 55*time.Second, func(s map[string]any) bool {
		return containsString(extraStrings(s, "likes"), song) && containsString(extraStrings(s, "playlists"), "on-air")
	})
	b.call("playlist_import_manage", map[string]any{"args": map[string]any{"name": "on-air"}})
	rows := playlistExtraRows(b.playlistState("B imported rows", 10*time.Second, func(x map[string]any) bool { return len(playlistExtraRows(x)) == 5 }))
	requireD(t, rows[0]["title"] == song && rows[2]["title"] == song && rows[4]["title"] == "Nonexistent Song", "playlist identity")
	t.Logf("B automatically pulled like and five rows including duplicate %s after reconnect", time.Since(restored))
	like(false)
	waitServer(t, r.observer, "automatic unlike", 16*time.Second, func(ch []cloud.Change) bool { return hasLikeRemoval(ch, song) })
	a.quit()
	requireD(t, portClosed("127.0.0.1:18100"), "bridge still open")
	b.cloudState("automatic unlike", 50*time.Second, func(s map[string]any) bool { return !containsString(extraStrings(s, "likes"), song) })
	t.Log("A removed like; B automatically pulled deletion")
	r.m.stage("revoke")
	r.manage("-revoke", ids[2])
	denied := b.callRaw("bridge_list", nil)
	requireD(t, strings.Contains(denied.Error, "授权") && stateTrue(b.call("cloud_state", nil).Extra, "revoked"), "revoke not enforced")
	logSize := func() int { return len(readD(t, filepath.Join(r.out, "routes.log"))) }
	before := logSize()
	importList(b, "retained")
	time.Sleep(31 * time.Second)
	b.quit()
	b = boot(pb)
	requireD(t, !stateTrue(b.call("cloud_state", nil).Extra, "paired") && logSize() == before, "revoked polling or restart")
	t.Log("B bridge list denied, local import retained; zero forwarded requests over 31s and restart")
	r.m.stage("repair")
	pair(b, false)
	waitServer(t, r.observer, "retained after rebind", 15*time.Second, func(ch []cloud.Change) bool { return hasPlaylist(ch, "retained") })
	importList(b, "new-after-repair")
	waitServer(t, r.observer, "post-repair auto", 15*time.Second, func(ch []cloud.Change) bool { return hasPlaylist(ch, "new-after-repair") })
	requireD(t, len(r.devices()) == 3 && !slices.Contains(r.devices(), ids[2]), "old grant restored")
	enableSampleSource(t, b)
	b.quit()
	requireD(t, portClosed("127.0.0.1:18100"), "B bridge still open")
	a = boot(pa)
	a.cloudState("A after restart", 50*time.Second, func(s map[string]any) bool {
		return stateTrue(s, "paired") && containsString(extraStrings(s, "playlists"), "new-after-repair") && containsString(extraStrings(s, "playlists"), "retained")
	})
	a.quit()
	t.Log("B re-paired, retained list uploaded only after confirmation, new list automatically synced; signed distribution repeated on B; A restarted and automatically pulled both")
}

func (r *rehearsal) recover() {
	t, ctx, d := r.t, r.t.Context(), r.observer
	r.m.stage("backup")
	// Include a non-empty order vector as well as the clients' import extras.
	_, ok, err := d.ExchangeOrder(ctx, cloud.OrderBatch{Updates: []cloud.OrderUpdate{{ID: cloud.ID(), List: "likes", Songs: []cloud.OrderSong{{Source: "synthetic", Key: "1"}}}}})
	requireD(t, ok && err == nil, "order write")
	state := func() [32]byte {
		ch := serverChanges(t, d)
		orders, ok, e := d.ExchangeOrder(ctx, cloud.OrderBatch{})
		extras, ok2, e2 := d.ExchangeExtras(ctx, cloud.ExtrasBatch{})
		ids := r.devices()
		slices.Sort(ids)
		requireD(t, ok && ok2 && e == nil && e2 == nil && len(orders.Records) > 0 && len(extras.Items) > 0 && len(ids) == 3, "empty restore evidence")
		b, err := json.Marshal([]any{ids, ch, orders, extras})
		requireD(t, err == nil, "state digest")
		return sha256.Sum256(b)
	}
	want := state()
	changes := len(serverChanges(t, d))
	snapshot := r.manage("-backup")
	requireD(t, filepath.Dir(snapshot) == r.dir, "backup location")
	// Preserve distribution files outside the live tree; the DB never includes them.
	archive := filepath.Join(r.root, "archive")
	requireD(t, os.Mkdir(archive, 0700) == nil, "archive")
	saved := filepath.Join(archive, "snapshot.sqlite")
	putD(t, saved, readD(t, snapshot))
	for _, name := range []string{"bridge", "packages"} {
		requireD(t, os.CopyFS(filepath.Join(archive, name), os.DirFS(filepath.Join(r.dir, name))) == nil, "archive distributions")
	}
	// Mutate only the rehearsal library to distinguish a real restore from a restart.
	_, err = d.Exchange(ctx, cloud.Batch{Changes: []cloud.Change{{ID: cloud.ID(), List: cloud.ID(), Kind: "create", Name: "after-backup"}}})
	requireD(t, err == nil && len(serverChanges(t, d)) == changes+1, "post-backup sentinel")
	r.stop()
	r.stopProxy()
	r.m.stage("offline-verify")
	cli := func(success bool, args ...string) string {
		var out bytes.Buffer
		cmd := exec.Command(r.exe, append([]string{"-dir", r.dir}, args...)...)
		cmd.Stdout = &out
		p := r.m.start("offline"+args[0], cmd)
		err := r.m.wait(p)
		requireD(t, (err == nil) == success, "offline "+args[0])
		return out.String()
	}
	corrupt := filepath.Join(archive, "truncated.sqlite")
	putD(t, corrupt, readD(t, saved)[:128])
	cli(false, "-verify-backup", corrupt)
	verify := func(path string, n int) {
		s := cli(true, "-verify-backup", path)
		requireD(t, strings.Contains(s, fmt.Sprintf("integrity=ok library=%s revision=%d devices=3 changes=%d ", d.Library, n, n)), "snapshot identity/count")
	}
	verify(saved, changes)
	requireD(t, strings.HasPrefix(cli(true, "-restore", saved), "PREVIEW"), "preview")
	verify(filepath.Join(r.dir, "server.sqlite"), changes+1)
	requireD(t, strings.HasPrefix(cli(true, "-restore", saved, "-confirm"), "RESTORED"), "restore")
	pre, _ := filepath.Glob(filepath.Join(r.dir, "pre-restore-*.sqlite"))
	requireD(t, len(pre) == 1, "protection copy")
	verify(pre[0], changes+1)
	verify(filepath.Join(r.dir, "server.sqlite"), changes)
	for _, name := range []string{"bridge", "packages"} {
		live := filepath.Join(r.dir, name)
		requireD(t, os.Rename(live, live+".prior") == nil && os.CopyFS(live, os.DirFS(filepath.Join(archive, name))) == nil, "restore distributions")
	}
	t.Logf("truncated snapshot rejected; verified library, 3 grants and %d changes; preview retained sentinel, confirmed restore removed it, protective copy verified", changes)
	r.m.stage("rollback")
	r.startProxy()
	for _, exe := range []string{r.exe, r.old, r.exe} {
		r.start(exe, false)
		requireD(t, state() == want, "state differs on restart/rollback")
		if exe == r.old {
			_, err := d.BridgeManifests(ctx)
			requireD(t, errors.Is(err, cloud.ErrUnsupported), "old distribution capability")
		} else {
			requireD(t, r.verifyBridge(), "restored bridge signature, size or digest")
		}
		_, e := d.Package(ctx, sampleID)
		requireD(t, e == nil, "restored signed package")
		r.stop()
	}
	r.stopProxy()
	t.Log("C3 -> B4 (bridge unsupported) -> C3 verified through HTTPS: grants, all operations, order and extras identical, signed package valid, C3 restored bridge verified")
}
