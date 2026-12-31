//go:build !android

package privatecloud

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func TestNetworkingAndHealthz(t *testing.T) {
	t.Parallel()
	// 1. Non-loopback rejected by default.
	if s, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "0.0.0.0:0", Base: "https://music.example.org"}); err == nil {
		s.Close()
		t.Fatal("expected non-loopback listen to be rejected by default")
	}

	// 2. AllowNonLoopback without explicit https:// Base is rejected.
	for _, badBase := range []string{"", "http://127.0.0.1:19763", "http://music.example.org"} {
		if s, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "0.0.0.0:0", Base: badBase, AllowNonLoopback: true}); err == nil {
			s.Close()
			t.Fatalf("expected AllowNonLoopback with base=%q to be rejected", badBase)
		}
	}

	// 3. AllowNonLoopback with explicit https:// Base succeeds and serves GET /healthz.
	s, err := StartWithOptions(Options{
		Dir:              t.TempDir(),
		Addr:             "0.0.0.0:0",
		Base:             "https://music.example.org",
		AllowNonLoopback: true,
	})
	if err != nil {
		t.Fatalf("AllowNonLoopback start failed: %v", err)
	}
	defer s.Close()
	_, port, err := net.SplitHostPort(s.ListenAddr())
	if err != nil || port == "" || port == "0" {
		t.Fatalf("expected resolved listen port, got %q", s.ListenAddr())
	}
	res, err := http.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz failed: %v", err)
	}
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("healthz unexpected status=%d headers=%v body=%s", res.StatusCode, res.Header, raw)
	}
	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("healthz invalid json: %v", err)
	}
	if payload["status"] != "ok" || payload["version"] != ServerVersion || len(payload) != 2 {
		t.Fatalf("healthz unexpected payload: %v", payload)
	}

	// 4. ::1 loopback allowed by default (skip if IPv6 loopback is unavailable in OS).
	if ln, err := net.Listen("tcp", "[::1]:0"); err == nil {
		_ = ln.Close()
		s6, err := StartWithOptions(Options{Dir: t.TempDir(), Addr: "[::1]:0"})
		if err != nil {
			t.Fatalf("::1 loopback start failed: %v", err)
		}
		defer s6.Close()
		if !strings.HasPrefix(s6.Base, "http://[::1]:") {
			t.Fatalf("unexpected ::1 base: %q", s6.Base)
		}
	}

	// 5. /healthz is blocked (404) under -tunnel.
	ts, err := StartWithOptions(Options{
		Dir:    t.TempDir(),
		Addr:   "127.0.0.1:0",
		Base:   "https://tunnel.example.org",
		Tunnel: true,
	})
	if err != nil {
		t.Fatalf("tunnel start failed: %v", err)
	}
	defer ts.Close()
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req := httptest.NewRequest(method, "/healthz", nil)
		req.Host = "tunnel.example.org"
		w := httptest.NewRecorder()
		ts.http.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("tunnel %s /healthz got %d, want 404", method, w.Code)
		}
	}
}

func TestLocalStatusVersionAndLastSyncAt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", EnableLocalControl: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	st, ok, err := CallLocalStatus(dir)
	if !ok || err != nil {
		t.Fatalf("CallLocalStatus failed: ok=%t err=%v", ok, err)
	}
	if st.Version != ServerVersion {
		t.Fatalf("Version=%q want %q", st.Version, ServerVersion)
	}
	if st.LastSyncAt != "" {
		t.Fatalf("expected empty LastSyncAt before any sync, got %q", st.LastSyncAt)
	}

	link, err := s.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Exchange(t.Context(), Batch{
		Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: "TestList"}},
	}); err != nil {
		t.Fatal(err)
	}

	st, ok, err = CallLocalStatus(dir)
	if !ok || err != nil {
		t.Fatalf("CallLocalStatus after sync failed: ok=%t err=%v", ok, err)
	}
	if st.LastSyncAt == "" {
		t.Fatal("expected non-empty LastSyncAt after sync")
	}
	if _, err := time.Parse(time.RFC3339, st.LastSyncAt); err != nil {
		t.Fatalf("LastSyncAt not RFC3339: %q (%v)", st.LastSyncAt, err)
	}
}

