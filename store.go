package main

import (
	"context"
	"strings"
)

// RecommendationStore abstracts persistence for approval queue items.
// Uses in-memory ApprovalStore locally, or PostgresStore when DATABASE_URL is set.
type RecommendationStore interface {
	List() []Recommendation
	HasLogID(logID string) bool
	AddIfNew(rec Recommendation) bool
	Decide(id, newStatus string) (Recommendation, error)
	SetExecutionResult(id, result string)
}

// NewStoreFromEnv returns the in-memory ApprovalStore when databaseURL is empty,
// or connects a pgxpool-backed PostgresStore when DATABASE_URL is provided.
// The returned cleanup function closes any open database pool.
func NewStoreFromEnv(ctx context.Context, databaseURL string) (RecommendationStore, string, func(), error) {
	if strings.TrimSpace(databaseURL) == "" {
		return NewApprovalStore(nil), "memory", func() {}, nil
	}
	pgStore, err := NewPostgresStore(ctx, databaseURL)
	if err != nil {
		return nil, "", func() {}, err
	}
	return pgStore, "postgres", pgStore.Close, nil
}
