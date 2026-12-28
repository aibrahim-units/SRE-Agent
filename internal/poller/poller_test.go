package poller

import (
	"testing"
	"time"

	"sre-agent/internal/domain"
	"sre-agent/internal/store"
)

type stubLogReader struct {
	entries []domain.LogEntry
}

func (s stubLogReader) FetchRecentErrors() ([]domain.LogEntry, error) {
	return s.entries, nil
}

type stubUnsafeLLM struct {
	draft domain.RecommendationDraft
}

func (s stubUnsafeLLM) AnalyzeLog(_ domain.LogEntry) (domain.RecommendationDraft, error) {
	return s.draft, nil
}

func TestPoller_DeduplicatesAndBlocksUnsafeCommands(t *testing.T) {
	st := store.NewMemoryStore(nil)
	reader := &stubLogReader{
		entries: []domain.LogEntry{
			{ID: "l-1", Namespace: "orders", Pod: "orders-1", Level: "ERROR", Message: "connection refused"},
			{ID: "l-2", Namespace: "payments", Pod: "pay-1", Level: "ERROR", Message: "bad instruction"},
		},
	}
	client := stubUnsafeLLM{
		draft: domain.RecommendationDraft{
			Suggestion: "Unsafe suggestion",
			Command:    "kubectl delete ns payments",
			Risk:       "high",
		},
	}
	p := &Poller{
		Reader:   reader,
		LLM:      client,
		Store:    st,
		Interval: time.Second,
	}

	added, err := p.PollOnce()
	if err != nil {
		t.Fatalf("first poll failed: %v", err)
	}
	if added != 2 {
		t.Fatalf("expected 2 added items, got %d", added)
	}

	added, err = p.PollOnce()
	if err != nil {
		t.Fatalf("second poll failed: %v", err)
	}
	if added != 0 {
		t.Fatalf("expected 0 duplicates, got %d", added)
	}

	for _, item := range st.List() {
		if item.Status != "rejected" {
			t.Fatalf("expected unsafe command to be auto-rejected, got status %q for %s", item.Status, item.ID)
		}
	}
}
