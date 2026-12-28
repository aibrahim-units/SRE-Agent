package store

import (
	"errors"
	"sync"
	"time"

	"sre-agent/internal/domain"
)

// ErrNotFound is returned when a recommendation ID does not exist.
var ErrNotFound = errors.New("recommendation not found")

// ErrAlreadyDecided stops double-approval / double-execution of the same fix.
var ErrAlreadyDecided = errors.New("recommendation already decided")

// MemoryStore holds recommendations safely in memory for local dev and tests.
type MemoryStore struct {
	mu    sync.Mutex
	items []domain.Recommendation
}

func NewMemoryStore(initial []domain.Recommendation) *MemoryStore {
	return &MemoryStore{items: initial}
}

func (s *MemoryStore) List() []domain.Recommendation {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]domain.Recommendation, len(s.items))
	copy(out, s.items)
	return out
}

func (s *MemoryStore) Decide(id, newStatus string) (domain.Recommendation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.items {
		if s.items[i].ID != id {
			continue
		}
		if s.items[i].Status != "pending" {
			return domain.Recommendation{}, ErrAlreadyDecided
		}
		s.items[i].Status = newStatus
		s.items[i].UpdatedAt = time.Now().UTC()
		return s.items[i], nil
	}
	return domain.Recommendation{}, ErrNotFound
}

func (s *MemoryStore) HasLogID(logID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, item := range s.items {
		if item.LogID == logID {
			return true
		}
	}
	return false
}

func (s *MemoryStore) AddIfNew(rec domain.Recommendation) bool {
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

func (s *MemoryStore) SetExecutionResult(id, result string) {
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
