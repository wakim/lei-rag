# Lei RAG — Implementation Backlog

Last updated: **2026-11-28**

This file tracks implementation progress. Architecture, schemas, and API contracts remain in
[PLAN.md](PLAN.md). Update task status and verification notes here as work lands, and keep the phase
checklist in `PLAN.md` §13 aligned.

## Progress snapshot

- **Current phase:** Phase 2 — Fetch and parse
- **Completed:** 5 of 21 active planned items (22 original; P2.4 Removed)
- **In progress:** None
- **Blocked:** None
- **Branch:** `phase-2/fetch-parse`
- **Container runtime:** Podman 6.1.4
- **Database:** PostgreSQL 19 + pgvector 0.8.7, running in `rag-postgres-1`
- **Compose file:** `compose.yaml`
- **Persistent volume:** `rag_pgdata`
- **Local tooling:** No system-wide Go install; checks used a portable Go 1.27.4 toolchain at
  `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain`. GNU make is still not installed on this
  Windows machine, so the Makefile targets were not run; their raw command equivalents were.

Status values: **Done**, **In progress**, **Pending**, **Blocked**, **Removed**.

---

## Phase 1 — Setup

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P1.1 | Done | Podman Compose configuration | `compose.yaml` uses `pgvector/pgvector:0.8.7-pg19-trixie`, port 5432, a named volume, and a healthcheck. `podman compose up -d --wait` reports a healthy container; psql confirms pgvector `0.8.7`. |
| P1.2 | Done | Compatibility checks from PLAN §2 | Verified 2026-11-28: sqlc v1.31.1 generates against the Postgres 19 migration; server `19.0`, extension `vector 0.8.7`; HNSW index used by `Index Scan` in `EXPLAIN` (rolled-back vector check). Outcomes recorded in PLAN §2. |
| P1.3 | Done | Go module, Makefile, and config loader | `backend/Makefile`, `go.mod`, `go.sum`, and `internal/config/config.go` are in place. `gofmt -l .` empty, `go vet ./...`, `go build ./...` all exit 0; pgx v5.13.0 and pgvector-go v0.4.1 are direct requires. The original `config_test.go` was removed under the no-tests policy. |
| P1.4 | Done | Initial goose migration and sqlc generation | `go tool sqlc generate` exits 0 and produces `internal/store/{db,models,chunks.sql,laws.sql}.go`; `vector` maps to `pgvector.Vector`. `go tool goose ... up` applied `00001_init.sql` to version 1; psql confirms tables, stored `tsv`, and the three planned indexes. |

**Phase exit:** `make db-up migrate` creates the tables; `go build ./...` passes. Verified with raw
command equivalents on 2026-11-28 (see Recent progress).

---

## Phase 2 — Fetch and parse

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P2.1 | Done | Laws catalog and cached fetcher | Eight-law catalog with YAML v4.0.0 loader validation; Chrome 159 browser User-Agent; disk cache with `--refetch`; 60 s timeout, ≥ 2 s delay, 3-attempt retry with backoff. Final `gofmt -l .`, `go vet ./...`, `go build ./...` all exit 0. |
| P2.2 | Pending | Windows-1252 decoding and HTML cleaning | Accents decode correctly; revoked text is removed from the dry-run output. |
| P2.3 | Pending | Structure parser | Hierarchy paths, canonical articles, notes, and source links are extracted. |
| P2.4 | Removed | Fixture-based parser tests | No longer planned under the no-tests policy; manual dry-run spot checks cover revoked text, `Art. 7º-A`, `§ único`, incisos, and accents. |

**Phase exit:** CDC dry run prints about 119 articles with correct paths and clean text; Art. 49 and
Art. 6 are spot-checked; all eight laws parse without errors.

---

