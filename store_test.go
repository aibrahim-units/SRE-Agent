package main

import (
	"context"
	"testing"
)

func TestNewStoreFromEnv(t *testing.T) {
	store, backend, cleanup, err := NewStoreFromEnv(context.Background(), "")
	if err != nil {
		t.Fatalf("expected nil error for empty DATABASE_URL, got: %v", err)
	}
	defer cleanup()
	if backend != "memory" {
		t.Fatalf("expected memory backend, got %q", backend)
	}
	if !store.AddIfNew(Recommendation{ID: "rec-a", LogID: "log-a", Status: "pending"}) {
		t.Fatalf("expected first AddIfNew to succeed")
	}
	if store.AddIfNew(Recommendation{ID: "rec-a-dup", LogID: "log-a", Status: "pending"}) {
		t.Fatalf("expected duplicate LogID AddIfNew to return false")
	}

	if _, _, _, err := NewStoreFromEnv(context.Background(), "not-a-valid-dsn://bad"); err == nil {
		t.Fatalf("expected error for invalid DATABASE_URL, got nil")
	}
}
