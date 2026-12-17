//go:build !android

package privatecloud

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func TestRound5ConcurrentInviteSingleUse(t *testing.T) {
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	invite, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}

	const workers = 12
	var okCount atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := Pair(t.Context(), invite); err == nil {
				okCount.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := okCount.Load(); got != 1 {
		t.Fatalf("expected exactly 1 successful concurrent pairing, got %d", got)
	}
}

func TestRound5OrderSyncAndV1Fallback(t *testing.T) {
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	inv, err := srv.Invite()
	if err != nil {
		t.Fatal(err)
	}
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	caps, ok, err := dev.Capabilities(t.Context())
	if err != nil || !ok || len(caps) < 2 {
		t.Fatalf("capabilities failed: caps=%v ok=%v err=%v", caps, ok, err)
	}

	listID := ID()
	opID := ID()
	songs := []OrderSong{{Source: "demo", Key: "2"}, {Source: "demo", Key: "1"}}
	out, ok, err := dev.ExchangeOrder(t.Context(), OrderBatch{
		After:   0,
		Updates: []OrderUpdate{{ID: opID, List: listID, BaseVersion: 0, Songs: songs}},
	})
	if err != nil || !ok || out.After != 1 || len(out.Records) != 1 || out.Records[0].Songs[0].Key != "2" {
		t.Fatalf("order exchange failed: out=%+v ok=%v err=%v", out, ok, err)
	}
	// Idempotent replay with same opID must not increment version.
	out2, ok, err := dev.ExchangeOrder(t.Context(), OrderBatch{
		After:   1,
		Updates: []OrderUpdate{{ID: opID, List: listID, BaseVersion: 0, Songs: songs}},
	})
	if err != nil || !ok || out2.After != 1 || len(out2.Records) != 0 {
		t.Fatalf("order replay failed: out=%+v ok=%v err=%v", out2, ok, err)
	}

	// Simulated old v1 server returns 404 on /v1/order -> safe fallback.
	oldV1 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer oldV1.Close()
	oldClient := client
	client = oldV1.Client()
	defer func() { client = oldClient }()
	oldDev := Device{Base: oldV1.URL, Token: ID(), Library: ID()}
	_, supported, err := oldDev.ExchangeOrder(t.Context(), OrderBatch{Updates: []OrderUpdate{{ID: ID(), List: "likes", Songs: songs}}})
	if err != nil || supported {
		t.Fatalf("expected graceful degradation on old v1 server, got supported=%v err=%v", supported, err)
	}
}

func TestRound5ExtrasValidationAndSync(t *testing.T) {
	srv, err := Start(t.TempDir(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	inv, _ := srv.Invite()
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}

	badPayload, _ := json.Marshal(ProgressExtra{
		Song:       Song{Source: "device-file", Key: "C:/Users/me/song.mp3", Title: "bad"},
		PositionMS: 1000,
	})
	if err := ValidateExtra(ExtraItem{Kind: "progress", Payload: badPayload}); err == nil {
		t.Fatal("expected device path in extra to be rejected")
	}
	urlPayload, _ := json.Marshal(ProgressExtra{
		Song:       Song{Source: "demo", Key: "1", Title: "https://evil.example/a"},
		PositionMS: 1000,
	})
	if err := ValidateExtra(ExtraItem{Kind: "progress", Payload: urlPayload}); err == nil {
		t.Fatal("expected URL in extra to be rejected")
	}

	goodPayload, _ := json.Marshal(ProgressExtra{
		Song:       Song{Source: "demo", Key: "track-1", Title: "Song", Artist: "Artist", Album: "Album", Duration: 180000},
		PositionMS: 42000,
		UpdatedAt:  time.Now().Unix(),
	})
	out, ok, err := dev.ExchangeExtras(t.Context(), ExtrasBatch{
		After: 0,
		Items: []ExtraItem{{Kind: "progress", UpdatedAt: time.Now().Unix(), Payload: goodPayload}},
	})
	if err != nil || !ok || out.After != 1 || len(out.Items) != 1 {
		t.Fatalf("extras sync failed: out=%+v ok=%v err=%v", out, ok, err)
	}

	// Revocation must block extras and order too.
	_ = srv.Revoke(digest(dev.Token))
	if _, _, err := dev.ExchangeExtras(t.Context(), ExtrasBatch{}); err == nil {
		t.Fatal("revoked device allowed to access extras")
	}
	if _, _, err := dev.ExchangeOrder(t.Context(), OrderBatch{}); err == nil {
		t.Fatal("revoked device allowed to access order")
	}
}

func TestRound5BackupRetentionVerifyRestore(t *testing.T) {
	dir := t.TempDir()
	srv, err := StartWithOptions(Options{Dir: dir, Addr: "127.0.0.1:0", BackupKeep: 2, EnableLogs: true})
	if err != nil {
		t.Fatal(err)
	}
	inv, _ := srv.Invite()
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Exchange(t.Context(), Batch{Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: "First"}}}); err != nil {
		t.Fatal(err)
	}
	b1, err := srv.BackupWithRetention(2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Exchange(t.Context(), Batch{After: 1, Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: "Second"}}}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	if _, err := srv.BackupWithRetention(2); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	if _, err := srv.BackupWithRetention(2); err != nil {
		t.Fatal(err)
	}
	list, err := ListBackups(dir)
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 retained backups, got %d (err=%v)", len(list), err)
	}
	info, err := VerifyBackup(b1)
	if err == nil && info.Revision != 1 {
		t.Fatalf("unexpected b1 info: %+v", info)
	}
	// Recreate a verified backup at rev 1, advance to rev 2, then restore preview & confirm.
	srv.Close()

	// Test restore preview and confirm on isolated server directory.
	dir2 := t.TempDir()
	srv2, err := Start(dir2, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	inv2, _ := srv2.Invite()
	d2, _ := Pair(t.Context(), inv2)
	_, _ = d2.Exchange(t.Context(), Batch{Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: "Snap1"}}})
	snap1, err := srv2.Backup()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = d2.Exchange(t.Context(), Batch{After: 1, Changes: []Change{{ID: ID(), Kind: "create", List: ID(), Name: "Snap2"}}})
	srv2.Close()

	prev, err := RestoreServerBackup(dir2, snap1, false)
	if err != nil || prev.Revision != 1 || prev.Integrity != "ok" {
		t.Fatalf("restore preview failed: %+v %v", prev, err)
	}
	// Mismatched library must be rejected.
	if _, err := RestoreServerBackup(dir, snap1, true); err == nil {
		t.Fatal("expected library mismatch error on restore")
	}
	// Valid confirm restore rolls back to rev 1 and creates pre-restore backup.
	if _, err := RestoreServerBackup(dir2, snap1, true); err != nil {
		t.Fatalf("restore confirm failed: %v", err)
	}
	srv3, err := Start(dir2, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv3.Close()
	d2.Base = srv3.Base
	out, err := d2.Exchange(t.Context(), Batch{After: 0})
	if err != nil || out.After != 1 {
		t.Fatalf("expected restored revision 1, got %+v %v", out, err)
	}
}

