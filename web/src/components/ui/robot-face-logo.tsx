"use client"

/**
 * Animated SRE Robot Face mark.
 * Tactile, Family/Clay-inspired rounded mascot badge replacing the static pulse icon.
 * - Periodic gentle blink on the visor eyes
 * - Subtle bobbing antenna node tinted by mode (Trust Cobalt = Ticket, Safety Orange = SRE Armed)
 * - Respects prefers-reduced-motion
 */

export interface RobotFaceLogoProps {
  /** True when live SRE execution mode is armed */
  armed?: boolean
  className?: string
}

const ROBOT_CSS = `
.sre-bot{position:relative;display:grid;place-items:center;width:42px;height:42px;border-radius:14px;flex:none;
  background:var(--cb-pill,#0f172a);color:var(--cb-on-pill,#f8fafc);
  box-shadow:0 6px 18px -8px rgba(15,23,42,.45),inset 0 1px 0 rgba(255,255,255,.18);
  transition:transform .28s cubic-bezier(.3,1.6,.5,1),background-color .25s}
.sre-bot[data-armed="true"]{background:#ea580c;color:#fff;box-shadow:0 8px 20px -8px rgba(234,88,12,.55),inset 0 1px 0 rgba(255,255,255,.28)}
@media (hover:hover){button:hover .sre-bot{transform:scale(1.06) rotate(-4deg)}}
.sre-bot-eye{transform-box:fill-box;transform-origin:center;animation:sreBlink 4.6s ease-in-out infinite}
.sre-bot-eye-r{animation-delay:.04s}
@keyframes sreBlink{0%,92%,100%{transform:scaleY(1)}95%,97%{transform:scaleY(0.12)}}
.sre-bot-tip{transform-box:fill-box;transform-origin:center;animation:sreTipPulse 2.4s ease-in-out infinite}
@keyframes sreTipPulse{0%,100%{opacity:.78;transform:scale(1)}50%{opacity:1;transform:scale(1.25)}}
@media (prefers-reduced-motion:reduce){.sre-bot-eye,.sre-bot-tip{animation:none!important}.sre-bot{transition:none}}
`

export function RobotFaceLogo({ armed = false, className }: RobotFaceLogoProps) {
  return (
    <span className={["sre-bot", className].filter(Boolean).join(" ")} data-armed={armed} aria-hidden="true">
      <style>{ROBOT_CSS}</style>
      <svg viewBox="0 0 28 28" width="24" height="24" fill="none">
        {/* Antenna stem & glowing tip */}
        <line x1="14" y1="6.5" x2="14" y2="3.6" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" />
        <circle className="sre-bot-tip" cx="14" cy="2.8" r="1.9" fill={armed ? "#fef08a" : "#38bdf8"} />
        {/* Side ears */}
        <rect x="2.5" y="12" width="2.4" height="5.5" rx="1.2" fill="currentColor" opacity="0.65" />
        <rect x="23.1" y="12" width="2.4" height="5.5" rx="1.2" fill="currentColor" opacity="0.65" />
        {/* Head shell */}
        <rect x="5" y="6.8" width="18" height="16" rx="6" stroke="currentColor" strokeWidth="1.9" />
        {/* Visor */}
        <rect x="7.8" y="10.2" width="12.4" height="7.2" rx="3.2" fill="currentColor" opacity="0.16" />
        {/* Blinking eyes */}
        <rect className="sre-bot-eye" x="10.2" y="12.2" width="2.4" height="3.2" rx="1.2" fill={armed ? "#fef08a" : "#38bdf8"} />
        <rect className="sre-bot-eye sre-bot-eye-r" x="15.4" y="12.2" width="2.4" height="3.2" rx="1.2" fill={armed ? "#fef08a" : "#38bdf8"} />
        {/* Friendly smile */}
        <path d="M11.6 19.8c.7.65 1.5.95 2.4.95s1.7-.3 2.4-.95" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
      </svg>
    </span>
  )
}

export default RobotFaceLogo
