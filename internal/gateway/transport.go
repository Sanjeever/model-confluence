package gateway

import (
	"crypto/tls"
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/Sanjeever/model-confluence/internal/store"
)

// httptrace 的回调可能并发执行，也可能晚于 Do 返回。每次上游调用独立采样，返回时复制快照。
func (h *Handler) callUpstream(w http.ResponseWriter, request *http.Request, stream *streamResponse, started time.Time) (*http.Response, *store.AttemptDiagnostics, error) {
	var mu sync.Mutex
	var dns, connect, handshake, write, wait time.Time
	d := store.AttemptDiagnostics{FailureStage: "transport"}
	begin := func(stage string, at *time.Time) {
		mu.Lock()
		defer mu.Unlock()
		*at = time.Now()
		d.FailureStage = stage
	}
	duration := func(at time.Time) *int64 {
		if at.IsZero() {
			return nil
		}
		ms := time.Since(at).Milliseconds()
		return &ms
	}
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { begin("dns", &dns) },
		DNSDone:  func(httptrace.DNSDoneInfo) { mu.Lock(); defer mu.Unlock(); d.DNSMS = duration(dns) },
		ConnectStart: func(string, string) {
			mu.Lock()
			defer mu.Unlock()
			if connect.IsZero() {
				connect = time.Now()
				d.FailureStage = "connect"
			}
		},
		ConnectDone: func(_, _ string, err error) {
			mu.Lock()
			defer mu.Unlock()
			if err == nil || d.ConnectMS == nil {
				d.ConnectMS = duration(connect)
			}
		},
		TLSHandshakeStart: func() { begin("tls", &handshake) },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { mu.Lock(); defer mu.Unlock(); d.TLSMS = duration(handshake) },
		GotConn: func(info httptrace.GotConnInfo) {
			mu.Lock()
			defer mu.Unlock()
			d.Reused = &info.Reused
			d.FailureStage = "write_request"
			write = time.Now()
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			mu.Lock()
			defer mu.Unlock()
			d.WriteMS = duration(write)
			if info.Err == nil {
				wait = time.Now()
				d.FailureStage = "wait_headers"
			}
		},
		GotFirstResponseByte: func() {
			mu.Lock()
			defer mu.Unlock()
			d.WaitMS = duration(wait)
			d.FirstByteMS = duration(started)
			d.FailureStage = "read_headers"
		},
	}
	response, err := h.doUpstream(w, request.WithContext(httptrace.WithClientTrace(request.Context(), trace)), stream)
	mu.Lock()
	snapshot := d
	mu.Unlock()
	if err == nil {
		snapshot.FailureStage = "read_response"
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			snapshot.FailureStage = "upstream_http"
		}
	}
	return response, &snapshot, err
}

func elapsedMS(started time.Time) *int64 {
	ms := time.Since(started).Milliseconds()
	return &ms
}