## Phase 3 — Embed and store

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P3.1 | Pending | OpenCode embeddings client | Batching, dimensions, and retries follow the plan; validated with a manual ingest smoke check. |
| P3.2 | Pending | Hash-based ingestion and persistence | Unchanged chunks are skipped; upserts and stale deletion run in a per-law transaction. |

**Phase exit:** Full ingest completes; a second run embeds zero chunks; database counts match parsed
chunk counts.

---

## Phase 4 — Retrieval and evaluation

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P4.1 | Pending | Vector search and debug interface | `SearchChunks` works through `/api/search` or a CLI search command. |
| P4.2 | Pending | Evaluation set and runner | `eval/questions.yaml` and `cmd/eval` run; baseline metrics are recorded in `EVAL_LOG.md`. |

**Phase exit:** Baseline evaluation runs with a target of Hit@6 ≥ 0.8.

---

## Phase 5 — Streaming API and conversation memory

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P5.1 | Pending | Prompt, streaming chat, SSE, and guardrails | `/api/ask` streams the planned events; not-found handling and disconnect cancellation work. |
| P5.2 | Pending | CORS configuration | Allowed and disallowed preflights have the expected headers and status codes when checked manually with `curl`. |
| P5.3 | Pending | Conversation memory | History, question condensing, fallback, history window, and the `meta` event work. |
| P5.4 | Pending | Structured request logging | One `slog` record captures the planned fields without secrets or full history. |
| P5.5 | Pending | Follow-up evaluation cases | Eval reports follow-ups with and without condensing. |

**Phase exit:** A manual `/api/ask` request streams `meta → sources → token… → done`; off-topic input
returns the not-found message without a chat call; the store follow-up retrieves CDC articles.

---

## Phase 6 — Frontend chat

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P6.1 | Pending | TanStack Start chat application | Browser calls the Go API directly, parses SSE, shows per-message sources, supports stop/new conversation, and sends history. |
| P6.2 | Pending | Browser integration checks | No CORS errors appear; preflight `OPTIONS` returns `204` in DevTools. |

**Phase exit:** The online-purchase question streams a cited CDC Art. 49 answer with a working source
link, and the store follow-up shows the rewritten search question.

---

## Phase 7 — Quality pass

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P7.1 | Pending | Retrieval and generation tuning | Tune `MIN_SCORE`, `TOP_K`, embed prefix, and chunk splitting one change at a time using eval results. |
| P7.2 | Pending | Citation post-check | Generated citations are checked against retrieved articles and invalid citations are flagged. |

---

## Phase 8 — Hybrid search and filters

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P8.1 | Pending | Full-text search, RRF, and law filters | `SearchChunksFTS`, reciprocal rank fusion, and optional `laws` filters work in API and UI. |

**Phase exit:** Eval Hit@3 improves over vector-only retrieval, with both results recorded in
`EVAL_LOG.md`.

---

## Optional backlog

| ID | Status | Work item |
|---|---|---|
| O.1 | Pending | LLM or cross-encoder reranking |
| O.2 | Pending | Server-side conversation storage |
| O.3 | Pending | Summarization for older conversation turns |
| O.4 | Pending | Neighbor-article context expansion |
| O.5 | Pending | More laws through Senado APIs and scheduled ingestion |
| O.6 | Pending | Rate limiting |
| O.7 | Pending | Container images for the API and frontend |

---

## Recent progress

- **2026-11-28:** Podman Compose setup landed — `compose.yaml` runs
  `pgvector/pgvector:0.8.7-pg19-trixie` as `rag-postgres-1` with the `rag_pgdata` volume and a
  healthcheck. `backend/Makefile`, `migrations/00001_init.sql`, `sqlc.yaml`, and the
  `internal/store/queries/*.sql` sources were added.
- **2026-11-28:** The Go module and config loader landed — `backend/go.mod`, `backend/go.sum`, and
  `internal/config/config.go` (fails fast on missing vars). The original `config_test.go` was removed
  when the no-tests policy was adopted.
