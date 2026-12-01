# AGENTS.md

Instructions for AI coding agents (Claude Code, OpenCode, Codex, etc.) working in this repository.

## Project

**Lei RAG** — a learning project: a RAG assistant that answers questions about Brazilian federal laws
(CF, CDC, CLT, Código Civil, Código Penal, LGPD, ECA, Lei do Inquilinato), citing the exact articles.

The full design, schema, API contract and phased roadmap are in **[docs/PLAN.md](docs/PLAN.md)**.
Read it before making changes, and keep it up to date when a decision changes.

The primary goal is **learning how RAG works**. Prefer explicit, readable code over clever abstractions,
and do not introduce RAG/LLM frameworks (LangChain, LangChainGo, Genkit, Eino, …) unless asked.

## Stack

Pinned versions are in [docs/PLAN.md §2](docs/PLAN.md). Use the latest stable releases; check before
adding a dependency and don't downgrade without a reason written in the plan.

- Backend: Go 1.27 + Gin, pgx v5, pgvector-go, **sqlc** (no ORM), goose v3 migrations, goquery.
- Database: PostgreSQL 19 + pgvector 0.8.7 (Podman, `pgvector/pgvector:0.8.7-pg19-trixie`).
- LLM provider: OpenCode Go subscription, OpenAI-compatible API via `github.com/openai/openai-go/v3`
  (base `https://opencode.ai/inference/go/openai/v1/`).
  - Embeddings: `qwen3-embedding-8b` with `dimensions: 1024`.
  - Chat: `hy4-flash-free` (streaming).
- Frontend: TanStack Start (React + TypeScript) in `frontend/`. The browser calls the Go API directly
  (`VITE_API_URL`); there is no server-side proxy.

## Layout

```
backend/cmd/{ingest,api,eval}   entrypoints
backend/internal/config         env loading
backend/internal/lawref         canonical article ids (NormalizeArticle) used everywhere
backend/internal/planalto       fetch, decode, clean, parse Planalto HTML
backend/internal/llm            embeddings + streaming chat client
backend/internal/store          sqlc queries (queries/*.sql) + generated code
backend/internal/rag            chunking, retrieval, memory (condense), prompt, answer
backend/internal/httpapi        Gin handlers, SSE
backend/migrations              goose SQL migrations (also sqlc schema)
backend/data/laws.yaml          list of laws to ingest
backend/data/raw/               cached raw HTML (git-ignored)
backend/eval/questions.yaml     retrieval eval set
frontend/                       TanStack Start app
docs/                           PLAN.md, BACKLOG.md, EVAL_LOG.md
```

## Commands

A backend implementation from `phase-2/fetch-parse` has been integrated, but it predates this
workflow and must be reconciled with the current task contracts and verification policy before
further work. Makefile targets, run from `backend/`:

| Target | Raw command (run from `backend/`) |
|---|---|
| `make db-up` | `podman compose -f ../compose.yaml up -d --wait postgres` |
| `make db-down` | `podman compose -f ../compose.yaml down` (keeps the volume) |
| `make migrate` | `go tool goose -dir migrations postgres "$DATABASE_URL" up` |
| `make sqlc` | `go tool sqlc generate` |
| `make ingest` | `go run ./cmd/ingest` (flags: `--law cdc --dry-run --refetch --max-delete-ratio 0.2`; pass with `ARGS="..."`) |
| `make api` | `go run ./cmd/api` |
| `make eval` | `go run ./cmd/eval` (flags: see PLAN §10; `ARGS="..."`) |
| `make images` | `podman build` of `localhost/lei-rag-api:local`, `localhost/lei-rag-migrate:local` and `localhost/lei-rag-frontend:local` |
| `make app-up` / `make app-down` | start/remove the `api` + `frontend` containers (plus the one-shot `migrate` service) |
| `make check` | `gofmt -l .` (must print nothing) + `go vet ./...` + `go build ./...` |

Frontend (from `frontend/`): `npm install`, `npm run dev`, `npm run build`.

Without `make`, `docker compose up` (or `podman compose up`) from the repo root builds any missing
images, applies the goose migrations through the one-shot `migrate` service, then starts PostgreSQL,
the API and the frontend (`http://localhost:3000`). Ingest remains a host step (`make ingest`).

### Windows notes
The dev machine is Windows 11 (PowerShell + Git Bash, Podman Desktop).
- `make` needs GNU make (`winget install ezwinports.make`) and runs recipes with `sh` from Git Bash.
  If `make` is missing, run the raw command from the table instead.
- In PowerShell, `$DATABASE_URL` is `$env:DATABASE_URL`, or paste the URL from `.env.example`.
- Line endings are LF (`.gitattributes`).

Update this section when commands change.

## Verification policy

Automated tests are not used in this project. Do not add or run `*_test.go` files, test-only
`testdata/`, golden files, fake implementations, `httptest` cases, Vitest/Jest/Playwright suites,
`go test`, `make test`, or `make test-integration`. Do not create replacement tests or fixtures.

Verification combines:

- **Static checks:** `gofmt -l .` (no output), `go vet ./...`, and `go build ./...`, normally via
  `make check`.
- **Dry runs and real infrastructure:** cache-only `ingest --dry-run`, manual database/migration
  inspection, and deliberate real ingestion when the task requires it.
- **Manual inspection:** source review plus `curl`/browser checks of API, SSE, CORS, and UI behavior.
- **Retrieval evaluation:** `make eval` and `docs/EVAL_LOG.md` remain required for retrieval quality;
  evaluation is not an automated test suite.

