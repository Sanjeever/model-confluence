package gateway

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Sanjeever/model-confluence/internal/protocol"
	"github.com/Sanjeever/model-confluence/internal/store"
)

func TestProbeCatalog(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sample" {
			t.Error("missing credentials")
		}
		switch r.URL.Path {
		case "/v1/models":
			hits.Add(1)
			w.Write([]byte(`{"data":[{"id":"b"},{"id":"b"}]}`))
		case "/other/models":
			if r.Header.Get("anthropic-version") == "" || r.URL.Query().Get("limit") != "1000" {
				t.Error("missing messages headers or page size")
			}
			w.Write([]byte(`{"data":[{"id":"a"},{"id":"b"}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	h := Handler{client: s.Client()}
	p := store.Provider{AuthType: "bearer", Keys: []store.UpstreamKey{{Enabled: true, Secret: "sample"}}, Endpoints: map[string]string{
		protocol.Chat: s.URL + "/v1/chat/completions", protocol.Responses: s.URL + "/v1/responses/", protocol.Messages: s.URL + "/other/messages",
	}}
	got, err := h.ProbeCatalog(t.Context(), p)
	if err != nil || hits.Load() != 1 || !reflect.DeepEqual(got.Models, []string{"a", "b"}) || len(got.Directories) != 2 || len(got.Directories[0].Protocols) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	p.Endpoints[protocol.Messages] = s.URL + "/missing/messages"
	got, err = h.ProbeCatalog(t.Context(), p)
	if err != nil || !reflect.DeepEqual(got.Models, []string{"b"}) || got.Directories[1].Failure == nil || got.Directories[1].Failure.Code != "upstream_http" {
		t.Fatalf("%+v %v", got, err)
	}
}
