import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Activity,
  AlertTriangle,
  Check,
  CheckCircle2,
  ClipboardCopy,
  Clock,
  Moon,
  RefreshCw,
  Search,
  ShieldAlert,
  ShieldCheck,
  Sun,
  Terminal,
  Ticket,
  XCircle,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";

interface Recommendation {
  id: string;
  log_id: string;
  namespace: string;
  pod: string;
  issue: string;
  suggestion: string;
  command: string;
  risk: "low" | "medium" | "high" | string;
  status: "pending" | "approved" | "rejected" | string;
  execution_result?: string;
  updated_at: string;
}

interface LogEntry {
  id: string;
  timestamp: string;
  namespace: string;
  pod: string;
  level: string;
  message: string;
}

interface SessionInfo {
  csrf_token: string;
  mode: "ticket" | "sre" | string;
  executor: "dry-run" | "live" | string;
}

interface ToastMessage {
  id: number;
  kind: "success" | "error";
  text: string;
}

function riskBadgeVariant(risk: string): "high" | "medium" | "low" | "outline" {
  if (risk === "high") return "high";
  if (risk === "medium") return "medium";
  if (risk === "low") return "low";
  return "outline";
}

function statusBadgeVariant(status: string): "pending" | "approved" | "rejected" | "outline" {
  if (status === "pending") return "pending";
  if (status === "approved") return "approved";
  if (status === "rejected") return "rejected";
  return "outline";
}

function formatTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString();
}

