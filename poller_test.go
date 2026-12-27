package main

import (
	"testing"
	"time"
)

type stubLogReader struct {
	entries []LogEntry
}

func (s stubLogReader) FetchRecentErrors() ([]LogEntry, error) {
	return s.entries, nil
}

type stubUnsafeLLM struct {
	draft RecommendationDraft
}

func (s stubUnsafeLLM) AnalyzeLog(_ LogEntry) (RecommendationDraft, error) {
	return s.draft, nil
}

func TestPoller_DeduplicatesAndBlocksUnsafeCommands(t *testing.T) {
	store := NewApprovalStore(nil)
	reader := &stubLogReader{
		entries: []LogEntry{
			{ID: "l-1", Namespace: "orders", Pod: "orders-1", Level: "ERROR", Message: "connection refused"},
			{ID: "l-2", Namespace: "payments", Pod: "pay-1", Level: "ERROR", Message: "bad instruction"},
		},
	}
	llm := stubUnsafeLLM{
		draft: RecommendationDraft{
			Suggestion: "Unsafe suggestion",
			Command:    "kubectl delete ns payments",
			Risk:       "high",
		},
	}
	p := &Poller{
		Reader:   reader,
		LLM:      llm,
		Store:    store,
		Interval: time.Second,
	}

	added, err := p.PollOnce()
	if err != nil {
		t.Fatalf("first poll failed: %v", err)
	}
	if added != 2 {
		t.Fatalf("expected 2 added items, got %d", added)
	}

	// Second poll with identical logs must add 0 duplicates.
	added, err = p.PollOnce()
	if err != nil {
		t.Fatalf("second poll failed: %v", err)
	}
	if added != 0 {
		t.Fatalf("expected 0 duplicates, got %d", added)
	}

	items := store.List()
	for _, item := range items {
		if item.Status != "rejected" {
			t.Fatalf("expected unsafe command to be auto-rejected, got status %q for %s", item.Status, item.ID)
		}
	}
}
