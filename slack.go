package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// PipelineEvent represents a failed GitHub Actions run sent to /webhooks/github-actions.
type PipelineEvent struct {
	Repo     string `json:"repo"`
	Workflow string `json:"workflow"`
	Actor    string `json:"actor"`
	Status   string `json:"status"`
	RunURL   string `json:"run_url"`
	Logs     string `json:"logs"`
}

// Notifier delivers alerts to Slack (or logs locally when SLACK_WEBHOOK_URL is unset).
type Notifier interface {
	NotifyTicketCreated(rec Recommendation, ticket JiraTicket, ownerMention string) error
	NotifyPipelineFailure(ev PipelineEvent, draft RecommendationDraft) error
}

// LogNotifier writes Slack-style alerts to stdout for safe local development.
type LogNotifier struct{}

func (n LogNotifier) NotifyTicketCreated(rec Recommendation, ticket JiraTicket, ownerMention string) error {
	log.Printf("[MOCK SLACK] %s Jira ticket %s created (%s) for %s/%s — please assign to the right full-stack developer.",
		ownerMention, ticket.Key, ticket.URL, rec.Namespace, rec.Pod)
	return nil
}

func (n LogNotifier) NotifyPipelineFailure(ev PipelineEvent, draft RecommendationDraft) error {
	log.Printf("[MOCK SLACK] @%s pipeline %s in %s failed (%s). Fix: %s | Run: %s",
		ev.Actor, ev.Workflow, ev.Repo, ev.Status, draft.Suggestion, ev.RunURL)
	return nil
}

// SlackWebhookNotifier sends formatted messages to a Slack Incoming Webhook URL.
type SlackWebhookNotifier struct {
	WebhookURL string
	Client     *http.Client
}

func NewSlackWebhookNotifier(webhookURL string) *SlackWebhookNotifier {
	return &SlackWebhookNotifier{
		WebhookURL: strings.TrimSpace(webhookURL),
		Client:     &http.Client{Timeout: 5 * time.Second},
	}
}

func (s *SlackWebhookNotifier) post(text string) error {
	raw, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return fmt.Errorf("marshal slack payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, s.WebhookURL, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("create slack request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("slack request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("slack returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func (s *SlackWebhookNotifier) NotifyTicketCreated(rec Recommendation, ticket JiraTicket, ownerMention string) error {
	target := strings.TrimSpace(ownerMention)
	if target == "" {
		target = "<!here>"
	}
	msg := fmt.Sprintf(
		"%s *New Jira ticket created for backend incident*\n• *Ticket:* <%s|%s>\n• *Workload:* `%s/%s` (risk: `%s`)\n• *Issue:* %s\n• *Suggested Fix:* %s\n_Please assign this ticket to the intended full-stack developer._",
		target, ticket.URL, ticket.Key, rec.Namespace, rec.Pod, rec.Risk, rec.Issue, rec.Suggestion,
	)
	return s.post(msg)
}

func (s *SlackWebhookNotifier) NotifyPipelineFailure(ev PipelineEvent, draft RecommendationDraft) error {
	msg := fmt.Sprintf(
		"<!here> *GitHub Actions pipeline failed* (triggered by *@%s*)\n• *Repo:* `%s`\n• *Workflow:* `%s`\n• *Run:* <%s|View Run>\n• *Likely Cause:* %s\n• *How to Fix:* %s",
		ev.Actor, ev.Repo, ev.Workflow, ev.RunURL, truncate(ev.Logs, 240), draft.Suggestion,
	)
	return s.post(msg)
}
