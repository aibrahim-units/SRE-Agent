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

// parseSlackUserMap parses comma-separated "github_user=SLACK_USER_ID" pairs.
// Keys are normalized to lowercase so lookups are case-insensitive.
func parseSlackUserMap(raw string) map[string]string {
	out := make(map[string]string)
	for _, entry := range strings.Split(raw, ",") {
		kv := strings.SplitN(strings.TrimSpace(entry), "=", 2)
		if len(kv) != 2 {
			continue
		}
		ghUser := strings.ToLower(strings.TrimSpace(kv[0]))
		slackID := strings.TrimSpace(kv[1])
		slackID = strings.TrimPrefix(slackID, "<@")
		slackID = strings.TrimSuffix(slackID, ">")
		if ghUser != "" && slackID != "" {
			out[ghUser] = slackID
		}
	}
	return out
}

// formatSlackActorMention returns "<@U...>" when mapped, else "@actor" (or "<!here>").
func formatSlackActorMention(actor string, userMap map[string]string) string {
	trimmed := strings.TrimSpace(actor)
	if trimmed == "" {
		return "<!here>"
	}
	if id, ok := userMap[strings.ToLower(trimmed)]; ok && id != "" {
		return fmt.Sprintf("<@%s>", id)
	}
	return "@" + trimmed
}

// LogNotifier writes Slack-style alerts to stdout for safe local development.
type LogNotifier struct {
	UserMap map[string]string
}

func (n LogNotifier) NotifyTicketCreated(rec Recommendation, ticket JiraTicket, ownerMention string) error {
	prefix := ""
	if target := strings.TrimSpace(ownerMention); target != "" {
		prefix = target + " "
	}
	log.Printf("[MOCK SLACK] %sJira ticket %s created (%s) for %s/%s — please assign to the right full-stack developer.",
		prefix, ticket.Key, ticket.URL, rec.Namespace, rec.Pod)
	return nil
}

func (n LogNotifier) NotifyPipelineFailure(ev PipelineEvent, draft RecommendationDraft) error {
	mention := formatSlackActorMention(ev.Actor, n.UserMap)
	log.Printf("[MOCK SLACK] %s pipeline %s in %s failed (%s). Fix: %s | Run: %s",
		mention, ev.Workflow, ev.Repo, ev.Status, draft.Suggestion, ev.RunURL)
	return nil
}

// SlackWebhookNotifier sends formatted messages to a Slack Incoming Webhook URL.
type SlackWebhookNotifier struct {
	WebhookURL string
	UserMap    map[string]string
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
	mention := formatSlackActorMention(ev.Actor, s.UserMap)
	msg := fmt.Sprintf(
		"<!here> *GitHub Actions pipeline failed* (triggered by *%s*)\n• *Repo:* `%s`\n• *Workflow:* `%s`\n• *Run:* <%s|View Run>\n• *Likely Cause:* %s\n• *How to Fix:* %s",
		mention, ev.Repo, ev.Workflow, ev.RunURL, truncate(ev.Logs, 240), draft.Suggestion,
	)
	return s.post(msg)
}
