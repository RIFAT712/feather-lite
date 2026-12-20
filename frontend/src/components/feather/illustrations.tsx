/* Feather's drawings (board decision 20 Dec 2026, docs/board/2026-12-20-illustrations.md).
   One family: drawn on the grid they render at (never scaled, so the 1.5px line
   stays 1.5px), round caps and joins, ink in currentColor (muted-foreground),
   one --primary accent per drawing, the only fill a flat --muted paper shape.
   Static: no loops. */
import type { ReactNode } from "react";

function Drawing({ w, h, className = "", children }: { w: number; h: number; className?: string; children: ReactNode }) {
  return (
    <svg
      aria-hidden="true"
      width={w}
      height={h}
      viewBox={`0 0 ${w} ${h}`}
      className={`shrink-0 text-muted-foreground ${className}`}
    >
      {children}
    </svg>
  );
}

const ink = {
  fill: "none",
  stroke: "currentColor",
  strokeWidth: 1.5,
  strokeLinecap: "round",
  strokeLinejoin: "round",
} as const;
const paper = { fill: "var(--muted)" };
const accent = { stroke: "var(--primary)" };

/** The jury's queue is empty: pages stacked and done, the quill back in the ink. 160px. */
export function QueueDoneDrawing({ className }: { className?: string }) {
  return (
    <Drawing w={160} h={160} className={className}>
      <path {...paper} d="M26 116C18 92 28 60 52 46c24-14 60-16 80 2 18 16 18 48 6 68-12 22-50 28-76 24-18-3-31-12-36-24Z" />
      <g {...ink}>
        {/* the stack: two pages peeking behind, edges left open */}
        <path d="M40 66v56h44" />
        {/* the top page */}
        <path d="M46 59h33l11 11v46H46z" />
        <path d="M54 78h26M54 86h29M54 94h20M54 102h25" />
        {/* the inkwell */}
        <path d="M109 105h20l3 21h-26z" />
        <path d="M111 105v-5h16v5" />
        {/* the quill resting in it */}
        <path d="M121 101 141 41" />
        <path d="M126 86c-6-16 1-33 15-45" />
        <path d="M141 41c3 17-3 33-13 43" />
        <path d="M79 59v11h11" />
      </g>
      {/* the ink in the well */}
      <path {...ink} {...accent} d="M109 112h20" />
    </Drawing>
  );
}

/** Nothing here yet: an open notebook, its right page still blank under a pencil. 160px. */
export function EmptyNotebookDrawing({ className }: { className?: string }) {
  return (
    <Drawing w={160} h={160} className={className}>
      <path {...paper} d="M22 108c-6-26 8-52 34-62 26-10 62-8 80 12 16 18 10 48-8 64-20 18-58 20-80 10-12-6-23-13-26-24Z" />
      <g {...ink}>
        <path d="M28 57c17-7 36-5 52 4v60c-16-8-35-10-52-4z" />
        <path d="M132 57c-17-7-36-5-52 4v60c16-8 35-10 52-4z" />
        <path d="M36 72c12-3 25-2 36 3M36 84c12-3 25-2 36 3M36 96c10-3 20-2 30 2" />
        {/* the pencil, laid across the gutter */}
        <g transform="translate(94 110) rotate(-50)">
          <path d="M0-4h50M0 4h50M50-4v8M41-4v8" />
          <path d="M0-4-12 0 0 4" />
        </g>
      </g>
      {/* its lead */}
      <g transform="translate(94 110) rotate(-50)">
        <path {...ink} {...accent} d="M-12 0-7-1.7M-12 0-7 1.7" />
      </g>
    </Drawing>
  );
}

/** Sign-in: a quill finishing a line of script on a page. 360x260. */
export function WritingDrawing({ className }: { className?: string }) {
  return (
    <Drawing w={360} h={260} className={className}>
      <path {...paper} d="M38 150C26 96 62 44 122 30c60-14 150-8 192 30 36 32 34 96 0 130-36 36-120 46-188 36-46-7-80-36-88-76Z" />
      <g {...ink} transform="rotate(-2 150 134)">
        {/* the page */}
        <path d="M62 44h158l18 18v162H62z" />
        <path d="M220 44v18h18" />
        <path d="M82 80h128M82 96h96" />
        <path d="M82 152h116M82 168h86M82 184h104" />
        {/* the quill, its tip at the end of the line */}
        <path d="M193 124 280 36" />
        <path d="M228 89c-2-24 16-44 54-55" />
        <path d="M282 34c-4 28-20 44-48 50" />
        {/* the line being written */}
        <path
          {...accent}
          d="M82 126c8-10 16-14 18-6 2 7-8 12-4 14 5 2 12-12 18-14 6-2 4 10 8 10 6 0 10-14 18-12 6 2-2 12 4 12 6 0 12-12 18-12 5 0 4 8 9 8 6 0 12-8 18-8 4 0 3 4 4 6"
        />
      </g>
    </Drawing>
  );
}
