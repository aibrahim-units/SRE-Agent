# GKE + EFK SRE Agent

Lightweight Go service for monitoring backend/GKE logs from **EFK (Elasticsearch)**, recommending fixes via a **guardrailed Cloud LLM**, and switching safely between:

- **`ticket` mode (default — Manual DevOps):** Creates Jira tickets for full-stack developers and notifies you on Slack to assign them. Remediation execution is blocked (`HTTP 409`).
- **`sre` mode (Vacation / On-Call):** Enables Human-in-the-Loop approval execution (`DryRunExecutor` by default; `EXECUTE_MODE=live` only when explicitly enabled).

Includes a **GitHub Actions webhook** (`POST /webhooks/github-actions`) that diagnoses failed CI runs and notifies the developer who triggered the pipeline (`@actor`) on Slack.

## Architecture

```text
EFK / Elasticsearch ──poll──► Poller ──► LLMClient ──► ValidateCommand (Guardrails)
                                                               │
                                               ┌───────────────┴───────────────┐
                                               ▼                               ▼
                                     Web UI (CSRF + SSR)            Create Jira Ticket
                                      │              │                         │
                         ticket mode  │              │ sre mode         Slack Alert (owner)
                           (blocked)  ▼              ▼
                               409 Conflict   Executor (dry-run/live)
                                                     │
                                             PostgreSQL (pgxpool)
                                          + partitioned audit_events

GitHub Actions (on failure) ──HMAC──► /webhooks/github-actions ──► LLMClient ──► Slack (@actor)
```

## Project Layout

```text
cmd/sre-agent/         # Entry point, HTTP server & routing (main.go)
internal/domain/       # Core types & operating mode controller (ticket vs sre)
internal/logs/         # Log ingestion (Mock & Elasticsearch EFK reader)
internal/llm/          # Guardrailed LLM client (Mock & OpenAI-compatible HTTP)
internal/k8s/          # Safety guardrails & typed client-go executor
internal/store/        # Persistence (in-memory & pgx/v5 PostgreSQL store)
internal/poller/       # Background log polling loop
internal/notify/       # Jira Cloud & Slack webhook/user-map notifications
internal/security/     # CSRF, HMAC-SHA256, Basic Auth & security headers
k8s/                   # GKE manifests (+ k8s/k3d/ for local k3d PostgreSQL)
migrations/            # PostgreSQL schema & partitioned audit_events
```

## Quick Start (Local Mock Mode)

```bash
go vet ./...
go test -v ./...
go build -o sre-agent ./cmd/sre-agent
./sre-agent
```

Open **http://localhost:8090** (default `AGENT_MODE=ticket`, `EXECUTE_MODE=dry-run`, in-memory store).

## Local Stack with PostgreSQL (Docker Compose)

```bash
docker compose up --build
```

Loads `migrations/001_init.sql` automatically into PostgreSQL 16 and starts `sre-agent` on **http://localhost:8090**.

## Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8090` | HTTP listen port |
| `AGENT_MODE` | `ticket` | `ticket` (manual DevOps) or `sre` (vacation/on-call HITL) |
| `EXECUTE_MODE` | `dry-run` | `dry-run` or `live` (typed `client-go` API calls, no shell) |
| `POLL_INTERVAL` | `30s` | Background log polling interval |
| `ES_URL` | *(empty → mock)* | Elasticsearch base URL |
| `ES_INDEX` | `logs-*` | Elasticsearch index pattern |
| `ES_API_KEY` | *(empty)* | Optional Elasticsearch `ApiKey` |
| `LLM_API_URL` | *(empty → mock)* | OpenAI-compatible chat-completions endpoint |
| `LLM_API_KEY` | *(empty)* | Bearer token for LLM API |
| `LLM_MODEL` | `gpt-4o-mini` | LLM model name |
| `DATABASE_URL` | *(empty → memory)* | PostgreSQL DSN (`pgx/v5`, PgBouncer-compatible) |
| `JIRA_URL` | *(empty → mock)* | Jira Cloud base URL |
| `JIRA_EMAIL` | *(empty)* | Jira account email |
| `JIRA_API_TOKEN` | *(empty)* | Jira API token |
| `JIRA_PROJECT_KEY` | *(empty)* | Target Jira project key (e.g. `SRE`) |
| `JIRA_ISSUE_TYPE` | `Bug` | Jira issue type |
| `JIRA_OWNER_SLACK_MENTION` | `<!here>` | Slack mention (e.g. `<@U12345>`) notified on new tickets |
| `SLACK_WEBHOOK_URL` | *(empty → log)* | Slack Incoming Webhook URL |
| `SLACK_USER_MAP` | *(empty)* | Optional `github_user=SLACK_ID` CSV for real `<@U...>` pings |
| `GITHUB_WEBHOOK_SECRET` | *(empty)* | HMAC-SHA256 secret for `/webhooks/github-actions` |
| `UI_USERNAME` / `UI_PASSWORD` | *(empty)* | Optional HTTP Basic Auth (exempts `/healthz` and webhook) |

## Deploy to GKE

Manifests are in `k8s/`:
- `namespace.yaml`, `rbac.yaml` (cluster read-only excluding `secrets` + namespace-scoped remediation role), `configmap.yaml`, `secret.example.yaml` (placeholders only), `deployment.yaml` (non-root, read-only rootfs, probes), `service.yaml` (`ClusterIP`), `networkpolicy.yaml`.

```bash
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/rbac.yaml
kubectl apply -f k8s/configmap.yaml
# Create real sre-agent-secrets via GCP Secret Manager / External Secrets Operator
kubectl apply -f k8s/deployment.yaml -f k8s/service.yaml -f k8s/networkpolicy.yaml
```

## Documentation
See [LEARNING_REPORT.md](LEARNING_REPORT.md) for the complete step-by-step engineering and security log.