- **2026-11-28 — Phase 1 integration verification (all passed, no commit made):**
  - `go tool sqlc generate` → exit 0; generated `internal/store/{db,models,chunks.sql,laws.sql}.go`
    with `vector` mapped to `pgvector.Vector`.
  - `go get github.com/jackc/pgx/v5@v5.13.0 github.com/pgvector/pgvector-go@v0.4.1` → pgx upgraded
    `v5.12.0 → v5.13.0`, pgvector-go added; `go mod tidy` → exit 0; both are direct requires.
  - `go tool goose -dir migrations postgres "$DATABASE_URL" up` →
    `OK 00001_init.sql (20.02ms)` and `successfully migrated database to version: 1`.
  - `podman exec rag-postgres-1 psql ...` → `server_version 19.0 (Debian 19.0-1.pgdg13+1)`,
    `vector | 0.8.7`, tables `chunks, goose_db_version, laws`, `embedding vector(1024)`,
    `tsv tsvector` with `attgenerated = s` (STORED), and indexes `chunks_embedding_hnsw`
    (`hnsw (embedding vector_cosine_ops)`), `chunks_tsv_gin`, `chunks_law_ordinal` (plus pkey and
    the unique key).
  - Rolled-back `BEGIN … ROLLBACK` checks: generated `tsv` matched
    `to_tsvector('portuguese', content)` (`matches_expression = t`) and `EXPLAIN` used
    `Bitmap Index Scan on chunks_tsv_gin` for a Portuguese `websearch_to_tsquery` (1 hit); `EXPLAIN`
    used `Index Scan using chunks_embedding_hnsw` for cosine `ORDER BY embedding <=> $1`, with scores
    `1` (identical vector) and `0` (orthogonal vector). After `ROLLBACK`,
    `chunks_after_rollback = 0` and `laws_after_rollback = 0`.
  - `gofmt -l .` → empty (both `backend/` and repo root); `go vet ./...` → exit 0, no output;
    `go build ./...` → exit 0, no output. Automated tests are no longer part of validation.
  - Limitations: no system-wide Go install, so the portable Go 1.27.4 toolchain was used;
    `Get-Command make` → not found, so no Makefile target was run — only its raw command equivalent.
- **2026-11-28 — P2.1 landed (no commit made):** Added the eight-law catalog in
  `backend/data/laws.yaml` with YAML v4.0.0 loader validation, and the Planalto fetcher with a
  Chrome 159 browser User-Agent, disk cache plus `--refetch`, 60 s timeout, ≥ 2 s delay between
  requests, and 3-attempt retry with backoff. No live Planalto request was made: P2.1 validation was
  limited to compilation/static checks under the no-tests policy; live fetch/cache behavior remains
  to be exercised during later manual ingestion. Automated tests are not used in this project and no
  `*_test.go` files remain; validation is `gofmt`, `go vet`, `go build` plus manual dry-run/smoke
  checks. Re-verified from `backend/` with the portable Go 1.27.4 toolchain: `gofmt.exe -l .` → no
  output, `go.exe vet ./...` → no output, `go.exe build ./...` → no output (all exit 0);
  `git diff --check` → no output, exit 0. No `go test` was run.

---

## Decision log

| Date | Decision |
|---|---|
| 2026-11-28 | Use Podman instead of Docker as the project's container runtime. Standard Compose configuration lives in `compose.yaml`. |
| 2026-11-28 | No automated tests in this project: validation is `gofmt`, `go vet ./...`, `go build ./...` plus manual dry-run/smoke checks. Retrieval evaluation remains product functionality; P2.4 removed accordingly. |

## Completion rules

- Keep code, comments, and documentation in English; keep user-facing UI text in Portuguese.
- Mark an item **Done** only after its verification steps pass.
- Record retrieval, chunking, embedding-text, and prompt changes in `docs/EVAL_LOG.md` as required by the plan.
- Never commit `.env` files, API keys, or other secrets.
