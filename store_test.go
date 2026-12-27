package main

import (
	"errors"
	"testing"
)

func TestNewStoreFromEnv(t *testing.T) {
	store, backend, err := NewStoreFromEnv("")
	if err != nil {
		t.Fatalf("expected nil error for empty DATABASE_URL, got: %v", err)
	}
	if backend != "memory" {
		t.Fatalf("expected memory backend, got %q", backend)
	}
	if !store.AddIfNew(Recommendation{ID: "rec-a", LogID: "log-a", Status: "pending"}) {
		t.Fatalf("expected first AddIfNew to succeed")
	}
	if store.AddIfNew(Recommendation{ID: "rec-a-dup", LogID: "log-a", Status: "pending"}) {
		t.Fatalf("expected duplicate LogID AddIfNew to return false")
	}

	if _, _, err := NewStoreFromEnv("postgres://user:pass@localhost:5432/sre"); !errors.Is(err, ErrPostgresDriverMissing) {
		t.Fatalf("expected ErrPostgresDriverMissing when DATABASE_URL is set, got: %v", err)
	}
}
