import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import {
  AnimatePresence,
  MotionConfig,
  animate,
  motion,
  useMotionValue,
  useMotionValueEvent,
  useReducedMotion,
  useTransform,
} from "motion/react";
import {
  Activity,
  Check,
  CheckCircle2,
  ClipboardCopy,
  Clock,
  LayoutGrid,
  Moon,
  RefreshCw,
  ScrollText,
  Search,
  Settings,
  ShieldAlert,
  ShieldCheck,
  Sun,
  Terminal,
  Ticket,
  X,
  XCircle,
  type LucideIcon,
} from "lucide-react";

export type CorbelPalette = "swiss" | "mono" | "pastel" | "ocean" | "sage";
export type CorbelTheme = "light" | "dark";
type View = "dashboard" | "queue" | "logs" | "settings";
type StatusFilter = "all" | "pending" | "approved" | "rejected";
type RiskFilter = "all" | "high" | "medium" | "low";

export interface Recommendation {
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

export interface LogEntry {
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

const EXPO: [number, number, number, number] = [0.16, 1, 0.3, 1];
const IN_OUT: [number, number, number, number] = [0.65, 0, 0.35, 1];
const CALM: [number, number, number, number] = [0.22, 1, 0.36, 1];

const PALETTE_OPTS: { id: CorbelPalette; label: string; sw: string[] }[] = [
  { id: "swiss", label: "Swiss", sw: ["#0b1120", "#2563eb", "#ea580c", "#e2e8f0"] },
  { id: "mono", label: "Mono", sw: ["#121212", "#ffffff", "#e2e2de", "#a6a6a1"] },
  { id: "pastel", label: "Pastel", sw: ["#a9d2f1", "#a7e1ca", "#f1e08f", "#f6b4a3"] },
  { id: "ocean", label: "Ocean", sw: ["#173f5f", "#9fcbef", "#9fdce0", "#8fc6d6"] },
  { id: "sage", label: "Sage", sw: ["#234a3a", "#bfe0c4", "#ece2a8", "#e9c9a7"] },
];

const STATUS_DOT: Record<string, string> = {
  pending: "var(--cb-warn)",
  approved: "var(--cb-up)",
  rejected: "var(--cb-down)",
};

const RISK_DOT: Record<string, string> = {
  high: "var(--cb-down)",
  medium: "var(--cb-warn)",
  low: "var(--cb-up)",
};

const CORBEL_STYLE = `
.cb{
  --cb-bg:#e6ecef;--cb-mesh-a:#bcd9f2;--cb-mesh-b:#bfe6d6;--cb-mesh-c:#f6cfc7;
  --cb-glass:rgba(255,255,255,.55);--cb-glass-2:rgba(255,255,255,.7);--cb-glass-3:rgba(255,255,255,.9);--cb-rim:rgba(255,255,255,.82);
  --cb-float:#fbfcfd;--cb-surface:#fbfcfd;--cb-surface-2:rgba(255,255,255,.55);
  --cb-well:rgba(20,32,42,.06);--cb-line:rgba(20,32,42,.09);--cb-line-2:rgba(20,32,42,.16);
  --cb-shadow:0 1px 0 rgba(255,255,255,.7) inset,0 24px 48px -30px rgba(28,60,82,.3);
  --cb-shadow-pop:0 24px 60px -18px rgba(20,40,56,.34),0 2px 6px rgba(20,40,56,.08);
  --cb-text:#14202a;--cb-muted:#4c5a65;--cb-faint:#5f6d78;
  --cb-primary:#2a6f9a;--cb-primary-2:#8ec3ea;--cb-primary-ink:#1d5578;--cb-primary-soft:#d6e8f5;
  --cb-pill:#14202a;--cb-on-pill:#f3f7f8;--cb-dock:#14202a;--cb-on-dock:#f3f7f8;
  --cb-sky:#a9d2f1;--cb-mint:#a7e1ca;--cb-coral:#f6b4a3;--cb-lemon:#f1e08f;
  --cb-ocean:#1f4d6a;--cb-oc-1:#a9d2f1;--cb-oc-2:#a7e1ca;--cb-oc-3:#f1e08f;
  --cb-c1:#2a6f9a;--cb-c2:#8ec3ea;--cb-c3:#2f9a7e;--cb-c4:#df7659;--cb-c5:#cf9426;
  --cb-up:#22735c;--cb-up-soft:#d5eee4;--cb-down:#b1412a;--cb-down-soft:#f8e1da;
  --cb-warn:#85580a;--cb-warn-soft:#f5ead2;
  color-scheme:light;color:var(--cb-text);background:var(--cb-bg);
  font-family:'IBM Plex Sans','Inter','Segoe UI',ui-sans-serif,system-ui,-apple-system,sans-serif;
  font-size:14px;font-weight:500;line-height:1.45;font-variant-numeric:tabular-nums;-webkit-font-smoothing:antialiased;
}
.cb code,.cb pre,.cb .font-mono{font-family:'JetBrains Mono',ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,monospace}
.cb[data-palette="swiss"]{
  --cb-bg:#f8fafc;--cb-mesh-a:transparent;--cb-mesh-b:transparent;--cb-mesh-c:transparent;
  --cb-glass:#ffffff;--cb-glass-2:#f1f5f9;--cb-glass-3:#ffffff;--cb-rim:#e2e8f0;
  --cb-float:#ffffff;--cb-surface:#ffffff;--cb-surface-2:#f1f5f9;
  --cb-well:#e9eff8;--cb-line:#e2e8f0;--cb-line-2:#cbd5e1;
  --cb-shadow:0 1px 2px rgba(15,23,42,.04);
  --cb-shadow-pop:0 20px 50px -16px rgba(15,23,42,.22),0 0 0 1px #e2e8f0;
  --cb-text:#1e293b;--cb-muted:#475569;--cb-faint:#64748b;
  --cb-primary:#2563eb;--cb-primary-2:#60a5fa;--cb-primary-ink:#1d4ed8;--cb-primary-soft:#dbeafe;
  --cb-pill:#0f172a;--cb-on-pill:#f8fafc;--cb-dock:#0f172a;--cb-on-dock:#f8fafc;
  --cb-sky:#e0ecff;--cb-mint:#dcfce7;--cb-lemon:#fef3c7;--cb-coral:#fee2e2;
  --cb-ocean:#0f172a;--cb-oc-1:#3b82f6;--cb-oc-2:#ea580c;--cb-oc-3:#ffffff;
  --cb-c1:#2563eb;--cb-c2:#60a5fa;--cb-c3:#16a34a;--cb-c4:#ea580c;--cb-c5:#d97706;
  --cb-armed:#ea580c;
}
.cb[data-palette="swiss"][data-theme="dark"]{
  --cb-bg:#0b1120;--cb-mesh-a:transparent;--cb-mesh-b:transparent;--cb-mesh-c:transparent;
  --cb-glass:#111827;--cb-glass-2:#1e293b;--cb-glass-3:#1e293b;--cb-rim:#1f2937;
  --cb-float:#111827;--cb-surface:#111827;--cb-surface-2:#1e293b;
  --cb-well:#1e293b;--cb-line:#1f2937;--cb-line-2:#334155;
  --cb-shadow:0 1px 2px rgba(0,0,0,.35);
  --cb-shadow-pop:0 24px 60px -16px rgba(0,0,0,.7),0 0 0 1px #1f2937;
  --cb-text:#f1f5f9;--cb-muted:#94a3b8;--cb-faint:#7c8ca3;
  --cb-primary:#3b82f6;--cb-primary-2:#60a5fa;--cb-primary-ink:#93c5fd;--cb-primary-soft:rgba(59,130,246,.16);
  --cb-pill:#2563eb;--cb-on-pill:#ffffff;--cb-dock:#111827;--cb-on-dock:#f1f5f9;
  --cb-sky:#172554;--cb-mint:#052e16;--cb-lemon:#451a03;--cb-coral:#450a0a;
  --cb-ocean:#111827;--cb-oc-1:#3b82f6;--cb-oc-2:#f97316;--cb-oc-3:#f1f5f9;
  --cb-armed:#f97316;
}
.cb[data-palette="swiss"] .cb-pane,.cb[data-palette="swiss"] .cb-tile,.cb[data-palette="swiss"] .cb-ocean{border-radius:14px;backdrop-filter:none}
.cb[data-palette="swiss"][data-theme="dark"] .cb-tile{
  --cb-text:#f1f5f9;--cb-muted:#cbd5e1;--cb-faint:#94a3b8;
  --cb-well:rgba(255,255,255,.08);--cb-line:rgba(255,255,255,.12);--cb-line-2:rgba(255,255,255,.2);
  border:1px solid rgba(255,255,255,.08);
}
.cb[data-palette="swiss"] .cb-pane{border:1px solid var(--cb-rim);box-shadow:var(--cb-shadow)}
.cb[data-palette="swiss"] .cb-ocean{border:1px solid var(--cb-rim)}
.cb[data-palette="swiss"] .cb-mesh{display:none}
.cb[data-theme="dark"]{
  --cb-bg:#0c1216;--cb-mesh-a:rgba(70,140,200,.32);--cb-mesh-b:rgba(46,160,128,.24);--cb-mesh-c:rgba(230,120,95,.15);
  --cb-glass:rgba(255,255,255,.05);--cb-glass-2:rgba(255,255,255,.085);--cb-glass-3:#1d272e;--cb-rim:rgba(255,255,255,.075);
  --cb-float:#1a242b;--cb-surface:#172129;--cb-surface-2:rgba(255,255,255,.06);
  --cb-well:rgba(255,255,255,.065);--cb-line:rgba(255,255,255,.085);--cb-line-2:rgba(255,255,255,.16);
  --cb-shadow:0 1px 0 rgba(255,255,255,.05) inset,0 24px 48px -30px rgba(0,0,0,.7);
  --cb-shadow-pop:0 24px 60px -18px rgba(0,0,0,.7),0 0 0 1px rgba(255,255,255,.08);
  --cb-text:#e8eef1;--cb-muted:#a7b3bb;--cb-faint:#8d9aa3;
  --cb-primary:#79b6e3;--cb-primary-2:#a9d2f1;--cb-primary-ink:#a9d2f1;--cb-primary-soft:rgba(121,182,227,.15);
  --cb-pill:#e8eef1;--cb-on-pill:#0f171c;--cb-dock:rgba(255,255,255,.08);--cb-on-dock:#e8eef1;--cb-ocean:#24597a;
  --cb-c1:#79b6e3;--cb-c2:#b8daf3;--cb-c3:#5fcaa8;--cb-c4:#f09a82;--cb-c5:#e7b552;
  --cb-up:#6fd3b0;--cb-up-soft:rgba(111,211,176,.13);--cb-down:#f2937c;--cb-down-soft:rgba(242,147,124,.13);
  --cb-warn:#e8bd62;--cb-warn-soft:rgba(232,189,98,.13);
  color-scheme:dark;
}
.cb[data-palette="mono"]{
  --cb-bg:#efefed;--cb-mesh-a:#e1e1de;--cb-mesh-b:#f9f9f7;--cb-mesh-c:#e6e6e3;
  --cb-glass:rgba(255,255,255,.68);--cb-glass-2:rgba(255,255,255,.82);--cb-glass-3:rgba(255,255,255,.96);--cb-rim:rgba(255,255,255,.92);
  --cb-float:#fcfcfb;--cb-surface:#fcfcfb;
  --cb-well:rgba(17,17,17,.06);--cb-line:rgba(17,17,17,.09);--cb-line-2:rgba(17,17,17,.17);
  --cb-shadow:0 1px 0 rgba(255,255,255,.8) inset,0 22px 44px -30px rgba(0,0,0,.22);
  --cb-text:#121212;--cb-muted:#4f4f4c;--cb-faint:#636360;
  --cb-primary:#121212;--cb-primary-2:#a3a39e;--cb-primary-ink:#121212;--cb-primary-soft:#e4e4e1;
  --cb-pill:#121212;--cb-on-pill:#f6f6f4;--cb-dock:#121212;--cb-on-dock:#f6f6f4;
  --cb-sky:#121212;--cb-mint:#ffffff;--cb-lemon:#e2e2de;--cb-coral:#d2d2cd;
  --cb-ocean:#121212;--cb-oc-1:#ffffff;--cb-oc-2:#8e8e89;--cb-oc-3:#cfcfca;
  --cb-c1:#121212;--cb-c2:#b4b4af;--cb-c3:#6a6a66;--cb-c4:#8e8e89;--cb-c5:#c8c8c3;
}
.cb[data-palette="mono"][data-theme="dark"]{
  --cb-bg:#0b0b0b;--cb-mesh-a:rgba(255,255,255,.05);--cb-mesh-b:rgba(255,255,255,.025);--cb-mesh-c:rgba(255,255,255,.035);
  --cb-glass:rgba(255,255,255,.045);--cb-glass-2:rgba(255,255,255,.08);--cb-glass-3:#202020;--cb-rim:rgba(255,255,255,.075);
  --cb-float:#1a1a1a;--cb-surface:#161616;
  --cb-well:rgba(255,255,255,.065);--cb-line:rgba(255,255,255,.085);--cb-line-2:rgba(255,255,255,.16);
  --cb-shadow:0 1px 0 rgba(255,255,255,.05) inset,0 24px 48px -30px rgba(0,0,0,.8);
  --cb-text:#ededeb;--cb-muted:#a9a9a5;--cb-faint:#8e8e8a;
  --cb-primary:#ededeb;--cb-primary-2:#6c6c68;--cb-primary-ink:#ffffff;--cb-primary-soft:rgba(255,255,255,.1);
  --cb-pill:#ededeb;--cb-on-pill:#111111;--cb-dock:rgba(255,255,255,.08);--cb-on-dock:#ededeb;
  --cb-sky:#f0f0ee;--cb-mint:#d6d6d2;--cb-lemon:#c2c2bd;--cb-coral:#ababa6;--cb-ocean:#222222;
  --cb-c1:#ededeb;--cb-c2:#6c6c68;--cb-c3:#a9a9a5;--cb-c4:#8e8e8a;--cb-c5:#c4c4bf;
}
.cb[data-palette="ocean"]{
  --cb-bg:#e4ebf0;--cb-mesh-a:#b4d3ef;--cb-mesh-b:#b6e2e6;--cb-mesh-c:#cfe0f3;
  --cb-sky:#9fcbef;--cb-mint:#9fdce0;--cb-lemon:#cfe3f5;--cb-coral:#8fc6d6;
  --cb-ocean:#173f5f;--cb-oc-1:#9fcbef;--cb-oc-2:#9fdce0;--cb-oc-3:#ffffff;
}
.cb[data-palette="ocean"][data-theme="dark"]{
  --cb-bg:#0a1118;--cb-mesh-a:rgba(60,130,200,.34);--cb-mesh-b:rgba(40,160,170,.24);--cb-mesh-c:rgba(90,140,210,.16);
  --cb-ocean:#1e4c70;
}
.cb[data-palette="sage"]{
  --cb-bg:#e9ebe4;--cb-mesh-a:#cfe3c8;--cb-mesh-b:#e6e2c6;--cb-mesh-c:#c9e2d6;
  --cb-primary:#2f6b4f;--cb-primary-2:#9ccdb2;--cb-primary-ink:#245640;--cb-primary-soft:#dcede3;
  --cb-sky:#bfe0c4;--cb-mint:#a9dcc6;--cb-lemon:#ece2a8;--cb-coral:#e9c9a7;
  --cb-ocean:#234a3a;--cb-oc-1:#bfe0c4;--cb-oc-2:#ece2a8;--cb-oc-3:#ffffff;
  --cb-c1:#2f6b4f;--cb-c2:#9ccdb2;--cb-c3:#5c9a3e;--cb-c4:#d0864f;--cb-c5:#c79a2a;
}
.cb[data-palette="sage"][data-theme="dark"]{
  --cb-bg:#0c120f;--cb-mesh-a:rgba(80,160,110,.28);--cb-mesh-b:rgba(200,180,90,.14);--cb-mesh-c:rgba(60,150,130,.2);
  --cb-primary:#8fd1ad;--cb-primary-2:#b9e3c8;--cb-primary-ink:#b9e3c8;--cb-primary-soft:rgba(143,209,173,.15);--cb-ocean:#2a5845;
  --cb-c1:#8fd1ad;--cb-c2:#c9e8d3;--cb-c3:#a6d36f;--cb-c4:#f0a576;--cb-c5:#e7c159;
}
.cb-pane{position:relative;min-width:0;border-radius:22px;background:var(--cb-glass);box-shadow:inset 0 0 0 1px var(--cb-rim),var(--cb-shadow);backdrop-filter:blur(12px)}
.cb-float{background:var(--cb-float);box-shadow:var(--cb-shadow-pop),inset 0 0 0 1px var(--cb-line)}
.cb-well{background:var(--cb-well)}
.cb-muted{color:var(--cb-muted)}.cb-faint{color:var(--cb-faint)}
.cb-btn{display:inline-flex;align-items:center;justify-content:center;gap:7px;height:38px;padding:0 16px;border-radius:999px;background:var(--cb-glass-2);box-shadow:inset 0 0 0 1px var(--cb-line-2);border:1px solid transparent;font-weight:600;font-size:13px;white-space:nowrap;touch-action:manipulation;transition:background-color .2s,color .2s,opacity .2s,transform .15s ease-out}
.cb-btn:active:not(:disabled){transform:scale(0.96)}
@media (hover:hover){.cb-btn:hover:not(:disabled){background:var(--cb-glass-3)}}
.cb-btn:disabled{opacity:.48;cursor:not-allowed}
.cb-btn-ink{background:var(--cb-pill);color:var(--cb-on-pill);box-shadow:none}
@media (hover:hover){.cb-btn-ink:hover:not(:disabled){opacity:.88}}
.cb-btn-up{background:#15803d;color:#fff;box-shadow:none}
@media (hover:hover){.cb-btn-up:hover:not(:disabled){background:#166534}}
.cb-btn-down{background:#b91c1c;color:#fff;box-shadow:none}
@media (hover:hover){.cb-btn-down:hover:not(:disabled){background:#991b1b}}
.cb-btn-info{background:#1d4ed8;color:#fff;box-shadow:none}
@media (hover:hover){.cb-btn-info:hover:not(:disabled){background:#1e40af}}
.cb-btn:focus-visible,.cb-dock-btn:focus-visible,.cb-row:focus-visible,.cb [role="tab"]:focus-visible{outline:2px solid var(--cb-text);outline-offset:2px}
.cb-input{width:100%;height:38px;padding:0 14px;border:0;border-radius:999px;background:var(--cb-glass-2);box-shadow:inset 0 0 0 1px var(--cb-line-2);color:var(--cb-text);font:inherit;font-size:13px}
.cb-input::placeholder{color:var(--cb-faint)}
.cb-input:focus{outline:none;box-shadow:inset 0 0 0 1.5px var(--cb-text)}
.cb-tile{
  --cb-text:#14202a;--cb-muted:rgba(20,32,42,.76);--cb-faint:rgba(20,32,42,.68);
  --cb-well:rgba(20,32,42,.08);--cb-line:rgba(20,32,42,.12);--cb-line-2:rgba(20,32,42,.2);
  color:var(--cb-text);border-radius:22px;
}
.cb-sky{background:var(--cb-sky)}.cb-mint{background:var(--cb-mint)}.cb-lemon{background:var(--cb-lemon)}.cb-coral{background:var(--cb-coral)}
.cb-ocean,.cb[data-palette="mono"]:not([data-theme="dark"]) .cb-sky{
  --cb-text:#f3f7f8;--cb-muted:rgba(243,247,248,.78);--cb-faint:rgba(243,247,248,.7);
  --cb-well:rgba(255,255,255,.12);--cb-line:rgba(255,255,255,.14);--cb-line-2:rgba(255,255,255,.24);
  --cb-surface:var(--cb-ocean);--cb-primary:#f3f7f8;--cb-c1:var(--cb-oc-1);--cb-c2:var(--cb-oc-2);--cb-c4:var(--cb-oc-3);
  color:var(--cb-text);
}
.cb-ocean{background:var(--cb-ocean);border-radius:22px}
.cb-mesh i{position:absolute;border-radius:50%;filter:blur(64px);opacity:.9}
.cb-mesh i:nth-child(1){width:62vmax;height:62vmax;left:-18vmax;top:-24vmax;background:radial-gradient(closest-side,var(--cb-mesh-a),transparent);animation:cb-drift-a 26s ease-in-out infinite alternate}
.cb-mesh i:nth-child(2){width:70vmax;height:70vmax;right:-24vmax;bottom:-30vmax;background:radial-gradient(closest-side,var(--cb-mesh-b),transparent);animation:cb-drift-b 32s ease-in-out infinite alternate}
.cb-mesh i:nth-child(3){width:46vmax;height:46vmax;right:8vmax;top:-16vmax;background:radial-gradient(closest-side,var(--cb-mesh-c),transparent);animation:cb-drift-c 22s ease-in-out infinite alternate}
@keyframes cb-drift-a{to{transform:translate3d(8vmax,6vmax,0) scale(1.08)}}
@keyframes cb-drift-b{to{transform:translate3d(-7vmax,-5vmax,0) scale(1.1)}}
@keyframes cb-drift-c{to{transform:translate3d(-6vmax,7vmax,0) scale(.92)}}
.cb-ping::after{content:'';position:absolute;inset:-4px;border-radius:50%;border:1.5px solid currentColor;opacity:0;animation:cb-ping 2.2s cubic-bezier(.2,.6,.3,1) infinite}
@keyframes cb-ping{0%{transform:scale(.4);opacity:.9}80%,100%{transform:scale(1.5);opacity:0}}
.cb-dock-btn{position:relative;display:grid;place-items:center;width:44px;height:44px;border-radius:50%;opacity:.74;touch-action:manipulation;transition:opacity .2s,background-color .2s}
.cb-dock-btn[aria-current="page"]{opacity:1;background:rgba(255,255,255,.14)}
@media (hover:hover){.cb-dock-btn:hover{opacity:1;background:rgba(255,255,255,.14)}}
.cb-dock-btn[aria-current="page"]::after{content:'';position:absolute;right:3px;top:50%;width:5px;height:5px;margin-top:-2.5px;border-radius:50%;background:var(--cb-mint)}
.cb[data-palette="mono"]:not([data-theme="dark"]) .cb-dock-btn[aria-current="page"]::after{background:#fff}
@media (max-width:1023.98px){.cb-dock-btn[aria-current="page"]::after{right:auto;left:50%;top:auto;bottom:3px;margin:0 0 0 -2.5px}}
.cb-row{transition:background-color .15s}
@media (hover:hover){.cb-row:hover{background:var(--cb-surface-2)}}
.cb-scroll{scrollbar-width:thin;scrollbar-color:var(--cb-line-2) transparent}
.cb-sheet-scroll{overscroll-behavior:contain}
@media (prefers-reduced-motion:reduce){.cb-mesh i,.cb-ping::after{animation:none}}
::view-transition-old(root),::view-transition-new(root){animation:none;mix-blend-mode:normal}
`;

function formatTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString();
}

function Count({ value, format = (n) => String(Math.round(n)), delay = 0 }: { value: number; format?: (n: number) => string; delay?: number }) {
  const reduce = useReducedMotion();
  const mv = useMotionValue(0);
  const text = useTransform(mv, (v) => format(v));
  useEffect(() => {
    if (reduce) { mv.set(value); return; }
    const c = animate(mv, value, { duration: 0.9, delay, ease: [0.33, 1, 0.68, 1] });
    return () => c.stop();
  }, [value, delay, reduce, mv]);
  return <motion.span className="tabular-nums">{text}</motion.span>;
}

function Segmented<T extends string>({ items, value, onChange, label, counts }: {
  items: { id: T; label: string }[]; value: T; onChange: (v: T) => void; label: string; counts?: Partial<Record<T, number>>;
}) {
  const i = Math.max(0, items.findIndex((x) => x.id === value));
  const tabRefs = useRef<(HTMLButtonElement | null)[]>([]);
  const onKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    let next = -1;
    if (e.key === "ArrowRight") next = (i + 1) % items.length;
    else if (e.key === "ArrowLeft") next = (i - 1 + items.length) % items.length;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = items.length - 1;
    if (next >= 0) {
      e.preventDefault();
      onChange(items[next].id);
      tabRefs.current[next]?.focus();
    }
  };
  return (
    <div role="tablist" aria-label={label} onKeyDown={onKeyDown} className="cb-well relative inline-grid auto-cols-fr grid-flow-col rounded-full p-[3px]">
      <span className="pointer-events-none absolute inset-y-[3px] left-[3px]" style={{ width: `calc((100% - 6px) / ${items.length})` }} aria-hidden="true">
        <motion.span
          className="block h-full rounded-full bg-[var(--cb-glass-3)] shadow-[0_2px_8px_rgba(20,40,56,.1)]"
          initial={false}
          animate={{ x: `${i * 100}%` }}
          transition={{ duration: 0.45, ease: EXPO }}
        />
      </span>
      {items.map((it, idx) => {
        const on = it.id === value;
        const n = counts?.[it.id];
        return (
          <button
            key={it.id}
            ref={(el) => { tabRefs.current[idx] = el; }}
            type="button"
            role="tab"
            tabIndex={on ? 0 : -1}
            aria-selected={on}
            onClick={() => onChange(it.id)}
            className={`relative z-[1] inline-flex h-8 touch-manipulation items-center justify-center gap-1.5 whitespace-nowrap rounded-full px-3.5 text-[12.5px] font-semibold transition-colors ${on ? "" : "cb-muted hover:text-[var(--cb-text)]"}`}
          >
            {it.label}
            {n !== undefined && (
              <span className={`min-w-5 rounded-full px-1.5 text-center text-[11px] font-bold leading-[18px] ${on ? "bg-[var(--cb-primary-soft)] text-[var(--cb-primary-ink)]" : "cb-well cb-faint"}`}>{n}</span>
            )}
          </button>
        );
      })}
    </div>
  );
}

