package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// homeTemplate uses html/template so Go automatically escapes user/log text
// (protecting our Web UI against XSS injection attacks!).
var homeTemplate = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>SRE Agent — Approval Queue</title>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 900px; margin: 32px auto; padding: 0 16px; background: #f8fafc; color: #0f172a; }
    h1 { margin-bottom: 4px; }
    .sub { color: #475569; margin-top: 0; }
    .card { background: #fff; border: 1px solid #cbd5e1; border-radius: 10px; padding: 16px; margin: 14px 0; }
    .meta { font-size: 13px; color: #475569; margin-bottom: 8px; }
    code { background: #f1f5f9; padding: 4px 8px; border-radius: 6px; display: inline-block; margin: 6px 0; font-size: 13px; }
    .badge { display: inline-block; padding: 2px 8px; border-radius: 999px; font-size: 12px; font-weight: 600; text-transform: uppercase; }
    .pending { background: #fef3c7; color: #92400e; }
    .approved { background: #dcfce7; color: #166534; }
    .rejected { background: #fee2e2; color: #991b1b; }
    .actions { margin-top: 10px; display: flex; gap: 8px; }
    button { border: 0; padding: 8px 14px; border-radius: 6px; cursor: pointer; font-weight: 600; }
    .btn-approve { background: #16a34a; color: #fff; }
    .btn-reject { background: #dc2626; color: #fff; }
    .links { font-size: 13px; margin-top: 20px; color: #475569; }
  </style>
</head>
<body>
  <h1>GKE + EFK SRE Agent</h1>
  <p class="sub">
    Agent Mode: <strong>{{.AgentMode}}</strong>
    {{if eq .AgentMode "ticket"}}(Manual DevOps — Jira tickets only; execution paused){{else}}(On-Call / Vacation SRE — HITL approval execution enabled){{end}}
    &middot; Executor: <strong>{{.Mode}}</strong>
  </p>
  <form method="POST" action="/mode" style="margin-bottom:14px;">
    <input type="hidden" name="csrf_token" value="{{.CSRFToken}}">
    {{if eq .AgentMode "ticket"}}
      <input type="hidden" name="mode" value="sre">
      <button style="background:#7c3aed;color:#fff;" type="submit">Switch to SRE (Vacation) Mode</button>
    {{else}}
      <input type="hidden" name="mode" value="ticket">
      <button style="background:#334155;color:#fff;" type="submit">Switch to Ticket (DevOps) Mode</button>
    {{end}}
  </form>

  {{range .Items}}
  <div class="card">
    <div class="meta">
      <strong>{{.Namespace}}</strong> / {{.Pod}} &middot;
      Risk: <strong>{{.Risk}}</strong> &middot;
      <span class="badge {{.Status}}">{{.Status}}</span>
    </div>
    <div><strong>Issue:</strong> {{.Issue}}</div>
    <div><strong>Suggested Fix:</strong> {{.Suggestion}}</div>
    <div><code>{{.Command}}</code></div>
    {{if .ExecutionResult}}
    <div><small><strong>Result:</strong> {{.ExecutionResult}}</small></div>
    {{end}}
    {{if eq .Status "pending"}}
    <div class="actions">
      <form method="POST" action="/recommendations/{{.ID}}/approve">
        <input type="hidden" name="csrf_token" value="{{$.CSRFToken}}">
        <button class="btn-approve" type="submit">Approve</button>
      </form>
      <form method="POST" action="/recommendations/{{.ID}}/reject">
        <input type="hidden" name="csrf_token" value="{{$.CSRFToken}}">
        <button class="btn-reject" type="submit">Reject</button>
      </form>
      <form method="POST" action="/recommendations/{{.ID}}/jira">
        <input type="hidden" name="csrf_token" value="{{$.CSRFToken}}">
        <button style="background:#2563eb;color:#fff;" type="submit">Create Jira Ticket</button>
      </form>
    </div>
    {{end}}
  </div>
  {{end}}

  <div class="links">
    API: <a href="/healthz">/healthz</a> &middot;
    <a href="/api/logs">/api/logs</a> &middot;
    <a href="/api/recommendations">/api/recommendations</a>
  </div>
</body>
</html>`))

func main() {
	// Read PORT from environment so we don't collide with other apps on :8080.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8090"
	}

	// Select log reader from environment (fallback to mock for safe local dev).
	var reader LogReader = MockLogReader{}
	if esURL := os.Getenv("ES_URL"); esURL != "" {
		reader = NewElasticsearchLogReader(esURL, os.Getenv("ES_INDEX"), os.Getenv("ES_API_KEY"))
		log.Printf("using ElasticsearchLogReader (%s)", esURL)
	} else {
		log.Printf("ES_URL not set; using MockLogReader")
	}

	// Select LLM client from environment (fallback to mock for safe local dev).
	var llm LLMClient = MockLLMClient{}
	if llmURL := os.Getenv("LLM_API_URL"); llmURL != "" {
		llm = NewHTTPLLMClient(llmURL, os.Getenv("LLM_API_KEY"), os.Getenv("LLM_MODEL"))
		log.Printf("using HTTPLLMClient (%s)", llmURL)
	} else {
		log.Printf("LLM_API_URL not set; using MockLLMClient")
	}

	// Select Jira client (fallback to mock for local dev).
	var jira JiraClient = MockJiraClient{}
	if jiraURL := os.Getenv("JIRA_URL"); jiraURL != "" {
		jira = NewHTTPJiraClient(
			jiraURL,
			os.Getenv("JIRA_EMAIL"),
			os.Getenv("JIRA_API_TOKEN"),
			os.Getenv("JIRA_PROJECT_KEY"),
			os.Getenv("JIRA_ISSUE_TYPE"),
		)
		log.Printf("using HTTPJiraClient (%s)", jiraURL)
	} else {
		log.Printf("JIRA_URL not set; using MockJiraClient")
	}

	// Select Slack notifier (fallback to stdout LogNotifier for local dev).
	slackUserMap := parseSlackUserMap(os.Getenv("SLACK_USER_MAP"))
	var notifier Notifier = LogNotifier{UserMap: slackUserMap}
	if slackURL := os.Getenv("SLACK_WEBHOOK_URL"); slackURL != "" {
		sn := NewSlackWebhookNotifier(slackURL)
		sn.UserMap = slackUserMap
		notifier = sn
		log.Printf("using SlackWebhookNotifier (%d user mapping(s))", len(slackUserMap))
	} else {
		log.Printf("SLACK_WEBHOOK_URL not set; using LogNotifier (%d user mapping(s))", len(slackUserMap))
	}
	ownerMention := os.Getenv("JIRA_OWNER_SLACK_MENTION")
	ghWebhookSecret := os.Getenv("GITHUB_WEBHOOK_SECRET")

	executor, err := NewExecutorFromEnv(os.Getenv("EXECUTE_MODE"))
	if err != nil {
		log.Fatalf("executor init error: %v", err)
	}
	agentMode := NewModeController(os.Getenv("AGENT_MODE"))

	// Run initial poll synchronously so the UI starts populated.
	pollInterval := 30 * time.Second
	if raw := os.Getenv("POLL_INTERVAL"); raw != "" {
		if parsed, parseErr := time.ParseDuration(raw); parseErr == nil && parsed > 0 {
			pollInterval = parsed
		} else {
			log.Printf("invalid POLL_INTERVAL %q; using default %s", raw, pollInterval)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, backend, closeStore, err := NewStoreFromEnv(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("store init error: %v", err)
	}
	defer closeStore()
	log.Printf("using %s store", backend)

	if ms, ok := store.(ModeStore); ok {
		loaded, restored, attachErr := agentMode.AttachStore(ctx, ms)
		if attachErr != nil {
			log.Fatalf("mode init error: %v", attachErr)
		}
		if restored {
			log.Printf("restored agent operating mode from %s: %s", backend, loaded)
		}
	}
	log.Printf("agent operating mode: %s (executor=%s)", agentMode.Get(), executor.Mode())

	poller := &Poller{
		Reader:   reader,
		LLM:      llm,
		Store:    store,
		Interval: pollInterval,
	}
	if added, err := poller.PollOnce(); err != nil {
		log.Printf("initial poll error: %v", err)
	} else {
		log.Printf("initial poll added %d recommendation(s)", added)
	}

	go poller.Run(ctx)

	// mux = "multiplexer" (a router that matches URL paths to handler functions).
	mux := http.NewServeMux()

	// Route 1: Health check (Kubernetes/GKE calls this to know our pod is alive).
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})

	// Route 2: Home page (Server-Side Rendering with auto-escaped html/template).
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		csrfToken, err := ensureCSRFCookie(w, r)
		if err != nil {
			http.Error(w, "failed to initialize session", http.StatusInternalServerError)
			log.Printf("csrf token error: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		view := struct {
			Mode      string
			AgentMode string
			CSRFToken string
			Items     []Recommendation
		}{
			Mode:      executor.Mode(),
			AgentMode: agentMode.Get(),
			CSRFToken: csrfToken,
			Items:     store.List(),
		}
		if err := homeTemplate.Execute(w, view); err != nil {
			log.Printf("template render error: %v", err)
		}
	})

	// Route 2b: Switch between "ticket" (manual DevOps) and "sre" (vacation) modes.
	mux.HandleFunc("POST /mode", func(w http.ResponseWriter, r *http.Request) {
		if !verifyCSRFToken(r) {
			http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
			return
		}
		target := r.FormValue("mode")
		if err := agentMode.Set(target); err != nil {
			if errors.Is(err, ErrInvalidMode) {
				http.Error(w, err.Error(), http.StatusBadRequest)
			} else {
				log.Printf("mode switch error: %v", err)
				http.Error(w, "failed to persist agent mode", http.StatusInternalServerError)
			}
			return
		}
		log.Printf("AGENT MODE SWITCHED -> %s", agentMode.Get())
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	// Route 2c: Read current agent operating mode as JSON.
	mux.HandleFunc("GET /api/mode", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"mode":     agentMode.Get(),
			"executor": executor.Mode(),
		})
	})

	// Route 3: Approve or Reject a recommendation (CSRF-protected Post/Redirect/Get).
	mux.HandleFunc("POST /recommendations/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if !verifyCSRFToken(r) {
			http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
			return
		}
		id := r.PathValue("id")
		action := r.PathValue("action")

		if action == "approve" && agentMode.Get() != ModeSRE {
			http.Error(w, "agent is in ticket mode; switch to sre mode to execute approved fixes", http.StatusConflict)
			return
		}

		var newStatus string
		switch action {
		case "approve":
			newStatus = "approved"
		case "reject":
			newStatus = "rejected"
		default:
			http.Error(w, "invalid action", http.StatusBadRequest)
			return
		}

		rec, err := store.Decide(id, newStatus)
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "recommendation not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, ErrAlreadyDecided) {
			http.Error(w, "recommendation already decided", http.StatusConflict)
			return
		}

		if newStatus == "approved" {
			result, execErr := executor.Execute(r.Context(), rec.Command)
			if execErr != nil {
				result = "EXECUTION ERROR: " + execErr.Error()
				log.Printf("EXECUTION BLOCKED/FAILED: %s -> %v", rec.ID, execErr)
			}
			store.SetExecutionResult(rec.ID, result)
			log.Printf("HUMAN DECISION: %s -> %s | %s", rec.ID, rec.Status, result)
		} else {
			log.Printf("HUMAN DECISION: %s -> %s (cmd=%q)", rec.ID, rec.Status, rec.Command)
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	// Route 3b: Create a Jira ticket for full-stack devs and notify owner on Slack.
	mux.HandleFunc("POST /recommendations/{id}/jira", func(w http.ResponseWriter, r *http.Request) {
		if !verifyCSRFToken(r) {
			http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
			return
		}
		id := r.PathValue("id")
		var target Recommendation
		found := false
		for _, item := range store.List() {
			if item.ID == id {
				target = item
				found = true
				break
			}
		}
		if !found {
			http.Error(w, "recommendation not found", http.StatusNotFound)
			return
		}

		ticket, err := jira.CreateTicket(target)
		if err != nil {
			http.Error(w, "failed to create jira ticket", http.StatusBadGateway)
			log.Printf("jira create error for %s: %v", id, err)
			return
		}
		store.SetExecutionResult(id, fmt.Sprintf("Jira ticket created: %s (%s)", ticket.Key, ticket.URL))
		if err := notifier.NotifyTicketCreated(target, ticket, ownerMention); err != nil {
			log.Printf("slack notify error for %s: %v", ticket.Key, err)
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	// Route 3c: GitHub Actions webhook — diagnoses failure and notifies actor on Slack.
	mux.HandleFunc("POST /webhooks/github-actions", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}
		if !verifyGitHubSignature(ghWebhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
			http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
			return
		}

		var ev PipelineEvent
		if err := json.Unmarshal(body, &ev); err != nil {
			http.Error(w, "invalid json payload", http.StatusBadRequest)
			return
		}
		if ev.Actor == "" {
			ev.Actor = "unknown"
		}

		draft, err := llm.AnalyzeLog(LogEntry{
			ID:        "gha-" + ev.Workflow,
			Timestamp: time.Now().UTC(),
			Namespace: "ci",
			Pod:       ev.Repo,
			Level:     "ERROR",
			Message:   ev.Logs,
		})
		if err != nil {
			draft = RecommendationDraft{Suggestion: "Inspect the failed GitHub Actions step logs in the linked run."}
		}

		if err := notifier.NotifyPipelineFailure(ev, draft); err != nil {
			log.Printf("slack pipeline notify error: %v", err)
			http.Error(w, "failed to notify slack", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":     "notified",
			"actor":      ev.Actor,
			"suggestion": draft.Suggestion,
		})
	})

	// Route 4: API endpoint returning recent logs as JSON.
	mux.HandleFunc("GET /api/logs", func(w http.ResponseWriter, r *http.Request) {
		entries, err := reader.FetchRecentErrors()
		if err != nil {
			http.Error(w, "failed to read logs", http.StatusInternalServerError)
			log.Printf("log reader error: %v", err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(entries); err != nil {
			log.Printf("json encode error: %v", err)
		}
	})

	// Route 5: API endpoint returning approval queue as JSON.
	mux.HandleFunc("GET /api/recommendations", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(store.List()); err != nil {
			log.Printf("json encode error: %v", err)
		}
	})

	uiUser := os.Getenv("UI_USERNAME")
	uiPass := os.Getenv("UI_PASSWORD")
	if uiUser != "" && uiPass != "" {
		log.Printf("HTTP Basic Auth enabled for Web UI and API (/healthz stays open)")
	} else {
		log.Printf("UI_USERNAME/UI_PASSWORD not set; Basic Auth disabled")
	}

	handler := withSecurityHeaders(withOptionalBasicAuth(uiUser, uiPass, mux))
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		log.Printf("shutting down HTTP server gracefully...")
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("http shutdown error: %v", err)
		}
	}()

	log.Printf("sre-agent listening on http://localhost%s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}
