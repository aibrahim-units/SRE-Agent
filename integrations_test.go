package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPJiraClient_CreateTicket(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/3/issue" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "sre@example.com" || pass != "tok" {
			t.Errorf("unexpected basic auth: ok=%v user=%q", ok, user)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"key": "SRE-42"})
	}))
	defer srv.Close()

	client := NewHTTPJiraClient(srv.URL, "sre@example.com", "tok", "SRE", "Bug")
	ticket, err := client.CreateTicket(Recommendation{
		ID:         "rec-1",
		Namespace:  "payments",
		Pod:        "payments-api-1",
		Risk:       "medium",
		Issue:      "OOMKilled",
		Suggestion: "Increase memory limit",
		Command:    "kubectl -n payments set resources deploy/payments-api --limits=memory=1Gi",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ticket.Key != "SRE-42" || !strings.HasSuffix(ticket.URL, "/browse/SRE-42") {
		t.Fatalf("unexpected ticket: %+v", ticket)
	}
}

func TestSlackWebhookNotifier(t *testing.T) {
	var received []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		received = append(received, body["text"])
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewSlackWebhookNotifier(srv.URL)
	if err := n.NotifyTicketCreated(
		Recommendation{Namespace: "backend", Pod: "api-1", Risk: "medium", Issue: "500 errors", Suggestion: "Check DB pool"},
		JiraTicket{Key: "SRE-9", URL: "https://jira.example.com/browse/SRE-9"},
		"<@U12345>",
	); err != nil {
		t.Fatalf("ticket notify failed: %v", err)
	}
	if err := n.NotifyPipelineFailure(
		PipelineEvent{Repo: "org/backend", Workflow: "CI", Actor: "alice", Status: "failure", RunURL: "https://github.com/org/backend/actions/runs/1", Logs: "connection refused"},
		RecommendationDraft{Suggestion: "Restart service"},
	); err != nil {
		t.Fatalf("pipeline notify failed: %v", err)
	}
	if len(received) != 2 {
		t.Fatalf("expected 2 slack messages, got %d", len(received))
	}
	if !strings.Contains(received[0], "SRE-9") || !strings.Contains(received[0], "<@U12345>") {
		t.Fatalf("unexpected ticket slack message: %q", received[0])
	}
	if !strings.Contains(received[1], "@alice") || !strings.Contains(received[1], "Restart service") {
		t.Fatalf("unexpected pipeline slack message: %q", received[1])
	}
}

func TestVerifyGitHubSignature(t *testing.T) {
	secret := "test-secret"
	body := []byte(`{"repo":"org/backend","actor":"bob","status":"failure","logs":"OOMKilled"}`)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	goodSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !verifyGitHubSignature(secret, body, goodSig) {
		t.Fatalf("expected valid HMAC signature to pass")
	}
	if verifyGitHubSignature(secret, body, "sha256=deadbeef") {
		t.Fatalf("expected invalid HMAC signature to fail")
	}
	if verifyGitHubSignature(secret, body, "") {
		t.Fatalf("expected empty signature to fail when secret is set")
	}
	if !verifyGitHubSignature("", body, "") {
		t.Fatalf("expected signature check to skip when secret is empty")
	}
}

func TestParseSlackUserMapAndMention(t *testing.T) {
	m := parseSlackUserMap(" Alice=U012AB3CD , badentry, bob=<@U045EF6GH>, =missing ")
	if len(m) != 2 {
		t.Fatalf("expected 2 valid mappings, got %d (%v)", len(m), m)
	}
	if got := formatSlackActorMention("alice", m); got != "<@U012AB3CD>" {
		t.Fatalf("expected <@U012AB3CD>, got %q", got)
	}
	if got := formatSlackActorMention("Bob", m); got != "<@U045EF6GH>" {
		t.Fatalf("expected <@U045EF6GH>, got %q", got)
	}
	if got := formatSlackActorMention("charlie", m); got != "@charlie" {
		t.Fatalf("expected fallback @charlie, got %q", got)
	}
	if got := formatSlackActorMention("", m); got != "<!here>" {
		t.Fatalf("expected <!here> for empty actor, got %q", got)
	}
}