const TICKS = 31;
const GAUGE_ARC = "M30 125 A90 90 0 0 1 210 125";
const TICK_LINES = Array.from({ length: TICKS }, (_, i) => {
  const a = Math.PI - (i / (TICKS - 1)) * Math.PI;
  const r1 = 104, r2 = i % 5 === 0 ? 113 : 109;
  return { x1: 120 + r1 * Math.cos(a), y1: 125 - r1 * Math.sin(a), x2: 120 + r2 * Math.cos(a), y2: 125 - r2 * Math.sin(a) };
});

function Gauge({ score, label }: { score: number; label: string }) {
  const id = useId().replace(/:/g, "");
  const reduce = useReducedMotion();
  const v = useMotionValue(0);
  useEffect(() => {
    if (reduce) { v.set(score); return; }
    const c = animate(v, score, { duration: 1.4, ease: IN_OUT });
    return () => c.stop();
  }, [score, reduce, v]);
  const len = useTransform(v, (x) => x / 100);
  const kx = useTransform(v, (x) => 120 + 90 * Math.cos(Math.PI - (x / 100) * Math.PI));
  const ky = useTransform(v, (x) => 125 - 90 * Math.sin(Math.PI - (x / 100) * Math.PI));
  const txt = useTransform(v, (x) => `${Math.round(x)}%`);
  const [lit, setLit] = useState(-1);
  useMotionValueEvent(v, "change", (x) => {
    const n = x > 0.5 ? Math.round((x / 100) * (TICKS - 1)) : -1;
    setLit((p) => (p === n ? p : n));
  });
  return (
    <div className="relative mx-auto w-full max-w-[280px]">
      <svg viewBox="0 0 240 136" className="block h-auto w-full overflow-visible" role="img" aria-label={`${label} ${score}%`}>
        <defs>
          <linearGradient id={`${id}g`} x1="0" x2="1" y1="0" y2="0">
            <stop offset="0" style={{ stopColor: "var(--cb-c2)" }} />
            <stop offset=".55" style={{ stopColor: "var(--cb-c1)" }} />
            <stop offset="1" style={{ stopColor: "var(--cb-c4)" }} />
          </linearGradient>
        </defs>
        <g>
          {TICK_LINES.map((t, i) => (
            <line key={i} x1={t.x1} y1={t.y1} x2={t.x2} y2={t.y2} stroke="var(--cb-primary)" strokeWidth={2} strokeLinecap="round" style={{ opacity: i <= lit ? 0.85 : 0.16, transition: "opacity .25s" }} />
          ))}
        </g>
        <path d={GAUGE_ARC} fill="none" stroke="var(--cb-well)" strokeWidth={16} strokeLinecap="round" />
        <motion.path d={GAUGE_ARC} fill="none" stroke={`url(#${id}g)`} strokeWidth={16} strokeLinecap="round" style={{ pathLength: len }} />
        <motion.circle r={10} cx={kx} cy={ky} fill="var(--cb-surface)" stroke="var(--cb-primary)" strokeWidth={3} />
        <motion.circle r={4} cx={kx} cy={ky} fill="var(--cb-primary)" />
      </svg>
      <div className="absolute inset-x-0 bottom-0 grid justify-items-center gap-0.5">
        <motion.b className="text-[32px] font-semibold leading-none tracking-[-0.03em]">{txt}</motion.b>
        <small className="cb-faint text-xs">{label}</small>
      </div>
    </div>
  );
}