export default function App() {
  const [dark, setDark] = useState<boolean>(() => {
    try {
      return localStorage.getItem("sre-theme") === "dark";
    } catch {
      return false;
    }
  });
  const [session, setSession] = useState<SessionInfo>({
    csrf_token: "",
    mode: "ticket",
    executor: "dry-run",
  });
  const [items, setItems] = useState<Recommendation[]>([]);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [toast, setToast] = useState<ToastMessage | null>(null);

  const [activeTab, setActiveTab] = useState<"queue" | "logs">("queue");
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<"all" | "pending" | "approved" | "rejected">("all");
  const [riskFilter, setRiskFilter] = useState<"all" | "high" | "medium" | "low">("all");

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    try {
      localStorage.setItem("sre-theme", dark ? "dark" : "light");
    } catch {
      // ignore storage errors
    }
  }, [dark]);

  const showToast = useCallback((kind: "success" | "error", text: string) => {
    const id = Date.now();
    setToast({ id, kind, text });
    window.setTimeout(() => {
      setToast((prev) => (prev?.id === id ? null : prev));
    }, 3500);
  }, []);

  const loadData = useCallback(async (isManual = false) => {
    if (isManual) setRefreshing(true);
    try {
      const [sessRes, recRes, logsRes] = await Promise.all([
        fetch("/api/session", { credentials: "same-origin" }),
        fetch("/api/recommendations", { credentials: "same-origin" }),
        fetch("/api/logs", { credentials: "same-origin" }),
      ]);
      if (sessRes.ok) {
        const s = (await sessRes.json()) as SessionInfo;
        setSession(s);
      }
      if (recRes.ok) {
        const data = (await recRes.json()) as Recommendation[] | null;
        setItems(Array.isArray(data) ? data : []);
      }
      if (logsRes.ok) {
        const data = (await logsRes.json()) as LogEntry[] | null;
        setLogs(Array.isArray(data) ? data : []);
      }
    } catch {
      showToast("error", "Failed to reach SRE Agent API.");
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, [showToast]);

  useEffect(() => {
    void loadData(false);
  }, [loadData]);

  useEffect(() => {
    if (!autoRefresh) return;
    const timer = window.setInterval(() => {
      void loadData(false);
    }, 15000);
    return () => window.clearInterval(timer);
  }, [autoRefresh, loadData]);

  const postAction = async (path: string, extra: Record<string, string>, key: string, successMsg: string) => {
    setBusyKey(key);
    try {
      const form = new URLSearchParams({ csrf_token: session.csrf_token, ...extra });
      const res = await fetch(path, {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/x-www-form-urlencoded",
          "X-Requested-With": "fetch",
        },
        body: form.toString(),
      });
      if (!res.ok) {
        const msg = (await res.text()).trim() || `Request failed (${res.status})`;
        showToast("error", msg);
        return;
      }
      showToast("success", successMsg);
      await loadData(false);
    } catch {
      showToast("error", "Network error while sending action.");
    } finally {
      setBusyKey(null);
    }
  };

  const handleCopy = async (id: string, cmd: string) => {
    try {
      await navigator.clipboard.writeText(cmd);
      setCopiedId(id);
      window.setTimeout(() => setCopiedId((prev) => (prev === id ? null : prev)), 1500);
    } catch {
      showToast("error", "Could not copy command to clipboard.");
    }
  };

  const stats = useMemo(() => {
    const pending = items.filter((i) => i.status === "pending").length;
    const approved = items.filter((i) => i.status === "approved").length;
    const rejected = items.filter((i) => i.status === "rejected").length;
    return { total: items.length, pending, approved, rejected };
  }, [items]);

  const filteredItems = useMemo(() => {
    const q = query.trim().toLowerCase();
    return items.filter((item) => {
      if (statusFilter !== "all" && item.status !== statusFilter) return false;
      if (riskFilter !== "all" && item.risk !== riskFilter) return false;
      if (!q) return true;
      return (
        item.namespace.toLowerCase().includes(q) ||
        item.pod.toLowerCase().includes(q) ||
        item.issue.toLowerCase().includes(q) ||
        item.suggestion.toLowerCase().includes(q) ||
        item.command.toLowerCase().includes(q)
      );
    });
  }, [items, query, statusFilter, riskFilter]);

  const filteredLogs = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return logs;
    return logs.filter(
      (l) =>
        l.namespace.toLowerCase().includes(q) ||
        l.pod.toLowerCase().includes(q) ||
        l.level.toLowerCase().includes(q) ||
        l.message.toLowerCase().includes(q)
    );
  }, [logs, query]);

  const isTicketMode = session.mode !== "sre";
  const nextMode = isTicketMode ? "sre" : "ticket";

  return (
    <div className="min-h-screen bg-background">
      {/* Top Navbar */}
      <header className="sticky top-0 z-30 border-b bg-background/95 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-primary text-primary-foreground">
              <Activity className="h-5 w-5" />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <h1 className="text-base font-semibold tracking-tight sm:text-lg">
                  GKE + EFK SRE Agent
                </h1>
                <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/10 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:text-emerald-400">
                  <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                  Live
                </span>
              </div>
              <p className="text-xs text-muted-foreground">
                Human-in-the-loop incident triage &amp; remediation
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Badge variant={isTicketMode ? "secondary" : "violet"} className="gap-1.5 py-1">
              {isTicketMode ? <Ticket className="h-3.5 w-3.5" /> : <ShieldAlert className="h-3.5 w-3.5" />}
              {isTicketMode ? "Ticket Mode (DevOps)" : "SRE Mode (On-Call)"}
            </Badge>
            <Badge variant="outline" className="py-1 font-mono text-[11px]">
              executor: {session.executor}
            </Badge>
            <Button
              variant={isTicketMode ? "violet" : "outline"}
              size="sm"
              disabled={busyKey === "mode"}
              onClick={() =>
                void postAction(
                  "/mode",
                  { mode: nextMode },
                  "mode",
                  `Switched to ${nextMode.toUpperCase()} mode.`
                )
              }
            >
              {isTicketMode ? "Switch to SRE Mode" : "Switch to Ticket Mode"}
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={() => setAutoRefresh((v) => !v)}
              title="Toggle 15s auto-refresh"
            >
              <Clock className={`h-3.5 w-3.5 ${autoRefresh ? "text-emerald-500" : "text-muted-foreground"}`} />
              {autoRefresh ? "Auto" : "Paused"}
            </Button>
            <Button
              variant="outline"
              size="icon"
              onClick={() => void loadData(true)}
              aria-label="Refresh"
            >
              <RefreshCw className={`h-4 w-4 ${refreshing ? "animate-spin" : ""}`} />
            </Button>
            <Button
              variant="outline"
              size="icon"
              onClick={() => setDark((d) => !d)}
              aria-label="Toggle theme"
            >
              {dark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </Button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl space-y-6 px-4 py-6 sm:px-6">
        {/* Mode banner */}
        <div
          className={`flex flex-wrap items-center justify-between gap-2 rounded-lg border px-4 py-3 text-sm ${
            isTicketMode
              ? "border-blue-200 bg-blue-50/70 text-blue-900 dark:border-blue-900/60 dark:bg-blue-950/30 dark:text-blue-200"
              : "border-violet-200 bg-violet-50/70 text-violet-900 dark:border-violet-900/60 dark:bg-violet-950/30 dark:text-violet-200"
          }`}
        >
          <div className="flex items-center gap-2">
            {isTicketMode ? <ShieldCheck className="h-4 w-4 shrink-0" /> : <AlertTriangle className="h-4 w-4 shrink-0" />}
            <span>
              {isTicketMode
                ? "Manual DevOps mode active — remediation execution is paused. Create Jira tickets to hand off issues to developers."
                : "On-Call / Vacation SRE mode active — approved commands pass through guardrails and run via the configured executor."}
            </span>
          </div>
        </div>

        {/* KPI Cards */}
        <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>Total Incidents</CardDescription>
              <CardTitle className="text-3xl font-bold">{stats.total}</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-xs text-muted-foreground">Tracked recommendations</p>
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>Pending Review</CardDescription>
              <CardTitle className="text-3xl font-bold text-amber-600 dark:text-amber-400">
                {stats.pending}
              </CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-xs text-muted-foreground">Waiting for human decision</p>
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>Approved</CardDescription>
              <CardTitle className="text-3xl font-bold text-emerald-600 dark:text-emerald-400">
                {stats.approved}
              </CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-xs text-muted-foreground">Executed ({session.executor})</p>
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>Rejected</CardDescription>
              <CardTitle className="text-3xl font-bold text-red-600 dark:text-red-400">
                {stats.rejected}
              </CardTitle>
            </CardHeader>
            <CardContent>
              <p className="text-xs text-muted-foreground">Blocked or declined</p>
            </CardContent>
          </Card>
        </div>

        {/* View Tabs + Search & Filters */}
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="inline-flex w-fit rounded-md border bg-muted p-1">
            <button
              type="button"
              onClick={() => setActiveTab("queue")}
              className={`rounded px-3 py-1.5 text-sm font-medium transition-colors ${
                activeTab === "queue"
                  ? "bg-background text-foreground shadow-sm"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              Approval Queue ({items.length})
            </button>
            <button
              type="button"
              onClick={() => setActiveTab("logs")}
              className={`rounded px-3 py-1.5 text-sm font-medium transition-colors ${
                activeTab === "logs"
                  ? "bg-background text-foreground shadow-sm"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              Recent EFK Logs ({logs.length})
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative w-full sm:w-64">
              <Search className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Search pod, namespace, issue..."
                className="pl-8"
              />
            </div>

            {activeTab === "queue" && (
              <>
                <select
                  aria-label="Filter by status"
                  value={statusFilter}
                  onChange={(e) => setStatusFilter(e.target.value as typeof statusFilter)}
                  className="h-9 rounded-md border border-input bg-background px-3 text-sm focus:outline-none focus:ring-2 focus:ring-ring"
                >
                  <option value="all">All statuses</option>
                  <option value="pending">Pending</option>
                  <option value="approved">Approved</option>
                  <option value="rejected">Rejected</option>
                </select>
                <select
                  aria-label="Filter by risk"
                  value={riskFilter}
                  onChange={(e) => setRiskFilter(e.target.value as typeof riskFilter)}
                  className="h-9 rounded-md border border-input bg-background px-3 text-sm focus:outline-none focus:ring-2 focus:ring-ring"
                >
                  <option value="all">All risks</option>
                  <option value="high">High risk</option>
                  <option value="medium">Medium risk</option>
                  <option value="low">Low risk</option>
                </select>
              </>
            )}
          </div>
        </div>

        {/* Main Content */}
        {loading ? (
          <div className="space-y-4">
            {[1, 2, 3].map((n) => (
              <Card key={n} className="animate-pulse p-6">
                <div className="h-4 w-48 rounded bg-muted" />
                <div className="mt-3 h-4 w-full rounded bg-muted" />
                <div className="mt-2 h-8 w-3/4 rounded bg-muted" />
              </Card>
            ))}
          </div>
        ) : activeTab === "queue" ? (
          filteredItems.length === 0 ? (
            <Card className="p-10 text-center">
              <p className="text-sm font-medium">No matching recommendations</p>
              <p className="mt-1 text-xs text-muted-foreground">
                Try clearing your search or filters.
              </p>
            </Card>
          ) : (
            <div className="space-y-4">
              {filteredItems.map((rec) => (
                <Card key={rec.id} className="transition-shadow hover:shadow-md">
                  <CardHeader className="pb-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <Badge variant="outline" className="font-mono text-xs">
                          {rec.namespace}
                        </Badge>
                        <span className="font-mono text-sm font-medium">{rec.pod}</span>
                      </div>
                      <div className="flex items-center gap-2">
                        <Badge variant={riskBadgeVariant(rec.risk)}>
                          risk: {rec.risk}
                        </Badge>
                        <Badge variant={statusBadgeVariant(rec.status)} className="uppercase">
                          {rec.status}
                        </Badge>
                      </div>
                    </div>
                  </CardHeader>

                  <CardContent className="space-y-3">
                    <div className="space-y-1">
                      <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                        Issue
                      </p>
                      <p className="text-sm font-medium">{rec.issue}</p>
                    </div>

                    <div className="space-y-1">
                      <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                        Suggested Fix
                      </p>
                      <p className="text-sm text-muted-foreground">{rec.suggestion}</p>
                    </div>

                    <div className="flex items-center justify-between gap-2 rounded-md border bg-muted/60 px-3 py-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <Terminal className="h-4 w-4 shrink-0 text-muted-foreground" />
                        <code className="truncate font-mono text-xs sm:text-[13px]">
                          {rec.command}
                        </code>
                      </div>
                      <Button
                        variant="ghost"
                        size="sm"
                        className="shrink-0"
                        onClick={() => void handleCopy(rec.id, rec.command)}
                      >
                        {copiedId === rec.id ? (
                          <>
                            <Check className="h-3.5 w-3.5 text-emerald-500" />
                            Copied
                          </>
                        ) : (
                          <>
                            <ClipboardCopy className="h-3.5 w-3.5" />
                            Copy
                          </>
                        )}
                      </Button>
                    </div>

                    {rec.execution_result && (
                      <div className="rounded-md border bg-muted/40 px-3 py-2 text-xs">
                        <span className="font-semibold">Result: </span>
                        <span className="font-mono">{rec.execution_result}</span>
                      </div>
                    )}
                  </CardContent>

                  <CardFooter className="flex flex-wrap items-center justify-between gap-3 border-t pt-4">
                    <span className="text-xs text-muted-foreground">
                      Updated {formatTime(rec.updated_at)}
                    </span>

                    {rec.status === "pending" && (
                      <div className="flex flex-wrap items-center gap-2">
                        <Button
                          variant="success"
                          size="sm"
                          disabled={isTicketMode || busyKey === `${rec.id}:approve`}
                          title={
                            isTicketMode
                              ? "Switch to SRE Mode to approve and execute fixes"
                              : "Approve and execute via guardrails"
                          }
                          onClick={() =>
                            void postAction(
                              `/recommendations/${rec.id}/approve`,
                              {},
                              `${rec.id}:approve`,
                              `Approved ${rec.id}.`
                            )
                          }
                        >
                          <CheckCircle2 className="h-4 w-4" />
                          Approve
                        </Button>
                        <Button
                          variant="destructive"
                          size="sm"
                          disabled={busyKey === `${rec.id}:reject`}
                          onClick={() =>
                            void postAction(
                              `/recommendations/${rec.id}/reject`,
                              {},
                              `${rec.id}:reject`,
                              `Rejected ${rec.id}.`
                            )
                          }
                        >
                          <XCircle className="h-4 w-4" />
                          Reject
                        </Button>
                        <Button
                          variant="info"
                          size="sm"
                          disabled={busyKey === `${rec.id}:jira`}
                          onClick={() =>
                            void postAction(
                              `/recommendations/${rec.id}/jira`,
                              {},
                              `${rec.id}:jira`,
                              `Created Jira ticket for ${rec.id}.`
                            )
                          }
                        >
                          <Ticket className="h-4 w-4" />
                          Create Jira Ticket
                        </Button>
                      </div>
                    )}
                  </CardFooter>
                </Card>
              ))}
            </div>
          )
        ) : (
          <Card>
            <CardContent className="p-0">
              {filteredLogs.length === 0 ? (
                <p className="p-8 text-center text-sm text-muted-foreground">
                  No log entries found.
                </p>
              ) : (
                <div className="divide-y">
                  {filteredLogs.map((log) => (
                    <div key={log.id} className="space-y-1 p-4">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <Badge variant={log.level === "ERROR" ? "high" : "medium"}>
                            {log.level}
                          </Badge>
                          <span className="font-mono text-xs text-muted-foreground">
                            {log.namespace}/{log.pod}
                          </span>
                        </div>
                        <span className="text-xs text-muted-foreground">
                          {formatTime(log.timestamp)}
                        </span>
                      </div>
                      <p className="font-mono text-xs sm:text-sm">{log.message}</p>
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>
        )}
      </main>

      {/* Toast Notification */}
      {toast && (
        <div
          role="status"
          className={`fixed bottom-5 right-5 z-50 flex items-center gap-2 rounded-lg border px-4 py-3 text-sm font-medium shadow-lg ${
            toast.kind === "success"
              ? "border-emerald-200 bg-emerald-50 text-emerald-900 dark:border-emerald-900 dark:bg-emerald-950 dark:text-emerald-200"
              : "border-red-200 bg-red-50 text-red-900 dark:border-red-900 dark:bg-red-950 dark:text-red-200"
          }`}
        >
          {toast.kind === "success" ? (
            <CheckCircle2 className="h-4 w-4 text-emerald-600" />
          ) : (
            <XCircle className="h-4 w-4 text-red-600" />
          )}
          <span>{toast.text}</span>
        </div>
      )}
    </div>
  );
}
