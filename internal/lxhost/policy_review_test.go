package lxhost_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/lxhost"
)

// Test only classification, never dial these addresses. ValidateOrigin uses
// the same public-address predicate as DNS answers at connection time.
func TestReviewLXNonPublicAddresses(t *testing.T) {
	for _, addr := range []string{
		"127.0.0.1", "192.168.2.1", "172.20.0.2", "10.1.1.1", "100.64.1.1", "169.254.3.2", "192.0.2.1",
		"[::ffff:127.0.0.1]", "[::ffff:10.1.2.3]", "[fc00::1]", "[fe80::1]", "[64:ff9b::a00:1]",
		"[2001:db8::1]", "[2002::1]", "[2001::1]", "[2001:2::1]", "[3fff::1]", "[100::1]", "[fec0::1]", "[::a00:1]",
	} {
		if lxhost.ValidateOrigin("https://"+addr) == nil {
			t.Errorf("not public: %s", addr)
		}
	}
	for _, origin := range []string{"http://127.0.0.1:1024", "http://[::1]:12345", "https://fixture.invalid"} {
		if lxhost.ValidateOrigin(origin) != nil {
			t.Error("valid origin rejected", origin)
		}
	}
}

func TestReviewLXRequestIsolation(t *testing.T) {
	var leaked, redirects, media atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirects.Add(1) }))
	defer second.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Proxy-Authorization") != "" || r.Header.Get("Cookie") != "" || r.ContentLength != 0 {
			leaked.Add(1)
		}
		switch r.URL.Path {
		case "/set":
			http.SetCookie(w, &http.Cookie{Name: "test", Value: "fictional", Path: "/"})
		case "/jump":
			http.Redirect(w, r, second.URL+"/other", http.StatusTemporaryRedirect)
		case "/media":
			if r.Header.Get("Range") != "bytes=0-127" {
				t.Error("missing Range")
			}
			media.Add(1)
			w.WriteHeader(http.StatusPartialContent)
		}
	}))
	defer origin.Close()
	client := lxhost.Client(origin.URL)
	send := func(req *http.Request) int {
		res, err := client.Do(req)
		if err != nil {
			return 0
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	request := func(method, path string, body io.Reader) *http.Request {
		req, err := http.NewRequestWithContext(t.Context(), method, origin.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	if send(request("GET", "/set", nil)) != 200 || send(request("GET", "/jump", nil)) != 307 || redirects.Load() != 0 {
		t.Fatal("redirect policy")
	}
	for _, header := range []string{"Cookie", "Authorization", "Proxy-Authorization", "Cookie2", "X-Cloudy-Control-Token", "X-Api-Key"} {
		req := request("GET", "/secret", nil)
		req.Header.Set(header, "test=fictional")
		if send(req) != 0 {
			t.Fatalf("credential-bearing request not rejected: %s", header)
		}
	}
	if send(request("GET", "/body", strings.NewReader("fixture"))) != 0 {
		t.Fatal("body accepted")
	}
	req := request("GET", "/media", nil)
	req.Header.Set("Range", "bytes=0-127")
	if send(req) != 206 || media.Load() != 1 || leaked.Load() != 0 {
		t.Fatalf("range or credential isolation failed: media=%d unexpected=%d", media.Load(), leaked.Load())
	}
	req = request("GET", "/test", nil)
	req.Host = "unexpected.invalid"
	if send(req) != 0 || send(request("POST", "/test", nil)) != 0 {
		t.Fatal("request policy")
	}
}

// Run scripts only inside the test binary's Job. The resolver callback never
// opens media, so a second origin can only be contacted by an erroneous host.
func TestReviewLXOutputs(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows amd64 worker")
	}
	var hits atomic.Int32
	endpoint := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) })
	origin, other := httptest.NewServer(endpoint), httptest.NewServer(endpoint)
	defer origin.Close()
	defer other.Close()
	for i, media := range []string{other.URL + "/media", strings.Replace(origin.URL, "://", "://test:fixture@", 1) + "/media", origin.URL + "/media#fragment", origin.URL + "/media"} {
		script := fmt.Sprintf(`
 lx.send("inited",{status:true,sources:{demo:{actions:["search","musicUrl","pic"],qualitys:["flac"]}}})
 lx.on("request",({action})=>{
  if(action==="search")return [
   {id:"17",title:"demo",artist:"test",sourceId:"oops",coverUrl:%q,downloadable:true},
   {id:"18",title:"preview",preview:true},
   {id:"file:///fixture",title:"invalid"}
  ];
  if(action==="pic")return %q;
  return {url:%q,format:"flac",downloadable:true};
 })
 `, media, media, media)
		cfg := customsource.DefaultConfig()
		spec := customsource.SourceConfig{Name: "review", Endpoint: origin.URL, Type: "lx", Enabled: true, Script: script}
		otherScript := spec
		otherScript.Script += "\n// second script"
		if customsource.Describe(otherScript).ID == customsource.Describe(spec).ID {
			t.Fatal("different scripts share a source identity")
		}
		renamed := spec
		renamed.Name = "renamed"
		if customsource.Describe(renamed).ID != customsource.Describe(spec).ID {
			t.Fatal("display label changed source identity")
		}
		cfg.Sources = []customsource.SourceConfig{spec}
		m, err := customsource.New(cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		tracks, err := m.Search(t.Context(), "demo")
		if err != nil || len(tracks) != 1 {
			t.Fatal("search", err, len(tracks))
		}
		tr := tracks[0]
		if tr.Key != "17" || tr.SourceID != customsource.Describe(spec).ID || tr.Downloadable {
			t.Fatal("identity or permissions not pinned")
		}
		good := i == 3
		if (tr.CoverURL != "") != good {
			t.Fatal("unapproved search cover")
		}
		fresh, e := m.CoverFor(t.Context(), tr.SourceID, tr.Key, "", "")
		if (e == nil) != good || good && fresh != media {
			t.Fatal("fresh cover policy")
		}
		if good {
			if response, err := m.CoverClient(fresh).Get(other.URL + "/denied-cover"); err == nil {
				response.Body.Close()
				t.Fatal("cover client contacted another origin")
			}
		}
		opened := false
		tr.PinnedSource = tr.SourceID
		err = m.Try(t.Context(), tr, func(ctx context.Context, r customsource.Result) error {
			opened = true
			if r.Downloadable || r.URL != media || r.Client == nil {
				t.Fatal("result policy")
			}
			if res, e := r.Client.Get(other.URL + "/denied"); e == nil {
				res.Body.Close()
				t.Fatal("media client contacted another origin")
			}
			return nil
		})
		if opened != good || (err == nil) != good {
			t.Fatal("media output policy", i, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatal("unexpected server contact")
	}
}
