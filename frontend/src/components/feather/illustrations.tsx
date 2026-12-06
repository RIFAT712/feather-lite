// Feather's own animated illustrations. Pure SVG + CSS (keyframes in globals.css, "fx-*"),
// coloured with theme tokens so they follow the palette and dark mode. No text inside,
// so nothing to translate. Motion stops for prefers-reduced-motion (the final frame shows).
import { cn } from "cn";

type Props = { className?: string };

const quill = "M0 0 C 8 -16, 24 -30, 40 -36 C 34 -22, 22 -8, 5 1 Z";

/** A page being written line by line, its word count ticking up, standings growing and the entry accepted. */
export function WritingScene({ className }: Props) {
  const lines = [
    [0, 150], [1, 128], [2, 142], [3, 96], [4, 136], [5, 70],
  ];
  return (
    <svg viewBox="0 0 480 320" className={cn("fx h-auto w-full", className)} aria-hidden="true" focusable="false">
      <defs>
        <pattern id="fx-dots" width="16" height="16" patternUnits="userSpaceOnUse">
          <circle cx="2" cy="2" r="1.2" fill="var(--border)" />
        </pattern>
        <radialGradient id="fx-fade">
          <stop offset="55%" stopColor="#fff" />
          <stop offset="100%" stopColor="#fff" stopOpacity="0" />
        </radialGradient>
        <mask id="fx-dots-mask">
          <rect width="480" height="320" fill="url(#fx-fade)" />
        </mask>
        <filter id="fx-shadow" x="-20%" y="-20%" width="140%" height="140%">
          <feDropShadow dx="0" dy="6" stdDeviation="8" floodColor="var(--foreground)" floodOpacity="0.08" />
        </filter>
      </defs>
      <rect width="480" height="320" fill="url(#fx-dots)" mask="url(#fx-dots-mask)" />

      {/* The article page */}
      <g filter="url(#fx-shadow)">
        <rect x="150" y="36" width="190" height="236" rx="12" fill="var(--card)" stroke="var(--border)" />
      </g>
      <rect x="170" y="58" width="96" height="10" rx="5" fill="var(--foreground)" opacity="0.75" />
      <rect x="170" y="76" width="60" height="6" rx="3" fill="var(--muted-foreground)" opacity="0.4" />
      <line x1="170" y1="96" x2="320" y2="96" stroke="var(--border)" />
      {lines.map(([i, w]) => (
        <rect
          key={i}
          x="170"
          y={112 + i * 20}
          width={w}
          height="7"
          rx="3.5"
          fill="var(--muted-foreground)"
          opacity="0.32"
          className="fx-write"
          style={{ animationDelay: `${i * 0.55}s` }}
        />
      ))}

      {/* Quill travelling down the lines */}
      <g className="fx-quill" transform="translate(240 216)">
        <path d={quill} fill="var(--primary)" />
        <path d="M5 1 L 36 -33" stroke="var(--primary-foreground)" strokeWidth="1.2" opacity="0.7" />
      </g>

      {/* Word-count chip that rises */}
      <g className="fx-rise">
        <rect x="282" y="20" width="76" height="26" rx="13" fill="var(--accent)" stroke="var(--border)" />
        <path d="M296 33 h10 M296 29 h14 M296 37 h7" stroke="var(--accent-foreground)" strokeWidth="2" strokeLinecap="round" />
        <rect x="318" y="29" width="28" height="8" rx="4" fill="var(--accent-foreground)" opacity="0.8" />
      </g>

      {/* Accepted check */}
      <g className="fx-pop" style={{ transformOrigin: "318px 244px" }}>
        <circle cx="318" cy="244" r="20" fill="var(--success)" />
        <path d="M308 244 l7 7 l13 -14" fill="none" stroke="var(--success-foreground)" strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round" pathLength="1" className="fx-draw" />
      </g>

      {/* Standings card */}
      <g filter="url(#fx-shadow)">
        <rect x="40" y="150" width="128" height="104" rx="12" fill="var(--card)" stroke="var(--border)" />
      </g>
      {[
        [0, 72, "var(--chart-1)"],
        [1, 54, "var(--chart-2)"],
        [2, 38, "var(--chart-3)"],
      ].map(([i, w, c]) => (
        <g key={i as number}>
          <circle cx="60" cy={176 + (i as number) * 26} r="6" fill={c as string} opacity="0.9" />
          <rect x="74" y={172 + (i as number) * 26} width={w as number} height="8" rx="4" fill={c as string} className="fx-grow" style={{ animationDelay: `${0.4 + (i as number) * 0.3}s` }} />
        </g>
      ))}

      {/* Countdown ring */}
      <g filter="url(#fx-shadow)">
        <rect x="358" y="104" width="84" height="84" rx="14" fill="var(--card)" stroke="var(--border)" />
      </g>
      <circle cx="400" cy="146" r="22" fill="none" stroke="var(--muted)" strokeWidth="6" />
      <circle cx="400" cy="146" r="22" fill="none" stroke="var(--primary)" strokeWidth="6" strokeLinecap="round" pathLength="100" strokeDasharray="100" strokeDashoffset="30" className="fx-ring" transform="rotate(-90 400 146)" />
      <circle cx="400" cy="146" r="3" fill="var(--primary)" />

      {/* Sparkles */}
      {[
        [118, 70, 0], [372, 232, 1.2], [440, 64, 2.1], [96, 286, 0.6],
      ].map(([x, y, d], i) => (
        <path key={i} d={`M${x} ${y - 7} L${x + 2} ${y - 2} L${x + 7} ${y} L${x + 2} ${y + 2} L${x} ${y + 7} L${x - 2} ${y + 2} L${x - 7} ${y} L${x - 2} ${y - 2} Z`} fill="var(--chart-3)" className="fx-twinkle" style={{ animationDelay: `${d}s` }} />
      ))}
    </svg>
  );
}