func TestLogStdoutAndBackupLoopErrorLogging(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := StartWithOptions(Options{
		Dir:        dir,
		Addr:       "127.0.0.1:0",
		EnableLogs: true,
		LogStdout:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var buf bytes.Buffer
	s.logger.mu.Lock()
	s.logger.stderr = &buf
	s.logger.mu.Unlock()

	s.logf("probe-event")
	if !strings.Contains(buf.String(), "probe-event") {
		t.Fatalf("LogStdout did not mirror log to stderr writer: %q", buf.String())
	}

	// Trigger a backupLoop tick against a closed/corrupted target path by pointing
	// s.dir to a non-existent directory momentarily on a detached server struct.
	fake := &Server{
		dir:    filepath.Join(dir, "missing-subdir-that-cannot-open"),
		db:     s.db,
		logger: s.logger,
		stopCh: make(chan struct{}),
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		fake.backupLoop(15 * time.Millisecond)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.logger.mu.Lock()
		got := buf.String()
		s.logger.mu.Unlock()
		if strings.Contains(got, "scheduled backup failed:") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	close(fake.stopCh)
	<-done

	s.logger.mu.Lock()
	logged := buf.String()
	s.logger.mu.Unlock()
	if !strings.Contains(logged, "scheduled backup failed:") {
		t.Fatalf("expected backupLoop to log failure, got %q", logged)
	}
}

func TestStateFingerprintProfilesAndAccounts(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	grant, err := s.InviteRegistration()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Register(t.Context(), grant.Link, "fp-user", ID(), "PC")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dev.SaveProfile(t.Context(), Profile{
		Preferences: &Preferences{Appearance: "dark", Motion: "lite"},
	}); err != nil {
		t.Fatal(err)
	}

	fp, err := readStateFingerprint(s.db, "main")
	if err != nil {
		t.Fatal(err)
	}
	if fp.AccountsCount != 1 || fp.AccountsDigest == "" {
		t.Fatalf("expected accounts in fingerprint, got count=%d digest=%q", fp.AccountsCount, fp.AccountsDigest)
	}
	if fp.ProfilesCount != 1 || fp.ProfilesDigest == "" {
		t.Fatalf("expected profiles in fingerprint, got count=%d digest=%q", fp.ProfilesCount, fp.ProfilesDigest)
	}
	bak, err := s.BackupWithRetention(1)
	if err != nil {
		t.Fatalf("hot backup with profiles+accounts failed: %v", err)
	}
	if _, err := VerifyBackup(bak); err != nil {
		t.Fatalf("VerifyBackup failed: %v", err)
	}
}

func TestAccountConcurrentLoginAndRegisterFairness(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetServerDefaults(ServerDefaults{DefaultDeviceLimit: 0, DefaultApprovalMode: ApprovalSelf, DefaultAllowSelfRemove: true, DefaultAllowPassword: true}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	pw1 := ID()
	g1, err := s.InviteRegistration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Register(ctx, g1.Link, "alice", pw1, "A1"); err != nil {
		t.Fatal(err)
	}

	g2, err := s.InviteRegistration()
	if err != nil {
		t.Fatal(err)
	}
	pw2 := ID()

	// Concurrent login + register use separate slots and both succeed.
	var wg sync.WaitGroup
	var errLogin, errReg error
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errLogin = Login(ctx, s.Base, "alice", pw1, "A2")
	}()
	go func() {
		defer wg.Done()
		_, errReg = Register(ctx, g2.Link, "bob", pw2, "B1")
	}()
	wg.Wait()
	if errLogin != nil || errReg != nil {
		t.Fatalf("concurrent login+register failed: login=%v reg=%v", errLogin, errReg)
	}

	// Two concurrent logins wait briefly (up to 500ms) instead of spurious 429.
	var errL1, errL2 error
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errL1 = Login(ctx, s.Base, "alice", pw1, "A3")
	}()
	go func() {
		defer wg.Done()
		_, errL2 = Login(ctx, s.Base, "bob", pw2, "B2")
	}()
	wg.Wait()
	if errL1 != nil || errL2 != nil {
		t.Fatalf("two concurrent logins should both succeed: l1=%v l2=%v", errL1, errL2)
	}
}

func TestAdminWebPhase3Features(t *testing.T) {
	t.Parallel()
	pass := ID()
	s, err := StartWithOptions(Options{
		Dir:               t.TempDir(),
		Addr:              "127.0.0.1:0",
		AdminAddr:         "127.0.0.1:0",
		AdminPasswordHash: HashAdminPassword(pass),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Create 25 extra users (total 26 including admin) to test 20/page pagination.
	for i := 1; i <= 25; i++ {
		if _, err := s.CreateUser(fmt.Sprintf("user-%02d", i)); err != nil {
			t.Fatal(err)
		}
	}

	// Stage a valid signed package to verify metadata rendering.
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	packBytes, err := sourcepack.Sign([]byte(`{"format":1,"id":"meta-pack","version":"2.3.4","minClient":"1.0.0","origin":"https://lib.example","permissions":["network"],"source":{"type":"http","name":"Demo","endpoint":"https://lib.example/resolve"}}`), priv)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.PackageDir(), "meta-pack.cloudysource"), packBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BackupWithRetention(1); err != nil {
		t.Fatal(err)
	}

	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	root := "http://" + s.admin.addr

	// Login page CSS includes mobile gutter fix.
	loginPageRes, err := client.Get(root + "/admin")
	if err != nil {
		t.Fatal(err)
	}
	loginHTML, _ := io.ReadAll(loginPageRes.Body)
	loginPageRes.Body.Close()
	if !strings.Contains(string(loginHTML), ".solo .dlg{width:100%;max-width:400px}") {
		t.Fatal("missing phone sign-in card CSS")
	}

	// Authenticate.
	loginRes, err := client.PostForm(root+"/admin/login", url.Values{"password": {pass}})
	if err != nil || loginRes.StatusCode != http.StatusSeeOther || len(loginRes.Cookies()) != 1 {
		t.Fatalf("login failed: res=%v err=%v", loginRes, err)
	}
	loginRes.Body.Close()
	cookie := loginRes.Cookies()[0]

	get := func(path string, want int) (string, *http.Response) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, root+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(cookie)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("GET %s status=%d want=%d", path, res.StatusCode, want)
		}
		return string(b), res
	}

	// Authenticated GET / redirects to /admin.
	_, rootRes := get("/", http.StatusSeeOther)
	if loc := rootRes.Header.Get("Location"); loc != "/admin" {
		t.Fatalf("GET / Location=%q want /admin", loc)
	}

	// Member list shows page 1 (20 users) with a link to page 2.
	dash, _ := get("/admin/members", http.StatusOK)
	for _, want := range []string{"共 26 位 · 第 1 / 2 页", `href="/admin/users/2"`, "user-19"} {
		if !strings.Contains(dash, want) {
			t.Errorf("members page missing %q", want)
		}
	}
	if strings.Contains(dash, "user-25") {
		t.Error("members page 1 should not include user-25")
	}
	sources, _ := get("/admin/sources", http.StatusOK)
	backups, _ := get("/admin/backups", http.StatusOK)
	if !strings.Contains(sources, "v2.3.4 · 1 个音源") || !strings.Contains(backups, "恢复需在服务器本机操作") {
		t.Error("missing package metadata or restore guidance")
	}

	// Page 2 shows remaining users and back link.
	page2, _ := get("/admin/users/2", http.StatusOK)
	for _, want := range []string{
		"共 26 位 · 第 2 / 2 页",
		`href="/admin/users/1"`,
		"user-25",
	} {
		if !strings.Contains(page2, want) {
			t.Errorf("users page 2 missing %q", want)
		}
	}
	if strings.Contains(page2, "user-01") {
		t.Error("users page 2 should not include user-01")
	}

	// Out-of-range user page returns 404.
	get("/admin/users/99", http.StatusNotFound)
}

func TestMultiUserTwoUsersFourDevicesIsolationAndPairingStress(t *testing.T) {
	t.Parallel()
	s, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()

	alice, err := s.CreateUser("Alice")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := s.CreateUser("Bob")
	if err != nil {
		t.Fatal(err)
	}

	// Pair 2 devices per user (4 devices total), pairing Alice and Bob concurrently.
	pairTwo := func(uid, prefix string) (Device, Device) {
		t.Helper()
		p1, err := s.InviteUser(uid)
		if err != nil {
			t.Fatal(err)
		}
		d1, err := PairNamed(ctx, p1.Link, prefix+"-1")
		if err != nil {
			t.Fatal(err)
		}
		p2, err := s.InviteUser(uid)
		if err != nil {
			t.Fatal(err)
		}
		d2, err := PairNamed(ctx, p2.Link, prefix+"-2")
		if err != nil {
			t.Fatal(err)
		}
		return d1, d2
	}

	var a1, a2, b1, b2 Device
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		a1, a2 = pairTwo(alice.ID, "AliceDev")
	}()
	go func() {
		defer wg.Done()
		b1, b2 = pairTwo(bob.ID, "BobDev")
	}()
	wg.Wait()

	if a1.Library != alice.Library || a2.Library != alice.Library {
		t.Fatal("Alice devices library mismatch")
	}
	if b1.Library != bob.Library || b2.Library != bob.Library || alice.Library == bob.Library {
		t.Fatal("Bob devices library mismatch or collision with Alice")
	}

	// Alice device 1 writes playlist, order, extras, and profile.
	aliceList := ID()
	if _, err := a1.Exchange(ctx, Batch{
		Changes: []Change{
			{ID: ID(), Kind: "create", List: aliceList, Name: "Alice Private"},
			{ID: ID(), Kind: "add", List: aliceList, Song: Song{Source: "demo", Key: "a-song-1", Title: "Alice Song"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a1.ExchangeOrder(ctx, OrderBatch{
		Updates: []OrderUpdate{{ID: ID(), List: aliceList, Songs: []OrderSong{{Source: "demo", Key: "a-song-1"}}}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a1.ExchangeExtras(ctx, ExtrasBatch{
		Items: []ExtraItem{{Kind: "queue", Payload: []byte(`{"songs":[],"index":0}`)}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a1.SaveProfile(ctx, Profile{Preferences: &Preferences{Appearance: "dark", Motion: "lite"}}); err != nil {
		t.Fatal(err)
	}

	// Alice device 2 receives all of Alice's data.
	aPull, err := a2.Exchange(ctx, Batch{})
	if err != nil || len(aPull.Changes) != 2 || aPull.Changes[0].Name != "Alice Private" {
		t.Fatalf("Alice device 2 pull failed: %+v err=%v", aPull, err)
	}
	aOrders, _, err := a2.ExchangeOrder(ctx, OrderBatch{})
	if err != nil || len(aOrders.Records) != 1 || aOrders.Records[0].List != aliceList {
		t.Fatalf("Alice device 2 orders pull failed: %+v err=%v", aOrders, err)
	}
	aProf, err := a2.LoadProfile(ctx)
	if err != nil || aProf.Preferences == nil || aProf.Preferences.Appearance != "dark" {
		t.Fatalf("Alice device 2 profile pull failed: %+v err=%v", aProf, err)
	}

	// Bob's devices see ZERO of Alice's data.
	for i, bd := range []Device{b1, b2} {
		bPull, err := bd.Exchange(ctx, Batch{})
		if err != nil || len(bPull.Changes) != 0 {
			t.Fatalf("Bob device %d leaked Alice changes: %+v err=%v", i+1, bPull, err)
		}
		bOrders, _, err := bd.ExchangeOrder(ctx, OrderBatch{})
		if err != nil || len(bOrders.Records) != 0 {
			t.Fatalf("Bob device %d leaked Alice orders: %+v err=%v", i+1, bOrders, err)
		}
		bExtras, _, err := bd.ExchangeExtras(ctx, ExtrasBatch{})
		if err != nil || len(bExtras.Items) != 0 {
			t.Fatalf("Bob device %d leaked Alice extras: %+v err=%v", i+1, bExtras, err)
		}
		bProf, err := bd.LoadProfile(ctx)
		if err != nil || bProf.Version != 0 {
			t.Fatalf("Bob device %d leaked Alice profile: %+v err=%v", i+1, bProf, err)
		}
	}

	// Bob device 1 writes his own data; Bob device 2 gets it, Alice device 2 does not.
	bobList := ID()
	if _, err := b1.Exchange(ctx, Batch{
		Changes: []Change{{ID: ID(), Kind: "create", List: bobList, Name: "Bob Private"}},
	}); err != nil {
		t.Fatal(err)
	}
	b2Pull, err := b2.Exchange(ctx, Batch{})
	if err != nil || len(b2Pull.Changes) != 1 || b2Pull.Changes[0].Name != "Bob Private" {
		t.Fatalf("Bob device 2 pull failed: %+v err=%v", b2Pull, err)
	}
	a2Again, err := a2.Exchange(ctx, Batch{After: aPull.After})
	if err != nil || len(a2Again.Changes) != 0 {
		t.Fatalf("Alice device 2 leaked Bob changes: %+v err=%v", a2Again, err)
	}
}