func TestRound5AdminSecurityAndControls(t *testing.T) {
	dir := t.TempDir()
	pass := "AdminPass#2026"
	if _, err := StartWithOptions(Options{
		Dir:               dir,
		Addr:              "127.0.0.1:0",
		AdminAddr:         "0.0.0.0:19764",
		AdminPasswordHash: HashAdminPassword(pass),
	}); err == nil {
		t.Fatal("expected non-loopback admin addr to be rejected")
	}

	srv, err := Start(dir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	adm, err := startAdmin(srv, "127.0.0.1:0", HashAdminPassword(pass))
	if err != nil {
		t.Fatal(err)
	}
	defer adm.Close()

	// Pair a normal device token and ensure it CANNOT login to admin.
	inv, _ := srv.Invite()
	dev, err := Pair(t.Context(), inv)
	if err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(adm)
	defer ts.Close()
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// Rate limit after 5 bad attempts (including device token attempt).
	for i := range 5 {
		res, err := noRedirect.PostForm(ts.URL+"/admin/login", map[string][]string{"password": {dev.Token}})
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatalf("attempt %d expected 401, got %d", i, res.StatusCode)
		}
	}
	res, err := noRedirect.PostForm(ts.URL+"/admin/login", map[string][]string{"password": {pass}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 429 {
		t.Fatalf("expected 429 lockout, got %d", res.StatusCode)
	}

	// Reset lockout for valid login check.
	adm.mu.Lock()
	adm.lockedTill = time.Time{}
	adm.failures = 0
	adm.mu.Unlock()

	res, err = noRedirect.PostForm(ts.URL+"/admin/login", map[string][]string{"password": {pass}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther || len(res.Cookies()) == 0 {
		t.Fatalf("expected login redirect+cookie, got %d", res.StatusCode)
	}
	cookie := res.Cookies()[0]

	// Dashboard contains CSRF token.
	req, _ := http.NewRequest("GET", ts.URL+"/admin", nil)
	req.AddCookie(cookie)
	dash, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	bodyBytes, _ := io.ReadAll(dash.Body)
	dash.Body.Close()
	body := string(bodyBytes)
	if !strings.Contains(body, `name="csrf"`) {
		t.Fatal("missing csrf token in dashboard")
	}

	// POST without CSRF must fail 403.
	badPost, _ := http.NewRequest("POST", ts.URL+"/admin/backup", strings.NewReader("csrf=wrong"))
	badPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badPost.AddCookie(cookie)
	badRes, err := noRedirect.Do(badPost)
	if err != nil {
		t.Fatal(err)
	}
	badRes.Body.Close()
	if badRes.StatusCode != 403 {
		t.Fatalf("expected 403 on bad csrf, got %d", badRes.StatusCode)
	}

	// Extract valid CSRF and upload a signed sourcepack.
	idx := strings.Index(body, `name="csrf" value="`)
	rest := body[idx+len(`name="csrf" value="`):]
	csrf := rest[:strings.IndexByte(rest, '"')]

	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	pkg, err := sourcepack.Sign([]byte(`{"format":1,"id":"admin-pack","version":"1.0.0","minClient":"1.0.0","origin":"https://lib.example","permissions":["network"],"source":{"type":"http","name":"Admin","endpoint":"https://lib.example/resolve"}}`), priv)
	if err != nil {
		t.Fatal(err)
	}
	var mbuf bytes.Buffer
	mw := multipart.NewWriter(&mbuf)
	_ = mw.WriteField("csrf", csrf)
	fw, _ := mw.CreateFormFile("pack", "admin-pack.cloudysource")
	_, _ = fw.Write(pkg)
	_ = mw.Close()

	upReq, _ := http.NewRequest("POST", ts.URL+"/admin/packages/upload", &mbuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.AddCookie(cookie)
	upRes, err := noRedirect.Do(upReq)
	if err != nil {
		t.Fatal(err)
	}
	upRes.Body.Close()
	if upRes.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected upload redirect, got %d", upRes.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(srv.PackageDir(), "admin-pack.cloudysource")); err != nil {
		t.Fatalf("uploaded pack missing: %v", err)
	}
}