/** A stack of judged pages with a check drawing itself: "queue is clear", "all done". */
export function DoneScene({ className }: Props) {
  return (
    <svg viewBox="0 0 240 170" className={cn("fx h-auto w-full", className)} aria-hidden="true" focusable="false">
      <rect x="66" y="34" width="100" height="120" rx="10" fill="var(--muted)" transform="rotate(-8 116 94)" />
      <rect x="74" y="28" width="100" height="120" rx="10" fill="var(--card)" stroke="var(--border)" transform="rotate(4 124 88)" />
      <rect x="70" y="24" width="100" height="120" rx="10" fill="var(--card)" stroke="var(--border)" />
      {[0, 1, 2, 3].map((i) => (
        <rect key={i} x="84" y={44 + i * 14} width={[64, 52, 60, 36][i]} height="6" rx="3" fill="var(--muted-foreground)" opacity="0.3" />
      ))}
      <g className="fx-pop-once" style={{ transformOrigin: "120px 118px" }}>
        <circle cx="120" cy="118" r="18" fill="var(--success)" />
        <path d="M111 118 l6 6 l12 -13" fill="none" stroke="var(--success-foreground)" strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round" pathLength="1" className="fx-draw-once" />
      </g>
      {[
        [40, 40, "var(--chart-1)", 0], [196, 52, "var(--chart-2)", 0.5], [186, 132, "var(--chart-3)", 1], [52, 128, "var(--chart-4)", 1.5],
      ].map(([x, y, c, d], i) => (
        <circle key={i} cx={x as number} cy={y as number} r="4" fill={c as string} className="fx-float" style={{ animationDelay: `${d}s` }} />
      ))}
    </svg>
  );
}

/** A blank page with a quill hovering over it: nothing here yet / no results. */
export function EmptyScene({ className }: Props) {
  return (
    <svg viewBox="0 0 240 170" className={cn("fx h-auto w-full", className)} aria-hidden="true" focusable="false">
      <rect x="70" y="22" width="100" height="126" rx="10" fill="var(--card)" stroke="var(--border)" />
      {[0, 1, 2, 3, 4].map((i) => (
        <line key={i} x1="86" y1={48 + i * 18} x2={[154, 146, 154, 130, 142][i]} y2={48 + i * 18} stroke="var(--border)" strokeWidth="5" strokeLinecap="round" strokeDasharray="2 9" />
      ))}
      <g className="fx-hover">
        <g transform="translate(150 96)">
          <path d={quill} fill="var(--primary)" />
          <path d="M5 1 L 36 -33" stroke="var(--primary-foreground)" strokeWidth="1.2" opacity="0.7" />
        </g>
      </g>
      <ellipse cx="156" cy="152" rx="16" ry="3" fill="var(--foreground)" opacity="0.08" className="fx-shadow-pulse" />
      <path d="M52 50 l2 5 l5 2 l-5 2 l-2 5 l-2 -5 l-5 -2 l5 -2 z" fill="var(--chart-3)" className="fx-twinkle" />
      <path d="M194 118 l2 5 l5 2 l-5 2 l-2 5 l-2 -5 l-5 -2 l5 -2 z" fill="var(--chart-2)" className="fx-twinkle" style={{ animationDelay: "1.1s" }} />
    </svg>
  );
}
