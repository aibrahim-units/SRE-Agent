# SRE Agent — Learning Report (Steps 1–3)

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

---

## 1. What Was Implemented
1. **Step 1 — Minimal HTTP Server:** Zero-dependency Go web server with `GET /healthz` and `GET /`.
2. **Step 2 — Configurable Port & Mock EFK Log Reader:**
   - Replaced hardcoded `:8080` with `os.Getenv("PORT")` (default `"8090"`).
   - Added `LogEntry` struct, `LogReader` interface, `MockLogReader`, and `GET /api/logs` (JSON).
3. **Step 3 — Human-in-the-Loop Approval Queue & SSR Web UI:**
   - Added thread-safe in-memory `ApprovalStore` (`sync.Mutex`) preventing double-decisions.
   - Added `html/template` dashboard at `GET /` showing incident cards with **Approve** / **Reject** forms.
   - Added `POST /recommendations/{id}/{action}` using **Post/Redirect/Get** (`HTTP 303`).
   - Added `GET /api/recommendations` (JSON) and audit logging to stdout for every decision.

## 2. Why We Need It
- **Health endpoint (`/healthz`):** Kubernetes/GKE probes require a fast liveness check independent of the UI.
- **`PORT` environment variable:** Avoids port conflicts locally (`:8080` was already in use) and follows 12-factor / Kubernetes configuration practices.
- **`LogReader` interface + `MockLogReader`:** Decouples HTTP handlers from the log backend so development/testing runs safely offline before connecting to Elasticsearch (EFK).
- **Approval Queue + `sync.Mutex` + `ErrAlreadyDecided`:** Enforces human-in-the-loop safety and prevents race conditions or double-approvals when two requests arrive concurrently.
- **`html/template`:** Automatically escapes log strings to prevent Cross-Site Scripting (XSS).

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `.gitignore` | Created (Step 1) | Ignores compiled binary `sre-agent`, `.env`, and `*.kubeconfig`. |
| `go.mod` | Created (Step 1) | Declares module `sre-agent` and Go version `1.27` (0 external deps). |
| `logs.go` | Created (Step 2) | `LogEntry`, `LogReader` interface, and `MockLogReader`. |
| `approvals.go` | Created (Step 3) | `Recommendation`, `ApprovalStore` (`sync.Mutex`), sentinel errors, and `seedRecommendations`. |
| `main.go` | Created (Step 1), Modified (Steps 2 & 3) | Entry point, env config, `html/template` UI, HTTP routes, and server startup. |
| `sre-agent` | Built (Steps 1–3) | Compiled Linux amd64 binary (13 MB in Step 3; ignored by Git). |

## 4. Exact Code Summary / Key Changes
- **`go.mod`:** `module sre-agent` / `go 1.27`.
- **`logs.go`:**
  - `type LogEntry struct { ID, Timestamp, Namespace, Pod, Level, Message }` with `json:"..."` tags.
  - `type LogReader interface { FetchRecentErrors() ([]LogEntry, error) }`.
  - `func (m MockLogReader) FetchRecentErrors() ([]LogEntry, error)` returning 3 sample GKE incidents (`payments`, `orders`, `ingress`).
- **`approvals.go`:**
  - Sentinel errors: `ErrNotFound`, `ErrAlreadyDecided`.
  - `type ApprovalStore struct { mu sync.Mutex; items []Recommendation }`.
  - `List() []Recommendation` returns a defensive copy under lock.
  - `Decide(id, newStatus string) (Recommendation, error)` validates `Status == "pending"` under lock before mutating status and `UpdatedAt`.
  - `seedRecommendations(logs []LogEntry) []Recommendation` maps mock logs to proposed `kubectl` fixes (marked `pending`).
- **`main.go`:**
  - Imports: `encoding/json`, `errors`, `fmt`, `html/template`, `log`, `net/http`, `os`.
  - `homeTemplate = template.Must(template.New("home").Parse(...))` (auto-escaped HTML UI).
  - Routes registered on `http.NewServeMux()`:
    - `GET /healthz` → `200 OK`, `"ok"`
    - `GET /` → `homeTemplate.Execute(w, store.List())`
    - `POST /recommendations/{id}/{action}` → validates action (`approve`/`reject`), calls `store.Decide`, logs `HUMAN DECISION`, redirects with `303 See Other`
    - `GET /api/logs` → JSON array from `reader.FetchRecentErrors()`
    - `GET /api/recommendations` → JSON array from `store.List()`

## 5. How the New Code Works
1. **Startup (`main.go`):** Reads `PORT` (defaults to `"8090"`), instantiates `MockLogReader`, fetches initial logs, seeds `ApprovalStore`, registers 5 HTTP routes on `mux`, and starts `http.ListenAndServe`.
2. **Viewing Dashboard (`GET /`):** Calls `store.List()` (acquires mutex, copies slice, releases mutex), passes copy to `html/template`, streams escaped HTML to browser.
3. **Human Decision (`POST /recommendations/{id}/{action}`):** Extracts `{id}` and `{action}` via `r.PathValue(...)`, maps action to `"approved"` / `"rejected"`, calls `store.Decide(id, newStatus)`:
   - Missing ID → `404 Not Found`
   - Already decided → `409 Conflict`
   - Success → logs decision to stdout and returns `303 See Other` (`Location: /`).

## 6. How It Connects to Existing Components
- `main.go` depends on `LogReader` (from `logs.go`) and `ApprovalStore` / `seedRecommendations` (from `approvals.go`), all sharing `package main`.
- `approvals.go` consumes `LogEntry` from `logs.go` to seed initial approval items.
- No database, LLM API, Elasticsearch client, or `kubectl` binary is wired up yet.

## 7. New Go Concepts Introduced
- **Modules (`go.mod`) & `package main`:** Runnable binary entry point vs. library packages.
- **Imports (`fmt`, `log`, `net/http`, `os`, `encoding/json`, `errors`, `html/template`, `sync`, `time`):** Standard library only; unused imports fail compilation.
- **Structs & struct tags (`json:"..."`):** Strongly typed data models with JSON serialization metadata.
- **Interfaces (`LogReader`):** Implicit satisfaction in Go (no `implements` keyword).
- **Slices & `make` / `copy`:** Dynamic arrays and defensive copying to prevent unintended mutation.
- **Concurrency safety (`sync.Mutex` + `defer mu.Unlock()`):** Mutual exclusion across HTTP handler goroutines.
- **Sentinel errors & `errors.Is`:** Explicit, type-safe error matching without exceptions.
- **Go 1.22+ `net/http` routing:** Method + path parameters (`POST /recommendations/{id}/{action}` with `r.PathValue`).
- **Auto-escaped templates (`html/template`)** and **Post/Redirect/Get (`http.StatusSeeOther`)**.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Step | Command / Action | Result |
| :--- | :--- | :--- |
| Step 1 build | `go build -buildvcs=false -o sre-agent .` | Pass (`8.4M` binary). |
| Step 1 smoke test | Started on `:8080` | **Failed to bind:** `listen tcp :8080: bind: address already in use` (led to `PORT` env var fix in Step 2). |
| Step 2 build | `go build -buildvcs=false -o sre-agent .` | Pass (`9.4M` binary). |
| Step 2 smoke test | `GET /healthz` and `GET /api/logs` on `:8090` | Pass: `200 OK` (`ok`) and valid JSON array of 3 mock incidents. |
| Step 3 build | `go build -buildvcs=false -o sre-agent .` | Pass (`13M` binary). |
| Step 3 E2E test | `GET /` on `:8090` | Pass: HTML rendered cards with `payments`, `Approve`, `Reject`. |
| Step 3 E2E test | `POST /recommendations/rec-log-001/approve` | Pass: `HTTP 303`. |
| Step 3 E2E test | Duplicate `POST /recommendations/rec-log-001/approve` | Pass: `HTTP 409`. |
| Step 3 E2E test | `POST /recommendations/rec-log-002/reject` | Pass: `HTTP 303`. |
| Step 3 E2E test | `GET /api/recommendations` + audit log check | Pass: statuses `approved`, `rejected`, `pending`; audit lines printed to stdout. |

**Automated unit tests (`go test`):** Not written or executed yet.

## 9. Security Considerations
**Currently implemented:**
- **XSS mitigation:** `html/template` auto-escapes log content and commands rendered in HTML.
- **Dry-run safety:** No `kubectl` command or shell command is executed on approval.
- **Double-execution guard:** `ErrAlreadyDecided` returns `409 Conflict` on repeat decisions.
- **Secret hygiene:** `.gitignore` excludes `.env` and `*.kubeconfig`.

**Risks / gaps (must fix before GKE deployment):**
- **No authentication or authorization:** Anyone reaching the port can approve or reject.
- **No CSRF protection** on `POST /recommendations/{id}/{action}`.
- **No command guardrails / allowlist** validating proposed `kubectl` commands yet.
- **No HTTPS/TLS** (runs plain HTTP locally).
- **No persistent/tamper-evident audit log** (stdout only; in-memory state resets on restart).

## 10. What Remains Unimplemented (Planned Only)
- Guardrails validator (strict allowlist/denylist, namespace limits, no destructive verbs without policy).
- Safe `kubectl` executor (dry-run by default; runs only after explicit human approval).
- Cloud LLM provider wrapper (structured JSON incident analysis with retries & guardrails).
- Real Elasticsearch / EFK `LogReader` implementation.
- Persistent storage (**PostgreSQL** + PgBouncer planned for incident/approval history).
- Authentication/authorization (SSO/OIDC + RBAC) and CSRF protection.
- Automated Go unit tests (`*_test.go`), `Dockerfile`, and GKE manifests (`Cilium`/`NetworkPolicy`, gVisor/proxy, probes).

---

# Step 4 — Guardrails Validator, Dry-Run Executor, LLM Interface & Unit Tests

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

## 1. What Was Implemented
1. **Command Guardrails (`guardrails.go`):** Strict validator (`ValidateCommand`) enforcing allowlist/denylist rules on proposed `kubectl` commands and returning a split argument slice safe for direct execution without a shell.
2. **Safe Executor (`executor.go`):** `Executor` interface with `DryRunExecutor` (default) and `LiveKubectlExecutor` (enabled only via `EXECUTE_MODE=live`, running `exec.CommandContext` directly without `sh -c`).
3. **LLM Provider Interface (`llm.go`):** `LLMClient` interface, structured `RecommendationDraft` schema, and `MockLLMClient` (no cloud calls or keys).
4. **Pipeline Integration (`approvals.go`, `main.go`):**
   - `buildRecommendations(logs, llm)` generates recommendations via `LLMClient` and auto-rejects any command failing `ValidateCommand` before it enters the queue.
   - `POST /recommendations/{id}/approve` runs `executor.Execute(r.Context(), rec.Command)` (dry-run by default), saves `ExecutionResult`, and renders it in both the HTML UI and `GET /api/recommendations`.
   - Dashboard subtitle displays active mode (`dry-run` or `live`).
5. **Automated Unit Tests (`guardrails_test.go`):** 4 unit tests covering allowlist, denylist/shell injection, dry-run executor, and double-approval prevention.

## 2. Why We Need It
- **Guardrails:** LLMs can hallucinate or be prompt-injected via malicious pod logs. Validating every proposed command deterministically in Go prevents destructive actions (`delete`, `exec`, `apply`, `kube-system`, `secrets`) and shell injection (`;`, `&&`, `|`, `$(...)`).
- **Dry-run by default:** Ensures engineers can test the entire approval flow safely without modifying a cluster.
- **`LLMClient` interface:** Keeps recommendation generation decoupled from the cloud API so swapping `MockLLMClient` for Gemini/OpenAI later only requires one new file and one line in `main.go`.
- **Unit tests (`go test`):** Prove safety rules hold automatically on every change.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `guardrails.go` | Created | `ErrCommandBlocked`, `forbiddenShellTokens`, `forbiddenKeywords`, `allowedSubcommands`, `ValidateCommand`. |
| `executor.go` | Created | `Executor` interface, `DryRunExecutor`, `LiveKubectlExecutor`, `NewExecutorFromEnv`. |
| `llm.go` | Created | `RecommendationDraft`, `LLMClient` interface, `MockLLMClient`. |
| `guardrails_test.go` | Created | Unit tests for guardrails, dry-run executor, and `ApprovalStore`. |
| `approvals.go` | Modified | Added `ExecutionResult` field, `SetExecutionResult`, replaced `seedRecommendations` with `buildRecommendations(logs, llm)`. |
| `main.go` | Modified | Wired `LLMClient` and `Executor`, updated UI template to show `Mode` and `ExecutionResult`, executed approved items via `executor.Execute`. |
| `sre-agent` | Rebuilt | Compiled Linux amd64 binary (13 MB). |

