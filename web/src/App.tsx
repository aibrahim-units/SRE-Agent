import { useEffect, useState } from "react";
import CorbelSREDashboard from "@/components/ui/corbel-sre-dashboard";
import LoginPage from "@/components/ui/login-page";

interface SessionState {
  loading: boolean;
  authRequired: boolean;
  authenticated: boolean;
  csrfToken: string;
}

export default function App() {
  const [session, setSession] = useState<SessionState>({
    loading: true,
    authRequired: false,
    authenticated: true,
    csrfToken: "",
  });

  useEffect(() => {
    let alive = true;
    fetch("/api/session", { credentials: "same-origin", cache: "no-store" })
      .then((res) => res.json())
      .then((data) => {
        if (!alive) return;
        setSession({
          loading: false,
          authRequired: Boolean(data?.auth_required),
          authenticated: Boolean(data?.authenticated),
          csrfToken: typeof data?.csrf_token === "string" ? data.csrf_token : "",
        });
      })
      .catch(() => {
        if (!alive) return;
        setSession((s) => ({ ...s, loading: false }));
      });
    return () => {
      alive = false;
    };
  }, []);

  if (session.loading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-[#0B1120] text-slate-400 text-sm">
        Initializing session…
      </div>
    );
  }

  if (session.authRequired && !session.authenticated) {
    return (
      <LoginPage
        csrfToken={session.csrfToken}
        onSuccess={(_username, nextCsrf) =>
          setSession((s) => ({
            ...s,
            authenticated: true,
            csrfToken: nextCsrf || s.csrfToken,
          }))
        }
      />
    );
  }

  return <CorbelSREDashboard />;
}
