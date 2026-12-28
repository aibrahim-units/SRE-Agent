package poller

import (
	"context"
	"log"
	"time"

	"sre-agent/internal/domain"
	"sre-agent/internal/k8s"
	"sre-agent/internal/llm"
	"sre-agent/internal/logs"
	"sre-agent/internal/store"
)

// Poller periodically reads logs, analyzes unseen entries with an LLM,
// checks commands through k8s guardrails, and stores new recommendations.
type Poller struct {
	Reader   logs.Reader
	LLM      llm.Client
	Store    store.RecommendationStore
	Interval time.Duration
}

// PollOnce runs a single fetch-analyze-validate-store cycle and returns how many new items were added.
func (p *Poller) PollOnce() (int, error) {
	entries, err := p.Reader.FetchRecentErrors()
	if err != nil {
		return 0, err
	}

	added := 0
	for _, entry := range entries {
		if p.Store.HasLogID(entry.ID) {
			continue
		}

		draft, err := p.LLM.AnalyzeLog(entry)
		if err != nil {
			log.Printf("poller: llm error for log %s: %v", entry.ID, err)
			continue
		}

		rec := domain.Recommendation{
			ID:         "rec-" + entry.ID,
			LogID:      entry.ID,
			Namespace:  entry.Namespace,
			Pod:        entry.Pod,
			Issue:      entry.Message,
			Suggestion: draft.Suggestion,
			Command:    draft.Command,
			Risk:       draft.Risk,
			Status:     "pending",
			UpdatedAt:  time.Now().UTC(),
		}
		if _, err := k8s.ValidateCommand(rec.Command); err != nil {
			rec.Status = "rejected"
			rec.ExecutionResult = err.Error()
		}

		if p.Store.AddIfNew(rec) {
			added++
		}
	}
	return added, nil
}

// Run loops on p.Interval until ctx is cancelled (graceful Kubernetes shutdown).
func (p *Poller) Run(ctx context.Context) {
	interval := p.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("poller stopped: %v", ctx.Err())
			return
		case <-ticker.C:
			added, err := p.PollOnce()
			if err != nil {
				log.Printf("poller error: %v", err)
				continue
			}
			if added > 0 {
				log.Printf("poller added %d new recommendation(s)", added)
			}
		}
	}
}
