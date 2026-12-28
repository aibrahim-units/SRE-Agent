package llm

import (
	"strings"

	"sre-agent/internal/domain"
)

// Client analyzes a single log entry and returns a structured fix recommendation.
type Client interface {
	AnalyzeLog(entry domain.LogEntry) (domain.RecommendationDraft, error)
}

// MockClient produces deterministic recommendations without calling any cloud API.
type MockClient struct{}

func (m MockClient) AnalyzeLog(entry domain.LogEntry) (domain.RecommendationDraft, error) {
	msg := strings.ToLower(entry.Message)
	switch {
	case strings.Contains(msg, "oomkilled"):
		return domain.RecommendationDraft{
			Suggestion: "Increase container memory limit from 512Mi to 1Gi and restart deployment.",
			Command:    "kubectl -n " + entry.Namespace + " set resources deploy/payments-api --limits=memory=1Gi",
			Risk:       "medium",
		}, nil
	case strings.Contains(msg, "connection refused"):
		return domain.RecommendationDraft{
			Suggestion: "Verify database Service/endpoints and restart worker after DB is reachable.",
			Command:    "kubectl -n " + entry.Namespace + " rollout restart deploy/orders-worker",
			Risk:       "low",
		}, nil
	default:
		return domain.RecommendationDraft{
			Suggestion: "Inspect ingress rollout status and check backend pod readiness.",
			Command:    "kubectl -n " + entry.Namespace + " rollout status deploy/nginx-ingress",
			Risk:       "low",
		}, nil
	}
}
