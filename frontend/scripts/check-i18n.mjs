// Checks translation files before a translatewiki pull request is merged automatically
// (.github/workflows/translatewiki-automerge.yml). Usage: node check-i18n.mjs <file.json>...
// Fails on: invalid JSON, a message changed in en.json/qqq.json (new indentation alone is fine:
// translatewiki writes tabs), a placeholder ($1, $2...) the English message lacks, a number the
// translation no longer shows, or markup in a message. Keys English no longer has only warn:
// translatewiki drops them on its next export.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { basename, dirname, join } from "node:path";

const files = process.argv.slice(2);
const errors = [];
const warnings = [];
const placeholders = (s) => new Set(String(s).match(/\$\d+/g) || []);
// The $1 in {{PLURAL:$1|...}} only picks a form; it is not shown to the reader.
const shown = (s) => placeholders(String(s).replace(/\{\{\s*PLURAL\s*:\s*\$\d+/gi, "{{PLURAL"));
const git = (...args) => execFileSync("git", args, { encoding: "utf8", maxBuffer: 1 << 26 });
const messagesOf = (json) => {
  const { "@metadata": _, ...messages } = JSON.parse(json);
  return messages;
};

// Keys whose text differs from where this branch left main.
function changedKeys(file) {
  const base = git("merge-base", "origin/main", "HEAD").trim();
  const before = messagesOf(git("show", `${base}:./${file}`));
  const after = messagesOf(readFileSync(file, "utf8"));
  return [...new Set([...Object.keys(before), ...Object.keys(after)])].filter((k) => before[k] !== after[k]);
}

for (const file of files) {
  const name = basename(file);
  if (name === "en.json" || name === "qqq.json") {
    try {
      const changed = changedKeys(file);
      if (changed.length) {
        errors.push(`${name}: English and message documentation are edited in this repository, not by translatewiki (changed: ${changed.join(", ")})`);
      }
    } catch (e) {
      errors.push(`${name}: could not be compared with main (${e.message})`);
    }
    continue;
  }
  let messages;
  try {
    messages = JSON.parse(readFileSync(file, "utf8"));
  } catch (e) {
    errors.push(`${name}: not valid JSON (${e.message})`);
    continue;
  }
  const en = JSON.parse(readFileSync(join(dirname(file), "en.json"), "utf8"));
  for (const [key, value] of Object.entries(messages)) {
    if (key === "@metadata") continue;
    if (typeof value !== "string") {
      errors.push(`${name}: ${key} is not a string`);
      continue;
    }
    if (!(key in en)) {
      warnings.push(`${name}: ${key} is not in en.json`);
      continue;
    }
    const allowed = placeholders(en[key]);
    const extra = [...placeholders(value)].filter((p) => !allowed.has(p));
    if (extra.length) errors.push(`${name}: ${key} uses ${extra.join(", ")}, which the English message does not have`);
    const visible = shown(value);
    const lost = [...shown(en[key])].filter((p) => !visible.has(p));
    if (lost.length) errors.push(`${name}: ${key} no longer shows ${lost.join(", ")}: "${value}"`);
    if (/<\s*[a-z!/]|javascript:/i.test(value) && !/<\s*[a-z!/]/i.test(en[key])) {
      errors.push(`${name}: ${key} contains markup`);
    }
  }
}

for (const w of warnings) console.log(`warning: ${w}`);
for (const e of errors) console.log(`error: ${e}`);
console.log(`check-i18n: ${files.length} file(s), ${errors.length} error(s), ${warnings.length} warning(s)`);
process.exit(errors.length ? 1 : 0);
