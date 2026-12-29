package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Sanjeever/model-confluence/internal/protocol"
)

func TestCacheInputs(t *testing.T) {
	for _, tc := range []struct {
		name, first, second         string
		systemChanged, toolsChanged bool
	}{
		{protocol.Chat, `{"messages":[{"role":"developer","content":"a"},{"role":"user","content":"b"}]}`, `{"messages":[{"content":"a","role":"developer"},{"role":"user","content":"c"}]}`, false, false},
		{protocol.Responses, `{"instructions":"a","input":"question","tools":[{"name":"read"}]}`, `{"instructions":"a","input":[{"role":"developer","content":"b"}],"tools":[{"name":"write"}]}`, true, true},
		{protocol.Messages, `{"system":"a","tools":[{"name":"read"}]}`, `{"system":"a","tools":[]}`, false, true},
		{protocol.Antigravity, `{"request":{"systemInstruction":{"parts":[{"text":"a"}]}}}`, `{"request":{"systemInstruction":{"parts":[{"text":"b"}]}}}`, true, false},
	} {
		s1, t1, err := cacheInputs(tc.name, []byte(tc.first))
		if err != nil {
			t.Fatal(err)
		}
		s2, t2, err := cacheInputs(tc.name, []byte(tc.second))
		if err != nil || reflect.DeepEqual(s1, s2) == tc.systemChanged || reflect.DeepEqual(t1, t2) == tc.toolsChanged {
			t.Fatal(tc.name, err)
		}
	}
}

func TestSessionComparisons(t *testing.T) {
	for _, tc := range []struct {
		protocol string
		want     int64
	}{{protocol.Chat, 100}, {protocol.Responses, 100}, {protocol.Messages, 135}, {protocol.Antigravity, 130}} {
		input, read, write := int64(100), int64(30), int64(5)
		call := SessionCall{Protocol: tc.protocol, Context: &input, CacheRead: &read, CacheWrite: &write}
		call.normalizeContext()
		if call.Context == nil || *call.Context != tc.want {
			t.Fatal(tc.protocol, call.Context)
		}
	}
	input := int64(10)
	current := SessionCall{Protocol: protocol.Messages, Model: "next", providerID: 2, Context: &input}
	current.normalizeContext()
	current.compare(SessionCall{Protocol: protocol.Chat, Model: "previous", providerID: 1})
	if current.Context != nil || current.PreviousRead != nil || !slices.Equal(current.Changes, []string{"provider", "model", "protocol"}) {
		t.Fatalf("incomplete metrics or route changes: %+v", current)
	}
}

func TestSessionRangeAndRetention(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "sessions.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UTC()
	for i, ref := range []string{"", "first", "second", "first"} {
		id := string(rune('a' + i))
		if err := s.StartRequest(RequestStart{ID: id, SessionRef: ref, SessionSource: "session_id", Body: []byte("{}"), CreatedAt: now.Add(time.Duration(i) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if err := s.CompleteRequest(RequestResult{ID: id, Status: "failed", CompletedAt: now.Add(time.Duration(i) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	end := now.Add(3 * time.Hour)
	page, err := s.ListSessions(ctx, now, end, nil, 2, 1)
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Ref != "first" || page.Items[0].Requests != 1 || page.Items[0].CacheRead != nil {
		t.Fatalf("range: %+v %v", page, err)
	}
	if _, err := s.CleanupLogs(ctx, now, end, "prune"); err != nil {
		t.Fatal(err)
	}
	timeline, err := s.SessionTimeline(ctx, "first", 1, 10)
	if err != nil || len(timeline.Items) != 2 || timeline.Items[1].PreviousID != "" || timeline.Items[0].Attempts != 0 {
		t.Fatalf("timeline: %+v %v", timeline, err)
	}
	if _, err := s.CleanupLogs(ctx, now, end, "delete"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionTimeline(ctx, "second", 1, 10); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
}

func TestSessionMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.StartRequest(RequestStart{ID: "old", Body: []byte("{}"), CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DROP INDEX idx_requests_session;
		ALTER TABLE requests DROP COLUMN session_ref;
		ALTER TABLE requests DROP COLUMN session_source;`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.StartRequest(RequestStart{ID: "new", SessionRef: "ref", SessionSource: "session_id", Body: []byte("{}"), CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM requests WHERE
		(id='old' AND session_ref IS NULL AND session_source IS NULL) OR
		(id='new' AND session_ref='ref' AND session_source='session_id')`).Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
