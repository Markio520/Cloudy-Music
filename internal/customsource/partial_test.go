package customsource

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// PLAY-05：一个子目录读不了，其他目录的歌照样搜得到；根目录或登录失效仍算失败。
func TestFileLibrarySkipsUnreadableFolder(t *testing.T) {
	bad := 500 // 坏目录的返回码
	rootCode := 200
	open := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Path string }
		json.NewDecoder(r.Body).Decode(&in)
		switch in.Path {
		case "/":
			if rootCode != 200 {
				fmt.Fprintf(w, `{"code":%d,"data":null}`, rootCode)
				return
			}
			fmt.Fprint(w, `{"code":200,"data":{"total":3,"content":[{"name":"bad","is_dir":true},{"name":"good","is_dir":true},{"name":"song one.flac"}]}}`)
		case "/good":
			fmt.Fprint(w, `{"code":200,"data":{"total":1,"content":[{"name":"song two.flac"}]}}`)
		default:
			fmt.Fprintf(w, `{"code":%d,"message":"failed","data":null}`, bad)
		}
	}))
	defer open.Close()
	dav := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		list := func(items ...string) {
			w.WriteHeader(http.StatusMultiStatus)
			fmt.Fprint(w, `<?xml version="1.0"?><multistatus xmlns="DAV:">`)
			for _, item := range items {
				kind := ""
				if item[len(item)-1] == '/' {
					kind = "<collection/>"
				}
				fmt.Fprintf(w, `<response><href>%s</href><propstat><prop><resourcetype>%s</resourcetype></prop><status>HTTP/1.1 200 OK</status></propstat></response>`, item, kind)
			}
			fmt.Fprint(w, `</multistatus>`)
		}
		switch r.URL.Path {
		case "/":
			list("/", "/bad/", "/good/", "/song%20one.flac")
		case "/good/":
			list("/good/", "/good/song%20two.flac")
		default:
			w.WriteHeader(bad)
		}
	}))
	defer dav.Close()
	t.Setenv("CLOUDY_MUSIC_SOURCE_CREDENTIALS", fmt.Sprintf(`[{"type":"openlist","endpoint":%q,"token":"tok"},{"type":"webdav","endpoint":%q,"username":"u","password":"p"}]`, open.URL, dav.URL))
	for kind, url := range map[string]string{"openlist": open.URL, "webdav": dav.URL} {
		bad = 500
		m, err := New(Config{Version: 1, Enabled: true, Sources: []SourceConfig{{Type: kind, Name: kind, Endpoint: url, Enabled: true}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		s := m.sources[0]
		tracks, err := s.Search(t.Context(), "song")
		if err != nil || len(tracks) != 2 || !m.Partial() {
			t.Fatalf("%s: %d songs, partial=%v, err=%v", kind, len(tracks), m.Partial(), err)
		}
		// 重启后按键值重新找歌，先碰到坏目录也找得到。
		s.(*fileLibrary).files, s.(*fileLibrary).order = nil, nil
		if _, file, err := s.(*fileLibrary).scan(t.Context(), "", tracks[1].Key); err != nil || file != "/good/song two.flac" {
			t.Fatalf("%s: cold lookup: %q %v", kind, file, err)
		}
		bad = 401
		if _, err := s.Search(t.Context(), "song"); err == nil {
			t.Fatalf("%s: a refused login was taken for an empty folder", kind)
		}
	}
	rootCode = 500
	s, err := registeredSource(SourceConfig{Type: "openlist", Name: "ol", Endpoint: open.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Search(t.Context(), "song"); err == nil {
		t.Fatal("an unreadable root is no empty library")
	}
}
