package gateway

import (
	"github.com/Sanjeever/model-confluence/internal/protocol"
	"github.com/Sanjeever/model-confluence/internal/store"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestObservedSessionScope(t *testing.T) {
	a, b := int64(1), int64(2)
	headers := http.Header{}
	headers.Set("session_id", "private-session")
	headers.Set("conversation_id", "other")
	ref, source := observedSession(headers, &a)
	if source != "session_id" || len(ref) != 32 || strings.Contains(ref, "private") {
		t.Fatal(ref, source)
	}
	if other, _ := observedSession(headers, &b); other == ref {
		t.Fatal("crossed access keys")
	}
	headers.Set("X-Session-ID", "private-session")
	if other, name := observedSession(headers, &a); other == ref || name != "X-Session-ID" {
		t.Fatal("crossed header sources")
	}
	if other, _ := observedSession(headers, nil); other != "" {
		t.Fatal("grouped administrative request")
	}
	headers.Set("X-Session-ID", strings.Repeat("x", 513))
	if other, _ := observedSession(headers, &a); other != "" {
		t.Fatal("grouped oversized identifier")
	}
	for _, name := range []string{"conversation_id", "X-OpenCode-Session", "X-Claude-Code-Session-Id"} {
		h := http.Header{}
		h.Set(name, "private-session")
		if other, source := observedSession(h, &a); other == "" || source != name {
			t.Fatal(name, source)
		}
	}
}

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
