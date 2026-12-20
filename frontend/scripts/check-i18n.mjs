// Checks translation files before a translatewiki pull request is merged automatically
// (.github/workflows/translatewiki-automerge.yml). Usage: node check-i18n.mjs <file.json>...
// Fails on: invalid JSON, English (en.json/qqq.json) changed, a placeholder ($1, $2...) the
// English message lacks, or markup in a message. Keys English no longer has only warn:
// translatewiki drops them on its next export.
import { readFileSync } from "node:fs";
import { basename, dirname, join } from "node:path";

const files = process.argv.slice(2);
const errors = [];
const warnings = [];
const placeholders = (s) => new Set(String(s).match(/\$\d+/g) || []);

for (const file of files) {
  const name = basename(file);
  if (name === "en.json" || name === "qqq.json") {
    errors.push(`${name}: English and message documentation are edited in this repository, not by translatewiki`);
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
    if (/<\s*[a-z!/]|javascript:/i.test(value) && !/<\s*[a-z!/]/i.test(en[key])) {
      errors.push(`${name}: ${key} contains markup`);
    }
  }
}

for (const w of warnings) console.log(`warning: ${w}`);
for (const e of errors) console.log(`error: ${e}`);
console.log(`check-i18n: ${files.length} file(s), ${errors.length} error(s), ${warnings.length} warning(s)`);
process.exit(errors.length ? 1 : 0);
