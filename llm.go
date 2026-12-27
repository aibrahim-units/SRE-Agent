package main

import "strings"

// RecommendationDraft is the strict JSON-like contract returned by an LLM client.
type RecommendationDraft struct {
	Suggestion string `json:"suggestion"`
	Command    string `json:"command"`
	Risk       string `json:"risk"` // "low", "medium", "high"
}

// LLMClient analyzes a single log entry and returns a structured fix recommendation.
// Today: MockLLMClient. Later: Gemini/OpenAI HTTP client reading LLM_API_KEY from env.
type LLMClient interface {
	AnalyzeLog(entry LogEntry) (RecommendationDraft, error)
}

// MockLLMClient produces deterministic recommendations without calling any cloud API.
type MockLLMClient struct{}

func (m MockLLMClient) AnalyzeLog(entry LogEntry) (RecommendationDraft, error) {
	msg := strings.ToLower(entry.Message)
	switch {
	case strings.Contains(msg, "oomkilled"):
		return RecommendationDraft{
			Suggestion: "Increase container memory limit from 512Mi to 1Gi and restart deployment.",
			Command:    "kubectl -n " + entry.Namespace + " set resources deploy/payments-api --limits=memory=1Gi",
			Risk:       "medium",
		}, nil
	case strings.Contains(msg, "connection refused"):
		return RecommendationDraft{
			Suggestion: "Verify database Service/endpoints and restart worker after DB is reachable.",
			Command:    "kubectl -n " + entry.Namespace + " rollout restart deploy/orders-worker",
			Risk:       "low",
		}, nil
	default:
		return RecommendationDraft{
			Suggestion: "Inspect ingress rollout status and check backend pod readiness.",
			Command:    "kubectl -n " + entry.Namespace + " rollout status deploy/nginx-ingress",
			Risk:       "low",
		}, nil
	}
}
