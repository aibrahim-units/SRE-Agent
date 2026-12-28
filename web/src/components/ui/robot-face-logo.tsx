"use client"

/**
 * Animated AI Robot Mascot badge.
 * Clean original vector inspired by modern glossy AI robot head marks:
 * - Soft floating head bob
 * - Glowing visor with periodic blinking eyes (squint happily on hover)
 * - Rounded side headphones / ear pods & floating sparkle indicator
 * - Mode-reactive palette: cool cyan/cobalt in Ticket mode, warm amber/orange when SRE mode is armed
 * - Respects prefers-reduced-motion
 */

export interface RobotFaceLogoProps {
  /** True when live SRE execution mode is armed */
  armed?: boolean
  className?: string
}

const ROBOT_CSS = `
.sre-bot{position:relative;display:grid;place-items:center;width:44px;height:44px;border-radius:15px;flex:none;
  background:radial-gradient(120% 120% at 30% 15%,#1e293b 0%,#0f172a 68%,#020617 100%);
  box-shadow:0 8px 20px -10px rgba(15,23,42,.55),inset 0 1px 0 rgba(255,255,255,.22),inset 0 0 0 1px rgba(148,163,184,.18);
  transition:transform .3s cubic-bezier(.3,1.6,.5,1),box-shadow .25s,background .25s}
.sre-bot[data-armed="true"]{
  background:radial-gradient(120% 120% at 30% 15%,#fb923c 0%,#ea580c 68%,#9a3412 100%);
  box-shadow:0 10px 22px -10px rgba(234,88,12,.68),inset 0 1px 0 rgba(255,255,255,.32),inset 0 0 0 1px rgba(254,215,170,.35)}
.sre-bot-svg{display:block;animation:sreBotFloat 3.4s ease-in-out infinite;transform-origin:50% 60%}
@keyframes sreBotFloat{0%,100%{transform:translateY(0)}50%{transform:translateY(-1.8px)}}
.sre-bot-eye{transform-box:fill-box;transform-origin:center;animation:sreBotBlink 4.2s ease-in-out infinite}
.sre-bot-eye-r{animation-delay:.04s}
@keyframes sreBotBlink{0%,90%,100%{transform:scaleY(1)}94%,96%{transform:scaleY(0.1)}}
.sre-bot-spark{transform-box:fill-box;transform-origin:center;animation:sreBotSpark 2.6s ease-in-out infinite}
@keyframes sreBotSpark{0%,100%{transform:scale(.85) rotate(0deg);opacity:.72}50%{transform:scale(1.18) rotate(22deg);opacity:1}}
.sre-bot-ant{transform-box:fill-box;transform-origin:center;animation:sreBotAnt 2s ease-in-out infinite}
@keyframes sreBotAnt{0%,100%{opacity:.8;transform:scale(1)}50%{opacity:1;transform:scale(1.25)}}
@media (hover:hover){
  button:hover .sre-bot{transform:scale(1.07) rotate(-4deg)}
  button:hover .sre-bot-eye{animation:none;transform:scaleY(0.45) translateY(-0.5px)}
}
@media (prefers-reduced-motion:reduce){
  .sre-bot-svg,.sre-bot-eye,.sre-bot-spark,.sre-bot-ant{animation:none!important}
  .sre-bot{transition:none}
}
`

export function RobotFaceLogo({ armed = false, className }: RobotFaceLogoProps) {
  const accent = armed ? "#fef08a" : "#38bdf8"
  const accentSoft = armed ? "#fde047" : "#7dd3fc"
  return (
    <span className={["sre-bot", className].filter(Boolean).join(" ")} data-armed={armed} aria-hidden="true">
      <style>{ROBOT_CSS}</style>
      <svg className="sre-bot-svg" viewBox="0 0 36 36" width="32" height="32" fill="none">
        <defs>
          <linearGradient id="botShell" x1="10" y1="7" x2="26" y2="30" gradientUnits="userSpaceOnUse">
            <stop offset="0" stopColor="#ffffff" />
            <stop offset="0.7" stopColor="#e2e8f0" />
            <stop offset="1" stopColor="#cbd5e1" />
          </linearGradient>
          <linearGradient id="botVisor" x1="9" y1="13" x2="27" y2="25" gradientUnits="userSpaceOnUse">
            <stop offset="0" stopColor="#0f172a" />
            <stop offset="1" stopColor="#1e293b" />
          </linearGradient>
        </defs>

        {/* AI sparkle top-right */}
        <path
          className="sre-bot-spark"
          d="M29.2 5.4l.75 1.85 1.85.75-1.85.75-.75 1.85-.75-1.85-1.85-.75 1.85-.75.75-1.85Z"
          fill={accentSoft}
        />

        {/* Antenna */}
        <line x1="18" y1="9.6" x2="18" y2="6.2" stroke="#cbd5e1" strokeWidth="1.9" strokeLinecap="round" />
        <circle className="sre-bot-ant" cx="18" cy="4.9" r="2.2" fill={accent} />

        {/* Rounded headphone ears */}
        <rect x="3.5" y="15.2" width="4" height="8.6" rx="2" fill={armed ? "#fed7aa" : "#93c5fd"} />
        <rect x="28.5" y="15.2" width="4" height="8.6" rx="2" fill={armed ? "#fed7aa" : "#93c5fd"} />

        {/* Glossy rounded head shell */}
        <rect x="6.5" y="9.4" width="23" height="20" rx="9" fill="url(#botShell)" />
        {/* Top specular highlight */}
        <path d="M11.8 11.9c2.1-1.1 10.3-1.1 12.4 0" stroke="#ffffff" strokeWidth="1.4" strokeLinecap="round" opacity="0.9" />

        {/* Dark glass visor */}
        <rect x="9.3" y="13.8" width="17.4" height="10.4" rx="5" fill="url(#botVisor)" />
        {/* Visor reflection */}
        <path d="M12.2 15.6h5.5" stroke="#ffffff" strokeWidth="1.1" strokeLinecap="round" opacity="0.28" />

        {/* Glowing blinking eyes */}
        <rect className="sre-bot-eye" x="12.7" y="16.9" width="3.3" height="4.4" rx="1.65" fill={accent} />
        <rect className="sre-bot-eye sre-bot-eye-r" x="20" y="16.9" width="3.3" height="4.4" rx="1.65" fill={accent} />

        {/* Subtle friendly mouth glow */}
        <path d="M15.8 26.6c.75.55 1.45.8 2.2.8s1.45-.25 2.2-.8" stroke="#64748b" strokeWidth="1.5" strokeLinecap="round" />
      </svg>
    </span>
  )
}

export default RobotFaceLogo
