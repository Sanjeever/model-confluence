package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestActiveAccessKeyForClientSetup(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "setup.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	key, err := s.CreateAccessKey("client", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ActiveAccessKey(key.ID)
	if state, err := s.Overview(); err != nil || !state.HasAccess || state.HasProvider || state.HasRoute {
		t.Fatalf("setup: %+v %v", state, err)
	}
	if err != nil || got.Secret == "" || got.Secret != key.Secret || got.LastUsedAt != nil {
		t.Fatalf("active lookup: %v", err)
	}
	past := time.Now().Add(-time.Minute)
	for _, enabled := range []bool{false, true} {
		var expiry *time.Time
		if enabled {
			expiry = &past
		}
		if err := s.UpdateAccessKey(key.ID, key.Name, expiry, enabled); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ActiveAccessKey(key.ID); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("inactive lookup: %v", err)
		}
		if state, err := s.Overview(); err != nil || state.HasAccess {
			t.Fatalf("inactive setup: %+v %v", state, err)
		}
	}
}
