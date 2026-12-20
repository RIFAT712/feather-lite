// Fails when a component hard-codes a colour instead of using a theme token.
// Colours live in src/app/globals.css (:root / .dark). Use bg-primary,
// text-muted-foreground, bg-success/10, border-border, shadow-sm ... never
// Tailwind palettes (bg-emerald-500, text-zinc-400, text-white) or literals.
// A line that truly needs a literal ends with `// color-ok: <reason>`.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "src");

// Whole files that cannot use CSS variables, each with its reason.
const allowFiles = [
  [/[\\/]review[\\/]wikiPreviewHelper\.ts$/, "CSS injected into the sandboxed article preview iframe, which cannot read the page's tokens"],
  [/opengraph-image\.tsx$|twitter-image\.tsx$/, "rendered to PNG by next/og, which cannot read CSS variables"],
  [/[\\/]icons[\\/]CodexIcons\.tsx$/, "Wikimedia logo brand colours"],
  [/[\\/]app[\\/]manifest\.ts$/, "web manifest needs literal colours"],
  [/[\\/]app[\\/]layout\.tsx$/, "viewport themeColor needs literal colours"],
  [/[\\/]feather[\\/]illustrations\.tsx$/, "SVG mask gradient (luminance, not a visible colour)"],
];

const palette = /(?<![\w-])(?:[a-z0-9-]+:)*(?:bg|text|border|ring|fill|stroke|from|to|via|outline|divide|decoration|accent|caret|placeholder|shadow)-(?:red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|slate|gray|zinc|neutral|stone)-\d{2,3}(?:\/\S+)?|(?<![\w-])(?:[a-z0-9-]+:)*(?:bg|text|border|ring|fill|stroke|from|to|via)-(?:white|black)(?![\w-])/;
const literal = /#[0-9a-fA-F]{3,8}\b(?![\w-])|\brgba?\(|\bhsla?\(|\boklch\(|\[(?:#|rgb|hsl|oklch)/;

function walk(d, out = []) {
  for (const e of fs.readdirSync(d, { withFileTypes: true })) {
    const p = path.join(d, e.name);
    if (e.isDirectory()) walk(p, out);
    else if (/\.(tsx|ts)$/.test(p)) out.push(p);
  }
  return out;
}

const problems = [];
for (const f of walk(root)) {
  if (allowFiles.some(([re]) => re.test(f))) continue;
  fs.readFileSync(f, "utf8").split("\n").forEach((line, i) => {
    if (line.includes("color-ok:")) return;
    // HTML entities (&#8212;) and URL fragments are not colours.
    const l = line.replace(/&#\d+;|href="[^"]*"|https?:\/\/\S+/g, "");
    const m = l.match(palette) || l.match(literal);
    if (m) problems.push(`${path.relative(path.join(root, ".."), f)}:${i + 1}  ${m[0]}`);
  });
}

if (problems.length) {
  console.error(`Hard-coded colours (${problems.length}). Use theme tokens from src/app/globals.css instead:\n`);
  console.error(problems.join("\n"));
  process.exit(1);
}
console.log("check-colors: no hard-coded colours");
