package logs

import (
	"time"

	"sre-agent/internal/domain"
)

// Reader returns recent error logs from a log backend (EFK or mock).
type Reader interface {
	FetchRecentErrors() ([]domain.LogEntry, error)
}

// MockReader returns fake GKE/EFK error logs for safe local development.
type MockReader struct{}

// FetchRecentErrors returns sample Kubernetes incidents in memory.
func (m MockReader) FetchRecentErrors() ([]domain.LogEntry, error) {
	now := time.Now().UTC()
	return []domain.LogEntry{
		{
			ID:        "log-001",
			Timestamp: now.Add(-4 * time.Minute),
			Namespace: "payments",
			Pod:       "payments-api-7d9f8c-x2k9p",
			Level:     "ERROR",
			Message:   "OOMKilled: container exceeded memory limit (512Mi)",
		},
		{
			ID:        "log-002",
			Timestamp: now.Add(-2 * time.Minute),
			Namespace: "orders",
			Pod:       "orders-worker-5b4c2d-m9q1z",
			Level:     "ERROR",
			Message:   "dial tcp 10.0.12.4:5432: connect: connection refused",
		},
		{
			ID:        "log-003",
			Timestamp: now.Add(-30 * time.Second),
			Namespace: "ingress",
			Pod:       "nginx-ingress-6f8a1b-r4t7v",
			Level:     "WARN",
			Message:   "upstream timed out (110: Connection timed out) while reading response header",
		},
	}, nil
}
