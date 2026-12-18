package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAttemptNetworkTiming(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/error" {
			w.WriteHeader(429)
		}
		io.WriteString(w, "test")
	}))
	defer server.Close()
	h := &Handler{client: server.Client()}
	for _, path := range []string{"/", "/error"} {
		req, err := http.NewRequest("POST", server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, d, err := h.callUpstream(httptest.NewRecorder(), req, nil, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if d.FirstByteMS == nil || d.WaitMS == nil || d.WriteMS == nil || d.Reused == nil {
			t.Fatalf("missing trace %+v", d)
		}
		if path == "/" && (*d.Reused || d.ConnectMS == nil || d.TLSMS == nil) {
			t.Fatalf("new connection %+v", d)
		}
		if path == "/error" && (!*d.Reused || d.TLSMS != nil || d.FailureStage != "upstream_http") {
			t.Fatalf("reused connection %+v", d)
		}
	}
}
