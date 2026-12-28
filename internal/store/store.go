package store

import (
	"context"
	"strings"

	"sre-agent/internal/domain"
)

// RecommendationStore abstracts persistence for approval queue items.
// Uses in-memory MemoryStore locally, or PostgresStore when DATABASE_URL is set.
type RecommendationStore interface {
	List() []domain.Recommendation
	HasLogID(logID string) bool
	AddIfNew(rec domain.Recommendation) bool
	Decide(id, newStatus string) (domain.Recommendation, error)
	SetExecutionResult(id, result string)
}

// NewFromEnv returns an in-memory store when databaseURL is empty,
// or connects a pgxpool-backed PostgresStore when DATABASE_URL is provided.
func NewFromEnv(ctx context.Context, databaseURL string) (RecommendationStore, string, func(), error) {
	if strings.TrimSpace(databaseURL) == "" {
		return NewMemoryStore(nil), "memory", func() {}, nil
	}
	pgStore, err := NewPostgresStore(ctx, databaseURL)
	if err != nil {
		return nil, "", func() {}, err
	}
	return pgStore, "postgres", pgStore.Close, nil
}
