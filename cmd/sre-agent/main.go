package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"

	"sre-agent/internal/domain"
	"sre-agent/internal/k8s"
	"sre-agent/internal/llm"
	"sre-agent/internal/logs"
	"sre-agent/internal/notify"
	"sre-agent/internal/poller"
	"sre-agent/internal/security"
	"sre-agent/internal/store"
)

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
	port := os.Getenv("PORT")
	if port == "" {
		port = "8090"
	}

	var reader logs.Reader = logs.MockReader{}
	if esURL := os.Getenv("ES_URL"); esURL != "" {
		reader = logs.NewElasticsearchReader(esURL, os.Getenv("ES_INDEX"), os.Getenv("ES_API_KEY"))
		log.Printf("using ElasticsearchReader (%s)", esURL)
	} else {
		log.Printf("ES_URL not set; using MockReader")
	}

	var llmClient llm.Client = llm.MockClient{}
	var safetyGuard llm.SafetyGuard
	if llmURL := os.Getenv("LLM_API_URL"); llmURL != "" {
		llmKey := os.Getenv("LLM_API_KEY")
		llmClient = llm.NewHTTPClient(llmURL, llmKey, os.Getenv("LLM_MODEL"))
		log.Printf("using llm.HTTPClient (%s)", llmURL)
		if guardModel := os.Getenv("LLM_GUARD_MODEL"); guardModel != "" {
			safetyGuard = llm.NewHTTPSafetyGuard(llmURL, llmKey, guardModel)
			log.Printf("using llm.HTTPSafetyGuard (%s)", guardModel)
		}
	} else {
		log.Printf("LLM_API_URL not set; using llm.MockClient")
	}

	var jiraClient notify.JiraClient = notify.MockJiraClient{}
	if jiraURL := os.Getenv("JIRA_URL"); jiraURL != "" {
		jiraClient = notify.NewHTTPJiraClient(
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

	slackUserMap := notify.ParseSlackUserMap(os.Getenv("SLACK_USER_MAP"))
	var notifier notify.Notifier = notify.LogNotifier{UserMap: slackUserMap}
	slackURL := os.Getenv("AGENT_SLACK_WEBHOOK_URL")
	if slackURL == "" {
		slackURL = os.Getenv("SLACK_WEBHOOK_URL")
	}
	if slackURL != "" {
		sn := notify.NewSlackWebhookNotifier(slackURL)
		sn.UserMap = slackUserMap
		notifier = sn
		log.Printf("using SlackWebhookNotifier (%d user mapping(s))", len(slackUserMap))
	} else {
		log.Printf("AGENT_SLACK_WEBHOOK_URL/SLACK_WEBHOOK_URL not set; using LogNotifier (%d user mapping(s))", len(slackUserMap))
	}
	ownerMention := os.Getenv("JIRA_OWNER_SLACK_MENTION")
	ghWebhookSecret := os.Getenv("GITHUB_WEBHOOK_SECRET")

	executor, err := k8s.NewExecutorFromEnv(os.Getenv("EXECUTE_MODE"))
	if err != nil {
		log.Fatalf("executor init error: %v", err)
	}
	agentMode := domain.NewModeController(os.Getenv("AGENT_MODE"))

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

	st, backend, closeStore, err := store.NewFromEnv(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("store init error: %v", err)
	}
	defer closeStore()
	log.Printf("using %s store", backend)

	if ms, ok := st.(domain.ModeStore); ok {
		loaded, restored, attachErr := agentMode.AttachStore(ctx, ms)
		if attachErr != nil {
			log.Fatalf("mode init error: %v", attachErr)
		}
		if restored {
			log.Printf("restored agent operating mode from %s: %s", backend, loaded)
		}
	}
	log.Printf("agent operating mode: %s (executor=%s)", agentMode.Get(), executor.Mode())

	p := &poller.Poller{
		Reader:   reader,
		LLM:      llmClient,
		Guard:    safetyGuard,
		Store:    st,
		Interval: pollInterval,
	}
	if added, err := p.PollOnce(); err != nil {
		log.Printf("initial poll error: %v", err)
	} else {
		log.Printf("initial poll added %d recommendation(s)", added)
	}

	go p.Run(ctx)

	uiUser := os.Getenv("UI_USERNAME")
	uiPass := os.Getenv("UI_PASSWORD")
	sessions := security.NewSessionManager(uiUser, uiPass)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ok")
	})

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		csrfToken, err := security.EnsureCSRFCookie(w, r)
		if err != nil {
			http.Error(w, "failed to initialize session", http.StatusInternalServerError)
			log.Printf("csrf token error: %v", err)
			return
		}

		if distRoot, rootErr := os.OpenRoot("web/dist"); rootErr == nil {
			defer func() { _ = distRoot.Close() }()
			distFS := distRoot.FS()
			if info, statErr := fs.Stat(distFS, "index.html"); statErr == nil && !info.IsDir() {
				rel := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, "/")), "/")
				if rel != "" && rel != "." && !strings.HasPrefix(rel, "api/") && fs.ValidPath(rel) {
					if fi, cErr := fs.Stat(distFS, rel); cErr == nil && !fi.IsDir() {
						http.FileServerFS(distFS).ServeHTTP(w, r)
						return
					}
				}
				http.ServeFileFS(w, r, distFS, "index.html")
				return
			}
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		view := struct {
			Mode      string
			AgentMode string
			CSRFToken string
			Items     []domain.Recommendation
		}{
			Mode:      executor.Mode(),
			AgentMode: agentMode.Get(),
			CSRFToken: csrfToken,
			Items:     st.List(),
		}
		if err := homeTemplate.Execute(w, view); err != nil {
			log.Printf("template render error: %v", err)
		}
	})

	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		csrfToken, err := security.EnsureCSRFCookie(w, r)
		if err != nil {
			http.Error(w, "failed to initialize session", http.StatusInternalServerError)
			log.Printf("csrf token error: %v", err)
			return
		}
		user, authed := sessions.ValidateRequest(r)
		if !sessions.Enabled() {
			authed = true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"csrf_token":    csrfToken,
			"auth_required": sessions.Enabled(),
			"authenticated": authed,
			"username":      user,
			"mode":          agentMode.Get(),
			"executor":      executor.Mode(),
		})
	})

	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		if !security.VerifyCSRFToken(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"invalid or missing CSRF token"}`))
			return
		}
		if !sessions.Enabled() {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"authenticated": true})
			return
		}
		var creds struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&creds); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid request body"}`))
			return
		}
		status, retryAfter := sessions.Authenticate(w, r, creds.Username, creds.Password)
		if status == http.StatusTooManyRequests {
			security.WriteLockout(w, retryAfter)
			return
		}
		if status != http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"invalid username or password"}`))
			return
		}
		csrfToken, err := security.RotateCSRFCookie(w, r)
		if err != nil {
			http.Error(w, "failed to rotate csrf token", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"authenticated": true,
			"username":      creds.Username,
			"csrf_token":    csrfToken,
		})
	})

	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if !security.VerifyCSRFToken(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"invalid or missing CSRF token"}`))
			return
		}
		sessions.Logout(w, r)
		csrfToken, _ := security.RotateCSRFCookie(w, r)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"authenticated": false,
			"csrf_token":    csrfToken,
		})
	})

	mux.HandleFunc("POST /mode", func(w http.ResponseWriter, r *http.Request) {
		if !security.VerifyCSRFToken(r) {
			http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
			return
		}
		target := r.FormValue("mode")
		if err := agentMode.Set(target); err != nil {
			if errors.Is(err, domain.ErrInvalidMode) {
				http.Error(w, err.Error(), http.StatusBadRequest)
			} else {
				log.Printf("mode switch error: %v", err)
				http.Error(w, "failed to persist agent mode", http.StatusInternalServerError)
			}
			return
		}
		log.Printf("AGENT MODE SWITCHED -> %s", agentMode.Get())
		if r.Header.Get("X-Requested-With") == "fetch" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"mode": agentMode.Get()})
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	mux.HandleFunc("GET /api/mode", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"mode":     agentMode.Get(),
			"executor": executor.Mode(),
		})
	})

	mux.HandleFunc("POST /recommendations/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if !security.VerifyCSRFToken(r) {
			http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
			return
		}
		id := r.PathValue("id")
		action := r.PathValue("action")

		if action == "approve" && agentMode.Get() != domain.ModeSRE {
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

		rec, err := st.Decide(id, newStatus)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "recommendation not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, store.ErrAlreadyDecided) {
			http.Error(w, "recommendation already decided", http.StatusConflict)
			return
		}

		if newStatus == "approved" {
			result, execErr := executor.Execute(r.Context(), rec.Command)
			if execErr != nil {
				result = "EXECUTION ERROR: " + execErr.Error()
				log.Printf("EXECUTION BLOCKED/FAILED: %s -> %v", rec.ID, execErr)
			}
			result = security.RedactSecrets(result)
			st.SetExecutionResult(rec.ID, result)
			log.Printf("HUMAN DECISION: %s -> %s | %s", rec.ID, rec.Status, result)
		} else {
			log.Printf("HUMAN DECISION: %s -> %s (cmd=%q)", rec.ID, rec.Status, security.RedactSecrets(rec.Command))
		}

		if r.Header.Get("X-Requested-With") == "fetch" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rec)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	mux.HandleFunc("POST /recommendations/{id}/jira", func(w http.ResponseWriter, r *http.Request) {
		if !security.VerifyCSRFToken(r) {
			http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
			return
		}
		id := r.PathValue("id")
		var target domain.Recommendation
		found := false
		for _, item := range st.List() {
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

		ticket, err := jiraClient.CreateTicket(target)
		if err != nil {
			http.Error(w, "failed to create jira ticket", http.StatusBadGateway)
			log.Printf("jira create error for %s: %v", id, err)
			return
		}
		st.SetExecutionResult(id, fmt.Sprintf("Jira ticket created: %s (%s)", ticket.Key, ticket.URL))
		if err := notifier.NotifyTicketCreated(target, ticket, ownerMention); err != nil {
			log.Printf("slack notify error for %s: %v", ticket.Key, err)
		}
		if r.Header.Get("X-Requested-With") == "fetch" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ticket)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	mux.HandleFunc("POST /webhooks/github-actions", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}
		if !security.VerifyGitHubSignature(ghWebhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
			http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
			return
		}

		var ev domain.PipelineEvent
		if err := json.Unmarshal(body, &ev); err != nil {
			http.Error(w, "invalid json payload", http.StatusBadRequest)
			return
		}
		if ev.Actor == "" {
			ev.Actor = "unknown"
		}

		safeLogs := security.SanitizeForLLM(ev.Logs, 4000)
		var draft domain.RecommendationDraft
		if flagged, reason := security.DetectPromptInjection(ev.Logs); flagged {
			log.Printf("github webhook: prompt injection blocked (%s) for repo %s", reason, ev.Repo)
			draft = domain.RecommendationDraft{
				Suggestion: "Blocked: potential prompt injection detected in workflow logs. Inspect the failed run directly in GitHub Actions.",
				Risk:       "high",
			}
		} else if safetyGuard != nil {
			safe, reason, gErr := safetyGuard.Check(safeLogs)
			if gErr != nil || !safe {
				log.Printf("github webhook: safety guard blocked (%s, err=%v) for repo %s", reason, gErr, ev.Repo)
				draft = domain.RecommendationDraft{
					Suggestion: "Blocked: safety guard flagged or could not verify workflow logs. Inspect the failed run directly in GitHub Actions.",
					Risk:       "high",
				}
			} else {
				draft, err = llmClient.AnalyzeLog(domain.LogEntry{
					ID:        "gha-" + ev.Workflow,
					Timestamp: time.Now().UTC(),
					Namespace: "ci",
					Pod:       ev.Repo,
					Level:     "ERROR",
					Message:   safeLogs,
				})
				if err != nil {
					draft = domain.RecommendationDraft{Suggestion: "Inspect the failed GitHub Actions step logs in the linked run."}
				}
			}
		} else {
			draft, err = llmClient.AnalyzeLog(domain.LogEntry{
				ID:        "gha-" + ev.Workflow,
				Timestamp: time.Now().UTC(),
				Namespace: "ci",
				Pod:       ev.Repo,
				Level:     "ERROR",
				Message:   safeLogs,
			})
			if err != nil {
				draft = domain.RecommendationDraft{Suggestion: "Inspect the failed GitHub Actions step logs in the linked run."}
			}
		}
		draft.Suggestion = security.SanitizeForLLM(draft.Suggestion, 600)
		draft.Command = security.SanitizeForLLM(draft.Command, 300)
		draft.Risk = security.NormalizeRisk(draft.Risk)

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

	mux.HandleFunc("GET /api/logs", func(w http.ResponseWriter, r *http.Request) {
		entries, err := reader.FetchRecentErrors()
		if err != nil {
			http.Error(w, "failed to read logs", http.StatusInternalServerError)
			log.Printf("log reader error: %v", err)
			return
		}
		for i := range entries {
			entries[i].Message = security.SanitizeForLLM(entries[i].Message, 2000)
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(entries); err != nil {
			log.Printf("json encode error: %v", err)
		}
	})

	mux.HandleFunc("GET /api/recommendations", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(st.List()); err != nil {
			log.Printf("json encode error: %v", err)
		}
	})

	if sessions.Enabled() {
		log.Printf("Session Login Auth enabled for Web UI and API (/healthz and /webhooks/github-actions exempt)")
	} else {
		log.Printf("UI_USERNAME/UI_PASSWORD not set; Login Auth disabled")
	}

	handler := security.WithSecurityHeaders(sessions.RequireSession(mux))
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
