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

Makefile targets, run from `backend/`. Implemented: `db-up`, `db-down`, `migrate`, `sqlc`, `check`.
Planned for later phases: `ingest`, `api`, `eval`.

```
make db-up        # podman compose up -d postgres
make migrate      # goose up
make sqlc         # sqlc generate
make ingest       # go run ./cmd/ingest            (flags: --law cdc --dry-run --refetch)
make api          # go run ./cmd/api
make eval         # go run ./cmd/eval
make check        # gofmt validation, go vet ./..., go build ./...
```

Frontend (from `frontend/`): `npm install`, `npm run dev`.

### Validation

Automated tests are **not used or required** in this project: no `_test.go` files, no `httptest`,
no HTML fixtures, and no fake-based unit tests. Validate backend changes with raw, portable Go
commands locally (GNU make is not installed on the Windows dev machine):

```
gofmt -l .        # must print nothing
go vet ./...      # must exit 0
go build ./...    # must exit 0
```

`make check` runs those same three checks when make is available. Phases that call for it also use a
manual dry-run or smoke check (for example `ingest --dry-run --law cdc`). Retrieval quality is measured
by the eval set (`make eval`), which is product functionality, not automated testing.

Update this section when commands change.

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
- Use the disk cache in `backend/data/raw/`. Do not re-download on repeated runs or loops. Keep ≥ 2 s
  between requests.
- After parser changes, run `ingest --dry-run --law cdc` and spot-check the output manually.

### LLM calls
- Go through the `Embedder` / `ChatStreamer` interfaces in `internal/llm`. There are no fake-based unit
  tests; validate LLM-backed paths with a manual smoke check against the real provider.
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
  If the frontend starts sending a new header, add it to `AllowHeaders` and verify the preflight
  manually with `curl`.

### Retrieval quality
- After changing chunking, embed text, or retrieval, run `make eval` and append the results to
  `docs/EVAL_LOG.md`.

### Code style
- Go: `gofmt`, `go vet ./...` and `go build ./...` clean (see Validation above), `log/slog` for logging,
  `context.Context` as the first param for I/O, wrap errors with `fmt.Errorf("...: %w", err)`. Small
  packages, no global state besides config wiring.
- TypeScript: strict mode; keep the frontend minimal (no component library).
- User-facing text (prompts, UI) is in Portuguese; code, comments, and docs are in English.

### Scope
- Work phase by phase as listed in `docs/PLAN.md` §13. Tick the checkboxes there as items land.