function StatusPill({ status }: { status: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-[12.5px] font-semibold capitalize">
      <span className="h-2 w-2 rounded-full" style={{ background: STATUS_DOT[status] ?? "var(--cb-muted)" }} />
      {status}
    </span>
  );
}

function RiskPill({ risk }: { risk: string }) {
  return (
    <span className="cb-well inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11.5px] font-semibold capitalize">
      <span className="h-1.5 w-1.5 rounded-full" style={{ background: RISK_DOT[risk] ?? "var(--cb-muted)" }} />
      {risk}
    </span>
  );
}

function NamespaceDonut({ items }: { items: Recommendation[] }) {
  const groups = useMemo(() => {
    const counts = new Map<string, number>();
    for (const i of items) counts.set(i.namespace, (counts.get(i.namespace) ?? 0) + 1);
    return [...counts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 4);
  }, [items]);
  const total = items.length || 1;
  let acc = 0;
  const segs = groups.map(([label, value]) => {
    const s = { label, value, start: acc, len: (value / total) * 100 };
    acc += s.len;
    return s;
  });
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_140px] items-center gap-4 max-sm:grid-cols-1">
      <ul className="m-0 grid list-none gap-2 p-0">
        {segs.length === 0 ? (
          <li className="cb-faint text-xs">No incidents yet</li>
        ) : (
          segs.map((s, i) => (
            <li key={s.label} className="flex items-center gap-2.5 text-[13px]">
              <i className="h-2.5 w-2.5 flex-none rounded-[3px]" style={{ background: `var(--cb-c${(i % 4) + 1})` }} />
              <span className="cb-muted flex-1 truncate font-mono text-xs">{s.label}</span>
              <b className="font-semibold">{s.value}</b>
            </li>
          ))
        )}
      </ul>
      <div className="relative aspect-square w-[140px] max-sm:justify-self-center">
        <svg viewBox="0 0 160 160" className="h-full w-full overflow-visible">
          <circle cx="80" cy="80" r="62" fill="none" stroke="var(--cb-well)" strokeWidth={20} />
          {segs.map((s, i) => (
            <motion.circle
              key={s.label}
              cx="80" cy="80" r="62" fill="none" strokeWidth={20}
              stroke={`var(--cb-c${(i % 4) + 1})`}
              initial={{ pathLength: 0, rotate: -90 }}
              animate={{ pathLength: Math.max(0, s.len - 2) / 100, rotate: -90 + (s.start + 1) * 3.6 }}
              transition={{ duration: 0.9, ease: IN_OUT, delay: 0.1 + i * 0.1 }}
              style={{ originX: "50%", originY: "50%" }}
            />
          ))}
        </svg>
        <div className="pointer-events-none absolute inset-0 grid place-content-center text-center">
          <b className="text-2xl font-semibold leading-none">{items.length}</b>
          <small className="cb-faint mt-0.5 text-[11px]">total</small>
        </div>
      </div>
    </div>
  );
}

