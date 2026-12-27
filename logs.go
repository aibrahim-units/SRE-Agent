package main

import "time"

// LogEntry represents a single log line pulled from EFK (Elasticsearch).
// The `json:"..."` tags control how Go names each field when sending JSON.
type LogEntry struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Namespace string    `json:"namespace"`
	Pod       string    `json:"pod"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
}

// LogReader is an interface: any source that can return recent error logs
// satisfies it (today: MockLogReader; later: ElasticsearchLogReader).
type LogReader interface {
	FetchRecentErrors() ([]LogEntry, error)
}

// MockLogReader returns fake GKE/EFK error logs so we can build and test
// safely on our laptop without connecting to a real cluster.
type MockLogReader struct{}

// FetchRecentErrors returns sample Kubernetes incidents in memory.
func (m MockLogReader) FetchRecentErrors() ([]LogEntry, error) {
	now := time.Now().UTC()
	return []LogEntry{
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
