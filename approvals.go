package main

import (
	"errors"
	"sync"
	"time"
)

// ErrNotFound is returned when a recommendation ID does not exist.
var ErrNotFound = errors.New("recommendation not found")

// ErrAlreadyDecided stops double-approval / double-execution of the same fix.
var ErrAlreadyDecided = errors.New("recommendation already decided")

// Recommendation represents one AI-suggested fix waiting for a human decision.
type Recommendation struct {
	ID              string    `json:"id"`
	LogID           string    `json:"log_id"`
	Namespace       string    `json:"namespace"`
	Pod             string    `json:"pod"`
	Issue           string    `json:"issue"`
	Suggestion      string    `json:"suggestion"`
	Command         string    `json:"command"`
	Risk            string    `json:"risk"`   // "low", "medium", "high"
	Status          string    `json:"status"` // "pending", "approved", "rejected"
	ExecutionResult string    `json:"execution_result,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// ApprovalStore holds recommendations safely in memory.
// sync.Mutex prevents data races when two HTTP requests arrive at the same time.
// (Later we swap this in-memory store for PostgreSQL!)
type ApprovalStore struct {
	mu    sync.Mutex
	items []Recommendation
}

func NewApprovalStore(initial []Recommendation) *ApprovalStore {
	return &ApprovalStore{items: initial}
}

// List returns a copy of all recommendations so callers cannot mutate internal state.
func (s *ApprovalStore) List() []Recommendation {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Recommendation, len(s.items))
	copy(out, s.items)
	return out
}

// Decide changes a "pending" recommendation to "approved" or "rejected".
func (s *ApprovalStore) Decide(id, newStatus string) (Recommendation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.items {
		if s.items[i].ID != id {
			continue
		}
		if s.items[i].Status != "pending" {
			return Recommendation{}, ErrAlreadyDecided
		}
		s.items[i].Status = newStatus
		s.items[i].UpdatedAt = time.Now().UTC()
		return s.items[i], nil
	}
	return Recommendation{}, ErrNotFound
}

// HasLogID reports whether a recommendation for logID already exists.
func (s *ApprovalStore) HasLogID(logID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, item := range s.items {
		if item.LogID == logID {
			return true
		}
	}
	return false
}

// AddIfNew appends rec only if no existing recommendation shares its LogID.
func (s *ApprovalStore) AddIfNew(rec Recommendation) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, item := range s.items {
		if item.LogID == rec.LogID {
			return false
		}
	}
	s.items = append(s.items, rec)
	return true
}

// SetExecutionResult records the dry-run or live execution outcome.
func (s *ApprovalStore) SetExecutionResult(id, result string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.items {
		if s.items[i].ID == id {
			s.items[i].ExecutionResult = result
			s.items[i].UpdatedAt = time.Now().UTC()
			return
		}
	}
}

// buildRecommendations analyzes logs using LLMClient and checks every proposed
// command through ValidateCommand before adding it to the approval queue.
func buildRecommendations(logs []LogEntry, llm LLMClient) []Recommendation {
	now := time.Now().UTC()
	recs := make([]Recommendation, 0, len(logs))
	for _, entry := range logs {
		draft, err := llm.AnalyzeLog(entry)
		if err != nil {
			continue
		}
		rec := Recommendation{
			ID:         "rec-" + entry.ID,
			LogID:      entry.ID,
			Namespace:  entry.Namespace,
			Pod:        entry.Pod,
			Issue:      entry.Message,
			Suggestion: draft.Suggestion,
			Command:    draft.Command,
			Risk:       draft.Risk,
			Status:     "pending",
			UpdatedAt:  now,
		}
		if _, err := ValidateCommand(rec.Command); err != nil {
			rec.Status = "rejected"
			rec.ExecutionResult = err.Error()
		}
		recs = append(recs, rec)
	}
	return recs
}
