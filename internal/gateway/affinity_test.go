package gateway

import (
	"github.com/Sanjeever/model-confluence/internal/protocol"
	"github.com/Sanjeever/model-confluence/internal/store"
	"net/http"
	"testing"
	"time"
)

func TestNativeSessionAffinity(t *testing.T) {
	headers := http.Header{}
	headers.Set("conversation_id", "conv")
	headers.Set("session_id", "sess")
	native := requestSession(headers)
	if native.value != "sess" {
		t.Fatal(native)
	}
	headers.Set("X-Session-ID", "sess")
	explicit := requestSession(headers)
	if native == explicit || explicit.source != "X-Session-ID" {
		t.Fatal(explicit)
	}
	h := &Handler{affinities: map[affinityKey]affinityBinding{{1, 2, 3, native, protocol.Responses}: {7, time.Now().Add(time.Hour)}}}
	routes := []store.ResolvedRoute{{CandidateID: 2, CandidateRevision: 3, UpstreamProtocol: protocol.Responses, Key: store.UpstreamKey{ID: 6}}, {CandidateID: 2, CandidateRevision: 3, UpstreamProtocol: protocol.Responses, Key: store.UpstreamKey{ID: 7}}}
	h.affinityRoutes(routes, native, 1)
	if routes[0].Key.ID != 6 {
		t.Fatal("native header affected generic pool")
	}
	for i := range routes {
		routes[i].Provider.Kind = store.ProviderCodexOAuth
	}
	h.affinityRoutes(routes, native, 2)
	h.affinityRoutes(routes, explicit, 1)
	if routes[0].Key.ID != 6 {
		t.Fatal("session or access key crossed scope")
	}
	h.affinityRoutes(routes, native, 1)
	if routes[0].Key.ID != 7 {
		t.Fatal("native binding ignored")
	}
}
