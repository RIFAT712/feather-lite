# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

The full project guide (architecture, invariants, deployment, database rules, role matrix) is in AGENTS.md and is imported here. Read it before changing anything; this file only adds what AGENTS.md leaves out.

@AGENTS.md

## Running locally: the port mismatch

- The Next.js app proxies `/api/*` and `/auth/*` to **`localhost:8081`** (`frontend/next.config.ts` rewrites). Server components fetch `INTERNAL_API_URL`, which defaults to `http://127.0.0.1:8081` (`frontend/src/lib/server-api.ts`).
- The Go server defaults to **8080** (`backend/internal/config/config.go`). To run both together, start the backend with `PORT=8081` (PowerShell: `$env:PORT="8081"; go run ./cmd/server`).
- In production `start-toolforge.sh` (the `Procfile` entry) runs the committed Linux binary on 8081 and `next start` on 8000 in the same container.
- The frontend's `predev` and `prebuild` scripts regenerate the i18n manifest (`frontend/scripts/generate-i18n-manifest.mjs`). Run `pnpm manifest:i18n` after adding a locale file when you are not running dev or build.

## Single tests

From `backend/`:
```powershell
go test -count=1 ./internal/handlers -run TestSubmit      # one package, tests matching a regex
go test -count=1 ./internal/wikitext -run TestSelfClosingRefDoesNotSwallowProse -v
```
The frontend has no test runner. Verify it with the `tsc` command in AGENTS.md section 8.

## Where things live

- Almost every HTTP endpoint is in `backend/internal/handlers/handlers.go` (about 5.4k lines); chat, discussions, notifications and the aggregate cache (`aggcache.go`) have their own files beside it. Routes are registered in `backend/cmd/server/main.go`. Find a handler by grepping for its route path in `main.go`.
- Two backend packages are missing from the AGENTS.md tree: `internal/datagen` (the data-generation counter that invalidates cached aggregates, see AGENTS.md 5.N) and `internal/moderator` (chat message severity scoring: warning, timeout).
- `frontend/src/lib/api.ts` is the browser API client (relative `/api`). `frontend/src/lib/server-api.ts` holds the SSR fetchers (internal URL, `no-store`).
- `graphify-out/` holds a generated knowledge graph of the codebase (see the graphify skill). It can be stale, so check its answers against the code.
