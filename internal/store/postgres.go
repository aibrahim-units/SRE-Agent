package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sre-agent/internal/domain"
)

// PostgresStore implements RecommendationStore and domain.ModeStore backed by PostgreSQL (pgxpool).
// Uses simple query protocol mode for compatibility with PgBouncer transaction pooling.
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 10
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(pingCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

func (p *PostgresStore) Close() {
	if p.pool != nil {
		p.pool.Close()
	}
}

func (p *PostgresStore) List() []domain.Recommendation {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := p.pool.Query(ctx, `
		SELECT id, log_id, namespace, pod, issue, suggestion, command, risk, status, execution_result, updated_at
		FROM recommendations
		ORDER BY updated_at DESC
	`)
	if err != nil {
		log.Printf("postgres List error: %v", err)
		return nil
	}
	defer rows.Close()

	var out []domain.Recommendation
	for rows.Next() {
		var r domain.Recommendation
		if err := rows.Scan(
			&r.ID, &r.LogID, &r.Namespace, &r.Pod, &r.Issue,
			&r.Suggestion, &r.Command, &r.Risk, &r.Status, &r.ExecutionResult, &r.UpdatedAt,
		); err != nil {
			log.Printf("postgres List scan error: %v", err)
			return out
		}
		out = append(out, r)
	}
	return out
}

func (p *PostgresStore) HasLogID(logID string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var exists bool
	if err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM recommendations WHERE log_id = $1)`, logID).Scan(&exists); err != nil {
		log.Printf("postgres HasLogID error: %v", err)
		return false
	}
	return exists
}

func (p *PostgresStore) AddIfNew(rec domain.Recommendation) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		log.Printf("postgres AddIfNew begin error: %v", err)
		return false
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO recommendations (id, log_id, namespace, pod, issue, suggestion, command, risk, status, execution_result, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (log_id) DO NOTHING
	`, rec.ID, rec.LogID, rec.Namespace, rec.Pod, rec.Issue, rec.Suggestion, rec.Command, rec.Risk, rec.Status, rec.ExecutionResult, rec.UpdatedAt)
	if err != nil {
		log.Printf("postgres AddIfNew insert error: %v", err)
		return false
	}
	if tag.RowsAffected() == 0 {
		return false
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events (recommendation_id, event_type, actor, detail)
		VALUES ($1, $2, 'poller', $3)
	`, rec.ID, "created_"+rec.Status, rec.Command); err != nil {
		log.Printf("postgres AddIfNew audit error: %v", err)
		return false
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("postgres AddIfNew commit error: %v", err)
		return false
	}
	return true
}

func (p *PostgresStore) Decide(id, newStatus string) (domain.Recommendation, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return domain.Recommendation{}, fmt.Errorf("begin decide tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rec domain.Recommendation
	err = tx.QueryRow(ctx, `
		UPDATE recommendations
		SET status = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'pending'
		RETURNING id, log_id, namespace, pod, issue, suggestion, command, risk, status, execution_result, updated_at
	`, id, newStatus).Scan(
		&rec.ID, &rec.LogID, &rec.Namespace, &rec.Pod, &rec.Issue,
		&rec.Suggestion, &rec.Command, &rec.Risk, &rec.Status, &rec.ExecutionResult, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if checkErr := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM recommendations WHERE id = $1)`, id).Scan(&exists); checkErr == nil && exists {
			return domain.Recommendation{}, ErrAlreadyDecided
		}
		return domain.Recommendation{}, ErrNotFound
	}
	if err != nil {
		return domain.Recommendation{}, fmt.Errorf("update recommendation: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events (recommendation_id, event_type, actor, detail)
		VALUES ($1, $2, 'human', $3)
	`, rec.ID, "decision_"+newStatus, rec.Command); err != nil {
		return domain.Recommendation{}, fmt.Errorf("insert audit event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Recommendation{}, fmt.Errorf("commit decide tx: %w", err)
	}
	return rec, nil
}

func (p *PostgresStore) SetExecutionResult(id, result string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		log.Printf("postgres SetExecutionResult begin error: %v", err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE recommendations
		SET execution_result = $2, updated_at = NOW()
		WHERE id = $1
	`, id, result); err != nil {
		log.Printf("postgres SetExecutionResult update error: %v", err)
		return
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events (recommendation_id, event_type, actor, detail)
		VALUES ($1, 'execution_result', 'executor', $2)
	`, id, result); err != nil {
		log.Printf("postgres SetExecutionResult audit error: %v", err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("postgres SetExecutionResult commit error: %v", err)
	}
}

const agentModeSettingKey = "agent_mode"

// GetMode returns the persisted operating mode from agent_settings, or "" if unset.
func (p *PostgresStore) GetMode(ctx context.Context) (string, error) {
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var value string
	err := p.pool.QueryRow(queryCtx, `
		SELECT value FROM agent_settings WHERE key = $1
	`, agentModeSettingKey).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

// SetMode persists the operating mode and records an audit event transactionally.
func (p *PostgresStore) SetMode(ctx context.Context, mode string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin set mode tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO agent_settings (key, value, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()
	`, agentModeSettingKey, mode); err != nil {
		return fmt.Errorf("upsert agent_settings: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events (recommendation_id, event_type, actor, detail)
		VALUES ('system', 'mode_switched', 'human', $1)
	`, mode); err != nil {
		return fmt.Errorf("insert mode audit event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit set mode tx: %w", err)
	}
	return nil
}
