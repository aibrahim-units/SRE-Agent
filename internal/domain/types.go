package domain

import "time"

// LogEntry represents a single log line pulled from EFK (Elasticsearch).
type LogEntry struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Namespace string    `json:"namespace"`
	Pod       string    `json:"pod"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
}

// RecommendationDraft is the strict JSON-like contract returned by an LLM client.
type RecommendationDraft struct {
	Suggestion string `json:"suggestion"`
	Command    string `json:"command"`
	Risk       string `json:"risk"` // "low", "medium", "high"
}

// Recommendation represents one AI-suggested fix waiting for a human decision.
type Recommendation struct {
	ID              string    `json:"id"`
	LogID           string    `json:"log_id"`
	Namespace       string    `json:"namespace"`
	Pod             string    `json:"pod"`
	Issue           string    `json:"issue"`
	Suggestion      string    `json:"suggestion"`
	Command         string    `json:"command"`
	Risk            string    `json:"risk"`   // "low", "medium", "high"
	Status          string    `json:"status"` // "pending", "approved", "rejected"
	ExecutionResult string    `json:"execution_result,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// JiraTicket represents a created Jira issue returned by a Jira client.
type JiraTicket struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

// PipelineEvent represents a failed GitHub Actions run sent to /webhooks/github-actions.
type PipelineEvent struct {
	Repo     string `json:"repo"`
	Workflow string `json:"workflow"`
	Actor    string `json:"actor"`
	Status   string `json:"status"`
	RunURL   string `json:"run_url"`
	Logs     string `json:"logs"`
}
