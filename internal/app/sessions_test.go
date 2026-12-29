package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Sanjeever/model-confluence/internal/config"
	"github.com/Sanjeever/model-confluence/internal/protocol"
	"github.com/Sanjeever/model-confluence/internal/store"
)

func TestRequestSessions(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		read := 800
		if r.Header.Get("Authorization") == "Bearer second" {
			read = 0
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"chat","model":"real","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"prompt_tokens_details":{"cached_tokens":%d},"completion_tokens":2}}`, read)
	}))
	defer upstream.Close()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key, err := db.CreateAccessKey("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := db.CreateProvider(store.CreateProviderInput{Name: "provider", AuthType: "bearer",
		Endpoints: map[string]string{protocol.Chat: upstream.URL}, Keys: []store.CreateUpstreamKeyInput{{Secret: "first"}, {Secret: "second"}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.CreateVirtualModel(store.CreateVirtualModelInput{Name: "v", Candidates: []store.CreateCandidateInput{{
		ProviderID: provider.ID, UpstreamModel: "real", Protocols: []store.CandidateProtocol{{Protocol: protocol.Chat}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(config.Config{MaxRequestBytes: 1 << 20}, db)
	start := time.Now().UTC().Add(-time.Minute)
	var ids []string
	for i := range 2 {
		body := fmt.Sprintf(`{"model":"v","messages":[{"role":"system","content":"private-instructions-%d"},{"role":"user","content":"private-prompt"}]}`, i)
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key.Secret)
		req.Header.Set("X-Session-ID", "private-session")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		ids = append(ids, w.Header().Get("X-Request-ID"))
	}
	admin, err := db.CreateSession()
	if err != nil {
		t.Fatal(err)
	}
	const path = "/api/admin/request-sessions"
	get := func(url string, status int, target any) {
		t.Helper()
		req := httptest.NewRequest("GET", url, nil)
		if status != 401 {
			req.AddCookie(&http.Cookie{Name: "mc_session", Value: admin.Token})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status || strings.Contains(w.Body.String(), "private-") || strings.Contains(w.Body.String(), key.Secret) {
			t.Fatal(w.Code, w.Body)
		}
		if target != nil {
			if err := json.Unmarshal(w.Body.Bytes(), target); err != nil {
				t.Fatal(err)
			}
		}
	}
	get(path, 401, nil)
	get(path+"/missing", 404, nil)
	get(path+"?page_size=101", 400, nil)
	query := fmt.Sprintf("?created_from=%s&created_to=%s&access_key_id=", start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339))
	var page store.SessionPage
	get(path+query+fmt.Sprint(key.ID+1), 200, &page)
	if page.Total != 0 {
		t.Fatal(page)
	}
	get(path+query+fmt.Sprint(key.ID), 200, &page)
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatal(page)
	}
	item := page.Items[0]
	if item.Requests != 2 || item.Reported != 2 || item.CacheRead == nil || *item.CacheRead != 800 || item.CacheWrite != nil || item.Source != "X-Session-ID" {
		t.Fatal(item)
	}
	detail, err := db.RequestDetail(ids[0])
	if err != nil || detail.SessionRef != item.Ref {
		t.Fatal(detail.SessionRef, err)
	}
	get(path+"/"+item.Ref, 401, nil)
	var timeline store.SessionTimeline
	get(path+"/"+item.Ref+"?page=2&page_size=1", 200, &timeline)
	if len(timeline.Items) != 1 {
		t.Fatal(timeline)
	}
	call := timeline.Items[0]
	if call.ID != ids[1] || call.PreviousID != ids[0] || call.PreviousRead == nil || *call.PreviousRead != 800 || call.CacheRead == nil || *call.CacheRead != 0 || call.Context == nil || *call.Context != 1000 || !slices.Equal(call.Changes, []string{"key"}) {
		t.Fatalf("unexpected comparison: %+v", call)
	}
	comparisonPath := "/api/admin/requests/" + ids[1] + "/cache-comparison?previous_id=" + ids[0]
	get(comparisonPath, 401, nil)
	var comparison store.CacheComparison
	get(comparisonPath, 200, &comparison)
	if !comparison.Available || !comparison.SystemChanged || comparison.ToolsChanged {
		t.Fatal(comparison)
	}
	if _, err := db.CleanupLogs(t.Context(), start, start.Add(time.Hour), "prune"); err != nil {
		t.Fatal(err)
	}
	get(comparisonPath, 200, &comparison)
	if comparison.Available {
		t.Fatal("compared pruned payloads")
	}
}
