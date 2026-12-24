package privatecloud

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// R3-SYN-07：回应读到一半断开、读超时、真的过大，三种提示要分得开。
func TestReplyErrorsAreTold(t *testing.T) {
	stop := make(chan struct{})
	for name, c := range map[string]struct {
		reply func(w http.ResponseWriter)
		want  string
	}{
		"cut off": {func(w http.ResponseWriter) {
			w.Header().Set("Content-Length", "1000")
			_, _ = w.Write([]byte("{"))
		}, "连接中断"},
		"stalled": {func(w http.ResponseWriter) {
			_, _ = w.Write([]byte("{"))
			w.(http.Flusher).Flush()
			<-stop
		}, "超时"},
		"too large": {func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`"` + strings.Repeat("x", 4<<20) + `"`))
		}, "过大"},
	} {
		t.Run(name, func(t *testing.T) {
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { c.reply(w) }))
			defer h.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			d := Device{Base: h.URL, Token: ID(), Library: ID()}
			if name == "stalled" {
				defer func() { close(stop) }()
			}
			if _, err := d.Exchange(ctx, Batch{}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("sync: got %v, want %q", err, c.want)
			}
			if name == "stalled" {
				ctx, cancel = context.WithTimeout(t.Context(), 200*time.Millisecond)
				defer cancel()
			}
			if _, _, err := d.ExchangeOrder(ctx, OrderBatch{}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("order: got %v, want %q", err, c.want)
			}
		})
	}
}
