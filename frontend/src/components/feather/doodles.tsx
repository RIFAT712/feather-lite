// Hand-drawn line doodles for hero bands: Feather's world (manuscript pages, an
// ink drop, Bengali and Latin letters, a citation mark, a contest laurel), in one
// pen stroke, coloured with theme tokens so they follow colour themes and dark
// mode. Each doodle has its own spot: nothing overlaps. Static, so nothing to
// pause for reduced motion. Letters are decoration, not words: nothing to translate.
import { cn } from "cn";

const ink = { stroke: "var(--muted-foreground)", strokeWidth: 1.6, strokeLinecap: "round", strokeLinejoin: "round", fill: "none" } as const;

function Sparkle({ x, y, s = 1, faint = false }: { x: number; y: number; s?: number; faint?: boolean }) {
  return (
    <path
      transform={`translate(${x} ${y}) scale(${s})`}
      d="M0 -8 C 1 -2, 2 -1, 8 0 C 2 1, 1 2, 0 8 C -1 2, -2 1, -8 0 C -2 -1, -1 -2, 0 -8 Z"
      {...ink}
      opacity={faint ? 0.45 : 0.8}
    />
  );
}

// Laurel leaves along the stem, alternating sides: [x, y, rotation].
const leaves = [
  [79, 198, -150], [80, 184, -32], [81, 170, -150], [83, 156, -34], [86, 142, -146], [90, 129, -40],
] as const;

/** Wide doodle cluster for the right side of a hero band (viewBox 560 × 240). */
export function HeroDoodles({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 560 240" preserveAspectRatio="xMaxYMid meet" className={cn(className)} aria-hidden="true" focusable="false">
      {/* Laurel sprig: the contest */}
      <path d="M80 214 C 78 182, 81 150, 95 120" {...ink} />
      {leaves.map(([x, y, r], i) => (
        <path key={i} transform={`translate(${x} ${y}) rotate(${r})`} d="M0 0 C 5 -5, 12 -5, 16 0 C 12 5, 5 5, 0 0 Z" {...ink} />
      ))}

      {/* Dotted path: an edit's journey from the laurel, over the letter, to the page */}
      <path d="M100 110 C 118 74, 160 58, 192 70 S 214 92, 226 84" {...ink} strokeDasharray="0.5 7" strokeWidth="2.2" opacity="0.7" />

      {/* Bengali letter */}
      <text x="140" y="206" fontSize="40" fontWeight="600" fontFamily="var(--font-sans)" fill="var(--muted-foreground)" opacity="0.32">অ</text>

      {/* Manuscript pages */}
      <rect x="244" y="74" width="92" height="120" rx="8" transform="rotate(-8 290 134)" {...ink} opacity="0.55" />
      <g transform="rotate(4 300 132)">
        <rect x="254" y="70" width="92" height="120" rx="8" fill="var(--card)" stroke="var(--muted-foreground)" strokeWidth="1.6" />
        <path d="M270 94 H 314" {...ink} strokeWidth="2.6" />
        {[112, 126, 140, 154, 168].map((y, i) => (
          <path key={y} d={`M270 ${y} H ${[330, 322, 328, 306, 316][i]}`} {...ink} opacity="0.55" />
        ))}
      </g>

      {/* Latin letter */}
      <text x="372" y="72" fontSize="24" fontWeight="600" fontFamily="var(--font-sans)" fill="var(--muted-foreground)" opacity="0.26">A</text>

      {/* Ink drop and splash */}
      <path d="M396 112 C 390 122, 386 128, 386 134 a 10 10 0 0 0 20 0 C 406 128, 402 122, 396 112 Z" {...ink} />
      {[[378, 156, 2], [414, 154, 1.6], [420, 138, 1.2]].map(([cx, cy, r], i) => (
        <circle key={i} cx={cx} cy={cy} r={r} fill="var(--muted-foreground)" opacity="0.6" />
      ))}

      {/* Bengali letter and a citation mark: the footnote every article needs */}
      <text x="452" y="96" fontSize="34" fontWeight="600" fontFamily="var(--font-sans)" fill="var(--muted-foreground)" opacity="0.3">ক</text>
      <path d="M470 148 h -6 v 30 h 6 M500 148 h 6 v 30 h -6" {...ink} />
      <path d="M481 154 l 4 -3 v 24" {...ink} />

      <Sparkle x={128} y={146} s={0.6} faint />
      <Sparkle x={214} y={40} s={0.7} />
      <Sparkle x={442} y={196} s={0.8} faint />
      <Sparkle x={526} y={60} s={1} />
    </svg>
  );
}
