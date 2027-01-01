import { useState, type FormEvent } from "react";
import { Eye, EyeOff, Lock, ShieldCheck, AlertCircle } from "lucide-react";
import RobotFaceLogo from "@/components/ui/robot-face-logo";

interface LoginPageProps {
  csrfToken: string;
  onSuccess: (username: string, nextCsrf?: string) => void;
}

export default function LoginPage({ csrfToken, onSuccess }: LoginPageProps) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (submitting) return;
    setError(null);
    setSubmitting(true);
    try {
      const res = await fetch("/api/login", {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/json",
          "X-CSRF-Token": csrfToken,
        },
        body: JSON.stringify({ username: username.trim(), password }),
      });
      const data = await res.json().catch(() => ({}));
      if (res.status === 429) {
        const retry = res.headers.get("Retry-After");
        setError(
          retry
            ? `Too many failed attempts. Try again in ${Math.ceil(Number(retry) / 60)} min.`
            : "Too many failed attempts. Please try again later."
        );
        return;
      }
      if (!res.ok || !data?.authenticated) {
        setError(data?.error || "Invalid username or password.");
        return;
      }
      onSuccess(data.username || username.trim(), data.csrf_token);
    } catch {
      setError("Unable to reach authentication server. Please try again.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div
      className="min-h-screen flex items-center justify-center px-4 py-12"
      style={{
        background:
          "radial-gradient(60% 45% at 50% 0%, rgba(37,99,235,0.14), transparent 70%), #0B1120",
        fontFamily: "'IBM Plex Sans', system-ui, -apple-system, sans-serif",
      }}
    >
      <div className="w-full max-w-[400px]">
        <div className="rounded-[14px] border border-[#1F2937] bg-[#111827] p-7 shadow-2xl shadow-black/50">
          <div className="flex items-center gap-3 mb-6">
            <RobotFaceLogo />
            <div>
              <h1 className="text-[19px] font-semibold tracking-tight text-slate-100 leading-tight">
                SRE Agent
              </h1>
              <p className="text-[12px] text-slate-400">
                GKE + EFK Control Room
              </p>
            </div>
          </div>

          <div className="mb-5">
            <h2 className="text-[15px] font-semibold text-slate-100">
              Sign in to continue
            </h2>
            <p className="text-[12.5px] text-slate-400 mt-1">
              Protected by server-side opaque sessions and brute-force lockout.
            </p>
          </div>

          {error && (
            <div
              role="alert"
              className="mb-4 flex items-start gap-2.5 rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2.5 text-[12.5px] text-red-300"
            >
              <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
              <span>{error}</span>
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label
                htmlFor="login-username"
                className="block text-[12px] font-medium text-slate-300 mb-1.5"
              >
                Username
              </label>
              <input
                id="login-username"
                type="text"
                autoComplete="username"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="admin"
                className="w-full h-10 rounded-lg border border-[#2A3548] bg-[#0B1120] px-3 text-[14px] text-slate-100 placeholder:text-slate-500 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/25 transition"
              />
            </div>

            <div>
              <label
                htmlFor="login-password"
                className="block text-[12px] font-medium text-slate-300 mb-1.5"
              >
                Password
              </label>
              <div className="relative">
                <input
                  id="login-password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="current-password"
                  required
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="Enter password"
                  className="w-full h-10 rounded-lg border border-[#2A3548] bg-[#0B1120] pl-3 pr-10 text-[14px] text-slate-100 placeholder:text-slate-500 outline-none focus:border-blue-500 focus:ring-2 focus:ring-blue-500/25 transition"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((v) => !v)}
                  aria-label={showPassword ? "Hide password" : "Show password"}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-200 p-1 transition"
                >
                  {showPassword ? (
                    <EyeOff className="h-4 w-4" />
                  ) : (
                    <Eye className="h-4 w-4" />
                  )}
                </button>
              </div>
            </div>

            <button
              type="submit"
              disabled={submitting || !username.trim() || !password}
              className="w-full h-10 rounded-lg bg-blue-600 hover:bg-blue-500 disabled:opacity-50 disabled:cursor-not-allowed text-white text-[13.5px] font-semibold flex items-center justify-center gap-2 transition active:scale-[0.98]"
            >
              <Lock className="h-4 w-4" />
              {submitting ? "Verifying…" : "Sign In"}
            </button>
          </form>

          <div
            className="mt-5 pt-4 border-t border-[#1F2937] flex items-center justify-between text-[11px] text-slate-400"
            style={{ fontFamily: "'JetBrains Mono', ui-monospace, monospace" }}
          >
            <span className="inline-flex items-center gap-1.5 text-emerald-400">
              <ShieldCheck className="h-3.5 w-3.5" />
              HttpOnly · Strict
            </span>
            <span>CSRF · Rate-Limited</span>
          </div>
        </div>
      </div>
    </div>
  );
}
