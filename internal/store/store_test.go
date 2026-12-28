package store

import (
	"context"
	"errors"
	"testing"

	"sre-agent/internal/domain"
)

func TestNewFromEnv(t *testing.T) {
	st, backend, cleanup, err := NewFromEnv(context.Background(), "")
	if err != nil {
		t.Fatalf("expected nil error for empty DATABASE_URL, got: %v", err)
	}
	defer cleanup()
	if backend != "memory" {
		t.Fatalf("expected memory backend, got %q", backend)
	}
	if !st.AddIfNew(domain.Recommendation{ID: "rec-a", LogID: "log-a", Status: "pending"}) {
		t.Fatalf("expected first AddIfNew to succeed")
	}
	if st.AddIfNew(domain.Recommendation{ID: "rec-a-dup", LogID: "log-a", Status: "pending"}) {
		t.Fatalf("expected duplicate LogID AddIfNew to return false")
	}

	if _, _, _, err := NewFromEnv(context.Background(), "not-a-valid-dsn://bad"); err == nil {
		t.Fatalf("expected error for invalid DATABASE_URL, got nil")
	}
}

func TestMemoryStore_PreventsDoubleDecision(t *testing.T) {
	st := NewMemoryStore([]domain.Recommendation{
		{ID: "rec-1", Status: "pending"},
	})
	if _, err := st.Decide("rec-1", "approved"); err != nil {
		t.Fatalf("first decide failed: %v", err)
	}
	if _, err := st.Decide("rec-1", "rejected"); !errors.Is(err, ErrAlreadyDecided) {
		t.Fatalf("expected ErrAlreadyDecided, got: %v", err)
	}
	if _, err := st.Decide("missing", "approved"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got: %v", err)
	}
}
