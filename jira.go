package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// JiraTicket represents a created Jira issue returned by JiraClient.
type JiraTicket struct {
	Key string `json:"key"`
	URL string `json:"url"`
}

// JiraClient creates tickets for full-stack developers when backend issues are detected.
type JiraClient interface {
	CreateTicket(rec Recommendation) (JiraTicket, error)
}

// MockJiraClient returns a synthetic ticket when JIRA_URL is not configured.
type MockJiraClient struct{}

func (m MockJiraClient) CreateTicket(rec Recommendation) (JiraTicket, error) {
	key := "MOCK-" + strings.TrimPrefix(rec.ID, "rec-")
	return JiraTicket{
		Key: key,
		URL: "https://jira.example.local/browse/" + key,
	}, nil
}

// HTTPJiraClient creates issues via Jira Cloud REST API v3.
type HTTPJiraClient struct {
	BaseURL    string
	Email      string
	APIToken   string
	ProjectKey string
	IssueType  string
	Client     *http.Client
}

func NewHTTPJiraClient(baseURL, email, apiToken, projectKey, issueType string) *HTTPJiraClient {
	if strings.TrimSpace(issueType) == "" {
		issueType = "Bug"
	}
	return &HTTPJiraClient{
		BaseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Email:      strings.TrimSpace(email),
		APIToken:   strings.TrimSpace(apiToken),
		ProjectKey: strings.TrimSpace(projectKey),
		IssueType:  strings.TrimSpace(issueType),
		Client:     &http.Client{Timeout: 10 * time.Second},
	}
}

func (j *HTTPJiraClient) CreateTicket(rec Recommendation) (JiraTicket, error) {
	summary := fmt.Sprintf("[%s/%s] %s", rec.Namespace, rec.Pod, truncate(rec.Issue, 80))
	bodyText := fmt.Sprintf(
		"Detected by SRE Agent\n\nNamespace: %s\nPod: %s\nRisk: %s\n\nIssue:\n%s\n\nSuggested Fix:\n%s\n\nProposed Command (NOT executed):\n%s",
		rec.Namespace, rec.Pod, rec.Risk, rec.Issue, rec.Suggestion, rec.Command,
	)

	payload := map[string]any{
		"fields": map[string]any{
			"project":   map[string]string{"key": j.ProjectKey},
			"summary":   summary,
			"issuetype": map[string]string{"name": j.IssueType},
			"description": map[string]any{
				"type":    "doc",
				"version": 1,
				"content": []map[string]any{
					{
						"type": "paragraph",
						"content": []map[string]any{
							{"type": "text", "text": bodyText},
						},
					},
				},
			},
			"labels": []string{"sre-agent", "backend", rec.Namespace},
		},
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return JiraTicket{}, fmt.Errorf("marshal jira payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, j.BaseURL+"/rest/api/3/issue", bytes.NewReader(raw))
	if err != nil {
		return JiraTicket{}, fmt.Errorf("create jira request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if j.Email != "" && j.APIToken != "" {
		req.SetBasicAuth(j.Email, j.APIToken)
	}

	client := j.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return JiraTicket{}, fmt.Errorf("jira request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return JiraTicket{}, fmt.Errorf("jira returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return JiraTicket{}, fmt.Errorf("decode jira response: %w", err)
	}
	if parsed.Key == "" {
		return JiraTicket{}, fmt.Errorf("jira response missing issue key")
	}

	return JiraTicket{
		Key: parsed.Key,
		URL: j.BaseURL + "/browse/" + parsed.Key,
	}, nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
