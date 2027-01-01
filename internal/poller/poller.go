package poller

import (
	"context"
	"log"
	"time"

	"sre-agent/internal/domain"
	"sre-agent/internal/k8s"
	"sre-agent/internal/llm"
	"sre-agent/internal/logs"
	"sre-agent/internal/security"
	"sre-agent/internal/store"
)

// Poller periodically reads logs, analyzes unseen entries with an LLM,
// checks commands through k8s guardrails, and stores new recommendations.
type Poller struct {
	Reader   logs.Reader
	LLM      llm.Client
	Guard    llm.SafetyGuard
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

		safeMsg := security.SanitizeForLLM(entry.Message, 2000)
		safeEntry := entry
		safeEntry.Message = safeMsg

		if flagged, reason := security.DetectPromptInjection(entry.Message); flagged {
			rec := domain.Recommendation{
				ID:              "rec-" + entry.ID,
				LogID:           entry.ID,
				Namespace:       entry.Namespace,
				Pod:             entry.Pod,
				Issue:           safeMsg,
				Suggestion:      "Blocked: potential prompt injection detected in log entry.",
				Command:         "",
				Risk:            "high",
				Status:          "rejected",
				ExecutionResult: "prompt injection blocked by guardrails: " + reason,
				UpdatedAt:       time.Now().UTC(),
			}
			if p.Store.AddIfNew(rec) {
				added++
			}
			continue
		}

		if p.Guard != nil {
			safe, reason, gErr := p.Guard.Check(safeMsg)
			if gErr != nil {
				log.Printf("poller: safety guard error for log %s (fail-closed): %v", entry.ID, gErr)
				continue
			}
			if !safe {
				rec := domain.Recommendation{
					ID:              "rec-" + entry.ID,
					LogID:           entry.ID,
					Namespace:       entry.Namespace,
					Pod:             entry.Pod,
					Issue:           safeMsg,
					Suggestion:      "Blocked: secondary safety guard flagged this log entry.",
					Command:         "",
					Risk:            "high",
					Status:          "rejected",
					ExecutionResult: "blocked by safety guard: " + reason,
					UpdatedAt:       time.Now().UTC(),
				}
				if p.Store.AddIfNew(rec) {
					added++
				}
				continue
			}
		}

		draft, err := p.LLM.AnalyzeLog(safeEntry)
		if err != nil {
			log.Printf("poller: llm error for log %s: %v", entry.ID, err)
			continue
		}

		rec := domain.Recommendation{
			ID:         "rec-" + entry.ID,
			LogID:      entry.ID,
			Namespace:  entry.Namespace,
			Pod:        entry.Pod,
			Issue:      safeMsg,
			Suggestion: security.SanitizeForLLM(draft.Suggestion, 600),
			Command:    security.SanitizeForLLM(draft.Command, 300),
			Risk:       security.NormalizeRisk(draft.Risk),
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
