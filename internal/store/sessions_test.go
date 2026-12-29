package store

import (
	"path/filepath"
	"testing"
	"time"
)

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