function Sheet({ open, onClose, title, children, footer }: { open: boolean; onClose: () => void; title: ReactNode; children: ReactNode; footer?: ReactNode }) {
  const closeBtnRef = useRef<HTMLButtonElement>(null);
  const prevFocusRef = useRef<HTMLElement | null>(null);
  useEffect(() => {
    if (!open) return;
    prevFocusRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    closeBtnRef.current?.focus();
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      prevFocusRef.current?.focus();
    };
  }, [open, onClose]);
  return (
    <AnimatePresence>
      {open && (
        <div className="fixed inset-0 z-[70]">
          <motion.div className="absolute inset-0 bg-[rgba(14,24,32,.32)] backdrop-blur-[6px]" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} onClick={onClose} />
          <motion.div
            role="dialog"
            aria-modal="true"
            className="cb-float absolute bottom-3 right-3 top-3 flex w-[min(480px,calc(100vw-24px))] flex-col overflow-hidden rounded-[28px] max-sm:inset-0 max-sm:w-full max-sm:rounded-none"
            initial={{ x: "105%" }}
            animate={{ x: 0 }}
            exit={{ x: "105%" }}
            transition={{ duration: 0.45, ease: EXPO }}
          >
            <div className="flex items-center gap-2.5 border-b border-[var(--cb-line)] px-6 py-5">
              <h2 className="truncate text-[20px] font-bold tracking-[-0.02em]" translate="no">{title}</h2>
              <button ref={closeBtnRef} type="button" onClick={onClose} aria-label="Close" className="cb-muted ml-auto grid h-9 w-9 touch-manipulation place-items-center rounded-full hover:bg-[var(--cb-well)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--cb-text)]">
                <X size={18} />
              </button>
            </div>
            <div className="cb-scroll cb-sheet-scroll grid flex-1 content-start gap-5 overflow-y-auto p-6">{children}</div>
            {footer && <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[var(--cb-line)] px-6 py-4">{footer}</div>}
          </motion.div>
        </div>
      )}
    </AnimatePresence>
  );
}

