package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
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
  <p class="sub">Step 4 — Guardrailed LLM + Approval Queue (Mode: <strong>{{.Mode}}</strong>)</p>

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

	executor := NewExecutorFromEnv(os.Getenv("EXECUTE_MODE"))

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
			CSRFToken string
			Items     []Recommendation
		}{
			Mode:      executor.Mode(),
			CSRFToken: csrfToken,
			Items:     store.List(),
		}
		if err := homeTemplate.Execute(w, view); err != nil {
			log.Printf("template render error: %v", err)
		}
	})

	// Route 3: Approve or Reject a recommendation (CSRF-protected Post/Redirect/Get).
	mux.HandleFunc("POST /recommendations/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		if !verifyCSRFToken(r) {
			http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
			return
		}
		id := r.PathValue("id")
		action := r.PathValue("action")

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
