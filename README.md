# Lei RAG

A learning project: a Retrieval-Augmented Generation (RAG) assistant that answers questions about
Brazilian federal laws and cites the exact articles it used. Every RAG step is written by hand (no
LangChain-style framework): fetching and cleaning Planalto pages, chunking by article, embeddings,
pgvector + full-text retrieval with RRF, conversation memory and a streaming answer.

Laws indexed: Constituição Federal (with ADCT), CDC, CLT, Código Civil, Código Penal, LGPD, ECA and
Lei do Inquilinato.

> Answers are informational and do not replace legal advice.

![Workspace in light theme: conversations and law filter on the left, the answer with citation chips in the center, and the cited article in the source inspector on the right](docs/screenshots/workspace-light.png)

## Screenshots

| Dark theme | Empty state |
|---|---|
| ![Workspace in dark theme](docs/screenshots/workspace-dark.png) | ![Empty state with example questions](docs/screenshots/empty-light.png) |

| Mobile | Mobile drawer |
|---|---|
| <img src="docs/screenshots/mobile-dark.png" alt="Single-column layout on a phone" width="260"> | <img src="docs/screenshots/mobile-drawer-dark.png" alt="Drawer with saved conversations and the law filter on a phone" width="260"> |

## Features

- **Answers with citations.** `[CDC, art. 49]` in an answer becomes a chip that opens the cited
  article: law, article, path, similarity score, full text and a link to Planalto.
- **Streaming.** Tokens arrive over SSE and a running answer can be stopped (the partial text is
  kept).
- **Follow-up questions.** The server condenses a follow-up into a standalone question before
  retrieval; the UI shows it as `Busca: …`. An optional rolling summary covers older turns.
- **Law filter.** Restrict retrieval to some laws; chunk counts come from `GET /api/laws`.
- **Workspace UI.** Conversation rail, chat and source inspector in three columns, collapsing to two
  columns and then to one column with a drawer. Light/dark theme that follows the OS on first visit.
- **Conversations stay in the browser.** Saved in `localStorage`; the API is stateless.
- **Retrieval evaluation.** `make eval` scores retrieval (and optionally answers) against
  `backend/eval/questions.yaml`; results are logged in [`docs/EVAL_LOG.md`](docs/EVAL_LOG.md).

## Architecture

```
Planalto HTML ──ingest──▶ PostgreSQL + pgvector ◀──retrieve── Go API (Gin, SSE) ◀──fetch── TanStack Start
 (Windows-1252,            chunks per article,                  vector + FTS + RRF,            (React, browser
  cached on disk)          embeddings, tsvector                 condense, prompt, stream        calls the API)
```

| Part | Stack |
|---|---|
| Backend | Go 1.27, Gin, pgx v5, pgvector-go, sqlc, goose, goquery |
| Database | PostgreSQL 19 + pgvector 0.8.7 (Podman) |
| LLM | OpenCode Go (OpenAI-compatible): `qwen3-embedding-8b` (1024 dims) and a chat model |
| Frontend | TanStack Start, React, TypeScript, Tailwind CSS 4 |

## Running locally

Requirements: Go 1.27, Node.js 26, Podman (with Compose) and GNU make. An OpenCode Go API key is
needed for embeddings and chat.

```bash
cp .env.example .env              # fill in OPENCODE_API_KEY
cd backend
make db-up                        # PostgreSQL + pgvector
make migrate
make ingest                       # fetch, parse, embed (uses the cache in data/raw/)
make api                          # http://localhost:8080
```

```bash
cd frontend
cp .env.example .env              # VITE_API_URL=http://localhost:8080
npm install
npm run dev                       # http://localhost:3000
```

Other targets (from `backend/`): `make check` (gofmt, vet, build), `make eval`, `make images`,
`make app-up` / `make app-down` (API and frontend containers). Without `make`, the raw commands are
listed in [`AGENTS.md`](AGENTS.md).

### Everything in containers

With Podman or Docker plus Compose, no make is needed:

```bash
cp .env.example .env       # fill in OPENCODE_API_KEY
docker compose up          # or docker-compose up
```

Compose builds any missing image, runs the goose migrations once, then starts PostgreSQL, the API
(`http://localhost:8080`) and the frontend (`http://localhost:3000`). Ingest is still a deliberate
host step — run `make ingest` in `backend/` once so there is text to answer from. `docker compose
down` stops everything and keeps the database volume.

## Documentation

- [`docs/PLAN.md`](docs/PLAN.md) — design, schema, API contract and the phased roadmap.
- [`docs/BACKLOG.md`](docs/BACKLOG.md) — progress and verification evidence per task.
- [`docs/EVAL_LOG.md`](docs/EVAL_LOG.md) — retrieval and answer evaluation runs.
- [`docs/design/OPTION_B_WORKSPACE_PLAN.md`](docs/design/OPTION_B_WORKSPACE_PLAN.md) — workspace UI spec.
- [`AGENTS.md`](AGENTS.md) — rules and workflow for AI coding agents.