export default function CorbelSREDashboard() {
  const rootRef = useRef<HTMLDivElement>(null);
  const [theme, setTheme] = useState<CorbelTheme>(() => {
    try { return localStorage.getItem("sre-theme") === "dark" ? "dark" : "light"; } catch { return "light"; }
  });
  const [palette, setPalette] = useState<CorbelPalette>(() => {
    try {
      const p = localStorage.getItem("sre-palette");
      return p === "swiss" || p === "mono" || p === "pastel" || p === "ocean" || p === "sage" ? p : "swiss";
    } catch { return "swiss"; }
  });
  const [view, setView] = useState<View>("dashboard");
  const [session, setSession] = useState<SessionInfo>({ csrf_token: "", mode: "ticket", executor: "dry-run" });
  const [items, setItems] = useState<Recommendation[]>([]);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [confirmReject, setConfirmReject] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [toasts, setToasts] = useState<{ id: number; kind: "ok" | "err"; text: string }[]>([]);

  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [riskFilter, setRiskFilter] = useState<RiskFilter>("all");
  const reduce = useReducedMotion();

  useEffect(() => {
    document.documentElement.classList.toggle("dark", theme === "dark");
    try { localStorage.setItem("sre-theme", theme); } catch { /* ignore */ }
  }, [theme]);

  useEffect(() => {
    try { localStorage.setItem("sre-palette", palette); } catch { /* ignore */ }
  }, [palette]);

  const toast = useCallback((text: string, kind: "ok" | "err" = "ok") => {
    const id = Date.now() + Math.random();
    setToasts((t) => [...t.slice(-2), { id, kind, text }]);
    window.setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), 3200);
  }, []);

  const loadData = useCallback(async (manual = false) => {
    if (manual) setRefreshing(true);
    try {
      const [sRes, rRes, lRes] = await Promise.all([
        fetch("/api/session", { credentials: "same-origin" }),
        fetch("/api/recommendations", { credentials: "same-origin" }),
        fetch("/api/logs", { credentials: "same-origin" }),
      ]);
      if (sRes.ok) setSession((await sRes.json()) as SessionInfo);
      if (rRes.ok) {
        const data = (await rRes.json()) as Recommendation[] | null;
        setItems(Array.isArray(data) ? data : []);
      }
      if (lRes.ok) {
        const data = (await lRes.json()) as LogEntry[] | null;
        setLogs(Array.isArray(data) ? data : []);
      }
    } catch {
      toast("Failed to reach SRE Agent API", "err");
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, [toast]);

  useEffect(() => { void loadData(false); }, [loadData]);
  useEffect(() => {
    if (!autoRefresh) return;
    const t = window.setInterval(() => void loadData(false), 15000);
    return () => window.clearInterval(t);
  }, [autoRefresh, loadData]);

  const setThemeTo = (next: CorbelTheme, btn?: HTMLElement | null) => {
    if (next === theme) return;
    const flip = () => { if (rootRef.current) rootRef.current.dataset.theme = next; setTheme(next); };
    const doc = document as Document & { startViewTransition?: (cb: () => void) => { ready: Promise<void> } };
    if (!doc.startViewTransition || reduce || !btn) { flip(); return; }
    const r = btn.getBoundingClientRect();
    const x = r.left + r.width / 2, y = r.top + r.height / 2;
    const end = Math.hypot(Math.max(x, window.innerWidth - x), Math.max(y, window.innerHeight - y));
    doc.startViewTransition(flip).ready.then(() => {
      document.documentElement.animate(
        { clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${end}px at ${x}px ${y}px)`] },
        { duration: 550, easing: "cubic-bezier(.65,0,.35,1)", pseudoElement: "::view-transition-new(root)" },
      );
    }).catch(() => { /* decoration only */ });
  };

  const postAction = async (path: string, extra: Record<string, string>, key: string, okMsg: string) => {
    setBusyKey(key);
    try {
      const res = await fetch(path, {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/x-www-form-urlencoded",
          "X-Requested-With": "fetch",
        },
        body: new URLSearchParams({ csrf_token: session.csrf_token, ...extra }).toString(),
      });
      if (!res.ok) {
        toast((await res.text()).trim() || `Action failed (${res.status})`, "err");
        return;
      }
      toast(okMsg, "ok");
      await loadData(false);
    } catch {
      toast("Network error while sending action", "err");
    } finally {
      setBusyKey(null);
    }
  };

  const copyCmd = async (id: string, cmd: string) => {
    try {
      await navigator.clipboard.writeText(cmd);
      setCopiedId(id);
      toast("Command copied");
      window.setTimeout(() => setCopiedId((p) => (p === id ? null : p)), 1500);
    } catch {
      toast("Could not copy command", "err");
    }
  };

  const stats = useMemo(() => {
    const pendingItems = items.filter((i) => i.status === "pending");
    const pending = pendingItems.length;
    const approved = items.filter((i) => i.status === "approved").length;
    const rejected = items.filter((i) => i.status === "rejected").length;
    const high = pendingItems.filter((i) => i.risk === "high").length;
    const medium = pendingItems.filter((i) => i.risk === "medium").length;
    const low = pendingItems.filter((i) => i.risk === "low").length;
    const triaged = items.length ? Math.round(((approved + rejected) / items.length) * 100) : 100;
    return { total: items.length, pending, approved, rejected, high, medium, low, triaged };
  }, [items]);

  const filteredItems = useMemo(() => {
    const q = query.trim().toLowerCase();
    return items.filter((i) => {
      if (statusFilter !== "all" && i.status !== statusFilter) return false;
      if (riskFilter !== "all" && i.risk !== riskFilter) return false;
      if (!q) return true;
      return `${i.namespace} ${i.pod} ${i.issue} ${i.suggestion} ${i.command}`.toLowerCase().includes(q);
    });
  }, [items, query, statusFilter, riskFilter]);

  const filteredLogs = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return logs;
    return logs.filter((l) => `${l.namespace} ${l.pod} ${l.level} ${l.message}`.toLowerCase().includes(q));
  }, [logs, query]);

  const isTicketMode = session.mode !== "sre";
  const nextMode = isTicketMode ? "sre" : "ticket";
  const selected = items.find((i) => i.id === selectedId) ?? null;

  const navItems: { id: View; label: string; icon: LucideIcon; count?: number }[] = [
    { id: "dashboard", label: "Dashboard", icon: LayoutGrid },
    { id: "queue", label: "Queue", icon: ShieldAlert, count: stats.pending },
    { id: "logs", label: "Logs", icon: ScrollText },
    { id: "settings", label: "Settings", icon: Settings },
  ];

  const titles: Record<View, string> = {
    dashboard: "Dashboard",
    queue: "Approval Queue",
    logs: "Recent EFK Logs",
    settings: "Settings",
  };

  return (
    <MotionConfig reducedMotion="user">
      <div
        ref={rootRef}
        data-theme={theme}
        data-palette={palette}
        className="cb relative isolate min-h-screen w-full overflow-x-clip lg:h-[100dvh] lg:overflow-hidden"
      >
        <style>{CORBEL_STYLE}</style>
        <div className="cb-mesh pointer-events-none fixed inset-0 -z-10 overflow-hidden" aria-hidden="true"><i /><i /><i /></div>

        <div className="relative mx-auto flex w-full max-w-[100rem] flex-col lg:h-full">
          {/* Floating Pill Dock (left on desktop, bottom on mobile) */}
          <div className="fixed inset-x-0 bottom-[max(12px,env(safe-area-inset-bottom))] z-40 flex justify-center lg:absolute lg:inset-x-auto lg:bottom-0 lg:left-5 lg:top-0 lg:items-center">
            <motion.nav
              aria-label="Navigation"
              className="relative flex gap-1 rounded-full bg-[var(--cb-dock)] p-1.5 text-[var(--cb-on-dock)] shadow-[0_20px_40px_-18px_rgba(10,20,30,.5)] lg:flex-col lg:p-2"
              initial={{ opacity: 0, scale: 0.9 }}
              animate={{ opacity: 1, scale: 1 }}
              transition={{ duration: 0.6, ease: EXPO }}
            >
              {navItems.map((n) => (
                <button
                  key={n.id}
                  type="button"
                  onClick={() => setView(n.id)}
                  aria-current={view === n.id ? "page" : undefined}
                  aria-label={n.label}
                  title={n.label}
                  className="cb-dock-btn"
                >
                  <n.icon size={18} />
                  {n.count ? (
                    <span className="absolute right-px top-0.5 h-[18px] min-w-[18px] rounded-full bg-[var(--cb-coral)] px-[5px] text-center text-[11px] font-bold leading-[18px] text-[#14202a]">
                      {n.count}
                    </span>
                  ) : null}
                </button>
              ))}
              <span className="mx-1 my-2.5 w-px bg-white/15 lg:mx-2.5 lg:my-1 lg:h-px lg:w-auto" aria-hidden="true" />
              <button
                type="button"
                onClick={(e) => setThemeTo(theme === "dark" ? "light" : "dark", e.currentTarget)}
                aria-label="Toggle theme"
                title="Toggle theme"
                className="cb-dock-btn"
              >
                {theme === "dark" ? <Sun size={18} /> : <Moon size={18} />}
              </button>
            </motion.nav>
          </div>

          {/* Top Bar */}
          <header className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3.5 px-4 pb-3 pt-4 sm:px-6 lg:grid-cols-[auto_1fr_auto] lg:gap-5 lg:pb-4 lg:pl-[104px] lg:pr-7 lg:pt-[22px]">
            <button type="button" onClick={() => setView("dashboard")} className="inline-flex min-w-0 items-center gap-2.5 text-left">
              <span className="grid h-10 w-10 flex-none place-items-center rounded-[13px] bg-[var(--cb-pill)] text-[var(--cb-on-pill)]">
                <Activity size={20} />
              </span>
              <span className="grid min-w-0 leading-[1.2]">
                <b className="truncate text-[17px] font-bold tracking-[-0.02em]">SRE Agent</b>
                <small className="cb-muted whitespace-nowrap text-xs">GKE + EFK · {session.executor}</small>
              </span>
            </button>

            <div className="hidden justify-self-center lg:block">
              <div className="flex items-center gap-1 rounded-full bg-[var(--cb-glass)] p-1 shadow-[inset_0_0_0_1px_var(--cb-rim)] backdrop-blur-md">
                {navItems.map((n) => {
                  const on = view === n.id;
                  return (
                    <button
                      key={n.id}
                      type="button"
                      onClick={() => setView(n.id)}
                      className={`inline-flex items-center gap-1.5 rounded-full px-4 py-2 text-[13.5px] font-semibold transition-colors ${on ? "bg-[var(--cb-pill)] text-[var(--cb-on-pill)]" : "cb-muted hover:text-[var(--cb-text)]"}`}
                    >
                      {n.label}
                      {n.count ? (
                        <span className={`min-w-5 rounded-full px-1.5 text-center text-[11px] font-bold leading-4 ${on ? "bg-white/20" : "cb-well"}`}>
                          {n.count}
                        </span>
                      ) : null}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={busyKey === "mode"}
                onClick={() => void postAction("/mode", { mode: nextMode }, "mode", `Switched to ${nextMode.toUpperCase()} mode`)}
                className="cb-btn cb-btn-ink"
              >
                {isTicketMode ? <Ticket size={15} /> : <ShieldAlert size={15} />}
                <span className="hidden sm:inline">{isTicketMode ? "Ticket Mode" : "SRE Mode"}</span>
              </button>
              <button type="button" onClick={() => void loadData(true)} className="cb-btn px-3" aria-label="Refresh">
                <RefreshCw size={15} className={refreshing ? "animate-spin" : ""} />
              </button>
            </div>
          </header>

          {/* Main Area */}
          <main className="cb-scroll min-w-0 flex-1 px-4 pb-[120px] sm:px-6 lg:overflow-y-auto lg:pb-10 lg:pl-[104px] lg:pr-7">
            <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
              <motion.h1 key={view} initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.3, ease: [0.2, 0, 0, 1] }} className="text-balance text-[28px] font-semibold leading-[1.1] tracking-[-0.025em] lg:text-[34px]">
                {titles[view]}
              </motion.h1>
              <div className="inline-flex h-[34px] items-center gap-2 rounded-full bg-[var(--cb-mint)] px-3.5 text-[13px] font-semibold text-[#14202a]">
                <span className="cb-ping relative h-2 w-2 rounded-full bg-current" aria-hidden="true" />
                <span>{autoRefresh ? "Live 15s" : "Paused"}</span>
              </div>
            </div>

            <AnimatePresence mode="wait">
              <motion.div key={view} initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0, y: -6 }} transition={{ duration: 0.22, ease: [0.2, 0, 0, 1] }}>
                {loading ? (
                  <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
                    {[1, 2, 3, 4].map((n) => <div key={n} className="cb-pane h-32 animate-pulse" />)}
                  </div>
                ) : view === "dashboard" ? (
                  <div className="grid grid-cols-12 gap-4">
                    {/* Operational Mode Command Banner (primary focal element) */}
                    <section
                      aria-label="Operational mode"
                      style={!isTicketMode ? { borderColor: "var(--cb-armed, #ea580c)", boxShadow: "inset 4px 0 0 var(--cb-armed, #ea580c)" } : undefined}
                      className={`cb-pane col-span-12 flex flex-wrap items-center justify-between gap-4 p-5 ${isTicketMode ? "" : "border border-[#ea580c]/50 bg-[#ea580c]/[0.06]"}`}
                    >
                      <div className="grid max-w-[65ch] gap-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className={`inline-flex h-6 w-6 items-center justify-center rounded-full ${isTicketMode ? "bg-[var(--cb-well)] text-[var(--cb-text)]" : "bg-[#ea580c] text-white"}`} aria-hidden="true">
                            {isTicketMode ? <Ticket size={13} /> : <ShieldAlert size={13} />}
                          </span>
                          <h2 className="text-[16px] font-semibold tracking-[-0.015em]">
                            {isTicketMode ? "Manual DevOps mode active" : "On-call SRE mode armed"}
                          </h2>
                          <span className="cb-faint rounded-full bg-[var(--cb-well)] px-2.5 py-0.5 font-mono text-[11px] font-semibold" translate="no">
                            {session.executor}
                          </span>
                        </div>
                        <p className="cb-muted text-[13.5px] leading-[1.45]">
                          {isTicketMode
                            ? "Cluster execution is paused so you can investigate first and create Jira tickets for developers."
                            : "Approved remediation commands pass guardrails and execute against the cluster."}
                        </p>
                      </div>

                      <div className="flex flex-wrap items-center gap-2">
                        {(["high", "medium", "low"] as const).map((r) => (
                          <button
                            key={r}
                            type="button"
                            onClick={() => { setStatusFilter("pending"); setRiskFilter(r); setView("queue"); }}
                            className="cb-btn h-9 gap-1.5 px-3 text-xs capitalize"
                            aria-label={`Review ${stats[r]} pending ${r} risk incidents`}
                          >
                            <span>{r}</span>
                            <span className="font-mono font-bold tabular-nums">{stats[r]}</span>
                          </button>
                        ))}
                        <button
                          type="button"
                          disabled={busyKey === "mode"}
                          onClick={() => void postAction("/mode", { mode: nextMode }, "mode", `Switched to ${nextMode.toUpperCase()} mode`)}
                          className={`cb-btn h-9 pl-3.5 pr-4 ${isTicketMode ? "bg-[#ea580c] text-white shadow-none" : "cb-btn-ink"}`}
                        >
                          {isTicketMode ? <ShieldAlert size={14} /> : <Ticket size={14} />}
                          <span>{isTicketMode ? "Switch to SRE mode" : "Pause to ticket mode"}</span>
                        </button>
                      </div>
                    </section>

                    {/* 3 KPI Tiles + Accessible Severity Distribution Strip */}
                    <section className="col-span-12 grid grid-cols-2 gap-4 lg:grid-cols-12">
                      {[
                        { tone: "sky", label: "Total incidents", val: stats.total, sub: "Tracked recommendations" },
                        { tone: "lemon", label: "Pending review", val: stats.pending, sub: "Waiting for decision" },
                        { tone: "mint", label: "Approved", val: stats.approved, sub: `Executor: ${session.executor}` },
                      ].map((k, i) => (
                        <motion.article
                          key={k.label}
                          className={`cb-tile cb-${k.tone} col-span-1 grid gap-2 px-5 py-4 lg:col-span-2`}
                          initial={{ opacity: 0, y: 10 }}
                          animate={{ opacity: 1, y: 0 }}
                          transition={{ duration: 0.3, ease: [0.2, 0, 0, 1], delay: i * 0.04 }}
                        >
                          <p className="cb-muted text-[12.5px] font-semibold">{k.label}</p>
                          <p className="font-mono text-[30px] font-semibold leading-none tracking-[-0.03em] tabular-nums">
                            <Count value={k.val} delay={0.05} />
                          </p>
                          <p className="cb-faint text-xs">{k.sub}</p>
                        </motion.article>
                      ))}

                      <article className="cb-pane col-span-2 grid content-between gap-3 px-5 py-4 lg:col-span-6" aria-label="Pending severity distribution">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <h3 className="text-[12.5px] font-semibold">Pending severity distribution</h3>
                          <span className="cb-faint font-mono text-xs tabular-nums">{stats.pending} active · {stats.rejected} rejected</span>
                        </div>
                        <div className="flex h-3 w-full overflow-hidden rounded-full bg-[var(--cb-well)]" role="img" aria-label={`High ${stats.high}, Medium ${stats.medium}, Low ${stats.low}`}>
                          {stats.pending > 0 ? (
                            <>
                              {stats.high > 0 && <div className="h-full bg-[#dc2626]" style={{ width: `${(stats.high / stats.pending) * 100}%` }} />}
                              {stats.medium > 0 && <div className="h-full bg-[#d97706]" style={{ width: `${(stats.medium / stats.pending) * 100}%` }} />}
                              {stats.low > 0 && <div className="h-full bg-[#16a34a]" style={{ width: `${(stats.low / stats.pending) * 100}%` }} />}
                            </>
                          ) : (
                            <div className="h-full w-full bg-[#16a34a]/30" />
                          )}
                        </div>
                        <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-xs">
                          <span className="inline-flex items-center gap-1.5"><i className="h-2.5 w-2.5 rounded-sm bg-[#dc2626]" aria-hidden="true" /><b>High</b> <span className="cb-muted font-mono tabular-nums">{stats.high}</span></span>
                          <span className="inline-flex items-center gap-1.5"><i className="h-2.5 w-2.5 rounded-sm bg-[#d97706]" aria-hidden="true" /><b>Medium</b> <span className="cb-muted font-mono tabular-nums">{stats.medium}</span></span>
                          <span className="inline-flex items-center gap-1.5"><i className="h-2.5 w-2.5 rounded-sm bg-[#16a34a]" aria-hidden="true" /><b>Low</b> <span className="cb-muted font-mono tabular-nums">{stats.low}</span></span>
                        </div>
                      </article>
                    </section>

                    {/* Ocean Gauge Card */}
                    <section className="cb-ocean col-span-12 flex flex-col p-5 lg:col-span-4">
                      <h2 className="mb-3 text-[15px] font-semibold">Triage progress</h2>
                      <Gauge score={stats.triaged} label="reviewed" />
                      <p className="cb-muted mt-4 text-[12.5px] leading-[1.5]">
                        Percentage of detected incidents that have been approved or declined.
                      </p>
                      <button
                        type="button"
                        onClick={() => { setStatusFilter("pending"); setRiskFilter("all"); setView("queue"); }}
                        className="cb-btn mt-4 self-start bg-white/15 text-white shadow-none backdrop-blur-sm"
                      >
                        Review queue
                      </button>
                    </section>

                    {/* Top Pending Queue Preview */}
                    <section className="cb-pane col-span-12 p-5 lg:col-span-8">
                      <div className="mb-3 flex items-center justify-between gap-2">
                        <h2 className="text-[15px] font-semibold">Latest Recommendations</h2>
                        <button type="button" onClick={() => setView("queue")} className="cb-muted text-xs font-semibold hover:underline">
                          View all
                        </button>
                      </div>
                      <div className="overflow-x-auto">
                        <table className="w-full border-collapse text-[13.5px]">
                          <thead>
                            <tr className="cb-muted text-left text-xs">
                              <th className="border-b border-[var(--cb-line)] pb-2.5 pr-3 font-semibold">Workload</th>
                              <th className="border-b border-[var(--cb-line)] px-3 pb-2.5 font-semibold max-sm:hidden">Issue</th>
                              <th className="border-b border-[var(--cb-line)] px-3 pb-2.5 font-semibold">Risk</th>
                              <th className="border-b border-[var(--cb-line)] pb-2.5 pl-3 font-semibold">Status</th>
                            </tr>
                          </thead>
                          <tbody>
                            {items.slice(0, 6).map((rec) => (
                              <tr
                                key={rec.id}
                                tabIndex={0}
                                role="button"
                                aria-label={`Inspect ${rec.namespace} ${rec.pod}`}
                                onClick={() => { setConfirmReject(false); setSelectedId(rec.id); }}
                                onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); setConfirmReject(false); setSelectedId(rec.id); } }}
                                className="cb-row cursor-pointer border-b border-[var(--cb-line)] last:border-b-0"
                              >
                                <td className="py-3 pr-3 font-mono text-xs" translate="no">
                                  <b className="block font-sans text-[13px] font-semibold">{rec.namespace}</b>
                                  <span className="cb-faint">{rec.pod}</span>
                                </td>
                                <td className="max-w-[260px] truncate px-3 py-3 text-[13px] max-sm:hidden">{rec.issue}</td>
                                <td className="px-3 py-3"><RiskPill risk={rec.risk} /></td>
                                <td className="py-3 pl-3"><StatusPill status={rec.status} /></td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    </section>

                    {/* Namespace Breakdown Donut */}
                    <section className="cb-pane col-span-12 p-5 lg:col-span-5">
                      <h2 className="mb-3 text-[15px] font-semibold">Incidents by Namespace</h2>
                      <NamespaceDonut items={items} />
                    </section>

                    {/* Recent Log Snapshot */}
                    <section className="cb-pane col-span-12 p-5 lg:col-span-7">
                      <div className="mb-3 flex items-center justify-between">
                        <h2 className="text-[15px] font-semibold">Latest EFK Error Signals</h2>
                        <button type="button" onClick={() => setView("logs")} className="cb-muted text-xs font-semibold hover:underline">
                          Open logs
                        </button>
                      </div>
                      <ul className="m-0 grid list-none divide-y divide-[var(--cb-line)] p-0">
                        {logs.slice(0, 4).map((l) => (
                          <li key={l.id} className="grid gap-1 py-2.5">
                            <div className="flex items-center justify-between gap-2 text-xs">
                              <span className="font-mono font-semibold">{l.namespace}/{l.pod}</span>
                              <span className="cb-faint">{l.level}</span>
                            </div>
                            <p className="cb-muted truncate font-mono text-xs">{l.message}</p>
                          </li>
                        ))}
                      </ul>
                    </section>
                  </div>
                ) : view === "queue" ? (
                  <div className="grid gap-4">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <Segmented<StatusFilter>
                        label="Status"
                        value={statusFilter}
                        onChange={setStatusFilter}
                        items={[
                          { id: "all", label: "All" },
                          { id: "pending", label: "Pending" },
                          { id: "approved", label: "Approved" },
                          { id: "rejected", label: "Rejected" },
                        ]}
                        counts={{ all: stats.total, pending: stats.pending, approved: stats.approved, rejected: stats.rejected }}
                      />
                      <div className="flex flex-wrap items-center gap-2">
                        {(["all", "high", "medium", "low"] as RiskFilter[]).map((r) => (
                          <button
                            key={r}
                            type="button"
                            onClick={() => setRiskFilter(r)}
                            className={`h-8 rounded-full px-3 text-xs font-semibold capitalize transition-colors ${riskFilter === r ? "bg-[var(--cb-pill)] text-[var(--cb-on-pill)]" : "cb-muted bg-[var(--cb-glass-2)] shadow-[inset_0_0_0_1px_var(--cb-line)]"}`}
                          >
                            {r === "all" ? "All risks" : r}
                          </button>
                        ))}
                        <label className="relative w-56 max-sm:w-full">
                          <span className="sr-only">Search recommendations</span>
                          <Search size={15} aria-hidden="true" className="cb-faint pointer-events-none absolute left-3 top-1/2 -translate-y-1/2" />
                          <input className="cb-input pl-9 text-base sm:text-[13px]" aria-label="Search recommendations" autoComplete="off" spellCheck={false} placeholder="Search pod, issue…" value={query} onChange={(e) => setQuery(e.target.value)} />
                        </label>
                      </div>
                    </div>

                    <div className="cb-pane overflow-hidden">
                      <div className="cb-scroll overflow-x-auto">
                        <table className="w-full border-collapse text-[13.5px]">
                          <thead>
                            <tr className="cb-muted bg-[var(--cb-surface-2)] text-left text-xs">
                              <th className="border-b border-[var(--cb-line)] py-3 pl-5 pr-3 font-semibold">Namespace / Pod</th>
                              <th className="border-b border-[var(--cb-line)] px-3 py-3 font-semibold">Issue</th>
                              <th className="border-b border-[var(--cb-line)] px-3 py-3 font-semibold max-md:hidden">Risk</th>
                              <th className="border-b border-[var(--cb-line)] px-3 py-3 font-semibold">Status</th>
                              <th className="border-b border-[var(--cb-line)] py-3 pl-3 pr-5 text-right font-semibold max-sm:hidden">Updated</th>
                            </tr>
                          </thead>
                          <tbody>
                            {filteredItems.map((rec) => (
                              <tr
                                key={rec.id}
                                tabIndex={0}
                                role="button"
                                aria-label={`Inspect ${rec.namespace} ${rec.pod}`}
                                onClick={() => { setConfirmReject(false); setSelectedId(rec.id); }}
                                onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); setConfirmReject(false); setSelectedId(rec.id); } }}
                                className="cb-row cursor-pointer border-b border-[var(--cb-line)] last:border-b-0"
                              >
                                <td className="py-3.5 pl-5 pr-3" translate="no">
                                  <b className="block font-semibold">{rec.namespace}</b>
                                  <small className="cb-faint font-mono text-xs">{rec.pod}</small>
                                </td>
                                <td className="max-w-[320px] truncate px-3 py-3.5">{rec.issue}</td>
                                <td className="px-3 py-3.5 max-md:hidden"><RiskPill risk={rec.risk} /></td>
                                <td className="px-3 py-3.5"><StatusPill status={rec.status} /></td>
                                <td className="cb-faint whitespace-nowrap py-3.5 pl-3 pr-5 text-right text-xs max-sm:hidden">{formatTime(rec.updated_at)}</td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                        {filteredItems.length === 0 && (
                          <div className="cb-muted py-12 text-center text-sm">No matching recommendations.</div>
                        )}
                      </div>
                    </div>
                  </div>
                ) : view === "logs" ? (
                  <div className="grid gap-4">
                    <label className="relative max-w-sm">
                      <span className="sr-only">Filter logs</span>
                      <Search size={15} aria-hidden="true" className="cb-faint pointer-events-none absolute left-3 top-1/2 -translate-y-1/2" />
                      <input className="cb-input pl-9 text-base sm:text-[13px]" aria-label="Filter logs" autoComplete="off" spellCheck={false} placeholder="Filter logs…" value={query} onChange={(e) => setQuery(e.target.value)} />
                    </label>
                    <div className="cb-pane divide-y divide-[var(--cb-line)] overflow-hidden">
                      {filteredLogs.map((l) => (
                        <div key={l.id} className="grid gap-1.5 p-4">
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <span className="flex items-center gap-2">
                              <RiskPill risk={l.level === "ERROR" ? "high" : "medium"} />
                              <span className="font-mono text-xs font-semibold">{l.namespace}/{l.pod}</span>
                            </span>
                            <span className="cb-faint text-xs">{formatTime(l.timestamp)}</span>
                          </div>
                          <p className="font-mono text-xs sm:text-[13px]">{l.message}</p>
                        </div>
                      ))}
                      {filteredLogs.length === 0 && <p className="cb-muted p-10 text-center text-sm">No logs match.</p>}
                    </div>
                  </div>
                ) : (
                  <div className="grid gap-4">
                    <section className="cb-pane grid gap-5 p-6">
                      <div>
                        <h2 className="text-[17px] font-semibold">Appearance</h2>
                        <p className="cb-faint text-xs">Saved automatically in this browser.</p>
                      </div>
                      <div className="flex flex-wrap items-center justify-between gap-4">
                        <div>
                          <b className="block text-sm font-semibold">Theme</b>
                          <small className="cb-faint text-xs">Switch between Light and Dark mode.</small>
                        </div>
                        <Segmented<CorbelTheme>
                          label="Theme"
                          value={theme}
                          onChange={(t) => setThemeTo(t, document.activeElement instanceof HTMLElement ? document.activeElement : null)}
                          items={[{ id: "light", label: "Light" }, { id: "dark", label: "Dark" }]}
                        />
                      </div>
                      <div className="flex flex-wrap items-center justify-between gap-4 border-t border-[var(--cb-line)] pt-4">
                        <div>
                          <b className="block text-sm font-semibold">Color Palette</b>
                          <small className="cb-faint text-xs">Pick any Corbel palette.</small>
                        </div>
                        <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
                          {PALETTE_OPTS.map((p) => {
                            const on = p.id === palette;
                            return (
                              <button
                                key={p.id}
                                type="button"
                                onClick={() => setPalette(p.id)}
                                className={`flex items-center gap-2 rounded-[14px] p-2 pr-3 text-[13px] font-semibold ${on ? "bg-[var(--cb-glass-3)] shadow-[inset_0_0_0_1.5px_var(--cb-text)]" : "bg-[var(--cb-glass-2)] shadow-[inset_0_0_0_1px_var(--cb-line-2)]"}`}
                              >
                                <span className="grid h-7 w-7 grid-cols-2 overflow-hidden rounded-[8px]">
                                  {p.sw.map((c) => <i key={c} style={{ background: c }} />)}
                                </span>
                                {p.label}
                              </button>
                            );
                          })}
                        </div>
                      </div>
                    </section>

                    <section className="cb-pane grid gap-4 p-6">
                      <div>
                        <h2 className="text-[17px] font-semibold">Agent Operating Mode</h2>
                        <p className="cb-faint text-xs">Persisted in PostgreSQL when DATABASE_URL is connected.</p>
                      </div>
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <div className="flex items-center gap-2.5 text-sm">
                          {isTicketMode ? <ShieldCheck size={18} /> : <ShieldAlert size={18} />}
                          <span>Current mode: <b className="uppercase">{session.mode}</b> (executor: <code>{session.executor}</code>)</span>
                        </div>
                        <button
                          type="button"
                          disabled={busyKey === "mode"}
                          onClick={() => void postAction("/mode", { mode: nextMode }, "mode", `Switched to ${nextMode.toUpperCase()} mode`)}
                          className="cb-btn cb-btn-ink"
                        >
                          Switch to {nextMode === "sre" ? "SRE (On-Call)" : "Ticket (DevOps)"} Mode
                        </button>
                      </div>
                      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--cb-line)] pt-4">
                        <div className="flex items-center gap-2 text-sm">
                          <Clock size={16} />
                          <span>Auto-refresh every 15 seconds</span>
                        </div>
                        <button type="button" onClick={() => setAutoRefresh((a) => !a)} className="cb-btn">
                          {autoRefresh ? "Enabled" : "Paused"}
                        </button>
                      </div>
                    </section>
                  </div>
                )}
              </motion.div>
            </AnimatePresence>
          </main>
        </div>

        {/* Incident Side-Sheet Drawer */}
        <Sheet
          open={!!selected}
          onClose={() => { setConfirmReject(false); setSelectedId(null); }}
          title={selected ? `${selected.namespace} / ${selected.pod}` : "Incident"}
          footer={
            selected && selected.status === "pending" ? (
              confirmReject ? (
                <>
                  <span className="cb-muted mr-auto text-xs font-semibold">Reject this fix?</span>
                  <button type="button" className="cb-btn" onClick={() => setConfirmReject(false)}>Cancel</button>
                  <button
                    type="button"
                    className="cb-btn cb-btn-down"
                    disabled={busyKey === `${selected.id}:reject`}
                    onClick={() => { setConfirmReject(false); void postAction(`/recommendations/${selected.id}/reject`, {}, `${selected.id}:reject`, `Rejected ${selected.id}`); }}
                  >
                    <XCircle size={15} /> Confirm Reject
                  </button>
                </>
              ) : (
                <>
                  <button
                    type="button"
                    className="cb-btn cb-btn-up"
                    disabled={isTicketMode || busyKey === `${selected.id}:approve`}
                    title={isTicketMode ? "Switch to SRE Mode to execute approved fixes" : "Approve and execute"}
                    onClick={() => void postAction(`/recommendations/${selected.id}/approve`, {}, `${selected.id}:approve`, `Approved ${selected.id}`)}
                  >
                    <CheckCircle2 size={15} /> Approve
                  </button>
                  <button
                    type="button"
                    className="cb-btn cb-btn-down"
                    disabled={busyKey === `${selected.id}:reject`}
                    onClick={() => setConfirmReject(true)}
                  >
                    <XCircle size={15} /> Reject
                  </button>
                  <button
                    type="button"
                    className="cb-btn cb-btn-info"
                    disabled={busyKey === `${selected.id}:jira`}
                    onClick={() => void postAction(`/recommendations/${selected.id}/jira`, {}, `${selected.id}:jira`, `Created Jira ticket for ${selected.id}`)}
                  >
                    <Ticket size={15} /> Create Jira Ticket
                  </button>
                </>
              )
            ) : (
              <button type="button" className="cb-btn cb-btn-ink" onClick={() => { setConfirmReject(false); setSelectedId(null); }}>Done</button>
            )
          }
        >
          {selected && (
            <>
              <div className="flex flex-wrap items-center gap-3">
                <StatusPill status={selected.status} />
                <RiskPill risk={selected.risk} />
                <span className="cb-faint text-xs">{formatTime(selected.updated_at)}</span>
              </div>
              <div className="grid gap-1">
                <b className="cb-faint text-xs uppercase tracking-wider">Issue</b>
                <p className="text-[14.5px] font-semibold">{selected.issue}</p>
              </div>
              <div className="grid gap-1">
                <b className="cb-faint text-xs uppercase tracking-wider">AI Suggested Fix</b>
                <p className="cb-muted text-sm">{selected.suggestion}</p>
              </div>
              <div className="grid gap-2">
                <div className="flex items-center justify-between">
                  <b className="cb-faint flex items-center gap-1.5 text-xs uppercase tracking-wider"><Terminal size={13} /> Proposed Command</b>
                  <button type="button" onClick={() => void copyCmd(selected.id, selected.command)} className="cb-muted inline-flex items-center gap-1 text-xs font-semibold hover:underline">
                    {copiedId === selected.id ? <><Check size={13} /> Copied</> : <><ClipboardCopy size={13} /> Copy</>}
                  </button>
                </div>
                <code className="cb-well block break-all rounded-xl p-3 font-mono text-xs">{selected.command}</code>
              </div>
              {selected.execution_result && (
                <div className="cb-well rounded-xl p-3 text-xs">
                  <b className="block pb-1">Execution / Ticket Result</b>
                  <span className="font-mono">{selected.execution_result}</span>
                </div>
              )}
              {isTicketMode && selected.status === "pending" && (
                <p className="cb-faint text-xs">
                  Tip: <b>Approve</b> is paused in Ticket Mode. Switch to <b>SRE Mode</b> in the top bar or Settings to execute fixes.
                </p>
              )}
            </>
          )}
        </Sheet>

        {/* Pill Toasts */}
        <div className="pointer-events-none fixed inset-x-3 bottom-[92px] z-[90] grid justify-items-center gap-2 lg:bottom-5" role="status" aria-live="polite">
          <AnimatePresence>
            {toasts.map((t) => (
              <motion.div
                key={t.id}
                layout
                className="pointer-events-auto flex items-center gap-2.5 rounded-full bg-[var(--cb-pill)] py-2.5 pl-2.5 pr-4 text-[13px] font-semibold text-[var(--cb-on-pill)] shadow-[var(--cb-shadow-pop)]"
                initial={{ opacity: 0, y: 16, scale: 0.96 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                exit={{ opacity: 0, y: 8, scale: 0.98 }}
                transition={{ duration: 0.35, ease: CALM }}
              >
                <span className={`grid h-6 w-6 place-items-center rounded-full ${t.kind === "ok" ? "bg-[var(--cb-mint)] text-[#14202a]" : "bg-[#ef4444] text-white"}`}>
                  {t.kind === "ok" ? <Check size={14} strokeWidth={2.6} /> : <X size={14} strokeWidth={2.6} />}
                </span>
                {t.text}
              </motion.div>
            ))}
          </AnimatePresence>
        </div>
      </div>
    </MotionConfig>
  );
}
