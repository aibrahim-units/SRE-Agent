package main

import (
	"errors"
	"fmt"
	"strings"
)

// ErrPostgresDriverMissing is returned when DATABASE_URL is configured but the
// binary has not yet been compiled with a PostgreSQL driver (e.g., github.com/jackc/pgx/v5).
var ErrPostgresDriverMissing = errors.New("postgresql driver not compiled into this build")

// RecommendationStore abstracts persistence for approval queue items.
// Today: in-memory ApprovalStore. Next: pgx/v5-backed PostgresStore using migrations/001_init.sql.
type RecommendationStore interface {
	List() []Recommendation
	HasLogID(logID string) bool
	AddIfNew(rec Recommendation) bool
	Decide(id, newStatus string) (Recommendation, error)
	SetExecutionResult(id, result string)
}

// NewStoreFromEnv returns the in-memory ApprovalStore when databaseURL is empty.
// If databaseURL is set, it returns ErrPostgresDriverMissing explicitly rather than
// silently dropping persistence.
func NewStoreFromEnv(databaseURL string) (RecommendationStore, string, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return NewApprovalStore(nil), "memory", nil
	}
	return nil, "", fmt.Errorf("%w: add pgx/v5 adapter to connect to DATABASE_URL", ErrPostgresDriverMissing)
}
