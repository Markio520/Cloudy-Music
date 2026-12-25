package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPairFailuresSayWhatToDo(t *testing.T) {
	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	defer untrusted.Close()
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	code := "#" + strings.Repeat("ab", 24)
	wrongPin := "/pin/" + strings.Repeat("A", 43)
	for invite, want := range map[string]string{
		closed.URL + code:                 "本机地址",
		"http://192.168.1.5:19763" + code: "不支持 http",
		untrusted.URL + wrongPin + code:   "证书与二维码不符",
		untrusted.URL + code:              "证书不受信任",
	} {
		raw, _ := json.Marshal(map[string]string{"invite": invite})
		_, err := handleCloudPair(context.Background(), raw)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", invite, err, want)
		}
	}
}