Record the commands, observed output, and exit codes in `docs/BACKLOG.md`. Historical entries that
mention the former test policy remain unchanged as history.

## Workflow (follow for every task)

Weaker models may do this work, so the process is strict. When in doubt, stop and ask.

1. **Pick the task.** Take the first unchecked task in [PLAN §13](docs/PLAN.md) unless the user names
   another. One task per turn of work. Do not build ahead (no "while I'm here" features).
2. **Read before coding.** Read the PLAN sections the task references, and the existing code it builds
   on. Use the exact names, signatures, file paths and texts given in the plan.
3. **Branch.** Work on `phase-N/<short-name>` created from `main` (one branch per phase is fine). Never
   commit directly to `main`.
4. **Implement + inspect.** Keep the change within the task contract and inspect it manually. Do not
   add automated tests or test-only fixtures.
5. **Check.** Run `make check` (or its raw commands) and the task's *Verify* steps. All must pass.
   Paste the relevant output in your report. Do not claim a check passed if you did not run it.
6. **Record.** Tick the task's checkbox in PLAN §13 only when the current verification evidence is
   documented. If anything in the plan turned out wrong or you had to decide something it doesn't
   cover, update the plan in the same commit. Eval runs go to `docs/EVAL_LOG.md`.
7. **Commit** with a Conventional Commit message (`feat(planalto): parse article headings`), one commit
   per task. Commit generated sqlc code with the change that caused it.
8. **Report** to the user: what was done, the Verify output, any surprises, and the next task.

### Stop and ask the user when
- a *Verify* step still fails after two honest attempts at fixing the code;
- doing the task would mean changing something decided in the plan (versions, schema, API contract,
  models, chunking rules, prompts) or adding a dependency not in PLAN §2;
- real data contradicts the plan (different HTML structure, article counts far from the expected ones);
- a step would spend many tokens: full re-embed, changing `EMBED_MODEL`/`EMBED_DIMS`, the embed-text
  prefix or chunking (all re-embed every chunk);
- you are not sure which article answers an eval question.

### Never
- weaken or bypass a verification step just to make a task appear complete;
- invent article numbers or law text (eval set, prompts) — check the parsed text;
- add or run automated tests, test-only fixtures, goldens, or fakes;
- call Planalto or the LLM in loops; delete `backend/data/raw/`;
- edit an applied migration, commit `.env`, log the API key;
- leave `TODO`s for things the current task was supposed to do.

## Rules

### Secrets and config
- Never commit `.env` or any API key. Read secrets from env only; `.env.example` holds placeholders.
- Model names, dimensions, base URLs, `TOP_K`, `MIN_SCORE` come from config — never hard-code them.

### Database
- All SQL lives in `backend/internal/store/queries/*.sql` and goes through sqlc. Run `make sqlc` after
  editing queries or migrations, and commit the generated code.
- Schema changes = a new goose migration. Never edit an applied migration.
- `EMBED_DIMS` must match `vector(N)` in the schema.

### Planalto ingestion
- Planalto resets connections for non-browser User-Agents: send a browser-like UA.
- Pages are **Windows-1252** with no declared charset. Decode explicitly; never assume UTF-8.
- Revoked text must be removed: `<strike>`, `<s>`, `<del>`, and `style` containing `line-through`.
- Use the disk cache in `backend/data/raw/`. Do not re-download in loops. Keep ≥ 2 s between requests.
- Verify parser changes with cache-only dry runs and manual inspection against Planalto in the browser;
  do not create fixture-based tests.
- Article ids always go through `lawref.NormalizeArticle` (PLAN §4). Never compare raw strings.

### LLM calls
- Go through the `Embedder` / `ChatStreamer` interfaces in `internal/llm`; verify them with deliberate
  real-provider calls and source inspection, not fakes.
- Chat requests send `x-opencode-session` and a project `User-Agent`.
- Stream only `delta.content` to clients; ignore `reasoning` fields.
- Conversation memory is client-side in v1: the server is stateless, receives `history[]`, truncates it
  to `HISTORY_TURNS`, and condenses follow-ups into a standalone question **before** retrieval.
  Retrieval always uses the standalone question; the answer prompt uses the original question + history.
- Don't re-embed unchanged chunks (`content_hash` check). A full re-embed is a deliberate action.

### CORS
- Origins come from `CORS_ALLOWED_ORIGINS` (exact matches). Never use `*` and never enable credentials.
- The CORS middleware is registered before all routes so `OPTIONS` preflights are answered.
- Only allow the methods and headers the frontend actually sends (`GET, POST, OPTIONS`; `Content-Type`).
  If the frontend starts sending a new header, add it to `AllowHeaders` and repeat the manual CORS
  preflight checks in PLAN §8.

### Retrieval quality
- After changing chunking, embed text, or retrieval, run `make eval` and append the results to
  `docs/EVAL_LOG.md`.

### Code style
- Go: `gofmt`/`go vet` clean, `log/slog` for logging, `context.Context` as the first param for I/O,
  wrap errors with `fmt.Errorf("...: %w", err)`. Small packages, no global state besides config wiring.
- TypeScript: strict mode; keep the frontend minimal (no component library).
- User-facing text (prompts, UI) is in Portuguese; code, comments, and docs are in English.

### Scope
- Work phase by phase as listed in `docs/PLAN.md` §13. Tick the checkboxes there as items land.
