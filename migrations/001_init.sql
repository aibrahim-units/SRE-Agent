-- SRE Agent PostgreSQL schema
-- Designed for PgBouncer (transaction pooling) and high-throughput audit writes.

CREATE TABLE IF NOT EXISTS recommendations (
    id               TEXT PRIMARY KEY,
    log_id           TEXT NOT NULL UNIQUE,
    namespace        TEXT NOT NULL,
    pod              TEXT NOT NULL,
    issue            TEXT NOT NULL,
    suggestion       TEXT NOT NULL,
    command          TEXT NOT NULL,
    risk             TEXT NOT NULL CHECK (risk IN ('low', 'medium', 'high')),
    status           TEXT NOT NULL CHECK (status IN ('pending', 'approved', 'rejected')),
    execution_result TEXT NOT NULL DEFAULT '',
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
) WITH (fillfactor = 85);

-- Targeted index for dashboard queries (pending items sorted newest first).
CREATE INDEX IF NOT EXISTS idx_recommendations_status_updated
    ON recommendations (status, updated_at DESC);

-- Daily declarative partitioning for append-only audit logs.
-- Retention cleanup becomes an instant DROP TABLE instead of heavy DELETEs.
CREATE TABLE IF NOT EXISTS audit_events (
    id                BIGSERIAL,
    recommendation_id TEXT        NOT NULL,
    event_type        TEXT        NOT NULL,
    actor             TEXT        NOT NULL DEFAULT 'system',
    detail            TEXT        NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

-- Example initial daily partition (automate daily creation via cron/pg_partman).
CREATE TABLE IF NOT EXISTS audit_events_2026_12_27
    PARTITION OF audit_events
    FOR VALUES FROM ('2026-12-27 00:00:00+00') TO ('2026-12-28 00:00:00+00');

-- Safety net partition so writes never fail if a daily partition isn't pre-created yet.
CREATE TABLE IF NOT EXISTS audit_events_default
    PARTITION OF audit_events DEFAULT;

-- Runtime key-value settings (persists active agent_mode across pod restarts).
CREATE TABLE IF NOT EXISTS agent_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Production PostgreSQL tuning notes (apply in postgresql.conf / Cloud SQL flags):
--   * Put PgBouncer (transaction pooling, 50-100 server conns) in front of PostgreSQL.
--   * Keep checkpoint_completion_target = 0.9 and size max_wal_size generously.
--   * Use synchronous_commit = off ONLY for non-critical telemetry, NEVER for approvals.
--   * Batch high-volume audit inserts via multi-row INSERT or COPY.