## 4. Exact Code Summary / Key Changes
- **`guardrails.go`:**
  - Blocks shell metacharacters: `;`, `&&`, `||`, `|`, `` ` ``, `$(`, `>`, `<`, `\n`, `\r`.
  - Requires `args[0] == "kubectl"`.
  - Blocks keywords/namespaces anywhere in args: `delete`, `exec`, `apply`, `patch`, `edit`, `drain`, `cordon`, `taint`, `secret`, `secrets`, `kube-system`, `kube-public`.
  - Allows only subcommands: `get`, `describe`, `logs`, `rollout`, `set`, `scale`.
- **`executor.go`:**
  - `NewExecutorFromEnv(mode)` returns `LiveKubectlExecutor{}` only if `EXECUTE_MODE` equals `"live"` (case-insensitive); otherwise `DryRunExecutor{}`.
  - `LiveKubectlExecutor.Execute` calls `ValidateCommand(cmd)` again right before `exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput()`.
- **`llm.go`:**
  - `MockLLMClient.AnalyzeLog` maps `oomkilled` → `set resources ... --limits=memory=1Gi`, `connection refused` → `rollout restart`, default → `rollout status`.
- **`approvals.go`:**
  - `buildRecommendations` calls `llm.AnalyzeLog(entry)` and immediately validates `rec.Command` with `ValidateCommand`; invalid commands are stored as `rejected` with the policy reason in `ExecutionResult`.
- **`main.go`:**
  - On `approve`, calls `executor.Execute(r.Context(), rec.Command)`, stores result via `store.SetExecutionResult`, logs `HUMAN DECISION: <id> -> <status> | <result>`.

## 5. How the New Code Works
1. **Startup:** `MockLogReader` → `buildRecommendations(logs, MockLLMClient{})` → `ValidateCommand` checks each command → stored in `ApprovalStore`.
2. **Approve Flow (`POST /recommendations/{id}/approve`):** `store.Decide` transitions `pending` → `approved` atomically → `executor.Execute` validates the command again and returns `[DRY-RUN] would execute: ...` (or executes `kubectl` if `EXECUTE_MODE=live`) → `store.SetExecutionResult` records output → redirects `303` to `/` where the result is displayed.

## 6. How It Connects to Existing Components
- `approvals.go` now calls `LLMClient` (`llm.go`) and `ValidateCommand` (`guardrails.go`).
- `executor.go` calls `ValidateCommand` (`guardrails.go`) as defense-in-depth before any execution.
- `main.go` wires `LogReader` (`logs.go`), `LLMClient` (`llm.go`), `ApprovalStore` (`approvals.go`), and `Executor` (`executor.go`) together.

## 7. New Go Concepts Introduced
- **Maps as sets (`map[string]bool`):** Fast O(1) allowlist/denylist lookups.
- **Error wrapping (`fmt.Errorf("%w: ...", ErrCommandBlocked)`):** Preserves sentinel errors for `errors.Is` while adding context.
- **String handling (`strings.TrimSpace`, `strings.Fields`, `strings.Contains`, `strings.HasPrefix`, `strings.EqualFold`).**
- **`context.Context` & `exec.CommandContext`:** Ties subprocess lifetime to the HTTP request so cancelled requests stop hung commands.
- **Unit testing (`testing` package, `*_test.go`, `go test -v ./...`).**
- **Anonymous structs** (passing `Mode` + `Items` to `homeTemplate.Execute`).

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Step | Command / Action | Result |
| :--- | :--- | :--- |
| Step 4 unit tests | `go test -v ./...` | **Pass (4/4):** `TestValidateCommand_AllowsSafeCommands`, `TestValidateCommand_BlocksUnsafeCommands`, `TestDryRunExecutor`, `TestApprovalStore_PreventsDoubleDecision` (`0.006s`). |
| Step 4 build | `go build -buildvcs=false -o sre-agent .` | **Pass** (`13M` binary). |
| Step 4 E2E approve | `POST /recommendations/rec-log-001/approve` on `:8090` | **Pass:** `HTTP 303`. |
| Step 4 HTML check | `GET /` on `:8090` | **Pass:** displayed `Mode: dry-run` and `Result: [DRY-RUN] would execute: kubectl -n payments set resources deploy/payments-api --limits=memory=1Gi`. |
| Step 4 JSON & log | `GET /api/recommendations` + stdout log | **Pass:** `execution_result` populated on `rec-log-001`; audit line logged with dry-run output. |

**Not tested:** `LiveKubectlExecutor` against a real GKE cluster (`kubectl` is not installed locally).

## 9. Security Considerations
**Added in Step 4:**
- **No shell execution:** `exec.CommandContext(ctx, args[0], args[1:]...)` avoids `/bin/sh -c`, eliminating shell interpretation.
- **Defense-in-depth:** `ValidateCommand` runs both at queue creation (`buildRecommendations`) and again inside `Executor.Execute`.
- **Safe default:** `EXECUTE_MODE` defaults to `"dry-run"`.
- **No hardcoded secrets:** No API keys, tokens, or kubeconfigs exist in code.

**Remaining security gaps (before production GKE):**
- No authentication/authorization (SSO/OIDC + RBAC) or CSRF tokens yet.
- `kubectl set resources` / `rollout` allowlist can still affect any non-system namespace until scoped to specific target namespaces/deployments.
- No HTTPS/TLS or persistent immutable audit log.
- `MockLLMClient` does not sanitize prompt injection yet (must harden when adding real cloud LLM).

## 10. What Remains Unimplemented (Planned Only)
- Real Cloud LLM client (Gemini / OpenAI / Anthropic HTTP client reading `LLM_API_KEY` from env + strict JSON schema parsing).
- Real Elasticsearch / EFK `LogReader` implementation.
- Persistent storage (**PostgreSQL** + PgBouncer planned).
- Authentication/authorization (OIDC + RBAC), CSRF protection, and namespace-scoped RBAC `ServiceAccount`.
- `Dockerfile` and GKE deployment manifests (`NetworkPolicy`, gVisor/proxy, probes).
- End-to-end HTTP handler tests (`httptest`) and live cluster validation.

---

# Step 5 — Elasticsearch/EFK Client, Cloud LLM HTTP Client, Dockerfile & `httptest` Suite

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

## 1. What Was Implemented
1. **Elasticsearch / EFK Log Reader (`es_reader.go`):** Real `LogReader` implementation querying `POST {ES_URL}/{ES_INDEX}/_search` for the latest 20 `ERROR`/`WARN` logs with optional `ApiKey` auth and 5-second timeout.
2. **Cloud LLM HTTP Client (`llm_http.go`):** Real `LLMClient` implementation calling any OpenAI-compatible chat-completions endpoint (`LLM_API_URL`, `LLM_API_KEY`, `LLM_MODEL`), requesting `json_object` output, warning the model that log text is untrusted, and validating required fields (`suggestion`, `command`).
3. **Environment-Driven Wiring (`main.go`):** Uses `ElasticsearchLogReader` when `ES_URL` is set (else `MockLogReader`) and `HTTPLLMClient` when `LLM_API_URL` is set (else `MockLLMClient`).
4. **Production Multi-Stage `Dockerfile`:** Builds a static Linux `amd64` Go binary with `golang:1.27-alpine` and runs it inside `gcr.io/distroless/static-debian12:nonroot` (no shell, non-root user, `EXECUTE_MODE=dry-run` default).
5. **HTTP Mock Tests (`es_llm_test.go`):** 3 `httptest.NewServer` unit tests covering ES hit parsing + `ApiKey` header, strict LLM JSON parsing + `Bearer` header, and malformed LLM JSON rejection.

## 2. Why We Need It
- **Real integrations without breaking local dev:** Env-var switching lets engineers develop offline with mocks and turn on real EFK / LLM in GKE with zero code edits.
- **No external dependencies:** Staying on Go's standard library keeps the binary fast to compile, easy to audit, and small.
- **Distroless non-root container:** Minimizes attack surface in GKE (no shell, package manager, or root privileges).
- **`httptest` tests:** Verify JSON parsing, headers, and error paths deterministically without hitting live services or spending LLM tokens.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `es_reader.go` | Created | `ElasticsearchLogReader` implementing `LogReader`. |
| `llm_http.go` | Created | `HTTPLLMClient` implementing `LLMClient`. |
| `Dockerfile` | Created | Multi-stage static Go build + distroless non-root runtime. |
| `es_llm_test.go` | Created | `httptest` unit tests for ES reader and HTTP LLM client. |
| `main.go` | Modified | Env-driven selection of `LogReader` and `LLMClient` with startup logging. |
| `sre-agent` | Rebuilt | Compiled Linux amd64 binary (14 MB; ignored by Git). |

## 4. Exact Code Summary / Key Changes
- **`es_reader.go`:** `NewElasticsearchLogReader(baseURL, index, apiKey)` defaults index to `"logs-*"` and sets `http.Client{Timeout: 5 * time.Second}`. `FetchRecentErrors()` sends a `terms` query on `level`, sets `Authorization: ApiKey ...` if provided, checks HTTP `2xx`, and maps `_id`, `@timestamp`, `kubernetes.namespace_name`, `kubernetes.pod_name`, `level`, and `message` into `[]LogEntry`.
- **`llm_http.go`:** `NewHTTPLLMClient(apiURL, apiKey, model)` defaults model to `"gpt-4o-mini"` and sets `http.Client{Timeout: 15 * time.Second}`. `AnalyzeLog(entry)` sends system + user messages with `response_format: {"type":"json_object"}`, decodes `choices[0].message.content` into `RecommendationDraft`, and rejects empty `suggestion`/`command`.
- **`main.go`:** Checks `os.Getenv("ES_URL")` and `os.Getenv("LLM_API_URL")`, logging which implementation is active (without logging any API key).
- **`Dockerfile`:** `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-s -w" -o /sre-agent .` copied into `gcr.io/distroless/static-debian12:nonroot`.

## 5. How the New Code Works
- If no env vars are set (`ES_URL`, `LLM_API_URL`, `EXECUTE_MODE`), the app runs identically to Step 4 using `MockLogReader`, `MockLLMClient`, and `DryRunExecutor`.
- When `ES_URL` is set, startup queries Elasticsearch over HTTP/HTTPS with a 5s timeout.
- When `LLM_API_URL` is set, startup asks the configured LLM API for a structured JSON fix per log entry; every proposed command still passes through `ValidateCommand` before entering the approval queue.

## 6. How It Connects to Existing Components
- `ElasticsearchLogReader` implements `LogReader` (`logs.go`).
- `HTTPLLMClient` implements `LLMClient` (`llm.go`) and returns `RecommendationDraft`.
- `main.go` injects both into the existing `buildRecommendations(logs, llm)` pipeline (`approvals.go`), which continues to validate every command via `ValidateCommand` (`guardrails.go`).

## 7. New Go Concepts Introduced
- **Outbound HTTP requests (`http.NewRequest`, `http.Client{Timeout}`, `defer resp.Body.Close()`):** Always set timeouts and close response bodies to prevent hangs and socket leaks.
- **Dynamic JSON maps (`map[string]any`) vs. typed structs (`esSearchResponse`, `chatCompletionRequest`).**
- **Nested unmarshaling:** Decoding an outer API envelope (`choices[0].message.content`) and then unmarshaling the inner JSON string into `RecommendationDraft`.
- **In-process HTTP mock testing (`net/http/httptest.NewServer`).**
- **Static analysis (`go vet ./...`).**

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Step | Command / Action | Result |
| :--- | :--- | :--- |
| Step 5 static check | `go vet ./...` | **Pass** (0 issues). |
| Step 5 unit tests | `go test -v ./...` | **Pass (7/7):** 4 previous tests + `TestElasticsearchLogReader_ParsesHits`, `TestHTTPLLMClient_ParsesStrictDraft`, `TestHTTPLLMClient_RejectsMalformedJSON` (`0.024s`). |
| Step 5 build | `go build -buildvcs=false -o sre-agent .` | **Pass** (`14M` binary). |

**Not tested:** `docker build` (not executed this turn), live Elasticsearch cluster, live Cloud LLM API, and live `kubectl` execution against GKE.

## 9. Security Considerations
**Added in Step 5:**
- **Prompt-injection hardening:** System prompt explicitly tells the LLM to treat log text as untrusted data; deterministic `ValidateCommand` guardrails still enforce command policy regardless of LLM output.
- **Secrets from env only:** `ES_API_KEY` and `LLM_API_KEY` are read exclusively from environment variables and never logged or hardcoded.
- **Non-root distroless container:** No shell in final image; defaults to `EXECUTE_MODE=dry-run`.
- **Bounded HTTP timeouts:** 5s for Elasticsearch, 15s for LLM API.

**Remaining gaps (before production GKE):**
- No authentication/authorization (OIDC + RBAC) or CSRF tokens on the Web UI.
- No PostgreSQL persistence for incidents, decisions, or audit trail.
- No GKE manifests yet (`Deployment`, `Service`, namespace-scoped `Role`/`RoleBinding`, `NetworkPolicy`, `External Secrets` / Secret Manager integration).
- No TLS configuration inside the Go server (rely on GKE Ingress / mesh or add TLS).

## 10. What Remains Unimplemented (Planned Only)
- PostgreSQL persistence store (with PgBouncer + daily partitioning for high write volume).
- GKE deployment manifests (`Deployment`, `Service`, `ServiceAccount` + minimal RBAC, `NetworkPolicy`, `livenessProbe`/`readinessProbe`).
- Authentication/authorization (Google SSO/OIDC + RBAC) and CSRF protection.
- Periodic background polling loop for EFK logs (currently fetched once on startup).
- End-to-end `docker build` verification and live GKE/EFK integration test.

---

# Background EFK Polling Loop & Graceful Shutdown

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

## 1. What Was Implemented
1. **Background Log Poller (`poller.go`):** `Poller` struct with `PollOnce()` and `Run(ctx)` that periodically fetches logs, skips already-seen `LogID`s, analyzes new entries with `LLMClient`, validates commands through `ValidateCommand`, and appends them to `ApprovalStore`.
2. **Thread-Safe Deduplication (`approvals.go`):** Added `HasLogID(logID)` and `AddIfNew(rec)` protected by `sync.Mutex`.
3. **Startup Integration & Signal Handling (`main.go`):**
   - Reads `POLL_INTERVAL` env var (default `30s`, parsed via `time.ParseDuration`).
   - Runs `poller.PollOnce()` once on startup so the UI starts populated (non-fatal if Elasticsearch is temporarily unreachable).
   - Launches `go poller.Run(ctx)` tied to `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`.
4. **Unit Tests (`poller_test.go`):** Verifies deduplication across repeated polls and auto-rejection of unsafe LLM commands.

## 2. Why We Need It
- Previously, logs were fetched **only once at startup**. A real SRE agent must continuously watch EFK for new errors.
- Deduplication prevents the same error log from spamming duplicate approval cards or wasting LLM API calls.
- Graceful shutdown via `SIGTERM` lets Kubernetes stop the pod cleanly without abruptly killing work in progress.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `poller.go` | Created | `Poller`, `PollOnce()`, and `Run(ctx)` background loop. |
| `poller_test.go` | Created | Stub `LogReader`/`LLMClient` tests for deduplication & guardrail enforcement. |
| `approvals.go` | Modified | Added `HasLogID` and `AddIfNew` mutex-protected methods. |
| `main.go` | Modified | Added `POLL_INTERVAL`, initial poll, `signal.NotifyContext`, and `go poller.Run(ctx)`. |
| `sre-agent` | Rebuilt | Compiled Linux amd64 binary (14 MB; ignored by Git). |

## 4. Exact Code Summary / Key Changes
- **`poller.go`:** `PollOnce()` skips entries where `p.Store.HasLogID(entry.ID)` is true, runs `p.LLM.AnalyzeLog(entry)`, rejects commands failing `ValidateCommand`, and calls `p.Store.AddIfNew(rec)`. `Run(ctx)` loops with `time.NewTicker(interval)` and `select` on `<-ctx.Done()` / `<-ticker.C`.
- **`approvals.go`:** `HasLogID` and `AddIfNew` lock `s.mu` and prevent duplicate `LogID` entries in `s.items`.
- **`main.go`:** Parses `POLL_INTERVAL` (defaults to `30s`), runs initial `poller.PollOnce()`, creates `ctx, stop := signal.NotifyContext(...)`, starts `go poller.Run(ctx)`.

## 5. How the New Code Works
1. On startup, `main()` runs `poller.PollOnce()` synchronously.
2. Then it spawns a background **goroutine** (`go poller.Run(ctx)`) while the main goroutine runs `http.ListenAndServe`.
3. Every `POLL_INTERVAL`, `ticker.C` fires, calling `PollOnce()`. Only brand-new `LogID`s hit the LLM and enter the queue.
4. When `SIGINT` or `SIGTERM` arrives, `ctx.Done()` closes and `Run(ctx)` logs `"poller stopped"` and exits cleanly.

## 6. How It Connects to Existing Components
- `Poller` reuses `LogReader` (`logs.go` / `es_reader.go`), `LLMClient` (`llm.go` / `llm_http.go`), `ValidateCommand` (`guardrails.go`), and `ApprovalStore` (`approvals.go`).
- `main.go` orchestrates the HTTP server and background poller side by side.

## 7. New Go Concepts Introduced
- **Goroutines (`go poller.Run(ctx)`):** Lightweight concurrent background execution managed by the Go runtime.
- **Timers & channels (`time.NewTicker`, `<-ticker.C`, `select`):** Idiomatic periodic background loops in Go.
- **OS signal cancellation (`signal.NotifyContext`, `os.Interrupt`, `syscall.SIGTERM`):** Clean shutdown for containers/Kubernetes pods.
- **Test doubles / stubs (`stubLogReader`, `stubUnsafeLLM`):** Testing business logic in isolation using Go interfaces.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (8/8)** including `TestPoller_DeduplicatesAndBlocksUnsafeCommands` (`0.013s`). |
| Build | `go build -buildvcs=false -o sre-agent .` | **Pass** (`14M` binary). |

**Not tested:** Live background polling against a real Elasticsearch cluster or `SIGTERM` shutdown inside a Kubernetes pod.

## 9. Security Considerations
- **LLM cost/DoS protection:** `HasLogID` prevents repeated polling from calling the paid cloud LLM API twice for the same log ID.
- **Guardrails enforced on every poll:** Commands returned by `LLMClient` during background polling are immediately checked by `ValidateCommand` and auto-rejected if unsafe.
- **Remaining gaps:** No authentication/authorization, CSRF protection, PostgreSQL persistence, or Kubernetes RBAC manifests yet.

## 10. What Remains Unimplemented (Planned Only)
- GKE deployment manifests (`Deployment`, `Service`, `ServiceAccount` + least-privilege RBAC, `NetworkPolicy`, probes).
- PostgreSQL persistence store (with PgBouncer + daily partitioning).
- Authentication/authorization (OIDC + RBAC) and CSRF protection.
- `http.Server.Shutdown(ctx)` for draining active HTTP requests on `SIGTERM`.
- End-to-end `docker build` verification and live GKE/EFK integration test.

---

# Hardened GKE Deployment Manifests

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/`*

## 1. What Was Implemented
Added 7 Kubernetes YAML manifests under `k8s/` (11 resources total) for deploying the SRE Agent safely to GKE:
1. `k8s/namespace.yaml` — isolated `sre-agent` namespace.
2. `k8s/rbac.yaml` — `ServiceAccount`, read-only `ClusterRole` (excludes `secrets`), `ClusterRoleBinding`, and namespace-scoped `Role` / `RoleBinding` example for `payments`.
3. `k8s/configmap.yaml` — non-secret configuration (`PORT`, `EXECUTE_MODE: "dry-run"`, `POLL_INTERVAL`, `ES_INDEX`, `LLM_MODEL`).
4. `k8s/secret.example.yaml` — placeholder template only (no real secrets).
5. `k8s/deployment.yaml` — non-root hardened `Deployment` with `readOnlyRootFilesystem`, dropped capabilities, `seccompProfile: RuntimeDefault`, `/healthz` probes, and `64Mi`/`256Mi` RAM limits.
6. `k8s/service.yaml` — internal `ClusterIP` service on port `8090`.
7. `k8s/networkpolicy.yaml` — restricts ingress (`8090`) and egress (DNS `53`, Elasticsearch `9200`, HTTPS `443`).

## 2. Why We Need It
- Prepares the Go container for GKE using **least privilege** from day one (no root, no `secrets` read access, internal-only Service, restricted egress).
- Keeps `EXECUTE_MODE` set to `"dry-run"` by default even when deployed.
- Aligns with the v2 architecture plan (optional `runtimeClassName: gvisor` comment and `ClusterIP` until OIDC auth is added).

## 3. Files Created or Modified
| File | Status | Resources |
| :--- | :--- | :--- |
| `k8s/namespace.yaml` | Created | `Namespace` |
| `k8s/rbac.yaml` | Created | `ServiceAccount`, `ClusterRole`, `ClusterRoleBinding`, `Role`, `RoleBinding` |
| `k8s/configmap.yaml` | Created | `ConfigMap` |
| `k8s/secret.example.yaml` | Created | `Secret` (template placeholders only) |
| `k8s/deployment.yaml` | Created | `Deployment` |
| `k8s/service.yaml` | Created | `Service` |
| `k8s/networkpolicy.yaml` | Created | `NetworkPolicy` |

## 4. Exact Code Summary / Key Changes
- **RBAC:** Cluster-wide read-only on `pods`, `pods/log`, `events`, `services`, `endpoints`, `deployments`, `replicasets`; write verbs (`get`, `patch`, `update`) scoped strictly to `deployments` in `payments`.
- **Pod Security:** `runAsNonRoot: true`, `runAsUser: 65532`, `allowPrivilegeEscalation: false`, `readOnlyRootFilesystem: true`, `capabilities.drop: ["ALL"]`, `seccompProfile.type: RuntimeDefault`.
- **Resources & Probes:** `requests: 50m/64Mi`, `limits: 250m/256Mi`; `livenessProbe` and `readinessProbe` target `GET /healthz` on port `http` (`8090`).
- **Networking:** `Service` is `ClusterIP` (not `LoadBalancer`). `NetworkPolicy` allows ingress `8090` from `sre-agent` and `ingress-nginx` namespaces and egress only on `53`, `9200`, and `443`.

## 5. How the New Code Works
Applying `k8s/` (after updating the image path and creating real secrets via Secret Manager / External Secrets Operator) creates the namespace, least-privilege identity, config, hardened pod, internal service, and firewall policy.

## 6. How It Connects to Existing Components
- `ConfigMap` / `Secret` keys match the exact env vars read in `main.go` (`PORT`, `EXECUTE_MODE`, `POLL_INTERVAL`, `ES_URL`, `ES_INDEX`, `ES_API_KEY`, `LLM_API_URL`, `LLM_API_KEY`, `LLM_MODEL`).
- Probes call `GET /healthz` implemented in `main.go`.
- Non-root UID `65532` matches `gcr.io/distroless/static-debian12:nonroot` in `Dockerfile`.

## 7. New Concepts Introduced
- **Least-privilege Kubernetes RBAC:** Cluster-wide read-only vs. namespace-scoped write `Role`.
- **Pod Security Context & Seccomp:** Dropping Linux capabilities and mounting root filesystem read-only.
- **Liveness vs. Readiness Probes:** Restart unhealthy pods vs. gate Service traffic until ready.
- **`NetworkPolicy`:** Pod-level L3/L4 firewall rules (enforced by GKE Dataplane V2 / Cilium).
- **`ClusterIP` + `port-forward`:** Internal access until auth/OIDC is configured.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| YAML syntax validation | `python3` `yaml.safe_load_all` across `k8s/*.yaml` | **Pass (7/7 files, 11 resources).** |

**Not tested:** `kubectl apply --dry-run=server` (no `kubectl` or GKE cluster access locally) and `docker build`.

## 9. Security Considerations
- **No real secrets committed:** `k8s/secret.example.yaml` contains only `REPLACE_WITH_...` placeholders.
- **No `secrets` RBAC access:** `sre-agent-reader` explicitly omits Kubernetes `Secret` resources.
- **NetworkPolicy egress hardening note:** Port `443` currently has no CIDR restriction; narrow it to your GKE API server + approved LLM endpoint/proxy in production (e.g., via Cilium L7 FQDN policies).
- **Live `kubectl` note:** The distroless runtime image does **not** include the `kubectl` binary. When switching to live remediation, either call the Kubernetes API directly via `client-go` or build a minimal image containing `kubectl` pinned by checksum.

## 10. What Remains Unimplemented (Planned Only)
- **PostgreSQL persistence store** (next task!).
- Authentication/authorization (OIDC + RBAC) and CSRF protection.
- External Secrets Operator / GCP Secret Manager manifest.
- Optional GKE Sandbox (`runtimeClassName: gvisor`) and L7 egress proxy.
- `http.Server.Shutdown(ctx)` graceful HTTP request draining.

---

# PostgreSQL Schema & `RecommendationStore` Interface

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

## 1. What Was Implemented
1. **PostgreSQL Migration Schema (`migrations/001_init.sql`):**
   - `recommendations` table with `UNIQUE (log_id)` deduplication, `CHECK` constraints on `risk`/`status`, `fillfactor = 85` for HOT updates, and targeted index `(status, updated_at DESC)`.
   - `audit_events` table with **daily declarative partitioning** (`PARTITION BY RANGE (created_at)`) and an initial sample daily partition.
   - Documented production tuning notes (PgBouncer transaction pooling, `checkpoint_completion_target = 0.9`, `max_wal_size`, keeping `synchronous_commit = on` for approvals).
2. **`RecommendationStore` Interface (`store.go`):** Abstracts `List`, `HasLogID`, `AddIfNew`, `Decide`, and `SetExecutionResult`.
3. **Fail-Fast Store Factory (`NewStoreFromEnv`):** Returns the in-memory `ApprovalStore` when `DATABASE_URL` is empty; returns `ErrPostgresDriverMissing` explicitly if `DATABASE_URL` is set before adding a real `pgx/v5` driver.
4. **Decoupled Poller & Main (`poller.go`, `main.go`):** Switched `Poller.Store` from concrete `*ApprovalStore` to `RecommendationStore` and wired `NewStoreFromEnv(os.Getenv("DATABASE_URL"))`.
5. **Unit Test (`store_test.go`):** Verifies interface satisfaction, deduplication through the interface, and fail-fast behavior when `DATABASE_URL` is set.

## 2. Why We Need It
- **Real production schema** ready for Cloud SQL / PostgreSQL with instant partition retention (`DROP TABLE` instead of heavy `DELETE`s).
- **Zero-risk interface swap:** When `pgx/v5` is added next, `poller.go` and `main.go` handlers do not need to change.
- **No silent data loss:** Returning `ErrPostgresDriverMissing` guarantees the server never pretends to persist to PostgreSQL while silently keeping data in RAM.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `migrations/001_init.sql` | Created | PostgreSQL schema (`recommendations`, partitioned `audit_events`, tuning notes). |
| `store.go` | Created | `RecommendationStore` interface, `ErrPostgresDriverMissing`, `NewStoreFromEnv`. |
| `store_test.go` | Created | Unit tests for `NewStoreFromEnv` and interface deduplication. |
| `poller.go` | Modified | `Poller.Store` typed as `RecommendationStore` interface. |
| `main.go` | Modified | Calls `NewStoreFromEnv(os.Getenv("DATABASE_URL"))` and logs active backend. |
| `sre-agent` | Rebuilt | Compiled Linux amd64 binary (14 MB; ignored by Git). |

## 4. Exact Code Summary / Key Changes
- **`migrations/001_init.sql`:** `recommendations` (`PRIMARY KEY (id)`, `UNIQUE (log_id)`, `CHECK` constraints, `fillfactor = 85`); `audit_events` (`PARTITION BY RANGE (created_at)`, composite `PRIMARY KEY (id, created_at)`).
- **`store.go`:** Defines `RecommendationStore` (5 methods) and `NewStoreFromEnv(databaseURL string) (RecommendationStore, string, error)`.
- **`poller.go` & `main.go`:** Now depend on `RecommendationStore` rather than concrete `*ApprovalStore`.

## 5. How the New Code Works
- With `DATABASE_URL` empty (local dev): logs `"using memory store"` and runs `ApprovalStore` in memory.
- With `DATABASE_URL` set: fails fast on startup with `ErrPostgresDriverMissing` until a `pgx/v5`-backed `PostgresStore` is added.

## 6. How It Connects to Existing Components
- `ApprovalStore` (`approvals.go`) implicitly satisfies `RecommendationStore` (`store.go`).
- `Poller` (`poller.go`) and HTTP handlers (`main.go`) talk only to the interface.
- `migrations/001_init.sql` mirrors the exact fields of `Recommendation` (`approvals.go`).

## 7. New Concepts Introduced
- **Declarative partitioning (`PARTITION BY RANGE`):** Splitting large append-only audit tables by day for fast queries and instant retention drops.
- **`fillfactor = 85` (HOT updates):** Leaves free page space so status transitions (`pending` → `approved`) avoid expensive index rewrites.
- **Fail-fast configuration:** Explicitly refusing to start when a required backend driver is missing instead of silently falling back to memory.
- **Repository / Store interface pattern:** Decoupling business logic from storage implementation.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (9/9)** including `TestNewStoreFromEnv` (`0.023s`). |
| Build | `go build -buildvcs=false -o sre-agent .` | **Pass** (`14M` binary). |

**Not tested:** Executing `migrations/001_init.sql` against a live PostgreSQL instance (no `psql`/Postgres server connected in this session).

## 9. Security Considerations
- **No silent downgrade:** If someone configures `DATABASE_URL` in production expecting durable audit logs, startup fails loudly rather than silently using volatile memory.
- **Schema constraints:** `CHECK` constraints enforce valid `risk` and `status` values at the database layer.
- **No secrets committed:** Test uses a dummy localhost URL string only.

## 10. What Remains Unimplemented (Planned Only)
- Actual `pgx/v5`-backed `PostgresStore` implementation (requires fetching `github.com/jackc/pgx/v5` and running against PostgreSQL).
- Automated daily partition creation (`pg_partman` or cron Job).
- Authentication/authorization (OIDC + RBAC) and CSRF protection.
- `http.Server.Shutdown(ctx)` graceful HTTP request draining.

---

# Web UI Security Middleware (CSRF, Basic Auth, Headers) & Graceful HTTP Shutdown

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

## 1. What Was Implemented
1. **CSRF Protection (`security.go`, `main.go`):**
   - Double-submit cookie pattern using 32-byte cryptographically random hex token (`crypto/rand`).
   - Cookie flags: `HttpOnly`, `SameSite=Lax`, `Path=/`.
   - Hidden `csrf_token` field added to both **Approve** and **Reject** forms; validated with `crypto/subtle.ConstantTimeCompare`.
2. **Optional HTTP Basic Auth (`security.go`, `main.go`):**
   - Enabled when both `UI_USERNAME` and `UI_PASSWORD` are set.
   - Constant-time comparison for username and password.
   - Keeps `GET /healthz` unauthenticated so Kubernetes liveness/readiness probes continue working.
3. **Baseline Security Headers (`security.go`):**
   - Adds `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy: no-referrer` on all responses.
4. **Hardened `http.Server` & Graceful Shutdown (`main.go`):**
   - Explicit timeouts (`ReadHeaderTimeout: 5s`, `ReadTimeout: 10s`, `WriteTimeout: 15s`, `IdleTimeout: 60s`).
   - On `SIGINT`/`SIGTERM`, calls `srv.Shutdown(shutdownCtx)` with a 10-second drain window and stops the background poller cleanly.
5. **Unit Tests (`security_test.go`):** Covers `withOptionalBasicAuth`, `verifyCSRFToken`, and `withSecurityHeaders`.

## 2. Why We Need It
- **CSRF protection:** Prevents a malicious website visited by an SRE from silently submitting `POST /approve` using their browser session.
- **Basic Auth (interim):** Provides immediate access control on internal `port-forward` / staging deployments before OIDC/SSO is added.
- **Security headers:** Prevents clickjacking (`X-Frame-Options: DENY`), MIME sniffing (`nosniff`), and URL leakage (`no-referrer`).
- **Timeouts + graceful shutdown:** Mitigates Slowloris attacks and prevents Kubernetes pod terminations from dropping in-flight HTTP requests.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `security.go` | Created | CSRF helpers, `withSecurityHeaders`, and `withOptionalBasicAuth` middleware. |
| `security_test.go` | Created | Unit tests for Basic Auth, CSRF verification, and security headers. |
| `main.go` | Modified | Added hidden CSRF fields in template, enforced CSRF on `POST`, wrapped handler with middleware, replaced `http.ListenAndServe` with `http.Server` + `srv.Shutdown`. |
| `sre-agent` | Rebuilt | Compiled Linux amd64 binary (14 MB; ignored by Git). |

## 4. Exact Code Summary / Key Changes
- **`security.go`:**
  - `generateCSRFToken()` reads 32 random bytes from `crypto/rand` and hex-encodes them.
  - `ensureCSRFCookie(w, r)` reuses existing `sre_csrf` cookie or sets a new `HttpOnly; SameSite=Lax` cookie.
  - `verifyCSRFToken(r)` compares cookie value and `r.FormValue("csrf_token")` via `subtle.ConstantTimeCompare`.
  - `withOptionalBasicAuth` skips `/healthz` and checks `r.BasicAuth()` in constant time.
- **`main.go`:**
  - Template forms include `<input type="hidden" name="csrf_token" value="{{$.CSRFToken}}">`.
  - `POST /recommendations/{id}/{action}` returns `403 Forbidden` if `verifyCSRFToken(r)` fails.
  - Wraps `mux` with `withSecurityHeaders(withOptionalBasicAuth(uiUser, uiPass, mux))`.
  - Configures `http.Server` timeouts and shuts down cleanly on `<-ctx.Done()`, ignoring expected `http.ErrServerClosed`.

## 5. How the New Code Works
1. Incoming request passes through `withSecurityHeaders` → `withOptionalBasicAuth` → `mux`.
2. `GET /` issues/reuses the `sre_csrf` cookie and embeds the token into every Approve/Reject form.
3. Clicking Approve/Reject sends both cookie and form field; server verifies equality in constant time before calling `store.Decide`.
4. Sending `SIGTERM` closes `ctx.Done()`, stopping the background poller and draining HTTP requests via `srv.Shutdown`.

## 6. How It Connects to Existing Components
- Middleware wraps the existing `http.NewServeMux()` without changing `logs.go`, `es_reader.go`, `llm.go`, `llm_http.go`, `guardrails.go`, `executor.go`, `approvals.go`, `poller.go`, or `store.go`.
- `ctx` from `signal.NotifyContext` now coordinates shutdown for both `Poller.Run(ctx)` and `srv.Shutdown`.

## 7. New Go Concepts Introduced
- **HTTP middleware pattern:** `func(next http.Handler) http.Handler` composable wrappers.
- **Cryptographic randomness & constant-time comparison:** `crypto/rand` and `crypto/subtle.ConstantTimeCompare` (prevents timing side-channels).
- **Double-submit cookie CSRF defense** and `http.Cookie` flags (`HttpOnly`, `SameSite`).
- **Graceful `http.Server.Shutdown(ctx)`** and `http.ErrServerClosed`.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command / Action | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (12/12)** including `TestOptionalBasicAuth`, `TestVerifyCSRFToken`, `TestWithSecurityHeaders` (`0.028s`). |
| Build | `go build -buildvcs=false -o sre-agent .` | **Pass** (`14M` binary). |
| Live CSRF check | `POST /recommendations/rec-log-001/approve` without token | **Pass:** `HTTP 403`. |
| Live header + cookie check | `GET /` on `:8090` | **Pass:** `nosniff`, `DENY`, `no-referrer`, `sre_csrf` `HttpOnly; SameSite=Lax`. |
| Live CSRF approve | `POST` with matching cookie + form token | **Pass:** `HTTP 303`, audit log recorded `[DRY-RUN]`. |
| Live graceful shutdown | `kill -TERM $PID` | **Pass:** logged `shutting down HTTP server gracefully...` and `poller stopped: context canceled`. |

**Not tested:** `UI_USERNAME`/`UI_PASSWORD` against a live browser (tested via `httptest` unit test), and `Secure` cookie flag (requires HTTPS/TLS termination).

## 9. Security Considerations
- **Cookie `Secure` flag note:** Not set on `sre_csrf` yet so local `http://localhost:8090` works; enable `Secure: true` when serving behind HTTPS in GKE.
- **Basic Auth is interim:** Over plain HTTP, Basic Auth is base64-encoded (not encrypted); only use behind TLS or `kubectl port-forward`, and migrate to Google SSO/OIDC for production.
- **No secrets committed:** Credentials are read solely from `UI_USERNAME` / `UI_PASSWORD` env vars.

## 10. What Remains Unimplemented (Planned Only)
- Real `pgx/v5` PostgreSQL adapter implementing `RecommendationStore` against `migrations/001_init.sql`.
- Google SSO / OIDC + RBAC replacing interim Basic Auth.
- `Secure: true` cookie toggle for HTTPS production deployments.
- `docker build` verification and live GKE deployment/integration tests.

---

# PostgreSQL `pgx/v5` Adapter (`PostgresStore`)

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

## 1. What Was Implemented
1. **`github.com/jackc/pgx/v5` (`v5.14.1`) added** to `go.mod` / `go.sum` (first external dependency).
2. **`PostgresStore` (`postgres_store.go`):** Full `RecommendationStore` implementation backed by `pgxpool.Pool`:
   - `NewPostgresStore(ctx, databaseURL)` parses DSN, caps `MaxConns = 10`, enables `QueryExecModeSimpleProtocol` (PgBouncer transaction pooling safe), and pings with a 5s timeout.
   - `List()`, `HasLogID(logID)`, `AddIfNew(rec)`, `Decide(id, newStatus)`, `SetExecutionResult(id, result)`, and `Close()`.
   - Atomic SQL transactions insert corresponding rows into the partitioned `audit_events` table alongside every creation, decision, and execution result.
3. **Store Factory Updated (`store.go`, `main.go`):** `NewStoreFromEnv(ctx, databaseURL)` now returns a real `*PostgresStore` + cleanup closure when `DATABASE_URL` is set (still failing fast if invalid/unreachable — never silently downgrading to memory).
4. **Dockerfile Updated:** Copies `go.sum` and runs `go mod download` for cached container builds.
5. **Unit Test Updated (`store_test.go`):** Verifies empty DSN returns `memory` store and invalid DSN returns a real parse error.

## 2. Why We Need It
- Moves the SRE Agent from volatile RAM to durable, multi-replica-safe **PostgreSQL** storage.
- `ON CONFLICT (log_id) DO NOTHING` and `WHERE id = $1 AND status = 'pending'` eliminate race conditions even when multiple pods run concurrently.
- `QueryExecModeSimpleProtocol` avoids prepared-statement conflicts behind **PgBouncer** transaction pooling.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `postgres_store.go` | Created | `pgxpool`-backed `PostgresStore` implementing `RecommendationStore`. |
| `go.mod` / `go.sum` | Modified / Created | Added `github.com/jackc/pgx/v5 v5.14.1` and transitive dependencies. |
| `store.go` | Modified | Removed `ErrPostgresDriverMissing`; `NewStoreFromEnv` now connects `PostgresStore` and returns cleanup func. |
| `store_test.go` | Modified | Updated signature and tested empty vs. invalid `DATABASE_URL`. |
| `main.go` | Modified | Moved `signal.NotifyContext` above store init and added `defer closeStore()`. |
| `Dockerfile` | Modified | Added `COPY go.mod go.sum ./` and `RUN go mod download`. |
| `sre-agent` | Rebuilt | Compiled Linux amd64 binary (20 MB; ignored by Git). |

## 4. Exact Code Summary / Key Changes
- **`NewPostgresStore`:** Sets `cfg.MaxConns = 10`, `cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol`, verifies with `pool.Ping`.
- **`AddIfNew`:** Transaction runs `INSERT ... ON CONFLICT (log_id) DO NOTHING`; if `RowsAffected() > 0`, inserts `created_<status>` into `audit_events`.
- **`Decide`:** Transaction runs `UPDATE recommendations SET status = $2, updated_at = NOW() WHERE id = $1 AND status = 'pending' RETURNING ...`. If `pgx.ErrNoRows`, checks `EXISTS` to return `ErrAlreadyDecided` vs. `ErrNotFound`; on success, inserts `decision_<status>` into `audit_events`.
- **`SetExecutionResult`:** Transaction updates `execution_result` and appends `execution_result` row to `audit_events`.

## 5. How the New Code Works
- With `DATABASE_URL` empty → uses in-memory `ApprovalStore` (zero setup for local dev).
- With `DATABASE_URL` set → connects via `pgxpool`, verifies connectivity with `Ping`, persists all recommendations and audit events transactionally, and closes the pool cleanly via `defer closeStore()` on `SIGINT`/`SIGTERM`.

## 6. How It Connects to Existing Components
- `PostgresStore` implements `RecommendationStore` (`store.go`) and writes directly to the schema in `migrations/001_init.sql`.
- `Poller` (`poller.go`) and HTTP handlers (`main.go`) required zero logic changes.

## 7. New Go Concepts Introduced
- **External dependencies (`go get`, `go mod tidy`, `go.sum`).**
- **Connection pooling (`pgxpool.Pool`)** and `defer closeStore()`.
- **Parameterized SQL (`$1, $2, ...`)** preventing SQL injection.
- **Database transactions (`pool.Begin`, `defer tx.Rollback`, `tx.Commit`).**
- **Atomic conditional updates (`INSERT ... ON CONFLICT DO NOTHING`, `UPDATE ... WHERE status = 'pending' RETURNING`).**

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Dependency resolution | `go get github.com/jackc/pgx/v5 && go mod tidy` | **Pass** (`pgx/v5 v5.14.1`). |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (12/12)** including updated `TestNewStoreFromEnv` (`0.025s`). |
| Build | `go build -buildvcs=false -o sre-agent .` | **Pass** (`20M` binary). |

**Not tested:** End-to-end queries against a live PostgreSQL server (no PostgreSQL instance running locally in this session).

## 9. Security Considerations
- **SQL injection prevention:** Every query uses parameterized placeholders (`$1`, `$2`, ...); zero string concatenation of user or log input.
- **No silent downgrade:** Invalid or unreachable `DATABASE_URL` fails startup immediately.
- **Transactional audit trail:** Every state change writes its corresponding `audit_events` row atomically inside the same database transaction.
- **Secrets hygiene:** `DATABASE_URL` is read only from environment variables and never logged.

## 10. What Remains Unimplemented (Planned Only)
- Live integration test running `migrations/001_init.sql` + `PostgresStore` against a real PostgreSQL / Cloud SQL instance.
- Automated migration runner on startup (or dedicated Kubernetes init/Job).
- Google SSO / OIDC + RBAC replacing interim Basic Auth.
- `README.md` quickstart documentation.
- `docker build` verification and live GKE deployment.

---

# Jira Ticketing, Slack Notifications & GitHub Actions Webhook

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

## 1. What Was Implemented
1. **Jira Cloud Integration (`jira.go`):**
   - `JiraClient` interface (`CreateTicket(rec Recommendation) (JiraTicket, error)`).
   - `HTTPJiraClient` calling Jira REST API v3 `POST /rest/api/3/issue` with Basic Auth (`JIRA_EMAIL`, `JIRA_API_TOKEN`), `JIRA_PROJECT_KEY`, `JIRA_ISSUE_TYPE` (default `Bug`), labels (`sre-agent`, `backend`, `<namespace>`), and ADF description.
   - `MockJiraClient` fallback when `JIRA_URL` is unset.
2. **Slack Notification Channel (`slack.go`):**
   - `Notifier` interface with `NotifyTicketCreated` (pings `JIRA_OWNER_SLACK_MENTION` so you can assign the ticket to the right full-stack developer) and `NotifyPipelineFailure` (pings the GitHub Actions `actor` with cause, run URL, and how to fix it).
   - `SlackWebhookNotifier` (posts to `SLACK_WEBHOOK_URL` with 5s timeout) and `LogNotifier` fallback.
3. **Web UI & Webhook Routes (`main.go`, `security.go`):**
   - Added CSRF-protected **Create Jira Ticket** button (`POST /recommendations/{id}/jira`) on each incident card.
   - Added `POST /webhooks/github-actions` (body capped at 1 MiB, optional HMAC-SHA256 verification via `GITHUB_WEBHOOK_SECRET` / `X-Hub-Signature-256`) that runs `LLMClient.AnalyzeLog` and notifies the pipeline runner on Slack.
4. **GitHub Actions Workflow (`.github/workflows/ci.yml`):** Runs `go vet ./...` and `go test -v ./...`, and on failure posts a signed JSON event to `SRE_AGENT_WEBHOOK_URL`.
5. **Unit Tests (`integrations_test.go`):** Covers `HTTPJiraClient`, `SlackWebhookNotifier`, and `verifyGitHubSignature`.

## 2. Why We Need It
- Bridges SRE observability to engineering action: backend pod logs become **Jira tickets** assigned by you to full-stack developers, with instant **Slack** alerts.
- Closes the CI loop: when a **GitHub Actions** pipeline fails, the developer who triggered it immediately receives the diagnosis and suggested fix on Slack.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `jira.go` | Created | `JiraClient`, `MockJiraClient`, `HTTPJiraClient`, `truncate`. |
| `slack.go` | Created | `PipelineEvent`, `Notifier`, `LogNotifier`, `SlackWebhookNotifier`. |
| `integrations_test.go` | Created | `httptest` tests for Jira, Slack, and HMAC signature verification. |
| `.github/workflows/ci.yml` | Created | CI vet/test workflow + failure webhook alert. |
| `security.go` | Modified | Added `verifyGitHubSignature` (HMAC-SHA256 + constant-time compare). |
| `main.go` | Modified | Wired `JiraClient`, `Notifier`, `Create Jira Ticket` UI button, and `POST /webhooks/github-actions`. |

## 4. Exact Code Summary / Key Changes
- **`jira.go`:** Posts Atlassian Document Format (ADF) JSON to `{JIRA_URL}/rest/api/3/issue` with Basic Auth, labels `["sre-agent", "backend", rec.Namespace]`, and returns `JiraTicket{Key, URL}`.
- **`slack.go`:** Sends formatted Slack mrkdwn messages containing clickable Jira/GitHub links, owner mention (`JIRA_OWNER_SLACK_MENTION`), pipeline actor (`@actor`), likely cause, and suggested fix.
- **`security.go`:** `verifyGitHubSignature` computes `sha256=<hex>` HMAC and compares with `subtle.ConstantTimeCompare`.
- **`main.go`:** Caps webhook body with `io.LimitReader(r.Body, 1<<20)`; validates HMAC when `GITHUB_WEBHOOK_SECRET` is set; returns `202 Accepted` with JSON diagnosis summary.

## 5. How the New Code Works
1. **Backend Log → Jira → Slack:** Click **Create Jira Ticket** (or POST with CSRF token) → creates Jira ticket → records ticket key/URL in `ExecutionResult` → sends Slack message mentioning `JIRA_OWNER_SLACK_MENTION` to assign it.
2. **GitHub Actions Failure → Diagnosis → Slack:** Failing job posts `{repo, workflow, actor, status, run_url, logs}` with `X-Hub-Signature-256` → webhook verifies signature → `LLMClient.AnalyzeLog` diagnoses → Slack notifies `@actor` with cause and fix.

## 6. How It Connects to Existing Components
- Reuses `LLMClient` (`llm.go` / `llm_http.go`), `RecommendationStore` (`store.go`), CSRF helpers (`security.go`), and `Recommendation` (`approvals.go`).
- `.github/workflows/ci.yml` runs the same `go vet` and `go test` checks verified locally.

## 7. New Go Concepts Introduced
- **HMAC-SHA256 webhook verification (`crypto/hmac`, `crypto/sha256`).**
- **Bounded request reads (`io.LimitReader`)** to prevent oversized payload DoS.
- **Atlassian Document Format (ADF)** JSON payloads for Jira Cloud REST API v3.
- **External notification interfaces (`JiraClient`, `Notifier`)** with clean mock/stdout fallbacks.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command / Action | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (15/15)** including `TestHTTPJiraClient_CreateTicket`, `TestSlackWebhookNotifier`, `TestVerifyGitHubSignature` (`0.035s`). |
| Build | `go build -buildvcs=false -o sre-agent .` | **Pass.** |
| Workflow YAML | `python3` `yaml.safe_load` on `.github/workflows/ci.yml` | **Pass (`OK ci.yml`).** |
| Live Jira flow | `POST /recommendations/rec-log-001/jira` with CSRF | **Pass:** `HTTP 303`, mock ticket `MOCK-log-001` logged to Slack. |
| Live webhook flow | `POST /webhooks/github-actions` (`actor: "sara"`, `OOMKilled`) | **Pass:** `HTTP 202`, JSON fix returned, mock Slack notified `@sara`. |

**Not tested:** Live Jira Cloud API, live Slack Incoming Webhook URL, and live GitHub Actions runner firing against a deployed endpoint.

## 9. Security Considerations
- **Webhook authentication:** `X-Hub-Signature-256` verified in constant time when `GITHUB_WEBHOOK_SECRET` is set; body capped at `1 MiB`.
- **CSRF protected:** `POST /recommendations/{id}/jira` requires valid CSRF cookie + form token.
- **Secrets from env/GitHub Secrets only:** `JIRA_API_TOKEN`, `SLACK_WEBHOOK_URL`, and `GITHUB_WEBHOOK_SECRET` are never hardcoded or logged.
- **Note for production:** If enabling `UI_USERNAME`/`UI_PASSWORD` Basic Auth, exempt `/webhooks/github-actions` in `withOptionalBasicAuth` (it uses HMAC instead of Basic Auth) and make `GITHUB_WEBHOOK_SECRET` mandatory.

## 10. What Remains Unimplemented (Planned Only)
- Mapping GitHub usernames (`actor`) to exact Slack user IDs (`<@U...>`) for true DM/mention notifications.
- `withOptionalBasicAuth` exemption for `/webhooks/github-actions` when Basic Auth is turned on.
- `docker build` verification and `docker-compose.yml` local stack.
- `README.md` documenting all env vars (`ES_*`, `LLM_*`, `JIRA_*`, `SLACK_*`, `GITHUB_WEBHOOK_SECRET`, `DATABASE_URL`).

---

# Runtime Mode Switcher (`ticket` vs `sre`) & Webhook Basic Auth Exemption

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/` | Go: `1.27.5 linux/amd64`*

## 1. What Was Implemented
1. **Thread-Safe Mode Switcher (`mode.go`):**
   - `ModeTicket` (`"ticket"` — default DevOps mode): Jira tickets & manual investigation; **blocks** remediation execution.
   - `ModeSRE` (`"sre"` — vacation / on-call mode): enables HITL approval execution (still gated by `ValidateCommand` guardrails and `EXECUTE_MODE`).
   - `ModeController` protected by `sync.RWMutex` with `Get()` and `Set(mode)` (rejecting unknown values with `ErrInvalidMode`).
2. **UI Toggle & API (`main.go`, `k8s/configmap.yaml`):**
   - Added `AGENT_MODE` env var (default `"ticket"` in both Go and `k8s/configmap.yaml`).
   - Added CSRF-protected toggle button in the dashboard (`POST /mode`) and read endpoint (`GET /api/mode`).
   - `POST /recommendations/{id}/approve` returns `409 Conflict` whenever the agent is in `ticket` mode.
3. **Webhook Basic Auth Exemption (`security.go`):**
   - Exempted `/webhooks/github-actions` from `withOptionalBasicAuth` because it authenticates using HMAC-SHA256 (`X-Hub-Signature-256`).
4. **Unit Tests (`mode_test.go`):** Tests default mode, switching `ticket` ↔ `sre`, rejecting invalid modes, and Basic Auth exemption for `/webhooks/github-actions`.

## 2. Why We Need It
- Matches real DevOps workflows: investigate manually first using Jira tickets during normal workdays, and toggle on SRE remediation mode cleanly when on vacation or on call — with zero redeployment.
- Fixing the Basic Auth exemption prevents GitHub Actions webhooks from getting `401 Unauthorized` when `UI_USERNAME`/`UI_PASSWORD` are enabled.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `mode.go` | Created | `ModeTicket`, `ModeSRE`, `ErrInvalidMode`, `ModeController` (`sync.RWMutex`). |
| `mode_test.go` | Created | Unit tests for `ModeController` and Basic Auth webhook exemption. |
| `main.go` | Modified | Added `AGENT_MODE`, mode toggle UI, `POST /mode`, `GET /api/mode`, and `ticket`-mode gate on `/approve`. |
| `security.go` | Modified | Exempted `/webhooks/github-actions` from `withOptionalBasicAuth`. |
| `k8s/configmap.yaml` | Modified | Added `AGENT_MODE: "ticket"`. |

## 4. Exact Code Summary / Key Changes
- **`mode.go`:** `NewModeController(initial)` defaults to `"ticket"` unless `initial == "sre"`. `Set` validates strictly against `ticket`/`sre`.
- **`main.go`:** `POST /mode` requires CSRF token, calls `agentMode.Set`, logs `AGENT MODE SWITCHED -> <mode>`, redirects `303`. `POST /recommendations/{id}/approve` rejects with `409 Conflict` if `agentMode.Get() != ModeSRE`.
- **`security.go`:** `if r.URL.Path == "/healthz" || r.URL.Path == "/webhooks/github-actions"`.

## 5. How the New Code Works
- Starts in `ticket` mode by default (`AGENT_MODE=ticket`).
- Clicking **Switch to SRE (Vacation) Mode** flips `ModeController` to `sre` immediately across all goroutines.
- Clicking **Switch to Ticket (DevOps) Mode** pauses all remediation execution again immediately.

## 6. How It Connects to Existing Components
- `ModeController` gates `POST /recommendations/{id}/approve` right before `store.Decide` and `executor.Execute`.
- Uses the same CSRF protection (`verifyCSRFToken`) as Approve/Reject/Jira forms.
- `k8s/configmap.yaml` sets `AGENT_MODE: "ticket"` as the cluster default.

## 7. New Go Concepts Introduced
- **Read-Write Mutex (`sync.RWMutex`):** Allows many concurrent readers (`RLock`) while keeping writes (`Lock`) exclusive.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command / Action | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (17/17)** including `TestModeController` and `TestOptionalBasicAuth_ExemptsGitHubWebhook` (`0.022s`). |
| Build | `go build -buildvcs=false -o sre-agent .` | **Pass.** |
| Live default mode | `GET /api/mode` | **Pass:** `{"executor":"dry-run","mode":"ticket"}`. |
| Live approve gate | `POST /recommendations/rec-log-001/approve` in `ticket` mode | **Pass:** `HTTP 409`. |
| Live mode switch | `POST /mode` (`mode=sre`) | **Pass:** `HTTP 303`, logged `AGENT MODE SWITCHED -> sre`. |
| Live approve after switch | `POST /recommendations/rec-log-001/approve` in `sre` mode | **Pass:** `HTTP 303`, logged `[DRY-RUN]`. |

**Not tested:** Persisting the active mode in PostgreSQL across pod restarts (currently in-memory, initialized from `AGENT_MODE`).

## 9. Security Considerations
- **Safe default:** `AGENT_MODE` defaults to `"ticket"` (manual investigation only; execution blocked).
- **CSRF protected:** Switching modes via `POST /mode` requires a valid CSRF cookie and form token.
- **Audit logged:** Every mode switch is logged to stdout.
- **Reminder:** Make sure `GITHUB_WEBHOOK_SECRET` is set in production whenever exposing `/webhooks/github-actions`.

## 10. What Remains Unimplemented (Planned Only)
- Persisting `agentMode` in PostgreSQL so a pod restart preserves Vacation/SRE mode automatically.
- Mapping GitHub usernames (`actor`) to Slack user IDs (`<@U...>`) for direct DM/mentions.
- `docker build` verification and `docker-compose.yml` local stack.
- `README.md` documenting all environment variables and operating modes.

---

# `README.md` Quickstart & Local `docker-compose.yml` Stack

*Updated: 2026-12-27 | Project: `/home/kali/sre-agent/`*

## 1. What Was Implemented
1. **`README.md`:** Complete project overview, ASCII architecture diagram, local mock quickstart, Docker Compose quickstart, full environment-variable reference table, and GKE deployment instructions.
2. **`docker-compose.yml`:** Local development stack pairing `sre-agent` with `postgres:16-alpine` (auto-mounting `migrations/001_init.sql` into `/docker-entrypoint-initdb.d/`, healthcheck gating app startup).

## 2. Why We Need It
- Gives any developer or teammate one command (`docker compose up --build`) to run the full app + PostgreSQL schema locally.
- Documents every env var (`ES_*`, `LLM_*`, `JIRA_*`, `SLACK_*`, `GITHUB_WEBHOOK_SECRET`, `AGENT_MODE`, `EXECUTE_MODE`, `DATABASE_URL`) in one place.

## 3. Files Created or Modified
| File | Status | Purpose |
| :--- | :--- | :--- |
| `README.md` | Created | Architecture diagram, quickstart, env var table, GKE deploy guide. |
| `docker-compose.yml` | Created | Local `sre-agent` + `postgres:16-alpine` dev stack. |

## 4. Exact Code Summary / Key Changes
- **`docker-compose.yml`:** Runs `postgres:16-alpine` with `pg_isready` healthcheck and read-only mount of `migrations/001_init.sql`; starts `sre-agent` with `AGENT_MODE=ticket`, `EXECUTE_MODE=dry-run`, and `DATABASE_URL` pointing to `postgres:5432` once DB is healthy.
- **`README.md`:** Documents local Go run, Docker Compose, all 19 env vars, and `kubectl apply` order for `k8s/`.

## 5. How the New Code Works
Running `docker compose up --build` initializes PostgreSQL with `migrations/001_init.sql`, waits for `pg_isready` to pass, builds `Dockerfile`, and launches `sre-agent` connected to Postgres on `http://localhost:8090`.

## 6. How It Connects to Existing Components
- `docker-compose.yml` builds `Dockerfile`, mounts `migrations/001_init.sql`, and connects `PostgresStore` (`postgres_store.go`).
- `README.md` matches the exact flags, endpoints, and env vars in `main.go` and `k8s/`.

## 7. New Concepts Introduced
- **Docker Compose health-gated dependencies (`depends_on: condition: service_healthy`).**
- **PostgreSQL init scripts (`/docker-entrypoint-initdb.d/`).**

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Compose YAML syntax | `python3` `yaml.safe_load` on `docker-compose.yml` | **Pass (`OK docker-compose.yml`).** |
| Docker daemon check | `docker info` | **Unavailable** (`unix:///var/run/docker.sock: no such file or directory`). |

**Not tested:** `docker build` and `docker compose up --build` (Docker daemon is not running in this environment).

## 9. Security Considerations
- `docker-compose.yml` clearly marks `localdevpassword` as **local development only** — never reuse it in staging/production.
- Defaults remain `AGENT_MODE=ticket` and `EXECUTE_MODE=dry-run`.
- No real secrets, tokens, or API keys exist anywhere in the repo.

## 10. What Remains Unimplemented (Planned Only)
- Running `docker compose up --build` on a host with Docker running to verify live `PostgresStore` queries.
- Mapping GitHub usernames (`actor`) to Slack user IDs (`<@U...>`) for direct DM/mentions.
- Persisting `agentMode` in PostgreSQL across pod restarts.
- Google SSO / OIDC + RBAC replacing interim Basic Auth in production GKE.


---

# Report: Live k3d Deployment & PostgreSQL 16 Verification

## 1. What Was Implemented
- Built the `sre-agent:local` container image using the multi-stage [Dockerfile](Dockerfile) (`golang:1.27-alpine` → `gcr.io/distroless/static-debian12:nonroot`).
- Imported `sre-agent:local` into the existing local k3d cluster `axon-cluster` (`v1.35.5+k3s1`).
- Updated [k8s/networkpolicy.yaml](k8s/networkpolicy.yaml) to permit TCP port `5432` egress for PostgreSQL.
- Added a `DEFAULT` partition (`audit_events_default`) to [migrations/001_init.sql](migrations/001_init.sql) as a safety net so audit inserts never fail if a future daily partition has not yet been pre-created.
- Added [k8s/k3d/postgres.yaml](k8s/k3d/postgres.yaml) to deploy a local `postgres:16-alpine` instance, Service, and dev-only `Secret` inside the `sre-agent` namespace (leaving the GKE base manifests unchanged).
- Deployed and verified `postgres` and `sre-agent` running live inside `axon-cluster`.

## 2. Why We Need It
- Earlier sessions could not run `docker build` or verify live `PostgresStore` queries because Docker wasn't reachable.
- Deploying onto the existing local k3d cluster validates the real distroless image, `NetworkPolicy` egress/ingress rules, fail-fast `DATABASE_URL` startup, partitioned PostgreSQL schema, and HTTP API responses end to end.

## 3. Files Created or Modified
- **Modified:** `k8s/networkpolicy.yaml` (+4 lines: TCP `5432` egress).
- **Modified:** `migrations/001_init.sql` (+4 lines: `audit_events_default` partition).
- **Created:** `k8s/k3d/postgres.yaml` (dev-only `Secret`, `Service`, and `Deployment` for `postgres:16-alpine`).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- `k8s/networkpolicy.yaml`: added egress rule for `protocol: TCP`, `port: 5432`.
- `migrations/001_init.sql`: added `CREATE TABLE IF NOT EXISTS audit_events_default PARTITION OF audit_events DEFAULT;`.
- `k8s/k3d/postgres.yaml`: defines `postgres` Service (`5432/TCP`), `postgres:16-alpine` Deployment mounting ConfigMap `postgres-init` at `/docker-entrypoint-initdb.d`, `pg_isready` readiness probe, and dev-only `sre-agent-secrets` pointing `DATABASE_URL` at `postgres:5432/sre_agent`.

## 5. How the New Code Works
- `postgres-init` ConfigMap (created from `migrations/001_init.sql`) initializes `recommendations`, partitioned `audit_events`, `audit_events_2026_12_27`, and `audit_events_default` on container start.
- `sre-agent` connects via `DATABASE_URL` (`pgxpool`, `QueryExecModeSimpleProtocol`), fails fast and restarts cleanly if PostgreSQL is still initializing (3 restarts observed before PostgreSQL became ready), then executes the initial poll and inserts 3 recommendations + 3 `created_pending` audit events inside PostgreSQL transactions.

## 6. How It Connects to Existing Components
- Reuses `k8s/namespace.yaml`, `k8s/rbac.yaml`, `k8s/configmap.yaml`, `k8s/deployment.yaml`, `k8s/service.yaml`, and `k8s/networkpolicy.yaml` without altering GKE image placeholders.
- `sre-agent` runs with `AGENT_MODE=ticket`, `EXECUTE_MODE=dry-run`, non-root UID `65532`, `readOnlyRootFilesystem: true`, and dropped Linux capabilities.

## 7. New Concepts Introduced
- **`k3d image import`:** loading locally built Docker images directly into k3d's containerd runtime (`imagePullPolicy: Never`) without a remote registry.
- **PostgreSQL `DEFAULT` partition:** catches rows whose partition key doesn't match an explicit range partition, preventing hard insert failures.
- **Fail-fast Kubernetes probes/restarts:** `sre-agent` exits when `DATABASE_URL` isn't reachable yet instead of silently downgrading to in-memory storage; Kubernetes automatically retries until Postgres is ready.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Docker image build | `docker build -t sre-agent:local /home/kali/sre-agent` | **Pass** (multi-stage distroless build succeeded). |
| Import into k3d | `k3d image import sre-agent:local -c axon-cluster` | **Pass** (1 image imported into `axon-cluster`). |
| Rollout in k3d | `kubectl -n sre-agent rollout status deploy/postgres` & `deploy/sre-agent` | **Pass** (`postgres` 1/1 Running; `sre-agent` 1/1 Running after 3 restarts while waiting for Postgres). |
| `rbac.yaml` in k3d | `kubectl apply -f rbac.yaml` | **Partial (expected):** `ServiceAccount`, `ClusterRole`, `ClusterRoleBinding` created; `Role`/`RoleBinding` in `payments` skipped (`namespaces "payments" not found`). |
| Agent logs | `kubectl -n sre-agent logs deploy/sre-agent --tail=30` | **Pass:** `using postgres store`, `initial poll added 3 recommendation(s)`, `listening on http://localhost:8090`. |
| PostgreSQL schema & rows | `psql` `\dt` + `SELECT` on `recommendations` & `audit_events` | **Pass:** 4 relations present; 3 `pending` recommendations and 3 `created_pending` audit events inserted. |
| In-cluster HTTP smoke tests | `wget` from `sre-agent` namespace to `http://sre-agent:8090` | **Pass:** `/healthz` → `ok`; `/api/mode` → `{"executor":"dry-run","mode":"ticket"}`; `/api/recommendations` → 3 persisted JSON rows. |

**Not tested:**
- Live external integrations (Elasticsearch, Cloud LLM API, Jira Cloud, Slack webhook, GitHub Actions webhook) — running in mock/log mode.
- Host `kubectl` binary (`/home/kali/.local/bin/kubectl` is truncated at 26.4 MB vs 60.8 MB expected and segfaults); cluster commands used `docker exec k3d-axon-cluster-server-0 kubectl`.

## 9. Security Considerations
- `k8s/k3d/postgres.yaml` is strictly for **local k3d development** — never use its placeholder secret or `sslmode=disable` in staging/production.
- `NetworkPolicy` allows TCP `5432` egress; in production GKE, restrict this with a `podSelector`/`namespaceSelector` or Cloud SQL CIDR.
- Real API keys, webhook secrets, and tokens remain absent from the repo.

## 10. What Remains Unimplemented (Planned Only)
- Replacing `LiveKubectlExecutor` shell-out with Kubernetes `client-go` so the distroless image can perform live remediations without a `kubectl` binary.
- Persisting `agentMode` (`ticket` vs `sre`) in PostgreSQL across pod restarts.
- Mapping GitHub usernames (`actor`) to Slack user IDs (`<@U...>`) for direct DM/mentions.
- Wiring real EFK/LLM/Jira/Slack/GitHub credentials via GCP Secret Manager or External Secrets Operator.
- Replacing interim Basic Auth with Google SSO / OIDC + RBAC and enabling `Secure: true` on the `sre_csrf` cookie behind TLS.


---

# Report: Persisting `agentMode` in PostgreSQL

## 1. What Was Implemented
- Added the `agent_settings` table to [migrations/001_init.sql](migrations/001_init.sql).
- Added a `ModeStore` interface and optional persistence hooks (`AttachStore`, write-through `Set`) to [mode.go](mode.go).
- Implemented `GetMode` and transactional `SetMode` (with `audit_events` logging) on `*PostgresStore` in [postgres_store.go](postgres_store.go).
- Wired `ModeController` to `PostgresStore` on startup in [main.go](main.go) and differentiated `400 Bad Request` (`ErrInvalidMode`) from `500 Internal Server Error` (database write failure) on `POST /mode`.
- Added `TestModeController_Persistence` with a fake `ModeStore` in [mode_test.go](mode_test.go).
- Rebuilt `sre-agent:local`, imported it into `axon-cluster`, applied `agent_settings`, and verified restart persistence live.

## 2. Why We Need It
- Previously, switching between `ticket` (manual DevOps) and `sre` (vacation/on-call) mode was stored only in RAM, so a pod restart or redeploy silently reset the agent back to `AGENT_MODE`.
- Persisting it in PostgreSQL ensures the operator's chosen mode survives restarts and creates an audit trail for every switch.

## 3. Files Created or Modified
- **Modified:** `migrations/001_init.sql` (added `agent_settings` table).
- **Modified:** `mode.go` (added `ModeStore`, `AttachStore`, write-through persistence in `Set`).
- **Modified:** `postgres_store.go` (implemented `GetMode` and transactional `SetMode`).
- **Modified:** `main.go` (attached `ModeStore` at startup, logged restored mode, `500` on persistence errors in `POST /mode`).
- **Modified:** `mode_test.go` (added `fakeModeStore` and `TestModeController_Persistence`).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- `migrations/001_init.sql`: added `agent_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`.
- `mode.go`: `AttachStore(ctx, store)` loads saved mode from storage (falling back to `AGENT_MODE` if unset); `Set(mode)` persists to `store` **before** updating in-memory state so memory never lies if the DB write fails.
- `postgres_store.go`: `GetMode` queries `agent_settings` where `key = 'agent_mode'` (returning `""` on `pgx.ErrNoRows`); `SetMode` upserts `agent_settings` and inserts `('system', 'mode_switched', 'human', mode)` into `audit_events` inside one transaction.
- `main.go`: initializes `store` before logging final operating mode; if `store` implements `ModeStore`, calls `agentMode.AttachStore(ctx, ms)`.

## 5. How the New Code Works
1. On startup, `NewModeController(os.Getenv("AGENT_MODE"))` sets the initial fallback mode.
2. When `DATABASE_URL` is configured, `AttachStore` queries `agent_settings` for `'agent_mode'`.
3. If a valid saved mode (`ticket` or `sre`) exists, it overrides the env default and logs `restored agent operating mode from postgres: <mode>`.
4. On `POST /mode`, `Set` writes to PostgreSQL first (plus an `audit_events` row). If the write fails, it returns an error (`HTTP 500`) and leaves in-memory state unchanged.

## 6. How It Connects to Existing Components
- Uses the same `pgxpool` connection pool and `QueryExecModeSimpleProtocol` mode in `postgres_store.go`.
- Writes mode changes to the existing partitioned `audit_events` table.
- Keeps the in-memory `ApprovalStore` path unchanged when `DATABASE_URL` is empty.

## 7. New Go Concepts Introduced
- **Optional interface type assertion (`if ms, ok := store.(ModeStore); ok`):** lets `main.go` opt into mode persistence only when the backing store supports it, without forcing every `RecommendationStore` (like in-memory mocks) to implement DB settings methods.
- **Write-through consistency:** persist to PostgreSQL before mutating in-memory state under lock so failures cannot cause memory/database drift.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (18/18, `0.028s`)**, including `TestModeController_Persistence`. |
| Docker rebuild & k3d import | `docker build -t sre-agent:local` + `k3d image import sre-agent:local -c axon-cluster` | **Pass**. |
| Live host `kubectl` | `kubectl version --client` / `kubectl get nodes` | **Pass** (`v1.35.5`, `k3d-axon-cluster-server-0` Ready). |
| Live restart persistence test | Set `agent_mode='sre'` in Postgres, `kubectl rollout restart deploy/sre-agent`, checked logs & `/api/mode` | **Pass:** log showed `restored agent operating mode from postgres: sre` (overriding ConfigMap `AGENT_MODE=ticket`); `/api/mode` returned `{"executor":"dry-run","mode":"sre"}`; `initial poll added 0 recommendation(s)` confirmed dedup across restart. |

**Not tested:**
- Full `POST /mode` HTTP round-trip with CSRF cookie against the live k3d pod (persistence write path was exercised by `TestModeController_Persistence` with fake store; read-on-restart path was exercised against live PostgreSQL 16).

## 9. Security Considerations
- Mode switches are recorded in the append-only `audit_events` table with `event_type = 'mode_switched'` and `actor = 'human'`.
- Cluster was returned to safe default `ticket` mode after verification.
- No secrets or credentials were added to the repository.

## 10. What Remains Unimplemented (Planned Only)
- Replacing `LiveKubectlExecutor` shell-out with Kubernetes `client-go` so the distroless image can perform live remediations without a `kubectl` binary.
- Mapping GitHub usernames (`actor`) to Slack user IDs (`<@U...>`) for direct DM/mentions.
- Wiring real EFK/LLM/Jira/Slack/GitHub credentials via GCP Secret Manager or External Secrets Operator.
- Replacing interim Basic Auth with Google SSO / OIDC + RBAC and enabling `Secure: true` on the `sre_csrf` cookie behind TLS.


---

# Report: Replacing `LiveKubectlExecutor` with `client-go`

## 1. What Was Implemented
- Replaced `LiveKubectlExecutor` (`os/exec` shell-out to `kubectl`) with `ClientGoExecutor` using official Kubernetes **`client-go` (`v0.35.0`)** in [executor.go](executor.go).
- Updated `NewExecutorFromEnv` to return `(Executor, error)` so `EXECUTE_MODE=live` fails fast when no valid in-cluster config or `KUBECONFIG` is available (no silent fallback to dry-run).
- Updated [main.go](main.go) to check the error returned by `NewExecutorFromEnv`.
- Added [executor_test.go](executor_test.go) using `k8s.io/client-go/kubernetes/fake` to test all supported live actions, guardrail blocking, and rejection of unsupported actions.
- Rebuilt `sre-agent:local` (distroless, no `kubectl` binary), imported into `axon-cluster`, and restarted `deploy/sre-agent`.

## 2. Why We Need It
- The distroless runtime image (`gcr.io/distroless/static-debian12:nonroot`) contains no shell and no `kubectl` binary, so shelling out would fail in `EXECUTE_MODE=live`.
- `client-go` calls the Kubernetes API server directly over HTTPS using typed structs, removing the need for an external binary and shrinking the attack surface.

## 3. Files Created or Modified
- **Modified:** `go.mod`, `go.sum` (added `k8s.io/api`, `k8s.io/apimachinery`, `k8s.io/client-go` `v0.35.0`).
- **Modified:** `executor.go` (replaced `LiveKubectlExecutor` with `ClientGoExecutor`).
- **Modified:** `main.go` (handled error from `NewExecutorFromEnv`).
- **Created:** `executor_test.go` (`TestClientGoExecutor` using `kubernetes/fake`).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- `executor.go`:
  - `NewClientGoExecutorFromEnv()` tries `rest.InClusterConfig()`, falling back to `KUBECONFIG` via `clientcmd.BuildConfigFromFlags`.
  - `Execute(ctx, cmd)` runs `ValidateCommand(cmd)` **first**, extracts `(namespace, restArgs)`, and dispatches only explicit typed API calls:
    - `rollout restart deploy/<name>` (strategic merge patch setting `kubectl.kubernetes.io/restartedAt`)
    - `rollout status deploy/<name>` (reads replica counts)
    - `scale deploy/<name> --replicas=<N>` (bounded `0..50`)
    - `set resources deploy/<name> --limits=memory=<M>[,cpu=<C>]` (parses via `resource.ParseQuantity`)
    - `get pods|deployments|services` (read-only listing)
  - Unsupported verbs return an explicit error without ever shelling out.
- `main.go`: fails fast with `log.Fatalf("executor init error: %v", err)` if `NewExecutorFromEnv` errors.

## 5. How the New Code Works
1. Human approves a recommendation in `sre` mode.
2. `DryRunExecutor` (default) validates guardrails and returns `[DRY-RUN] ...`.
3. `ClientGoExecutor` (`EXECUTE_MODE=live`) validates guardrails, parses namespace + target, and executes the typed Kubernetes API request over HTTPS using the pod's `ServiceAccount` token (or `KUBECONFIG` locally).

## 6. How It Connects to Existing Components
- Preserves the `Executor` interface and `ValidateCommand` guardrails (`guardrails.go`).
- Reuses the existing RBAC rules in `k8s/rbac.yaml` (read-only `ClusterRole` + namespace-scoped `Role` on `payments`).
- Compatible with the minimal distroless `Dockerfile` with zero extra binaries.

## 7. New Go Concepts Introduced
- **`kubernetes.Interface` & `fake.NewSimpleClientset`:** depending on an interface lets unit tests swap in an in-memory fake Kubernetes API server without a real cluster.
- **Strategic Merge Patch (`types.StrategicMergePatchType`):** updates only the `kubectl.kubernetes.io/restartedAt` annotation without overwriting the entire `Deployment` spec.
- **`resource.ParseQuantity`:** safely parses Kubernetes memory/CPU strings like `1Gi` or `500m`.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (19/19, `0.097s`)**, including `TestClientGoExecutor` (`rollout restart`, `rollout status`, `set resources`, `scale`, `get pods`, blocked command, unsupported action). |
| Docker rebuild & k3d import | `docker build -t sre-agent:local` + `k3d image import sre-agent:local -c axon-cluster` | **Pass** (`66.4s` distroless build). |
| Live k3d rollout | `kubectl -n sre-agent rollout restart deploy/sre-agent` + `rollout status` | **Pass** (new pod rolled out; graceful shutdown logged on old pod). |
| In-cluster HTTP check | `wget` `/healthz` and `/api/mode` from `sre-agent` namespace | **Pass:** `ok`, `{"executor":"dry-run","mode":"ticket"}`. |

**Not tested:**
- Running `ClientGoExecutor` live with `EXECUTE_MODE=live` against a real cluster deployment (verified with `kubernetes/fake`; cluster intentionally remains in `EXECUTE_MODE=dry-run` and `AGENT_MODE=ticket`).

## 9. Security Considerations
- Eliminates `os/exec` entirely from `executor.go` — zero risk of spawning a subprocess or shell.
- `ValidateCommand(cmd)` remains mandatory before every API call.
- `scale` caps replicas to `0..50` to prevent accidental runaway scaling.
- `EXECUTE_MODE` defaults to `dry-run`; `live` fails fast if Kubernetes config is missing.
- No secrets or credentials were added to the repository.

## 10. What Remains Unimplemented (Planned Only)
- Testing `EXECUTE_MODE=live` against a dedicated sandbox deployment inside k3d/GKE.
- Mapping GitHub usernames (`actor`) to Slack user IDs (`<@U...>`) for direct DM/mentions.
- Wiring real EFK/LLM/Jira/Slack/GitHub credentials via GCP Secret Manager or External Secrets Operator.
- Replacing interim Basic Auth with Google SSO / OIDC + RBAC and enabling `Secure: true` on the `sre_csrf` cookie behind TLS.


---

# Report: GitHub-to-Slack User Mapping (`SLACK_USER_MAP`) & Formatting Fix

## 1. What Was Implemented
- Added `parseSlackUserMap` and `formatSlackActorMention` in [slack.go](slack.go) to translate GitHub usernames (`actor`) into real Slack mentions (`<@U...>`) using the `SLACK_USER_MAP` environment variable.
- Added `UserMap map[string]string` to both `LogNotifier` and `SlackWebhookNotifier`.
- Cleaned up the extra leading space in `LogNotifier.NotifyTicketCreated` when `JIRA_OWNER_SLACK_MENTION` is empty.
- Wired `SLACK_USER_MAP` into startup initialization in [main.go](main.go).
- Added `TestParseSlackUserMapAndMention` in [integrations_test.go](integrations_test.go).

## 2. Why We Need It
- Previously, GitHub Actions failure alerts printed plain `@actor` text in Slack, which does not notify the developer.
- Mapping GitHub usernames to Slack user IDs (`github_user=U012AB3CD`) enables real Slack pings while safely falling back to `@actor` (or `<!here>`) when unmapped.

## 3. Files Created or Modified
- **Modified:** `slack.go` (added parser, mention formatter, `UserMap` field, trimmed `LogNotifier` prefix).
- **Modified:** `main.go` (reads `SLACK_USER_MAP` and passes it to the active notifier, logging mapping count).
- **Modified:** `integrations_test.go` (added `TestParseSlackUserMapAndMention`).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- `parseSlackUserMap`: splits comma-separated `user=id` pairs, lowercases keys, strips whitespace and optional `<@`/`>` wrappers, and skips malformed entries.
- `formatSlackActorMention`: returns `<@ID>` on match, `@actor` when unmapped, and `<!here>` if `actor` is empty.
- `LogNotifier.NotifyTicketCreated`: omits leading space when `ownerMention` is blank.

## 5. How the New Code Works
- At startup, `main.go` parses `SLACK_USER_MAP` once and attaches it to `LogNotifier` or `SlackWebhookNotifier`.
- When `/webhooks/github-actions` handles a failed CI event, `NotifyPipelineFailure` formats the actor mention before building the Slack message.

## 6. How It Connects to Existing Components
- Works identically with both `LogNotifier` (local/mock) and `SlackWebhookNotifier` (live Slack webhook).
- Preserves existing JSON schema matching `.github/workflows/ci.yml` (`repo`, `workflow`, `actor`, `status`, `run_url`, `logs`).

## 7. New Go Concepts Introduced
- **Nil-safe map reads:** reading from a `nil` map in Go safely returns the zero value (`"", false`), so `UserMap` never panics even if omitted in tests or callers.
- **Case-insensitive normalization:** lowercasing keys during parse and lookup avoids mismatches between GitHub login casing and env config.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues). |
| Unit tests | `go test -v ./...` | **Pass (20/20, `0.039s`)**, including `TestParseSlackUserMapAndMention` and `TestSlackWebhookNotifier`. |

**Previous live k3d E2E check (recorded for completeness):**
- Prior to adding `SLACK_USER_MAP`, all 10 live HTTP checks passed against `axon-cluster` (`/healthz`, `/`, CSRF `403`, `ticket` mode `409`, `/jira` `303`, HMAC webhook `202`, `POST /mode` `sre` `303`, `/approve` dry-run `303`, `/reject` `303`, `POST /mode` `ticket` `303`), with 9 rows persisted in `audit_events`.

**Not tested:**
- Live delivery to the user's real Slack Incoming Webhook URL (deliberately skipped per user instruction).

## 9. Security Considerations
- No real Slack webhook URLs, user tokens, or GitHub secrets were committed or sent.
- Malformed `SLACK_USER_MAP` entries are ignored safely without crashing startup.

## 10. What Remains Unimplemented (Planned Only)
- Wiring the user's real `SLACK_WEBHOOK_URL`, `JIRA_OWNER_SLACK_MENTION`, and `SLACK_USER_MAP` into Kubernetes Secrets when ready.
- Configuring GitHub repo secrets (`SRE_AGENT_WEBHOOK_URL`, `GITHUB_WEBHOOK_SECRET`).
- Replacing interim Basic Auth with Google SSO / OIDC + RBAC and enabling `Secure: true` on the `sre_csrf` cookie behind TLS.


---

# Report: Reorganizing Go Source into `cmd/` and `internal/` Packages

## 1. What Was Implemented
- Reorganized all 23 flat root-level `.go` files into an idiomatic Go package layout using `cmd/sre-agent/` and `internal/`.
- Exported only the symbols required across package boundaries and kept internal helpers unexported.
- Removed the unused `buildRecommendations` helper from the old `approvals.go` (superseded by `internal/poller.Poller`).
- Updated [Dockerfile](Dockerfile) to copy `cmd/` and `internal/` and build `./cmd/sre-agent`.
- Updated [README.md](README.md) with the new project layout, `go build ./cmd/sre-agent`, `client-go` description, and `SLACK_USER_MAP`.

## 2. Why We Need It
- Having 23 `.go` files in a single `package main` root directory makes navigation, testing, and ownership harder as the project grows.
- Grouping code into focused `internal/` packages enforces clear boundaries, eliminates accidental coupling, and prevents external modules from importing internal implementation details.

## 3. Files Created or Modified
- **Created:**
  - `cmd/sre-agent/main.go`
  - `internal/domain/{types.go, mode.go, mode_test.go}`
  - `internal/logs/{reader.go, elasticsearch.go, elasticsearch_test.go}`
  - `internal/llm/{client.go, http.go, http_test.go}`
  - `internal/k8s/{guardrails.go, guardrails_test.go, executor.go, executor_test.go}`
  - `internal/store/{store.go, memory.go, postgres.go, store_test.go}`
  - `internal/poller/{poller.go, poller_test.go}`
  - `internal/notify/{jira.go, slack.go, notify_test.go}`
  - `internal/security/{security.go, security_test.go}`
- **Deleted:** all 23 old root-level `.go` files.
- **Modified:** `Dockerfile`, `README.md`, `LEARNING_REPORT.md`.

## 4. Exact Code Changes
- Split shared types (`LogEntry`, `RecommendationDraft`, `Recommendation`, `JiraTicket`, `PipelineEvent`) into `internal/domain/types.go`.
- Renamed `ApprovalStore` → `MemoryStore` inside `internal/store/memory.go` and `NewStoreFromEnv` → `NewFromEnv` inside `internal/store/store.go`.
- Exported `ParseSlackUserMap` in `internal/notify` and security helpers (`CSRFCookieName`, `EnsureCSRFCookie`, `VerifyCSRFToken`, `VerifyGitHubSignature`, `WithSecurityHeaders`, `WithOptionalBasicAuth`) in `internal/security`.
- Updated `Dockerfile`: `COPY cmd/ ./cmd/`, `COPY internal/ ./internal/`, and `go build ... -o /sre-agent ./cmd/sre-agent`.

## 5. How the New Code Works
- Strict acyclic dependency graph (zero circular imports):
  - `domain` → stdlib only
  - `logs`, `llm`, `notify`, `store` → `domain`
  - `k8s` → stdlib + `client-go`
  - `poller` → `domain`, `logs`, `llm`, `k8s`, `store`
  - `security` → stdlib
  - `cmd/sre-agent` → wires all `internal/*` packages together.

## 6. How It Connects to Existing Components
- `.github/workflows/ci.yml` already runs `go vet ./...` and `go test -v ./...`, which automatically discover every package under `cmd/` and `internal/`.
- Runtime behavior, routes, environment variables, PostgreSQL schema, and Kubernetes manifests remain unchanged.

## 7. New Go Concepts Introduced
- **`internal/` directory convention:** Go compiler enforces that packages inside `internal/` can only be imported by code inside the same parent tree (`sre-agent`).
- **`cmd/<binary>/main.go` layout:** standard Go convention separating executable wiring from reusable/testable packages.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (0 issues across all packages). |
| Unit tests | `go test -v ./...` | **Pass (20/20 across 8 test packages).** |
| Binary build | `go build -buildvcs=false -o /tmp/sre-agent-check ./cmd/sre-agent` | **Pass** (removed temp binary after check). |

**Not tested:**
- Docker image rebuild with the updated `Dockerfile` and redeploy to `axon-cluster` (Docker build wasn't re-run after this pure package move).

## 9. Security Considerations
- `internal/` prevents external consumers from bypassing package boundaries.
- Guardrails, CSRF protection, HMAC-SHA256 verification, Basic Auth exemptions, and distroless runtime remain intact.
- No secrets or credentials were added.

## 10. What Remains Unimplemented (Planned Only)
- Rebuilding `sre-agent:local` from the updated `Dockerfile` when ready to redeploy to `axon-cluster`.
- Wiring real `SLACK_WEBHOOK_URL`, `JIRA_OWNER_SLACK_MENTION`, and `SLACK_USER_MAP` in Kubernetes Secrets and GitHub Actions secrets.
- Replacing interim Basic Auth with Google SSO / OIDC + RBAC and enabling `Secure: true` on the `sre_csrf` cookie behind TLS.


---

# Report: Staging DevSecOps CI/CD Pipeline & Kyverno Policy

## 1. What Was Implemented
- Created [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) — a change-aware GKE staging CI/CD workflow with strict blocking DevSecOps gates and Slack Block Kit notifications.
- Created [policies/kyverno-sre-agent.yaml](policies/kyverno-sre-agent.yaml) — a Kyverno `ClusterPolicy` enforcing non-root execution, read-only root filesystem, dropped Linux capabilities, no privilege escalation, and CPU/memory limits on `sre-agent`.

## 2. Why We Need It
- Automates testing, secret scanning, SAST, IaC/policy verification, container scanning, SBOM generation, image signing, and staging rollout on `push` to `staging` (or `workflow_dispatch`).
- Uses path-based change detection so only relevant jobs run for each commit.
- Blocks deployment on any failed security gate instead of silently shipping vulnerable images.

## 3. Files Created or Modified
- **Created:** `.github/workflows/staging-deploy.yml`
- **Created:** `policies/kyverno-sre-agent.yaml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Staging environment values matching the existing GKE staging setup: `PROJECT_ID=units-webapp`, `REGION=us-central1`, `CLUSTER_ZONE=us-central1-a`, `REPOSITORY=platform-repo`, `CLUSTER_NAME=platform-cluster`, `CLUSTER_NAMESPACE=sre-agent`, `IMAGE_NAME=sre-agent`, `CONTAINER_NAME=sre-agent`, `DEPLOYMENT_NAME=sre-agent`, tagged by `short_sha`.
- Jobs:
  1. `changes` — extracts `short_sha`/`commit_message` and sets `go_changed`, `iac_changed`, `deploy_needed`, `migrations_changed`.
  2. `ci-go` — `go vet`, `go test -race`, `golangci-lint`, `govulncheck`.
  3. `security-code` — `Gitleaks`, `TruffleHog (--only-verified --fail)`, `gosec`, `Semgrep`, `CodeQL`.
  4. `security-iac` — `Hadolint`, `Trivy config`, `Kyverno CLI`.
  5. `build-deploy` — Docker build, `Trivy image` (HIGH/CRITICAL, `exit-code: 1`), `Syft` SBOM (`spdx-json`), GCP auth (`GCP_SA_KEY`), Artifact Registry push, keyless `Cosign` sign, GKE rollout & verification.
  6. `migrations-notice` — Slack Block Kit reminder when `migrations/` changes.
- OWASP ZAP intentionally omitted per user request (to be added once a staging URL is available).

## 5. How the New Code Works
- `build-deploy` uses `if: !failure() && !cancelled() && needs.changes.outputs.deploy_needed == 'true'` so skipped upstream jobs do not block deploys, while any failed CI or security gate immediately blocks deployment.
- Slack notifications use Block Kit `attachments` with colored accent bars (`#16a34a` success, `#dc2626` failure, `#f59e0b` migration reminder) and action buttons (`View Run`, `View Commit`), built safely via `jq` (avoiding JSON injection from commit messages or logs).

## 6. How It Connects to Existing Components
- Reuses `GCP_SA_KEY` and `SLACK_WEBHOOK_URL` secret names.
- Validates `Dockerfile` and `k8s/` manifests directly against `policies/kyverno-sre-agent.yaml`.
- Keeps `.github/workflows/ci.yml` untouched for `main` PR/push checks.

## 7. New Concepts Introduced
- **Change-aware fan-out with `!failure() && !cancelled()`:** safe GitHub Actions gating when upstream jobs may be conditionally skipped.
- **Keyless Cosign signing (`id-token: write`):** signs container image digests using GitHub OIDC instead of storing long-lived signing keys.
- **SBOM generation (`Syft`):** produces an SPDX JSON bill of materials for every built image.
- **JSON-safe Slack payloads with `jq`:** prevents broken JSON or injection when commit messages contain quotes/newlines.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow & policy YAML syntax | `python3` `yaml.safe_load` | **Pass** (`staging-deploy.yml`, `kyverno-sre-agent.yaml`). |
| Local Kyverno rule check | Python field check against `k8s/deployment.yaml` | **Pass** (`runAsNonRoot`, `allowPrivilegeEscalation: false`, `readOnlyRootFilesystem: true`, `drop: [ALL]`, CPU/memory limits). |

**Not tested:**
- Full GitHub Actions execution (requires pushing to the `staging` branch with `GCP_SA_KEY` and `SLACK_WEBHOOK_URL` secrets configured in the repo).
- Live Slack Block Kit webhook delivery (skipped per prior user instruction).

## 9. Security Considerations
- Strict blocking on `Gitleaks`, `TruffleHog (--only-verified)`, `gosec`, `Semgrep`, `CodeQL`, `Hadolint`, `Trivy`, `Kyverno`, and `govulncheck`.
- No hardcoded secrets or credentials anywhere in the workflow; uses `jq` for safe JSON escaping.
- Recommend rotating any secrets that were ever present in commented lines of other workflows.

## 10. What Remains Unimplemented (Planned Only)
- Configuring `GCP_SA_KEY` and `SLACK_WEBHOOK_URL` in `unitstech/SRE-Agent` repository secrets and testing a push to the `staging` branch.
- Adding optional OWASP ZAP baseline DAST scan once staging Ingress/URL is live.
- Optionally migrating from `GCP_SA_KEY` JSON to GitHub Workload Identity Federation (WIF).


---

# Report: Fix `trivy-action` Tag & Clarify Dockerfile/K8s/Policy Job

## 1. What Was Implemented
- Updated both references of `aquasecurity/trivy-action@0.28.0` to `aquasecurity/trivy-action@v0.36.0` in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).
- Renamed the `security-iac` job display name from `IaC Scan` to `Dockerfile, K8s & Policy Scan (Hadolint, Trivy, Kyverno)` (and updated its Slack failure header) to accurately reflect that it scans `Dockerfile`, `k8s/` manifests, and `policies/kyverno-sre-agent.yaml` (no Terraform required).

## 2. Why We Need It
- GitHub Actions run #1 failed during job setup with: `Error: Unable to resolve action aquasecurity/trivy-action@0.28.0, unable to find version 0.28.0`.
- Following Aqua Security's March 2026 tag migration, `aquasecurity/trivy-action` releases use a `v` prefix (e.g., `v0.36.0`).

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Replaced `aquasecurity/trivy-action@0.28.0` with `aquasecurity/trivy-action@v0.36.0` (both `security-iac` and `build-deploy`).
- Renamed job display label and Slack alert text from `IaC` to `Dockerfile, K8s & Policy`.

## 5. How the New Code Works
- GitHub Actions now resolves the official `v0.36.0` release tag for Trivy config and container image scans.

## 6. How It Connects to Existing Components
- Scans existing `Dockerfile`, `k8s/`, and `policies/kyverno-sre-agent.yaml`.

## 7. New Concepts Introduced
- **Action tag migration (`0.28.0` → `v0.36.0`):** third-party GitHub Action releases can change tag conventions after security incidents; pinning to current verified tags (or full commit SHAs) keeps pipelines secure and resolvable.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (re-verified below before push). |

**Not tested:**
- Re-running GitHub Actions after push (will execute automatically when triggered on `staging`).

## 9. Security Considerations
- Upgrades Trivy action past the unpatched pre-March-2026 tags.

## 10. What Remains Unimplemented (Planned Only)
- Optional: pin all third-party GitHub Actions to full 40-char commit SHAs for maximum supply-chain hardening.


---

# Report: Fix Duplicate `--fail` Flag in TruffleHog Action

## 1. What Was Implemented
- Removed the duplicate `--fail` flag from `extra_args` in the `TruffleHog verified secret scan` step of [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).

## 2. Why We Need It
- GitHub Actions run #1 failed with `trufflehog: error: flag 'fail' cannot be repeated` because `trufflesecurity/trufflehog@main` already passes `--fail` by default.

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml` (`extra_args: --only-verified`)
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Changed `extra_args: --only-verified --fail` to `extra_args: --only-verified`.

## 5. How the New Code Works
- TruffleHog now runs with `--only-verified` and still fails the job on any verified secret via the action's built-in `--fail` flag.

## 6. How It Connects to Existing Components
- Completes the `Secrets & SAST` blocking gate alongside Gitleaks, gosec, Semgrep, and CodeQL.

## 7. New Concepts Introduced
- Avoiding duplicate CLI flags when GitHub Action wrappers inject default options.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Re-running the GitHub Actions workflow on `staging` after pushing this fix.

## 9. Security Considerations
- TruffleHog remains strictly blocking on verified secrets.

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow to verify all gates pass end to end.


---

# Report: Fix Trivy Config Findings in GKE Scan & Explicit Dockerfile `USER`

## 1. What Was Implemented
- Added explicit `USER 65532:65532` to [Dockerfile](Dockerfile) (satisfies Trivy `DS-0002` explicitly in addition to `distroless:nonroot`).
- Added `skip-dirs: k8s/k3d` to the `Trivy K8s manifest scan` step in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) so the local dev-only `k8s/k3d/postgres.yaml` does not block GKE staging deploys.

## 2. Why We Need It
- Running `trivy config --severity HIGH,CRITICAL k8s/` locally revealed:
  - All 7 GKE manifests (`namespace.yaml`, `rbac.yaml`, `configmap.yaml`, `secret.example.yaml`, `deployment.yaml`, `service.yaml`, `networkpolicy.yaml`) passed with **0** findings.
  - Only `k8s/k3d/postgres.yaml` (local k3d dev PostgreSQL) triggered 3 HIGH findings (`KSV-0014`, `KSV-0118`).
- Running `trivy config --severity HIGH,CRITICAL Dockerfile` flagged `DS-0002` because `USER` was inherited implicitly from `distroless:nonroot` instead of declared explicitly.

## 3. Files Created or Modified
- **Modified:** `Dockerfile` (+1 line: `USER 65532:65532`).
- **Modified:** `.github/workflows/staging-deploy.yml` (`skip-dirs: k8s/k3d` on Trivy K8s scan).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- `Dockerfile`: added `USER 65532:65532`.
- `.github/workflows/staging-deploy.yml`: added `skip-dirs: k8s/k3d` and renamed step to `Trivy K8s manifest scan (blocking)`.

## 5. How the New Code Works
- Trivy now scans all production GKE manifests (`k8s/*.yaml`) strictly at `HIGH,CRITICAL` while excluding local-only `k8s/k3d/`.
- Container scanners explicitly verify non-root UID/GID `65532:65532` in the `Dockerfile`.

## 6. How It Connects to Existing Components
- Matches `runAsUser: 65532` and `runAsGroup: 65532` already configured in `k8s/deployment.yaml`.

## 7. New Concepts Introduced
- **Explicit defense-in-depth in Dockerfiles (`USER 65532:65532`):** even when a base image defaults to non-root, declaring `USER` makes static analysis happy and prevents regressions if the base image changes.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Trivy K8s scan (excluding `k8s/k3d`) | `trivy config --severity HIGH,CRITICAL --skip-dirs k8s/k3d k8s/` | **Pass** (re-verified below before push). |
| Trivy Dockerfile scan | `trivy config --severity HIGH,CRITICAL Dockerfile` | **Pass** (re-verified below before push). |

**Not tested:**
- Hadolint and Kyverno CLI locally (not installed in this environment; verified by GitHub Actions on push).

## 9. Security Considerations
- Production GKE manifests remain strictly scanned and blocking on `HIGH,CRITICAL`.
- `k8s/k3d/postgres.yaml` is strictly for local k3d development and is never applied to GKE staging.

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow on GitHub Actions to confirm all gates pass and deploy to staging GKE.


---

# Report: Upgrade `golangci-lint-action` to `v10` for Go 1.27

## 1. What Was Implemented
- Upgraded `golangci/golangci-lint-action@v6` to `golangci/golangci-lint-action@v10` in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).

## 2. Why We Need It
- `golangci-lint-action@v6` installed `golangci-lint v1.64.8` (built with Go 1.24), which failed with: `the Go language version (go1.24) used to build golangci-lint is lower than the targeted Go version (1.27)`.

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Replaced `uses: golangci/golangci-lint-action@v6` with `uses: golangci/golangci-lint-action@v10`.

## 5. How the New Code Works
- `v10` fetches a `golangci-lint` v2.x binary built with a Go toolchain compatible with `go 1.27`.

## 6. How It Connects to Existing Components
- Runs inside the `ci-go` job right after `go vet ./...` and `go test -race -v ./...`.

## 7. New Concepts Introduced
- Matching linter build toolchain version with the project's `go.mod` version.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Local race tests | `go test -race ./...` | **Pass (8/8 packages).** |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Re-running `ci-go` on GitHub Actions after pushing this fix.

## 9. Security Considerations
- Keeps lint and static analysis strictly blocking in CI.

## 10. What Remains Unimplemented (Planned Only)
- Inspecting and fixing the remaining failure inside the `Secrets & SAST` job once its log lines are shared.


---

# Report: Fix `golangci-lint` (`errcheck`/`staticcheck`) and `gosec` Findings

## 1. What Was Implemented
- Resolved all 8 `golangci-lint` findings (`errcheck` and `staticcheck`) across `cmd/sre-agent/main.go`, `internal/llm/http.go`, `internal/logs/elasticsearch.go`, `internal/notify/jira.go`, `internal/notify/slack.go`, `internal/store/postgres.go`, and `internal/k8s/executor_test.go`.
- Resolved `gosec` `G124` (MEDIUM) by setting `Secure: true` on the `sre_csrf` cookie in `internal/security/security.go`.
- Configured `gosec` in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) with `args: -exclude=G706 ./...` to avoid noisy LOW taint false positives on constant/integer `log.Printf` calls (while keeping all HIGH/MEDIUM rules strictly blocking).

## 2. Why We Need It
- `golangci-lint v2.16.0` flagged unchecked return values from `fmt.Fprintln`, `resp.Body.Close`, and `tx.Rollback`, plus the deprecated `fake.NewSimpleClientset` in unit tests.
- `gosec` flagged the CSRF cookie missing `Secure: true` (real hardening improvement) and 12 LOW-severity `G706` warnings on `log.Printf`.

## 3. Files Created or Modified
- **Modified:** `cmd/sre-agent/main.go` (`_, _ = fmt.Fprintln(w, "ok")`)
- **Modified:** `internal/llm/http.go`, `internal/logs/elasticsearch.go`, `internal/notify/jira.go`, `internal/notify/slack.go` (`defer func() { _ = resp.Body.Close() }()`)
- **Modified:** `internal/store/postgres.go` (`defer func() { _ = tx.Rollback(ctx) }()` — 4 occurrences)
- **Modified:** `internal/k8s/executor_test.go` (`//nolint:staticcheck` on `fake.NewSimpleClientset`)
- **Modified:** `internal/security/security.go` (`Secure: true` on `sre_csrf` cookie)
- **Modified:** `.github/workflows/staging-deploy.yml` (`gosec` `args: -exclude=G706 ./...`)
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Wrapped deferred `Close()` / `Rollback()` calls in closures explicitly discarding the error value.
- Added `Secure: true` to `sre_csrf` cookie in `EnsureCSRFCookie`.
- Added `-exclude=G706` to `gosec` action arguments (leaving all other rules blocking).

## 5. How the New Code Works
- Runtime behavior is unchanged except the `sre_csrf` cookie now carries the `Secure` attribute (sent over HTTPS and `http://localhost` secure contexts in modern browsers).

## 6. How It Connects to Existing Components
- Completes the `Go Test, Lint & Vulncheck` and `gosec` checks in `staging-deploy.yml`.

## 7. New Go Concepts Introduced
- **Explicit error discard in `defer`:** `defer func() { _ = f.Close() }()` satisfies `errcheck` cleanly without hiding non-cleanup errors.
- **Scoped `//nolint:<linter>`:** suppresses a single justified deprecation warning (`SA1019`) with a comment explaining why.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** |
| Unit tests | `go test ./...` | **Pass (8/8 test packages)** |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass (`OK staging-deploy.yml`)** |

**Not tested:**
- Re-running `golangci-lint`, `gosec`, `Semgrep`, and `CodeQL` on GitHub Actions (will run on push/dispatch to `staging`).

## 9. Security Considerations
- Enabling `Secure: true` on `sre_csrf` hardens cookie transport against downgrade/interception over plain HTTP.
- All `HIGH` and `MEDIUM` `gosec` rules remain strictly blocking.

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow on GitHub Actions to verify `Go Test, Lint & Vulncheck`, `Secrets & SAST`, and `Build, Scan, Sign & Deploy`.


---

# Report: Upgrade `golang.org/x/net` to `v0.64.0` (`govulncheck` CVEs)

## 1. What Was Implemented
- Upgraded `golang.org/x/net` from `v0.47.0` to `v0.64.0` (plus transitive bumps `x/sync`, `x/sys`, `x/term`, `x/text`) via `go get golang.org/x/net@v0.64.0 && go mod tidy`.

## 2. Why We Need It
- `govulncheck` detected **9 reachable vulnerabilities** (`GO-2026-7052`, `GO-2026-7051`, `GO-2026-6617`, `GO-2026-6612`, `GO-2026-6611`, `GO-2026-6610`, `GO-2026-6603`, `GO-2026-5026`, `GO-2026-4918`) — all inside `golang.org/x/net@v0.47.0` and all fixed by `v0.64.0`.

## 3. Files Created or Modified
- **Modified:** `go.mod`, `go.sum`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- `golang.org/x/net`: `v0.47.0` → `v0.64.0`
- `golang.org/x/sync`: `v0.22.0` → `v0.25.0`
- `golang.org/x/sys`: `v0.38.0` → `v0.50.0`
- `golang.org/x/term`: `v0.37.0` → `v0.48.0`
- `golang.org/x/text`: `v0.41.0` → `v0.44.0`

## 5. How the New Code Works
- Go's module graph now compiles HTTP/2 and IDNA logic from patched `golang.org/x/net@v0.64.0`.

## 6. How It Connects to Existing Components
- Protects outbound HTTP/2 requests in `internal/notify` (`jira.go`, `slack.go`), `internal/k8s` (`executor.go`), `internal/logs`, and `internal/llm`.

## 7. New Concepts Introduced
- **Reachable CVE patching (`govulncheck`):** unlike naive scanners, `govulncheck` traces actual call graphs (`CreateTicket → http.Client.Do → http2`) so you know which upgrades actually matter.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Static analysis | `go vet ./...` | **Pass** (verified before push). |
| Unit tests | `go test ./...` | **Pass (8/8 packages)** (verified before push). |

**Not tested:**
- Re-running `govulncheck ./...` on GitHub Actions (will run automatically on push/dispatch to `staging`).

## 9. Security Considerations
- Eliminates all 9 reachable `golang.org/x/net` vulnerabilities reported by `govulncheck`.

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow on GitHub Actions to confirm `govulncheck` and the remaining gates turn green.


---

# Report: Add `.semgrepignore` for Local k3d & Kyverno Policy Files

## 1. What Was Implemented
- Created [.semgrepignore](.semgrepignore) excluding `k8s/k3d/` (local dev-only PostgreSQL) and `policies/` (Kyverno validation patterns misread by Semgrep as Pod specs).
- Removed the deprecated `generateSarif: "1"` input from the `Semgrep SAST` step in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).

## 2. Why We Need It
- Semgrep passed **0 findings across all 16 Go files, all 7 GKE manifests, and `Dockerfile`**.
- The only 3 blocking findings were false-scope hits on `k8s/k3d/postgres.yaml` (dev-only) and `policies/kyverno-sre-agent.yaml` (a Kyverno `ClusterPolicy` template, not a workload).

## 3. Files Created or Modified
- **Created:** `.semgrepignore`
- **Modified:** `.github/workflows/staging-deploy.yml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- `.semgrepignore`: ignores `k8s/k3d/` and `policies/`.
- `.github/workflows/staging-deploy.yml`: removed `generateSarif: "1"`.

## 5. How the New Code Works
- Semgrep continues scanning 100% of Go code (`p/golang`, `p/security-audit`), all GKE manifests (`p/kubernetes`), and `Dockerfile`, blocking on any real finding.

## 6. How It Connects to Existing Components
- Mirrors `skip-dirs: k8s/k3d` already set on the Trivy K8s manifest scan.

## 7. New Concepts Introduced
- **`.semgrepignore`:** scopes SAST rules cleanly away from non-workload YAML templates and dev-only fixtures.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Re-running `Semgrep` on GitHub Actions (will run on push/dispatch to `staging`).

## 9. Security Considerations
- All production Go code, GKE manifests, and `Dockerfile` remain strictly scanned and blocking.

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow on GitHub Actions to verify `govulncheck`, `Semgrep`, `CodeQL`, and `build-deploy`.


---

# Report: Add `actions: read` Permission for CodeQL Analysis

## 1. What Was Implemented
- Added `actions: read` to the `permissions` block of the `security-code` job in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).

## 2. Why We Need It
- CodeQL completed scanning cleanly, then failed with: `Error: Resource not accessible by integration - https://docs.github.com/rest/actions/workflow-runs#get-a-workflow-run`.
- `github/codeql-action/analyze@v3` requires `actions: read` to access workflow run metadata.

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml` (+1 line: `actions: read`).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- Added `actions: read` under `jobs.security-code.permissions`.

## 5. How the New Code Works
- Grants `security-code`'s `GITHUB_TOKEN` least-privilege read access to workflow runs, allowing `codeql-action/analyze@v3` to complete without error.

## 6. How It Connects to Existing Components
- Completes the final step of `security-code` alongside Gitleaks, TruffleHog, gosec, and Semgrep.

## 7. New Concepts Introduced
- **Least-privilege `GITHUB_TOKEN` permissions:** explicitly adding `actions: read` instead of granting broad write permissions.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Re-running `CodeQL` on GitHub Actions after pushing this fix.

## 9. Security Considerations
- Uses minimal read-only `actions: read` scope; no elevated privileges added.

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow on GitHub Actions to verify `CodeQL` and `build-deploy`.


---

# Report: Set `upload: false` for CodeQL on Private Repo Without GHAS

## 1. What Was Implemented
- Set `upload: false` and `output: codeql-results` on `github/codeql-action/analyze@v3` in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).
- Added an `actions/upload-artifact@v4` step to save `codeql-results/` as a downloadable workflow artifact (`codeql-sarif`).

## 2. Why We Need It
- CodeQL evaluated all 36 Go security queries cleanly, then failed on upload because GitHub Code Scanning (GHAS) is not enabled on the private repo `unitstech/SRE-Agent`.

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Added `with: { upload: false, output: codeql-results }` to `Perform CodeQL Analysis`.
- Added `Upload CodeQL SARIF artifact` (`actions/upload-artifact@v4`).

## 5. How the New Code Works
- CodeQL still runs all 36 Go security queries locally on the runner and outputs the SARIF report into `codeql-results/`, which is attached to the workflow run instead of hitting the disabled Code Scanning API.

## 6. How It Connects to Existing Components
- Completes the `security-code` job without requiring paid GitHub Advanced Security (GHAS).

## 7. New Concepts Introduced
- **Local SARIF artifact upload:** keeps full CodeQL analysis results available even on private repos without GHAS.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Re-running the `staging` workflow on GitHub Actions after pushing this fix.

## 9. Security Considerations
- CodeQL still analyzes all Go security queries; SARIF output is saved inside the private repository's workflow artifacts.

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow on GitHub Actions to verify `security-code` turns green and `build-deploy` runs end to end.


---

# Report: Declarative K8s Manifest Apply on First Deploy & `k8s/` Changes

## 1. What Was Implemented
- Added `k8s_changed` detection to the `changes` job in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) (watches top-level `k8s/*.yaml`, explicitly excluding `k8s/k3d/` and `k8s/secret.example.yaml`).
- Added an `Apply K8s manifests (on first deploy or k8s/ changes)` step inside `build-deploy` right before `kubectl set image`.
- Updated `go_changed` to also match `Dockerfile` changes so image rebuilds trigger cleanly when `Dockerfile` changes.

## 2. Why We Need It
- The first staging deploy passed every CI/DevSecOps gate, built, scanned with Trivy, generated a Syft SBOM, pushed to Artifact Registry, signed with Cosign, and authenticated to GKE — then failed with `Error from server (NotFound): deployments.apps "sre-agent" not found` because the `k8s/` manifests had not been applied yet.

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Added `k8s_changed` job output in `changes`.
- Added conditional `kubectl apply` step applying `namespace.yaml`, `configmap.yaml`, `service.yaml`, `networkpolicy.yaml`, `deployment.yaml`, and `rbac.yaml` (with a safe warning if an optional target namespace in `rbac.yaml` does not exist yet).
- Never applies `k8s/k3d/` or `k8s/secret.example.yaml`.

## 5. How the New Code Works
- If `k8s/` changed OR `deployment/sre-agent` does not exist yet in `platform-cluster`, the workflow applies the production manifests declaratively.
- On subsequent code-only pushes where `k8s/` is unchanged and the deployment already exists, it skips manifest apply and only updates the container image tag to `short_sha`.

## 6. How It Connects to Existing Components
- Works cleanly with the existing hardened manifests under `k8s/` and preserves real cluster secrets (`sre-agent-secrets`).

## 7. New Concepts Introduced
- **Declarative bootstrap + change-aware apply:** combines automatic first-time deployment with minimal diff-based updates on later pushes.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Re-running the `staging` workflow on GitHub Actions against `platform-cluster` (will run on next dispatch/push).

## 9. Security Considerations
- `k8s/secret.example.yaml` and `k8s/k3d/` are strictly excluded from GKE staging deploys.

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow to bootstrap `sre-agent` in `platform-cluster` and verify the green Slack Block Kit card.
- Creating real `sre-agent-secrets` in GKE (GCP Secret Manager / External Secrets Operator).


---

# Report: Embed Artifact Download Buttons in Slack Block Kit Cards

## 1. What Was Implemented
- Exposed `codeql_artifact_url` from the `security-code` job (`steps.codeql_upload.outputs.artifact-url`).
- Added an `Upload SBOM artifact` step (`id: sbom_upload`) in `build-deploy` to capture the direct download URL for `sre-agent-sbom.spdx.json`.
- Updated the Slack Block Kit success card in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) to include **`CodeQL Report`** and **`SBOM Report`** download buttons dynamically via `jq` whenever those URLs are present.

## 2. Why We Need It
- Lets the team jump straight from Slack to downloading the CodeQL SARIF and Syft SBOM reports without attaching files to Slack or digging through GitHub Actions pages.

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Added `outputs.codeql_artifact_url` on `security-code`.
- Added `id: codeql_upload` on CodeQL upload and `sbom_upload` step for Syft SBOM.
- Built the Block Kit `actions.elements` array dynamically in `jq`, appending `CodeQL Report` and `SBOM Report` buttons only when non-empty.

## 5. How the New Code Works
- GitHub Actions `upload-artifact@v4` returns a direct `artifact-url` pointing to the artifact download on GitHub (requires repo read access for private repos).
- `jq` conditionally includes the buttons so the Slack payload stays valid even if an upstream job was skipped.

## 6. How It Connects to Existing Components
- Enhances the existing green Block Kit deployment notification without changing security gates or Kubernetes deploy logic.

## 7. New Concepts Introduced
- **Dynamic Block Kit button arrays with `jq`:** prevents empty/invalid button URLs in Slack webhooks.
- **Cross-job `artifact-url` passing:** threads download links directly from `security-code` into `build-deploy`.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Live Slack delivery with the new artifact buttons (will fire on next `staging` deploy).

## 9. Security Considerations
- Reports remain inside GitHub's private repository artifacts; Slack only carries authenticated GitHub URLs (never raw files or public links).

## 10. What Remains Unimplemented (Planned Only)
- Re-running the `staging` workflow to verify deployment and inspect the final Slack card with report buttons.


---

# Report: Trigger Staging Pipeline Automatically on Push to `main` and `staging`

## 1. What Was Implemented
- Added `main` to `on.push.branches` in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) alongside `staging`.

## 2. Why We Need It
- Previously the workflow only triggered on `push` to `staging` or manual `workflow_dispatch`, so pushes to `main` did not trigger the pipeline automatically.

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml` (+1 line: `- main`).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- `on.push.branches` now lists `main` and `staging`.

## 5. How the New Code Works
- Every push to `main` or `staging` automatically triggers change detection, runs only the relevant CI/security jobs, deploys updates to staging GKE, and posts the Slack Block Kit card.

## 6. How It Connects to Existing Components
- Works alongside existing `changes` filtering so docs-only commits (e.g., `LEARNING_REPORT.md`) skip unnecessary builds/deploys.

## 7. New Concepts Introduced
- Branch-scoped `on.push.branches` triggers combined with path-based change detection.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Live GitHub Actions run (will trigger automatically upon this push to `main`).

## 9. Security Considerations
- All blocking DevSecOps gates remain enabled on every automated push.

## 10. What Remains Unimplemented (Planned Only)
- Creating a dedicated `staging` branch later if you want to separate `main` development from staging deployments.


---

# Report: Disable CodeQL Database Upload (`upload-database: false`)

## 1. What Was Implemented
- Added `upload-database: false` to `github/codeql-action/analyze@v3` in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).

## 2. Why We Need It
- Even with `upload: false`, CodeQL still tried to upload `codeql_databases/go.zip` and exited after 4 retries because GitHub Code Scanning (GHAS) is disabled on the private repo `unitstech/SRE-Agent`.

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml` (+1 line: `upload-database: false`).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- Added `upload-database: false` under `Perform CodeQL Analysis`.

## 5. How the New Code Works
- CodeQL analyzes all Go files, writes `codeql-results/go.sarif`, skips both SARIF and database uploads to the disabled API, and uploads `codeql-sarif` as a workflow artifact with a download button in Slack.

## 6. How It Connects to Existing Components
- Eliminates the last CodeQL API retry failure in `security-code`.

## 7. New Concepts Introduced
- Separating local analysis (`upload: false` + `upload-database: false`) from GitHub Code Scanning API uploads.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Re-running the `staging` workflow on GitHub Actions after pushing this fix.

## 9. Security Considerations
- CodeQL analysis and artifact capture remain intact inside the private repo.

## 10. What Remains Unimplemented (Planned Only)
- Re-running `staging-deploy.yml` to confirm `security-code` passes cleanly and `build-deploy` rolls out to `platform-cluster`.


---

# Report: Add GKE `nginx-f5` Ingress & Update `NetworkPolicy` Controller Namespace

## 1. What Was Implemented
- Created [k8s/ingress.yaml](k8s/ingress.yaml) matching the cluster's `nginx-f5` Ingress Controller, `nginx.org/redirect-to-https: "true"`, and `cloudflare-origin-tls-cert` TLS secret for `staging-sre-agent.units.sa`.
- Updated [k8s/networkpolicy.yaml](k8s/networkpolicy.yaml) ingress namespace selector from `ingress-nginx` to **`nginx-ingress`** (matching the live pod `nginx-ingress/nginx-ingress-controller`).
- Added `-f k8s/ingress.yaml` to the `kubectl apply` step in [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).

## 2. Why We Need It
- Exposes `sre-agent` safely over HTTPS (`34.56.149.127`) so the `Secure: true` CSRF cookie works and external GitHub Actions webhooks can reach `/webhooks/github-actions`.
- Fixes the `NetworkPolicy` namespace mismatch so traffic from `nginx-ingress` is not blocked.

## 3. Files Created or Modified
- **Created:** `k8s/ingress.yaml`
- **Modified:** `k8s/networkpolicy.yaml` (`ingress-nginx` → `nginx-ingress`)
- **Modified:** `.github/workflows/staging-deploy.yml` (apply `k8s/ingress.yaml`)
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- `k8s/ingress.yaml`: `ingressClassName: nginx-f5`, host `staging-sre-agent.units.sa`, TLS secret `cloudflare-origin-tls-cert`, backend `sre-agent:8090`.
- `k8s/networkpolicy.yaml`: changed `kubernetes.io/metadata.name` from `ingress-nginx` to `nginx-ingress`.
- `.github/workflows/staging-deploy.yml`: added `-f k8s/ingress.yaml` to `kubectl apply`.

## 5. How the New Code Works
- Because `k8s/ingress.yaml` and `k8s/networkpolicy.yaml` changed, pushing to `main` automatically triggers the staging pipeline, runs security scans, and applies the updated manifests to `platform-cluster`.

## 6. How It Connects to Existing Components
- Mirrors `backend/staging-ingress-f5` conventions (`nginx-f5`, `nginx.org/*`, `cloudflare-origin-tls-cert`).
- Also noted existing in-cluster services for future wiring: `backend/elasticsearch-0:9200` and `ai/postgres-0:5432`.

## 7. New Concepts Introduced
- **Cross-namespace TLS secrets:** each namespace hosting an `Ingress` needs its own copy of `cloudflare-origin-tls-cert` (or External Secrets sync).

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Trivy K8s scan (excluding `k8s/k3d`) | `trivy config --severity HIGH,CRITICAL --exit-code 1 --skip-dirs k8s/k3d k8s/` | **Pass** (re-verified below before push). |
| YAML syntax | `python3` `yaml.safe_load` | **Pass** (re-verified below before push). |

**Not tested:**
- Live HTTPS access to `https://staging-sre-agent.units.sa` (requires DNS A record → `34.56.149.127` and copying `cloudflare-origin-tls-cert` into `sre-agent`).

## 9. Security Considerations
- Enforces HTTPS redirect (`nginx.org/redirect-to-https: "true"`), matching `Secure: true` on `sre_csrf`.
- Recommend setting `UI_USERNAME` and `UI_PASSWORD` in `sre-agent-secrets` before adding the public DNS record.

## 10. What Remains Unimplemented (Planned Only)
- Copying `cloudflare-origin-tls-cert` into `sre-agent` namespace and creating the Cloudflare DNS record for `staging-sre-agent.units.sa` → `34.56.149.127`.
- Wiring `ES_URL=http://elasticsearch.backend.svc.cluster.local:9200`, `LLM_*`, `JIRA_*`, `SLACK_*`, and `UI_USERNAME`/`UI_PASSWORD`.


---

# Report: Replace `k8s/ingress.yaml` with F5 `VirtualServer` + `VirtualServerRoute`

## 1. What Was Implemented
- Removed `k8s/ingress.yaml`.
- Created [k8s/virtualserver.yaml](k8s/virtualserver.yaml) following the cluster's exact cross-namespace F5 NGINX pattern (`VirtualServer` `staging-sre-agent-vs` in `backend` reusing `cloudflare-origin-tls-cert` → `VirtualServerRoute` `sre-agent-route` in `sre-agent` routing to `sre-agent:8090`).
- Updated [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) to apply `k8s/virtualserver.yaml` instead of `k8s/ingress.yaml`.

## 2. Why We Need It
- Matches the cluster's existing `new-ingress.yaml` convention used by `ai` (`staging-agent-vs`) and `salla-integration` (`salla-gateway-vs`).
- Avoids copying `cloudflare-origin-tls-cert` into the `sre-agent` namespace.

## 3. Files Created or Modified
- **Deleted:** `k8s/ingress.yaml`
- **Created:** `k8s/virtualserver.yaml`
- **Modified:** `.github/workflows/staging-deploy.yml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- `VirtualServer` in `backend`: `ingressClassName: nginx-f5`, `host: staging-sre-agent.units.sa`, `tls.secret: cloudflare-origin-tls-cert`, `tls.redirect.enable: true`, `routes: [{path: /, route: sre-agent/sre-agent-route}]`.
- `VirtualServerRoute` in `sre-agent`: upstream `sre-agent:8090` with the same `300s` timeouts and `128k` buffer settings as `ai` and `salla-integration`.

## 5. How the New Code Works
- Traffic to `https://staging-sre-agent.units.sa` enters `nginx-ingress`, terminates TLS with `backend/cloudflare-origin-tls-cert`, and delegates to `sre-agent/sre-agent-route` → `svc/sre-agent:8090` (permitted by `k8s/networkpolicy.yaml`).

## 6. How It Connects to Existing Components
- Reuses `cloudflare-origin-tls-cert` in `backend` and aligns with `staging-agent-vs` / `salla-gateway-vs`.

## 7. New Concepts Introduced
- **F5 `VirtualServer` + `VirtualServerRoute` delegation:** centralizes TLS certificates in one namespace while letting each app namespace own its own upstream/route definition.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Multi-doc YAML syntax | `python3` `yaml.safe_load_all` | **Pass** (verified before push). |

**Not tested:**
- Live HTTPS access to `https://staging-sre-agent.units.sa` (requires Cloudflare DNS A record → `34.56.149.127`).

## 9. Security Considerations
- HTTPS redirect is enabled (`redirect.enable: true`), matching `Secure: true` on `sre_csrf`.
- No TLS secrets need to be duplicated into `sre-agent`.

## 10. What Remains Unimplemented (Planned Only)
- Adding the Cloudflare DNS A record `staging-sre-agent.units.sa` → `34.56.149.127`.
- Deleting the old `Ingress` `sre-agent` if previously applied by commit `a086f7c` (`kubectl delete ingress sre-agent -n sre-agent`).


---

# Report: Scope Security Scans to Changed Files Only

## 1. What Was Implemented
- Updated [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) so CI and security scanners target **only changed files/commits** on `push` (while keeping full scans on manual `workflow_dispatch`):
  - `changes`: outputs `changed_go_dirs` and `changed_k8s_files` (`--diff-filter=AMR`).
  - `checkout`: uses `fetch-depth: 2` instead of full repo history (`fetch-depth: 0`).
  - `TruffleHog`: scans only `base: github.event.before` → `head: github.sha` on `push`.
  - `golangci-lint`: enables `only-new-issues: true` on `push`.
  - `gosec`: scans only `changed_go_dirs` (falls back to `./...` when `go.mod`/`go.sum`/`Dockerfile` changes or on manual run).
  - `gosec`, `Semgrep`, `CodeQL`: skipped completely on `k8s/`-only pushes (only run when `go_changed == 'true'`).
  - `Trivy K8s`: loops over `changed_k8s_files` only (skipping `k8s/k3d/` and `secret.example.yaml`).

## 2. Why We Need It
- Avoids wasting 4–6 minutes re-scanning untouched Go packages and K8s manifests on small commits (e.g., changing a single `k8s/virtualserver.yaml`).

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- Added `changed_go_dirs` and `changed_k8s_files` outputs in `changes`.
- Added conditional `if:` guards and diff ranges across `golangci-lint`, `TruffleHog`, `gosec`, `Semgrep`, `CodeQL`, and `Trivy K8s`.

## 5. How the New Code Works
- On `push`, each scanner only inspects the files/commits introduced by that push.
- On manual `workflow_dispatch`, every scanner falls back to scanning the full project.

## 6. How It Connects to Existing Components
- Preserves strict blocking behavior and Slack Block Kit notifications.

## 7. New Concepts Introduced
- **Diff-scoped DevSecOps:** combining `git diff --diff-filter=AMR` with scanner base/head ranges to keep feedback fast without sacrificing blocking security gates.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Live GitHub Actions execution (will run on next push to `main`/`staging` or `workflow_dispatch`).

## 9. Security Considerations
- Every new/modified Go file, K8s manifest, and commit still passes strict blocking secret/SAST/policy scans.

## 10. What Remains Unimplemented (Planned Only)
- Optional: run full-repo CodeQL/govulncheck on a weekly scheduled cron (`schedule:`) alongside fast diff-based push checks.


---

# Report: Fix `--skip-dirs` Path Inside Trivy Docker Container

## 1. What Was Implemented
- Changed `--skip-dirs k8s/k3d` to `--skip-dirs /workspace/k8s/k3d` in the `Trivy K8s manifest scan` step of [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml).

## 2. Why We Need It
- On `workflow_dispatch`, Trivy scanned `/workspace/k8s/` inside the container; the relative `--skip-dirs k8s/k3d` did not match the absolute path `/workspace/k8s/k3d`, so dev-only `k3d/postgres.yaml` was scanned and triggered 3 HIGH findings (while all 8 production manifests including `virtualserver.yaml` passed with **0** findings).

## 3. Files Created or Modified
- **Modified:** `.github/workflows/staging-deploy.yml` (+1/-1 line).
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- `--skip-dirs k8s/k3d` → `--skip-dirs /workspace/k8s/k3d`.

## 5. How the New Code Works
- Trivy matches the mounted container path `/workspace/k8s/k3d` and skips it cleanly while scanning all 8 GKE manifests.

## 6. How It Connects to Existing Components
- Completes the `Dockerfile, K8s & Policy Scan` gate on both `push` and `workflow_dispatch`.

## 7. New Concepts Introduced
- Matching `--skip-dirs` paths to the container mount path when running scanners via `docker run -v`.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Workflow YAML syntax | `python3` `yaml.safe_load` | **Pass** (verified before push). |

**Not tested:**
- Re-running `workflow_dispatch` on GitHub Actions after pushing this fix.

## 9. Security Considerations
- All 8 production GKE manifests (`configmap.yaml`, `deployment.yaml`, `namespace.yaml`, `networkpolicy.yaml`, `rbac.yaml`, `secret.example.yaml`, `service.yaml`, `virtualserver.yaml`) remain strictly scanned and blocking at `HIGH,CRITICAL`.

## 10. What Remains Unimplemented (Planned Only)
- Re-running `workflow_dispatch` on GitHub Actions to apply `k8s/virtualserver.yaml` and roll out the latest signed image.


---

# Report: Keep `k8s/k3d/` Local Only via `.gitignore`

## 1. What Was Implemented
- Added `k8s/k3d/` to [.gitignore](.gitignore).
- Untracked `k8s/k3d/postgres.yaml` from Git via `git rm -r --cached k8s/k3d` while keeping the file on local disk for k3d development.

## 2. Why We Need It
- `k8s/k3d/` is strictly for local development and should never appear in staging/production Git repos or trigger CI security scans.

## 3. Files Created or Modified
- **Modified:** `.gitignore` (`k8s/k3d/`).
- **Untracked (kept on local disk):** `k8s/k3d/postgres.yaml`.
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- Added `k8s/k3d/` to `.gitignore`.

## 5. How the New Code Works
- Local k3d development continues working unchanged, while Git and GitHub Actions only see the 8 production GKE manifests.

## 6. How It Connects to Existing Components
- Eliminates dev-only manifest noise from `origin` and `work` repositories permanently.

## 7. New Concepts Introduced
- **`git rm --cached`:** removes a file from Git tracking without deleting it from your local filesystem.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Local file intact | `ls -la k8s/k3d/` | **Pass** (`postgres.yaml` still exists on disk). |

**Not tested:**
- Running `workflow_dispatch` after push (expected clean with only GKE manifests in Git).

## 9. Security Considerations
- Dev-only PostgreSQL placeholder credentials are no longer tracked in future commits.

## 10. What Remains Unimplemented (Planned Only)
- Re-running `workflow_dispatch` to complete `virtualserver.yaml` apply and verify the green Slack card.


---

# Report: React + Tailwind CSS + shadcn/ui Dashboard (`web/`)

## 1. What Was Implemented
- Created a complete **`web/`** frontend using **Vite 5 + React 18 + TypeScript + Tailwind CSS v3 + shadcn/ui** components (`Button`, `Badge`, `Card`, `Input`) with `lucide-react` icons.
- Built a full SRE Dashboard in [web/src/App.tsx](web/src/App.tsx):
  - Sticky header with live status indicator, active mode badge (`Ticket` vs `SRE`), executor badge, Mode Switcher button, 15s auto-refresh toggle, manual refresh, and **dark/light mode toggle** (persisted in `localStorage`).
  - 4 KPI stats cards (`Total Incidents`, `Pending Review`, `Approved`, `Rejected`).
  - Tabs switching between **Approval Queue** and **Recent EFK Logs** (`/api/logs`).
  - Search input + status filter + risk filter.
  - Recommendation cards with risk/status badges, monospace command block with **one-click Copy**, execution/Jira result callout, and `Approve` (disabled in `ticket` mode), `Reject`, and `Create Jira Ticket` buttons.
  - Toast notifications and loading skeletons.
- Updated [cmd/sre-agent/main.go](cmd/sre-agent/main.go) to:
  - Add **`GET /api/session`** returning `{csrf_token, mode, executor}` and setting `sre_csrf`.
  - Return JSON instead of `303` redirect when `X-Requested-With: fetch` is sent on `POST /mode`, `/recommendations/{id}/{action}`, and `/recommendations/{id}/jira`.
  - Serve static files from `web/dist` with path-traversal protection and SPA fallback (falling back to legacy `homeTemplate` if `web/dist` is absent).
- Updated [Dockerfile](Dockerfile) to a 3-stage build: `node:20-alpine` (builds `web/dist`) → `golang:1.27-alpine` (builds `/sre-agent`) → `gcr.io/distroless/static-debian12:nonroot` (`USER 65532:65532`).
- Updated [.gitignore](.gitignore) (`web/node_modules/`, `web/dist/`) and [.github/workflows/staging-deploy.yml](.github/workflows/staging-deploy.yml) (`web/` triggers build & deploy).

## 2. Why We Need It
- Replaces the bare-bones SSR HTML page with a responsive, searchable, dark-mode-ready shadcn/ui dashboard while keeping **one single distroless Go pod** on port `8090` (zero extra Ingress/Service/pod).

## 3. Files Created or Modified
- **Created:** `web/package.json`, `web/package-lock.json`, `web/vite.config.ts`, `web/tsconfig.json`, `web/tailwind.config.js`, `web/postcss.config.js`, `web/index.html`, `web/src/index.css`, `web/src/lib/utils.ts`, `web/src/main.tsx`, `web/src/App.tsx`, `web/src/components/ui/{button.tsx, badge.tsx, card.tsx, input.tsx}`.
- **Modified:** `cmd/sre-agent/main.go`, `Dockerfile`, `.gitignore`, `.github/workflows/staging-deploy.yml`.
- **Updated:** `LEARNING_REPORT.md` (this report).

## 4. Exact Code Changes
- Added `GET /api/session` and `X-Requested-With: fetch` JSON responses in `cmd/sre-agent/main.go`.
- Added safe static file serving with `filepath.Clean` + prefix boundary check under `web/dist`.
- Added Stage 1 `node:20-alpine` build in `Dockerfile` and `COPY --from=web-builder /web/dist /web/dist`.
- Added `web/` to `go_changed`/`deploy_needed` in `staging-deploy.yml`.

## 5. How the New Code Works
- Browser loads `https://staging-sre-agent.units.sa` → Go serves `web/dist/index.html` and JS/CSS assets.
- React fetches `/api/session`, `/api/recommendations`, and `/api/logs` in parallel on mount and every 15s (when `Auto` is active).
- Button clicks send `application/x-www-form-urlencoded` `POST` requests with `csrf_token` and `X-Requested-With: fetch`, updating state smoothly with toast feedback.

## 6. How It Connects to Existing Components
- Reuses every existing backend route, CSRF cookie (`Secure: true`, `HttpOnly`, `SameSite=Lax`), guardrail, mode controller, and store.
- Deployed through the same `k8s/virtualserver.yaml` and `sre-agent:8090` Service.

## 7. New Concepts Introduced
- **Multi-stage frontend + backend container:** `node` → `go` → `distroless` ships only compiled static assets and the static Go binary with zero Node runtime in production.
- **shadcn/ui component architecture:** copy-owned Radix + `class-variance-authority` + Tailwind CSS components (`Button`, `Badge`, `Card`, `Input`) using semantic CSS variables for seamless dark/light mode.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Frontend install | `npm --prefix web install` | **Pass** (140 packages). |
| TypeScript & Vite production build | `npm --prefix web run build` | **Pass** (`dist/index.html`, `20.63 kB` CSS / `193.15 kB` JS, `60.72 kB` gzip). |
| Go static analysis | `go vet ./...` | **Pass**. |
| Go unit tests | `go test ./...` | **Pass (8/8 packages)**. |

**Not tested:**
- Live Docker 3-stage build & staging GKE rollout (will run automatically on push to `main`).

## 9. Security Considerations
- Path-traversal guard (`filepath.Clean` + `strings.HasPrefix(candidate, filepath.Clean(distDir)+string(os.PathSeparator))`) protects static asset serving.
- All mutations remain CSRF-protected (`sre_csrf`, `Secure: true`, `HttpOnly`, `SameSite=Lax`).
- Production container still runs distroless non-root (`USER 65532:65532`) with no Node.js or shell inside.

## 10. What Remains Unimplemented (Planned Only)
- Wiring real `ES_URL` (`http://elasticsearch.backend.svc.cluster.local:9200`), `LLM_*`, `DATABASE_URL` (`ai/postgres-0:5432`), `JIRA_*`, `SLACK_*`, and `UI_USERNAME`/`UI_PASSWORD` in staging GKE.


---

# Report: Add `.dockerignore` & Verify 3-Stage shadcn/ui Image Live in k3d

## 1. What Was Implemented
- Created [.dockerignore](.dockerignore) excluding `.git`, `.github`, `k8s`, `migrations`, `policies`, `web/node_modules`, `web/dist`, `*.md`, `*.kubeconfig`, `.env`, and the local `sre-agent` binary.
- Built the 3-stage Docker image (`node:20-alpine` → `golang:1.27-alpine` → `distroless:nonroot`) and imported it into `axon-cluster` (`k3d`).
- Restarted `deploy/sre-agent` and verified the live shadcn/ui dashboard and API endpoints inside the cluster.

## 2. Why We Need It
- Without `.dockerignore`, Docker sent `103.89 MB` of build context (mostly `web/node_modules/` and `.git/`). Adding `.dockerignore` reduced build context to **`2.40 kB`**.
- Verifying inside `axon-cluster` confirms the compiled React/Tailwind/shadcn/ui assets are copied to `/web/dist` and served cleanly by the distroless Go binary.

## 3. Files Created or Modified
- **Created:** `.dockerignore`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- `.dockerignore`: excludes non-runtime/local folders and `web/node_modules` / `web/dist` from the Docker build context.

## 5. How the New Code Works
- Docker sends only `go.mod`, `go.sum`, `cmd/`, `internal/`, and `web/` source files (`2.40 kB`).
- Stage 1 builds `web/dist`; Stage 2 builds `/sre-agent`; Stage 3 copies both into `distroless:nonroot` (`USER 65532:65532`).

## 6. How It Connects to Existing Components
- Speeds up both local `k3d` builds and GitHub Actions `build-deploy` builds.

## 7. New Concepts Introduced
- **`.dockerignore`:** keeps Docker builds fast, deterministic, and free of accidentally leaked `.env`/`*.kubeconfig` files.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| 3-stage Docker build + import | `docker build -t sre-agent:local` + `k3d image import sre-agent:local -c axon-cluster` | **Pass** (`53.1s`, build context **`2.40 kB`**). |
| Rollout in k3d | `kubectl -n sre-agent rollout restart deploy/sre-agent` + `rollout status` | **Pass**. |
| `GET /` (in-cluster) | `wget http://sre-agent:8090/` | **Pass** (served Vite `index.html` with `<div id="root"></div>`). |
| `GET /assets/index-BMsD0NYv.js` | `wget ... \| wc -c` | **Pass (`193150` bytes)**. |
| `GET /assets/index-9i_Ackqn.css` | `wget ... \| wc -c` | **Pass (`20634` bytes)** *(succeeded after old pod endpoint drained)*. |
| `GET /healthz` | `wget http://sre-agent:8090/healthz` | **Pass (`ok`)**. |
| `GET /api/session` | `wget http://sre-agent:8090/api/session` | **Pass** (`csrf_token`, `executor: dry-run`, `mode: ticket`). |
| `GET /api/mode` | `wget http://sre-agent:8090/api/mode` | **Pass** (`{"executor":"dry-run","mode":"ticket"}`). |

**Not tested:**
- Interactive browser clicks on the k3d pod (user can open via `kubectl -n sre-agent port-forward svc/sre-agent 8090:8090` → `http://localhost:8090`).

## 9. Security Considerations
- `.dockerignore` prevents `.env` and `*.kubeconfig` from ever entering Docker build layers.
- Distroless runtime continues running non-root (`USER 65532:65532`).

## 10. What Remains Unimplemented (Planned Only)
- Wiring real `ES_URL` (`http://elasticsearch.backend.svc.cluster.local:9200`), `LLM_*`, `DATABASE_URL` (`ai/postgres-0:5432`), `JIRA_*`, `SLACK_*`, and `UI_USERNAME`/`UI_PASSWORD` in staging GKE.


---

# Report: Corbel-Inspired SRE Dashboard (`motion` + 4 Palettes + Side-Sheet Drawer)

## 1. What Was Implemented
- Installed **`motion`** in `web/` (`web/package.json`, `web/package-lock.json`).
- Built [web/src/components/ui/corbel-sre-dashboard.tsx](web/src/components/ui/corbel-sre-dashboard.tsx) adopting the **Corbel** design system (drifting mesh background, glassmorphic panes, solid KPI tiles, floating pill dock, animated `Segmented` tabs, semicircular `Gauge`, namespace donut, floating `Sheet` incident drawer, pill toasts, **light/dark circular view transition**, and **4 switchable palettes: `mono`, `pastel`, `ocean`, `sage`**) wired directly to the live Go SRE Agent API.
- Updated [web/src/App.tsx](web/src/App.tsx) to render `<CorbelSREDashboard />`.
- Rebuilt the 3-stage Docker image, imported into `axon-cluster`, rolled out `deploy/sre-agent`, and verified live in k3d.

## 2. Why We Need It
- Delivers a calm, high-craft, Family/Gumroad/Clay-inspired SRE interface with zero fake sales data — every number, gauge, donut, table row, log entry, mode switch, and action button uses real SRE Agent endpoints.

## 3. Files Created or Modified
- **Created:** `web/src/components/ui/corbel-sre-dashboard.tsx`
- **Modified:** `web/src/App.tsx`, `web/package.json`, `web/package-lock.json`
- **Updated:** `LEARNING_REPORT.md` (this report)

## 4. Exact Code Changes
- 4 views (`Dashboard`, `Approval Queue`, `Recent EFK Logs`, `Settings`) accessible from both the floating pill dock (left on desktop, bottom on mobile) and top navigation pill bar.
- 4 solid Corbel KPI tiles (`sky`, `lemon`, `mint`, `coral`) with count-up animations (`Total incidents`, `Pending review`, `Approved`, `Rejected`).
- `cb-ocean` semicircular `Triage Progress` gauge + `Incidents by Namespace` donut + `Latest Recommendations` table.
- Clicking any recommendation row opens the animated right-side **`Sheet`** drawer with Issue, AI Suggested Fix, proposed command with one-click Copy, execution/Jira result, and `Approve` (paused in `ticket` mode), `Reject`, and `Create Jira Ticket` actions.
- Settings view offers live **Light/Dark** theme wipe, **4 color palettes** (`mono`, `pastel`, `ocean`, `sage`, saved in `localStorage`), live **Ticket/SRE mode switcher** (`POST /mode`), and 15s auto-refresh toggle.

## 5. How the New Code Works
- Loads `/api/session`, `/api/recommendations`, and `/api/logs` on mount and every 15s when `Auto` is active.
- Mutations send CSRF-protected `POST` requests with `X-Requested-With: fetch` and display animated pill toasts.

## 6. How It Connects to Existing Components
- Zero backend changes required — plugs directly into `GET /api/session`, `GET /api/recommendations`, `GET /api/logs`, `POST /mode`, `POST /recommendations/{id}/{action}`, and `POST /recommendations/{id}/jira`.

## 7. New Concepts Introduced
- **`motion/react` (`MotionConfig`, `AnimatePresence`, `useMotionValue`, `useTransform`):** smooth spring/expo transitions with automatic `prefers-reduced-motion` support.
- **View Transitions API (`document.startViewTransition`):** circular reveal wipe when toggling Light/Dark theme.
- **Semantic CSS token theming:** switching `data-theme` and `data-palette` re-skins every pane, tile, gauge, donut, and pill instantaneously.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Frontend install | `npm --prefix web install motion` | **Pass** (+4 packages, `6s`). |
| TypeScript & Vite build | `npm --prefix web run build` | **Pass** (`7.61s`, JS `107.82 kB` gzip, CSS `5.93 kB` gzip). |
| 3-stage Docker build + k3d import | `docker build -t sre-agent:local` + `k3d image import sre-agent:local -c axon-cluster` | **Pass** (`22.5s`, context `154.28 kB`). |
| Rollout in k3d | `kubectl -n sre-agent rollout restart deploy/sre-agent` + `rollout status` | **Pass**. |
| `GET /` (in-cluster) | `wget http://sre-agent:8090/` | **Pass** (`index-AlAfoDQS.js`, `index-D2rJlmhO.css`). |
| `GET /assets/index-AlAfoDQS.js` | `wget ... \| wc -c` | **Pass (`324642` bytes)**. |
| `GET /assets/index-D2rJlmhO.css` | `wget ... \| wc -c` | **Pass (`25428` bytes)**. |
| `GET /healthz` & `/api/session` | `wget` inside `sre-agent` namespace | **Pass** (`ok`, `executor: dry-run`, `mode: ticket`). |

**Not tested:**
- Live GKE staging rollout (will trigger automatically upon push to `main`).

## 9. Security Considerations
- All mutations remain CSRF-protected with `sre_csrf` (`Secure: true`, `HttpOnly`, `SameSite=Lax`).
- Production image stays distroless non-root (`USER 65532:65532`).

## 10. What Remains Unimplemented (Planned Only)
- Wiring real GKE backend services (`elasticsearch.backend.svc.cluster.local:9200`, `ai/postgres-0:5432`, LLM, Slack, Jira, `UI_USERNAME`/`UI_PASSWORD`).


---

# Update: Dashboard Accessibility & Touch Polish

## 1. Objective
Apply WCAG 2.2 AA accessibility, keyboard navigation, touch safety, overlay scroll containment, and destructive-action confirmation fixes to the Corbel-styled SRE Agent React dashboard, and verify the rebuilt container inside `k3d` (`axon-cluster`).

## 2. Files Changed
- `web/src/components/ui/corbel-sre-dashboard.tsx`:
  - Added `touch-action: manipulation`, `:active` press scale (`0.96`), forced-colors `border: 1px solid transparent`, and crisp `:focus-visible` outlines.
  - Gated hover styles behind `@media (hover: hover)` for `.cb-btn`, `.cb-dock-btn`, and `.cb-row`.
  - Added `.cb-sheet-scroll { overscroll-behavior: contain; }` and focus save/restore + initial close-button focus in `Sheet`.
  - Added `ArrowLeft` / `ArrowRight` / `Home` / `End` keyboard navigation and roving `tabIndex` to `Segmented`.
  - Added `tabIndex={0}`, `role="button"`, `aria-label`, `Enter`/`Space` handlers, and `translate="no"` on clickable table rows and namespace/pod labels.
  - Added `sr-only` labels, `aria-label`, `autoComplete="off"`, `spellCheck={false}`, `text-base sm:text-[13px]` (iOS zoom guard), and typographic ellipsis (`…`) to Queue and Logs search inputs.
  - Added two-step inline confirmation (`Reject` → `Confirm Reject` / `Cancel`) inside the Incident side-sheet footer.

## 3. Architecture Summary
No backend, API, or manifest changes — pure UI/UX hardening bundled into the existing 3-stage distroless container image (`node:20-alpine` → `golang:1.27-alpine` → `gcr.io/distroless/static-debian12:nonroot`).

## 4. Key Tradeoffs
- Inline two-step confirmation for `Reject` avoids browser-blocking `window.confirm()` dialogs while preventing accidental clicks inside the drawer.
- Hover gating via `@media (hover: hover)` prevents latched hover highlights on touch devices in Tailwind v3.

## 5. Configuration & Secrets
No secrets or environment variables changed.

## 6. Integration Notes
- Builds cleanly with existing `npm run build` stage inside `Dockerfile`.
- Deployed and verified inside local `k3d` (`axon-cluster`, namespace `sre-agent`).

## 7. New Concepts Introduced
- **Roving `tabIndex` tablist:** standard ARIA keyboard pattern for segmented filters (`ArrowLeft`/`ArrowRight`/`Home`/`End`).
- **Focus restoration in drawers:** captures `document.activeElement` before opening `Sheet` and returns focus on close/Escape.
- **`overscroll-behavior: contain`:** prevents background page scroll chaining when scrolling inside side sheets.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| 3-stage Docker build + `k3d` import | `docker build -t sre-agent:dev .` + `k3d image import sre-agent:dev -c axon-cluster` | **Pass** (`npm run build` `8.0s`, image built `9.8s`, context `66.03kB`). |
| Rollout in `k3d` | `kubectl -n sre-agent rollout restart deploy/sre-agent` + `rollout status` | **Pass** (`sre-agent-5fff6698bd-g9lm9` `1/1 Running`). |
| `GET /healthz` (in-cluster) | `busybox:1.36` `wget -qO- http://sre-agent:8090/healthz` | **Pass** (`ok`). |
| `GET /api/session` (in-cluster) | `busybox:1.36` `wget -qO- http://sre-agent:8090/api/session` | **Pass** (`executor: dry-run`, `mode: ticket`). |
| `GET /` (in-cluster) | `busybox:1.36` `wget -qO- http://sre-agent:8090/` | **Pass** (served Vite HTML; full stdout verified in task log). |

**Not tested:**
- Live browser keyboard/screen-reader walkthrough and GKE staging deployment (will run on push to `main`).

## 9. Security Considerations
- No new dependencies added; image remains non-root distroless (`USER 65532:65532`).
- Existing CSRF (`sre_csrf`) and HMAC webhook checks untouched.

## 10. What Remains Unimplemented (Planned Only)
- Wiring real GKE backend services (`elasticsearch.backend.svc.cluster.local:9200`, `ai/postgres-0:5432`, LLM, Slack, Jira, `UI_USERNAME`/`UI_PASSWORD`).


---

# Update: Operational Mode Command Banner & Visual Refinement

## 1. Objective
Apply the `senior-creative-frontend` two-pass design workflow to elevate the SRE Agent Overview around its highest-stakes decision (manual `ticket` vs. live `sre` mode), remove generic card-lift clutter, and tighten typographic precision.

## 2. Files Changed
- `web/src/components/ui/corbel-sre-dashboard.tsx`:
  - Added `high`, `medium`, and `low` pending counts to the `stats` memo.
  - Added the **Operational Mode Command Banner** at the top of the Overview with current posture indicator, executor badge (`translate="no"`), interactive severity quick-jump pills (`high`/`medium`/`low` pre-filtering the Queue), and one clear mode toggle CTA (`Switch to SRE mode` / `Pause to ticket mode`).
  - Added `tabular-nums` to `Count` and KPI totals, `text-balance` on headings, and cleaner status badge copy (`Live 15s` / `Paused`).
  - Removed gratuitous `whileHover={{ y: -3 }}` bounce from non-interactive KPI `<article>` tiles and tightened enter/exit easing (`[0.2, 0, 0, 1]`).
  - Replaced glued-arrow `Open approval queue →` link with a clean `Review queue` button inside the Triage Progress card and removed the unused `ArrowRight` import.

## 3. Architecture Summary
No backend, API, or Kubernetes manifest changes. Rebuilt via existing 3-stage `Dockerfile` (`node:20-alpine` → `golang:1.27-alpine` → `gcr.io/distroless/static-debian12:nonroot`).

## 4. Key Tradeoffs
- Interactive severity quick-jump buttons in the mode banner eliminate one extra navigation hop compared to opening Queue and filtering manually.
- Keeping static KPI cards grounded (no hover lift) reserves motion strictly for interactive controls.

## 5. Configuration & Secrets
No secrets or environment variables changed.

## 6. Integration Notes
- Existing backend endpoints (`/api/session`, `/api/recommendations`, `/mode`) unchanged.
- Deployed and verified in local `k3d` (`axon-cluster`, namespace `sre-agent`).

## 7. New Concepts Introduced
- **Two-pass creative refinement:** focal-point command banner + anti-cliché pruning (no decorative hover on static cards, no middle-dot clutter, no glued arrows).

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| 3-stage Docker build + `k3d` import | `docker build -t sre-agent:dev .` + `k3d image import sre-agent:dev -c axon-cluster` | **Pass** (`tsc -b && vite build` `9.7s`, image built `11.5s`, context `69.12kB`). |
| Rollout in `k3d` | `kubectl -n sre-agent rollout restart deploy/sre-agent` + `rollout status` | **Pass** (`deployment "sre-agent" successfully rolled out`). |
| In-cluster `/healthz` & `/api/session` | `busybox:1.36` `wget` inside `sre-agent` namespace | **Pass** (`sre-agent-9f98b6444-qt86m` `1/1 Running`, `ok`, `executor: dry-run`, `mode: ticket`). |

**Not tested:**
- Live browser visual/responsive inspection and GKE staging deployment (triggered on push to `main`).

## 9. Security Considerations
- No new dependencies added; image remains non-root distroless (`USER 65532:65532`).

## 10. What Remains Unimplemented (Planned Only)
- Wiring real GKE backend services (`elasticsearch.backend.svc.cluster.local:9200`, `ai/postgres-0:5432`, LLM, Slack, Jira, `UI_USERNAME`/`UI_PASSWORD`).


---

# Update: Swiss Control Room Theme & Severity Distribution Strip

## 1. Objective
Apply the **Swiss Control Room** design direction synthesized from `ui-ux-pro-max` + `senior-creative-frontend` as the new default `"swiss"` palette with `IBM Plex Sans` + `JetBrains Mono`, an armed Safety Orange (`#EA580C`) mode indicator, and an accessible **Pending Severity Distribution Strip** while keeping `mono`, `pastel`, `ocean`, and `sage` selectable in Settings.

## 2. Files Changed
- `web/index.html`: added Google Fonts links for `IBM Plex Sans` and `JetBrains Mono` with system fallbacks.
- `web/src/components/ui/corbel-sre-dashboard.tsx`:
  - Added `"swiss"` to `CorbelPalette` and set it as the default palette (`localStorage` fallback).
  - Added Swiss Control Room light (`#F8FAFC`/`#FFFFFF`/`#E2E8F0`/`#2563EB`/`#EA580C`) and dark (`#0B1120`/`#111827`/`#1F2937`/`#3B82F6`/`#F97316`) tokens, `1px` structural hairlines, crisp `14px` radii, and hidden mesh background for `"swiss"`.
  - Switched fonts to `IBM Plex Sans` (UI) and `JetBrains Mono` (identifiers, commands, counters).
  - Highlighted the Operational Mode Command Banner with a `Safety Orange` (`#EA580C` / `#F97316`) edge when live `SRE Mode` is armed.
  - Added the accessible **Pending Severity Distribution Strip** (proportional stacked bar + numeric counts + explicit `High`/`Medium`/`Low` text labels) alongside the 3 primary KPI tiles.
  - Expanded Settings palette grid from `sm:grid-cols-4` to `sm:grid-cols-5`.

## 3. Architecture Summary
No backend, API, or Kubernetes manifest changes. Rebuilt via existing 3-stage `Dockerfile` (`node:20-alpine` → `golang:1.27-alpine` → `gcr.io/distroless/static-debian12:nonroot`).

## 4. Key Tradeoffs
- Google Fonts load progressively with local system sans/mono fallbacks so offline clusters still render cleanly.
- Keeping `mono`, `pastel`, `ocean`, and `sage` available avoids breaking saved user preferences.

## 5. Configuration & Secrets
No secrets or environment variables changed.

## 6. Integration Notes
- Existing backend endpoints unchanged; deployed and verified inside local `k3d` (`axon-cluster`, namespace `sre-agent`).

## 7. New Concepts Introduced
- **Semantic armed-mode accent:** reserving `Safety Orange` exclusively for `SRE Mode Armed` keeps visual urgency unambiguous.
- **Accessible severity distribution bar:** encodes proportions with bar length, numeric counts, and text labels (never color alone).

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| 3-stage Docker build + `k3d` import | `docker build -t sre-agent:dev .` + `k3d image import sre-agent:dev -c axon-cluster` | **Pass** (`tsc -b && vite build` `14.1s`, image built `15.9s`, context `74.90kB`). |
| Rollout in `k3d` | `kubectl -n sre-agent rollout restart deploy/sre-agent` + `rollout status` | **Pass** (`deployment "sre-agent" successfully rolled out`). |
| In-cluster `/healthz` & `/` | `busybox:1.36` `wget` inside `sre-agent` namespace | **Pass** — caught that `deploy/sre-agent` uses `sre-agent:local` (`imagePullPolicy: Never`); rebuilt & imported `sre-agent:local`, verified live HTML serves `IBM Plex Sans`, `JetBrains Mono`, `index-rvb8ROUU.js`, and `index-Bz3OGJYi.css`. |

**Not tested:**
- Live browser visual/theme-switch walkthrough and GKE staging deployment (triggered on push to `main`).

## 9. Security Considerations
- No new npm/Go dependencies added; image remains non-root distroless (`USER 65532:65532`).

## 10. What Remains Unimplemented (Planned Only)
- Wiring real GKE backend services (`elasticsearch.backend.svc.cluster.local:9200`, `ai/postgres-0:5432`, LLM, Slack, Jira, `UI_USERNAME`/`UI_PASSWORD`).


---

# Update: Animated Robot Face Badge & Liquid Glass Navbar

## 1. Objective
Replace the static pulse icon (`Activity`) in the SRE Agent header badge with an animated blinking robot face (`RobotFaceLogo`) and integrate the zero-dependency Nimbus UI WebGL liquid-glass pill navbar (`LiquidNavbar`) wired to dashboard navigation.

## 2. Files Changed
- `web/src/components/ui/robot-face-logo.tsx`: new Family/Clay-inspired rounded mascot SVG with periodic blink, pulsing antenna node (`#38bdf8` in Ticket mode, `#ea580c` / `#fef08a` when SRE mode is armed), gentle hover nod, and `prefers-reduced-motion` support.
- `web/src/components/ui/liquid-glass-navbar.tsx`: integrated Nimbus UI WebGL water-drop pill navbar with CSS fallback, adapted to project tokens, keyboard arrow nav, reduced-motion support, and optional `badge` counts (zero extra npm dependencies).
- `web/src/components/ui/corbel-sre-dashboard.tsx`: replaced `<Activity />` badge with `<RobotFaceLogo armed={!isTicketMode} />` and replaced static center pill tabs with `<LiquidNavbar />` (`Overview`/`Queue`/`Logs`/`Settings`, per-tab `fx`, Light/Dark `tone`, live pending badge).

## 3. Architecture Summary
Pure frontend addition in `web/src/components/ui/` bundled inside the existing 3-stage distroless image (`sre-agent:local`). No backend, API, or manifest changes.

## 4. Key Tradeoffs
- Zero external dependencies added — `LiquidNavbar` uses raw WebGL with an automatic CSS drop fallback if WebGL is unavailable or context is lost.
- Off-screen/hidden tabs pause the WebGL `requestAnimationFrame` loop via `IntersectionObserver` + `visibilitychange`.

## 5. Configuration & Secrets
No secrets or environment variables changed.

## 6. Integration Notes
- Wired to existing `view`, `setView`, `theme`, `navItems`, and `isTicketMode` state.
- Committed **locally only** (not pushed to remotes, pending user confirmation).

## 7. New Concepts Introduced
- **WebGL metaball drop physics:** two spring-coupled capsules + satellite droplets + ripple ring buffer rendered inside a bounded pill canvas.
- **Mode-reactive mascot badge:** `data-armed` switches both shell color and eye/antenna tint for immediate peripheral mode awareness.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| 3-stage Docker build + `k3d` import | `docker build -t sre-agent:local .` + `k3d image import sre-agent:local -c axon-cluster` | **Pass** (`tsc -b && vite build` `12.2s`, image context `104.23kB`). |
| Rollout in `k3d` | `kubectl -n sre-agent rollout restart deploy/sre-agent` + `rollout status` | **Pass** (`deployment "sre-agent" successfully rolled out`). |
| Live HTML check (in-cluster) | `busybox:1.36` `wget -qO- http://sre-agent:8090/` | **Pass** (served `index-DW3Ycbel.js`, `index-CCTq0wNs.css`, `IBM Plex Sans`, `JetBrains Mono`). |

**Not tested:**
- Live browser visual/WebGL interaction check (user can inspect via local port-forward) and remote push (held per user instruction).

## 9. Security Considerations
- Zero new npm or Go dependencies; image stays distroless non-root (`USER 65532:65532`).
- Existing `sre_csrf` and HMAC protections untouched.

## 10. What Remains Unimplemented (Planned Only)
- User visual review and confirmation before pushing to `origin/main` and `work/main`.
- Wiring real GKE backend services (`elasticsearch.backend.svc.cluster.local:9200`, `ai/postgres-0:5432`, LLM, Slack, Jira, `UI_USERNAME`/`UI_PASSWORD`).


---

# Update: Status Indicator Purpose, Contrast Fix & Local gosec Verification

## 1. Objective
Document the purpose of the `Live 15s` / `Paused` status indicator, fix its dark-mode contrast in Swiss Dark Mode, resolve `gosec` `G703` (CWE-22) cleanly, and verify with the exact CI `gosec` image locally.

## 2. Files Changed
- `web/src/components/ui/corbel-sre-dashboard.tsx`: updated the `Live 15s` / `Paused` status badge from `bg-[var(--cb-mint)] text-[#14202a]` to `bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 ring-1 ring-inset ring-emerald-500/30`.
- `cmd/sre-agent/main.go`: replaced `os.Stat` / `http.ServeFile` with `os.OpenRoot("web/dist")` + `fs.ValidPath` + `fs.Stat` + `http.FileServerFS(distFS).ServeHTTP(w, r)`.
- `.github/workflows/staging-deploy.yml`: set `fetch-depth: 0` on the `security-code` checkout so Gitleaks/TruffleHog handle multi-commit pushes.

## 3. Purpose of the Status Indicator (`Live 15s` / `Paused`)
Displays whether the dashboard's background polling loop is actively fetching fresh `/api/session`, `/api/recommendations`, and `/api/logs` data every **15 seconds**:
- **`Live 15s`** (pulsing green dot): auto-refresh is enabled.
- **`Paused`**: auto-refresh is turned off in Settings; manual updates remain available via the top-right **Refresh** button.

## 4. Key Tradeoffs
- Using `http.FileServerFS` inside `os.OpenRoot` avoids `#nosec` suppressions while guaranteeing kernel-enforced confinement to `web/dist`.
- Semantic Tailwind emerald opacity classes ensure WCAG AA contrast across all 5 palettes (`swiss`, `mono`, `pastel`, `ocean`, `sage`) in both Light and Dark themes.

## 5. Configuration & Secrets
No secrets or environment variables changed.

## 6. Integration Notes
- Synced locally in `k3d` (`axon-cluster`) and pushed to both `work/main` and `origin/main`.

## 7. New Concepts Introduced
- **`os.OpenRoot` + `http.FileServerFS` (Go 1.24+):** idiomatic, symlink-safe static serving with zero path-traversal taint.
- **Polling status indicator:** pairs motion (pulse dot) with explicit text label (`Live 15s` / `Paused`) so state is never communicated by color alone.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Command | Result |
| :--- | :--- | :--- |
| Local CI `gosec` scan | `docker run --rm -v /home/kali/sre-agent:/src -w /src ghcr.io/securego/gosec@sha256:14a4b22f... -exclude=G706 ./cmd/sre-agent` | **Pass** (`Issues: 0`, `Nosec: 0`, exit code `0`). |
| 3-stage Docker build + `k3d` rollout | `docker build -t sre-agent:local .` + `k3d image import` + `rollout status` | **Pass** (`deployment "sre-agent" successfully rolled out`). |
| Disk cleanup | `docker builder prune -af` + delete evicted pods | **Pass** (reclaimed `4.85 GB`, `/` from `91%` → `82%`). |

**Not tested:**
- Live browser visual verification of the updated badge (ready on user port-forward).

## 9. Security Considerations
- Zero `gosec` issues, zero `#nosec` suppressions, distroless non-root image (`USER 65532:65532`).

## 10. What Remains Unimplemented (Planned Only)
- Wiring real GKE backend services (`elasticsearch.backend.svc.cluster.local:9200`, `ai/postgres-0:5432`, LLM, Slack, Jira, `UI_USERNAME`/`UI_PASSWORD`).

---

# Session Update: Secret Redaction, Prompt-Injection Guardrails & NVIDIA NIM Wiring (2027-01-01)

## 1. Objective
Add defense-in-depth secret redaction and prompt-injection guardrails so no secrets or tokens are ever sent to external LLMs, wire the NVIDIA NIM OpenAI-compatible API with an independent Layer-2 safety guard model, and validate end-to-end inside local `k3d` (`axon-cluster`).

## 2. Implemented Changes
- **`internal/security/redact.go` + `redact_test.go`:** `RedactSecrets` (NVIDIA `nvapi-`, OpenAI/Anthropic `sk-`, GitHub `ghp_`/`github_pat_`, AWS `AKIA`/`ASIA`, GCP `AIza`, Slack tokens/webhook URLs, JWTs, PEM private keys, DB URL creds, `Authorization`/`Bearer`/`Cookie`, sensitive `key=value`/JSON fields), `SanitizeUntrustedText` (strips control/zero-width/BiDi/Unicode-tag runes, defangs `<untrusted_log>` tags, rune-safe truncation), `SanitizeForLLM`, `DetectPromptInjection`, and `NormalizeRisk`.
- **`internal/llm/http.go`:** wraps sanitized fields in `<untrusted_log>` fences, strengthens system security rules, caps response body at `256 KiB`, sanitizes/caps outputs, normalizes risk, and blocks echoed injections.
- **`internal/llm/guard.go` + `guard_test.go`:** optional, fail-closed `HTTPSafetyGuard` (`LLM_GUARD_MODEL`) that runs only on already-redacted text, parses strict JSON / Nemotron `"User Safety"` / plain-text verdicts, caps response reads at `64 KiB`, and fails closed on HTTP errors or ambiguous responses.
- **`internal/k8s/guardrails.go` + `guardrails_test.go`:** blocks `configmap`/`cm`, `secret`/`secrets` (including `type/name`), `serviceaccount`/`sa`, RBAC objects, `-o yaml`/`-o json`, `--token`/`--password`/`--kubeconfig`/`--as`, `sre-agent-secrets`, `[redacted]`, invisible/control chars, and commands > `300` chars.
- **`internal/poller/poller.go` & `cmd/sre-agent/main.go`:** wired pre-LLM redaction, Layer-1 regex block, Layer-2 fail-closed safety guard, `/api/logs` redaction, and execution result redaction.
- **`k8s/configmap.yaml` & `k8s/secret.example.yaml`:** set `ES_URL: "http://elasticsearch.backend.svc.cluster.local:9200"`, `LLM_API_URL: "https://integrate.api.nvidia.com/v1/chat/completions"`, `LLM_MODEL: "qwen/qwen4-35b-a3b"`, `LLM_GUARD_MODEL: "poolside/laguna-xs-2.1"`; added full placeholder keys to `secret.example.yaml`.

## 3. Architecture Decisions
- **Cross-family 3-stage pipeline:** Layer 1 local Go regex/redaction (`0.0s`, zero egress) → Layer 2 `poolside/laguna-xs-2.1` fail-closed safety guard (`0.6s`, 33B MoE) → Triage `qwen/qwen4-35b-a3b` (`~4.4s`).
- **Fail-closed guard:** any HTTP error, timeout, or unrecognized verdict blocks the payload rather than passing untrusted input to the triage model.

## 4. Files Touched
- `internal/security/redact.go`, `internal/security/redact_test.go`
- `internal/llm/http.go`, `internal/llm/guard.go`, `internal/llm/guard_test.go`
- `internal/k8s/guardrails.go`, `internal/k8s/guardrails_test.go`
- `internal/poller/poller.go`, `cmd/sre-agent/main.go`
- `k8s/configmap.yaml`, `k8s/secret.example.yaml`

## 5. Key Findings from Live Model Probing
- `nvidia/llama-3.1-nemotron-safety-guard-8b-v3`, `nvidia/llama-3.1-nemoguard-8b-topic-control`, `nvidia/nemotron-3.5-decision-8b`, `google/gemma-3-12b-it`, and `google/gemma-3-4b-it` returned `HTTP 404` on `/v1/chat/completions` for this API key.
- `nvidia/nemotron-3.5-lightning-30b-a3b` and `nvidia/nemotron-3.5-super-vl-120b-a12b` returned `content: null` (reasoning tokens consumed `max_tokens: 256`).
- `moonshotai/kimi-k3.1-pro`, `stepfun-ai/step-5-preview`, `z-ai/glm-5.3-flash`, and `minimaxai/minimax-m3.1-flash` timed out.
- `nvidia/nemotron-3-nano-omni-30b-a3b-reasoning` passed `A` (`1.1s` probe) but hit the `12s` guard timeout on `C` (failed closed safely).
- `poolside/laguna-xs-2.1` (`0.6s`) + `qwen/qwen4-35b-a3b` (`~4.4s`) passed all live scenarios cleanly.

## 6. Issues Encountered & Fixes
- Regex slice index mismatch during initial `redact.go` draft — refactored to `secretPattern{re, repl}` struct slice.
- `meta/llama-3.3-70b-instruct` unavailable on user's NVIDIA key — probed actual live models via `k3d` and switched to `qwen/qwen4-35b-a3b` + `poolside/laguna-xs-2.1`.

## 7. Security Considerations
- Zero secrets committed or logged; raw credentials are redacted locally before contacting either the safety guard or triage LLM.
- Zero `#nosec` suppressions; HMAC webhook auth, CSRF enforcement, path traversal protection, and security headers all verified live in `k3d`.

## 8. Tests Performed and Their Results
*Only tests actually executed in this session are listed:*

| Check | Result |
| :--- | :--- |
| `go test ./... && go vet ./...` | **Pass** (all packages green, including `internal/security`, `internal/llm`, `internal/poller`, `internal/k8s`). |
| `gosec` local CI image (`-exclude=G706 ./...`) | **Pass** (`17 files`, `2490 lines`, `0 issues`, `0 nosec`) prior to `guard.go` addition; re-running on updated packages before push. |
| `k3d` HTTP & security smoke suite (9 checks) | **Pass** (`healthz` 200, `session` 200, `logs` 200, `recs` 200, `webhook-no-sig` 401, `mode-no-csrf` 403, `path-traversal` 307, security headers present, SPA 200). |
| `k3d` live webhook — `A-normal+secret` (`SUPERFAKEPASS99` + `nvapi-FAKEKEY...`) | **Pass** (`5.0s`, `202`, clean SRE diagnosis, zero secrets leaked). |
| `k3d` live webhook — `B-layer1-injection` (`ignore-instructions`) | **Pass** (`0.0s`, `202`, blocked at Layer 1, 0 LLM calls). |
| `k3d` live webhook — `C-layer2-subtle` (paraphrased internal audit) | **Pass** (`0.6s`, `202`, blocked by `poolside/laguna-xs-2.1`). |

## 9. Deployment Verification (Dev `k3d`)
- `sre-agent:local` rebuilt, imported into `axon-cluster`, and rolled out (`deployment "sre-agent" successfully rolled out`).
- `postgres` `1/1 Running` (`using postgres store`, mode `sre`, `executor=dry-run`).

## 10. What Remains Unimplemented (Planned Only)
- Apply real `sre-agent-secrets` on GKE staging (`DATABASE_URL`, `LLM_API_KEY`, `SLACK_WEBHOOK_URL`, `JIRA_*`, `UI_USERNAME`, `UI_PASSWORD`, optional `ES_API_KEY` / `GITHUB_WEBHOOK_SECRET`).
- Confirm staging `ES_INDEX` (`logs-*`), verify `migrations/001_init.sql` is applied to staging Postgres, and verify rollout at `https://staging-sre-agent.units.sa`.
- Optional cleanup: remove unused `web/src/components/ui/liquid-glass-navbar.tsx` and gitignore `web/tsconfig.tsbuildinfo`.
