# Lei RAG — Implementation Backlog

Last updated: **2026-11-30**

This file tracks implementation progress. Architecture, schemas, and API contracts remain in
[PLAN.md](PLAN.md). Update task status and verification notes here as work lands, and keep the phase
checklist in `PLAN.md` §13 aligned.

> **Historical branch record:** these entries describe the former `phase-2/fetch-parse` Podman and
> no-tests workflow. The current `main` workflow and task contracts in `AGENTS.md` and `PLAN.md` §13
> take precedence; completed entries here do not automatically satisfy the current Verify steps.

## Progress snapshot

- **Current phase:** Phase 10 complete (Workspace UI on `phase-10/workspace-ui`, not merged)
- **PLAN checklist:** 61 complete, 0 open (Phases 1–8: 41; Phase 9: 12; Phase 10: 8)
- **Next task:** none; unscheduled items remain under PLAN §13 "Later / optional"
- **In progress:** None (`phase-9/later-optional`, not merged)
- **Blocked:** None
- **Branch:** `phase-8/law-filter-ui` (created from `main` at `b776047`; merged to `main` by fast-forward)
- **Container runtime:** Podman 6.1.4
- **Database:** PostgreSQL 19 + pgvector 0.8.7 in `rag-postgres-1` (stopped after the P8.2 browser smoke; `rag_pgdata` preserved)
- **Compose file:** `compose.yaml`
- **Persistent volume:** `rag_pgdata`
- **Local tooling:** No system-wide Go install; checks use the portable Go 1.27.4 toolchain at
  `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain`. GNU make 4.4.1 is installed locally via
  winget; Makefile checks run from Git Bash with the local tools supplied through the session PATH.
  No system-wide Node.js install: Phase 6 uses the portable Node.js **26.13.1** / npm **11.20.0**
  from `C:\Users\wakim\AppData\Local\Temp\opencode\node-v26.13.1-win-x64`, added to the session PATH.

- **External commit:** `compose.yaml` was edited outside task 6.1 at 2026-11-30 17:18 (PostgreSQL
  port now `127.0.0.1:5432:5432`) and committed externally as `067fb18` before the frontend commit. It
  is not part of either frontend task commit.

Status values: **Done**, **In progress**, **Pending**, **Blocked**, **Removed**.

---

## Phase 1 — Setup

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P1.1 | Done | Podman Compose configuration | `compose.yaml` uses `pgvector/pgvector:0.8.7-pg19-trixie`, port 5432, a named volume, and a healthcheck. `podman compose up -d --wait` reports a healthy container; psql confirms pgvector `0.8.7`. |
| P1.2 | Done | Compatibility checks from PLAN §2 | Verified 2026-11-28: sqlc v1.31.1 generates against the Postgres 19 migration; server `19.0`, extension `vector 0.8.7`; HNSW index used by `Index Scan` in `EXPLAIN` (rolled-back vector check). Outcomes recorded in PLAN §2. |
| P1.3 | Done | Config loader | `Config.Load()` reads every PLAN §11 backend variable with the planned defaults and types, uses the nearest `.env` without mutating the process environment, gives explicit environment values precedence (including empty values), applies the condense-model fallback, and validates dimensions, TOP_K, MIN_SCORE and CORS. `RequireDB()` / `RequireLLM()` name missing variables. Table-driven tests cover defaults, overrides, precedence, `.env` discovery/absence, invalid numbers, validation boundaries and required settings. Portable Go 1.27.4 `gofmt`, `go vet`, `go test`, focused config tests, `go build` and `git diff --check` all pass; no external services were called. |
| P1.4 | Done | Migration + sqlc reconciliation | `00002_reconcile_schema.sql` adds `laws.aliases` and `chunks.source_url`, backfills all 3,266 existing chunk URLs from their law, and enforces `NOT NULL`; `00001_init.sql` is unchanged. All 12 PLAN §5 queries are present, FTS now uses the planned OR query, and generated sqlc code is committed. Goose reached version 2; psql confirms stored `tsv`, HNSW/GIN/law-ordinal indexes, zero null aliases and zero null/mismatched source URLs. sqlc generation, build, vet, tests, gofmt and diff checks pass. HNSW served cosine ordering in `EXPLAIN ANALYZE` with sequential scans disabled; the OR query returned 396 matches versus 0 for the old AND form. |
| P1.5 | Done | Makefile | All ten targets match `AGENTS.md` → Commands; `../.env` is included and exported when present; only ingest and eval forward `ARGS`. Recipes run under POSIX `sh` in Git Bash. Verified with GNU make 4.4.1 and portable Go 1.27.4: `make db-up migrate sqlc test`, `make check`, `git diff --check`, an environment-only check confirming `DATABASE_URL` came from `../.env`, goose reporting no migrations to run at version 2, and sqlc leaving generated code unchanged. No ingest/eval/provider call was made. |

**Phase exit:** `make db-up migrate` creates the tables; `go build ./...` passes. Verified through the
Makefile targets on 2026-11-28 (see Recent progress).

---

## Phase 2 — Fetch and parse

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P2.1 | Done | Laws catalog and cached fetcher | Eight-law catalog with YAML v4.0.0 loader validation; Chrome 159 browser User-Agent; disk cache with `--refetch`; 60 s timeout, ≥ 2 s delay, 3-attempt retry with backoff. Final `gofmt -l .`, `go vet ./...`, `go build ./...` all exit 0. |
| P2.2 | Done | Windows-1252 decoding and HTML cleaning | New `internal/planalto/decode.go` (charmap.Windows1252 → UTF-8) and `clean.go` (goquery: strips revoked `strike`/`s`/`del`/`line-through`, header table, scripts, images; normalized `<p>` blocks joined by newlines). goquery v1.14.0 and x/text v0.44.0 added. Manual check on cached CDC HTML: 547 cleaned blocks, accents and Art. 6 / Art. 49 intact, header and revoked text absent; synthetic edge checks passed. Independent review passed with no findings. Portable Go 1.27.4 checks from `backend/`: `gofmt -l .` empty, `go vet ./...`, `go build ./...`, `git diff --check` all exit 0. No automated tests or `go test` run. |
| P2.3 | Done | Structure parser | Hierarchy parser for PARTE / LIVRO / TÍTULO / CAPÍTULO / SEÇÃO / SUBSEÇÃO paths; canonical and suffixed articles; caput, `§`, `§ único`, incisos and alíneas in one article; annotations in separate `notes`; fully revoked articles discarded; official `SourceURL`. Minimal CLI `--law --dry-run`. CDC parsed from cache with no network. Verified 2026-11-28: CDC dry run exit 0 with 130 articles, all with paths and source links, no empty previews; all eight laws parse. See Recent progress for details. |
| P2.4 | Done | Decode + clean | Reconciled `clean.go` with `Decode([]byte) (string, error)` and `Blocks(html string) ([]string, error)`; kept `CleanText` as a thin compatibility wrapper and preserved parser/dry-run behavior. A 728-byte Windows-1252 fixture verifies `ção` (`E7 E3 6F`), accents, all revoked-text forms, header/script/image removal, NBSP/whitespace normalization, empty-block removal and document order. Focused tests, `make check`, `git diff --check` and the cache-only CDC dry run (130 articles/chunks, zero embeddings/tokens, unreachable proxies, unchanged cache hash) passed. This supersedes the historical no-tests `Removed` entry. |
| P2.5 | Done | Real fixtures | Added seven binary Windows-1252 excerpts copied byte-for-byte from the existing raw cache: CDC arts. 1–7 and 49, LGPD art. 7 with `<strike>` and `line-through`, CLT around art. 59-A, CC around art. 1.000, CF arts. 249–250 plus the ADCT heading and art. 1, and CDC art. 110 with its quoted block. Every fixture is below 20,000 bytes; required markers, exact source slices, unchanged cache hashes and non-UTF-8 accent bytes were checked programmatically. `go test ./internal/planalto/`, `make check` and `git diff --check` passed without external service calls. |
| P2.6 | Done | Structure parser | Implemented `Parse([]string, Law)` and the approved anchor-preserving `ParseWithAnchors([]Block, Law)` / `ParseWithAnchorsStats` companions. Blocks are normalized before regex matching; hierarchy names and lower-level clearing, canonical/suffixed/ADCT ids, article bodies, notes, veto/revocation drops and counts, quoted blocks, ordinals, duplicate errors and real-anchor/source-label text-fragment URLs are covered by deterministic fixture tests. `BlocksWithAnchors` retains anchor metadata without changing `Blocks`; ingest uses the anchored stats path and reports dropped articles. The CLT enacting-decree preamble is excluded so every emitted id remains canonical. Added byte-exact cached fixtures for wholly vetoed/revoked articles and the CLT preamble. Portable Go 1.27.4 and GNU Make 4.4.1 from Git Bash: `go test ./internal/planalto/`, `make check` and `git diff --check` passed; no external service, ingest, eval or embedding call was made. |
| P2.7 | Done | Chunker | Retained the existing `ChunkArticles(articles, law, model, dims)` implementation and `Chunk` fields after approved PLAN contract reconciliation: Go cannot share a package-level name between the function and type, and model/dimensions are required for the length-prefixed SHA-256 hash. Added only the three required deterministic tests: short article produces one `part = 0` chunk; a 15,000-character synthetic article splits at `§` boundaries into contiguous parts `1..n`, each with one caput prefix and at most 6,000 bytes; `embed_text` matches the exact context format. Portable Go 1.27.4 and GNU Make 4.4.1 from Git Bash: `go test ./internal/rag/`, `make check` and `git diff --check` passed without external service, ingest, eval or embedding calls. Independent review passed with no findings. |

**Phase exit:** CDC dry run prints about 119 articles with correct paths and clean text; Art. 49 and
Art. 6 are spot-checked; all eight laws parse without errors. **Verified on 2026-11-28:** the dry run
printed 130 articles (119 base numbers + 11 suffixed) with correct paths and clean text; Art. 49 and
Art. 6 were spot-checked and all eight laws parsed without errors (see P2.3).

---

## Phase 3 — Embed and store

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P3.1 | Done | OpenCode embeddings client | Added `internal/llm/embed.go`: `Embedder.Embed(ctx, texts) ([][]float32, error)` using `openai-go/v3` v3.108.0; model/dims/base URL from config, API key never logged. Sequential batches of ≤64, output order preserved via provider indices; empty input returns no vectors (no request), empty-string input rejected. SDK retries disabled; bounded retries only on 429/5xx with exponential backoff and context cancellation; other 4xx/transport errors fail immediately. Response validation: nil response, count, index range/duplicates, exact `EMBED_DIMS`, non-finite values. Independent review: PASS, no findings. Real-provider smoke: empty input → 0 vectors; 65 inputs → 65 finite vectors of 1024 dims, batches `[64, 1]`, prompt_tokens 695 and 11, 2.635 s. Portable Go 1.27.4 checks from `backend/`: `gofmt -l .`, `go vet ./...`, `go build ./...`, `git diff --check` all exit 0. No automated tests or `go test`; no artificial 429/5xx calls, mocks, tests, or fixtures. |
| P3.2 | Done | Hash-based ingestion and persistence | Added `internal/rag/chunk.go` (article chunking, caput repetition, `embed_text`, length-prefixed SHA-256 of text+model+dims) and rebuilt `cmd/ingest` (optional `--law`, provider calls before the per-law transaction, duplicate-key guard, per-law report). Two sqlc queries added (`GetLawIDBySlug`, `UpdateChunkMetadata`) and generated code refreshed; no schema migration needed. Independent review: PASS, no objective findings after fixes. Portable Go 1.27.4 checks from `backend/`: `gofmt -l .` clean, `go vet ./...`, `go build ./...`, `git diff --check` exit 0. First full real ingest created 3,266 embeddings using 775,207 provider prompt_tokens; second full ingest created 0 embeddings, skipped all 3,266, used 0 tokens, deleted 0 stale chunks, with identical DB id/content_hash/embedding fingerprints. Zero duplicate `(article, part)` keys, zero bad part sequences/shared ordinals/article ordinals, no null or wrong-dimension embeddings. Full details in Recent progress. |

**Phase exit:** Full ingest completes; the DB chunk count equals the sum of per-law `Chunks gerados`
from the ingest report (split articles add `part = 1..n` rows, so it can exceed the article count);
a second run embeds zero chunks; `(article, part)` keys are unique and persisted per-law counts match
the report. **Verified on 2026-11-28:** 3,247 articles → 3,266 chunks across eight laws; second run
embedded 0, skipped 3,266, used 0 tokens and deleted 0 stale chunks, with identical database
fingerprints for ids, content hashes and embedding vectors (see P3.2).

---

## Phase 4 — Retrieval and evaluation

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P4.1 | Done | Vector search and debug interface | Implemented `internal/rag/retrieve.go` and the `cmd/search` CLI using the existing `SearchChunks` query, with TOP_K/MIN_SCORE from config. Independent review found no code issues; its documentation-status finding was fixed. Portable Go 1.27.4 `gofmt -l .`, `go vet ./...`, `go build ./...` and `git diff --check` pass. Real provider/PostgreSQL search returned six hits with CDC Art. 49 first (score 0.6910); TOP_K=2 returned two hits and MIN_SCORE=0.99 returned the not-found message. No tests or `go test`; P4.2 and `EVAL_LOG.md` untouched. |
| P4.2 | Done | Retriever + `cmd/eval` | Reconciled `Retrieve(ctx, question, opts)` with `Options{Instruction, FTS, ArticleLookup}` (all off), added `--query` and the three disabled-step flags, deduplicated metric ranks by law/article using the best part, and printed per-question ranks. Current real-provider eval: Hit@1 0.9167, Hit@3 0.9583, Hit@6 0.9583, MRR 0.9375; target met. One CC Art. 389 miss and four no-answer false positives were recorded without tuning. Portable Go checks and `git diff --check` pass; evidence is in `EVAL_LOG.md`. |
| P4.4 | Done | Query instruction | `Retrieve` applies the exact config-driven `Instruct: …\nQuery: …` prefix only when requested and non-empty; `Search`, API wiring and default eval enable it, while `--no-instruction` disables it. Controlled real-provider eval: on → Hit@1 0.9167, Hit@3/6 1.0000, MRR 0.9514, zero misses; off → 0.9167/0.9583/0.9583/0.9375, one CC Art. 389 miss. Both rounds retained four no-answer false positives. Empty config was observed to force `instruction=off`; FTS/article lookup stayed off. Static checks pass; full evidence is below and in `EVAL_LOG.md`. |
| P4.5 | Done | Hybrid (FTS + RRF) | Added pure `MergeRRF`, parallel vector/FTS candidates from config, internal `match`, vector-only `MIN_SCORE`, default hybrid `Search`/eval and effective `--no-fts`. Real-provider hybrid: 0.6667/0.8333/1.0000, MRR 0.7583, zero misses; no-FTS: 0.9167/0.9583/1.0000, MRR 0.9479, zero misses. Both retained four no-answer false positives. Hybrid met Hit@6 but regressed early-rank metrics; no tuning was made. Static checks pass; full evidence is below and in `EVAL_LOG.md`. |
| P4.6 | Done | Article lookup | `internal/rag/articleref.go` recognizes explicit references, matches the law by slug/short name/alias (longest, case- and accent-insensitive), normalizes numbers with `lawref`, and fetches `GetChunksByArticle` results first, deduplicated and capped at `TOP_K`. Lookup on vs off: single-turn Hit@1 0.7917 → 0.8333, Hit@3 0.9583 → 1.0000, Hit@6 1.0000, MRR 0.8764 → 0.9097; follow-ups unchanged; 4/4 abstentions, one fallback both times; only CC Art. 389 changed rank (5 → 1). All seven §7 examples verified through `cmd/eval --query`; `MIN_SCORE=0.99` proved direct hits bypass the filter and `--no-article-lookup` disables them. Details in `EVAL_LOG.md`. |
| P4.7 | Done | Calibrate `MIN_SCORE` | Printed the best vector score of all 24 answerable and 4 no-answer single-turn questions during 7.3: answerable 0.7071–0.8920, no-answer 0.4914–0.6676. Persisted `MIN_SCORE=0.68` in `.env.example` and `config.go`; full table and reasoning in `EVAL_LOG.md`. |

**Phase exit:** Baseline evaluation runs with a target of Hit@6 ≥ 0.8. **Revalidated on 2026-11-29:**
vector-only Hit@6 was 0.9583 (23/24); query instruction raised it to 1.0000 (24/24), with Hit@1
0.9167, Hit@3 1.0000 and MRR 0.9514. Hybrid retrieval retained Hit@6 1.0000 (24/24) with zero
misses, but lowered Hit@1 to 0.6667, Hit@3 to 0.8333 and MRR to 0.7583; the same-task no-FTS run
scored 0.9167/0.9583/1.0000 with MRR 0.9479. Both rounds retained four no-answer false positives.
The controlled comparison and complete outputs are recorded in `EVAL_LOG.md` and below.
**Revalidated on 2026-11-30 after 4.6:** the final setup (instruction + hybrid + lookup,
`MIN_SCORE=0.68`) reaches Hit@6 1.0000 and Hit@3 1.0000 on single-turn questions and Hit@6 1.0000 on
follow-ups. Phase 4 is complete.

---

## Phase 5 — Streaming API and conversation memory

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P5.1 | Done | Server skeleton + requested first-turn API reconciliation | Existing router, CORS, `/health`, `/api/laws`, prompt builder, chat streamer and first-turn `/api/ask` were audited against the requested scope; no code change was necessary. Real API/provider smoke passed: allowed/disallowed CORS preflights, health/laws, validation errors, `meta → sources → token… → done` with CDC Art. 49 and usage/latency, no reasoning, not-found without chat, and disconnect cancellation. Independent review: PASS, no blocking findings. The inherited P4.2 `source_url`/`law_url` limitation remains unchanged. |
| P5.2 | Done | `POST /api/search` | Existing retrieval-only JSON endpoint audited; no code change was required. Real API/provider smoke passed: six results with exactly seven fields and CDC Art. 49, empty `results: []`, invalid/overlong/malformed/multiple-object 400 responses, and a controlled PostgreSQL-down 500 response. A metadata-only proxy observed `/embeddings` and zero `/chat/completions`. Independent review: PASS, no blocking findings. The inherited P4.2 `source_url`/`law_url` limitation remains unchanged. |
| P5.3 | Done | Prompt builder | Existing `BuildMessages` audited with no code change: exact PLAN §7 system text, system → history → user ordering, numbered `<contexto>` blocks and clean empty-context output. A real no-history `/api/ask` request returned six sources and streamed `meta → sources → 23 tokens → done`; sanitized proxy metadata confirmed two messages (`system,user`), zero history, six context blocks, exact system text and valid context/question formatting. Independent review: PASS, no blocking findings. No golden files or tests were created. |
| P5.4 | Done | Chat streaming client | Existing `ChatStreamer` audited with no code change: exact `Stream`/`Complete` signatures, config-driven models with condense fallback, both provider headers, content-only streaming/completion and usage handling. Deliberate real-provider calls passed: Stream returned 8 content tokens and usage with zero reasoning deltas; Complete returned only content and usage with no reasoning field. Sanitized proxy metadata confirmed `hy4-flash-free`, session header and `lei-rag/0.1.0` on both calls. Independent review: PASS, no blocking findings. No tests or fakes were created. |
| P5.5 | Done | Single-turn `/api/ask` | Existing handler audited with no code change. Real API/provider smokes covered eight JSON validation failures, success with exact `meta → sources → 26 tokens → done`, seven-field sources, escaped-newline framing, not-found without chat, disconnect cancellation, controlled database failure and an SSE `error` event from a real provider 401. Sanitized proxy metadata confirmed no secrets were logged. Independent review: PASS, no blocking findings. |
| P5.6 | Done | Conversation memory | Added `TruncateHistory` and `Condense` with the exact §7 prompt and 5 s timeout; `/api/ask` now accepts history, condenses before retrieval, emits the standalone question in `meta`, and resends the truncated window in the answer prompt. Real smokes confirmed no condense on empty history, condense ordering, 401 and timeout fallbacks, and the configured window. Independent review: PASS, no blocking findings. |
| P5.7 | Done | Structured request logging | API installs a JSON `slog` handler from `LOG_LEVEL` and emits exactly one `ask request` record per request with `question`, `standalone_question`, `chunk_ids`, `scores`, `latency_ms`, `prompt_tokens`, `completion_tokens`, `not_found`, safe status and optional cost. Real smokes covered success, validation failure, retrieval failure, not-found and follow-up; no history array, Authorization or API key was logged. Independent review: PASS, no blocking findings. |
| P5.8 | Done | Follow-up evaluation | Added five verified history-bearing cases and separate single-turn/follow-up reports with `--no-condense`. Real condense-on run: follow-ups Hit@1/3/6 0.6000/0.8000/0.8000, MRR 0.6667, one fallback and one miss. Condense-off: 0.6000/1.0000/1.0000, MRR 0.8000, no misses. Regression recorded without tuning in `EVAL_LOG.md`. |

**Phase exit:** A manual `/api/ask` request streams `meta → sources → token… → done`; off-topic input
returns the not-found message without a chat call; the store follow-up retrieves CDC articles.
Verified 2026-11-30 by the exit review: the condense-on follow-up returned six CDC sources (Arts. 18,
12, 54-F, 6, 58 and 26). CDC Art. 49 was not retrieved and the answer was not-found; that recall miss is
carried to the Phase 7 quality pass. Phase 5 is complete.

---

## Phase 6 — Frontend chat

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P6.1 | Done | TanStack Start scaffold | Official TanStack Start template (React, TypeScript, Tailwind, no extra add-ons) pinned to PLAN §2 versions, strict mode, minimal Portuguese home page and `frontend/.env.example` with `VITE_API_URL=http://localhost:8080`. TypeScript 7.0.2 works, so no 6.x fallback. `npm run build` and `npx tsc --noEmit` exited 0; the dev server on port 3000 returned HTTP 200 with the `Lei RAG` page. No chat, SSE, sources panel or API call yet. |
| P6.2 | Done | SSE client | `frontend/src/lib/ask.ts` exports `ask(request, handlers, signal)`, `AskError` and the wire types; it POSTs JSON to `${VITE_API_URL}/api/ask`, parses split `event:`/`data:` frames from a buffered streaming `TextDecoder`, dispatches `meta`/`sources`/`token`/`done`/`error`, ignores unknown events, treats `done`/handled `error` as terminal and preserves `AbortError`. Real API/browser smoke covered token streaming, accented Portuguese, abort after the first token (API logged `cancelled`), HTTP 400 (`AskError`, status 400) and a real provider `error` event. `npm run build` and `npx tsc --noEmit` exited 0. No chat UI, sources panel or automated test/mock was added. |
| P6.3 | Done | Chat UI | Route `/` now has user/assistant bubbles, `react-markdown@10.1.0` rendering tokens as they arrive, Enter to send and Shift+Enter for a newline, disabled Enviar while streaming, a Parar button in the streaming answer, Nova conversa (new `conversation_id`), client-side history, the muted "Busca:" line on follow-ups and the footer disclaimer. Stopped answers keep their partial content and are marked "Resposta interrompida." Real browser smoke covered first-turn and follow-up streaming, Markdown bold/lists, a condense rewrite, stop/cancel, Shift+Enter and conversation reset. No sources panel or citation links yet (6.4). |
| P6.4 | Done | Sources and citations | Added `frontend/src/lib/lawref.ts` (TS port of `NormalizeArticle`), `frontend/src/lib/citations.ts` and a per-message `SourcesPanel`. Each source shows law, article, path, score, expandable text and the Planalto link. Matching `[LAW, art. N]` citations become links that open/expand/scroll to/highlight the normalized source; unmatched citations stay plain. Real browser smoke covered two messages with independent panels, CLT/CF citations, manual text expansion, panel open/close and both unique Planalto URLs. No backend change. |
| P6.5 | Done | Browser integration checks | No CORS or uncaught JavaScript errors across the 6.2-6.4 browser runs; the preflight `OPTIONS` from `http://localhost:3000` returned `204`. |

**Phase exit:** The online-purchase question streams a cited CDC Art. 49 answer with a working source
link, and the store follow-up shows the rewritten search question. **Verified on 2026-11-30:** after
the RRF top-vector guarantee, `/api/ask` returned `not_found:false` with CDC Art. 49 as source 6; the
UI linked `[CDC, art. 49]` to that source, and the follow-up showed
`Busca: Posso devolver um produto comprado em uma loja física?`. CORS preflight `204`, no browser
console errors. Phase 6 is complete.

---

## Phase 7 — Quality pass

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P7.1 | Done | Citation post-check | `internal/rag/citations.go` extracts `[LAW, art./arts. N]`, normalizes law via `short_name` and articles via `lawref`, and returns unmatched original labels. `/api/ask` exposes them in `done.invalid_citations` (omitted when empty) and the `ask request` log. Verified 2026-11-30 with a real valid answer and controlled pure-function cases. |
| P7.2 | Done | Eval answer mode | `cmd/eval --answers` reports citation validity, citation recall and not-found accuracy; logs a "before tuning" entry. Verified 2026-11-30 with 33 real answers. |
| P7.3 | Done | Retrieval and generation tuning | One controlled experiment (`MIN_SCORE` 0.35 → 0.68) improved single-turn Hit@1 0.6667 → 0.7917, Hit@3 0.8333 → 0.9583, MRR 0.7653 → 0.8764 and follow-up Hit@3 0.8000 → 1.0000, MRR 0.7000 → 0.7667; all four no-answer false positives became abstentions, with Hit@6 1.0000 and zero misses. Answer-mode metrics were recorded before and after (validity 1.0000, recall unchanged, not-found unchanged). |

---

## Phase 8 — Law filters

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P8.1 | Done | API law filters | `POST /api/ask` and `POST /api/search` accept optional `laws[]` slugs. Unknown/empty slugs return JSON 400 before condense/retrieval/chat. `SearchChunksByLaws` and `SearchChunksFTSByLaws` add `law_id = ANY(...)`; filtered vector queries run with `SET LOCAL hnsw.ef_search = max(40, RETRIEVE_CANDIDATES*4)` (80), and direct article refs outside the filter are dropped. Real API checks returned only selected-law sources (six for `cdc`), resolved `CDC` case-insensitively, returned 400 for `xyz`/empty, and `/api/ask` with `clt` streamed six CLT sources while `cdc` on an aviso-prévio question abstained without chat. `cmd/eval --laws` shares the filter; unfiltered metrics unchanged. Details below and in `EVAL_LOG.md`. |
| P8.2 | Done | UI law filters | Added `lib/laws.ts` (`fetchLaws`, `lawFilterPayload`) and `components/law-filter.tsx`: eight checkboxes loaded from `GET /api/laws`, all checked by default, above the composer. A proper subset sends exactly those slugs in `laws[]` on every ask; all checked sends `[]` (unfiltered path). The last checked box is disabled so the selection cannot become ambiguous, and a failed fetch shows a retry. Real Edge headless/CDP smoke: initial `8/8`; CLT-only selection sent `laws:["clt"]` and displayed six CLT sources; after "Nova conversa", CDC-only sent `laws:["cdc"]` and displayed six CDC sources with Art. 49 first; last box stayed checked/disabled; zero console errors. `tsc` and `build` exit 0. |

**Phase exit:** filtering by `cdc` only ever returns CDC sources, and still returns `TOP_K` results.
**Verified 2026-11-30:** `/api/search`, `/api/ask` and the browser UI with `laws:["cdc"]` returned only
CDC sources and six results. Phase 8 is complete.

---

## Phase 9 — Later/optional items

Runs use the portable Go 1.27.4 / Node 26.13.1 toolchains, the Podman database, and process-only
`CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash MIN_SCORE=0.68` (the configured free model returns 410
and the local `.env` still pins 0.35). Logs live in the session scratchpad.

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P9.1 | Done | History truncation | Bug found by source review: the frontend sent the whole conversation and `validateAsk` rejected more than `2*HISTORY_TURNS` messages, so the 6th question of a conversation got a 400. Now the API reads only the last 40 messages (`recentHistory`; older ones ignored, not validated) and `TruncateHistory` keeps the window; `historyFrom` sends at most 20 messages, each ≤ 4,000 chars. Real API (no chat): 12 messages with invalid last role → `400 history[12].role`; 50 messages with invalid first role + `laws:["xyz"]` → `400 lei não indexada` (old entry ignored, no count rejection); 10 valid messages + `xyz` → same. Real follow-up with 10 messages + `laws:["clt"]` streamed `meta`, `sources`, 11 `token`, `done` (`not_found:false`; condense fell back to `last user + question`, 10.8 s). `make check` exit 0, `npx tsc --noEmit` exit 0. |
| P9.11 | Done | Ingest deletion guard | `cmd/ingest --max-delete-ratio` (default 0.2, range 0â€“1, 1 disables) runs `checkDeleteRatio` after reading stored hashes and before any embedding: a law whose sync would delete more than that share of its stored `(article, part)` keys fails with a Portuguese error. Real check with a temporary synthetic `inquilinato` row (`Art. 9999`, copied embedding): `--max-delete-ratio 0` â†’ `apagaria 1 de 90 chunks (1%)`, exit 1, nothing written; `--max-delete-ratio 2` â†’ flag error, exit 1; default run â†’ `89 inalterados, 1 removidos, 0 tokens`, synthetic row gone (`count = 0`). `make check` exit 0. |
| P9.10 | Done | Rate limiting | Hand-written per-IP token bucket (`internal/httpapi/ratelimit.go`, no new dependency) on `/api/ask` and `/api/search`, after CORS and before body parsing; `RATE_LIMIT_PER_MINUTE` (default 0 = off), `RATE_LIMIT_BURST`, `TRUSTED_PROXIES` (default none, via `SetTrustedProxies`). `NewRouter` now returns an error for bad proxy config. Real API on :8081 with 3/min, burst 3, invalid JSON bodies (no provider call): 400, 400, 400, then 429 + `Retry-After: 20` + `Access-Control-Allow-Origin: http://localhost:3000` and `{"error":"Muitas requisiÃ§Ãµes. Tente novamente em 20 s."}`; `/api/search` shared the budget (429); preflight 204; `/health` stayed 200; `X-Forwarded-For: 1.2.3.4` did not reset the budget (429). Default :8080 instance (limit off) unchanged. `make check` exit 0; frontend already shows the JSON `error`. |
| P9.2 | Done | Citation post-check coverage | `citationRE` accepts multi-word law tokens (â‰¤ 60 chars, no comma/bracket) and `art.`/`arts.` in any case; `citedArticles` expands plain numeric ranges (`5Âº a 7Âº`, `ao`, `atÃ©`) up to 20 articles, otherwise checks endpoints. Throwaway `cmd/zzcheck` (deleted, not committed): `[Lei do Inquilinato, art. 4]` valid / `art. 5` invalid, `[CDC, Art. 49]` valid, `[cdc, ARTS. 49 e 50]` invalid (50 missing), `[LGPD, arts. 5Âº a 7Âº]` valid, `[LGPD, arts. 5 ao 8]` invalid, `[CF, art. 10-ADCT]` valid, Markdown link ignored, `[LGPD, arts. 1 a 900]` endpoints only, unknown law invalid. `go run ./cmd/eval --answers` exit 0: retrieval unchanged; single-turn validity 36/36, recall 24/24 (was 20/24), not-found 4/4 and 0/24; follow-ups 7/7 and 5/5. Frontend linker already handled these shapes. `make check` exit 0. |
| P9.3 | Done | Accent-insensitive full-text | Migration `00003_unaccent_fts.sql`: `unaccent` 1.1 (available in the pgvector image), `pt_unaccent` text search config, `chunks.tsv` dropped/re-added as `to_tsvector('pt_unaccent'::regconfig, content)` (DROP/ADD rather than `SET EXPRESSION` so sqlc parses it), GIN index recreated; FTS queries switched to `pt_unaccent`; sqlc regenerated (only `Tsv` field order in `models.go`). `make migrate` â†’ version 3 (1.04 s); 4,304/4,304 rows have `tsv`; `to_tsvector('pt_unaccent','aviso prÃ©vio rescisÃ£o usucapiÃ£o')` = `'avis' 'previ' 'rescisa' 'usucapia'`; `EXPLAIN` (seqscan off) uses `Bitmap Index Scan on chunks_tsv_gin`; goose `down` (config gone, `portuguese` restored) and `up` again both OK. `aviso previo`/`aviso prÃ©vio` both match 15 chunks (before: 1 vs 2). `make eval` exit 0 with metrics identical to P9.2; accented and unaccented `--query` lists identical. |
| P9.4 | Done | Article ranges | `articleQueryRE` accepts `a`/`ao`/`ate` between numbers (question is unaccented first); `rangeSeparatorRE` turns a pair into `ArticleRef{Article, RangeEnd}`; `Retriever.articleRows` resolves both endpoints with `GetChunksByArticle`, then reads `GetChunksByOrdinalRange` (new sqlc query) capped at `TOP_K` articles; missing endpoint â†’ existing one only; reversed â†’ forwards. `Result` gained internal `LawID`/`Ordinal` (`json:"-"`). Manual `cmd/eval --query`: LGPD 5â€“7, CLT 59/59-A/59-B/60/61, CC 1196â€“1201 (cap), reversed range, no-law range ignored, mixed refs ordered. `make eval` exit 0, metrics identical. `make check` exit 0. HTTP contract unchanged. |
| P9.5 | Done | ADCT query alias | `planalto.Law.Sections` (`suffix`, `aliases`; validated uppercase/non-empty) and `rag.LawRef.Sections`; `catalogLawNames` adds section aliases with their suffix and `matchCatalogLaw` returns it; resolved ids (and range ends) get `-ADCT`. `laws.yaml` CF entry declares `ADCT` with four aliases. DB has `Art. 10`, `Art. 1-ADCT`â€¦`Art. 18-A-ADCT`. `--query`: "art. 10 do ADCT" â†’ CF Art. 10-ADCT; "art. 10 da ConstituiÃ§Ã£o" â†’ CF Art. 10; "arts. 1 a 3 do Ato das DisposiÃ§Ãµesâ€¦" â†’ 1/2/3-ADCT; "art. 18-a do adct" â†’ 18-A-ADCT. `make eval` exit 0, identical. `make check` exit 0. No re-embed, schema or contract change. |
| P9.12 | Done | Container images | `backend/Containerfile` (multi-stage, static Go binary, distroless nonroot, 40.9 MB) and `frontend/Containerfile` (Node 26.13.1 slim, `npm ci`, `VITE_API_URL` build arg, `vite preview --host 0.0.0.0 --port 3000`, 453 MB); `.containerignore` in both. `compose.yaml` adds `api`/`frontend` under profile `app` with prebuilt local images, `DATABASE_URL` pointing at `postgres`, ports on 127.0.0.1, `.env` optional. Makefile `images`, `app-up`, `app-down`; `ENV_VARS` lists the new Phase 9 variables. Verified: `vite preview` serves SSR locally first; first `podman build` hit a transient DNS failure inside the build (`lookup proxy.golang.org on 169.254.1.1`), retry succeeded; `make app-up` exit 0 (postgres/api/frontend healthy); container API `/health` 200, `/api/laws` lists 8 laws, preflight from `http://localhost:3000` â†’ 204 with ACAO + `Vary: Origin`, from `http://evil.example` â†’ 403 without ACAO; `/api/search` answered from the container; frontend `<title>Lei RAG</title>`, browser pane loaded 8 law checkboxes from the container API with zero console errors. Note: the container reads the repo `.env`, whose `CHAT_MODEL=hy4-flash-free` returns 410. |
| P9.13 | Done | Compose startup without make | User request: `docker-compose up` should run everything. Removed the `app` profile from `compose.yaml`, added `build:` contexts (api, frontend) and a `migrate` target in `backend/Containerfile` (golang:1.27 → goose binary + `migrations/` on distroless nonroot); new one-shot Compose service `migrate` (`command: -dir /app/migrations postgres <url> up`) that the API waits on (`service_completed_successfully`). Compose builds missing images; `VITE_API_URL` defaults to `http://localhost:8080` via `${VITE_API_URL:-…}`. `make db-up` now targets `postgres` only, `make images` also builds the migrate image, `app-up`/`app-down` no longer use `--profile`. Docs updated (README, AGENTS.md, PLAN 9.12). Verified: `docker-compose.exe config --services` → `postgres migrate api frontend`, build target `migrate`, `VITE_API_URL: http://localhost:8080`; `docker-compose.exe up -d --wait` built `localhost/lei-rag-migrate:local` (classic-builder warning only), migrate exited 0, postgres/api/frontend healthy; `docker-compose logs migrate` → `goose: no migrations to run. current version: 3`; fresh-DB probe (created `rag_migrate_probe`, ran the migrate image against it) applied `00001_init.sql`, `00002_reconcile_schema.sql`, `00003_unaccent_fts.sql` → version 3, then the probe DB was dropped; after stopping the app containers, `make db-up` left only `rag-postgres-1` running; plain `up` restored frontend 200, `/health` 200 and CORS preflight 204. `make check` was not run: this environment has no Go toolchain (`go` not on PATH or in the usual install directories) and no Go source changed; both binaries were compiled by the Compose build with golang:1.27. |
| P9.6 | Done | Neighbor expansion (opt-in) | `internal/rag/neighbors.go` (`NeighborConfig`, `expandNeighbors`, `MatchNeighbor`) uses the existing `GetNeighbors` query; `Result` vector/FTS builders now fill internal `LawID`/`Ordinal`; `Options.Neighbors`, `Retriever.SetNeighbors`; config `NEIGHBOR_RADIUS` (0), `NEIGHBOR_ANCHORS` (2), `NEIGHBOR_MAX` (2), negatives rejected; wired in `cmd/api`, `cmd/search`, `cmd/eval` (`Etapas:` shows it). Same-path filter: the CDC Art. 6 query added Art. 7 but not Art. 5 (other chapter). `NEIGHBOR_RADIUS=1 go run ./cmd/eval --answers` exit 0: retrieval identical; validity 44/44 and 9/9, recall 24/24 and 5/5, not-found unchanged; +6% prompt / +59% completion tokens. Kept default off. `make check` exit 0. |
| P9.7 | Done | LLM reranking (opt-in) | `internal/rag/rerank.go` (`Reranker`, `LLMReranker`, listwise JSON-array prompt, 600-char candidates, tolerant parser) and `Retriever.fuse`/`SetReranker`; config `RERANK_CANDIDATES` (0 = off), `RERANK_TIMEOUT_SECONDS` (45). `cmd/api` attaches it only to the ask retriever (`/api/search` gets a pre-rerank copy, so it stays embedding-only); `cmd/eval` prints `rerank_candidates`. A fixed 8 s timeout fell back on every call (`context deadline exceeded`); measured calls take ~20â€“30 s. `RERANK_CANDIDATES=12 go run ./cmd/eval` exit 0 in 671 s, zero fallbacks: single-turn Hit@1 0.8333 â†’ 1.0000, MRR 0.9097 â†’ 1.0000; follow-ups Hit@1 0.6 â†’ 1.0, MRR 0.7667 â†’ 1.0; no-answer 4/4. Default off because of latency. `config.go` in this commit also carries the `HISTORY_SUMMARY_MAX_CHARS` setting used by 9.9. `make check` exit 0. |
| P9.9 | Done | Older-turn summarization (opt-in) | `rag.SummarizeHistory` (rolling, citations stripped, rune cap, 30 s timeout), `CondenseWithSummary` (`<resumo>` block) and `BuildMessagesWithSummary` (second system message); `Handler.EnableSummary` from `HISTORY_SUMMARY_MAX_CHARS` (0 = off, â‰¤ 4000); request `history_summary` (â‰¤ 4,000 runes, else 400) and `meta.history_summary`/`summarized_messages` (omitted unless folded); failures log `history summary failed` (error only). Frontend keeps `summary`/`summarizedCount`, sends `history_summary`, and `historyWindow` skips folded messages. Real API on :8082 (`HISTORY_TURNS=2`, 800 chars): first attempt with the 5 s condense timeout silently folded nothing â†’ added the warning and a 30 s summary timeout; then 6-message history â†’ `summarized_messages:2`, summary mentions the 30-month lease, standalone question gained "contrato de 30 meses", sources led by Lei do Inquilinato Art. 4; second cycle with the returned summary + window â†’ summary extended incrementally, Art. 4 first; 4,001-char summary â†’ 400. `make check`, `tsc` exit 0. Browser check of the frontend flow is recorded with P9.8. |
| P9.8 | Done | Browser conversation list | `lib/conversations.ts` (load/save/delete, cap 50, quota fallback, active id, `restoreMessages` marks interrupted answers stopped), `components/conversation-list.tsx`, `index.tsx` hydration after mount, save only after a sent question (`dirtyRef`), "Conversas (N)" toggle, open/delete (deleting the active one starts a new conversation). Browser pane against a dev server on :3100 and the API on :8082 (`HISTORY_TURNS=2`, `HISTORY_SUMMARY_MAX_CHARS=800`): four chained questions â†’ 1 stored conversation, 8 messages, 6 sources per answer, `summarizedCount: 2` with the summary from the 4th ask (`summarized_messages:2`); reload restored it (19 citation links) and the 5th ask sent the summary + unsummarized window (its summary call timed out at 30 s and fell back: previous summary kept, count not advanced); "Nova conversa" + one ask â†’ `Conversas (2)`; reopening the older one left both `updatedAt` values unchanged (first draft bumped them on hydration; fixed with `dirtyRef`); deleting the inactive one â†’ 1, deleting the active one â†’ 0 with empty state; zero console errors. `npx tsc --noEmit` and `npm run build` exit 0. Overlaps the separate Workspace UI plan in `docs/design/` (not part of this commit). |

---

## Phase 10 — Workspace UI (Option B)

Plan: `docs/design/OPTION_B_WORKSPACE_PLAN.md` (§1.4 records the W0 amendments). Branch
`phase-10/workspace-ui` from `main` at `8a85d02`. Frontend checks use the portable Node 26.13.1 toolchain.

| ID | Status | Work item | Acceptance / verification |
|---|---|---|---|
| P10.0 | Done | W0 storage audit (gate) | `rg -n -i "conversation\|message" backend/migrations backend/internal/store/queries backend/internal/store` → no matches (exit 1). `rg -n "conversation\|/api/" backend/internal/httpapi backend/cmd/api` → only `conversation_id` validation in `ask.go` and the `/api/laws`, `/api/ask`, `/api/search` routes; no conversation endpoints. `rg -n "localStorage\|indexedDB\|…" frontend/src` → `lib/conversations.ts` lines 34/56/71/87/95 only (used by `routes/index.tsx`). `rg` over PLAN/BACKLOG → PLAN §9 and task 9.8 describe the browser store; server tables listed as later/optional. **Decision (D1): existing client-side store, used as-is**; no `leirag-workspace` key. Plan amended (§1.4: Phase 10 numbering, store contract, rail with delete, no title/archive state). |
| P10.1 | Done | W1 theme foundation (PLAN 10.1) | Files: `styles.css` (tokens both themes, `@theme inline`, base, structural classes), `lib/theme.ts`, `components/icons.tsx` (10 icons), `components/theme-toggle.tsx`, `routes/__root.tsx` (inline init script first in `<head>`). `npx tsc --noEmit` → exit 0; `npm run build` → exit 0 (client + SSR built); `git status` → `src/routeTree.gen.ts` unchanged. Compiled CSS contains `aria-pressed\:bg-line\/70[aria-pressed=true]` and `aria-pressed\:text-ink`. Browser (built-in pane, existing Vite dev server on :3100 because a dev process for this project already held the lock; API not running → laws `ERR_CONNECTION_REFUSED`, expected): no stored key + OS dark → `data-theme="dark"`, body `rgb(14, 18, 22)`; click "Tema claro" → `light`, body `rgb(238, 242, 245)`, `localStorage["leirag-theme"]="light"`, `aria-pressed` [true,false]; reload keeps light; "Tema escuro" + reload keeps dark. Key cleared + emulated OS light → reload loads light; then emulated OS dark without reload → switches live to dark and the key stays `null`. SSR HTML has the init `<script>` in `<head>` before `<body>`, so no flash is expected; a network-throttled recording was not made. A real hydration warning appeared on `<html data-theme>` (the init script sets it before hydration), so `suppressHydrationWarning` was added to `<html>` as §4.3 allows; a fresh tab afterwards logged no errors except the API connection refusal. Deviation: `<ThemeToggle />` mounted in the old header of `routes/index.tsx` so the toggle can be exercised before W2 moves it. |
| P10.2 | Done | W2 workspace shell and header (PLAN 10.2) | Files: `routes/index.tsx` (layout only: `.workspace-grid` with rail / `<main>` / inspector; header with derived title `conversationTitle(messages)` or "Nova consulta", subtitle `N pergunta(s) · N fonte(s)` hidden when empty, scope `• x de y leis` only when laws are ready, `ThemeToggle`), `components/conversation-rail.tsx` (brand, "Nova consulta", placeholder "Conversas"/"Leis" blocks), `lib/format.ts` (`plural`, `countUniqueSources` from §4.5, pulled forward for the subtitle; `formatScore` stays for W5). Chat logic, the "Conversas (N)" toggle + `ConversationList`, `LawFilter` and the composer are unchanged inside the center column; a header "Nova consulta" button is shown only below 880 px (`min-[880px]:hidden`) because the rail is hidden there until the W7 drawer. Inspector is a placeholder with the §6 empty-state strings. `npx tsc --noEmit` → exit 0; `npm run build` → exit 0; compiled CSS has `.min-\[880px\]\:hidden` and `.max-\[560px\]\:hidden`; `src/routeTree.gen.ts` unchanged. Browser (built-in pane, Vite on :3100, API down): 1440×900 → columns `248px 892px 300px` (rail/main/inspector visible); 1000×800 → `232px 768px`, inspector `display:none`; 800×700 → `800px`, rail and inspector hidden, header "Nova consulta" visible. No page scroll at any width (`scrollHeight`/`scrollWidth` ≤ viewport). Header height 59 px. With a 3000 px spacer injected in the thread and `scrollTop=2000`: header top 0, footer bottom = viewport, document `scrollTop` 0. "Conversas (0)" toggle opens the saved list. Sent one question at 800 px with the API down → user + assistant articles, `role="alert"` "Não foi possível conectar à API.", header title = the question, subtitle "1 pergunta · 0 fontes", "Conversas (1)"; the test conversation was then deleted through the list (`lei-rag:conversations:v1` = `[]`). Console: only `ERR_CONNECTION_REFUSED` for the API. Known until W3/W4: the old thread/footer still use `stone-*`/`bg-white`, so they do not follow the dark theme yet. |
| P10.3 | Done | W3 law list in the rail (PLAN 10.3) | Files: new `components/law-list.tsx` (§4.8: "Leis" label with `x de y`, one `button role="checkbox" aria-checked data-law` per law showing `short_name` with `title=law.title`, 14 px box with `CheckIcon`, `chunk_count` with `title`/`aria-label` "N trechos indexados", locked last law `disabled` + "Mantenha ao menos uma lei selecionada", `carregando…` / `não foi possível carregar.` + `Tentar novamente` / `nenhuma lei indexada`), `components/conversation-rail.tsx` (laws props from §1.4 A4, `LawList` at the bottom with `mt-auto`; conversations stay a placeholder until W7), `routes/index.tsx` (filter removed from the footer, props passed to the rail; `handleToggleLaw`, `lawFilterPayload` call site unchanged); `components/law-filter.tsx` deleted. `npx tsc --noEmit` → exit 0; `npm run build` → exit 0; `src/routeTree.gen.ts` unchanged. Browser (built-in pane, existing Vite on :3100, API down): rail shows `não foi possível carregar.` + `Tentar novamente`. To see the ready state without the API, `window.fetch` was overridden **in the page console only** (nothing committed) to answer `/api/laws` with three laws, then "Tentar novamente" was clicked: three rows `aria-checked="true"`, aria-labels like "Código de Defesa do Consumidor (Lei 8.078/1990), 22 trechos indexados", header scope `3 de 3 leis`. Clicking CF and Lei do Inquilinato → rail `1 de 3`, header `1 de 3 leis`, CDC row `disabled`, title "Mantenha ao menos uma lei selecionada"; clicking CDC again was a no-op. With `/api/ask` also stubbed to reject in the console, sending "Teste de filtro" captured the body `{"conversation_id":"…","question":"Teste de filtro","history":[],"laws":["cdc"]}` and the bubble showed "Não foi possível conectar à API."; the test conversation was deleted through the list (`lei-rag:conversations:v1` = `[]`). Dark theme: rail `rgb(17, 22, 27)`, checked box `rgb(99, 195, 218)`, unchecked name `--faint`. After a reload the console only shows `ERR_CONNECTION_REFUSED` for the API; a `LawList` "reading 'length'" error seen before the reload came from an HMR update applied between creating `law-list.tsx` and wiring its props, and did not recur. Below 880 px the law list is not reachable until the W7 drawer (expected). Real-API pass must check: real 9-law list and counts, `laws:["cdc"]` payload with CDC-only sources. |
| P10.4 | Done | W4 thread, empty state, composer, message bubbles (PLAN 10.4) | Files: new `components/chat-thread.tsx` (scroll container `max-w-[720px]`, `gap-[22px]`, `EmptyState` with kicker, serif `h1`, body text and the three §4.10 example buttons that only fill the composer and focus it), new `components/composer.tsx` (meta row `Escopo: x de y leis` only when laws are loaded + hint hidden below 640 px, bordered box with `--shadow-2`, textarea `aria-label="Sua pergunta"`, 32 px accent send button `Enviar` disabled when empty / stop button `Parar resposta` with `StopIcon` while streaming, disclaimer below), `components/chat-message.tsx` (user bubble `bg-accent-soft`, assistant avatar "LR" + `Lei RAG · buscou em N dispositivo(s)` / `· buscando nas leis…`, bubble `border-line bg-surface`, error `role="alert" text-danger`, `Busca:` and `Resposta interrompida.` lines below the bubble, never both error and stopped, in-bubble "Parar" removed), `components/sources-panel.tsx` and `components/markdown.tsx` (colour classes only, `stone-*`/`emerald-*` → tokens; chips, score formatting and the controlled panel stay for W5), `routes/index.tsx` (renders `ChatThread` + `Composer`, adds `handlePickQuestion`; send/stop/stream/summary/persistence code, auto-scroll and auto-grow effects, `handleKeyDown`/`handleSubmit` unchanged). `npx tsc --noEmit` → exit 0; `npm run build` → exit 0; `src/routeTree.gen.ts` unchanged. Browser (built-in pane, Vite on :3100, API down), 1440×900: empty state renders in light and dark; clicking "Quanto tempo dura o aviso prévio?" filled the textarea, focused it, sent nothing (0 articles). Real key presses: 8× Shift+Enter + text → 9 lines, no send, textarea grew to 160 px (`scrollHeight` 224, so it scrolls). `/api/ask` was stubbed **in the page console only** (nothing committed): a never-ending request → Enter sent it, textarea cleared and shrank to 44 px, header title = the question, assistant shows `Lei RAG · buscando nas leis…` + "Buscando nas leis…", composer button became "Parar resposta"; clicking it → "Resposta interrompida." (empty bubble hidden), button back to disabled "Enviar". A second stub replying with a short SSE stream of placeholder text (not law text) → follow-up payload carried `history:[{role:"user",…}]` and `laws:[]`, answer rendered with `buscou em 1 dispositivo`, `Busca: …` line, header `2 perguntas · 1 fonte`; clicking the citation link opened and highlighted the inline source (`border-accent bg-accent-soft/60`), readable in dark. Test conversations deleted through the list (`lei-rag:conversations:v1` = `[]`); theme left on light; viewport emulation reset. 800×700: no page scroll (scroll 700/800 = viewport), composer bottom at 660 px. Console after reload: only `ERR_CONNECTION_REFUSED` for the API. Deviations: (1) the inline panel is **not** yet wrapped in `.inline-sources` and the active source stays local to the message, because the inspector (W6) is still a placeholder and hiding the panel at ≥ 1120 px now would make sources unreachable; (2) the auto-scroll effect is kept verbatim (`scrollIntoView({ block: 'end' })`, §4.16/§2.2) instead of §4.10's smooth scroll; (3) `Composer` has no `onSend` prop (the form submit already sends); (4) `conversation-list.tsx` still uses `stone-*` until W7 removes it. Real-API pass must check: real streaming and stop with partial text kept, follow-up `Busca:` line, citations in a real answer, error inside the bubble. |
| P10.5 | Done | W5 citation chips and inline sources (PLAN 10.5) | Files: `components/markdown.tsx` (a `#fonte-N` link renders as a `<button type="button">` chip with the §4.12 classes and `citationLabel` → brackets removed; external links `text-accent hover:text-ink`; `strong`/headings `text-ink`, blockquote `border-line-strong text-muted`, inline code `bg-accent-soft/60`, `pre` fixed `#10161b`/`#e6ebf0`, `hr border-line`; no `stone-*`/`emerald-*` left), `components/sources-panel.tsx` (tokens; new `onSelectSource` prop and a title-row button calling it, `aria-current` on the active one; active item `border-accent bg-accent-soft/60`, others `border-line bg-canvas/60`; `similaridade {formatScore}` when `score > 0`, else `busca textual`; `Abrir no Planalto ↗`; optional `variant: 'inline' \| 'block'` (default `block`; `inline` adds `.inline-sources`, hidden ≥ 1120 px, for when W6 renders the inspector)), `lib/format.ts` (`formatScore`, `Intl.NumberFormat('pt-BR')` with 3 fraction digits), `components/chat-message.tsx` (only `onSelectSource={handleCitation}` wired; the local active/expanded state and scroll-into-view effect are unchanged until W6 lifts `activeSource`). `npx tsc --noEmit` → exit 0; `npm run build` → exit 0; `src/routeTree.gen.ts` unchanged. Browser (built-in pane, Vite on :3201, API down, so a hand-made conversation with made-up placeholder source text was put in `localStorage["lei-rag:conversations:v1"]` of that origin only and removed afterwards): chips render as `CDC, art. 49` and `CF, art. 5º` (no brackets), dark theme chip bg `rgb(22,50,58)` / text `rgb(167,221,237)` (= `--accent-soft`/`--accent-ink`); `pre` bg `rgb(16,22,27)`; external link `rgb(99,195,218)`. Clicking chip 2 → panel "Ocultar fontes (2)", item 2 expanded with `border-color rgb(99,195,218)` (accent) and "busca textual" for `score: 0`; item 1 shows "similaridade 0,842" for `0.8421`, path line, and the Planalto `href`. Clicking item 1's title button → it becomes active (`aria-current="true"`, accent border), expanded. Light theme screenshot checked visually. Console: no errors. Not verified: a real answer citing `[CDC, art. 49]`, opening the real Planalto link and a real `score === 0` source (needs the API). |
| P10.6 | Done | W6 source inspector (PLAN 10.6) | Files: `components/source-inspector.tsx` (new, §4.15: props `message`/`activeN`/`onSelect`; "Fonte ativa" + score tag `similaridade 0,000` or `busca textual`, serif `{law} · {article}`, path, full `content` excerpt, "Abrir no Planalto ↗" only with `url`, "Outras fontes" buttons, §6 empty state; renders nothing for an `activeN` not in the message), `lib/format.ts` (`formatScore` per §4.5, same as W5), `routes/index.tsx` (`activeSource` state; reset in `handleSend`, `openStored`, `handleNewConversation` — delete-of-active goes through it; `onSources` auto-selects `sources[0]` only when nothing is selected; derived `activeMessage`/`activeN` with the `lastAssistantWithSources` fallback; placeholder aside replaced by `<SourceInspector>`), `components/chat-message.tsx` (new `onActivateSource(n)` prop called from the citation click; inline `SourcesPanel` wrapped in `.inline-sources`). `npx tsc --noEmit` → exit 0; `npm run build` → exit 0; `src/routeTree.gen.ts` unchanged. Browser (built-in pane, `npx vite dev --port 3202`, API down; a hand-made 2-answer conversation seeded in `lei-rag:conversations:v1` in the browser only and removed afterwards, previous active id restored): 1440×900 → inspector shows the last answer's source 1 (`CLT · Art. 487`, `similaridade 0,710`, Planalto link), `.inline-sources` `display:none`; clicking `[CF, art. 5]` in the first answer → `CF · Art. 5`, `busca textual` (score 0), no Planalto link (empty `url`), "Outras fontes" lists `1 CDC · Art. 49`; clicking it → `CDC · Art. 49`, `similaridade 0,842`, link shown. 1000×800 → inspector `display:none`, inline panels `block`, "Mostrar fontes (3)" opens the list. "Nova consulta" → inspector empty state; reopening the stored conversation resets the selection (fallback `CLT · Art. 487`, not the previously picked CDC). Console: no errors. Not verified: auto-select during a real streamed answer (needs the API). |
| P10.7 | Done | W7 conversation rail, drawer, responsive polish (PLAN 10.7) | Files: `components/conversation-rail.tsx` ("Conversas" per §1.4 A4/A8: list from the existing 9.8 store in state order, active item `aria-current="true"` with surface bg + `line-strong` border and not openable, delete icon button `Excluir a conversa "{title}"` (aria-label + title) shown on row hover/focus-within and always below 880 px or on coarse pointers, open/delete disabled while streaming, empty `Nenhuma conversa salva ainda.`, no timestamps; "Fechar" close button with `aria-label="Fechar painel"` only when `onClose` is passed; "Leis" placeholder untouched), `components/icons.tsx` (+`TrashIcon`), `routes/index.tsx` (rail gets `conversations`/`activeId`/`onOpenConversation`/`onDeleteConversation`; removed `showConversations`, the "Conversas (N)" toggle, the `ConversationList` render and the temporary mobile header "Nova consulta"; header menu button `Abrir painel de conversas` with `min-[880px]:hidden`; `<dialog className="rail-dialog" aria-label="Conversas e leis">` holding a second rail via `railDialogRef`, `showModal()` guarded by `!dialog.open`, backdrop click = target is the dialog, drawer closes before open/new/delete; header `max-[639px]:px-4`), deleted `components/conversation-list.tsx`. Streaming/summary/persistence logic unchanged (only the `setShowConversations(false)` line left `handleOpenConversation`). `npx tsc --noEmit` → exit 0; `npm run build` → exit 0; compiled CSS has `.max-\[879px\]\:opacity-100`, `pointer-coarse:opacity-100`, `group-hover:opacity-100`, `shadow-(--shadow-1)`; `src/routeTree.gen.ts` unchanged. Browser (built-in pane, `npx vite dev --port 3203 --strictPort`, API down, 3 hand-made conversations seeded in `localStorage["lei-rag:conversations:v1"]` in the browser only, active `seed-a`): 1440×900 reload → header "Seed A…", 2 articles, rail list B/A/C (newest first) with A `aria-current` + disabled; hover shows delete (opacity 1, others 0); open B → header/answer B, active key `seed-b`, stored order unchanged (opening does not rewrite); delete inactive C → list B/A, storage `[seed-b, seed-a]`; delete active B → "Nova consulta", 0 articles, new active UUID, focus in the composer, storage `[seed-a]`. 800×700: desktop rail `display:none`; menu button opens a modal dialog at 0,0 320×700, focus on "Fechar painel", no DOM ids inside, delete buttons visible; Esc closes and focus returns to the menu button; backdrop click closes; click on empty drawer space keeps it open; selecting "Seed A" closes it and opens A; "Fechar" closes; drawer "Nova consulta" closes it and starts a new conversation. Console: no errors. Seed removed afterwards; another session had written a `w5-check` entry into the same origin during the check and it was restored as found. Real-API pass (two live conversations, `conversation_id`/`history[]` payloads) pending. |
| P10.8 | Done | Docs, real-API pass | Integration: W5 (`05d7fd8`), W6 (`26b7664`) and W7 (`6a2d5d8`) were built in parallel worktrees from `867eec8` and cherry-picked onto W3/W4; conflicts in `chat-message.tsx`, `index.tsx`, `conversation-rail.tsx` and `format.ts` (duplicate `formatScore` removed) resolved by hand; the drawer rail got the law props and `ChatThread` passes `onActivateSource`. `npx tsc --noEmit` and `npm run build` exit 0 after each pick; `src/routeTree.gen.ts` unchanged. Real pass: `podman compose -f compose.yaml up -d --wait postgres`; API `go run ./cmd/api` on `:8082` with process-only `CORS_ALLOWED_ORIGINS=http://localhost:3100,http://localhost:3000 CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash MIN_SCORE=0.68`. Preflight from :3100 → 204 with ACAO, `Allow-Headers: Content-Type`, `Allow-Methods: GET,POST,OPTIONS` (no new header). Browser pane on the dev server :3100 at 1440 px: rail lists 8 laws with counts; only CDC → header "1 de 8 leis", CDC locked ("Mantenha ao menos uma lei selecionada"); ask payload `{"conversation_id":"101d638a-…","question":"Posso devolver um produto comprado pela internet?","history":[],"laws":["cdc"]}`; 6 sources, all CDC; header "1 pergunta · 6 fontes"; chips `CDC, art. 49` without brackets; inspector auto-selected source 1 (CDC Art. 18, similaridade 0,693); clicking the chip switched it to CDC Art. 49 (similaridade 0,761, Planalto link) with "Outras fontes" 1/3/4/5/6; inline panel `display:none`. Follow-up "E se eu comprei na loja física?" sent the same `conversation_id`, `history` 2 and `laws:["cdc"]`, showed "Busca: Posso devolver um produto comprado em uma loja física?", and the inspector moved to the new answer. Stored entry has no `streaming` key. "Nova consulta" + reload → empty state; opening the saved conversation from the rail restored 4 messages and the active id; reload restored it again. Dark toggle → `leirag-theme=dark`, no page scroll at 1440×900. 1000 px: columns `232px 768px`, inspector hidden, inline panels shown. 800 px: drawer opens with focus on "Fechar painel", lists the conversation and 8 laws; Esc closes it and returns focus to the menu button; `scrollWidth` 800. Real stop after ~440 characters: partial text kept, "Resposta interrompida.", stored `stopped:true`. Console errors: none. Test conversations deleted through the rail, theme set back to light. Not done: Lighthouse score, a full keyboard-only pass, an in-bubble API error with the API up. |

---

## Optional backlog

| ID | Status | Work item |
|---|---|---|
| O.1 | Done (LLM, P9.7) / Pending (cross-encoder) | LLM or cross-encoder reranking |
| O.2 | Done in the browser (P9.8) / Pending (server tables) | Server-side conversation storage |
| O.3 | Done (P9.9) | Summarization for older conversation turns |
| O.4 | Done (P9.6) | Neighbor-article context expansion |
| O.5 | Pending (deletion guard done, P9.11) | More laws through Senado APIs and scheduled ingestion |
| O.6 | Done (P9.10) | Rate limiting |
| O.7 | Done (P9.12) | Container images for the API and frontend |

---

## Recent progress

- **2026-11-30 — Hotfix: `hy4-flash-free` left the OpenCode Go subscription:**
  - **Symptom:** a question in the running app ended with the SSE `error` event
    `Não foi possível concluir a resposta do modelo.`; the API log recorded
    `status":"stream_failed"` with zero tokens and zero cost.
  - **Root cause:** a deliberate direct request to `POST {OPENCODE_BASE_URL}/chat/completions`
    with `model=hy4-flash-free` returned HTTP 400
    `{"error":{"type":"server_error","message":"Model hy4-flash-free isn't included in OpenCode Go. …"}}`.
    `GET /models` no longer lists it; `hy4-flash` is listed and returned HTTP 200 in a second direct
    streaming call.
  - **Fix:** `CHAT_MODEL` and `CONDENSE_MODEL` set to `hy4-flash` in the local `.env` (not tracked),
    `.env.example`, and the `defaultChatModel` in `backend/internal/config/config.go`. PLAN §2, §11 and
    §15 and the AGENTS stack note now name `hy4-flash`. `httpapi.Ask` now logs the provider error with
    `slog.Error("chat stream failed", …)` before sending the fixed client message, so the cause is no
    longer invisible.
  - **Verification (from `backend/` with the portable Go 1.27.4 toolchain):**

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |

    `podman compose up -d --force-recreate api` recreated `rag-api-1`; `GET /health` returned HTTP 200.
    A real `POST /api/ask` for `Quantos dias tem o aviso previo?` returned HTTP 200 in 19.0 s with
    1 `meta`, 1 `sources`, 47 `token` events and a `done` event
    (`prompt_tokens=4364`, `completion_tokens=3434`, `not_found=false`), with **no** `error` event. The
    API log then recorded `"status":"ok"` for the same request.
  - **Scope:** no schema, migration, sqlc query, retrieval, chunking, prompt, embedding, dimension,
    `TOP_K`/`MIN_SCORE`, CORS or frontend change.

- **2026-11-30 — PLAN task 8.2 verification complete (UI law filters):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `b776047461e7131e5186babd9775cb03e4b69e9e` (short `b776047`). Work used the new branch
    `phase-8/law-filter-ui`. Added `frontend/src/lib/laws.ts` and
    `frontend/src/components/law-filter.tsx`; changed `frontend/src/routes/index.tsx` and the two
    documentation files. No backend, API contract, CORS, retrieval setting, prompt, model, schema or
    eval-set change.
  - **Implementation:** `fetchLaws` loads `GET /api/laws` and validates the response;
    `lawFilterPayload` sends `[]` when every law is selected (the API's unfiltered path) and exactly
    the selected slugs otherwise. `Home` keeps the catalog, selection and load status, toggles
    checkboxes without allowing the last one to be unchecked, and always includes `laws` in the ask
    request. `LawFilter` renders the "Leis:" row above the composer with a selected count and a retry
    button on fetch failure. The selection survives "Nova conversa" and is client-only (no
    persistence), matching the stateless v1 design.
  - **Browser smoke (real Edge headless via CDP, dev server on `:3000`, API on `:8081`, PostgreSQL,
    real provider, `MIN_SCORE=0.68`):**

    | Interaction | Request payload / observed |
    |---|---|
    | Initial load | 8 checkboxes, all checked (`8/8`): CC, CDC, CF, CLT, CP, ECA, Lei do Inquilinato, LGPD |
    | Deselect all but CLT | `laws:["clt"]`; selected count 1/8; the CLT box became disabled (last selection) |
    | Ask "Quanto tempo dura o aviso prévio?" | payload `{"question":"Quanto tempo dura o aviso prévio?","history":[],"laws":["clt"],…}`; six sources, all CLT (Arts. 487, 488, 238, 490, 235-C, 491) |
    | "Nova conversa", select only CDC | payload for the next ask had `history:[]` and `laws:["cdc"]` |
    | Ask the consumer withdrawal question | payload `laws:["cdc"]`; six sources, all CDC, Art. 49 first |
    | Click the last checked CDC box | box stayed checked and disabled |
    | Console | zero errors or uncaught exceptions; no CORS failures |

    Evidence log: `C:\Users\wakim\AppData\Local\Temp\opencode\p82-browser-smoke-3.log` (plus the
    earlier `p82-browser-smoke-2.log`). The temporary CDP script and Edge profile were removed.
  - **Static verification:** from `frontend/` with portable Node.js 26.13.1 and
    `VITE_API_URL=http://localhost:8080`:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `npx tsc --noEmit` | no output | 0 |
    | `npm run build` | 306 client + 63 SSR modules; `routes-*.js` 134.31 kB; built in 200 ms / 104 ms | 0 |
    | `git diff --check` | no output | 0 |

  - **Limitations:** the browser check used headless Edge driven through the DevTools Protocol rather
    than an interactive DevTools session; it still exercised the real page, checkbox clicks, request
    payloads and displayed sources. All-checked deliberately sends `laws: []` (same result as sending
    all eight slugs, but it keeps the unfiltered retrieval path). The selection is not persisted
    across reloads, consistent with the client-only v1 state; no backend behavior was changed.
  - **Cleanup and isolation:** Edge, the Vite dev server and the API were stopped; PostgreSQL was
    stopped with `podman compose -f compose.yaml down` and `rag_pgdata` was preserved. No automated
    test, Vitest/Jest/Playwright/Cypress, fixture, fake, `go test`, migration, re-embed or
    prompt/model change was made.
  - **Result:** PLAN checklist is **41 complete, 0 open**. Task 8.2 and Phase 8 are complete; all §13
    tasks are done. The remaining work is the optional backlog in PLAN §13.

- **2026-11-30 — PLAN task 8.1 verification complete (API law filters):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `8a294dafa7a57f6045e74636efd42350f7fcd691`. Work used the new branch `phase-8/law-filters`.
    Changed `backend/internal/store/queries/chunks.sql` and its generated `chunks.sql.go`,
    `backend/internal/rag/retrieve.go`, `backend/internal/httpapi/{ask,search}.go`,
    `backend/cmd/{api,eval,search}/main.go` and the three documentation files. No prompt, model,
    embedding, chunking, schema, migration, CORS or frontend change; task 8.2 was not started.
  - **Implementation:** `Retrieve`/`Options` now carry optional `LawIDs`. `ResolveLaws` maps request
    slugs to ids through the startup `ListLaws` catalog, lowercases/trims them, collapses duplicates
    and returns `*UnknownLawError` for an unknown or empty slug. Both handlers resolve the filter
    before condensing/retrieval and map that error to JSON 400. Two new sqlc queries,
    `SearchChunksByLaws` and `SearchChunksFTSByLaws`, add `law_id = ANY($n)`; the filtered vector
    query runs in a transaction with `SET LOCAL hnsw.ef_search = max(40, RETRIEVE_CANDIDATES * 4)`.
    Direct article references outside the filter are discarded in Go. Empty/absent `laws` uses the
    original unfiltered queries. `cmd/eval --laws cdc,clt` shares the same path and prints the
    effective `Leis:` selection.
  - **Runs (real provider, PostgreSQL 19 + pgvector 0.8.7, 8 laws, 4,304 chunks):** from `backend/`
    with portable Go 1.27.4, process-only `CHAT_MODEL=hy4-flash` / `CONDENSE_MODEL=hy4-flash` and
    `MIN_SCORE=0.68` (the local `.env` still pins 0.35 and was not edited). Logs and streams are under
    `C:\Users\wakim\AppData\Local\Temp\opencode\` (`p81-eval-query.log`,
    `p81-eval-direct-filter.log`, `p81-eval-default.log`, `p81-api.log`, `p81-ask-clt.sse`,
    `p81-ask-cdc-empty.sse`).

    | Request | Observed | Exit |
    |---|---|---:|
    | `/api/search`, no `laws` | HTTP 200, 6 results, laws CDC + CF | 0 |
    | `/api/search`, `laws:["cdc"]` | HTTP 200, 6 results, only CDC | 0 |
    | `/api/search`, `laws:["cdc","clt"]` on an aviso-prévio question | HTTP 200, 6 results, only CLT | 0 |
    | `/api/search`, `laws:["CDC"]` | HTTP 200, 6 CDC results (case-insensitive) | 0 |
    | `/api/search`, `laws:["cdc"]` on an aviso-prévio question | HTTP 200, `results: []` (MIN_SCORE) | 0 |
    | `/api/search`, `laws:["xyz"]`, `[""]`, `["cdc","xyz"]` | HTTP 400 with the planned Portuguese `error` | 0 |
    | `/api/ask`, `laws:["xyz"]` | HTTP 400 JSON before any SSE/chat | 0 |
    | `/api/ask`, `laws:["clt"]`, aviso-prévio | SSE `meta → sources → tokens → done`; 6 sources, all CLT; `not_found:false`; usage 3,229 / 1,678 | 0 |
    | `/api/ask`, `laws:["cdc"]`, aviso-prévio | SSE `meta → sources: [] →` fixed sentence → `done not_found:true`, zero usage, no chat | 0 |
    | `go run ./cmd/eval --laws cdc --query <CDC question>` | 6 CDC results, CDC Art. 49 first | 0 |
    | `go run ./cmd/eval --laws cdc,clt --query <mixed question>` | 6 results, only CLT (no CDC above MIN_SCORE) | 0 |
    | `go run ./cmd/eval --laws xyz --query "Qual o prazo para desistir?"` | `Erro: lei não indexada: xyz`, exit 1 | 1 |
    | `go run ./cmd/eval --laws cdc --query "o que diz o art. 49 do CDC?"` | CDC Art. 49 first (`match=article`) | 0 |
    | `go run ./cmd/eval --laws clt --query "o que diz o art. 49 do CDC?"` | empty (direct ref filtered out) | 0 |
    | `go run ./cmd/eval` (no filter) | single 0,8333 / 1,0000 / 1,0000, MRR 0,9097; follow-ups 0,6000 / 1,0000 / 1,0000, MRR 0,7667; 4/4 abstentions; 1 fallback — identical to 4.6 | 0 |

  - **HNSW/SQL inspection:** `SET LOCAL hnsw.ef_search = 80; SHOW hnsw.ef_search;` printed 80 (the
    GUC appears in `pg_settings` only after being set in the session). With `enable_seqscan = off`
    and `enable_sort = off`, `EXPLAIN` of the filtered ordering used
    `Index Scan using chunks_embedding_hnsw ... Filter: (law_id = ANY ('{5,6}'::integer[]))`, confirming
    the HNSW path with the law filter. With the defaults the planner can still prefer the
    `chunks_law_ordinal` index plus a sort for selective filters; that plan is correct but does not
    use HNSW, which is why the transaction setting is applied only on the filtered vector query.
  - **Static verification:** from `backend/` with portable Go 1.27.4 and GNU Make 4.4.1:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` (gofmt silent) | 0 |
    | `git diff --check` | no output | 0 |

  - **Limitations:** the filtered vector path can still return fewer than `RETRIEVE_CANDIDATES`
  rows if `ef_search=80` is insufficient for a highly selective filter; no case was observed with
  this corpus. Slugs are matched exactly after lowercasing/trimming (no aliases in `laws[]`), as
  specified. Direct article references are filtered in Go rather than by a third SQL query because
  `GetChunksByArticle` already takes `law_id`. The UI and its browser checks belong to 8.2.
  - **Cleanup and isolation:** the temporary API process and binary were removed; PostgreSQL was
    stopped with `podman compose -f compose.yaml down` and `rag_pgdata` was preserved. No automated
    test, fixture, fake, `go test`, `make test`, re-embed, migration, prompt/model change, CORS change
    or `--answers` run was made.
  - **Result:** PLAN checklist is **40 complete, 1 open (41 total)**. Task 8.1 is complete; the next
    unchecked task is **8.2 UI law filters**, which was not started.

- **2026-11-30 — PLAN task 4.6 verification complete (article lookup):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `5ba3d53db11b4df4d4139091c1b3fa888aa204d5`. Work used the new branch `phase-4/article-lookup`.
    Added `backend/internal/rag/articleref.go`; changed `backend/internal/rag/retrieve.go`,
    `backend/internal/rag/rrf.go`, `backend/cmd/api/main.go`, `backend/cmd/eval/main.go`,
    `backend/cmd/eval/answers.go`, `backend/cmd/search/main.go` and the three documentation files.
    Prompt, models, `EMBED_MODEL`, `EMBED_DIMS`, embed text/chunking, schema, migrations, SQL, CORS,
    frontend, `backend/eval/questions.yaml`, `backend/data/laws.yaml`, `TOP_K`, `MIN_SCORE`,
    `RETRIEVE_CANDIDATES` and `RRF_K` were untouched, and `.env` was not edited. Tasks 7.x, 8.1 and
    8.2 were not started.
  - **Implementation:** the pure `FindArticleRefs` lowercases and removes accents, finds
    `art.`/`arts.`/`artigo`/`artigos` plus one or more numbers (`,` or ` e ` separators, optional
    `º`/`o`/`°` and `-x` suffix), requires a law right after the numbers through `do|da|de|na|no`, and
    takes the longest of every slug, short name and alias. Each number goes through
    `lawref.NormalizeArticle`; references without a recognized law are ignored. `Retrieve` runs the
    lookup on the standalone question before embedding, fetches every part with `GetChunksByArticle`,
    and puts those chunks ahead of the RRF list, deduplicated by chunk id and capped at `TOP_K`.
    Direct hits bypass `MIN_SCORE` and count as retrieval; the not-found guard still needs no direct
    hit and an empty vector list. A direct-only result uses `score=0` and the internal
    `match=article` (the FTS-only precedent); the seven-field `sources` contract is unchanged.
    `Search` enables lookup, and `cmd/api`, `cmd/eval` and `cmd/search` load `ListLaws` at startup.
    `cmd/eval` enables lookup by default, `--no-article-lookup` disables it, and the `Etapas:` line
    prints the effective state.
  - **Unexpected data state and decision:** the local `.env` still pins `MIN_SCORE=0.35` (not edited),
    so the literal baseline command printed the old 0.3500 configuration and its 7.2-era metrics. The
    stated baseline was reproduced with a process-only `MIN_SCORE=0.68` override. Also, the database's
    `laws.aliases` column is empty because `UpsertLaw` writes only identity fields, so `ListLaws` alone
    could not match `constituição` or `código civil`. Per the task's no-SQL rule, the commands keep
    `ListLaws` for law ids/slugs and merge aliases and the law page URL from the existing
    `data/laws.yaml` by slug; no alias was invented and the file was not edited. This reconciliation is
    recorded in PLAN §5/§7/§15.
  - **Runs (real provider, PostgreSQL 19 + pgvector 0.8.7, 8 laws, 4,304 chunks):** from `backend/`
    with portable Go 1.27.4 and process-only `CHAT_MODEL=hy4-flash` / `CONDENSE_MODEL=hy4-flash`
    because the configured `hy4-flash-free` still returns HTTP 410. Logs are under
    `C:\Users\wakim\AppData\Local\Temp\opencode\` (`p46-baseline-068.log`, `p46-lookup-on.log`,
    `p46-lookup-off.log`, `p46-examples-2.log`, `p46-lookup-bypass.log`, `p46-dedup.log`,
    `p46-search.log`, `p46-api.log`).

    | Command | Observed | Exit |
    |---|---|---:|
    | `MIN_SCORE=0.68 go run ./cmd/eval` (baseline / lookup off) | single 0,7917 / 0,9583 / 1,0000, MRR 0,8764; follow 0,6000 / 1,0000 / 1,0000, MRR 0,7667; 4/4 abstentions; 1 fallback | 0 |
    | `MIN_SCORE=0.68 go run ./cmd/eval` (lookup on) | single 0,8333 / 1,0000 / 1,0000, MRR 0,9097; follow 0,6000 / 1,0000 / 1,0000, MRR 0,7667; 4/4 abstentions; 1 fallback; only Q12 CC Art. 389 5 → 1 | 0 |
    | `go run ./cmd/eval --query "<7 §7 examples>"` | direct hits first, deduplicated, ≤ 6 entries; `o art. 5 fala de quê?` no direct; `art. 49 da lei xyz` empty | 0 each |
    | `MIN_SCORE=0.99 go run ./cmd/eval --query "artigo 7º da LGPD"` | LGPD Art. 7 first as `match=article` despite no vector candidate | 0 |
    | `MIN_SCORE=0.99 go run ./cmd/eval --no-article-lookup --query "artigo 7º da LGPD"` | empty retrieval (`article_lookup=off`) | 0 |
    | `go run ./cmd/search "o que diz o art. 49 do CDC?"` | CDC Art. 49 first with `match=article` and the law page URL | 0 |
    | `POST /api/search` (process on `:8089`) with the same question | HTTP 200; six seven-field results; CDC Art. 49 first with `score: 0` and the law page URL | 0 |

  - **Static verification:** from `backend/` with portable Go 1.27.4 and GNU Make 4.4.1:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` (gofmt silent) | 0 |
    | `git diff --check` | no output | 0 |

  - **Limitations:** ranges such as `arts. 5 a 7` are not expanded, and because the law name is not
    adjacent to the listed number the whole reference is ignored. Aliases must be contiguous, so
    `art. 9º da Lei nº 8.245/1991` does not match `lei 8.245` (that question was already rank 1). A
    direct-only source points to the law page, not an article anchor, matching the inherited
    `source_url` limitation. `laws.aliases` remains empty in the database until an ingest/query change
    is approved. `--answers` was not run, per the task's cost rule.
  - **Cleanup and isolation:** PostgreSQL was stopped with `podman compose -f compose.yaml down`;
    `rag_pgdata` was preserved. No automated test, fixture, fake, `go test`, `make test`, re-embed,
    migration, schema/SQL change, prompt/model change or `--answers` run was made.
  - **Result:** PLAN checklist is **39 complete, 2 open (41 total)**. Task 4.6 is complete and Phase 4
    is complete. The next unchecked task is **8.1 API law filters**, which was not started.

- **2026-11-30 — PLAN tasks 7.3 (tuning) and 4.7 (MIN_SCORE calibration) verification complete:**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `8bbeea87bfde72cf0519ab2ba80aba469671e385`. Work used the new branch `phase-7/tuning`.
    Changed files: `backend/internal/config/config.go` (`defaultMinScore` 0.35 → 0.68),
    `.env.example`, `docs/PLAN.md`, `docs/EVAL_LOG.md` and this file. Prompt, models, `EMBED_MODEL`,
    `EMBED_DIMS`, embeddings/corpus, chunking, schema, migrations, SQL, CORS, frontend and
    `backend/eval/questions.yaml` were untouched; `.env` was not edited. Tasks 4.6, 8.1 and 8.2 were
    not started.
  - **Hypothesis and calibration:** the baseline's four no-answer questions had best vector scores
    0.4914–0.6676, while the 24 answerable questions had best vector scores 0.7071–0.8920. A single
    vector-cosine pre-filter value between the groups should remove the no-answer candidates and drop
    low-scored fused distractors without losing an expected article. The temporary calibration tool
    (`go run ./cmd/scoreinspect`, exit 0, deleted before commit) printed every single-turn best score
    against the real provider/PostgreSQL. `0.68` is 0.0124 above the highest no-answer score and 0.0271
    below the lowest answerable score; the full table is in `EVAL_LOG.md`.
  - **Experiment (`MIN_SCORE` 0.35 → 0.68, process-only override):** from `backend/` with portable Go
    1.27.4 and real provider, both runs exit 0:
    - `CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval` reproduced the 7.2 baseline:
      single-turn Hit@1 0.6667, Hit@3 0.8333, Hit@6 1.0000, MRR 0.7653; follow-ups
      0.6000/0.8000/1.0000, MRR 0.7000; four no-answer false positives; one condense fallback.
      Log: `C:\Users\wakim\AppData\Local\Temp\opencode\p73-baseline.log`.
    - `CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash MIN_SCORE=0.68 go run ./cmd/eval` gave
      single-turn Hit@1 0.7917 (19/24), Hit@3 0.9583 (23/24), Hit@6 1.0000 (24/24), MRR 0.8764;
      follow-ups 0.6000 (3/5), 1.0000 (5/5), 1.0000 (5/5), MRR 0.7667; **4/4 abstentions and zero
      false positives**; one condense fallback; zero answerable misses. Every rank improved or stayed
      the same. Log: `p73-minscore-068.log`.
    - `CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash MIN_SCORE=0.68 go run ./cmd/eval --answers`
      (exit 0) recorded the final answer metrics: single-turn 31/31 valid pairs (1.0000), 8/28 without
      citation, recall 20/24, not-found 4/4 correct and 0/24 wrong; follow-ups 7/7 valid pairs (1.0000),
      0/5 without citation, recall 5/5, 0/5 wrong not-found. Usage 146,310 prompt / 115,303 completion
      tokens in 33 calls, cost 0.0000 reported by 29/33 calls. Log: `p73-minscore-068-answers.log`.
    - Before/after answer quality is neutral on every measured metric; the four remaining recall misses
      are the unchanged generation/format cases (LGPD Art. 18 and the three Lei do Inquilinato
      questions). The retrieval gain comes from removing low-score vector distractors, not from the
      chat model.
  - **Decision:** keep `MIN_SCORE=0.68` and persist it in `config.go`, `.env.example` and PLAN §11.
    `TOP_K` could not improve a Hit@6 already at 1.0000; `RETRIEVE_CANDIDATES` had no clear hypothesis
    after vector filtering; the query instruction was already compared in P4.4; embed-text prefix and
    chunk splitting require a full re-embed and were deliberately not attempted. No other experiment
    was run, per the "one change at a time, no blind tuning" rule.
  - **Limitations:** the threshold is not just a rank filter. When no vector candidate passes,
    `Retrieve` returns empty even if full-text matched, so an answerable question whose best vector
    score fell below 0.68 would abstain. The measured gap is wide for this corpus/eval set, but the risk
    is recorded. Provider embedding-score drift is small (~0.005) and both margins exceed it; the chat
    outputs are nondeterministic, so token counts are not comparable. The citation regex still cannot
    match `Lei do Inquilinato` or uppercase `Art.`, and no invalid citation was observed end to end.
  - **Static verification:** raw commands plus `make check` through Git Bash's `sh`:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` (gofmt silent) | 0 |
    | `git diff --check` | no output | 0 |

  - **Cleanup and isolation:** PostgreSQL was started with
    `podman compose -f compose.yaml up -d --wait postgres` (healthy) and stopped afterwards with
    `podman compose -f compose.yaml down`; the `rag_pgdata` volume was preserved. The temporary
    calibration command was deleted. No automated test, fixture, golden, mock, `httptest`, `go test`,
    `make test`, re-embed, migration, retrieval-SQL or dataset change was made.
  - **Result:** PLAN checklist is now **38 complete, 3 open (41 total)**. Tasks 7.3 and 4.7 are complete
    and Phase 7 is complete. The next unchecked task is **4.6 Article lookup**, which was explicitly not
    started.

- **2026-11-30 — PLAN task 7.2 verification complete (eval answer mode):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `e9bf5627c63556c3806dc4f79e385f3aa20bef2d`. Work used the new branch
    `phase-7/eval-answer-mode`. Changes are confined to `backend/cmd/eval/main.go`, the new
    `backend/cmd/eval/answers.go`, `backend/internal/rag/citations.go`,
    `backend/internal/httpapi/ask.go` (delegation to the relocated not-found helpers only) and the two
    documentation files. Retrieval, prompt, models, embeddings, chunking, `TOP_K`, `MIN_SCORE`,
    `RETRIEVE_CANDIDATES`, `RRF_K`, schema, migrations, SQL, CORS, frontend and
    `backend/eval/questions.yaml` were untouched. Task 7.3 was not started.
  - **Implementation:** `cmd/eval` accepts `--answers`. Retrieval reporting is unchanged; answer mode
    additionally generates one answer per question through the real `ChatStreamer`, using
    `rag.BuildMessages(original question, truncated history, retrieved results)` exactly like
    `/api/ask`. Follow-ups still retrieve with the standalone (condensed) question but answer with the
    original question plus history. The chat client is created when `--answers` is on even with
    `--no-condense`; `--query` together with `--answers` is rejected before any I/O with
    `Erro: --answers não pode ser combinado com --query` (exit 1). Empty retrieval mirrors the API:
    the fixed sentence is recorded without a chat call. `rag.Citations` now exposes the per-article
    `(law, article)` pairs and `InvalidCitations` reuses it without changing its behavior;
    `rag.NotFoundSentence` / `rag.IsNotFoundAnswer` hold the fixed sentence and the API's normalization,
    and `/api/ask` delegates to them.
  - **Definitions adopted (also in PLAN §10):** validity deduplicates pairs inside each answer; its
    denominator is every distinct cited pair in the set, and an article label that does not normalize
    counts as invalid. Recall resolves `expect` slugs to `short_name` through `data/laws.yaml` and
    counts a question when at least one expected pair is cited (even if another citation is invalid).
    Not-found uses the same normalized substring check as `/api/ask`. Usage covers answer calls:
    prompt/completion tokens and cost only when the provider reports them; condense usage is not
    exposed.
  - **Runs (real provider, PostgreSQL 19 + pgvector 0.8.7, 8 laws, 4,304 chunks):** from `backend/`
    with portable Go 1.27.4 and process-only `CHAT_MODEL=hy4-flash` / `CONDENSE_MODEL=hy4-flash`
    because the repository default `hy4-flash-free` still returns HTTP 410. `.env` was not edited.
    Logs: `C:\Users\wakim\AppData\Local\Temp\opencode\p72-eval-retrieval.log`,
    `p72-eval-answers.log` and `p72-nocondense.log`.
    - `go run ./cmd/eval` (exit 0): retrieval was identical to the Phase 6 exit — single-turn
      Hit@1 0.6667, Hit@3 0.8333, Hit@6 1.0000, MRR 0.7653; follow-ups 0.6000/0.8000/1.0000,
      MRR 0.7000; four single-turn no-answer false positives; one condense fallback.
    - `go run ./cmd/eval --answers` (exit 0): 33 answers in 33 chat calls.

      | Set | Validity (pairs) | No citation | Recall | Not-found (correct / wrong) |
      |---|---|---:|---:|---:|---:|
      | single-turn | 28/28 (1.0000) | 8/28 | 20/24 (0.8333) | 4/4 / 0/24 |
      | follow-ups | 8/8 (1.0000) | 0/5 | 5/5 (1.0000) | 0/0 / 0/5 |

      Usage: prompt 155,621, completion 108,872 tokens; cost 0.0000 reported by all 33 calls.
      Single-turn problems: LGPD Art. 18 and the three Lei do Inquilinato questions (Arts. 3, 23 and 9)
      cited none of the expected articles. Follow-up problems: none. The four answerable no-citation
      answers coincide with the four recall misses; the four no-answer answers correctly produced the
      fixed sentence and no citations.
    - Manual recalculation from the printed cases: single-turn recall 24 − 4 listed misses = 20/24;
      full-set no-citation 4 fixed sentences + 4 answerable misses = 8/28; the zero invalid labels in the
      problems list are consistent with 28/28 valid pairs; not-found 4/4 and 0/24. Follow-ups: 5/5 and
      8/8 with zero problems.
    - `--answers --no-condense --questions <temporary single follow-up file>` (exit 0): condense was
      off, one chat call still ran (2,622 prompt / 440 completion tokens), and the response was an undue
      fixed sentence despite CDC Art. 49 at retrieval rank 1. The metric reported recall 0/1 and
      not-found indevido 1/1, a real generation failure.
  - **Manual pure-function inspector (`go run ./cmd/tmpinspect`, temporary and deleted; exit 0):** the
    refactored extraction returned pairs for `[CDC, art. 49]`, `[cdc, art. 49]`, `[CF, arts. 5º e 6º]`,
    thousands and invalid labels; `InvalidCitations` still returned `[]` for valid pairs and the
    original label for wrong article, unknown law, one-missing multi-article and unparseable article
    cases, with repeated labels deduplicated. Uppercase `Art.` produced no extraction, the documented
    7.1 regex limitation.
  - **Limitations (recorded, no mock):** the real model emitted no invalid citation, so the non-zero
    invalid-pair path was not observed end to end; it was verified by the pure-function inspector plus
    source inspection that eval counts unparseable or unmatched pairs as invalid. The citation regex is
    unchanged from 7.1 and cannot match multi-word short names such as `Lei do Inquilinato` or
    uppercase `Art.`; the three inquilinato recall misses coincide with that format, but answer text is
    intentionally not logged, so the exact cause is not proven. The LGPD Art. 18 miss had the article
    at retrieval rank 1 and no extractable citation, a generation miss.
  - **Static verification:** raw commands plus `make check` with `SHELL` pointing to Git Bash's `sh`
    (the plain PowerShell invocation resolved recipes to `cmd.exe`, so the raw commands were used):

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` (gofmt silent) | 0 |
    | `git diff --check` | no output | 0 |

  - **Cleanup and isolation:** PostgreSQL was started with Podman Compose and stopped afterwards
    (`rag_pgdata` preserved); the temporary inspector and temporary questions file were deleted. No
    automated test, fixture, golden, mock, `httptest`, `go test`, `make test`, re-embed, migration,
    retrieval or dataset change was made.
  - **Result:** PLAN checklist is now **36 complete, 5 open (41 total)**. Task 7.2 is complete; the next
    task is **7.3 tuning**, which was not started.

- **2026-11-30 — PLAN task 7.1 verification complete (citation post-check):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `ff8df2b86445462f6aee8bc7db45a3255535e09d`. Work used the new branch
    `phase-7/citation-post-check`. Only `backend/internal/rag/citations.go`,
    `backend/internal/httpapi/ask.go` and the two documentation files changed; retrieval, prompt,
    models, embeddings, chunking, `TOP_K`, `MIN_SCORE`, `RETRIEVE_CANDIDATES`, `RRF_K`, schema, SQL,
    migrations, CORS and the frontend were untouched. Tasks 7.2 and 7.3 were not started.
  - **Implementation:** `rag.InvalidCitations(answer string, results []Result) []string` uses the exact
    PLAN regex `\[([A-Za-z]+),\s*arts?\.\s*([^\]]+)\]`. It builds the retrieved `(short_name, article)`
    set from `Result`, compares the law case-insensitively by trimmed `short_name` (no aliases), and
    normalizes each article with `lawref.NormalizeArticle` after restoring the consumed `Art. ` prefix.
    Article lists split on commas and ` e `, so `arts. 5º e 6º`, `arts. 5º, 6º e 7º` and thousands
    (`1.000`) work. A multi-article citation is invalid unless every article was retrieved; results
    keep first-occurrence order, deduplicate whole labels and preserve the original bracketed text.
    `/api/ask` computes the list from the complete answer after streaming and before `done`,
    adds `invalid_citations` (`omitempty`) to `doneEvent`, and records the same list in `askLog` /
    the structured `ask request` attrs. The not-found path leaves the field absent and the log `[]`.
    No answer text, history, headers or API key is logged.
  - **Controlled pure-function cases (`go run ./cmd/citationinspect`, temporary inspector deleted before
    commit; exit 0):**

    | Case | Answer / retrieved set | `InvalidCitations` |
    |---|---|---|
    | valid single | `[CDC, art. 49]`; `CDC / Art. 49` | `[]` |
    | valid, lowercase law | `[cdc, art. 49]`; `CDC / Art. 49` | `[]` |
    | wrong article | `[CDC, art. 999]`; `CDC / Art. 49` | `["[CDC, art. 999]"]` |
    | unknown law | `[XYZ, art. 1]`; `CDC / Art. 49` | `["[XYZ, art. 1]"]` |
    | multiple, all retrieved | `[CF, arts. 5º e 6º]`; `CF / Art. 5`, `CF / Art. 6` | `[]` |
    | multiple, one missing | `[CF, arts. 5º e 6º]`; `CF / Art. 5` | `["[CF, arts. 5º e 6º]"]` |
    | comma + `e` + thousands | `[CC, arts. 1.000, 1.001 e 1.002]`; all three retrieved | `[]` |
    | order + dedupe | `[CDC, art. 999] [XYZ, art. 1] [CDC, art. 999] [CF, arts. 5º e 6º]`; only `CF / Art. 5` | `["[CDC, art. 999]","[XYZ, art. 1]","[CF, arts. 5º e 6º]"]` |

  - **Real API/provider smoke:** PostgreSQL was started with Podman Compose (exit 0, healthy); the API
    ran from `backend/` with portable Go 1.27.4 and process-only `CHAT_MODEL=hy4-flash` /
    `CONDENSE_MODEL=hy4-flash` (the repository default `hy4-flash-free` still returns HTTP 410).
    `.env` was not edited.
    - `Quanto tempo dura o aviso prévio?`: HTTP 200, exit 0, 24.4 s. The streamed answer cited
      `[CF, art. 7]` and `[CLT, art. 487]` (both sources 1–2); `done` was
      `{"usage":{"prompt_tokens":4974,"completion_tokens":1647,"cost":0},"latency_ms":24435,"not_found":false}`
      with no `invalid_citations`. The structured record matched with
      `"invalid_citations":[]` and contained no answer text, history, headers or secret.
    - Off-topic `Qual e a previsao do tempo para amanha no Rio de Janeiro?`: HTTP 200, exit 0, 7.4 s;
      the model returned the fixed not-found sentence with `"not_found":true`, `done` omitted
      `invalid_citations`, and the log recorded `"invalid_citations":[]`.
  - **Limitation (recorded honestly, no mock):** the real model did not naturally emit an invalid
    citation, so the non-empty `done.invalid_citations` path was not observed end to end. It was verified
    by the controlled pure-function cases plus source inspection that the returned slice is assigned
    both to `doneEvent.InvalidCitations` and to `askLog.invalidCitations`. The PLAN regex was kept
    exactly as written and does not match uppercase `Art.` or composite law names with spaces such as
    `Lei do Inquilinato`; these formats were not silently added to the contract.
  - **Static verification:** `make check` under Git Bash with portable Go 1.27.4 printed only
    `go vet ./...` and `go build ./...` and exited 0 (its `gofmt -l .` was empty).

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

  - **Cleanup and isolation:** the temporary inspector and all smoke artifacts were deleted outside the
    repository; API and PostgreSQL were stopped (`rag_pgdata` preserved). No automated test, fixture,
    golden, mock, `httptest`, `go test` or `make test` was created or run; no re-embed, migration or
    retrieval change was made.
  - **Result:** PLAN checklist is now **35 complete, 6 open (41 total)**. Task 7.1 is complete; the next
    task is **7.2 eval answer mode**, which was not started.

- **2026-11-30 — Phase 6 exit criterion fixed (RRF top-vector guarantee):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `b4a693447bc3f3be8225dbe92bb0909e1396e0de`. Work used the new branch `phase-6/exit-fix`.
    The change is confined to `backend/internal/rag/rrf.go` plus documentation; no config, schema, SQL,
    prompt, model, chunking or API-contract change was made.
  - **Diagnosis:** `/api/ask` returned not-found for the canonical question because CDC Art. 49 was the
    best vector hit (cosine 0.7611) but was absent from the fused top six. The hybrid retrieval was
    `instruction=on, fts=on, TOP_K=6, MIN_SCORE=0.35, RETRIEVE_CANDIDATES=20, RRF_K=60`; the vector-only
    comparison put Art. 49 at rank 1, while `--no-instruction` hybrid put it at rank 5. RRF favors
    chunks present in both lists, so a unique vector hit could fall below `TOP_K`.
  - **Implementation:** `MergeRRF` tracks the first unique vector candidate and, if it is not in the
    truncated fused list, replaces the last item with it. `TOP_K` and all other settings stay the same;
    the inserted item keeps its vector cosine score and `Match=vector`.
  - **Eval (real provider, condense on, `CHAT_MODEL=hy4-flash` / `CONDENSE_MODEL=hy4-flash` because
    `hy4-flash-free` returns HTTP 410):** `go run ./cmd/eval` exited 0. Single-turn:
    Hit@1 0.6667, Hit@3 0.8333, Hit@6 1.0000, MRR 0.7653 (P4.5 hybrid was 0.7583). Follow-ups:
    Hit@1 0.6000, Hit@3 0.8000, Hit@6 1.0000, MRR 0.7000 (P5.8 condense-on was 0.6667, Hit@6 0.8000);
    `E se eu comprei na loja física?` now retrieves CDC Art. 49 at rank 6. Four single-turn no-answer
    false positives remain; the follow-up no-answer set had none. Full results are in `EVAL_LOG.md`.
  - **Canonical end-to-end smoke:** `Posso devolver um produto comprado pela internet?` returned six
    sources with CDC Art. 49 at rank 6 (score 0.7594) and `not_found:false`; the answer cited
    `[CDC, art. 49]`. In the browser, clicking the citation opened source 6, expanded it and highlighted
    it. The follow-up `E se eu comprei na loja física?` was condensed to
    `Posso devolver um produto comprado em uma loja física?`, returned six sources with Art. 49 at rank
    6 (score 0.7388), answered in context and showed the `Busca:` line. The API logged
    `not_found:false`; CORS preflight returned `204` and the console had no errors.
  - **Static verification (from `backend/`):** `gofmt -l .` printed nothing, `go vet ./...` and
    `go build ./...` exited 0; `git diff --check` exited 0.
  - **Cleanup and isolation:** frontend, API and PostgreSQL were stopped (`rag_pgdata` preserved). No
    automated test, fixture, fake, `go test`, re-embed, schema/migration or API-contract change was made.
  - **Result:** the Phase 6 exit criterion is met; Phase 6 is complete. PLAN checklist remains
    **34 complete, 7 open (41 total)** because this was a retrieval fix, not a new checkbox. The next
    task is **7.1 Citation post-check**, which was not started.

- **2026-11-30 — PLAN task 6.4 verification complete (sources and citations):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `43d6ee7d5c3d7176bdb25aa147ef3f7e711dfb34`. Work used the new branch
    `phase-6/sources-citations`. Only `frontend/` and the two documentation files changed; no backend,
    API contract, CORS, schema, retrieval setting or prompt was touched.
  - **Implementation:** `frontend/src/lib/lawref.ts` ports `lawref.NormalizeArticle`; invalid labels
    produce an empty string, canonical ids round-trip, thousands dots and ordinal marks are removed and
    suffixes are uppercased. `frontend/src/lib/citations.ts` builds a normalized law + article index
    and rewrites only matching `[LAW, art. N]` citations into Markdown links to `#fonte-N`; ordinary
    Markdown links, images and unmatched citations are left alone. `SourcesPanel` renders each
    assistant message's own sources with number, law, article, path, score, expandable text and the
    Planalto URL. A citation click opens the panel, expands, scrolls to and highlights the matching
    source. Per-message component state keeps panels independent.
  - **Normalization spot checks (browser import of `lawref.ts`):**

    | Input | `normalizeArticle` |
    |---|---|
    | `Art. 1º`, `Art. 1o`, `Art. 1°` | `Art. 1` |
    | `Art. 10.` | `Art. 10` |
    | `Art. 1.000` | `Art. 1000` |
    | `Art. 7º-A` | `Art. 7-A` |
    | `art. 59-a` | `Art. 59-A` |
    | `artigo 49` | `Art. 49` |
    | `Art. 1000`, `Art. 18-A-ADCT` | unchanged |
    | `cido` | empty string |

    `linkCitations` turned `[CC, art. 1.000]` into `#fonte-4` and `[CLT, art. 59-a]` into `#fonte-5`
    against a matching source index, while an unmatched `[CDC, art. 49]` stayed plain.
  - **Static verification (from `frontend/`):**

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `npx tsc --noEmit` | no output | 0 |
    | `npm run build` | 304 client and 61 SSR modules; `routes-*.js` 129.60 kB; built in 207 ms and 99 ms | 0 |
    | `git diff --check` | no output | 0 |

  - **Real browser/API smoke:** PostgreSQL was started with Podman Compose; the API ran from
    `backend/` with portable Go 1.27.4 and process-only `CHAT_MODEL=hy4-flash` /
    `CONDENSE_MODEL=hy4-flash`; the frontend ran on port 3000 with process-only
    `VITE_API_URL=http://localhost:8080`.

    | Interaction | Observed behavior |
    |---|---|
    | `Quanto tempo dura o aviso prévio?` | Six sources; answer contained link-styled `[CLT, art. 487]` and `[CF, art. 7]` citations with brackets preserved. |
    | Click `[CLT, art. 487]` | Panel opened, source 1 (`CLT, Art. 487`) expanded and received the emerald active highlight; no console error. |
    | Click `[CF, art. 7]` | Source 2 (`CF, Art. 7`) became active and expanded; source 1 remained expanded. |
    | Manual `Ver trecho` on source 3 | `CLT, Art. 488` expanded; `Ocultar trecho` appeared. |
    | `Ocultar fontes` / `Mostrar fontes (6)` | Source list removed and restored; expanded state persisted. |
    | Follow-up `E o que diz o art. 488 da CLT?` | Second message had its own six-source panel; `Busca: O que o art. 488 da CLT estabelece sobre o aviso prévio?`; clicking `[CLT, art. 488]` selected source 3 in that message while the first message kept its own active source. |
    | Planalto links | The six links point to two unique URLs (CLT and CF); both were opened and loaded — `Del5452compilado` (660,545 characters) and `Constituição` (888,792 characters). |
    | Console | No uncaught JavaScript or CORS errors. |

  - **Phase 6 exit status:** the canonical question `Posso devolver um produto comprado pela internet?`
    still returns the fixed not-found answer (the known 6.3 retrieval/answer limitation), so the Phase 6
    Done-when criterion remains open even though 6.1-6.4 are complete. The source/citation behavior was
    verified with the aviso-prévio answer, which produced six sources and two matching citations. This
    is not a 6.4 defect; resolving it belongs to retrieval/answer quality work.
  - **Cleanup and isolation:** frontend, API and PostgreSQL were stopped (`rag_pgdata` preserved); no
    screenshot or browser artifact was committed. No automated test, Vitest/Jest/Playwright/Cypress,
    fixture, mock or `go test` was created or run. No dependency was added in 6.4.
  - **Result:** PLAN checklist is now **34 complete, 7 open (41 total)**. Task 6.4 is complete; the
    Phase 6 exit criterion is still open. The next task must not start until requested.

- **2026-11-30 — PLAN task 6.3 verification complete (chat UI):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `6512bee493076298342eeeb47fe8c0e478902370`. Work used the new branch `phase-6/chat-ui`.
    Only `frontend/` and the two documentation files changed; no backend, API contract, CORS, schema,
    retrieval setting or prompt was touched. Task 6.4 (sources/citations) was not started.
  - **Implementation:** route `/` now renders the chat layout: user/assistant bubbles, Markdown for
    assistant tokens, Enter to send, Shift+Enter for a newline, disabled Enviar while streaming, a
    Parar button on the streaming answer, Nova conversa with a fresh `conversation_id`, history built
    from the React message state, the muted "Busca:" line on follow-ups, and the footer disclaimer.
    Stopped answers keep their partial content and gain a "Resposta interrompida." marker. The input
    auto-grows to 160 px; the first render showed a 2 px textarea scrollbar, fixed by adding the border
    height to the measured `scrollHeight`. Assistant Markdown uses custom Tailwind components for
    paragraphs, emphasis, lists, blockquotes, inline/block code, links and headings.
  - **Dependency:** `react-markdown@10.1.0` added with `--save-exact` (PLAN §2); no other runtime
    dependency was added.
  - **Static verification (from `frontend/`):**

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `npm install react-markdown@10.1.0 --save-exact` | 80 packages added, 210 audited, 0 vulnerabilities | 0 |
    | `npm ls react-markdown @tanstack/react-start @tanstack/react-router react react-dom vite typescript tailwindcss --depth=0` | `react-markdown@10.1.0` plus the pinned versions from §2 | 0 |
    | `npx tsc --noEmit` | no output | 0 |
    | `npm run build` | 301 client and 58 SSR modules; `routes-*.js` 125.61 kB; built in 224 ms and 105 ms | 0 |
    | `git diff --check` | no output | 0 |

  - **Real browser/API smoke:** PostgreSQL was started with Podman Compose; the API ran from
    `backend/` with portable Go 1.27.4 and process-only `CHAT_MODEL=hy4-flash` /
    `CONDENSE_MODEL=hy4-flash`; the frontend ran on port 3000 with process-only
    `VITE_API_URL=http://localhost:8080`.

    | Interaction | Observed behavior |
    |---|---|
    | Initial page | Empty state, footer disclaimer; Enviar and Nova conversa disabled. |
    | First send (Enter) | User bubble, "Buscando nas leis…", Parar visible, Enviar disabled, Nova conversa enabled. |
    | First-turn answer | `Quanto tempo dura o aviso prévio?` streamed Markdown with bold text, a two-item list and citations `[CLT, art. 487]` / `[CF, art. 7]`; no "Busca:" line on a first turn. |
    | Follow-up | `O que é justa causa na CLT?` showed `Busca: O que é justa causa na Consolidação das Leis do Trabalho (CLT)?`; the API log confirmed the same condense rewrite and `not_found:false`. |
    | Stop | Clicking Parar mid-answer kept the partial Markdown list, added "Resposta interrompida.", removed Parar, and the API logged `"status":"cancelled"`. |
    | Shift+Enter | Textarea value became `"linha 1\n"`; Enter still submits. |
    | Nova conversa | Messages cleared back to the empty state; Enviar and Nova conversa disabled again. |
    | Console | No uncaught JavaScript or CORS errors across the interactions. |

    The canonical Phase 6 question `Posso devolver um produto comprado pela internet?` still returned
    the fixed not-found answer in this run even though CDC Art. 49 was the top vector hit; that
    retrieval/answer limitation is unchanged and is not a UI defect. The UI was therefore verified with
    answers that did stream Markdown and citations.
  - **Cleanup and isolation:** frontend, API and PostgreSQL were stopped (`rag_pgdata` preserved); no
    screenshot or browser artifact was committed. No automated test, Vitest/Jest/Playwright/Cypress,
    fixture, mock or `go test` was created or run. No sources panel or citation-link behavior (6.4) was
    implemented.
  - **Result:** PLAN checklist is now **33 complete, 8 open (41 total)**. Task 6.3 is complete; the
    next checkbox is **6.4 Sources and citations**, which was not started.

- **2026-11-30 — PLAN task 6.2 verification complete (SSE client):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `1d78e4930516ce0ab3282111090a66161d7cbfc1`. Work used the new branch `phase-6/sse-client`.
    Only `frontend/src/lib/ask.ts`, `frontend/src/vite-env.d.ts` and the two documentation files were
    changed; no backend, API contract, CORS, schema or retrieval setting was touched. Task 6.3 was not
    started.
  - **Implementation:** `ask(request, handlers, signal)` POSTs JSON to
    `${VITE_API_URL}/api/ask` with `mode: "cors"`, no credentials and the caller's signal. The response
    is read with `ReadableStreamDefaultReader`; a streaming `TextDecoder` keeps incomplete UTF-8
    sequences, and a text buffer extracts complete `event:`/`data:` frames using LF, CRLF or CR
    separators. `meta`, `sources`, `token`, `done` and `error` map to optional handlers; unknown events
    are ignored; `done` and a handled `error` are terminal. HTTP, network and malformed-stream failures
    reject with `AskError` (`status` is set for HTTP errors), while cancellation preserves the original
    `AbortError`. `frontend/src/vite-env.d.ts` types `VITE_API_URL`.
  - **Static verification (from `frontend/`):**

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `npx tsc --noEmit` | no output | 0 |
    | `npm run build` | Vite 8.4.0; 140 client modules and 54 SSR modules; built in 159 ms and 79 ms | 0 |
    | `git diff --check` | no output | 0 |

    The production build currently tree-shakes `ask.ts` because no route imports it yet; TypeScript
    checks the module in strict mode. Phase 6.3 will import it.
  - **Real infrastructure:** `podman compose -f compose.yaml up -d --wait` exited 0 with
    `rag-postgres-1` healthy. The API ran from `backend/` with portable Go 1.27.4 and the repository
    `.env`; `GET /health` returned HTTP 200 `{"status":"ok"}`. A CORS preflight from
    `http://localhost:3000` returned HTTP 204 with `Access-Control-Allow-Origin:
    http://localhost:3000`, `Access-Control-Allow-Headers: Content-Type`, `Access-Control-Allow-Methods:
    GET,POST,OPTIONS` and `Vary: Origin`.
  - **Real browser/API smoke:** the frontend ran on port 3000 with process-only
    `VITE_API_URL=http://localhost:8080`; `ask` was imported from `/src/lib/ask.ts` in the page.

    | Scenario | Observed behavior |
    |---|---|
    | First call with repository config | `meta` → `sources` (6) → real provider `error` event after 11.1 s; `onError` received `Não foi possível concluir a resposta do modelo.` and `ask` resolved. |
    | Retry with process-only `CHAT_MODEL=hy4-flash` / `CONDENSE_MODEL=hy4-flash` | `meta` → `sources` (6) → 3 `token` events → `done`; 44-character answer with accented Portuguese, `not_found: true` (known retrieval miss for that question). |
    | Abort after the first token | `AbortController` produced the original `AbortError`; the API logged `"status":"cancelled"` for that request. |
    | Empty question | HTTP 400 body message surfaced as `AskError` with `status: 400`: `O campo question não pode ser vazio.` |
    | Throttled stream (Edge CDP `Network.emulateNetworkConditions`, 400 B/s, 150 ms latency) | 14 reads with chunk sizes `[1488,2365,1500×11,688]`; 13 reads ended with a partial frame, proving frames split across chunks; accented output decoded correctly. No read happened to split a UTF-8 code point, so that boundary is covered by source inspection of `TextDecoder(..., { stream: true })`. |

    Browser console showed only the expected HTTP 400 resource error; there were no CORS or uncaught
    JavaScript errors. After the final read-error refactor, the real call was repeated:
    `meta → sources:6 → 3 token events → done`, 44-character accented answer, 23.9 s.
  - **Error-path note:** malformed SSE JSON was not exercised with a mock endpoint, per the no-mocks
    rule; the `AskError` path was inspected in source, and a real provider `error` event exercised the
    `onError` delivery. The first repository-config stream failure was not investigated further because
    the backend and `.env` were out of scope; the phase-5 model override streamed normally.
  - **Cleanup and isolation:** frontend, API and PostgreSQL were stopped (`rag_pgdata` preserved); the
    temporary CDP verification script lived outside the repository and was deleted. No automated test,
    Vitest/Jest/Playwright/Cypress, fixture, mock or `go test` was created or run.
  - **Result:** PLAN checklist is now **32 complete, 9 open (41 total)**. Task 6.2 is complete; the
    next checkbox is **6.3 Chat UI**, which was not started.

- **2026-11-30 — PLAN task 6.1 verification complete (frontend scaffold):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `e99978eb1a6b267ad0af0fff6a3811af9cbb7730`. Work used the new branch `phase-6/scaffold`.
    Only `frontend/` and the two documentation files were changed; no backend file, schema, migration,
    prompt, retrieval setting, API contract or CORS configuration was touched. Tasks 6.2–6.4 were not
    started.
  - **Tooling:** no system Node.js was installed, so the plan's Node.js **26.13.1** LTS (win-x64 zip,
    SHA-256 `e2edda75bfb089654705cf65a13b58933bfd5f57148e8ebda916f58a2474f1f7`) and its bundled npm
    **11.20.0** were unpacked into the existing portable-tool directory and added to the session PATH.
    Nothing was installed system-wide.
  - **Scaffold:** `npx @tanstack/cli@latest create frontend --framework React --build-tool vite
    --no-examples --no-toolchain --no-git --no-intent --package-manager npm --no-install -y`
    generated the official React/Vite/Tailwind template. The unused default devtools packages
    (`@tanstack/react-devtools`, `@tanstack/react-router-devtools`, `@tanstack/devtools-vite`) were
    removed, and the route, root, Vite config, package versions, port 3000 and `.env.example` were
    adjusted to the task contract. `src/routes/index.tsx` is a minimal static page; there is no fetch,
    SSE, chat component, sources panel or component library. `src/routeTree.gen.ts` is the generated
    router tree from `vite build`.
  - **Effective versions (`npm ls`):** `@tanstack/react-start@1.169.7`, `@tanstack/react-router@1.170.46`,
    `react@19.3.1`, `react-dom@19.3.1`, `vite@8.4.0`, `@vitejs/plugin-react@6.3.0`, `typescript@7.0.2`,
    `tailwindcss@4.3.5`, `@tailwindcss/vite@4.3.5`. `npm ls` exited 0; `react-markdown` was deliberately
    not installed (Phase 6.3).
  - **Verification (from `frontend/`):**

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `npm install` | `added 123 packages, and audited 130 packages in 17s`; `found 0 vulnerabilities` | 0 |
    | `npm ls @tanstack/react-start @tanstack/react-router react react-dom vite typescript tailwindcss` | the versions above, all deduped | 0 |
    | `npm run build` | `vite v8.4.0`; 140 client modules and 54 SSR modules transformed; client `styles-*.css` 5.60 kB, `index-*.js` 340.68 kB; built in 155 ms and 77 ms | 0 |
    | `npx tsc --noEmit` | no output | 0 |
    | `npm run dev` | `VITE v8.4.0 ready in 437 ms`; `Local: http://localhost:3000/` | server stopped after the check |
    | `Invoke-WebRequest http://localhost:3000/` | `STATUS=200`, `TITLE_MATCH=True`, `H1_MATCH=True` | 0 |

  - **TypeScript 7 decision:** the official template's `tsc --noEmit` and production build both passed
    with TypeScript **7.0.2**, so the PLAN §2 fallback to the latest 6.x was not used. The outcome is
    recorded in PLAN §2.
  - **Isolation:** no automated test, Vitest/Jest/Playwright/Cypress, fixture, mock or `go test` was
    created or run; no Docker command was used; Podman and PostgreSQL were not needed. `frontend/.env`
    was not created and no environment secret was read or printed.
  - **External commit:** `compose.yaml` was modified outside this task at 17:18 (PostgreSQL port changed
    to `127.0.0.1:5432:5432`) and committed externally as `067fb18 chore(compose): bind Postgres to
    loopback only`. It sits between the Phase 5 baseline and the frontend commit; the frontend commit
    does not modify it. The final tree is clean after the frontend commit.
  - **Result:** PLAN checklist is now **31 complete, 10 open (41 total)**. Task 6.1 is complete; the
    next checkbox is **6.2 SSE client**, which was not started.

- **2026-11-30 — Phase 5 exit review closed (follow-up retrieves CDC articles):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `907ea9582632c7ef9a3da0066834bf066e7f2b49`. Work used the new branch `phase-5/exit-review`.
    The audit read PLAN §13 Phase 5 (including the P5.8 note and Done-when), BACKLOG P5.5–P5.8 and the
    P5.8 `EVAL_LOG.md` entry. P5.1–P5.8 were preserved; no code, retrieval setting, schema, migration,
    sqlc query or Phase 6 task was changed.
  - **Criterion audit:** the original Done-when text requires only that the follow-up
    `E se eu comprei na loja física?` (with CDC history) "retrieves CDC articles". The stricter reading
    that it must retrieve its expected CDC Art. 49 was added in P5.8 by the agent, not by the plan.
    P5.8 had already shown the condense-on miss and the condense-off rank-1 hit. With user approval, the
    literal plan text prevails, the stricter note is withdrawn, and the Art. 49 recall miss is carried to
    the Phase 7 quality pass (7.3).
  - **Infrastructure:** `podman compose -f compose.yaml up -d --wait` from the repository root exited 0
    and reported `rag-postgres-1` healthy (`pgvector/pgvector:0.8.7-pg19-trixie`). SQL reads confirmed
    eight laws and 4,304 chunks. The API was started from `backend/` with the portable Go 1.27.4
    toolchain and process-only `CHAT_MODEL=hy4-flash` / `CONDENSE_MODEL=hy4-flash`; `.env` and repository
    configuration were unchanged. `GET /health` returned HTTP 200 `{"status":"ok"}`.
  - **`/api/ask` smoke:** `curl.exe -s -N -X POST http://localhost:8080/api/ask` with a valid UUID,
    CDC history (internet purchase + an assistant answer citing CDC Art. 49) and question
    `E se eu comprei na loja física?` returned HTTP 200 and exit code 0 after 13.73 s. The SSE stream
    was `meta → sources → token… → done`:
    - `meta`: `{"standalone_question":"Posso devolver um produto comprado em uma loja física?"}`.
    - `sources`: six results, all `"law":"CDC"` — Art. 18 (score 0.7001), Art. 12 (0.6536), Art. 54-F
      (0.6002), Art. 6 (0.6152), Art. 58 (0.6140) and Art. 26 (0.6081). CDC Art. 49 was absent.
    - `token…`: `Nao encontrei a resposta nas leis indexadas.` in four deltas.
    - `done`: `{"usage":{"prompt_tokens":3001,"completion_tokens":1428,"cost":0},"latency_ms":10000,"not_found":true}`.
    - The one structured `ask request` record matched the stream: same standalone question, chunk ids
      `[448,442,491,3573,496,456]`, the six scores, `latency_ms:13728`, `not_found:true`; no history,
      Authorization or API key was logged.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

  - **Decision:** the literal Phase 5 exit criterion is met, so Phase 5 is closed. The smoke reproduced
    the known condense-on retrieval limitation: the follow-up stays in the CDC but misses Art. 49 and
    ends in the fixed not-found answer. No retrieval tuning was performed; the miss remains assigned to
    Phase 7.3. Phase 6.1 was not started.
  - **Isolation:** no automated test, `go test`, fixture, golden, fake, `httptest`, retrieval/chunking/
    embed-text change, `TOP_K`/`MIN_SCORE`/model/dimension change, schema, migration or later-phase
    feature was created or run.

- **2026-11-30 — PLAN task 5.8 verification complete (Follow-up evaluation):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `ce2bb3673aee64f75a818690339e2f4d820d0935`. Work used the requested new branch
    `phase-5/p58-followup-eval`. P5.1–P5.7 records were preserved; no later phase was started. The
    Phase 5 exit criterion remains open because the canonical store follow-up did not retrieve CDC
    Art. 49 with condensing enabled.
  - **Dataset:** appended five follow-up cases to `backend/eval/questions.yaml` with histories and
    verified expectations: CDC Art. 49, CF Art. 5, CLT Art. 71, ECA Art. 2 and CC Art. 927. Each expected
    article was checked against the parsed text in PostgreSQL before the runs; the original 28 entries
    were unchanged.
  - **Implementation:** `cmd/eval` now validates optional history, reports single-turn and follow-up
    metrics separately, prints the search question for every follow-up, and accepts `--no-condense`.
    With condensing enabled it uses the real `rag.Condense` and `llm.ChatStreamer.Complete`; with
    `--no-condense` it skips the Complete call and retrieves the original question. Retrieval options,
    `TOP_K`, `MIN_SCORE`, corpus, chunking and embed text were unchanged.
  - **Provider configuration:** the repository-configured `hy4-flash-free` returned HTTP 410. With user
    approval, both eval runs used process-only `CHAT_MODEL=hy4-flash` and `CONDENSE_MODEL=hy4-flash`;
    `.env` and repository configuration were unchanged. A first condense-on attempt fell back for all
    five cases because `.env` supplied the deprecated condense model; with the process override, 4/5
    follow-ups were rewritten and 1 used fallback.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

  - **Infrastructure:** `podman compose -f ../compose.yaml up -d --wait` exited 0 and reported
    `rag-postgres-1` healthy. Reads confirmed PostgreSQL `19.0 (Debian 19.0-1.pgdg13+1)`, pgvector
    `0.8.7`, eight laws and 4,304 chunks. Both eval commands used the real embedding provider and exited
    0. No migration, ingest or database write ran.
  - **Condense on:** `CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval` exited 0.
    Single-turn (24 answerable): Hit@1 0.6667, Hit@3 0.8333, Hit@6 1.0000, MRR 0.7653. Follow-ups (5):
    Hit@1 0.6000, Hit@3 0.8000, Hit@6 0.8000, MRR 0.6667; 1/5 condense fallback. The canonical
    `E se eu comprei na loja física?` was rewritten to
    `Posso devolver um produto comprado em uma loja física?` and missed CDC Art. 49 at rank 0.
  - **Condense off:** `CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval --no-condense`
    exited 0. Single-turn: Hit@1 0.6667, Hit@3 0.8333, Hit@6 0.9583, MRR 0.7583. Follow-ups:
    Hit@1 0.6000, Hit@3 1.0000, Hit@6 1.0000, MRR 0.8000; no misses and no condense calls. The canonical
    follow-up retrieved CDC Art. 49 at rank 1.
  - **Comparison:** condense-on minus condense-off for follow-ups: Hit@1 0.0000, Hit@3 -0.2000,
    Hit@6 -0.2000, MRR -0.1333, answerable misses +1. Single-turn differences are provider
    embedding-score drift, not condensing. All four single-turn no-answer cases were false positives in
    both runs. No retrieval tuning was performed.
  - **Documentation:** full outputs, comparison table and decision are appended to `docs/EVAL_LOG.md`;
    raw logs are `p58-eval-condense-on-final.log` and `p58-eval-condense-off-final.log` under
    `C:\Users\wakim\AppData\Local\Temp\opencode\`.
  - **Isolation:** no automated test, `go test`, fixture, golden, fake, `httptest`, schema, migration,
    sqlc query, retrieval tuning, chunking/embed-text change, model/dimension default change,
    `TOP_K`/`MIN_SCORE` change, CORS change, citation post-check, law filter or later-phase feature was
    added. Temporary diagnostic CLIs were removed. Podman was stopped afterward and `rag_pgdata`
    preserved.
  - **Result:** PLAN task 5.8 is complete with current evidence. The checklist is **30 complete, 11 open
    (41 total)**. The next step is the **Phase 5 exit review**; 6.1 must not start until the exit
    criterion is resolved. The Phase 5 exit remains open because the canonical store follow-up did not
    retrieve its expected CDC Art. 49 with condensing enabled.

- **2026-11-30 — PLAN task 5.7 verification complete (Structured request logging):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `3f3d3d2a12a7f1e0763288d778df05704fed14ab`. Work used the requested new branch
    `phase-5/p57-structured-logging`. P5.1–P5.6 records were preserved, P5.8 was not started, and the
    Phase 5 exit criterion remained open.
  - **Implementation delegation:** a `general` subagent using the available `opencode/hy4-flash-free`
    model changed `backend/cmd/api/main.go` and `backend/internal/httpapi/ask.go`. The API now installs
    a JSON `slog` handler on stdout using `cfg.LogLevel`; accepted levels are `debug/info/warn/error`,
    with a generic warning and `info` fallback for invalid values, without echoing the bad value.
    `Ask` has one deferred `slog.Info("ask request", …)` covering every return path. Fields are
    `status`, `question`, `standalone_question`, `chunk_ids`, `scores`, `latency_ms`, `prompt_tokens`,
    `completion_tokens`, `not_found`, plus `cost` only when the provider reported it. Only chunk IDs and
    vector scores are copied from results; no history, headers, answer text or source content is stored.
  - **Independent review:** a second `general` subagent using `opencode/hy4-flash-free` returned
    **PASS, no blocking findings**. It confirmed the JSON handler, single deferred record, exact key set,
    absence of history/Authorization/API-key/content fields and unchanged P5.1–P5.6 HTTP behavior.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

  - **Infrastructure:** an initial `podman compose up` failed because a stale `gvproxy` still owned port
    5432. After a clean Podman machine stop/start cycle (exited 0), `podman compose -f ../compose.yaml
    up -d --wait` exited 0 and reported `rag-postgres-1` healthy. Read-only psql exited 0 with PostgreSQL
    `19.0 (Debian 19.0-1.pgdg13+1)`, pgvector `0.8.7`, eight laws and 4,304 chunks. A metadata-only
    forwarding proxy ran on port 18088; API processes ran on ports 8080 and 8081. Provider logs were not
    used to inspect secrets. `.env` was not edited and `OPENCODE_API_KEY` was not read directly, printed
    or logged.
  - **Validation failure:** an empty-question request returned HTTP 400 with curl exit 0 and exactly one
    new record: `status=invalid_request`, empty question/standalone and empty chunk arrays. Evidence:
    `p57-api.stdout.log` and `p57-invalid.json`.
  - **Success:** the configured `hy4-flash-free` returned provider HTTP 410 and two other tested free
    models returned HTTP 400. With the user's approval, a process-only `CHAT_MODEL=hy4-flash` override
    produced a real successful stream: HTTP 200, curl 0, exactly one new record with
    `status=ok`, `chunk_ids=[1841,1824,448,480,456,3229]`, six scores, `prompt_tokens=2361`,
    `completion_tokens=2182`, `cost=0` and `not_found=false`. The repository configuration and `.env`
    were unchanged. Evidence: `p57-api-success3.stdout.log`, `p57-success4.sse` and `p57-proxy.log`.
  - **Not-found:** the port-8081 process used only a process-level `MIN_SCORE=0.99` override. An off-topic
    question returned HTTP 200/curl 0 with exactly one record:
    `status=not_found`, empty chunk arrays, zero tokens and `not_found=true`; the proxy observed only an
    embeddings request. Evidence: `p57-notfound-api.stdout.log` and `p57-notfound.sse`.
  - **Retrieval failure:** `podman compose -f ../compose.yaml stop postgres` exited 0; the next valid
    request returned HTTP 500 with curl 0 and exactly one record: `status=retrieval_failed`, empty chunk
    arrays and zero tokens. `podman compose up -d --wait postgres` then exited 0. Evidence:
    `p57-api-success3.stdout.log` and `p57-dbdown.json`.
  - **Follow-up and leak check:** a request with distinct user/assistant marker text produced exactly one
    `status=ok` record. Checks found zero `history` keys, zero assistant-marker hits and zero
    Authorization/API-key fields. The user marker appeared only inside `standalone_question` because the
    condensing fallback combines the last user turn with the original question; the full history array
    and assistant message were not logged. Evidence: `p57-api-success3.stdout.log` and
    `p57-log-summary.txt`.
  - **Isolation and shutdown:** no automated test, `go test`, fixture, golden, fake, `httptest`, schema,
    migration, sqlc query, retrieval tuning, chunking/embed-text change, model/dimension change,
    `TOP_K`/`MIN_SCORE` change, CORS change, citation post-check, law filter, P5.8 or later-phase feature
    was added. Temporary API/proxy processes were stopped and verified absent.
    `podman compose -f ../compose.yaml down` exited 0, no `rag-postgres-1` container remained, and
    `podman volume exists rag_pgdata` exited 0 with the volume preserved.
  - **Result:** PLAN task 5.7 is complete with current evidence. The checklist is **29 complete, 12 open
    (41 total)**; the next task is **5.8 Follow-up evaluation**. The Phase 5 exit criterion remains open.

- **2026-11-30 — PLAN task 5.6 verification complete (Conversation memory):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `3f125ee01d3cf80138a2b077bf6c4cb667f27da9`. Work used the requested new branch
    `phase-5/p56-conversation-memory`. P5.1–P5.5 records were preserved, P5.7/P5.8 were not started,
    and the Phase 5 exit criterion remained open.
  - **Implementation delegation:** a `general` subagent using `opencode-go/hy4-flash-free` added
    `backend/internal/rag/memory.go` and changed `backend/internal/httpapi/ask.go`. `TruncateHistory`
    returns a copy of the last `historyTurns` pairs (`2*historyTurns` messages), with safe behavior for
    non-positive windows. `Condense` calls only `llm.ChatStreamer.Complete` with the exact PLAN §7 prompt
    (instruction lines, `<historico>` with `usuário:`/`assistente:` roles, `Última pergunta:`), under a
    5 s context timeout. It trims the reply, rejects empty replies, and returns
    `last user message + " " + original question` on any failure. The handler accepts history,
    converts/truncates it, skips condensing on empty history, retrieves with the standalone question,
    emits it in `meta`, and calls `BuildMessages(question, truncated, results)`. The §3 validation cap
    still rejects histories larger than the configured window; the task ambiguity was resolved by
    keeping that decided contract.
  - **Independent review:** a second `general` subagent using `opencode-go/hy4-flash-free` returned
    **PASS, no blocking findings**. It confirmed both functions, the exact prompt, timeout/fallback,
    handler wiring, unchanged not-found/SSE/error/cancellation paths and all real smoke evidence.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

  - **Infrastructure:** `podman compose -f ../compose.yaml up -d --wait` exited 0 and reported
    `rag-postgres-1` healthy. Read-only psql exited 0 with PostgreSQL
    `19.0 (Debian 19.0-1.pgdg13+1)`, pgvector `0.8.7`, eight laws and 4,304 chunks. Two API processes
    used ports 8080 (default `HISTORY_TURNS=4`) and 8082 (`HISTORY_TURNS=2` only as a process override);
    a metadata-only forwarding proxy used port 18086. Its logs recorded only method, path, model, stream
    flag, session header, User-Agent, status, message counts/roles, hashes and stream counts. Searches
    for `authorization`, `bearer`, `api_key` and `secret` across all three provider logs returned zero
    hits. `.env` was not edited and `OPENCODE_API_KEY` was not read directly, printed or logged.
  - **Empty history:** a real `/api/ask` request returned HTTP 200/curl 0 with the question as
    `meta.standalone_question`. The proxy advanced only through embedding request 1 and answer-stream
    request 2: **zero** non-streaming chat requests, so condensing was skipped. Evidence:
    `p56-empty-summary.txt` and `p56-proxy-normal.log`.
  - **Follow-up with history:** a request with two history messages returned HTTP 200/curl 0. Proxy
    request 3 was the real non-streaming condense (`stream=false`, one user message), request 4 the
    embedding, and request 5 the answer stream with `message_count=4` and
    `message_roles=system,user,assistant,user`. `meta` was the rewritten question
    `"Posso devolver um produto comprado em uma loja física?"`, not the original. Evidence:
    `p56-followup-summary.txt`. The six sources did not include CDC Art. 49 and `not_found` was true;
    this retrieval-quality observation was recorded without any tuning because it belongs to Phase 4.
  - **Window verification:** because §3 validation caps history at `HISTORY_TURNS*2`, an over-window
    request cannot be sent through `/api/ask` without changing that contract. With the user's approval,
    truncation was verified by source inspection and a temporary manual CLI call: six messages with
    `historyTurns=2` produced four messages with roles `[user assistant user assistant]`, starting at
    the third input message. Evidence: `p56-truncate-cli-summary.txt`. A real API request against the
    `HISTORY_TURNS=2` process with four history messages produced answer-stream request 8 with
    `history_message_count=4`, `message_count=6` and roles
    `system,user,assistant,user,assistant,user`. Evidence: `p56-trunc-summary.txt`.
  - **Condense failure fallback:** the proxy was used, after explicit user authorization, to replace
    only the non-streaming chat Authorization with a fixed invalid value; it was never logged. The real
    provider returned HTTP 401 for the condense request, after which the embedding and answer stream
    succeeded. `meta.standalone_question` was exactly
    `Posso devolver um produto comprado pela internet? E se eu comprei na loja física?`. Evidence:
    `p56-proxy-fail.log` and `p56-condense-fail-summary.txt`.
  - **Condense timeout fallback:** the proxy delayed only the non-streaming chat request by 7 s. The
    client's 5 s context expired at ~5 s; the proxy recorded `condense_delay_start`,
    `upstream_context_cancelled`, then `condense_delay_done`/`upstream_request_failed`. Retrieval and
    the answer stream continued, and `meta.standalone_question` was again the exact fallback above.
    Evidence: `p56-proxy-delay.log` and `p56-condense-timeout-summary.txt`.
  - **Isolation and shutdown:** no automated test, `go test`, fixture, golden, fake, `httptest`,
    recorded-stream server, schema, migration, sqlc query, retrieval tuning, chunking/embed-text change,
    model/dimension change, `TOP_K`/`MIN_SCORE` change, CORS change, structured logging, citation
    post-check, law filter, P5.7/P5.8 or later-phase feature was added. Temporary API/proxy processes
    were stopped and verified absent. `podman compose -f ../compose.yaml down` exited 0, no
    `rag-postgres-1` container remained, and `podman volume exists rag_pgdata` exited 0 with the volume
    preserved.
  - **Result:** PLAN task 5.6 is complete with current evidence. The checklist is **28 complete, 13 open
    (41 total)**; the next task is **5.7 Structured request logging**. The Phase 5 exit criterion
    remains open.

- **2026-11-30 — PLAN task 5.5 verification complete (single-turn `/api/ask`):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `2071c919f01b8ed60c3cfe18d83760a5e6fbe789`. Work used the requested new branch
    `phase-5/p55-single-turn-api`. P5.1–P5.4 records were preserved, P5.6/P5.7/P5.8 were not started,
    and the Phase 5 exit criterion remained open.
  - **Implementation delegation:** a `general` subagent using `opencode-go/hy4-flash-free` audited
    `internal/httpapi/ask.go`, `server.go`, `cmd/api/main.go` and the real `llm.ChatStreamer`. No code
    gap was found and no code file changed. It confirmed JSON decoding and validation, retrieval before
    SSE, the not-found guard, event ordering, hand-written `writeEvent` framing, JSON/SSE error paths,
    request-context cancellation and server timeouts (`WriteTimeout: 0`, `ReadHeaderTimeout: 10s`).
  - **Independent review:** a second `general` subagent using `opencode-go/hy4-flash-free` returned
    **PASS, no blocking findings**. It confirmed every contract point by source inspection and the real
    smoke evidence, including strict framing, escaped newline, no-chat not-found, disconnect cancellation,
    the 401-induced SSE error and the absence of tests/fakes or secret leakage.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

    A scoped `git diff --exit-code` over HTTP handlers, API wiring, LLM, RAG, store, migrations, eval
    data and `.env.example` printed nothing and exited 0.
  - **Infrastructure:** `podman compose -f ../compose.yaml up -d --wait` exited 0 and reported
    `rag-postgres-1` healthy. Read-only psql exited 0 with PostgreSQL
    `19.0 (Debian 19.0-1.pgdg13+1)`, pgvector `0.8.7`, eight laws and 4,304 chunks. Temporary API
    processes used ports 8080 and 8081; a metadata-only forwarding proxy used port 18084. Logs recorded
    only method, path, model, stream flag, session header, User-Agent, status, message metadata and
    stream counts. Searches for `authorization`, `bearer` and `api_key` in both provider logs returned
    zero hits. `.env` was not edited and `OPENCODE_API_KEY` was not read directly, printed or logged.
  - **JSON validation:** eight real `POST /api/ask` requests returned HTTP 400 with curl exit 0 and plain
    JSON bodies. Evidence is in `p55-validation-summary.txt`.

    | Case | Body |
    |---|---|
    | missing `conversation_id` | `{"error":"O campo conversation_id é obrigatório."}` |
    | invalid UUID | `{"error":"O campo conversation_id deve ser um UUID válido."}` |
    | whitespace question | `{"error":"O campo question não pode ser vazio."}` |
    | 1,001-character question | `{"error":"O campo question deve ter no máximo 1000 caracteres."}` |
    | malformed JSON | `{"error":"Não foi possível interpretar o JSON da requisição."}` |
    | two JSON objects | `{"error":"O corpo da requisição deve conter apenas um objeto JSON."}` |
    | non-empty history | `{"error":"Perguntas de acompanhamento ainda não estão disponíveis. Envie apenas a primeira pergunta."}` |
    | unknown field | `{"error":"Não foi possível interpretar o JSON da requisição."}` |

  - **Success stream:** a real `curl --no-buffer` request with no history and the question
    `Qual o prazo para desistir de uma compra feita pela internet? Responda em dois parágrafos.` returned
    HTTP 200 and curl exit 0. Headers were `Content-Type: text/event-stream`, `Cache-Control: no-cache`,
    `X-Accel-Buffering: no` and `Transfer-Encoding: chunked`. The raw stream in `p55-ask.sse` had strict
    `event: …\ndata: …\n\n` framing for all 29 events: `meta → sources → token×26 → done`.
    `meta.standalone_question` matched the question exactly; the six sources had exactly
    `n,law,article,path,url,score,content` and included CDC Art. 49. One token contained the escaped
    newline sequence `{"text":". 49].\n\n"}`. The final event was
    `{"usage":{"prompt_tokens":3332,"completion_tokens":2970,"cost":0},"latency_ms":22650,"not_found":false}`
    and the raw stream contained no `reasoning`. Summary: `p55-ask-summary.txt`.
  - **Active provider observation:** `p55-proxy-normal.log` request 1 was the embedding (HTTP 200), and
    request 2 was the real chat stream with `model=hy4-flash-free`, `stream=true`,
    `stream_options_present=true`, `message_roles=system,user`, `history_message_count=0`,
    `context_block_count=6`, `system_prompt_exact=true`, `context_wrapper_valid=true`,
    `question_suffix_exact=true`, session UUID and `User-Agent=lei-rag/0.1.0`. Provider status was 200;
    stream metadata recorded 26 content deltas, zero reasoning deltas and one usage chunk.
  - **Not-found guard:** a second API process used only a process-level `MIN_SCORE=0.99` override on port
    8081. An off-topic question returned HTTP 200/curl 0 with `meta → sources:[] → token → done`, the exact
    token `{"text":"Não encontrei a resposta nas leis indexadas."}` and
    `{"usage":{"prompt_tokens":0,"completion_tokens":0},"latency_ms":4256,"not_found":true}`. The proxy
    log advanced by exactly one embeddings request (request 3) and **no** chat request. Evidence:
    `p55-notfound.sse` and `p55-notfound-summary.txt`.
  - **Disconnect cancellation:** `curl --no-buffer --max-time 10` against the main API exited 28 after
    8,782 bytes and stopped after `meta`/`sources`. The proxy recorded request 5 as a real chat stream
    followed by `upstream_context_cancelled` and `downstream_write_failed`, confirming the upstream call
    was cancelled by the disconnected client context. Evidence: `p55-disconnect.sse`.
  - **JSON retrieval failure:** `podman compose -f ../compose.yaml stop postgres` exited 0; the next valid
    ask request returned HTTP 500 with curl exit 0 and
    `{"error":"Não foi possível buscar trechos das leis."}`. The proxy recorded only embedding request 6.
    `podman compose up -d --wait postgres` then exited 0; `/health` returned HTTP 200 again. No fake
    retriever was used.
  - **SSE error:** the temporary proxy was used, after explicit user authorization, to inject provider
    failures without faking a response body. An empty upstream body and truncations at 512 and 100 bytes
    were treated by the SDK as clean EOF and produced `done`, so those attempts were discarded. The final
    attempt replaced only the outgoing Authorization value with a fixed invalid value, never logged it,
    and the real provider returned HTTP 401. The API streamed `meta → sources → error`, HTTP 200, curl 0,
    with no `done` and no token; the error body was
    `{"message":"Não foi possível concluir a resposta do modelo."}`. Evidence:
    `p55-proxy-401.log`, `p55-sse-error-401.sse` and `p55-sse-error-summary.txt`.
  - **Earlier-task bugs:** the P3.2 `laws.aliases` persistence bug and P4.2 law-root URL limitation remain
    unchanged and were reported before any potential alteration. No new earlier-task bug was found.
  - **Isolation and shutdown:** no automated test, `go test`, fixture, golden, fake, `httptest`,
    recorded-stream server, schema, migration, sqlc query, retrieval tuning, chunking/embed-text change,
    model/dimension change, `TOP_K`/`MIN_SCORE` default change, CORS change, structured logging, citation
    post-check, law filter, P5.6/P5.7/P5.8 or later-phase feature was added. Temporary API/proxy processes
    were stopped and verified absent. `podman compose -f ../compose.yaml down` exited 0, no
    `rag-postgres-1` container remained, and `podman volume exists rag_pgdata` exited 0 with the volume
    preserved.
  - **Result:** PLAN task 5.5 is complete with current evidence. The checklist is **27 complete, 14 open
    (41 total)**; the next task is **5.6 Conversation memory**. The Phase 5 exit criterion remains open.

- **2026-11-30 — PLAN task 5.4 verification complete (Chat streaming client):**
  - **Baseline and scope:** work continued on `phase-5/p53-p54-api-foundation` after the P5.3 commit
    `056eaae`. P5.3 evidence and the P5.1/P5.2 records were preserved. No P5.5 or later task was started,
    and the Phase 5 exit criterion remained open.
  - **Implementation delegation:** a `general` subagent using `opencode-go/hy4-flash-free` audited
    `internal/llm/{llm,chat,chat_client}.go`, config loading and `cmd/api` wiring. No code gap was found
    and no code file changed. The exact `ChatStreamer` signatures are present; `Stream` uses
    `cfg.ChatModel`; `Complete` uses `cfg.CondenseModel` with `CHAT_MODEL` fallback; both calls set
    `x-opencode-session` and `User-Agent: lei-rag/0.1.0`. `Stream` reads only `Delta.Content`, skips empty
    content and never reads reasoning; `Complete` returns only `Message.Content`. Usage mapping and
    `stream_options.include_usage` are present.
  - **Independent review:** a second `general` subagent using `opencode-go/hy4-flash-free` returned
    **PASS, no blocking findings**. It confirmed every source contract point, the config wiring, the
    deliberate real-provider evidence and the absence of prohibited artifacts or forbidden changes.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

    A scoped `git diff --exit-code` over `backend/internal/llm`, config, API wiring, RAG, HTTP handlers,
    store, migrations, eval data and `.env.example` also printed nothing and exited 0.
  - **Smoke setup:** a temporary `backend/.p54-smoke/main.go` CLI loaded the real config, constructed the
    real `OpenCodeChat`, and made one deliberate `Stream` call followed by one deliberate `Complete`
    call. It was not a test, fake or recorded-stream server and was removed after the run. The command
    was `go run ./.p54-smoke` from `backend/` with the portable toolchain and a process-only
    `OPENCODE_BASE_URL` override pointing at the same sanitized local proxy. `.env` was not edited and
    `OPENCODE_API_KEY` was not read directly, printed or logged.
  - **Client output:** `GO_RUN_EXIT=0`; raw output is in
    `C:\Users\wakim\AppData\Local\Temp\opencode\p54-client-smoke.log`.

    ```text
    chat_model=hy4-flash-free
    condense_model=hy4-flash-free
    stream_usage={"prompt_tokens":52,"completion_tokens":353,"cost":0}
    stream_error=<nil>
    stream_token_count=8
    stream_content="O direito de arrependimento garante 7 dias para desistir da compra online, com reembolso integral e sem precisar justificar."
    complete_usage={"prompt_tokens":64,"completion_tokens":1362,"cost":0}
    complete_error=<nil>
    complete_content="O que devo fazer se comprei na loja física?"
    ```

  - **Sanitized provider metadata:** `p54-client-proxy.log` request 3 was the real `Stream` call:
    `POST /inference/go/openai/v1/chat/completions`, HTTP 200, `model=hy4-flash-free`, `stream=true`,
    `stream_options_present=true`, `message_roles=system,user`, the supplied conversation UUID in
    `x-opencode-session`, and `User-Agent=lei-rag/0.1.0`. Stream metadata recorded
    `content_delta_count=8`, `reasoning_delta_count=0`, `usage_chunk_count=1` and `done_marker=true`.
    The eight content deltas match the client's eight callbacks, and the final usage matches the client
    output. Request 4 was the real `Complete` call: HTTP 200, the same configured model and headers,
    `stream=false`, `choice_count=1`, `content_present=true`, `reasoning_field_present=false` and
    `usage_present=true`. The proxy logged no Authorization, request/response bodies, prompts, tokens or
    secrets.
  - **Source-level reasoning check:** `chat_client.go:92` forwards only `chunk.Choices[0].Delta.Content`;
    no reasoning field is read. `chat_client.go:137` returns only `res.Choices[0].Message.Content`.
    Therefore `Stream` cannot expose reasoning and `Complete` cannot return it, independently of whether
    a provider response includes such a field.
  - **Infrastructure and shutdown:** PostgreSQL 19 + pgvector 0.8.7 remained healthy from the P5.3
    setup while the P5.4 provider calls ran. The temporary API/proxy processes were stopped and verified
    absent. `podman compose -f ../compose.yaml down` exited 0, `rag-postgres-1` was removed, and
    `podman volume exists rag_pgdata` exited 0; the persistent volume was preserved.
  - **Limitations:** `CONDENSE_MODEL` was unset, so both live calls resolved to `hy4-flash-free` through
    the configured fallback. The distinct-condense-model branch was confirmed by source inspection, not
    by changing the model for a live call. `Complete` has no in-repository caller until P5.6; the
    deliberate external smoke call exercised it directly as required.
  - **Earlier-task bugs:** the P3.2 `laws.aliases` persistence bug and P4.2 law-root URL limitation remain
    unchanged and were reported before any potential alteration. No new earlier-task bug was found.
  - **Isolation:** no automated test, `go test`, fixture, golden, fake, `httptest`, recorded-stream server,
    schema, migration, sqlc query, retrieval tuning, chunking/embed-text change, model/dimension change,
    `TOP_K`/`MIN_SCORE` change, CORS change, structured logging, citation post-check, law filter, P5.5 or
    later-phase feature was added.
  - **Result:** PLAN task 5.4 is complete with current evidence. The checklist is **26 complete, 15 open
    (41 total)**; the next task is **5.5 `POST /api/ask` (single turn)**. The Phase 5 exit criterion
    remains open.

- **2026-11-30 — PLAN task 5.3 verification complete (Prompt builder):**
  - **Baseline and scope:** clean `main` and `origin/main` both pointed at
    `94d431086b3c3d9f39e4738ee155830a7e06f611`. Work used the requested new branch
    `phase-5/p53-p54-api-foundation`. P5.1/P5.2 records were preserved, the Phase 5 exit criterion
    remained open, and no later task was started.
  - **Implementation delegation:** a `general` subagent using `opencode-go/hy4-flash-free` audited
    `internal/rag/prompt.go` and the active call in `internal/httpapi/ask.go`. No code gap was found
    and no code file changed. Exact UTF-8 comparison reported `MATCH=True` for `messageSystemPrompt`
    against PLAN §7. `BuildMessages` appends system, each history turn verbatim, then the user context
    message. Empty results produce exactly `<contexto>\n</contexto>\n\nPergunta: {question}`. The active
    handler still calls `rag.BuildMessages(question, nil, results)` after the unchanged not-found guard.
  - **Independent review:** a second `general` subagent using `opencode-go/hy4-flash-free` returned
    **PASS, no blocking findings**. It confirmed the signature, exact system text, ordering, context
    format, empty-context construction, active handler and real smoke evidence by source inspection.
  - **Earlier-task bug reported, not altered:** P3.2 does not persist `laws.aliases`; `UpsertLaw` updates
    only `slug`, `title`, `short_name` and `url`, so all database aliases remain `{}`. This affects the
    future P4.6 article lookup and requires query/sqlc/ingest changes outside this wave. The known P4.2
    law-root URL limitation also remains unchanged. The unused legacy `BuildPrompt` wording is not on
    the active path.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

  - **Infrastructure:** `podman compose -f ../compose.yaml up -d --wait` exited 0 and reported
    `rag-postgres-1` healthy. `podman ps --filter name=rag-postgres-1` printed
    `rag-postgres-1 Up About a minute (healthy)`. Read-only psql exited 0 and reported PostgreSQL
    `19.0 (Debian 19.0-1.pgdg13+1)`, pgvector `0.8.7`, eight laws and 4,304 chunks. No migration,
    ingest or database write ran.
  - **Smoke setup:** a temporary API binary ran on `127.0.0.1:8080` through a temporary local proxy on
    `127.0.0.1:18082`. The proxy logged only method, path, model, stream flag, session header,
    User-Agent, status, message roles/counts, context counts/format booleans, hashes and stream counts.
    It never logged Authorization, request bodies, response bodies, prompts, tokens or secrets.
    `.env` was not edited and `OPENCODE_API_KEY` was not read directly, printed or logged.
  - **Instrumentation retries:** the first `/api/ask` returned HTTP 500 with
    `{"error":"Não foi possível buscar trechos das leis."}` and curl exit 0 because the temporary proxy
    mishandled gzip; a diagnostic `go run ./cmd/search` exited 1 with `flate: corrupt input before offset
    1302`. The second attempt returned the same HTTP 500/curl 0 and the diagnostic exited 1 with
    `invalid character '{' after array element` because the proxy duplicated response chunks. After the
    user authorized a third isolated instrumentation correction, the proxy requested identity encoding
    and forwarded each chunk exactly once. No project code changed for these retries.
  - **Final real smoke:** the command below exited 0 with `HTTP_STATUS=200`; raw headers/body are in
    `C:\Users\wakim\AppData\Local\Temp\opencode\p53-ask.headers` and `p53-ask.sse`.

    ```text
    curl.exe --silent --show-error --no-buffer --max-time 120 -D <headers> -o <body> -w '%{http_code}' -X POST http://127.0.0.1:8080/api/ask -H 'Content-Type: application/json' --data-binary '{"conversation_id":"7f3c2a9e-4d2f-4d0e-9f4a-2f0f6f3f8e21","question":"Qual o prazo para desistir de uma compra feita pela internet?","history":[]}'
    ```

    Observed sequence: `meta → sources → token×23 → done` (26 events). The six-source array had exactly
    `n,law,article,path,url,score,content`, and CDC Art. 49 was present. Final event:
    `{"usage":{"prompt_tokens":2361,"completion_tokens":1928,"cost":0},"latency_ms":20650,"not_found":false}`.
    The raw stream contained no `reasoning` field. The summary is in `p53-smoke-summary.txt`.
  - **Active prompt observation:** sanitized proxy request 2 recorded `model=hy4-flash-free`,
    `stream=true`, `stream_options_present=true`, `message_count=2`, `message_roles=system,user`,
    `history_message_count=0`, `context_block_count=6`, `system_prompt_exact=true`,
    `context_wrapper_valid=true`, `question_suffix_exact=true`, `x-opencode-session` equal to the
    supplied UUID and `User-Agent=lei-rag/0.1.0`. The provider returned HTTP 200; stream metadata counted
    23 content deltas, zero reasoning deltas, one usage chunk and the done marker.
  - **Isolation:** no automated test, `go test`, fixture, golden, fake, `httptest`, schema, migration,
    sqlc query, retrieval tuning, chunking/embed-text change, model/dimension change, CORS change,
    structured logging, citation post-check, law filter, P5.4 implementation or later-phase feature was
    added. Temporary evidence remained outside the repository.
  - **Result:** PLAN task 5.3 is complete with current evidence. The checklist is **25 complete, 16 open
    (41 total)**; the next task is **5.4 Chat streaming client**. The Phase 5 exit criterion remains open.

- **2026-11-30 — PLAN task 5.2 verification complete (`POST /api/search`):**
  - **Baseline and scope:** `git status --short --branch` showed only the expected P5.1 modifications to
    `docs/BACKLOG.md` and `docs/PLAN.md` on `phase-5/p51-single-turn-api`; `git log -1 --oneline`
    printed `2269431 feat(rag): add hybrid FTS retrieval with RRF`; `git diff --stat` showed only those
    two files (88 insertions, 9 deletions). No unexpected worktree change was found. P5.1 evidence was
    preserved, no phase-exit criterion was marked, and no later task was started.
  - **Implementation delegation:** a `general` subagent using `opencode-go/hy4-flash-free` audited
    `internal/httpapi/search.go`, `server.go`, `cmd/api/main.go`, the shared `sourceEvent`/JSON helpers,
    and `internal/rag/retrieve.go`. The existing route, `Searcher` wiring, validation, single-object
    decoding, seven-field mapping and non-nil empty slice already satisfied P5.2. **No code file was
    changed.** `laws` remains accepted and ignored; search calls only embedding plus PostgreSQL vector
    and FTS retrieval.
  - **Independent review:** a second `general` subagent using `opencode-go/hy4-flash-free` returned
    **PASS, no blocking findings**. It confirmed every contract point by source inspection, including
    numeric non-nullable scores, `[]` for empty results, HTTP 400/500 JSON paths and the absence of
    ask/chat/condensing dispatch. It also confirmed the inherited P4.2 URL limitation described below.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

  - **Infrastructure:** `podman compose -f ../compose.yaml up -d --wait` exited 0 and reported
    `rag-postgres-1` healthy. `podman ps --filter name=rag-postgres-1` printed
    `rag-postgres-1 Up ... (healthy)`. Read-only psql reported PostgreSQL
    `19.0 (Debian 19.0-1.pgdg13+1)`, pgvector `0.8.7`, eight laws and 4,304 chunks; the command exited
    0. No migration, ingest or database write ran.
  - **Smoke setup:** a temporary API binary ran from `backend/` on `127.0.0.1:8080`; a second process
    on `127.0.0.1:8081` used only a process-level `MIN_SCORE=0.99` override. Both health checks returned
    HTTP 200 with `{"status":"ok"}` and curl exit code 0. The canonical question was
    `Qual o prazo para desistir de uma compra feita pela internet?`. `.env` was not edited, and no API
    key value was read directly, printed or logged.
  - **Smoke results:** every curl invocation exited 0; the HTTP error statuses below are the expected
    endpoint responses, not curl failures.

    | Check | HTTP | curl exit | Body / observed result |
    |---|---:|---:|---|
    | Valid online-purchase question, `laws: []` | 200 | 0 | Six results; every object had exactly `n,law,article,path,url,score,content`; CDC Art. 49 was present. Raw body: `C:\Users\wakim\AppData\Local\Temp\opencode\p52-search-valid.json`. |
    | Same question with process-only `MIN_SCORE=0.99` | 200 | 0 | `{"results":[]}` |
    | Whitespace-only question | 400 | 0 | `{"error":"O campo question não pode ser vazio."}` |
    | Question with 1,001 characters | 400 | 0 | `{"error":"O campo question deve ter no máximo 1000 caracteres."}` |
    | Malformed JSON (`{"question":`) | 400 | 0 | `{"error":"Não foi possível interpretar o JSON da requisição."}` |
    | Two JSON objects in one body | 400 | 0 | `{"error":"O corpo da requisição deve conter apenas um objeto JSON."}` |
    | Controlled retrieval failure with PostgreSQL stopped after API startup | 500 | 0 | `{"error":"Não foi possível buscar trechos das leis."}` |

    The valid response's article order was CC Art. 445, CC Art. 428, CDC Art. 18, CDC Art. 49,
    CDC Art. 26 and Lei do Inquilinato Art. 51. The last result was FTS-only and retained the legacy
    numeric `score: 0`; no `match` field was emitted. The recovered CDC Art. 49 object was:

    ```json
    {"n":4,"law":"CDC","article":"Art. 49","path":"Título I — Dos Direitos do Consumidor > Capítulo VI — Da Proteção Contratual > Seção I — Disposições Gerais","url":"https://www.planalto.gov.br/ccivil_03/leis/l8078compilado.htm","score":0.8367902983191554,"content":"O consumidor pode desistir do contrato, no prazo de 7 dias a contar de sua assinatura ou do ato de recebimento do produto ou serviço, sempre que a contratação de fornecimento de produtos e serviços ocorrer fora do estabelecimento comercial, especialmente por telefone ou a domicílio.\nParágrafo único. Se o consumidor exercitar o direito de arrependimento previsto neste artigo, os valores eventualmente pagos, a qualquer título, durante o prazo de reflexão, serão devolvidos, de imediato, monetariamente atualizados."}
    ```

  - **Controlled failure and recovery:** `podman compose -f ../compose.yaml stop postgres` exited 0;
    the next valid search returned the HTTP 500 JSON shown above. `podman compose up -d --wait` then
    exited 0 and reported the container healthy again. This exercised the real retriever error path
    without a fake searcher or schema change.
  - **Provider metadata and no-chat confirmation:** a temporary local forwarding proxy logged only
    method, path, `x-opencode-session`, `User-Agent`, status and completion/cancellation metadata. It
    did not log Authorization, request bodies, response bodies or secrets. The final observed
    `/api/search` request produced one `POST /inference/go/openai/v1/embeddings` with status 200 and
    **zero `/chat/completions` requests**. The same log contains one unauthenticated `GET /models`
    diagnostic used to verify the proxy itself. Evidence is in
    `C:\Users\wakim\AppData\Local\Temp\opencode\p52-proxy-final.log`. Source inspection independently
    confirms that `searchHandler` calls only `Searcher.Search`; the chat streamer is wired only into
    the ask handler. An initial proxy process lacked usable redirected stdio and wrote only its
    listening line; it was rebuilt from the existing metadata-only source and restarted with explicit
    stdout/stderr redirection before the final observation.
  - **Inherited P4.2 limitation:** `internal/rag/retrieve.go` maps `Result.URL` from `row.LawUrl`, and
    the sqlc search queries select `l.url AS law_url` rather than `c.source_url`. Therefore
    `results[].url` points to the law page root instead of the article anchor/text fragment. This was
    reported before validation and left untouched because fixing it requires P4.2/query changes
    outside P5.2.
  - **Isolation and shutdown:** no automated test, `go test`, fixture, fake, `httptest`, schema,
    migration, sqlc query, retrieval tuning, chunking/embed-text change, model/dimension change, CORS
    change, structured logging, citation post-check, law filter or later-phase feature was added.
    Temporary API/proxy processes were terminated (`REMAINING_PROCESSES=0`), and
    `podman compose down` exited 0. No `rag-postgres-1` container remained; `podman volume exists
    rag_pgdata` exited 0 and the preserved volume was not removed. No commit or push was made.
  - **Result:** current PLAN task 5.2 is complete with real evidence. The checklist is **24 complete,
    17 open (41 total)**; the next unchecked task is **5.3 Prompt builder**. The Phase 5 exit criterion
    remains open.

- **2026-11-30 — PLAN task 5.1 verification complete (server skeleton + requested first-turn API scope):**
  - **Baseline and scope:** the repository was clean on `main` at `2269431`; the requested
    `phase-2/fetch-parse` / `2fa0ace` base did not match the checkout. After user approval, work used
    `2269431` on new branch `phase-5/p51-single-turn-api`. The current PLAN numbers server skeleton as
    5.1 and prompt/chat/single-turn ask as 5.3–5.5; per instruction, only the 5.1 checkbox and this
    backlog entry were updated. No phase-exit criterion was marked.
  - **Implementation delegation:** a `general` subagent using `opencode-go/hy4-flash-free` audited
    `internal/rag/prompt.go`, `internal/llm/{llm,chat,chat_client}.go`,
    `internal/httpapi/{ask,server}.go` and `cmd/api/main.go`. The existing implementation already met
    the requested contract, so no code file was changed. The active `BuildMessages` path uses the
    exact PLAN §7 system text and context format; the handler passes nil history; `Stream` forwards
    only `delta.content`; validation, SSE, not-found and context cancellation paths were present.
  - **Independent review:** a second `general` subagent using `opencode-go/hy4-flash-free` returned
    **PASS, no blocking findings**. It confirmed the nine requested contract points by source
    inspection. Two non-blocking notes were recorded: an unused legacy `BuildPrompt` constant has
    different wording, and cost-only usage without token fields would be discarded. Neither affects
    the active path or the real provider response.
  - **Static verification:** commands ran from `backend/` with portable Go 1.27.4 at
    `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `git diff --check` | no output | 0 |

  - **Infrastructure:** `podman compose -f ../compose.yaml up -d --wait` exited 0 and reported
    `rag-postgres-1` healthy. Read-only psql reported PostgreSQL
    `19.0 (Debian 19.0-1.pgdg13+1)`, pgvector `0.8.7`, eight laws and 4,304 chunks. CDC Art. 49 was
    present with its seven-day arrependimento text. No migration, ingest or database write ran.
  - **Provider metadata:** a temporary forwarding proxy outside the repository logged only method,
    path, `x-opencode-session`, `User-Agent`, status and stream completion/abort. It never logged
    Authorization, request bodies, response bodies or secrets. Chat requests showed the supplied
    conversation UUID and `User-Agent: lei-rag/0.1.0`.
  - **Main SSE smoke:** `curl -N` with
    `Qual o prazo para desistir de uma compra feita pela internet?` exited 0. Raw output is in
    `C:\Users\wakim\AppData\Local\Temp\opencode\p51-ask-online-canonical.sse`. Parsed summary:
    `events=meta,sources,token×20,done`, six sources with exactly
    `n,law,article,path,url,score,content`, CDC Art. 49 present, and
    `done={"usage":{"prompt_tokens":2361,"completion_tokens":2469,"cost":0},"latency_ms":22137,"not_found":false}`.
    The raw stream contained no `reasoning` field. A first phrasing
    (`Posso devolver um produto comprado pela internet?`) streamed correctly but hybrid retrieval did
    not include CDC Art. 49 and the model returned the fixed not-found sentence; no retrieval tuning
    was made.
  - **Not-found guard:** a second API process used only a process-level `MIN_SCORE=0.99` override
    on port 8081; `.env` was not edited. `curl -N` with `Qual é a capital da França?` exited 0 and
    emitted `meta`, `sources: []`, the exact not-found token, then
    `done={"usage":{"prompt_tokens":0,"completion_tokens":0},"latency_ms":380,"not_found":true}`.
    Proxy logs for that request contained only `POST /embeddings`; no `/chat/completions` request
    occurred.
  - **Cancellation:** `curl -N --max-time 10` against the main API exited 28 after 8,781 bytes and
    closed after `meta`/`sources`. The proxy recorded the corresponding `/chat/completions` stream
    as `downstream_aborted` with `ConnectionAbortedError`, confirming the upstream request was
    cancelled by the disconnected client context. No `done` or `error` event was written afterward.
  - **Validation and routes:** empty question, 1,001-character question, invalid UUID, non-empty
    history and malformed JSON all returned JSON HTTP 400. Non-empty history was rejected with
    `Perguntas de acompanhamento ainda não estão disponíveis. Envie apenas a primeira pergunta.`
    `/health` returned `{"status":"ok"}`; `/api/laws` returned all eight laws. Allowed CORS preflight
    returned HTTP 204 with `Access-Control-Allow-Origin: http://localhost:3000`; disallowed origin
    returned HTTP 403 with no allow-origin header.
  - **Inherited P4.2 limitation:** `internal/rag/retrieve.go` maps `Result.URL` from `row.LawUrl`, and
    the sqlc search queries select `l.url AS law_url` rather than `c.source_url`. Therefore
    `sources[].url` points to the law page root instead of the article anchor/text fragment. This was
    reported before any change and left untouched because fixing it requires P4.2/query changes
    outside P5.1.
  - **Isolation and shutdown:** no automated test, `go test`, fixture, fake, `httptest`, schema,
    migration, sqlc query, retrieval tuning, CORS change, structured logging, citation post-check, law
    filter, memory/condensing, frontend or later-phase feature was added. `.env` and
    `OPENCODE_API_KEY` values were not edited, printed or logged. No commit or push was made. The
    temporary API/proxy processes were terminated, `podman compose down` exited 0, no
    `rag-postgres-1` container remained, and `rag_pgdata` was preserved.
  - **Result:** current PLAN task 5.1 is complete with real evidence. The checklist is **23 complete,
    18 open (41 total)**; the next unchecked task is **5.2 `POST /api/search`**. The Phase 5 exit
    criterion remains open.

- **2026-11-29 — PLAN task 4.5 verification complete (Hybrid FTS + RRF):**
  - **Baseline:** clean `main` and `origin/main` both pointed at
    `50486be8824c78afe6b7f44aa73c46f3704efbc3`; only `main` existed locally and remotely. Work stayed
    directly on `main` as requested, with no branch or merge. The checklist started at 21 complete,
    20 open (41 total), with 4.5 as the first unchecked task.
  - **Audit and scope:** `SearchChunksFTS`, its OR-query SQL, the generated sqlc code, pgvector pool
    registration, Makefile eval target and 28-question dataset already matched the task. Config loaded
    `RETRIEVE_CANDIDATES` and `RRF_K` but did not validate them; the retriever used neither, rejected
    FTS, and `--no-fts` was an ignored compatibility flag. The change is limited to six Go files:
    `internal/rag/rrf.go`, `internal/rag/retrieve.go`, `internal/config/config.go`, `cmd/api/main.go`,
    `cmd/search/main.go` and `cmd/eval/main.go`, plus PLAN/BACKLOG/EVAL_LOG documentation. No SQL,
    generated code, schema, migration, dependency, Makefile, HTTP handler or dataset change was made.
  - **RRF implementation:** pure `MergeRRF(vector, fts []Result, k int, topK int) []Result` keys chunks
    by persisted id, applies `1/(k+rank)` once per ranking, marks `vector`/`fts`/`both`, stably orders by
    fused score and caps at `topK`. Fused scores are merge-internal; `Result.Score` remains the vector
    cosine. FTS-only chunks have `Score=0` plus `Match=fts`, avoiding nullable internal scores.
    `Match` has `json:"-"`; the existing seven-field HTTP `sources`/debug response is unchanged.
  - **Hand-computed merge inspection:** with `k=60`, vector ranks `[ID1, ID2, ID3]` and FTS ranks
    `[ID3, ID4, ID2]`, the fused values and retained vector scores are:

    | Id | Calculation | Fused value | Match | Vector score | Order |
    |---:|---|---:|---|---:|---:|
    | 3 | `1/63 + 1/61` | 0.0322664585 | both | 0.70 | 1 |
    | 2 | `1/62 + 1/63` | 0.0320020481 | both | 0.80 | 2 |
    | 1 | `1/61` | 0.0163934426 | vector | 0.91 | 3 |
    | 4 | `1/62` | 0.0161290323 | fts | 0 / unavailable | 4 |

    IDs 2 and 3 occur in both inputs but appear once, so article/chunk deduplication and match metadata
    are visible without replacing their vector scores. `topK=3` would remove ID4 after ordering.
  - **Config, parallelism and threshold audit:** `NewRetriever` now receives and validates
    `cfg.RetrieveCandidates` and `cfg.RRFK`; config validation requires positive values and caps
    candidates at `math.MaxInt32` before the sqlc `int32` conversion. An independent read-only review
    found that overflow edge case; it was fixed in both config and constructor validation without
    changing the evaluated `20`-candidate path. A follow-up review confirmed no remaining findings.
    `searchVector` and `searchFTS` each pass
    `Limit: int32(r.retrieveCandidates)` to their existing sqlc
    queries. Hybrid retrieval starts both branches in parallel and waits for both before reporting an
    error. `MergeRRF(..., r.rrfK, r.topK)` enforces the configured final cap. No retrieval number is
    hard-coded in the retriever or merge.
  - **MIN_SCORE and defaults:** only vector rows are compared with `MinScore`, before RRF. If none
    passes, retrieval is empty because article lookup is still off; this preserves the PLAN §3/§7
    not-found guard without comparing rank scores with a cosine threshold. `Search` defaults to
    `Options{Instruction:true, FTS:true}`; eval does the same unless `--no-fts` is supplied. The no-FTS
    path never starts `SearchChunksFTS`. `Options.Instruction` retains the exact 4.4 behavior.
    `Options.ArticleLookup=true` remains an explicit unimplemented-stage error; eval still reports
    `article_lookup=off`.
  - **Instruction configuration and approval:** a Makefile-only state check loaded `.env` internally
    and printed `origin=file`, `nonempty=no`, exit 0; no value was opened or printed. Per the task gate,
    work paused before provider use. The user approved supplying the public PLAN instruction only in
    the process environment for both rounds: `Dada uma pergunta sobre legislação brasileira, encontre
    os artigos de lei que a respondem`. The `.env` file was not inspected or changed.
  - **Execution environment:** backend commands ran from `C:\Users\wakim\Projects\rag\backend` via
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc` with:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    ```

    `go version` printed `go version go1.27.4 windows/amd64`; GNU Make printed `4.4.1`; both exited 0.
    Logs were captured under `C:\Users\wakim\AppData\Local\Temp\opencode\task45-20261129-50486be8`.
  - **Infrastructure:** before startup, `podman ps --filter name=rag-postgres-1 --format
    '{{.Names}} {{.Status}}'` printed nothing and exited 0; `podman volume exists rag_pgdata` also
    printed nothing and exited 0. From `backend/`, `podman compose -f ../compose.yaml up -d --wait
    postgres` exited 0 and reported `rag-postgres-1` healthy. No migration or ingest ran. The exact
    read-only inspection was:

    ```bash
    podman compose -f ../compose.yaml exec -T postgres psql -U rag -d rag -c "SELECT current_setting('server_version') AS server_version, (SELECT extversion FROM pg_extension WHERE extname = 'vector') AS vector_version, (SELECT count(*) FROM laws) AS laws, (SELECT count(*) FROM chunks) AS chunks;"
    ```

    It exited 0 and returned `19.0 (Debian 19.0-1.pgdg13+1) | 0.8.7 | 8 | 4304`. The same count query
    after both evals again returned `8 | 4304`, exit 0.
  - **Hybrid eval:** the exact command, with the approved process-level instruction, was:

    ```bash
    export EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem"
    make eval
    ```

    It exited 0, echoed `go run ./cmd/eval`, and printed `EMBED_MODEL=qwen3-embedding-8b`,
    `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0,3500`, `RETRIEVE_CANDIDATES=20`, `RRF_K=60` plus
    `Etapas: instruction=on, fts=on, article_lookup=off`. Output is in `eval-hybrid.log`. Observed:

    ```text
    Hit@1: 0,6667 (16/24)
    Hit@3: 0,8333 (20/24)
    Hit@6: 1,0000 (24/24)
    MRR: 0,7583
    Meta Hit@6 ≥ 0,8: atingida
    Erros em perguntas respondíveis (0): Nenhum.
    Abstiveram: 0; Falsos positivos: 4.
    ```

    Article ranks were 16 at rank 1, four at rank 3, two at rank 4, one at rank 5 and one at rank 6.
    MRR recomputes as `(16 + 4/3 + 2/4 + 1/5 + 1/6) / 24 = 0.7583333`.
  - **No-FTS eval:** with the same instruction environment, the exact command was:

    ```bash
    export EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem"
    make eval ARGS="--no-fts"
    ```

    It exited 0, echoed `go run ./cmd/eval --no-fts`, and printed the same numeric config plus
    `Etapas: instruction=on, fts=off, article_lookup=off`. Output is in `eval-no-fts.log`. Observed:

    ```text
    Hit@1: 0,9167 (22/24)
    Hit@3: 0,9583 (23/24)
    Hit@6: 1,0000 (24/24)
    MRR: 0,9479
    Meta Hit@6 ≥ 0,8: atingida
    Erros em perguntas respondíveis (0): Nenhum.
    Abstiveram: 0; Falsos positivos: 4.
    ```

    Article ranks were 22 at rank 1, one at rank 2 and one at rank 4, so MRR is
    `(22 + 1/2 + 1/4) / 24 = 0.9479167`. Every no-FTS result was marked `vector`.
  - **Controlled comparison:**

    | Measure | Hybrid | No FTS | Hybrid minus no FTS |
    |---|---:|---:|---:|
    | Hit@1 | 0.6667 | 0.9167 | -0.2500 |
    | Hit@3 | 0.8333 | 0.9583 | -0.1250 |
    | Hit@6 | 1.0000 | 1.0000 | 0.0000 |
    | MRR | 0.7583 | 0.9479 | -0.1896 |
    | Answerable misses | 0 | 0 | 0 |
    | No-answer false positives | 4 | 4 | 0 |

    Hybrid met the Hit@6 target but regressed early-rank quality and did not improve no-answer
    behavior. No threshold, candidate count, RRF constant, question or expected article was tuned.
    The current no-FTS MRR (0.9479) is slightly below the historical 4.4 on-run (0.9514) because this
    run's CC Art. 389 vector score was 0.7234 at rank 4 rather than 0.7288 at rank 3; comparisons above
    use the two same-task rounds.
  - **CC Art. 389 and deduplication inspection:** there was no current miss. Hybrid returned
    `cc/Art. 389` at article rank 5, `match vector`, vector score 0.7288; no-FTS returned it at rank 4,
    `match vector`, score 0.7234. The no-answer output below contains no repeated law/article after
    deduplication, and raw `both` results retain their vector scores while `fts` results explicitly
    report no vector score. CF Art. 5 part 1 and ECA Art. 52 part 1 each consume one article rank.
  - **No-answer inspection — hybrid complete article order:**
    - Driver's-license documents: CLT Art. 326 (`both`, 0.5634), CLT Art. 329 (`vector`, 0.6007),
      CLT Art. 535 (`fts`, unavailable), CC Art. 1525 (`vector`, 0.5982), ECA Art. 52 part 1
      (`fts`, unavailable), CC Art. 1531 (`vector`, 0.5949).
    - Drunk-driving penalty: CP Art. 92 (`both`, 0.5587), ECA Art. 263 (`both`, 0.5329), CP Art. 28
      (`vector`, 0.6696), CP Art. 155 (`fts`, unavailable), CP Art. 57 (`vector`, 0.6378), CP Art. 121
      (`fts`, unavailable).
    - Work-visa request: CLT Art. 359 (`vector`, 0.6334), CF Art. 7 (`fts`, unavailable), CLT Art. 353
      (`vector`, 0.6152), CLT Art. 611-B (`fts`, unavailable), CLT Art. 366 (`vector`, 0.6149), CLT
      Art. 896-C (`fts`, unavailable).
    - 2026 football-season regulation: CF Art. 217 (`vector`, 0.4983), CP Art. 155 (`fts`, unavailable),
      CC Art. 2046 (`vector`, 0.4927), CP Art. 121 (`fts`, unavailable), ECA Art. 260-L (`vector`,
      0.4897), CF Art. 5 part 1 (`fts`, unavailable).
  - **No-answer inspection — no-FTS complete article order (all `vector`):**
    - Driver's-license documents: CLT Art. 329 (0.6007), CC Art. 1525 (0.5982), CC Art. 1531 (0.5949),
      CLT Art. 326 (0.5634), CLT Art. 14 (0.5550), CLT Art. 15 (0.5539).
    - Drunk-driving penalty: CP Art. 28 (0.6692), CP Art. 57 (0.6419), CP Art. 47 (0.6040), ECA Art. 243
      (0.5755), CDC Art. 65 (0.5723), CP Art. 92 (0.5587).
    - Work-visa request: CLT Art. 359 (0.6334), CLT Art. 353 (0.6152), CLT Art. 366 (0.6149), CP Art. 206
      (0.5833), CP Art. 205 (0.5790), CLT Art. 365 (0.5732).
    - 2026 football-season regulation: CF Art. 217 (0.4983), CC Art. 2046 (0.4927), ECA Art. 260-L
      (0.4897), CF Art. 165 part 2 (0.4821), CF Art. 65-ADCT (0.4778), CF Art. 138-ADCT (0.4773).
  - **Static verification:** final backend commands used the explicit Git Bash/offline environment
    above:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

  - **Isolation:** the exact integrity command from the repository root was:

    ```bash
    git diff --exit-code -- backend/eval/questions.yaml backend/internal/llm backend/internal/store backend/migrations backend/internal/rag/chunk.go backend/internal/rag/ingest.go backend/internal/httpapi backend/Makefile .env.example
    ```

    It printed nothing and exited 0. No automated test, `go test`, `make test`,
    `make test-integration`, Vitest/Jest/Playwright suite, `*_test.go`, testdata, golden, fixture, fake,
    assertion harness or replacement test was created or run. No Planalto request, `--refetch`, real
    ingest, migration, database write, chat call, model/dimension/base-URL change, schema/API/query
    change, chunking/embed-text/hash change, dependency change or Makefile change occurred. No `.env`
    or `OPENCODE_API_KEY` value was opened directly, printed, committed or logged. Provider activity
    consisted only of the two required evals: 28 logical question inputs each, 56 total, with no query
    smoke or extra chat call.
  - **Shutdown:** `podman compose -f ../compose.yaml down` from `backend/` exited 0 and stopped/removed
    `rag-postgres-1` while retaining the named volume. A repeat
    `podman ps --filter name=rag-postgres-1 --format '{{.Names}} {{.Status}}'` printed no running
    container and exited 0; `podman volume exists rag_pgdata` printed no output and exited 0. The
    preserved volume was not removed or reset.
  - **Result:** PLAN §13 task 4.5 is complete with current evidence. The checklist is **22 complete,
    19 open (41 total)**; the next unchecked task is **4.6 Article lookup**. Hybrid remains the
    requested default despite the measured early-rank regression; task 4.7/7.1 can assess tuning later.
    Article lookup and all later features were not implemented, and historical backlog/eval entries
    remain unchanged.

- **2026-11-29 — PLAN task 4.4 verification complete (Query instruction):**
  - **Baseline:** clean `main` and `origin/main` both pointed at
    `98452e868b00c5334a7a7112145bf346a797b4b1`; only `main` existed locally and remotely. Work stayed
    directly on `main` as requested, with no branch or merge. The checklist started at 20 complete,
    21 open (41 total), with 4.4 as the first unchecked task.
  - **Audit and scope:** the config loader already read `EMBED_QUERY_INSTRUCTION` with the PLAN default
    and preserved an explicitly empty value; the embedder, `SearchChunks`, pgvector pool registration,
    ingestion `planChunks`, Makefile and eval dataset already matched the task. The gaps were in
    `internal/rag/retrieve.go`, its three constructor call sites and `cmd/eval`: instruction was
    rejected, no config text reached the retriever, `Search` used `Options{}`, and the runner always
    reported `instruction=off`. Only those four Go files plus PLAN/BACKLOG/EVAL_LOG documentation changed.
  - **Exact embedding input:** `Retrieve` now starts with the trimmed question and constructs the sole
    provider input as:

    ```go
    embeddingInput := question
    if opts.Instruction && strings.TrimSpace(r.queryInstruction) != "" {
        embeddingInput = fmt.Sprintf("Instruct: %s\nQuery: %s", r.queryInstruction, question)
    }
    vectors, _, err := r.embedder.Embed(ctx, []string{embeddingInput})
    ```

    Source inspection confirms the exact `Instruct: {EMBED_QUERY_INSTRUCTION}\nQuery: {question}`
    format, one newline and no extra prefix. The default instruction text remains only in
    `internal/config`; it is not embedded in the retriever. A whitespace-only configured value is
    treated as empty, while a non-empty value is preserved verbatim in the formatted input.
  - **Defaults and consumers:** `NewRetriever` now receives `cfg.EmbedQueryInstruction` in `cmd/api`,
    `cmd/search` and `cmd/eval`. `Search` calls `Retrieve` with `Options{Instruction:true}`, so the
    existing HTTP API and search CLI get the configured instruction by default without changing the
    `Searcher` interface or HTTP request/response contracts. Eval uses the same option by default and
    sets it to false only for `--no-instruction`. `Options.FTS` and `Options.ArticleLookup` still cause
    an explicit unimplemented-stage error; the CLI flags remain accepted compatibility flags and both
    stages print `off`.
  - **Documents and corpus:** ingestion still appends `chunk.EmbedText` directly in `planChunks` and
    sends those inputs to the embedder; no document prefix, chunk, `embed_text`, hash, stored embedding
    or re-ingestion was changed. `backend/eval/questions.yaml` remained byte-for-byte unchanged at
    28 questions (24 answerable, four `expect: []`). The exact integrity check from the repository root
    was:

    ```bash
    git diff --exit-code -- backend/eval/questions.yaml backend/internal/llm backend/internal/store backend/migrations backend/internal/rag/chunk.go backend/internal/rag/ingest.go backend/Makefile .env.example
    ```

    It printed nothing and exited 0.
  - **Execution environment:** backend commands ran from
    `C:\Users\wakim\Projects\rag\backend` through
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc` with:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    ```

    `go version` printed `go version go1.27.4 windows/amd64`; GNU Make printed `4.4.1`. Evidence logs
    were written under `C:\Users\wakim\AppData\Local\Temp\opencode\task44-20261129-98452e8`.
  - **Infrastructure:** before startup, `podman ps --filter name=rag-postgres-1 --format
    '{{.Names}} {{.Status}}'` printed nothing and exited 0; `podman volume exists rag_pgdata` exited 0.
    From `backend/`, `podman compose -f ../compose.yaml up -d --wait postgres` exited 0 and reported
    `rag-postgres-1` healthy. No migration or ingest ran. Read-only psql reported PostgreSQL
    `19.0 (Debian 19.0-1.pgdg13+1)`, pgvector `0.8.7`, eight laws and 4,304 chunks. The exact read-only
    command from `backend/` was:

    ```bash
    podman compose -f ../compose.yaml exec -T postgres psql -U rag -d rag -c "SELECT current_setting('server_version') AS server_version, (SELECT extversion FROM pg_extension WHERE extname = 'vector') AS vector_version, (SELECT count(*) FROM laws) AS laws, (SELECT count(*) FROM chunks) AS chunks;"
    ```

    It exited 0 and printed one row: `19.0 (Debian 19.0-1.pgdg13+1) | 0.8.7 | 8 | 4304`. After the
    controlled evals, the exact count command was:

    ```bash
    podman compose -f ../compose.yaml exec -T postgres psql -U rag -d rag -c "SELECT (SELECT count(*) FROM laws) AS laws, (SELECT count(*) FROM chunks) AS chunks;"
    ```

    It also exited 0 and printed `8 | 4304`.
  - **Empty-configuration surprise and approval:** the first required `make eval` exited 0 but printed
    `instruction=off`, showing that the effective configured instruction was empty. Its metrics were
    Hit@1 0.9167, Hit@3 0.9583, Hit@6 0.9583 and MRR 0.9375, with one CC Art. 389 miss and four
    no-answer false positives. Two provider 429 responses were retried by the existing embedder before
    the eval completed. This dynamically confirmed that empty config disables the prefix even when
    the default runner requests `Options.Instruction=true`. The `.env` file was not inspected or
    changed. PostgreSQL was stopped while the mismatch was reviewed; the user explicitly authorized
    one additional eval so the required on/off pair could be run with the public PLAN instruction
    supplied only through the process environment.
  - **Controlled eval with instruction:** after restarting the same preserved PostgreSQL volume, the
    exact command was:

    ```bash
    export EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem"
    make eval
    ```

    It exited 0, echoed `go run ./cmd/eval`, and printed
    `EMBED_MODEL=qwen3-embedding-8b, EMBED_DIMS=1024, TOP_K=6, MIN_SCORE=0,3500` plus
    `Etapas: instruction=on, fts=off, article_lookup=off`. Output was captured in
    `.../task44-20261129-98452e8/eval-instruction-on-configured.log`. Observed metrics:

    ```text
    Hit@1: 0,9167 (22/24)
    Hit@3: 1,0000 (24/24)
    Hit@6: 1,0000 (24/24)
    MRR: 0,9514
    Meta Hit@6 ≥ 0,8: atingida
    Erros em perguntas respondíveis (0): Nenhum.
    ```

    The article-rank distribution was 22 at rank 1, LGPD Art. 5 at rank 2 and CC Art. 389 at rank 3,
    so MRR is `(22 + 1/2 + 1/3) / 24 = 0.9514`. CC Art. 389 matched at rank 3 with score 0.7288.
  - **Controlled eval without instruction:** the exact command, with the same non-empty process-level
    instruction config as the on run, was:

    ```bash
    export EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem"
    make eval ARGS="--no-instruction"
    ```

    It exited 0, echoed `go run ./cmd/eval --no-instruction`, and printed the same model/dimension/
    TOP_K/MIN_SCORE values plus `Etapas: instruction=off, fts=off, article_lookup=off`. Output was
    captured in `.../task44-20261129-98452e8/eval-instruction-off-flag.log`. Observed metrics:

    ```text
    Hit@1: 0,9167 (22/24)
    Hit@3: 0,9583 (23/24)
    Hit@6: 0,9583 (23/24)
    MRR: 0,9375
    Meta Hit@6 ≥ 0,8: atingida
    Erros em perguntas respondíveis (1)
    ```

    The article-rank distribution was 22 at rank 1, LGPD Art. 5 at rank 2 and one miss. The initial
    empty-config run was captured separately in `.../task44-20261129-98452e8/eval-empty-config.log`.
  - **Comparison:** instruction improved Hit@3 and Hit@6 by 0.0417, improved MRR by 0.0139, left Hit@1
    unchanged and removed the only answerable miss. Both controlled rounds still had zero abstentions
    and four no-answer false positives, so no `MIN_SCORE` or future-stage tuning was made.

    | Measure | Instruction on | Instruction off | Difference |
    |---|---:|---:|---:|
    | Hit@1 | 0.9167 | 0.9167 | 0.0000 |
    | Hit@3 | 1.0000 | 0.9583 | +0.0417 |
    | Hit@6 | 1.0000 | 0.9583 | +0.0417 |
    | MRR | 0.9514 | 0.9375 | +0.0139 |
    | Answerable misses | 0 | 1 | -1 |
    | No-answer false positives | 4 | 4 | 0 |

  - **Miss inspection:** with instruction off, “O que o art. 389 do Código Civil prevê para quem não
    cumpre a obrigação?” still missed `cc/Art. 389`; its six deduplicated results were CC Art. 391
    (0.7661), Art. 390 (0.7580), Art. 398 (0.7410), Art. 408 (0.7326), Art. 247 (0.7303) and Art. 396
    (0.7254). With instruction on there were no misses and the expected article was rank 3 (0.7288).
  - **No-answer inspection:** all four questions were printed with six deduplicated articles in both
    controlled rounds. The complete observed sequences were:
    - Driver's-license documents — on: CLT Art. 329 (0.6007), CC Art. 1525 (0.5982), CC Art. 1531
      (0.5949), CLT Art. 326 (0.5634), CLT Art. 14 (0.5550), CLT Art. 15 (0.5539); off: CC Art. 1525
      (0.4947), CLT Art. 329 (0.4825), CLT Art. 326 (0.4654), CC Art. 1531 (0.4484), CC Art. 1128
      (0.4464), CLT Art. 14 (0.4442).
    - Drunk-driving penalty — on: CP Art. 28 (0.6692), CP Art. 57 (0.6419), CP Art. 47 (0.6040), ECA
      Art. 243 (0.5755), CDC Art. 65 (0.5723), CP Art. 92 (0.5587); off: CP Art. 28 (0.6427), CP Art. 57
      (0.6390), CP Art. 47 (0.5738), ECA Art. 243 (0.5505), CP Art. 58 (0.5441), CDC Art. 65 (0.5420).
    - Work-visa request — on: CLT Art. 359 (0.6444), CLT Art. 366 (0.6244), CLT Art. 353 (0.6231), CP
      Art. 206 (0.5899), CP Art. 205 (0.5878), CLT Art. 365 (0.5812); off: CLT Art. 353 (0.5357), CLT
      Art. 366 (0.5262), CLT Art. 359 (0.5151), CP Art. 205 (0.5149), CP Art. 206 (0.5062), CLT Art. 354
      (0.4995).
    - 2026 football-season regulation — on: CF Art. 217 (0.4990), CC Art. 2046 (0.4929), ECA Art. 260-L
      (0.4894), CF Art. 65-ADCT (0.4747), CF Art. 165 part 2 (0.4737), CC Art. 816 (0.4709); off: CF
      Art. 165 part 2 (0.4581), CF Art. 125-ADCT (0.4517), ECA Art. 260-L (0.4365), CC Art. 2046
      (0.4340), CF Art. 118-ADCT (0.4338), CF Art. 65-ADCT (0.4337).
  - **Static verification:** final backend commands used the explicit Git Bash/offline environment
    above:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

  - **Isolation:** no automated test, `go test`, `make test`, `make test-integration`, Vitest/Jest/
    Playwright suite, `*_test.go`, testdata, golden, fixture, fake, assertion harness or replacement
    test was created or run. No Planalto request, `--refetch`, real ingest, migration, database write,
    chat call, model/dimension/base-URL change, schema/API/query change, chunking/embed-text/hash
    change, dependency change or Makefile change occurred. No `.env` or `OPENCODE_API_KEY` value was
    opened directly, printed, committed or logged; `make eval` and `config.Load` loaded `.env`
    internally as permitted. Provider activity consisted only of the initial empty-config eval and the
    user-authorized controlled on/off evals: 28 logical question inputs per run, 84 total, with no
    query-mode smoke or extra chat call.
  - **Shutdown:** `podman compose -f ../compose.yaml down` exited 0 and stopped/removed
    `rag-postgres-1` while retaining the named volume. A repeat container query printed no running
    `rag-postgres-1`, and `podman volume exists rag_pgdata` exited 0. The preserved volume was not
    removed or reset.
  - **Result:** PLAN §13 task 4.4 is complete with current evidence. Query instruction is enabled by
    default and improves the controlled eval without changing documents or no-answer behavior. The
    checklist is **21 complete, 20 open (41 total)**; the next unchecked task is **4.5 Hybrid (FTS +
    RRF)**. Task 4.5 and all later features were not implemented, and all historical backlog/eval
    entries remain unchanged.

- **2026-11-29 — PLAN task 4.2 verification complete (Retriever + `cmd/eval`):**
  - **Baseline:** clean `main` and `origin/main` both pointed at
    `e5c9202895ec5f1282dceb23c53cedd50f64ecd6`; only `main` existed locally and remotely. Work stayed
    directly on `main` as requested, with no branch or merge. The checklist started at 19 complete,
    22 open (41 total), with 4.2 as the first unchecked task.
  - **Audit divergences corrected:** the existing runner called `Retriever.Search`, had no `--query`
    mode or disabled-step flags, compared raw article labels, and calculated ranks over chunks rather
    than deduplicated articles. It also did not print per-question ranks for manual metric recalculation.
    The existing `SearchChunks` query, pgvector pool registration, config validation and Makefile eval
    target already matched the task and were left unchanged.
  - **Scope:** `internal/rag/retrieve.go` now defines
    `Options{Instruction, FTS, ArticleLookup bool}` and the exact
    `Retrieve(ctx, question string, opts Options) ([]Result, error)` method. All optional stages remain
    unimplemented: the CLI always passes `rag.Options{}`, and `Retrieve` rejects a non-zero options
    value instead of silently pretending to run a future stage. `Search` remains as a vector-only
    compatibility wrapper for the existing HTTP API and `cmd/search`, so the HTTP contract did not
    change. `cmd/eval` now loads the current q/expect set, supports `--query` plus
    `--no-instruction`, `--no-fts` and `--no-article-lookup`, prints effective non-secret retrieval
    config, deduplicates by canonical law/article using the best-ranked part, prints article ranks,
    Hit@1/3/6, MRR, misses and all no-answer results, and prints query chunks with match/vector score and
    a first-120-rune excerpt. Expected and retrieved article keys go through
    `lawref.NormalizeArticle`; the canonical dataset itself was not edited.
  - **Dataset:** `backend/eval/questions.yaml` remained byte-for-byte unchanged: 28 questions, 24
    answerable (three per law), four `expect: []`, five explicit article references and no history.
    No 4.3 implementation or later retrieval feature was added; 4.3 was already checked, and this
    run refreshes its evaluation evidence for the current set.
  - **Execution environment:** backend commands ran from
    `C:\Users\wakim\Projects\rag\backend` through
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc` with:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    ```

    `go version` printed `go version go1.27.4 windows/amd64`; GNU Make printed `4.4.1`; the combined
    version command exited 0. Evidence logs were written under
    `C:\Users\wakim\AppData\Local\Temp\opencode\task42-20261129-e5c9202`.
  - **Infrastructure:** before startup, `podman ps --filter name=rag-postgres-1 --format
    '{{.Names}} {{.Status}}'` printed nothing and `podman volume exists rag_pgdata` exited 0. From
    `backend/`, `podman compose -f ../compose.yaml up -d --wait postgres` exited 0 and reported
    `rag-postgres-1` healthy. No migration or ingest ran. From the repository root, read-only psql
    inspection reported PostgreSQL `19.0 (Debian 19.0-1.pgdg13+1)`, 4,304 chunks and eight laws. It
    also found 16 split articles; CF Art. 5 had parts `{1,2,3}`. The eval uses only `SELECT` retrieval
    queries and did not write the corpus.
  - **Real eval:** `make eval` exited 0 against the real embedding provider and preserved PostgreSQL.
    The command echoed `go run ./cmd/eval`; stdout/stderr were captured in
    `.../task42-20261129-e5c9202/eval.log`. Effective config printed:
    `EMBED_MODEL=qwen3-embedding-8b, EMBED_DIMS=1024, TOP_K=6, MIN_SCORE=0,3500` and
    `instruction=off, fts=off, article_lookup=off`. Observed metrics:

    ```text
    Hit@1: 0,9167 (22/24)
    Hit@3: 0,9583 (23/24)
    Hit@6: 0,9583 (23/24)
    MRR: 0,9375
    Meta Hit@6 ≥ 0,8: atingida
    ```

    The printed article-rank distribution was 22 at rank 1, one at rank 2 and one miss, which also
    gives `(22 + 1/2) / 24 = 0.9375`. Total deliberate provider usage for this task was 29 question
    embeddings: 28 for the required eval and one for the required query; no chat call or extra smoke
    was made.
  - **Manual metric recalculation:** the following six ranks were copied from the eval output:

    | Eval # | Expected | Printed rank | Reciprocal |
    |---:|---|---:|---:|
    | 1 | `cdc/Art. 49` | 1 | 1 |
    | 4 | `cf/Art. 5` | 1 | 1 |
    | 12 | `cc/Art. 389` | 0 | 0 |
    | 16 | `lgpd/Art. 5` | 2 | 1/2 |
    | 20 | `eca/Art. 60` | 1 | 1 |
    | 24 | `inquilinato/Art. 9` | 1 | 1 |

    Manual results for this subset: Hit@1 = 4/6 = **0.6667**, Hit@3 = 5/6 = **0.8333**, Hit@6 =
    5/6 = **0.8333**, MRR = `(1 + 1 + 0 + 1/2 + 1 + 1) / 6` = **0.7500**.
  - **Miss inspection:** the only answerable miss was eval #12, “O que o art. 389 do Código Civil
    prevê para quem não cumpre a obrigação?” (`cc/Art. 389`). Its retrieved article ranks were CC
    Art. 391 (0.7621), Art. 390 (0.7574), Art. 398 (0.7405), Art. 408 (0.7309), Art. 247 (0.7285),
    and Art. 396 (0.7239). The target was still met; no tuning or question change was made.
  - **No-answer inspection:** all four `expect: []` questions were printed with six retrieved
    articles. `MIN_SCORE` caught none: **0 abstentions, 4 false positives**. Top results were CC
    Art. 1525 (0.4958) for driver's-license documents, CP Art. 28 (0.6404) for drunk driving, CLT
    Art. 353 (0.5357) for a work visa, and CF Art. 165 part 2 (0.4565) for the 2026 football season.
    The complete per-question output is in `eval.log` and summarized in `EVAL_LOG.md`.
  - **Query, flags and deduplication:** the exact real-provider command was:

    ```bash
    go run ./cmd/eval --query "O que a Constituição Federal assegura no art. 5º sobre a igualdade de todos perante a lei?" --no-instruction --no-fts --no-article-lookup
    ```

    It exited 0, accepted all three flags, and again printed all optional stages `off`. Output was
    captured in `.../task42-20261129-e5c9202/query.log`. Each raw chunk showed rank, law,
    article/part, `Correspondência: vector`, score and a first-120-rune excerpt. Raw order: CF Art. 5
    part 1 (0.6939), CF Art. 5 part 2 (0.6428), CF Art. 3 (0.6320), CF Art. 5 part 3 (0.6288), CF
    Art. 196 (0.6194), CLT Art. 5 (0.5942). Deduplicated article order: CF Art. 5 (best part 1), CF
    Art. 3, CF Art. 196, CLT Art. 5. Therefore three parts of CF Art. 5 consume one article rank,
    not three; the eval reported `cf/Art. 5` at rank 1. `go run ./cmd/eval --help` also exited 0 and
    listed `-no-article-lookup`, `-no-fts`, `-no-instruction`, `-query` and `-questions`.
  - **Static verification:** final backend commands used the explicit Git Bash/offline environment
    above:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

  - **Independent review:** one low-severity documentation finding was fixed before delivery: the
    `EVAL_LOG.md` header now distinguishes the current article-deduplicated ranks from the preserved
    2026-11-28 chunk-rank baseline. No code or metric result changed.
  - **Isolation:** no automated test, `go test`, `make test`, `make test-integration`, Vitest/Jest/
    Playwright suite, `*_test.go`, testdata, golden, fixture, fake, assertion harness or replacement
    test was created or run. No Planalto request, `--refetch`, real ingest, migration, database write,
    chat call, model/dimension/base-URL change, schema/API/query change, chunking/embed-text/hash
    change, dependency change or Makefile change occurred. No `.env` or `OPENCODE_API_KEY` value was
    opened directly, printed, committed or logged; `make eval` and `config.Load` loaded `.env`
    internally as permitted.
  - **Shutdown:** `podman compose -f ../compose.yaml down` exited 0 and stopped/removed
    `rag-postgres-1` while retaining the named volume. A repeat container query printed no running
    `rag-postgres-1`, and `podman volume exists rag_pgdata` exited 0. The preserved volume was not
    removed or reset.
  - **Result:** PLAN §13 task 4.2 is complete with current evidence. The checklist is **20 complete,
    21 open (41 total)**; the next unchecked task is **4.4 Query instruction**. Tasks 4.3 and 4.5–4.7
    were not implemented, and all historical backlog/eval entries remain unchanged.

- **2026-11-29 — PLAN task 4.1 verification complete (Eval set):**
  - **Baseline:** clean `main` and `origin/main` both pointed at
    `31f657e083db3e74efb94603ba4ddcbe7a19aaa6`. Work stayed directly on `main` as
    requested; no branch or merge was created. The source checklist actually contained
    **18 complete and 23 open items (41 total)**, not the 18/22 split stated in the task
    brief; 4.1 was the first unchecked item. After this task the source count is
    **19 complete and 22 open (41 total)**.
  - **Scope:** only `backend/eval/questions.yaml`, this backlog entry, and the PLAN 4.1
    checkbox changed. The current `q`/`expect` contract was used. No `history`, memory,
    condensing, new flags, metrics, runner changes, or future phase work was introduced;
    the follow-up examples in PLAN §10 remain outside this task and require the later
    conversation-memory work. The user's review of this file remains a gate before 4.3.
  - **Historical divergences found and corrected:**
    - Eight `expect.article` values used ordinal markers and were not canonical:
      CDC `Art. 6º`, CF `Art. 5º`/`Art. 6º`, LGPD `Art. 5º`/`Art. 7º`, ECA
      `Art. 2º`, and Inquilinato `Art. 3º`/`Art. 9º`. ECA `Art. 15` was already
      canonical. The file comment also wrongly gave `Art. 6º` as a persisted-value
      example. All final `expect.article` values are canonical, and the comment now
      shows `Art. 6`.
    - The current eval runner compares persisted law/article keys exactly and does not
      normalize `expect.article`; an ordinal-bearing label such as `Art. 6º` would not
      match the parser's `Art. 6`. The runner was not changed.
    - A manual recount found **nine**, not ten, historical questions with an explicit
      article reference. Five references remain in the final set; CF Art. 6, LGPD
      Arts. 5/7, and ECA Art. 15 are now paraphrases.
    - The historical ECA question “Até que idade o ECA proíbe qualquer trabalho, salvo
      como aprendiz?” pointed in the wrong direction. Art. 60 prohibits work below 14
      except apprenticeship; the final question asks whether work below 14 is allowed
      outside apprenticeship.
    - The historical CF Art. 101 question asked only for a minimum age even though the
      text requires **more than 35 and less than 70** years. It now asks for the age range.
    - The CLT Art. 487 and CC Art. 397 questions were narrowed to the precise conditions
      answered by their expected articles. The Inquilinato Art. 3 question now includes
      the spousal-consent condition, and CP Art. 121 asks for the basic penalty.
    - The historical no-answer question about recognizing foreign higher-education
      diplomas was invalid: CLT Art. 325(b)/(§4) and Art. 326 (§1(d)/§2(a)) expressly
      address revalidation of foreign chemistry degrees. It was replaced by “Como
      solicitar um visto de trabalho para o Brasil?”, which has no answer in the corpus.
  - **Cache-only corpus evidence:** all commands ran from `C:\Users\wakim\Projects\rag\backend`
    through `C:\Program Files\Git\bin\bash.exe --noprofile --norc` with:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    export HTTP_PROXY=http://127.0.0.1:9 HTTPS_PROXY=http://127.0.0.1:9 ALL_PROXY=http://127.0.0.1:9
    export http_proxy=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 all_proxy=http://127.0.0.1:9
    export NO_PROXY= no_proxy=
    unset DATABASE_URL OPENCODE_API_KEY OPENCODE_BASE_URL EMBED_MODEL EMBED_DIMS EMBED_QUERY_INSTRUCTION CHAT_MODEL CONDENSE_MODEL HISTORY_TURNS TOP_K MIN_SCORE RETRIEVE_CANDIDATES RRF_K API_ADDR CORS_ALLOWED_ORIGINS LAWS_FILE LOG_LEVEL
    ```

    `go version` printed `go version go1.27.4 windows/amd64`; GNU Make printed `4.4.1`.
    `sha256sum data/raw/*.htm > /c/Users/wakim/AppData/Local/Temp/opencode/eval-set-20261129-31f657e/cache-before.sha256`
    exited 0. The exact dry run was `go run ./cmd/ingest --dry-run`, with no `--refetch`;
    stdout/stderr were captured in
    `/c/Users/wakim/AppData/Local/Temp/opencode/eval-set-20261129-31f657e/dry-run-all.log`.
    It exited 0, logged eight cache hits, and printed:

    ```text
    cf: 411 artigos, 0 descartados, 427 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    cdc: 118 artigos, 12 descartados, 118 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    clt: 837 artigos, 175 descartados, 837 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    cc: 2018 artigos, 63 descartados, 2018 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    cp: 412 artigos, 10 descartados, 412 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    lgpd: 73 artigos, 6 descartados, 74 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    eca: 327 artigos, 2 descartados, 329 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    inquilinato: 89 artigos, 2 descartados, 89 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    ```

    Totals were **4,285 kept articles and 4,304 chunks**. Because the dry-run preview is
    only 120 characters, a temporary observation-only `cmd/evalcorpusinspect` read the
    same eight cache files directly, used the production decoder/parser, and printed
    full article text without assertions, network, database, provider, embedding, or
    corpus writes. `gofmt -w cmd/evalcorpusinspect/main.go` and
    `go run ./cmd/evalcorpusinspect` both exited 0; the latter wrote eight law headers,
    4,285 article headers, and empty stderr to
    `/c/Users/wakim/AppData/Local/Temp/opencode/eval-set-20261129-31f657e/parsed-corpus.log`.
    The temporary command was removed before the commit.
  - **Manual review of every question and expect:** “Informed article” below records the
    historical label where it differed; every final label is shown separately. Existence
    was confirmed in the dry-run, and the quoted text/observation came from the full
    production-parser cache output. All 24 `expect.law` values resolve to the eight slugs
    in `laws.yaml`, all 24 final labels are canonical, and all 24 expected articles exist
    and answer the final question.

    | # | Question | Law | Informed article | Canonical article | Exists in dry-run | Text/observation that answers the question |
    |---:|---|---|---|---|---|---|
    | 1 | Qual o prazo para o consumidor desistir de uma compra feita fora do estabelecimento comercial? | `cdc` | Art. 49 | Art. 49 | Yes — ordinal 45 | “O consumidor pode desistir do contrato, no prazo de 7 dias […] sempre que a contratação […] ocorrer fora do estabelecimento comercial.” |
    | 2 | Quais direitos básicos do consumidor estão previstos no art. 6º do Código de Defesa do Consumidor? | `cdc` | Art. 6º | Art. 6 | Yes — ordinal 5 | “São direitos básicos do consumidor:” followed by incisos I–XIII; inciso IX remains “(Vetado)” and is not a right. |
    | 3 | Quando o consumidor tem direito à devolução em dobro do valor cobrado indevidamente? | `cdc` | Art. 42 | Art. 42 | Yes — ordinal 38 | “O consumidor cobrado em quantia indevida tem direito à repetição do indébito, por valor igual ao dobro do que pagou em excesso […] salvo hipótese de engano justificável.” |
    | 4 | O que a Constituição Federal assegura no art. 5º sobre a igualdade de todos perante a lei? | `cf` | Art. 5º | Art. 5 | Yes — ordinal 4, three parts | “Todos são iguais perante a lei, sem distinção de qualquer natureza […]”; inciso I also states equality between men and women. |
    | 5 | Quais direitos sociais estão enumerados na Constituição Federal? | `cf` | Art. 6º | Art. 6 | Yes — ordinal 5 | “São direitos sociais a educação, a saúde, a alimentação, o trabalho, a moradia, o transporte, o lazer, a segurança, a previdência social […]”. |
    | 6 | Quantos Ministros compõem o Supremo Tribunal Federal e qual a faixa etária exigida? | `cf` | Art. 101 | Art. 101 | Yes — ordinal 101 | “O Supremo Tribunal Federal compõe-se de onze Ministros, escolhidos dentre cidadãos com mais de trinta e cinco e menos de setenta anos de idade […]”. |
    | 7 | Quais são os prazos de aviso prévio aplicáveis ao empregado que pede demissão sem justo motivo, na ausência de prazo estipulado? | `clt` | Art. 487 | Art. 487 | Yes — ordinal 370 | “Não havendo prazo estipulado […] antecedência mínima de: I - oito dias […] II - trinta dias aos que perceberem por quinzena ou mês, ou que tenham mais de 12 (doze) meses de serviço […]”. |
    | 8 | Qual é o limite de horas diárias da jornada normal de trabalho na CLT? | `clt` | Art. 58 | Art. 58 | Yes — ordinal 36 | “A duração normal do trabalho […] não excederá de 8 (oito) horas diárias, desde que não seja fixado expressamente outro limite.” |
    | 9 | O trabalhador tem direito a férias anuais com remuneração? | `clt` | Art. 129 | Art. 129 | Yes — ordinal 74 | “Todo empregado terá direito anualmente ao gozo de um período de férias, sem prejuízo da remuneração.” |
    | 10 | Quando o simples vencimento de uma obrigação positiva e líquida constitui o devedor em mora? | `cc` | Art. 397 | Art. 397 | Yes — ordinal 395 | “O inadimplemento da obrigação, positiva e líquida, no seu termo, constitui de pleno direito em mora o devedor.” |
    | 11 | Quem causa dano a outra pessoa por ato ilícito deve reparar o prejuízo? | `cc` | Art. 927 | Art. 927 | Yes — ordinal 881 | “Aquele que, por ato ilícito (arts. 186 e 187), causar dano a outrem, fica obrigado a repará-lo.” |
    | 12 | O que o art. 389 do Código Civil prevê para quem não cumpre a obrigação? | `cc` | Art. 389 | Art. 389 | Yes — ordinal 387 | “Não cumprida a obrigação, responde o devedor por perdas e danos, mais juros, atualização monetária e honorários de advogado.” |
    | 13 | Qual é a pena básica prevista no art. 121 do Código Penal para quem mata alguém? | `cp` | Art. 121 | Art. 121 | Yes — ordinal 121 | “Matar alguem: Pena - reclusão, de seis a vinte anos.” Qualified and culpable forms have separate provisions. |
    | 14 | O que caracteriza o furto simples no Código Penal e qual é a pena dessa modalidade? | `cp` | Art. 155 | Art. 155 | Yes — ordinal 165 | “Subtrair, para si ou para outrem, coisa alheia móvel: Pena – reclusão, de 1 (um) a 6 (seis) anos, e multa.” This is the caput/basic form. |
    | 15 | Em que circunstâncias a lei reconhece legítima defesa? | `cp` | Art. 25 | Art. 25 | Yes — ordinal 24 | “Entende-se em legítima defesa quem, usando moderadamente dos meios necessários, repele injusta agressão, atual ou iminente, a direito seu ou de outrem.” |
    | 16 | Quais dados pessoais a LGPD classifica como sensíveis? | `lgpd` | Art. 5º | Art. 5 | Yes — ordinal 4 | Inciso II defines “dado pessoal sensível” and lists racial/ethnic origin, religion, political opinion, union/religious/philosophical/political membership, health, sex life, genetic and biometric data. |
    | 17 | Em quais hipóteses a LGPD autoriza o tratamento de dados pessoais? | `lgpd` | Art. 7º | Art. 7 | Yes — ordinal 6 | “O tratamento de dados pessoais somente poderá ser realizado nas seguintes hipóteses:” followed by incisos I–X. |
    | 18 | Que direitos o titular dos dados pode exercer em relação ao controlador? | `lgpd` | Art. 18 | Art. 18 | Yes — ordinal 17 | “O titular dos dados pessoais tem direito a obter do controlador […]:” followed by confirmation, access, correction, anonymization/blocking/deletion, portability and other rights in incisos I–IX. |
    | 19 | Como o ECA define criança e adolescente? | `eca` | Art. 2º | Art. 2 | Yes — ordinal 1 | “Considera-se criança […] a pessoa até doze anos de idade incompletos, e adolescente aquela entre doze e dezoito anos de idade.” |
    | 20 | O ECA permite que menores de 14 anos trabalhem fora da condição de aprendiz? | `eca` | Art. 60 | Art. 60 | Yes — ordinal 72 | “É proibido qualquer trabalho a menores de quatorze anos de idade, salvo na condição de aprendiz.” The answer is no outside the exception. |
    | 21 | Que direitos de liberdade, respeito e dignidade o ECA assegura à criança e ao adolescente? | `eca` | Art. 15 | Art. 15 | Yes — ordinal 17 | “A criança e o adolescente têm direito à liberdade, ao respeito e à dignidade como pessoas humanas em processo de desenvolvimento […]”. |
    | 22 | Qual é a regra de prazo para o contrato de locação urbana e quando ele depende de vênia conjugal? | `inquilinato` | Art. 3º | Art. 3 | Yes — ordinal 2 | “O contrato de locação pode ser ajustado por qualquer prazo, dependendo de vênia conjugal, se igual ou superior a dez anos.” |
    | 23 | Quais são as obrigações do locatário previstas na Lei do Inquilinato? | `inquilinato` | Art. 23 | Art. 23 | Yes — ordinal 22 | “O locatário é obrigado a:” followed by incisos I–XII and §§1–3. |
    | 24 | Em quais casos a locação pode ser desfeita conforme o art. 9º da Lei nº 8.245/1991? | `inquilinato` | Art. 9º | Art. 9 | Yes — ordinal 8 | “A locação também poderá ser desfeita:” by mutual agreement, legal/contractual breach, nonpayment, or urgent public repairs, incisos I–IV. |
    | 25 | Quais documentos são necessários para emitir a carteira nacional de habilitação? | — | — | — | N/A — `expect: []` | No traffic code exists in `laws.yaml`. The only close match, CP Art. 47(III), concerns suspension of authorization/license to drive, not issuance documents. |
    | 26 | Qual é a pena aplicada pelo Código de Trânsito Brasileiro a quem dirige embriagado? | — | — | — | N/A — `expect: []` | CLT cites the traffic code for professional driving/toxicology; CP Arts. 28/47 and CLT Art. 482 mention drunkenness or license suspension, but no indexed article gives the traffic-code penalty. |
    | 27 | Como solicitar um visto de trabalho para o Brasil? | — | — | — | N/A — `expect: []` | No match for “visto de trabalho”, “solicitar visto”, “pedido de visto”, or “visto de residência” in the parsed corpus; no migration law is indexed. |
    | 28 | Qual é o regulamento da temporada de 2026 do campeonato brasileiro de futebol? | — | — | — | N/A — `expect: []` | No match for “temporada de 2026” or “campeonato brasileiro”. CF Art. 156-A (§6, IV) and CC Art. 971 mention football only for tax and company-registration purposes. |

    Independent read-only reviews covered each law pair and all four no-answer cases;
    wording follow-ups confirmed the clarified CDC/CF, CLT/CC, and Inquilinato questions.
  - **Final counts and coverage:**

    | Measure | Final value |
    |---|---:|
    | Total questions | 28 |
    | Answerable questions | 24 |
    | CDC / CF / CLT / CC / CP / LGPD / ECA / Inquilinato | 3 each |
    | Questions with an explicit article reference | 5 |
    | Questions with `expect: []` | 4 |
    | Canonical `expect.article` values | 24/24 |
    | Expected articles confirmed in the dry-run | 24/24 |
    | Expected articles whose text answers the question | 24/24 |
    | No-answer questions audited against the full corpus | 4/4 |
    | Duplicate questions or duplicate expects | 0 |
    | Questions left unreviewed | 0 |

    Observation commands from `backend/` were `grep -c "^- q:" eval/questions.yaml`
    (28), `grep -c "expect: \[\]" eval/questions.yaml` (4), the explicit-reference grep
    over `^- q:` lines (five matches), per-law `grep`/`sort`/`uniq -c` (three for each
    law), and duplicate-line `sort | uniq -d` (no output).
  - **Cache/infrastructure integrity:** from `backend/`,
    `sha256sum -c /c/Users/wakim/AppData/Local/Temp/opencode/eval-set-20261129-31f657e/cache-before.sha256`
    printed `OK` for all eight cache files and exited 0. From the repository root,
    `podman ps --filter name=rag-postgres-1 --format '{{.Names}} {{.Status}}'` printed no
    container and exited 0; `podman volume exists rag_pgdata` exited 0. PostgreSQL was
    never started or inspected, and the preserved volume was not reset.
  - **Static verification:** the final commands ran from `backend/` through the explicit
    Git Bash executable and offline environment above:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

  - **Isolation:** no automated test, `go test`, `make test`, `make test-integration`,
    Vitest/Jest/Playwright suite, test-only fixture, golden, fake, assertion harness, or
    replacement test was created or run. No eval command or variant was run, and
    `docs/EVAL_LOG.md` remained unchanged (`git diff --exit-code -- docs/EVAL_LOG.md`
    exited 0). No Planalto/provider call, real ingest, embedding, database write, schema,
    API, model, dimension, base URL, chunking, embed-text, hash, retrieval, dependency,
    Makefile, or eval-runner change occurred. No `.env` or `OPENCODE_API_KEY` value was
    opened directly, printed, committed, or logged; the Makefile was allowed to load
    `.env` internally for `make check`.
  - **Result:** PLAN §13 task 4.1 is complete with 28 fully reviewed questions. The next
    unchecked task is **4.2 Retriever + `cmd/eval`**; 4.3 and all later tasks were not
    started. The user should review `backend/eval/questions.yaml` before 4.3.

- **2026-11-29 — PLAN task 3.2 verification complete (Store sync):**
  - **Baseline:** clean `main` and `origin/main` both pointed at
    `999217282796e68a8eeaee721430f24ec7726a43`. Work stayed directly on `main` as
    requested; no branch or merge was created. The checklist started at 17 complete,
    24 open (41 total), with 3.2 as the first unchecked task.
  - **Source reconciliation:** `cmd/ingest/main.go` now follows PLAN §6 step 7 in
    order: validate duplicate `(article, part)` keys; lazily open/ping the pool;
    `UpsertLaw`; `GetChunkHashes`; split unchanged from changed/new by hash; embed
    only changed/new before opening a transaction; in one transaction per law,
    upsert changed/new chunks, refresh unchanged metadata, delete stale chunks with
    every kept id, update `laws.fetched_at`, and commit. Errors return through the
    deferred rollback. `report.Tokens` is assigned from the real
    `Usage.PromptTokens`. The dry-run return remains before config, pool, provider,
    and all database work.
  - **Divergences corrected:** the old pool used `pgxpool.New` without vector type
    registration, and `UpsertLaw` ran inside the post-embedding transaction. A shared
    `internal/store/pool.go` now uses `pgxpool.ParseConfig` +
    `pgxpool.NewWithConfig` and sets `AfterConnect` to
    `pgxvec.RegisterTypes(ctx, conn)` for every connection. `cmd/ingest`, `cmd/api`,
    `cmd/search`, and `cmd/eval` all use this pool helper. `UpsertLaw` no longer writes
    `fetched_at`; the new sqlc query `UpdateLawFetchedAt` writes it in the chunk
    transaction. The duplicate guard now also precedes the initial pool ping, not
    just provider calls and writes.
  - **Dependency decision:** pgvector-go v0.4.1 moved its pgx adapter into the
    separate `github.com/pgvector/pgvector-go/pgx` module. The first pre-provider
    `make check` therefore exited 2 with `no required module provides package
    github.com/pgvector/pgvector-go/pgx`. After explicit user approval, the exact
    command `go get github.com/pgvector/pgvector-go/pgx@v0.4.1` exited 0; the module
    and its `github.com/x448/float16 v0.8.4` transitive dependency were recorded in
    `go.mod`/`go.sum`, and PLAN §2 now lists the adapter. `go mod tidy` exited 0.
    No substitute codec or fake was introduced.
  - **Review:** an independent read-only review first found the startup ping before
    the duplicate guard. Lazy pool initialization fixed it; the follow-up review
    reported no findings. A second pre-provider compile attempt exposed a missing
    `pgxpool` type import, which was corrected before the successful check.
  - **Scope preserved:** no migration or schema change; no change to article
    parsing, chunking, `embed_text`, hash construction, retrieval, HTTP API, model,
    dimensions, base URL, or the `Embedder` contract. `UpdateChunkMetadata` still
    intentionally omits `source_url` under PLAN §5. sqlc-generated
    `internal/store/laws.sql.go` was refreshed with `make sqlc` (exit 0).
  - **Execution environment:** unless noted otherwise, commands ran from
    `C:\Users\wakim\Projects\rag\backend` through
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc` with:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    ```

    `go version` printed `go version go1.27.4 windows/amd64`; GNU Make printed
    `4.4.1`. The approved dependency download temporarily used
    `GOPROXY=https://proxy.golang.org,direct GOSUMDB=sum.golang.org`; all later Go
    commands were offline with the environment above.
  - **Infrastructure:** `make db-up` and `make migrate` both exited 0. PostgreSQL
    reported `19.0`, pgvector `0.8.7`, and goose versions 0/1/2 applied. The initial
    database held 8 laws and 3,266 historical chunks: CC 956, CDC 130, CF 427,
    CLT 836, CP 416, ECA 330, Inquilinato 91, LGPD 80. There were zero duplicate
    `(law_id, article, part)` keys, null embeddings, wrong dimensions, malformed
    hashes, null required fields, or bad part sequences. The historical corpus
    fingerprint was `ff9957d66635fabeab4be598396e19a5`.
  - **Cache-only dry run:** `go run ./cmd/ingest --dry-run` exited 0 with invalid
    proxies, config variables unset, no `--refetch`, eight `cache hit` log lines,
    and 4,304 chunk lines. Its report was:

    ```text
    cf: 411 artigos, 0 descartados, 427 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    cdc: 118 artigos, 12 descartados, 118 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    clt: 837 artigos, 175 descartados, 837 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    cc: 2018 artigos, 63 descartados, 2018 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    cp: 412 artigos, 10 descartados, 412 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    lgpd: 73 artigos, 6 descartados, 74 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    eca: 327 artigos, 2 descartados, 329 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    inquilinato: 89 artigos, 2 descartados, 89 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)
    ```

  - **Read-only hash preflight:** a temporary observation-only `cmd/storepreflight`
    command used the production fetcher/parser/chunker and sqlc hash queries. It
    constructed no embedder, made no provider call, and performed no write. It
    exited 0 and compared `qwen3-embedding-8b` / 1024-dimensional planned hashes
    with persisted hashes:

    | Law | Planned | Existing | Unchanged | Changed existing | New | To embed | To delete |
    |---|---:|---:|---:|---:|---:|---:|---:|
    | CF | 427 | 427 | 129 | 278 | 20 | 298 | 20 |
    | CDC | 118 | 130 | 0 | 109 | 9 | 118 | 21 |
    | CLT | 837 | 836 | 8 | 815 | 14 | 829 | 13 |
    | CC | 2,018 | 956 | 0 | 954 | 1,064 | 2,018 | 2 |
    | CP | 412 | 416 | 0 | 403 | 9 | 412 | 13 |
    | LGPD | 74 | 80 | 0 | 66 | 8 | 74 | 14 |
    | ECA | 329 | 330 | 0 | 319 | 10 | 329 | 11 |
    | Inquilinato | 89 | 91 | 0 | 80 | 9 | 89 | 11 |
    | **Total** | **4,304** | **3,266** | **137** | **3,024** | **1,143** | **4,167** | **105** |

    This was 96.8% of the planned corpus and effectively a full re-embed. The run
    stopped before the provider and requested approval, including a clearly
    labelled reference estimate of about one million tokens. The user explicitly
    approved **4.167 reembeddings**. No provider call or database write had occurred
    before that approval.
  - **First real sync:** `make ingest` (no `--refetch`) exited 0 and printed:

    ```text
    cf: 411 artigos, 0 descartados, 427 chunks, 298 embeddings, 129 inalterados, 20 removidos, 135269 tokens
    cdc: 118 artigos, 12 descartados, 118 chunks, 118 embeddings, 0 inalterados, 21 removidos, 28132 tokens
    clt: 837 artigos, 175 descartados, 837 chunks, 829 embeddings, 8 inalterados, 13 removidos, 199393 tokens
    cc: 2018 artigos, 63 descartados, 2018 chunks, 2018 embeddings, 0 inalterados, 2 removidos, 315784 tokens
    cp: 412 artigos, 10 descartados, 412 chunks, 412 embeddings, 0 inalterados, 13 removidos, 91336 tokens
    lgpd: 73 artigos, 6 descartados, 74 chunks, 74 embeddings, 0 inalterados, 14 removidos, 22855 tokens
    eca: 327 artigos, 2 descartados, 329 chunks, 329 embeddings, 0 inalterados, 11 removidos, 71165 tokens
    inquilinato: 89 artigos, 2 descartados, 89 chunks, 89 embeddings, 0 inalterados, 11 removidos, 19155 tokens
    TOTAL laws=8 embedded=4167 unchanged=137 deleted=105 tokens=883089
    ```

    These are real provider `prompt_tokens`, not estimates. A repeat read-only
    preflight then showed all 4,304 persisted hashes unchanged and zero planned
    embeddings/deletions. Manual SQL confirmed per-law counts exactly matching the
    dry run, zero duplicates/nulls/wrong dimensions/malformed hashes, all vectors
    1024-dimensional, valid part sequences, and non-null `fetched_at` for all laws.
  - **Second sync:** a second `make ingest` exited 0 and printed:

    ```text
    cf: 411 artigos, 0 descartados, 427 chunks, 0 embeddings, 427 inalterados, 0 removidos, 0 tokens
    cdc: 118 artigos, 12 descartados, 118 chunks, 0 embeddings, 118 inalterados, 0 removidos, 0 tokens
    clt: 837 artigos, 175 descartados, 837 chunks, 0 embeddings, 837 inalterados, 0 removidos, 0 tokens
    cc: 2018 artigos, 63 descartados, 2018 chunks, 0 embeddings, 2018 inalterados, 0 removidos, 0 tokens
    cp: 412 artigos, 10 descartados, 412 chunks, 0 embeddings, 412 inalterados, 0 removidos, 0 tokens
    lgpd: 73 artigos, 6 descartados, 74 chunks, 0 embeddings, 74 inalterados, 0 removidos, 0 tokens
    eca: 327 artigos, 2 descartados, 329 chunks, 0 embeddings, 329 inalterados, 0 removidos, 0 tokens
    inquilinato: 89 artigos, 2 descartados, 89 chunks, 0 embeddings, 89 inalterados, 0 removidos, 0 tokens
    TOTAL laws=8 embedded=0 unchanged=4304 deleted=0 tokens=0
    ```

    Fingerprints over ordered `id:content_hash:embedding::text` were identical
    before/after (`diff -u` exit 0): CC `b885028f038359d77154d7a0a7aa5352`,
    CDC `4f8c39d1692f297f0e8a23e03a854bb1`, CF
    `e711e16388bdd485ef3cd71005c28f9c`, CLT
    `7f4cadb71d02e26e6f83772f987ab437`, CP
    `ace85c5a8d0e40b0bf1a3013abe92193`, ECA
    `281ae1913e4fda49d800b8ffbbaa933f`, Inquilinato
    `2ef6eacfd3a0390ff8d900cb88b34752`, LGPD
    `e1b0bacfd36e613b6a263907260a988c`; corpus
    `1d57e011eadd900075cc1eca020f4cc5`.
  - **Disposable one-chunk scenario (Inquilinato Art. 1):**
    - The external backup was 97,424 bytes with SHA-256
      `3a5d4ffd818321995b99baf599bf78f4bf727427d8f1f2254d6ae5d8f5638ce4`.
      Replacing only `pelo disposto nesta lei` with `pelo estabelecido nesta lei`
      produced 97,428 bytes / SHA-256
      `0892ad0556beaed1f7546b94685b8f440c8b86a0335f4e0ca8c0c907b91fdde2`.
      The cache-only dry run still reported 89 articles/chunks and showed the
      changed Art. 1 preview. Read-only preflight found exactly one changed hash.
    - `make ingest ARGS="--law inquilinato"` exited 0:
      `inquilinato: 89 artigos, 2 descartados, 89 chunks, 1 embeddings, 88 inalterados, 0 removidos, 229 tokens`.
      SQL kept id 7348, changed the Art. 1 hash to
      `c7f161c4f59438a3d8d697be38eb03d402ab1dc21d3f699d2641f6a6a3267bfd`, and
      changed its embedding MD5 to `e0657590582a2bda2c44ebf7ee9cd50a`.
    - Removing the complete Art. 1 HTML block produced 96,057 bytes / SHA-256
      `f9b178c703dfe9468993ce0ddccc41d710e46cf208e7da06a5f0a5927af3ea94`.
      The dry run reported 88 articles/chunks and no Art. 1 line; preflight found
      exactly one stale id. A first inspection wrapper exited 1 only because
      `grep -c` correctly found zero Art. 1 lines; the dry-run command itself
      exited 0, and the wrapper was rerun safely with exit 0.
    - `make ingest ARGS="--law inquilinato"` exited 0:
      `inquilinato: 88 artigos, 2 descartados, 88 chunks, 0 embeddings, 88 inalterados, 1 removidos, 0 tokens`.
      SQL confirmed 88 rows, zero Art. 1 rows, zero duplicates, and contiguous
      ordinals 0–87.
    - The external backup was copied back. `cmp` exited 0; size and SHA-256 again
      were 97,424 bytes and the original hash. The restored dry run reported 89
      articles/chunks. `make ingest ARGS="--law inquilinato"` exited 0:
      `inquilinato: 89 artigos, 2 descartados, 89 chunks, 1 embeddings, 88 inalterados, 0 removidos, 228 tokens`.
      Art. 1 was reinserted with new id 7438 and the original content hash
      `4878032b6043d267b501ed7c21f204f432051f28f2a43be576381d80ce143de3`.
      The id change is expected after a real stale deletion; all other 88 rows
      retained their ids and hashes.
    - A final full `make ingest` exited 0 with 0 embeddings, 4,304 unchanged,
      0 deletions, and 0 tokens. Read-only preflight again found every cached hash
      unchanged. Compared with the pre-scenario fingerprint, only Inquilinato and
      the corpus aggregate changed (expected because Art. 1 was deleted and
      reinserted); the other seven law fingerprints remained identical. The final
      Inquilinato fingerprint was `14b62578598f6600bb47b31873df646d`, and the final
      corpus fingerprint was `6fe8b51c3343bc631720f7b8c92c13f9`.
    - Total real provider usage for the entire task was **883,546 prompt tokens**:
      883,089 in the first full sync, 229 for the modification, 228 for restoration,
      and zero in all skip-only runs.
  - **Final SQL/cache integrity:** 8 laws / 4,304 chunks; per-law counts CC 2,018,
    CDC 118, CF 427, CLT 837, CP 412, LGPD 74, ECA 329, Inquilinato 89. There were
    zero duplicate keys, null embeddings, wrong dimensions, malformed hashes, null
    required fields, bad part sequences, bad article-ordinal ranges, shared
    ordinals across different articles, inconsistent ordinals within an article,
    orphan chunks, or laws with null `fetched_at`. `vector_dims(embedding)` returned
    only `1024` for all 4,304 rows. All eight cache SHA-256 and byte-count manifests
    matched the pre-task manifests (`diff -u` exits 0), and no cache temporary file
    remained. The final full-sync fingerprint diff also exited 0.
  - **Static verification after cleanup:** from `backend/` through the explicit Git
    Bash executable and offline environment above:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

  - **Isolation and cleanup:** no automated test, `go test`, `make test`,
    `make test-integration`, Vitest/Jest/Playwright suite, test-only fixture,
    golden, fake, or replacement assertion was created or run. No eval was run and
    `docs/EVAL_LOG.md` was unchanged. No Planalto request or `--refetch` occurred;
    every ingest logged a cache hit. The only external content calls were the
    approved OpenCode embeddings and the approved Go module download; Git push is
    the requested delivery step. The temporary `backend/cmd/storepreflight/`
    observer and all disposable scripts/logs under
    `C:\Users\wakim\AppData\Local\Temp\opencode\store-sync-20261129-9992172`
    were removed after evidence transcription. No `.env` or `OPENCODE_API_KEY`
    value was opened directly, printed, committed, or logged.
  - **Shutdown:** `make db-down` exited 0; `podman ps` showed no running
    `rag-postgres-1`, and `podman volume exists rag_pgdata` exited 0. The persistent
    volume was not removed or reset.
  - **Result:** PLAN §13 task 3.2 is complete. Task 3.3 remains checked and now has
    current full-sync evidence. The checklist is **18 complete, 23 open (41 total)**;
    the first unchecked task is **4.1 Eval set**. All historical backlog entries
    remain unchanged.

- **2026-11-29 — PLAN task 3.1 verification complete (Embeddings client):**
  - **Baseline:** clean `main` and `origin/main` both pointed at
    `8d61a739b98fcb67dfdab4ece74c2e6b6e6ae981`. Work stayed directly on `main` as
    requested; no branch was created and no merge was performed.
  - **Divergences found and corrected:** the historical client returned only
    `([][]float32, error)` and exposed a separate `UsageEmbedder`/`EmbedResult`
    extension. `Embedder` now lives in `internal/llm/llm.go` with the exact PLAN
    contract `Embed(ctx, inputs) ([][]float32, Usage, error)`; the redundant
    extension, result type and `EmbedWithUsage` method were removed. The client
    still uses `openai-go/v3` v3.108.0 with API key, base URL, model and dimensions
    from `config.Config`, and SDK retries remain disabled.
  - **Batching, retry and validation reconciliation:** requests remain capped at
    64 inputs. HTTP 400/413 now halves a multi-input batch and retries each half,
    concatenating results in original order; a rejected singleton fails. Retries
    now cover only 429, 5xx and network/transport failures, with the initial
    attempt followed by at most five retries and exact backoff 1, 2, 4, 8, 16 s.
    Context cancellation is checked before requests, after failures and during
    cancellable timer waits. Response validation checks nil responses, exact
    count, present/in-range/unique indices, exact dimensions and finite values
    after conversion to `float32`. Empty input returns no vectors without a
    request; an empty string fails before any provider call.
  - **Review follow-up:** independent read-only review found that plain HTTP
    protocol errors were not always retried. The classifier was refined to
    include those transport failures while excluding deterministic redirect,
    origin-policy and request-setup errors; the final focused review reported
    no findings.
  - **Call sites updated:** `cmd/ingest/main.go` now depends on `llm.Embedder`,
    receives vectors plus `Usage`, and keeps reporting `usage.PromptTokens` before
    the unchanged persistence path. `internal/rag/retrieve.go` ignores the usage
    value and keeps the same retrieval query and filtering. No other direct
    embedding call sites exist. Chunking, `embed_text`, hashes, retrieval logic,
    schema, HTTP API, models, dimensions, base URL and dependencies were unchanged.
  - **Real-provider smoke:** from `C:\Users\wakim\Projects\rag\backend` through
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc`, the exact environment
    was:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    unset HTTP_PROXY HTTPS_PROXY ALL_PROXY http_proxy https_proxy all_proxy NO_PROXY no_proxy
    ```

    The temporary observation-only command `go run ./cmd/embeddingsmoke` exited
    0 and printed:

    ```text
    config model=qwen3-embedding-8b dims=1024
    time=2026-11-29T13:38:23.902-03:00 level=WARN msg="retrying embeddings request" attempt=1 status=429 delay_ms=1000
    time=2026-11-29T13:38:31.267-03:00 level=DEBUG msg="embeddings batch complete" inputs=1 prompt_tokens=2
    single input="teste" vectors=1 len(vetor) = 1024 PromptTokens = 2 elapsed = 7.6945837s
    time=2026-11-29T13:38:45.070-03:00 level=DEBUG msg="embeddings batch complete" inputs=64 prompt_tokens=439
    time=2026-11-29T13:38:48.132-03:00 level=DEBUG msg="embeddings batch complete" inputs=1 prompt_tokens=7
    batch inputs=65 vectors=65 dimensions=map[1024:65] finite_vectors=65 PromptTokens = 446 elapsed = 16.865942s
    ```

    The single `"teste"` request encountered one 429 and succeeded after the
    observed 1 s retry. The 65-input call observed request grouping `[64, 1]`,
    per-request prompt tokens 439 and 7 (446 total), 65 finite 1024-dimensional
    vectors and 16.865942 s elapsed. No artificial failures, mocks or fixtures
    were used.
  - **Static verification:** these commands ran from `backend/` through the
    explicit Git Bash executable with `GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local`
    and the requested portable Go/GNU make paths:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

  - **Isolation and cleanup:** no automated tests, `go test`, `make test`,
    `make test-integration`, Vitest/Jest/Playwright suite, test-only fixture,
    golden, fake or replacement assertion was created or run. No eval was run and
    `docs/EVAL_LOG.md` was not changed. There was no PostgreSQL inspection or
    write, real ingest, full re-embed or Planalto call. The only external service
    calls were the deliberate OpenCode embedding smoke above. The temporary
    `backend/cmd/embeddingsmoke/` directory was removed before final checks;
    `test ! -e cmd/embeddingsmoke` exited 0. The agent did not open or print `.env`
    or `OPENCODE_API_KEY`, and no secret appeared in the smoke output.
  - **Result:** PLAN §13 task 3.1 is complete. The checklist is now **17 complete,
    24 open (41 total)** and the first unchecked task is **3.2 Store sync**. All
    historical backlog entries remain unchanged.

- **2026-11-29 — PLAN task 2.9 verification complete (All 8 laws):**
  - **Baseline and branch:** clean `main` and `origin/main` both pointed at
    `a62e018af17c6fbc85c990382b526224cfc42678`. From the repository root,
    `git switch -c phase-2/all-laws-verification main` created the requested branch and exited 0.
    Task 2.8's `cmd/ingest/main.go` output was not changed. No merge or push to `main` was made
    during task-branch verification; the later integration is recorded below.
  - **Read-only cache audits:** five parallel read-only audits covered CF; CLT; CDC + ECA;
    CC + CP; and LGPD + Inquilinato. They inspected the existing Windows-1252 caches and parser
    source without network, tests, fixtures, database/provider calls or file edits. The integrator
    alone changed shared parser/normalizer/cleaner files.
  - **Minimal corrections, with user approval for the boundary/link extensions:**
    - `lawref.NormalizeArticle` now accepts already-canonical ungrouped thousands such as
      `Art. 1000` and compound suffixes such as `Art. 18-A-ADCT`; `ArticleNumber` returns suffix
      `A-ADCT`. Source suffix hyphens must attach to the number/ordinal, so `Art. 58 - A` is not
      mistaken for `Art. 58-A`.
    - `parse.go` separates the CLT's legacy spaced dash from real suffixes. This fixes 334
      spaced-dash starts, including the false duplicates `58-A`, `373-A`, `448-A`, `627-A` and
      `642-A`, and the false endpoint `922-O`. Letter-suffixed headings such as `TÍTULO VII-A`
      retain their full ordinal.
    - A leading split number such as LGPD's `Art. 5 7. (VETADO).` is joined to `Art. 57.` before
      matching; the real `art57` anchor corroborates it. Existing veto-drop and duplicate guards
      then run normally. Ordinary prose such as `Art. 5 7 dias` is unchanged.
    - A terminal malformed revocation annotation without `)` (ECA Art. 233) is extracted as a
      note, allowing the existing whole-article revocation drop to work.
    - Continuation blocks containing only `(VETADO)` are omitted. After a veto-only caput, only
      short unnumbered heading-like blocks without sentence punctuation are skipped; later
      operative provisions still count. CP `359-O`, `359-Q` and `359-U` are dropped while current
      `359-N`, `359-P` and `359-T` remain.
    - The cleaner surfaces the CLT `<h5>` `ANEXO` heading and the parser treats it as terminal,
      so Art. 922 no longer absorbs the annex table.
    - Source links keep source-label punctuation and, without an anchor, use the label plus up to
      six leading caput words. Article-anchor comparison trims harmless trailing dots; a real
      source alias physically attached to the block remains usable even when its name is mistyped
      (CLT Art. 642 uses `#art950`, which lands on Art. 642).
    - Independent read-only review follow-up: the spaced-dash branch was made explicit, the
      veto-only caput exception was narrowed to short heading-like blocks, and unchanged-row
      `source_url` persistence was documented rather than changing hashes, schema or database code
      in this cache-only task. Final counts and dry-run exits were unchanged.
    - Chunking, `embed_text` format, hashes, retrieval, schema, API shapes, models, dependencies,
      prompts and `cmd/ingest/main.go` were not changed.
  - **Blocked-network environment:** all Go commands ran from
    `C:\Users\wakim\Projects\rag\backend` through
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc`. The exact environment block was:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    export HTTP_PROXY=http://127.0.0.1:9 HTTPS_PROXY=http://127.0.0.1:9 ALL_PROXY=http://127.0.0.1:9
    export http_proxy=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 all_proxy=http://127.0.0.1:9
    export NO_PROXY= no_proxy=
    unset DATABASE_URL OPENCODE_API_KEY OPENCODE_BASE_URL EMBED_MODEL EMBED_DIMS EMBED_QUERY_INSTRUCTION CHAT_MODEL CONDENSE_MODEL HISTORY_TURNS TOP_K MIN_SCORE RETRIEVE_CANDIDATES RRF_K API_ADDR CORS_ALLOWED_ORIGINS LAWS_FILE LOG_LEVEL
    ```

    `go version` printed `go version go1.27.4 windows/amd64` and GNU Make printed `4.4.1`.
    Every dry run logged `INFO cache hit`; `fetch.go:64-69` returns before the download branch.
    No `--refetch` was used. During verification, the only external content requests were the
    approved read-only Planalto browser inspections below; the requested Git push published only
    the task branch.
  - **Required final dry runs:** each exact command ran from `backend/` with the environment
    above, omitted `--refetch`, captured stdout/stderr, and printed exit 0:

    | Command | Observed report line | Exit code |
    |---|---|---:|
    | `go run ./cmd/ingest --law cf --dry-run` | `cf: 411 artigos, 0 descartados, 427 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)` | 0 |
    | `go run ./cmd/ingest --law cdc --dry-run` | `cdc: 118 artigos, 12 descartados, 118 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)` | 0 |
    | `go run ./cmd/ingest --law clt --dry-run` | `clt: 837 artigos, 175 descartados, 837 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)` | 0 |
    | `go run ./cmd/ingest --law cc --dry-run` | `cc: 2018 artigos, 63 descartados, 2018 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)` | 0 |
    | `go run ./cmd/ingest --law cp --dry-run` | `cp: 412 artigos, 10 descartados, 412 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)` | 0 |
    | `go run ./cmd/ingest --law lgpd --dry-run` | `lgpd: 73 artigos, 6 descartados, 74 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)` | 0 |
    | `go run ./cmd/ingest --law eca --dry-run` | `eca: 327 artigos, 2 descartados, 329 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)` | 0 |
    | `go run ./cmd/ingest --law inquilinato --dry-run` | `inquilinato: 89 artigos, 2 descartados, 89 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)` | 0 |

  - **Final article/chunk table and structural inspection:** a temporary read-only
    `backend/cmd/corpusinspect` called the production decoder/parser/chunker and printed real ids,
    ordinals, paths, notes, source URLs and contents. It contained no assertions, fixtures, fakes,
    tests, network, database or provider I/O. Its final summary was:

    | Law | Articles | Unique canonical ids | Dropped | Chunks | Highest main article | ADCT | Empty paths | Empty source URLs | Garbled accents | Whole-content `(VETADO)` lines |
    |---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
    | CF | 411 | 411 | 0 | 427 | 250 | 138 (max 138) | 0 | 0 | 0 | 0 |
    | CDC | 118 | 118 | 12 | 118 | 119 | 0 | 0 | 0 | 0 | 0 |
    | CLT | 837 | 837 | 175 | 837 | 922 | 0 | 0 | 0 | 0 | 0 |
    | CC | 2,018 | 2,018 | 63 | 2,018 | 2,046 | 0 | 0 | 0 | 0 | 0 |
    | CP | 412 | 412 | 10 | 412 | 361 | 0 | 0 | 0 | 0 | 0 |
    | LGPD | 73 | 73 | 6 | 74 | 65 | 0 | 0 | 0 | 0 | 0 |
    | ECA | 327 | 327 | 2 | 329 | 267 | 0 | 0 | 0 | 0 | 0 |
    | Inquilinato | 89 | 89 | 2 | 89 | 90 | 0 | 0 | 0 | 0 | 0 |

    CF ADCT ids all end in `-ADCT`, including `Art. 18-A-ADCT`; the main body still ends at
    `Art. 250`. `NormalizeArticle(article.Article) == article.Article` held for every emitted id.
    The eight stdout files contained 427/118/837/2,018/412/74/329/89 chunk lines respectively.
    `awk -F " [|] " "/^[0-9]+ [|] / && NF != 5 {n++} END {print n+0}"` printed `0` malformed
    lines for every law, and a grep for `Ã§`, `Ã£` or U+FFFD printed no matches. Thus each chunk has
    exactly one `ordinal | article | part | path | preview` line in the 2.8 format.
  - **Manual Planalto inspection — 24 articles:** the browser skill was loaded before the first
    browser call. One source page per law was inspected read-only; no page was downloaded to a
    fixture. Current text was compared with the production-cleaned cache output, struck/revoked
    wording was checked in the DOM, and each generated source URL was opened and its target
    label/caput located manually.

    | Law / article | Current-text and revocation observation | Source-link observation |
    |---|---|---|
    | CF Art. 5 | Caput and incisos I–V match; no struck text in the inspected range | `#art5`, anchor at top 0 |
    | CF Art. 250 | Caput and closing signature blocks match; ADCT heading excluded | `#art250`, anchor at top ≈0 |
    | CF Art. 18-A-ADCT | Full Tocantins sentence and amendment note match | `#adctart18a`, anchor at top ≈0 |
    | CDC Art. 6 | Caput, incisos and parágrafo único match; no struck text | Fragment `Art. 6º São direitos básicos do consumidor:` located |
    | CDC Art. 49 | Caput and parágrafo único match | Fragment `Art. 49. O consumidor pode desistir do contrato,` located |
    | CDC Art. 54-C | Current incisos II–V match; source clause-level veto markers remain per policy; no struck text | Fragment `Art. 54-C. É vedado, expressa ou implicitamente, na` located |
    | CLT Art. 58 | Base caput and §§1–2 match; §3 revocation note is stripped, leaving its label | `#art58`, anchor at top ≈2 |
    | CLT Art. 642 | Base caput and parágrafo único match; `TÍTULO VII-A` is a path boundary | `#art950` is a source-owned alias physically on this block; anchor and Art. 642 both at top ≈0 |
    | CLT Art. 922 | Only the operative caput remains; the `ANEXO` table is excluded | `#art922`, anchor at top ≈0 |
    | CC Art. 1.000 | Caput and parágrafo único match; following Seção heading excluded | Fragment `Art. 1.000. A sociedade simples que instituir sucursal,` located |
    | CC Art. 1.583 | Current guarda provisions match; historical struck wording is absent; source punctuation remnants remain | Fragment `Art. 1.583. A guarda será unilateral ou compartilhada.` located |
    | CC Art. 2.046 | Caput and closing material match | Fragment `Art. 2.046. Todas as remissões, em diplomas legislativos,` located |
    | CP Art. 359-N | Caput and pena match; loose `(VETADO)` block omitted | Fragment `Art. 359-N. Impedir ou perturbar a eleição ou` located |
    | CP Art. 359-T | Current caput matches; loose `(VETADO)` block omitted | Fragment `Art. 359-T. Não constitui crime previsto neste Título` located |
    | CP Art. 361 | Vigência caput and closing material match | Fragment `Art. 361 - Este Código entrará em vigor no` located |
    | LGPD Art. 5 | Current definitions, including XIX, match; historical struck VIII/XIX versions are absent | `#art5`, anchor at top 0 |
    | LGPD Art. 7 | Current hypotheses match; struck old VIII and §§1–2 are absent | `#art7`, anchor at top 0 |
    | LGPD Art. 65 | Current effectiveness clauses match; historical struck Art. 65/II versions are absent | `#art65..`; attached current anchor reads `Art. 65. Esta Lei entra em vigor:` and is not struck |
    | ECA Art. 52 | Caput, incisos and §15 match; no struck text in the inspected range | Fragment `Art. 52. A adoção internacional observará o procedimento` located |
    | ECA Art. 101 | Caput, incisos I–IX and §12 match | Fragment `Art. 101. Verificada qualquer das hipóteses previstas no` located |
    | ECA Art. 267 | Revocation caput and closing material match | Fragment starts `Art. 267. Revogam-se as Leis n.º 4.513, de`; label located, full phrase spans DOM text nodes |
    | Inquilinato Art. 6 | Caput and parágrafo único match; cache has no revoked markup | Fragment `Art. 6º O locatário poderá denunciar a locação` located |
    | Inquilinato Art. 46 | Caput and §§1–2 match | Fragment `Art. 46. Nas locações ajustadas por escrito e` located |
    | Inquilinato Art. 90 | Incisos I–VIII and closing material match | Fragment `Art. 90. Revogam-se as disposições em contrário, especialmente:` located |

    Real anchors scrolled to the expected block. Text-fragment URLs opened the correct source
    page and their exact label/caput phrases were found manually; automatic scroll-to-text was
    inconsistent in the in-app Chromium (one longer CDC fragment scrolled correctly, later
    same-document attempts did not). The fragment text itself was verified in every case, and
    this client behavior is recorded rather than claimed as uniformly observed.
  - **Limitations and surprises:** counts were not forced to historical values. CDC has 130
    article starts but 12 wholly vetoed drops, hence 118 kept articles. CLT's 837 kept / 175 dropped
    result follows the corrected spaced-dash parsing and actual surviving revocation markers.
    LGPD's malformed Art. 57 is now recognized and dropped, yielding 73 kept articles; ECA Art. 233
    is dropped, yielding 327. CP now drops all three wholly vetoed `359-O/Q/U` articles (two more
    than the baseline) and omits three loose veto-only blocks. Clause-level `(VETADO)`/revocation
    labels, dangling revoked labels, source punctuation remnants, final-article signatures/disclaimers
    (except the CLT annex), and incomplete title-case ECA heading names remain under the existing PLAN
    policy; they were not silently rewritten. A future deliberate real ingest will hash the corrected
    content normally; no re-embed was performed here. Existing database rows whose content hash is
    unchanged are outside this cache-only task: `UpdateChunkMetadata` does not rewrite `source_url`,
    so previously stored fallback URLs remain until the chunk changes or a separate metadata migration
    is approved. No database write was performed.
  - **Cache integrity:** before and after all dry runs, `sha256sum data/raw/*.htm` and
    `wc -c data/raw/*.htm` were captured under the approved external temporary root. Both
    `diff -u` comparisons printed no output and exited 0. Final unchanged values:

    | Cache | Bytes | SHA-256 |
    |---|---:|---|
    | `cc.htm` | 923,805 | `d275bd727479a6049475881ab595377fd97523a43d62bf3879511e3d5adcd7a1` |
    | `cdc.htm` | 170,672 | `850e5d6d5051cc43c25eb6f47a91cccf0f14ce0fbc2d65a6e96656241cf229e7` |
    | `cf.htm` | 1,847,715 | `3500db74f05147ae21c15428c2c38fd3c6272871fe1d94c905910d563bee6170` |
    | `clt.htm` | 1,532,358 | `7e1b9f94c12f8b18174bce9d332df272ea45dcbf29283cd3f4bbb863a72b48b2` |
    | `cp.htm` | 683,589 | `2fae4b7c77756986f6e785e37106d9d98c971f0ac012c10c7417e58d06724e5d` |
    | `eca.htm` | 534,570 | `ca55fe4f92ca9c0c24e8e6ad8c2afb3e4c751dfb02da74fef855f6d4c47302c1` |
    | `inquilinato.htm` | 97,424 | `3a5d4ffd818321995b99baf599bf78f4bf727427d8f1f2254d6ae5d8f5638ce4` |
    | `lgpd.htm` | 310,252 | `2371cfcbd50db00330b791369bb43ebac6a806f08ec0a139428185e5d529111a` |

  - **Isolation and cleanup:** no PostgreSQL inspection/connection/write, real ingest, provider/LLM
    call, embedding, full re-embed, eval, or automated test was performed. `docs/EVAL_LOG.md` was
    not changed. The agent did not open, inspect or print `.env` or secrets; the existing
    `make check` include printed no environment values. `backend/cmd/corpusinspect/` was removed
    before static checks; `test ! -e cmd/corpusinspect` exited 0. The external capture root
    `C:\Users\wakim\AppData\Local\Temp\opencode\all-laws-verification-20261129-a62e018` was removed
    after evidence was transcribed. No cache was deleted and no temporary repository artifact
    remains.
  - **Static verification after cleanup:** from `backend/`, through the explicit Git Bash
    executable and environment above:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

    No `go test`, `make test`, `make test-integration`, Vitest/Jest/Playwright, fixture, golden,
    fake or replacement assertion was created or run.
  - **Result:** PLAN §13 task 2.9 is complete. The checklist is now **16 complete, 25 open
    (41 total)** and the first unchecked task is **3.1 Embeddings client**. PLAN §4 records the
    parsed article counts; all historical backlog entries remain unchanged.
  - **Integration follow-up (2026-11-29):** at the user's request, `main` was fast-forwarded to
    this task's final commit and pushed. `phase-2/all-laws-verification` was then deleted locally
    and remotely; only `main` remains.

- **2026-11-29 — PLAN task 2.8 verification complete (`cmd/ingest --dry-run`):**
  - **Baseline and branch:** clean `main` and `origin/main` both pointed at
    `299b8a6bf9b1da8ed47625fbb9cb8ddd411db3eb`. From the repository root,
    `git switch -c phase-2/dry-run-verification main` created the requested branch
    from that base and exited 0. No merge or push to `main` was made during the
    task-branch verification.
  - **Source inspection and minimal CLI/report fix:** `backend/cmd/ingest/main.go`
    accepts `--law`, `--dry-run` and `--refetch`. The dry-run branch at
    `main.go:107-135` bypasses `config.Load`, `RequireDB`, `RequireLLM`, pgx pool
    setup and provider construction. `ingestLaw` reads through the fetcher,
    decodes, parses and chunks before the dry-run return at `main.go:216-219`;
    `existingChunks`, `EmbedWithUsage` and `persistLaw` are all after that return.
    `ChunkArticles` still computes its unused hash with the zero-valued dry-run
    model/dimensions, but the hash is neither printed nor persisted and no LLM
    configuration is required.
  - **Output contract corrected:** the former article-grouped listing printed
    one-based `i+1`, omitted `part`, showed only whole-article content and added an
    ellipsis after the preview. `printDryRun` now iterates the real `[]rag.Chunk`
    and prints `ordinal | article | part | path | preview(chunk.Content)`, using
    the chunk's zero-based `Ordinal`, actual `Part` and untruncated structural
    fields. `preview` collapses whitespace to keep one physical line, takes the
    first 120 runes of `Content` (not `EmbedText`) and adds no extra character.
    `printReport` now emits the single per-law line required by PLAN §6 step 8,
    with the slug and all seven counters; labels remain Portuguese per the repo's
    user-facing-text rule. The §6 text and example agree on one report line, so no
    report-format ambiguity required a decision outside the plan. The `--dry-run`
    help text now says it prints chunks rather than articles.
  - **Blocked-network environment:** all Go commands ran from
    `C:\Users\wakim\Projects\rag\backend` through
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc`. The process PATH
    contained the approved portable Go 1.27.4 and GNU Make 4.4.1 directories. The
    exact environment block was:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    export HTTP_PROXY=http://127.0.0.1:9 HTTPS_PROXY=http://127.0.0.1:9 ALL_PROXY=http://127.0.0.1:9
    export http_proxy=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 all_proxy=http://127.0.0.1:9
    export NO_PROXY= no_proxy=
    unset DATABASE_URL OPENCODE_API_KEY OPENCODE_BASE_URL EMBED_MODEL EMBED_DIMS EMBED_QUERY_INSTRUCTION CHAT_MODEL CONDENSE_MODEL HISTORY_TURNS TOP_K MIN_SCORE RETRIEVE_CANDIDATES RRF_K API_ADDR CORS_ALLOWED_ORIGINS LAWS_FILE LOG_LEVEL
    ```

    `go version` printed `go version go1.27.4 windows/amd64` and
    `make --version | head -n 1` printed `GNU Make 4.4.1`, both exit 0.
  - **Flags and required dry runs:** `go run ./cmd/ingest --help` exited 0 and
    listed `-dry-run`, `-law string` and `-refetch`. Each required command below
    used the environment above, omitted `--refetch`, and printed its explicit
    exit code:

    | Command | Observed relevant output | Exit code |
    |---|---|---:|
    | `go run ./cmd/ingest --law cdc --dry-run` | `INFO cache hit slug=cdc path=data\raw\cdc.htm`; `cdc: 118 artigos, 12 descartados, 118 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)`. | 0 |
    | `go run ./cmd/ingest --law eca --dry-run` | `INFO cache hit slug=eca path=data\raw\eca.htm`; `eca: 328 artigos, 1 descartados, 330 chunks, 0 embeddings, 0 inalterados, 0 removidos, 0 tokens (dry-run: nenhum embedding)`. | 0 |
    | `go run ./cmd/ingest --law cf --dry-run` | `INFO cache hit slug=cf path=data\raw\cf.htm`; then `normalize article label "Art. 18-A-ADCT" in cf` and `falha ao processar 1 de 1 leis: cf`. | 1 |

    Cache-hit logs plus `fetch.go:64-69` confirm every run returned before the
    download branch. The CF failure is the known parser/normalizer limitation
    assigned to task 2.9; it was not corrected or hidden here.
  - **Real ECA chunk lines:** the successful ECA run demonstrated a short article
    with `part = 0`, both split articles requested for manual inspection, one line
    per chunk, shared ordinals across parts, contiguous `1..n` parts, full paths
    and previews taken from chunk content:

    ```text
    0 | Art. 1 | 0 | Título I | Esta Lei dispõe sobre a proteção integral à criança e ao adolescente.
    58 | Art. 52 | 1 | Título II > Capítulo III > Seção III > Subseção IV | A adoção internacional observará o procedimento previsto nos arts. 165 a 170 desta Lei, com as seguintes adaptações: I -
    58 | Art. 52 | 2 | Título II > Capítulo III > Seção III > Subseção IV | A adoção internacional observará o procedimento previsto nos arts. 165 a 170 desta Lei, com as seguintes adaptações: § 8
    117 | Art. 101 | 1 | Parte Especial > Título II > Capítulo II | Verificada qualquer das hipóteses previstas no art. 98, a autoridade competente poderá determinar, dentre outras, as seguintes med
    117 | Art. 101 | 2 | Parte Especial > Título II > Capítulo II | Verificada qualquer das hipóteses previstas no art. 98, a autoridade competente poderá determinar, dentre outras, as seguintes med
    ```

    The first CDC chunk also began `0 | Art. 1 | 0 | Título I — Dos Direitos do
    Consumidor > Capítulo I — Disposições Gerais | O presente código...`, confirming
    the real zero-based chunk ordinal rather than the former one-based article
    index.
  - **Manual line/count inspection:** with `LC_ALL=C.UTF-8`, `locale charmap`
    printed `UTF-8`. `TMP_ROOT` was
    `/c/Users/wakim/AppData/Local/Temp/opencode/dry-run-verification-20261129-299b8a6`.
    The exact inspection commands below ran from `backend/` against the captured
    ECA stdout:

    ```bash
    grep -c -E "^[0-9]+ [|] " "$TMP_ROOT/eca.stdout"
    awk -F " [|] " "/^[0-9]+ [|] / && NF != 5 {n++} END {print n+0}" "$TMP_ROOT/eca.stdout"
    awk -F " [|] " "/^[0-9]+ [|] / {count[\$3]++} END {for (part in count) print \"part=\" part, \"chunks=\" count[part]}" "$TMP_ROOT/eca.stdout" | sort
    line=$(grep -F "| Art. 52 | 1 |" "$TMP_ROOT/eca.stdout")
    preview=${line#*|*|*|*|}
    printf "%s" "${preview# }" | wc -m
    ```

    Observed output was `330` chunk lines, `0` malformed five-field lines,
    `part=0 chunks=326`, `part=1 chunks=2`, `part=2 chunks=2`, and `120` preview
    characters for Art. 52 part 1. The same `wc -m` inspection measured 120 for
    Art. 52 part 2 and Art. 101 parts 1/2; short ECA Art. 1 measured 69. Thus the
    330 chunks exceed the 328 processed articles exactly because Arts. 52 and 101
    each have two parts. Only the content preview is truncated; ordinal, article,
    part and path are emitted in full.
  - **Cache integrity:** before and after all dry runs, the exact commands below
    captured all eight cache hashes/sizes under the approved external temporary
    root and compared them; both `diff -u` commands printed no output and exited
    0:

    ```bash
    sha256sum data/raw/*.htm > "$TMP_ROOT/cache.before"
    wc -c data/raw/*.htm > "$TMP_ROOT/sizes.before"
    sha256sum data/raw/*.htm > "$TMP_ROOT/cache.after"
    wc -c data/raw/*.htm > "$TMP_ROOT/sizes.after"
    diff -u "$TMP_ROOT/cache.before" "$TMP_ROOT/cache.after"
    diff -u "$TMP_ROOT/sizes.before" "$TMP_ROOT/sizes.after"
    ```

    Selected unchanged values were CDC 170,672
    bytes / `850e5d6d5051cc43c25eb6f47a91cccf0f14ce0fbc2d65a6e96656241cf229e7`,
    CF 1,847,715 bytes /
    `3500db74f05147ae21c15428c2c38fd3c6272871fe1d94c905910d563bee6170`, and ECA
    534,570 bytes /
    `ca55fe4f92ca9c0c24e8e6ad8c2afb3e4c751dfb02da74fef855f6d4c47302c1`.
    All eight cache hashes and sizes matched; no cache temporary file was found.
  - **Isolation and cleanup:** no Planalto/browser request, PostgreSQL inspection,
    database connection/write, LLM/provider call, embedding, full re-embed, eval,
    real ingest or automated test was performed. `docs/EVAL_LOG.md` was not
    changed. The agent did not open, inspect or print `.env` or any secret, and
    the dry runs never reached `config.Load`. `make check` retained its existing
    `../.env` include, but its observed output contained only `go vet ./...` and
    `go build ./...`. No `--refetch` was used and `backend/data/raw/` was not
    deleted. No inspector or test artifact was created. The external capture root
    `C:\Users\wakim\AppData\Local\Temp\opencode\dry-run-verification-20261129-299b8a6`
    was removed with `rm -rf "$TMP_ROOT"`; `test ! -e "$TMP_ROOT"` exited 0. A
    read-only `find internal -type f \( -name "*_test.go" -o -path "*/testdata/*" -o
    -name "*.golden" \) -print` printed no paths and exited 0.
  - **Static verification:** from `backend/`, through the explicit Git Bash
    executable and environment above:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output (0 bytes) | 0 |
    | `go vet ./...` | no output (0 bytes) | 0 |
    | `go build ./...` | no output (0 bytes) | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output (0 bytes) | 0 |

    No `go test`, `make test`, `make test-integration`, Vitest/Jest/Playwright,
    fixture, golden, fake or replacement assertion was created or run.
  - **Result:** PLAN §13 task 2.8 is complete. The checklist is now **15 complete,
    26 open (41 total)** and the first unchecked task is **2.9 All 8 laws**.
    Production changes are limited to the ingest CLI/report; parser, normalizer,
    fetcher, chunking, retrieval, `docs/EVAL_LOG.md`, dependencies, schema,
    prompts and infrastructure were untouched. All historical backlog entries
    were preserved.

- **2026-11-29 — PLAN task 2.7 verification complete (Chunker):**
  - **Baseline and branch:** clean `main` and `origin/main` both pointed at
    `2918e9021cfa3bd1427193105b102eefbd6fae67`. From the repository root,
    `git switch -c phase-2/chunker-verification main` created the requested branch
    from that base. No merge or push to `main` was made.
  - **Source inspection:** `backend/internal/rag/chunk.go` already satisfies the
    PLAN §6 step 5 contract, so no production code or chunking decision changed.
    `ChunkArticles` iterates articles and parts in source order, uses the
    zero-based article position as `Ordinal`, emits `Part = 0` for one-piece
    articles and contiguous `1..n` parts for split articles, and copies
    `Article`, `Path`, `Notes` and `SourceURL` to every part. `EmbedText` is built
    with the exact `fmt.Sprintf("%s (%s) > %s — %s: %s", ...)` format.
    `ContentHash` is SHA-256 over length-prefixed `embed_text`, `model` and
    `dims`, with unsigned 8-byte big-endian lengths. `splitArticle` keeps
    articles at or below 6,000 bytes whole, finds the caput before the first
    safe boundary, packs whole `§`/`Parágrafo único`/inciso/alínea units, prefixes
    every piece with exactly one caput, and leaves an oversized unit or an
    article with no safe boundary whole rather than cutting mid-unit.
    `cmd/ingest/main.go:206` supplies the configured model/dimensions in a real
    ingest. Its dry-run branch bypasses config, PostgreSQL and provider setup;
    dry-run hashes are neither printed nor persisted. The temporary inspector
    below supplied the planned model/dimensions through environment variables
    solely to print the production hash inputs and outputs.
  - **Blocked-network environment and cache:** all Go commands ran from
    `C:\Users\wakim\Projects\rag\backend` through
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc`. The process PATH
    contained `C:\Users\wakim\AppData\Local\Temp\opencode\gotoolchain\go\bin`
    and the GNU Make 4.4.1 WinGet package `bin` directory. The exact environment
    block was:

    ```bash
    export PATH="/c/Users/wakim/AppData/Local/Temp/opencode/gotoolchain/go/bin:/c/Users/wakim/AppData/Local/Microsoft/WinGet/Packages/ezwinports.make_Microsoft.Winget.Source_8wekyb3d8bbwe/bin:$PATH"
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
    export HTTP_PROXY=http://127.0.0.1:9 HTTPS_PROXY=http://127.0.0.1:9 ALL_PROXY=http://127.0.0.1:9
    export http_proxy=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 all_proxy=http://127.0.0.1:9
    export NO_PROXY= no_proxy=
    ```

    Dry runs additionally used `unset DATABASE_URL OPENCODE_API_KEY
    OPENCODE_BASE_URL`. Before and after verification, CDC, CF and ECA cache
    sizes/hashes were unchanged: CDC 170,672 bytes /
    `850e5d6d5051cc43c25eb6f47a91cccf0f14ce0fbc2d65a6e96656241cf229e7`;
    CF 1,847,715 bytes /
    `3500db74f05147ae21c15428c2c38fd3c6272871fe1d94c905910d563bee6170`;
    ECA 534,570 bytes /
    `ca55fe4f92ca9c0c24e8e6ad8c2afb3e4c751dfb02da74fef855f6d4c47302c1`.
    `sha256sum data/raw/cdc.htm data/raw/cf.htm data/raw/eca.htm` and
    `wc -c data/raw/cdc.htm data/raw/cf.htm data/raw/eca.htm` printed the same
    values before and after, exit 0. No `--refetch` was used and no cache was
    deleted.
  - **Required dry runs:** each command below used the environment above and
    printed its explicit exit code:

    | Command | Observed relevant output | Exit code |
    |---|---|---:|
    | `go run ./cmd/ingest --law cdc --dry-run` | `INFO cache hit slug=cdc path=data\raw\cdc.htm`; report: 118 processed articles, 12 dropped, 118 chunks, 0 embeddings, 0 unchanged, 0 deleted, 0 dry-run tokens. | 0 |
    | `go run ./cmd/ingest --law cf --dry-run` | `INFO cache hit slug=cf path=data\raw\cf.htm`; then `normalize article label "Art. 18-A-ADCT" in cf` and `falha ao processar 1 de 1 leis: cf`. The failure is in the parser/normalizer before chunking and belongs to another task; it was not corrected. | 1 |
    | `go run ./cmd/ingest --law eca --dry-run` | `INFO cache hit slug=eca path=data\raw\eca.htm`; report: 328 processed articles, 1 dropped, 330 chunks, 0 embeddings, 0 unchanged, 0 deleted, 0 dry-run tokens. | 0 |

    Cache-hit logs plus `fetch.go:64-69` confirm the download branch was not
    reached. ECA supplied the successful real long-article path after the CF
    parser limitation. The current dry-run article listing format is a 2.8
    concern and was not changed here.
  - **Temporary read-only inspector:** created `backend/cmd/chunkinspect/main.go`,
    which only read `data/laws.yaml` and existing raw caches, called the
    production decoder/parser/chunker, and printed observations. It contained
    no assertions, fixtures, fakes, test harness, network, database or provider
    I/O. `gofmt -w cmd/chunkinspect/main.go` exited 0. The exact summary command
    was `EMBED_MODEL=qwen3-embedding-8b EMBED_DIMS=1024 go run ./cmd/chunkinspect
    -mode summary`, exit 0. Selected output:

    ```text
    CONFIG model="qwen3-embedding-8b" dims=1024 target_bytes=6000
    SUMMARY law=cf parse_error="normalize article label \"Art. 18-A-ADCT\" in cf"
    SUMMARY law=cdc articles=118 chunks=118 split_articles=0 part_zero=118 oversized_unsplit=0 oversized_parts=0
    SUMMARY law=clt parse_error="duplicate (article, part) keys in clt: Art. 58-A, Art. 373-A, Art. 448-A, Art. 627-A, Art. 642-A (part 0)"
    SUMMARY law=cc articles=2018 chunks=2018 split_articles=0 part_zero=2018 oversized_unsplit=0 oversized_parts=0
    SUMMARY law=cp articles=414 chunks=414 split_articles=0 part_zero=414 oversized_unsplit=0 oversized_parts=0
    SUMMARY law=lgpd parse_error="duplicate (article, part) keys in lgpd: Art. 5 (part 0)"
    SPLIT law=eca article=Art. 52 ordinal=58 parts=2 part_numbers=[1 2] ordinals=[58 58] bytes=[5897 1930] runes=[5687 1860] over_target=[- -]
    SPLIT law=eca article=Art. 101 ordinal=117 parts=2 part_numbers=[1 2] ordinals=[117 117] bytes=[5744 581] runes=[5508 561] over_target=[- -]
    SUMMARY law=eca articles=328 chunks=330 split_articles=2 part_zero=326 oversized_unsplit=0 oversized_parts=0
    SUMMARY law=inquilinato articles=89 chunks=89 split_articles=0 part_zero=89 oversized_unsplit=0 oversized_parts=0
    ```

    The CLT/LGPD duplicate errors and the CF normalizer error are pre-existing
    parser issues outside 2.7. No historical count was substituted for a
    current failing parse.
  - **Real short and long examples:** the exact detail commands were
    `EMBED_MODEL=qwen3-embedding-8b EMBED_DIMS=1024 go run ./cmd/chunkinspect -mode detail -law cdc -article "Art. 6"`,
    `EMBED_MODEL=qwen3-embedding-8b EMBED_DIMS=1024 go run ./cmd/chunkinspect -mode detail -law eca -article "Art. 52"`, and
    `EMBED_MODEL=qwen3-embedding-8b EMBED_DIMS=1024 go run ./cmd/chunkinspect -mode detail -law eca -article "Art. 101"`; each exited 0. Selected fields:

    | Law / article | Ordinal | Part | Content bytes | Content runes | Caput count | First line after caput |
    |---|---:|---:|---:|---:|---|
    | CDC Art. 6 | 5 | 0 | 2,433 | 2,329 | 1 | `I - a proteção da vida...` |
    | ECA Art. 52 | 58 | 1 | 5,897 | 5,687 | 1 | `I - a pessoa ou casal estrangeiro...` |
    | ECA Art. 52 | 58 | 2 | 1,930 | 1,860 | 1 | `§ 8 o Antes de transitada em julgado...` |
    | ECA Art. 101 | 117 | 1 | 5,744 | 5,508 | 1 | `I - encaminhamento aos pais...` |
    | ECA Art. 101 | 117 | 2 | 581 | 561 | 1 | `§ 12. Terão acesso ao cadastro...` |

    Every ECA part has `caput_exact_prefix=true`, `caput_count=1`, the same
    article ordinal, and a contiguous part number. Reconstructing the ordered
    units after removing the repeated caput produced the same byte/rune counts
    and SHA-256 as the source after its caput: ECA Art. 52
    `e7c102ab2ec7d1bb38c0d2053ec939e4b004c0d4dd569dcd6f2be1c3117f9f96`
    (7,584 bytes / 7,314 runes) and ECA Art. 101
    `195a26aabc5e6d87630450df4cea38db1d3125494b6626a0c5ead073d8e866e3`
    (6,050 bytes / 5,798 runes). No unit was cut. All split parts were below
    6,000 bytes.
  - **Exact `embed_text` and hash examples:** the inspector printed the complete
    strings. A compact persisted short example was CDC Art. 61, ordinal 68,
    `part = 0`, 182 content bytes / 177 characters:

    ```text
    Código de Defesa do Consumidor (Lei 8.078/1990) (CDC) > Título II Das Infrações Penais — Art. 61: Constituem crimes contra as relações de consumo previstas neste código, sem prejuízo do disposto no Código Penal e leis especiais, as condutas tipificadas nos artigos seguintes.
    ```

    Its persisted `content_hash` was
    `bef20a222293e71876af5ac7ed0bc918a94e94101e22137e62674f18f9d5863f`.
    The complete current ECA Art. 101 part 2 string was:

    ```text
    ECA (Lei 8.069/1990) (ECA) > Parte Especial > Título II > Capítulo II — Art. 101: Verificada qualquer das hipóteses previstas no art. 98, a autoridade competente poderá determinar, dentre outras, as seguintes medidas:
    § 12. Terão acesso ao cadastro o Ministério Público, o Conselho Tutelar, o órgão gestor da Assistência Social e os Conselhos Municipais dos Direitos da Criança e do Adolescente e da Assistência Social, aos quais incumbe deliberar sobre a implementação de políticas públicas que permitam reduzir o número de crianças e adolescentes afastados do convívio familiar e abreviar o período de permanência em programa de acolhimento familiar ou institucional.
    ```

    Current hashes printed by the inspector were CDC Art. 6 part 0
    `07526979955e73f306dddda512b4043187242c5c7ba3d4d61c3305fe1a0a5c0a`,
    ECA Art. 52 parts 1/2
    `a4892273f8441d6937d65617e5931117f13955439000e2c0c8cf3ec16590da65` /
    `205b13ce46c8cc73d7fde540c145bdd47d8452466a683ecdbf549a9f4406dc64`,
    and ECA Art. 101 parts 1/2
    `3e01673959a65099470f8f7fccc2ce5dcf2ca16a77c3336c6769b4aa346cc93a` /
    `47cf2fea6b5a561127e8504c9d514a0d937a0ea06da1839575317553cdf49e8b`.
    For ECA Art. 101 part 2 the printed hash input lengths were `[667 18 4]`
    (`embed_text`, model, decimal dimensions), matching the length-prefixed
    hash contract.
  - **Read-only PostgreSQL evidence:** `rag-postgres-1` was initially stopped.
    It was started only to run `psql` `SELECT` inspections and stopped again;
    no ingest, DDL, DML, embedding or provider call was made. Persisted counts
    were CF 427, CDC 130, CLT 836, CC 956, CP 416, LGPD 80, ECA 330 and
    Inquilinato 91 chunks. These are historical rows from the earlier real
    ingest and were not forced to match the current parser/dry-run counts.
    Selected stored observations:
    - CDC Art. 61: `ordinal = 68`, `part = 0`, 182 bytes / 177 characters,
      `embedding_dims = 1024`, and the exact short `embed_text` above.
    - ECA Art. 101: `ordinal = 117`, parts `[1,2]`, 5,744/581 bytes and
      5,508/561 characters, one caput per part, `embedding_dims = 1024`. The
      stored path is the older, more verbose parser path; the stored
      `embed_text` exactly follows that stored path/article/content. Current
      inspector hashes therefore differ where current parser metadata differs.
    - CF Art. 5º: `ordinal = 4`, parts `[1,2,3]`, 5,905/5,953/2,683 bytes,
      one caput per part. The first unit after the repeated caput was inciso
      `I -`, alínea `a)`, and inciso `LXXI -`, respectively. Historical ECA
      Art. 52 also split before inciso `VI -`. These real rows cover the
      inciso/alínea boundary branches in addition to the current ECA `§`
      splits.
    - The only persisted contents above 6,000 bytes were CF Art. 250
      (`ordinal = 272`, `part = 0`, 11,182 bytes / 10,916 characters, 7 lines)
      and CLT Art. 922 (`ordinal = 835`, `part = 0`, 20,145 bytes / 19,356
      characters, 445 lines). A line scan found zero starts matching `§`,
      `Parágrafo único`, inciso or alínea in either. Both were correctly kept
      whole rather than cut mid-unit. Their hashes were
      `fe38701e7aa7692a68ec2de240b01299f5c793a087eba50e6f8963da0a0500c7` and
      `391894fa585c0cdf18a0ac2001188373b19b810bab82a0df5175e2cbb24c1a0d`.

    Exact database commands included:

    ```bash
    podman start rag-postgres-1
    podman inspect --format '{{.State.Status}} {{.State.Health.Status}}' rag-postgres-1
    podman exec rag-postgres-1 psql -U rag -d rag -v ON_ERROR_STOP=1 -P pager=off -c "SELECT l.slug, count(*) AS chunks FROM laws l JOIN chunks c ON c.law_id = l.id GROUP BY l.slug ORDER BY l.slug;"
    podman exec rag-postgres-1 psql -U rag -d rag -v ON_ERROR_STOP=1 -P pager=off -c "SELECT l.slug, c.article, c.ordinal, c.part, octet_length(c.content) AS content_bytes, length(c.content) AS content_chars, octet_length(c.embed_text) AS embed_bytes, c.content_hash FROM chunks c JOIN laws l ON l.id = c.law_id WHERE octet_length(c.content) > 6000 ORDER BY l.slug, c.ordinal, c.part;"
    podman exec rag-postgres-1 psql -U rag -d rag -v ON_ERROR_STOP=1 -P pager=off -c "WITH selected AS (SELECT l.slug, c.article, c.part, c.ordinal, c.content, split_part(c.content, chr(10), 1) AS caput FROM chunks c JOIN laws l ON l.id=c.law_id WHERE (l.slug='cf' AND c.article='Art. 5º') OR (l.slug='eca' AND c.article='Art. 52')) SELECT slug, article, ordinal, part, octet_length(content) AS content_bytes, length(content) AS content_chars, (length(content)-length(replace(content, caput, '')))/length(caput) AS caput_count, left(substring(content FROM strpos(content, chr(10))+1), 120) AS first_line_after_caput FROM selected ORDER BY slug, ordinal, part;"
    podman exec rag-postgres-1 psql -U rag -d rag -v ON_ERROR_STOP=1 -P pager=off -c "WITH selected AS (SELECT l.slug, c.article, c.part, c.ordinal, c.content FROM chunks c JOIN laws l ON l.id=c.law_id WHERE octet_length(c.content)>6000), lines AS (SELECT s.*, row_number() OVER (PARTITION BY s.slug ORDER BY n) AS line_no, left(line, 140) AS preview FROM selected s CROSS JOIN LATERAL regexp_split_to_table(s.content, E'\\n') WITH ORDINALITY AS t(line,n)) SELECT slug, article, part, ordinal, count(*) AS lines, count(*) FILTER (WHERE preview ~ '^§') AS paragraph_starts, count(*) FILTER (WHERE preview ~* '^parágrafo único') AS unique_paragraph_starts, count(*) FILTER (WHERE preview ~ '^[IVXLCDM]{1,6}[[:space:]]*[-–—]') AS inciso_starts, count(*) FILTER (WHERE preview ~ '^[a-z][)][[:space:]]') AS alinea_starts FROM lines GROUP BY slug, article, part, ordinal ORDER BY slug;"
    podman exec rag-postgres-1 psql -U rag -d rag -v ON_ERROR_STOP=1 -P pager=off -x -c "SELECT l.title, l.short_name, c.article, c.ordinal, c.part, c.path, octet_length(c.content) AS content_bytes, length(c.content) AS content_chars, c.content, c.embed_text, c.content_hash, vector_dims(c.embedding) AS embedding_dims FROM chunks c JOIN laws l ON l.id=c.law_id WHERE l.slug='cdc' AND c.article='Art. 61' AND c.part=0;"
    podman exec rag-postgres-1 psql -U rag -d rag -v ON_ERROR_STOP=1 -P pager=off -x -c "SELECT l.slug, c.article, c.ordinal, c.part, c.path, c.notes, c.source_url, octet_length(c.content) AS content_bytes, length(c.content) AS content_chars, octet_length(c.embed_text) AS embed_bytes, c.content, c.embed_text, c.content_hash, vector_dims(c.embedding) AS embedding_dims FROM chunks c JOIN laws l ON l.id=c.law_id WHERE l.slug='eca' AND c.article='Art. 101' AND c.part IN (1,2) ORDER BY c.part;"
    podman stop rag-postgres-1
    ```

    Focused `SELECT` queries also printed complete `content`, `embed_text`,
    `content_hash`, notes/source URL and `vector_dims(embedding)` for CDC
    Art. 6º/Art. 61 and ECA Art. 52/Art. 101; all exited 0. The container was
    observed `exited` after the final stop.
  - **Isolation and cleanup:** no Planalto/browser request, LLM/provider call,
    embedding, full re-embed, eval, real ingest, database write or automated
    test was performed. `docs/EVAL_LOG.md` was not changed. The agent did not
    open, inspect or print `.env` or any secret. After inspection,
    `backend/cmd/chunkinspect/` was removed; `test ! -e cmd/chunkinspect`
    printed `inspector_removed=0`, exit 0. The read-only search
    `find internal -type f \( -name "*_test.go" -o -path "*/testdata/*" -o
    -name "*.golden" \) -print` printed no paths, exit 0. Git status was clean
    before documentation edits, and cache hashes remained unchanged.
  - **Static verification after cleanup:** from `backend/`, through the explicit
    Git Bash executable and environment above, Go resolved to
    `go1.27.4 windows/amd64` and GNU Make to 4.4.1.

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

    No `go test`, `make test`, `make test-integration`, Vitest/Jest/Playwright,
    fixture, golden, fake or replacement assertion was created or run.
  - **Result:** PLAN §13 task 2.7 is complete. The checklist is now **14
    complete, 27 open (41 total)** and the first unchecked task is **2.8
    `cmd/ingest --dry-run`**. Only `docs/PLAN.md` and `docs/BACKLOG.md` changed;
    all historical backlog/audit entries were preserved. Chunking, embed text,
    hash semantics, parser behavior, retrieval, `docs/EVAL_LOG.md`, dependencies,
    schema, prompts and infrastructure were untouched.

- **2026-11-29 — PLAN task 2.4 verification complete (Decode + clean):**
  - **Baseline and branch:** the orchestrator had already integrated task 2.2, so clean `main` and
    `origin/main` both pointed at `54b36d4` (`docs(lawref): verify canonical article identifiers`). From the
    repository root, `git switch -c phase-2/decode-clean-verification main` created the requested
    branch from that updated base. The existing `phase-2/decode-clean` branch was inspected with
    read-only `git diff`/`git ls-tree` commands and was not checked out or changed. Every pre-existing
    branch was preserved; no merge was made. `Decode` is in `backend/internal/planalto/clean.go` in
    this tree; there is no `decode.go`.
  - **Required inputs:** `backend/data/raw/cdc.htm` and `lgpd.htm` existed before verification. Their
    observed sizes and SHA-256 values were CDC 170,672 bytes /
    `850e5d6d5051cc43c25eb6f47a91cccf0f14ce0fbc2d65a6e96656241cf229e7` and LGPD 310,252 bytes /
    `2371cfcbd50db00330b791369bb43ebac6a806f08ec0a139428185e5d529111a`.
  - **Source inspection:** `clean.go:14-19` decodes explicitly with
    `charmap.Windows1252.NewDecoder().Bytes` and wraps errors. `Blocks` delegates to
    `BlocksWithAnchors`, preserving the planned `[]string` contract. `BlocksWithAnchors` collects
    anchors before revocation removal, removes `strike`, `s`, `del` and every element whose
    case-folded `style` contains `line-through`, removes the Planalto header table, scripts and
    images, turns `<br>` into a space, walks `<p>` elements in document order, discards empty blocks
    and normalizes each block with NBSP replacement plus `strings.Fields`. `CleanText` joins the
    blocks with `\n`. `removeHeader` requires the Presidência phrase plus Casa Civil or a brasão,
    preserving unrelated tables. `cmd/ingest/main.go:190-202` consumes
    `Decode` → `BlocksWithAnchors` → `ParseWithAnchorsStats`; `parse.go:181-193` still sends every
    article label through `lawref.NormalizeArticle`. The dry-run branch at `main.go:107-135` bypasses
    config, PostgreSQL and provider setup. No contract gap or production-code change was found.
  - **Temporary read-only inspector:** created `backend/cmd/decodeinspect/main.go`, which only read
    the two real caches, called the production functions and printed observations. It contained no
    assertions, fixtures, fakes, test harness, network, database or provider I/O. From `backend/`,
    through `C:\Program Files\Git\bin\bash.exe --noprofile --norc`, with Go 1.27.4 and GNU Make 4.4.1
    supplied only in that process PATH, `gofmt -w cmd/decodeinspect/main.go` and
    `go run ./cmd/decodeinspect` each exited 0. Selected observed output:

    | Observation | CDC | LGPD |
    |---|---:|---:|
    | Raw bytes invalid as UTF-8 | yes | yes |
    | Decoded string valid UTF-8 | yes | yes |
    | Raw `E7 E3 6F` → decoded `ção` | offset 3654 → 3668 | offset 5333 → 5341 |
    | Source `<p>` / source-empty `<p>` | 551 / 3 | 677 / 16 |
    | Source DOM NBSP / cleaned NBSP | 3605 / 0 | 3401 / 0 |
    | Output blocks / anchored blocks | 547 / 547 | 517 / 517 |
    | Empty output blocks | 0 | 0 |
    | Clean newlines / block boundaries | 546 / 546 | 516 / 516 |
    | Anchored/text-only block mismatches | 0 | 0 |
    | Blocks with outer whitespace, newline, tab or double space | 0 | 0 |
    | Cleaned `Ã§`, `Ã£` or U+FFFD | 0 | 0 |
    | Cleaned `ç` / `ã` / `º` / `§` counts | 822 / 741 / 152 / 146 | 639 / 643 / 331 / 136 |

    Real accent examples included CDC `Dispõe sobre a proteção do consumidor e dá outras
    providências.`, `LEI Nº 8.078, DE 11 DE SETEMBRO DE 1990.` and `§ 1° Produto é qualquer bem...`;
    LGPD `Lei Geral de Proteção de Dados Pessoais (LGPD).`, `LEI Nº 13.709, DE 14 DE AGOSTO DE
    2018` and `§ 1º Consideram-se coletados no território nacional...`. The first cleaned blocks
    remained in source order: CDC starts with the law heading, Vigência/regulation links, ementa and
    enacting preamble; LGPD starts with the law heading, Texto compilado, Mensagem de veto,
    Vigência, title, enacting preamble and Capítulo I.
  - **Header, script and image evidence:** each source had two tables, one script and one image.
    The exact header-table text `Presidência da República Casa Civil Subchefia para Assuntos
    Jurídicos` (CDC) and `Presidência da República Secretaria-Geral Subchefia para Assuntos
    Jurídicos` (LGPD) was absent from cleaned text. The script sample and image alt text
    (`Brastra.gif (4376 bytes)` / `Brasão das Armas Nacionais da República Federativa do Brasil`)
    were also absent. LGPD still contains Presidência/Casa Civil phrases in body text; those are
    not the removed header table, whose exact text is absent.
  - **Revocation matrix and real-source evidence:**

    | Law | `<strike>` | `<s>` | `<del>` | `line-through` | Observed cleaned result |
    |---|---:|---:|---:|---|
    | CDC | 0 | 2 | 0 | 0 | The two `<s>` elements wrap only the ordinal in Art. 6 § 1º/§ 2º. Cleaned blocks are `§ 1 Em se tratando de produto industrial...` and `§ 2 O fornecedor deverá higienizar...`; the marked ordinal instances are removed. Other `º` characters in current text remain. |
    | LGPD | 74 | 0 | 0 | 98 | Unique struck and line-through samples were absent from cleaned text; see excerpts below. |

    LGPD struck examples absent from cleaned text included `II - a atividade de tratamento tenha
    por objetivo a oferta ou o fornecimento de bens ou serviços ou o tratamento de dados de
    indivíduos localizados no território nacional; ou (Redação dada pela Medida Provisória nº 869,
    de 2018)` and `b) acadêmicos; (Redação dada pela Medida Provisória nº 869, de 2018)`. LGPD
    line-through examples absent included the struck ementa `Dispõe sobre a proteção de dados
    pessoais e altera a Lei nº 12.965, de 23 de abril de 2014 (Marco Civil da Internet).`,
    `(Revogado pela Medida Provisória nº 869, de 2018)` and `VIII - encarregado: pessoa natural,
    indicada pelo controlador, que atua como canal de comunicação entre o controlador e os
    titulares e a autoridade nacional;`. Some struck strings also occur verbatim in current,
    non-struck paragraphs; browser DOM inspection confirmed those current duplicates, so a global
    exact-string search alone would be misleading. `<del>` is absent from both real sources; its
    removal selector was verified in source without creating a synthetic fixture.
  - **Blocked-network dry runs:** the exact program commands below ran from
    `C:\Users\wakim\Projects\rag\backend` through the explicit Git Bash executable. The session used
    `GOPROXY=off`, `GOSUMDB=off`, `GOTOOLCHAIN=local`, upper- and lowercase HTTP/HTTPS/ALL proxies
    set to `http://127.0.0.1:9`, and empty `NO_PROXY`/`no_proxy`. Go resolved to
    `go1.27.4 windows/amd64`; GNU Make resolved to 4.4.1.
    - `go run ./cmd/ingest --law cdc --dry-run` → exit 0. stderr:
      `INFO cache hit slug=cdc path=data\raw\cdc.htm`. The report observed **118 processed
      articles, 12 dropped, 118 chunks, 0 embeddings, 0 unchanged, 0 deleted and 0 dry-run
      tokens**. Canonical `[6] Art. 6` and `[46] Art. 49` printed the expected Título/Capítulo and
      Título/Capítulo/Seção paths, official source URLs and clean previews. CDC stdout/stderr scans
      found 0 `Ã§`/`Ã£` lines and 0 U+FFFD lines. These are the current observed counts; historical
      130-article entries were not forced.
    - `go run ./cmd/ingest --law lgpd --dry-run` → exit 1 after
      `INFO cache hit slug=lgpd path=data\raw\lgpd.htm`. The downstream parser duplicate guard
      reported `duplicate (article, part) keys in lgpd: Art. 5 (part 0)` and the CLI returned
      `falha ao processar 1 de 1 leis: lgpd`. This parser/CLI issue belongs to another task and was
      not corrected. Read-only browser inspection found the two source paragraphs at DOM indexes
      50 (zero-based; `Art. 5º Para os fins desta Lei, considera-se:`) and 571 (`Art. 5 7. (VETADO).`), neither
      containing revoked markup, confirming that the duplicate exists before article parsing. The
      direct production `Decode`/`Blocks` inspection above is the task-covered alternative for
      LGPD cleaning evidence; no parser count was invented or hidden.
    - Before/after `sha256sum data/raw/cdc.htm data/raw/lgpd.htm` files compared with
      `diff -u` → no output, exit 0; both hashes remained unchanged. Two inline capture wrappers
      failed before a complete paired run (first a no-match `grep` status after the successful CDC
      run, then shell quoting at parse time); a temporary Bash script produced the observations
      above. No program code was changed for either wrapper failure.
  - **Browser comparison:** the `browser` skill was loaded before the first browser call. Only the
    two official Planalto URLs from PLAN §4 were opened, read-only; no page was downloaded or saved.
    Browser DOM counts matched the caches (CDC 551 `<p>`, 2 `<s>`; LGPD 677 `<p>`, 74 `<strike>`,
    98 `line-through`; each with one script/image and the same header table). CDC Art. 6 caput and
    incisos, CDC Art. 49 caput/Parágrafo único, LGPD Art. 1 and LGPD Art. 7 current text matched the
    cleaned blocks. Captures of CDC Art. 6, its §1/§2 `<s>` ordinals, CDC Art. 49, LGPD Art. 7 and
    the LGPD struck `VIII - encarregado...` paragraph were inspected; the marked old text is visible
    in Planalto and absent from the corresponding cleaned content. Browser tabs were closed and no
    capture was copied into the repository or approved temporary root.
  - **Isolation:** cache-hit logs plus `fetch.go:64-69` confirm the dry runs returned before the
    download branch. No PostgreSQL, embedding, LLM provider, eval or other network call was made;
    the only network access was the permitted read-only Planalto browser inspection. The agent did
    not open, inspect or print `.env` or any secret. `make check` retained its existing internal
    `../.env` include, but its observed output contained only the check commands. No automated test,
    test-only fixture, golden, fake or replacement assertion was created or run.
  - **Cleanup:** removed `backend/cmd/decodeinspect/`, the external Bash script, captured
    stdout/stderr, hash logs and temporary roots. Observed `inspector_removed=true`,
    `external_script_removed=true`, no `decode-clean-verification-*` temporary root, no output from
    the `*_test.go`/`testdata`/`*.golden` search under `backend/internal/`, unchanged cache hashes
    and a clean Git status before documentation edits.
  - **Static verification after cleanup:** from `backend/`, through
    `C:\Program Files\Git\bin\bash.exe --noprofile --norc`, with the approved portable Go and GNU
    make directories prepended only to that process PATH and Go network access disabled with
    `GOPROXY=off`, `GOSUMDB=off`, `GOTOOLCHAIN=local` and unreachable proxies:

    | Command | Observed output | Exit code |
    |---|---|---:|
    | `gofmt -l .` | no output | 0 |
    | `go vet ./...` | no output | 0 |
    | `go build ./...` | no output | 0 |
    | `make check` | `go vet ./...`, `go build ./...` | 0 |
    | `git diff --check` | no output | 0 |

  - **Result:** PLAN §13 task 2.4 is complete. The checklist is now **13 complete, 28 open (41
    total)** and the first unchecked task is **2.7 Chunker**. Only `docs/PLAN.md` and
    `docs/BACKLOG.md` changed; all historical backlog/audit entries were preserved. Task 2.7, 2.8,
    the LGPD parser duplicate, chunking, retrieval, `docs/EVAL_LOG.md`, dependencies, schema,
    prompts and infrastructure were untouched.

- **2026-11-29 — PLAN task 2.2 verification complete (Canonical article ids; no commit):**
  - **Baseline and branch:** clean `main` and `origin/main` both pointed at
    `32b2171ac4409091c05eeb06c3cb6edbf5ae97f2`. From the repository root,
    `git switch -c phase-2/lawref-verification main` created the requested branch.
    The existing `phase-2/lawref` branch was inspected without checkout or changes;
    `git diff --exit-code main phase-2/lawref -- backend/internal/lawref/lawref.go`
    exited 0, confirming that its `lawref.go` implementation is already the one on
    `main`. Every pre-existing branch was preserved. No commit, merge or push was made.
  - **Source inspection:** `backend/internal/lawref/lawref.go` implements the PLAN §4
    number pattern `\d{1,3}(?:\.\d{3})*`, removes thousands dots, accepts the optional
    `º`/`o`/`°` marker and letter suffix, and uppercases the suffix. `ArticleNumber`
    accepts only canonical `Art. {digits}` / `Art. {digits}-{UPPERCASE}` identifiers,
    converts the numeric part with `strconv.Atoi`, and returns the suffix separately;
    malformed or overflowing identifiers return `(0, "")`. In `parse.go:181-193`, the
    parser builds the raw article label and stores the result of
    `lawref.NormalizeArticle` in `Article.Article`. No contract gap was found, so no
    production code changed.
  - **Temporary read-only function inspector:** created
    `backend/cmd/lawrefinspect/main.go`, containing only a list of inputs and print
    calls to `NormalizeArticle` / `ArticleNumber` (no assertions, fixtures, fakes or
    I/O). From `backend/`, through `C:\Program Files\Git\bin\bash.exe --noprofile
    --norc`, `gofmt -w cmd/lawrefinspect/main.go` exited 0 and
    `go run ./cmd/lawrefinspect` exited 0. Observed stdout:

    | Input | `NormalizeArticle` | `ArticleNumber(normalized)` |
    |---|---|---|
    | `Art. 1º` | `Art. 1` | `(1, "")` |
    | `Art. 1o` | `Art. 1` | `(1, "")` |
    | `Art. 1°` | `Art. 1` | `(1, "")` |
    | `Art. 10.` | `Art. 10` | `(10, "")` |
    | `Art. 1.000` | `Art. 1000` | `(1000, "")` |
    | `Art. 7º-A` | `Art. 7-A` | `(7, "A")` |
    | `art. 7` | `Art. 7` | `(7, "")` |
    | `artigo 49` | `Art. 49` | `(49, "")` |
    | `art. 59-a` | `Art. 59-A` | `(59, "A")` |
    | `Art. 2.046` | `Art. 2046` | `(2046, "")` |
    | `Art. 125-ADCT` | `Art. 125-ADCT` | `(125, "ADCT")` |

    Direct canonical-input calls also printed `Art. 1000 → (1000, "")`,
    `Art. 7-A → (7, "A")`, and `Art. 59-A → (59, "A")`.
  - **Cached parser/dry-run evidence:** all eight required files existed under
    `backend/data/raw/` (`cf`, `cdc`, `clt`, `cc`, `cp`, `lgpd`, `eca`, `inquilinato`);
    `sha256sum data/raw/*.htm` counted 8 files. The exact ingest invocations below ran
    from `backend/` without `--refetch`, with stdout/stderr captured under the approved
    temporary root `C:\Users\wakim\AppData\Local\Temp\opencode\lawref-verification-20261129-32b2171`:
    - `go run ./cmd/ingest --law cdc --dry-run` → exit 0. stderr printed
      `INFO cache hit slug=cdc path=data\raw\cdc.htm`. Selected parsed output was
      `[1] Art. 1` (source fragment `Art. 1°`), `[10] Art. 10`, `[40] Art. 42-A`, and
      `[46] Art. 49`, each with a hierarchy path, source URL and content preview. The
      report printed 118 processed articles, 12 dropped, 118 chunks, 0 embeddings,
      0 unchanged, 0 deleted, and `0 (dry-run: nenhum embedding)` tokens.
    - `go run ./cmd/ingest --law cc --dry-run` → exit 0. stderr printed
      `INFO cache hit slug=cc path=data\raw\cc.htm`. `[955] Art. 1000` retained the
      source-facing fragment `Art. 1.000`, with path, source URL and content preview.
      The report printed 2018 processed articles, 63 dropped, 2018 chunks, 0 embeddings,
      0 unchanged, 0 deleted, and zero dry-run tokens.
    - `go run ./cmd/ingest --law clt --dry-run` → exit 1 after a cache hit. The existing
      duplicate guard reported `duplicate (article, part) keys in clt: Art. 58-A,
      Art. 373-A, Art. 448-A, Art. 627-A, Art. 642-A (part 0)`. This parser/ingest
      limitation is outside task 2.2 and was not fixed or hidden. As the PLAN permits,
      the direct function inspection above and the successful CDC/CC parsed output
      provide the alternative read-only evidence. A cache-only source observation,
      `grep -a -o -E "Art\. 59-[Aa]" data/raw/clt.htm | head -n 10`, printed
      `Art. 59-A` and exited 0; the inspector independently observed its canonical
      split as `(59, "A")`.
    - Before/after `sha256sum data/raw/*.htm` files compared with
      `diff -u "$TMP/cache.before" "$TMP/cache.after"` → no diff, exit 0. The unchanged
      selected hashes were CDC
      `850e5d6d5051cc43c25eb6f47a91cccf0f14ce0fbc2d65a6e96656241cf229e7`, CLT
      `7e1b9f94c12f8b18174bce9d332df272ea45dcbf29283cd3f4bbb863a72b48b2`, and CC
      `d275bd727479a6049475881ab595377fd97523a43d62bf3879511e3d5adcd7a1`.
  - **Isolation:** Go 1.27.4 and GNU Make 4.4.1 were resolved from the two approved local
    directories, prepended only to the command-session PATH. `GOPROXY=off`,
    `GOSUMDB=off`, `GOTOOLCHAIN=local`, HTTP/HTTPS/ALL proxy variables (upper- and
    lowercase) pointed at `http://127.0.0.1:9`, and `NO_PROXY`/`no_proxy` were empty.
    The dry-run branch bypasses config, PostgreSQL and provider setup; no network,
    database, embedding, provider or eval call was made. The agent never opened,
    inspected or printed `.env` or any secret. `make check` used the existing Makefile,
    whose `-include ../.env` loads configuration internally; its observed output
    contained only `go vet ./...` and `go build ./...`, with no environment values.
  - **Cleanup:** removed `backend/cmd/lawrefinspect/` before static checks;
    `inspector_removed=true`. The external temporary script, captured stdout/stderr and
    hash logs were also removed before the final checks. No inspector, fixture, test,
    golden, fake or other temporary repository artifact remains.
  - **Static verification after cleanup:** the following commands ran from `backend/`
    through the explicit Git Bash executable with the session environment above:
    `gofmt -l .` → no output, exit 0; `go vet ./...` → no output, exit 0;
    `go build ./...` → no output, exit 0; `make check` → printed `go vet ./...` and
    `go build ./...`, exit 0; `git diff --check` → no output, exit 0. No automated test
    command was run. An initial PowerShell-embedded Bash wrapper failed at shell parsing
    (exit 1) before executing any verification; rerunning the same observations from a
    temporary Bash script produced the results recorded above.
  - **Result:** PLAN §13 task 2.2 is complete. The checklist is now **12 complete,
    29 open (41 total)** and the first unchecked task is **2.4 Decode + clean**.
    Only `docs/PLAN.md` and `docs/BACKLOG.md` changed; all historical backlog/audit
    entries were preserved. Task 2.8, the CLT duplicate issue, parser counts, retrieval,
    `docs/EVAL_LOG.md`, dependencies, schema, prompts and infrastructure were untouched.

- **2026-11-28 — Automated-test retirement and full checkbox reassessment (no commit):**
  - **Policy change:** automated tests and test-only artifacts are no longer allowed. Removed all 12
    Go `*_test.go` files, all 16 Planalto fixtures/prompt goldens, the test-only
    `internal/llm/fake.go`, the `test`/`test-integration` Makefile targets, the `go test` step from
    `check`, the obsolete fixture rule in `.gitattributes`, and the orphan `*.test` rule in `.gitignore`.
    `check` is now `gofmt`, `go vet`, and `go build` only. `AGENTS.md` and PLAN §14 require static
    checks, cache-only dry runs, real
    infrastructure, manual API/browser inspection, and retrieval eval instead.
  - **Preserved:** `backend/data/raw/`, `backend/data/laws.yaml`, `backend/eval/questions.yaml`,
    `cmd/eval`, and `docs/EVAL_LOG.md`. No schema, migration, API, Compose, `.env`, dependency, or
    ingestion/retrieval behavior changed. Every pre-existing historical backlog/audit entry remains
    unchanged; references there to the former test policy are history, not current instructions.
  - **Reassessment rule:** a completed checkbox stays complete only when documented non-automated
    evidence covers the current Verify contract. Code existence or a removed test alone is not proof.
    All 19 previously completed checkboxes were reviewed; the 22 previously open tasks remain open.

    | Task | Decision | Documented evidence or gap |
    |---|---|---|
    | 1.1 | Keep complete | P1.1 records healthy Podman startup and psql confirmation of pgvector 0.8.7. |
    | 1.2 | Keep complete | P1.2/PLAN §2 record the pinned sqlc and goose version checks. |
    | 1.3 | **Reopen** | Removed config tests were the only direct evidence for defaults, every override, invalid values, validation boundaries, and `RequireDB`/`RequireLLM` errors. P1.5's `.env` check covers only one variable and is not equivalent. |
    | 1.4 | Keep complete | P1.4 records goose, psql schema/index checks, sqlc generation, build/vet, HNSW `EXPLAIN`, and FTS smoke output. |
    | 1.5 | Keep complete | P1.5 records GNU make infrastructure targets, `make check`, and environment loading; only its retired test-target requirement changed. |
    | 2.1 | Keep complete | All-eight-law dry runs and the full real ingest exercise `LoadLaws` on the repository catalog; P2.1 also records independent review of validation paths. |
    | 2.2 | **Reopen** | The removed table was the only direct evidence for every §4 normalization shape and `ArticleNumber` suffix/result. Corpus runs are not documented as a shape-by-shape manual check. |
    | 2.3 | Keep complete | P2.3 records real sequential downloads plus two blocked-network CDC dry runs with cache-hit logs and unchanged cache hashes; retry/UA branches were reviewed. |
    | 2.4 | **Reopen** | P2.2/P2.4 do not document a complete manual equivalent for both CDC and LGPD, every `<strike>`/`<s>`/`<del>`/`line-through` marker, and the required browser comparison. The removed fixture test cannot substitute for that evidence. |
    | 2.5 | Keep complete as retired | Historical manual byte/slice verification is recorded in P2.5. The current PLAN item now records completed removal of all test-only fixtures; it does not require replacements. |
    | 2.6 | Keep complete | P2.3/P2.6/P3.2 record all-eight-law dry runs, full ingest, source/duplicate-guard review, and independent review of parser rules. Fixture execution is no longer required. |
    | 2.7 | **Reopen** | Real ingest proves general splitting, but the removed tests were the only direct evidence for the 15,000-character boundary case and exact `embed_text` format. No equivalent manual observation is documented. |
    | 3.3 | Keep complete | P3.2 records two full real ingests, 3,266 then 0 embeddings, matching SQL counts, and unchanged ids/hashes/vectors. |
    | 4.3 | Keep complete | The real baseline run and metrics are preserved in `docs/EVAL_LOG.md`. |
    | 5.1 | **Reopen** | Removed `httptest` cases were the only direct evidence for allowed/disallowed CORS preflights, `/health`, `/api/laws`, and injected route dispatch. P5.1's real `/api/ask` smoke does not cover those checks. |
    | 5.2 | **Reopen** | Completion evidence for `/api/search` was exclusively fake-backed `httptest` coverage. |
    | 5.3 | **Reopen** | Completion evidence for exact prompt construction was exclusively the removed golden files. |
    | 5.4 | **Reopen** | Removed recorded-stream/fake cases were the only direct evidence for the full client contract. P5.1's real smoke covers streaming and headers but not `Complete` or the full usage/reasoning cases. |
    | 5.5 | **Reopen** | P5.1 records real SSE ordering and failure behavior, but not manual evidence of all seven `sources` fields, `meta.standalone_question`, or exact framing with an escaped newline. The removed fake-backed handler test cannot substitute for those observations. |

  - **Result:** 10 checkboxes remain complete and 31 are open. Reopened: 1.3, 2.2, 2.4, 2.7, 5.1,
    5.2, 5.3, 5.4, and 5.5. The new first unchecked task is **1.3 Config loader**. Previously open
    tasks 2.8, 2.9, 3.1, 3.2, 4.1, 4.2, 4.4–4.7, 5.6–5.8, 6.1–6.4, 7.1–7.3, 8.1, and 8.2 remain open;
    their Verify text now uses static/manual/eval/infrastructure checks without automated tests.
  - **Verification (2026-11-28):** commands ran from `backend/` through the explicit Git Bash executable,
    with portable Go 1.27.4 and GNU make 4.4.1 supplied only in that process's PATH. No automated test
    command was run. Exact command output (the `exit_code` lines were printed immediately after each
    command):
    - `gofmt -l .` → `exit_code=0` (no formatter output).
    - `go vet ./...` → `exit_code=0` (no vet output).
    - `go build ./...` → `exit_code=0` (no build output).
    - `make check` → `go vet ./...`, `go build ./...`, `exit_code=0`.
    - `git diff --check` → `exit_code=0` (no whitespace-error output).
    - Read-only artifact search: `find backend/internal -type f \( -name "*_test.go" -o -path
      "*/testdata/*" -o -name "*.golden" \) -print` → no path output; `exit_code=0`.
- **2026-11-28 — PLAN task 2.7 complete (Chunker):** The existing chunker already
  implemented PLAN §6 step 5, so no runtime algorithm or call site changed. After
  explicit approval, PLAN §13 now names `ChunkArticles(articles []Article, law Law,
  model string, dims int) []Chunk`: Go types and functions cannot both be named
  `Chunk`, and the §5 hash requires model and dimensions. `type Chunk`, every field,
  the caput repetition, ordinal/part semantics, source metadata, exact `embed_text`
  and length-prefixed SHA-256 behavior remain intact.
  - **Tests:** added only the three requested deterministic cases: one short article
    yields one `part = 0` chunk; a 15,000-character synthetic article splits on `§`
    boundaries into parts `1..n`, each starting with exactly one caput and staying
    at or below 6,000 bytes; the embedding context string matches the exact format.
    No parser fixture or invented legal text was added.
  - **Verification:** Go 1.27.4 and GNU Make 4.4.1 from Git Bash, supplied only
    through the session PATH: `go test ./internal/rag/` passed;
    `make check` passed `gofmt`, `go vet ./...`, `go test ./...` and
    `go build ./...`; `git diff --check` produced no output. No Planalto, PostgreSQL,
    LLM, embedding, full ingest, dry-run or eval call was made.
  - **Independent review:** PASS — no findings. The read-only review confirmed the
    three required cases, preserved chunk fields and hash semantics, production
    call-site compatibility, scope and historical backlog entries.
  - **Next task:** 2.8 `cmd/ingest --dry-run`. Parser, lawref, decode/clean, fetch,
    dependencies, Compose, `.env`, migrations, Makefile and API contracts were not
    changed.
- **2026-11-28 — PLAN task 2.6 complete (Parser):** Replaced the legacy
  newline-string parser entry point with `Parse(blocks []string, law Law)
  ([]Article, error)` and added `Ordinal` to `Article`. The parser normalizes
  blocks before matching, tracks and clears the six hierarchy levels, accepts
  an uppercase heading name in the next block, normalizes article labels through
  `lawref.NormalizeArticle`, keeps article bodies together, extracts notes with
  newline separators, drops wholly vetoed/revoked articles, preserves quoted
  blocks and CF `-ADCT` articles, and rejects duplicate article keys.
  - **Source anchors:** the text-only `[]string` contract cannot retain HTML
    anchors. After explicit approval, `BlocksWithAnchors` now returns
    `Block{Text, Anchors}` and `ParseWithAnchors` consumes it; `Blocks` and
    `Parse` remain available with textual-fragment fallback. Fragments retain
    the source-facing label (`Art. 1.000`) while stored ids stay canonical
    (`Art. 1000`). Ingest uses the anchored path. PLAN §6 was updated with this
    decision.
  - **Dropped articles and CLT preamble:** `ParseWithAnchorsStats` preserves the
    required public signatures while returning the dropped count used by the
    ingest report. After explicit approval, the CLT enacting-decree preamble is
    excluded before parsing, eliminating noncanonical `(Decreto-Lei)` labels;
    excerpts without both CLT document headings are unchanged.
  - **Fixtures and coverage:** existing real CDC, LGPD, CLT, CC and CF fixtures
    cover Art. 49 content/path, Art. 59-A, Art. 1000, Parágrafo único, incisos,
    alíneas, notes, quoted text, ADCT, duplicates and both source-link forms.
    User-approved byte-exact cache excerpts add `cdc_art_54_e.htm` (440 bytes,
    wholly vetoed), `clt_art_235_h.htm` (459 bytes, wholly revoked) and
    `clt_preamble.htm` (4,813 bytes, enacting decree through the CLT heading).
  - **Verification:** Go 1.27.4 and GNU Make 4.4.1 from Git Bash, supplied only
    through the session PATH: `go test ./internal/planalto/` passed;
    `make check` passed `gofmt`, `go vet ./...`, `go test ./...` and
    `go build ./...`; `git diff --check` produced no output. Tests make no
    network, database, LLM or embedding calls; no ingest or eval was run.
  - **Independent review:** PASS — the first review's source-label fragment,
    dropped-count reporting, canonical CLT id, direct text-only fallback test and
    stale-comment findings were resolved; re-review found no remaining issues.
  - **Next task:** 2.7 Chunker. No chunking, retrieval, evaluation, dependency,
    schema, prompt, embedding, Compose, `.env`, migration or Makefile change
    was made.
- **2026-11-28 — PLAN task 2.5 complete (Real fixtures):** Added seven
  raw Windows-1252 fixtures while preserving `decode_clean.htm`:
  `cdc_arts_1_7.htm` (15,421 bytes), `cdc_art_49.htm` (1,913),
  `lgpd_art_7.htm` (10,328), `clt_art_59_a.htm` (7,779),
  `cc_art_1000.htm` (1,121), `cf_arts_249_250_adct_1.htm` (14,361) and
  `cdc_art_110_quoted.htm` (480).
  - **Coverage and bytes:** each file is a contiguous slice copied directly
    from its cached source, with the required articles, headings, quoted block
    and LGPD revocation markers verified programmatically. All are below
    20,000 bytes. `file` reported non-UTF-8 encodings; hex dumps show `E7` for
    `ç` and zero `C3 A7` sequences. The source-cache SHA-256 values remained
    unchanged.
  - **Verification:** Go 1.27.4 and GNU Make 4.4.1 from Git Bash, supplied only
    through the session PATH: `go test ./internal/planalto/`, `make check` and
    `git diff --check` passed. No parser tests or implementation were added;
    no Planalto, PostgreSQL, LLM, embedding, ingest or eval call was made.
  - **Independent review:** PASS — no findings. The read-only review confirmed
    scope, fixture coverage, exact cache slices, sizes, Windows-1252 bytes,
    binary attributes and preservation of historical backlog entries.
  - **Next task:** 2.6 Parser. Parser, lawref, decode/clean, chunking, retrieval,
    evaluation, fetch, dependencies, Compose, `.env`, migrations and Makefile
    were not changed.
- **2026-11-28 — PLAN task 2.4 complete (Decode + clean):** Consolidated
  `Decode` and the new `Blocks` contract in `internal/planalto/clean.go`, keeping
  `CleanText` as a thin newline-joined wrapper. `cmd/ingest` now consumes `Blocks`
  and joins them only at the unchanged parser boundary. Added a 728-byte
  Windows-1252 fixture with the literal `E7 E3 6F` bytes for `ção`, plus deterministic
  tests for accents, `<strike>`, `<s>`, `<del>`, inline `line-through`, header table,
  scripts, images, NBSP/whitespace normalization, empty blocks and document order.
  - **Verification:** Go 1.27.4 and GNU Make 4.4.1 from Git Bash, supplied only
    through the session PATH: `go test ./internal/planalto/`, `make check` and
    `git diff --check` passed. Tests make no network or provider calls. A manual
    `go run ./cmd/ingest --law cdc --dry-run` with unreachable HTTP/HTTPS/ALL
    proxies and `GOPROXY=off` logged a cache hit, printed 130 article labels and
    130 chunks with zero embeddings/tokens, and left the cache SHA-256 unchanged
    (`850e5d6d5051cc43c25eb6f47a91cccf0f14ce0fbc2d65a6e96656241cf229e7`).
  - **Independent review:** PASS — no findings. Static/read-only review; no tests,
    ingest/eval, network, provider or database calls were run.
  - **Next task:** 2.5 Real fixtures. Parser, lawref, chunking, retrieval,
    evaluation, fetch, dependencies, Compose, `.env`, migrations and Makefile were
    not changed; no full ingest, eval or embedding call was made.
- **2026-11-28 — PLAN §13 checklist status audit:** Rechecked all 41 task
  checkboxes against the current contracts, tests and recorded evidence. No
  additional unchecked task satisfies every current Verify requirement, so no
  PLAN checkbox changed: 15 are complete and 26 remain.
  - **Partial implementations (11):** 2.4, 2.6–2.9, 3.1–3.2, 4.1–4.2, 5.6 and
    8.1. These have code or manual evidence but still miss required APIs,
    fixtures, unit/integration tests, output contracts or evaluation steps.
  - **Not started (15):** 2.5, 4.4–4.7, 5.7–5.8, 6.1–6.4, 7.1–7.3 and 8.2.
  - **Current dry-run evidence:** all eight laws parse from cache with proxies
    blocked (CF 411, CDC 130, CLT 836, CC 956, CP 416, LGPD 79, ECA 328,
    Inquilinato 91 articles), but this does not satisfy 2.9: the CC output ends at
    `Art. 1337` instead of `Art. 2046`, and 11 standalone `(VETADO)` contents
    remain across the dry runs. The PLAN §4 parsed-count column is also absent.
  - **Verification:** three independent read-only phase audits, cache-only dry
    runs for all eight laws, and a checkbox count check. No code, dependency,
    database, provider or infrastructure change was made.
  - **Independent review:** PASS — no additional task is safe to tick.
  - **Next task:** 2.4 Decode + clean.
- **2026-11-28 — PLAN task 2.3 complete (Fetcher with cache):** Reconciled
  `internal/planalto/fetch.go` with the four-field exported `Fetcher` contract and
  kept the existing 60 s request timeout, desktop Chrome User-Agent, sequential
  delay and three-attempt reset/5xx retry policy. Cache hits now log the slug and
  path; `cmd/ingest` explicitly configures the 2 s production delay. Added
  deterministic `httptest.Server` tests for cache hit without a request, retry
  after a 500, configured User-Agent and `--refetch`; the retry test also proves
  cache creation in a nested temporary directory.
  - **Verification:** Go 1.27.4 and GNU Make 4.4.1 from Git Bash, supplied only
    through the session PATH: `go test -v ./internal/planalto/`, `make check` and
    `git diff --check` passed. No Planalto, PostgreSQL, LLM, ingest or eval call
    was made by the tests. Two manual `go run ./cmd/ingest --law cdc --dry-run`
    runs with unreachable proxies both logged `INFO cache hit`, printed 130
    articles/chunks and zero embeddings/tokens, and left the cache SHA-256
    unchanged. `backend/data/raw/cdc.htm` already existed before the task
    (170,672 bytes), so no manual download was needed.
  - **Independent review:** PASS — no findings.
  - **Next task:** 2.4 Decode + clean. Parser, decode/clean, lawref, chunking,
    retrieval, embeddings, evaluation, dependencies and infrastructure were not
    changed.
- **2026-11-28 — PLAN task 2.2 complete (Canonical article ids):** Added
  `internal/lawref/lawref.go` with `NormalizeArticle` and `ArticleNumber`. Article
  labels use the PLAN §4 number pattern, remove ordinal markers and thousands
  separators, and uppercase letter suffixes; canonical identifiers split into an
  integer and suffix for sorting and range checks. Invalid inputs return empty
  values, as confirmed for this task. Table-driven tests cover every PLAN §4
  normalization example and canonical numbers with and without suffixes,
  including `ADCT`.
  - **Verification:** Go 1.27.4 and GNU Make 4.4.1 from Git Bash, with both tools
    supplied only through the session PATH: `go test ./internal/lawref/`,
    `make check` and `git diff --check` all passed. No Planalto, PostgreSQL, LLM,
    ingest or eval call was made.
  - **Independent review:** PASS — no findings.
  - **Next task:** 2.3 Fetcher with cache. No parser, ingest, chunking, retrieval,
    embedding, evaluation, call site, dependency or infrastructure file changed.
- **2026-11-28 — PLAN task 2.1 complete (`laws.yaml` + loader):** Consolidated the historical
  `catalog.go` implementation into `internal/planalto/laws.go`. `Law` now includes YAML-tagged aliases,
  and `LoadLaws` rejects duplicate slugs, missing or whitespace-only required fields, missing/empty alias
  lists and blank alias entries. `data/laws.yaml` contains exactly the eight PLAN §4 laws with their
  planned titles and URLs plus lowercase aliases. The ingest call site now uses `LoadLaws`; no other
  ingestion behavior changed. Added a small YAML fixture and unit tests for valid loading with aliases,
  duplicate slugs, every required field, invalid YAML and missing files, plus a repository-catalog
  contract test.
  - **Verification:** Go 1.27.4 and GNU Make 4.4.1 from Git Bash, with both tools supplied only through
    the session PATH: `go test ./internal/planalto/`, the repository-catalog test,
    `make check` and `git diff --check` all passed. No Planalto, PostgreSQL, LLM, ingest or eval call
    was made.
  - **Independent review:** PASS — no findings.
  - **Next task:** 2.2 Canonical article ids. No tasks 2.2–2.9, infrastructure, dependencies,
    migrations, Compose or `.env` files were changed.
- **2026-11-28 — PLAN task 1.5 complete (Makefile):** Reconciled the existing backend Makefile
  with `AGENTS.md` → Commands. `db-up` now runs the exact Compose command without restricting the
  service, and `api` runs without forwarding `ARGS`; ingest and eval retain `ARGS` support. The
  Makefile continues to include `../.env`, export backend configuration variables and fail `check`
  when `gofmt -l .` reports files. No machine-specific toolchain or make path was added.
  - **Verification:** GNU make 4.4.1 installed locally with winget. From Git Bash, with portable Go
    1.27.4 and the local make link supplied only through the session PATH,
    `make db-up migrate sqlc test` and `make check` exited 0. Goose reported
    `no migrations to run. current version: 2`;
    sqlc left `internal/store` unchanged; `gofmt -l .` was empty; `git diff --check` exited 0.
    An environment-only check, with `DATABASE_URL` first unset, confirmed that make loaded and
    exported it from `../.env` without printing the value. Dry runs confirmed all targets and
    ingest/eval `ARGS` forwarding; no ingest, eval or real-provider command was executed.
  - **Independent review:** PASS — no findings.
  - **Next task:** 2.1 `laws.yaml` + loader. No Compose, `.env`, migration, dependency or
    infrastructure decision changed.
- **2026-11-28 — PLAN task 1.4 complete (Migration + sqlc):** Reconciled the
  applied schema with PLAN §5 without editing `00001_init.sql`. The new
  `00002_reconcile_schema.sql` adds `laws.aliases` with the planned empty-array
  default and adds `chunks.source_url`, backfilling all 3,266 existing rows from
  their law's recorded URL before enforcing `NOT NULL`. `rag.Chunk` and ingest
  now carry the parsed source URL into `UpsertChunk`; no embedding text, hash,
  chunking rule or stored vector changed, and no re-embedding was run.
  `laws.sql` and `chunks.sql` now contain all 12 planned queries, including
  `ListLaws` and `GetChunksByArticle`; `SearchChunksFTS` uses the planned OR
  conversion instead of `websearch_to_tsquery`. The sqlc vector override remains
  the equivalent structured form after the shorthand in PLAN §5 produced an
  invalid generated import.
  - **Verification:** portable Go 1.27.4 from `backend/`: goose reached version 2;
    `psql \d chunks` showed `tsv`, `source_url NOT NULL`, and the HNSW, GIN and
    law-ordinal indexes; all 8 laws had non-null aliases; all 3,266 chunks had
    non-null source URLs matching `laws.url`. `sqlc generate`, `go build ./...`,
    `go vet ./...`, `go test ./...` and `git diff --check` exited 0; `gofmt -l .`
    printed nothing. `EXPLAIN ANALYZE` used `chunks_embedding_hnsw` for cosine
    ordering with `enable_seqscan=off` in a rolled-back transaction (the default
    planner chose a sequential scan at the current corpus size). A read-only FTS
    smoke returned 396 OR matches and 0 old-AND matches. Independent review passed
    with no remaining findings after documentation corrections.
  - **Next task:** 1.5 Makefile. No compose, Makefile, `.env`, dependency,
    runtime retrieval integration, evaluation or infrastructure decision was changed.
- **2026-11-28 — PLAN task 1.3 complete (Config loader):** Completed
  `backend/internal/config/config.go` for all PLAN §11 backend variables, including
  `EMBED_QUERY_INSTRUCTION`, `RETRIEVE_CANDIDATES`, `RRF_K`, `LOG_LEVEL` and `LAWS_FILE`.
  `CONDENSE_MODEL` falls back to `CHAT_MODEL`; an explicitly empty query instruction disables
  the prefix. The loader reads only the nearest `.env`, does not mutate the process environment,
  and treats explicitly present environment variables as higher priority than file values even
  when empty. Required per-command checks and the planned numeric/CORS validations remain in
  place. Table-driven tests isolate environment variables and the working directory and cover
  defaults, every override, environment/file precedence, fallback, nearest-file discovery,
  missing `.env`, invalid numbers, validation boundaries and missing required settings. No API,
  PostgreSQL, Planalto or embedding calls were made.
  - **Verification:** portable Go 1.27.4 from `backend/`: `gofmt -l .` empty; `go vet ./...`,
    `go test ./...`, `go test ./internal/config -v`, `go build ./...` and `git diff --check`
    all exit 0.
  - **Next task:** 1.4 Migration + sqlc. No retrieval, FTS, RRF, article lookup or task 5.7
    logging work was added.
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
- **2026-11-28 — P2.2 landed:** Added
  `backend/internal/planalto/decode.go` and `clean.go`. `Decode` converts Windows-1252 bytes to
  UTF-8 with `golang.org/x/text/encoding/charmap` (`charmap.Windows1252`). `CleanText` uses goquery to
  remove `<strike>`, `<s>`, `<del>`, and any element whose `style` contains `line-through`, plus the
  header table, scripts, and images; it extracts normalized `<p>` blocks separated by newlines.
  goquery v1.14.0 and x/text v0.44.0 were recorded as direct requires (both already listed in PLAN §2).
  An independent objective review passed with no findings. Manual check against the cached real CDC
  HTML produced 547 cleaned blocks: accents and Art. 6 / Art. 49 are intact, while the header and
  revoked text are absent; synthetic edge checks also passed. Portable Go 1.27.4 checks from
  `backend/`: `gofmt.exe -l .` → no output, `go.exe vet ./...` → exit 0, `go.exe build ./...` → exit 0,
  `git diff --check` → no output, exit 0. Automated tests are not used in this project and no
  `go test` was run. The parser/CLI work (P2.3) and full Phase 2 dry-run acceptance were completed
  separately in P2.3.
- **2026-11-28 — P2.3 landed (structure parser, dry-run CLI and Phase 2 acceptance):**
  `backend/internal/planalto/parse.go` and the dry-run-only `backend/cmd/ingest/main.go` were added.
  `Parse` walks cleaned blocks in order, tracking a PARTE / LIVRO / TÍTULO / CAPÍTULO / SEÇÃO /
  SUBSEÇÃO path, emits canonical (`Art. 49`) and suffixed (`Art. 42-A`) article numbers, keeps the
  caput together with its `§`, `§ único`, incisos and alíneas, moves `(Redação dada …)`,
  `(Incluído …)`, `(Revogado …)`, `(Vide …)` and bare `Vigência` labels into separate `notes`, and
  drops articles left empty by revocation. Each article carries the official `SourceURL`. The CLI
  accepts `--law` and `--dry-run` (plus `--refetch`) and prints article, path, source URL and a
  120-rune preview without embedding.
  - **Independent review:** the first round found F1–F4 — headings without an ordinal, revocation
    without parentheses, an orphan `Vigência` label, and an isolated article inside a block. The
    implementer fixed only `parse.go`. A second independent review returned **PASS**: F1–F4 were
    resolved and no new findings appeared.
  - **Orchestrator checks from `backend/`** with the portable Go 1.27.4 toolchain: `gofmt -l .` →
    no output; `go vet ./...` → exit 0; `go build ./...` → exit 0; `git diff --check` → exit 0.
  - **CDC dry run** with an invalid proxy / blocked network, reading the cache at
    `backend/data/raw/cdc.htm`: exit 0; 130 articles = 119 base numbers + 11 suffixed (42-A;
    54-A–54-G; 104-A–104-C); 130 hierarchy paths and 130 official source links; no empty previews;
    correct accents; Art. 6 and Art. 49 spot-checked; no occurrence of `Revogad` or `Vigência` in the
    dry-run content. `Art. 7º-A` does not exist in the CDC; that suffixed-article case was validated
    synthetically outside the repository during review.
  - **Other seven laws** were each downloaded once by the fetcher, sequentially with ≥ 2 s
    intervals, and cached: cf 411; clt 836; cc 956; cp 416; lgpd 79; eca 328; inquilinato 91
    articles. All exits were 0, with a path and source link for every article and no empty previews;
    all eight laws parse without errors.
  - No automated tests or fixtures were created and `go test` was not run. No new dependency was
    added in P2.3. P2.4 remains **Removed** and Phase 3 has not started.
- **2026-11-28 — P3.1 landed (OpenCode embeddings client):**
  `backend/internal/llm/embed.go` adds the `Embedder` interface with
  `Embed(ctx, texts) ([][]float32, error)` and the OpenCode embeddings client built on
  `github.com/openai/openai-go/v3` v3.108.0. Model, dimensions, and base URL come from config; the
  API key is never logged. Inputs are sent in sequential batches of at most 64; output order is
  preserved via provider indices. Empty input returns no vectors without a request; empty-string
  input is rejected. The SDK's retries are disabled: explicit bounded retries apply only to 429
  and 5xx with exponential backoff and context cancellation, while other 4xx and transport errors
  fail immediately. Provider responses are validated for nil response, count, index range and
  duplicates, exact `EMBED_DIMS`, and non-finite values.
  - **Independent objective review:** PASS, no findings.
  - **Orchestrator checks from `backend/`** with the portable Go 1.27.4 toolchain: `gofmt -l .`
    clean; `go vet ./...` exit 0; `go build ./...` exit 0; `git diff --check` exit 0.
  - **Real-provider manual smoke** using the ignored local `.env` and `OPENCODE_API_KEY` without
    exposing it: empty input returned 0 vectors; 65 inputs returned 65 finite vectors of 1024
    dimensions each; observed batches `[64, 1]`; `prompt_tokens` 695 and 11; elapsed 2.635 s.
    No artificial 429/5xx calls, mocks, tests, or fixtures were used.
  - No automated tests or `go test`; no P3.2 work had been done at that point (see the P3.2 entry
    below for completion and Phase 3 exit verification).
- **2026-11-28 — P3.2 landed (chunking, hash-based skip, transactional persistence, ingest report):**
  Added `backend/internal/rag/chunk.go` (one chunk per article by default, split long articles on
  `§`/inciso/alínea boundaries with the caput repeated once in every part, deterministic
  `(ordinal, part)` ordering, `embed_text` and SHA-256 hash of length-prefixed text + model +
  dims). Rebuilt `backend/cmd/ingest/main.go`: optional `--law` (omitted = full catalog),
  parser/cache-only `--dry-run`, `--refetch`, duplicate-key guard before provider/DB work, provider
  calls outside the transaction, one transaction per law for law upsert + changed/new chunk upserts
  + metadata-only updates for skipped chunks + stale deletion, and a Portuguese per-law report.
  `backend/internal/llm/embed.go` gained the additive `UsageEmbedder` extension so the report uses
  real provider `prompt_tokens` without changing `Embedder`. Two sqlc queries were added
  (`GetLawIDBySlug`, `UpdateChunkMetadata`) and generated code refreshed; **no schema migration was
  needed** and `00001_init.sql` was not touched.
  - **Parser disambiguation:** the cached CF page contains a real uppercase ADCT heading whose
    articles restart at 1, and the CLT page contains an enacting decree with its own Art. 1º/2º
    before the `CONSOLIDAÇÃO DAS LEIS DO TRABALHO` heading. The parser now labels them
    `Art. 1º-ADCT … Art. 138-ADCT` and `Art. 1º (Decreto-Lei)` / `Art. 2º (Decreto-Lei)`, with
    corrected paths. All eight laws have zero duplicate `(article, part)` keys, and ingest refuses
    duplicates before any embedding or database write.
  - **Independent objective review:** PASS with no objective findings after the duplicate-label and
    dry-run config fixes. Portable Go 1.27.4 checks from `backend/`: `gofmt -l .` clean,
    `go vet ./...` exit 0, `go build ./...` exit 0, `go tool sqlc generate` exit 0,
    `git diff --check` exit 0. No automated tests, fixtures or `go test` were used.
  - **First full real ingest** (all eight laws, real OpenCode embeddings, Podman PostgreSQL):
    **3,266** embeddings created, **775,207** provider prompt_tokens used. Persisted counts:
    CF 411 articles / 427 chunks; CDC 130/130; CLT 836/836; CC 956/956; CP 416/416;
    LGPD 79/80; ECA 328/330; Inquilinato 91/91 — **3,247 distinct articles → 3,266 chunks**.
  - **Second full real ingest:** **0** embeddings created, all **3,266** chunks skipped, **0**
    tokens used, **0** stale chunks deleted. Database fingerprints before and after were identical
    for chunk ids, content hashes and embedding vectors. Database checks found zero bad part
    sequences, zero inconsistent shared ordinals, zero bad article ordinals, no null embeddings, no
    wrong-dimension vectors (all 1024) and no malformed 64-character content hashes.
  - **Split relationship:** 16 long articles were split into 35 parts, adding 19 chunks.
    CF: 13 articles / 29 parts — Art. 5º (3), 29 (2), 37 (2), 40 (2), 100 (3), 155 (2), 156-A (2),
    165 (2), 166 (2), 198 (2), 212-A (2), 97-ADCT (3), 116-ADCT (2); LGPD: 1 / 2 — Art. 55-J (2);
    ECA: 2 / 4 — Art. 52 (2), 101 (2). Unsplit articles use `part = 0`, split articles use
    contiguous `part = 1..n`, every part repeats the caput exactly once, and all parts share the
    article's zero-based ordinal.
  - **Limitations:** articles with no safe `§`/inciso/alínea boundary, and single oversized boundary
    units, remain whole rather than being cut mid-sentence. Retrieval evaluation and
    `docs/EVAL_LOG.md` remain deferred to P4.2; no eval was run and no EVAL_LOG was created.
  - Phase 3 is now complete with all exit criteria verified; Phase 4 has not started.
- **2026-11-28 — P4.1 complete (vector retrieval and CLI search):** Added
  `backend/internal/rag/retrieve.go` and `backend/cmd/search/main.go`. The
  `rag.Retriever` embeds a question with `llm.Embedder`, calls the existing sqlc
  `SearchChunks` query with `TOP_K`, applies `MIN_SCORE` as a lower-bound filter
  and returns typed `rag.Result` values (law slug/short name, article, part,
  path, score, content and official URL). The CLI accepts `search "pergunta"`,
  prints every hit in Portuguese (law, article, path, score with a decimal
  comma, excerpt and official URL), and prints a clear not-found message when
  nothing passes the threshold. Config, pool and embedder wiring mirror
  `cmd/ingest`; the pool is closed on exit and no secrets or configuration
  values are printed. No schema, migration, sqlc query, generated store code,
  P3.2 file, eval runner or EVAL_LOG was changed, and no tests were created or
  run. Independent review found no code issues; its PLAN status inconsistency
  was fixed. Portable Go 1.27.4 checks from `backend/`: `gofmt -l .` empty,
  `go vet ./...`, `go build ./...` and `git diff --check` all exit 0.
  - **Real provider/PostgreSQL smoke:** the online-purchase question returned
    six hits, led by `CDC — Art. 49` with score `0.6910`; output included path,
    excerpt and official URL. `TOP_K=2` returned exactly two hits and
    `MIN_SCORE=0.99` returned the not-found message. P4.1 is **Done**; P4.2 and
    `docs/EVAL_LOG.md` remain pending/untouched.
- **2026-11-28 — P4.2 complete (evaluation set, runner and baseline):** Added
  `backend/eval/questions.yaml` with 28 Portuguese questions: 24 answerable
  (three per indexed law, mixing exact article terms and paraphrases) and four
  with `expect: []`; no history/follow-up cases were added. Added
  `backend/cmd/eval/main.go`, which validates the YAML, uses the existing config,
  `llm.Embedder`, PostgreSQL and `rag.Retriever`, scores only law/article pairs
  (ignoring chunk parts), reports Hit@1/3/6 and MRR, lists misses with retrieved
  articles, and reports no-answer abstentions/false positives separately.
  Execution errors fail explicitly; below-target quality is reported without
  tuning or a nonzero quality exit.
  - **Independent review:** PASS, no findings; all 24 expected law/article pairs
    were confirmed in PostgreSQL and the legal mappings were checked against the
    persisted text.
  - **Real baseline:** `go run ./cmd/eval` exited 0 against the real provider and
    Podman PostgreSQL. Hit@1 **0.8750** (21/24), Hit@3 **0.9583** (23/24), Hit@6
    **1.0000** (24/24), MRR **0.9250**; the Hit@6 ≥ 0.8 target was met and there
    were no top-six misses. All four no-answer questions produced irrelevant
    retrievals (0 abstentions, 4 false positives), recorded honestly in
    `docs/EVAL_LOG.md`; no threshold, embed text, chunking or retrieval tuning was
    performed.
  - Portable Go 1.27.4 checks from `backend/`: `gofmt -l .`, `go vet ./...`,
    `go build ./...` and `git diff --check` all pass. No tests, fixtures or
    `go test`; no schema/migration/sqlc/P3.2/P4.1/P5 changes and no commit.
- **2026-11-28 — P5.1 verified (prompt, streaming chat, first-turn SSE API and guardrails):**
  The P5.1 implementation already present in `71c6d7e` was reviewed against the requested
  scope and required no code changes. It includes `backend/internal/rag/prompt.go` with the
  PLAN §7 rules and numbered context; `backend/internal/llm/chat.go` with config-driven
  OpenAI-compatible streaming, `x-opencode-session`, `User-Agent: lei-rag/0.1.0` and
  content-only deltas; `backend/internal/httpapi/ask.go` with first-turn validation,
  retrieval, SSE and error handling; and `backend/cmd/api/main.go` with Gin wiring, startup
  DB ping, `/health`, `/api/ask` and graceful shutdown. Non-empty `history` gets an explicit
  Portuguese 400 until P5.3. No schema, migration, sqlc, P3.2, P4.1 or P4.2 file changed.
  - **Independent review:** PASS, no blocking findings. Non-blocking observations remain
    outside P5.1: standard JSON duplicate-key behavior, `laws` accepted but not filtered
    until P8, cost read only from `usage.cost`, and provider-reported zero usage omitted.
  - **Real provider/PostgreSQL smoke:** `curl -N` for the online-purchase question returned
    `meta → sources → 67 token events → done`; CDC Art. 49 was source 1 (score `0.6059`), the
    answer cited `[CDC, art. 49]`, and done contained prompt/completion usage `2432/2246`,
    cost `0` and `latency_ms` `15873`. SSE headers were correct and no `reasoning` field
    appeared. A metadata-only temporary proxy confirmed the conversation header and project
    User-Agent on the real upstream chat request without logging keys or bodies.
  - **Validation:** empty/whitespace question, 1001-character question, missing/invalid UUID
    and non-empty history each returned JSON 400 before streaming.
  - **Guardrail:** with `MIN_SCORE=1` overridden only in the smoke process, the same question
    returned `sources: []`, the not-found token and done without usage; the proxy confirmed
    no `/chat/completions` call for that conversation. No `.env` or retrieval setting was
    edited.
  - **Disconnect and mid-stream error:** interrupting curl after content tokens made the
    proxy log `upstream_context_done` / `context canceled`; no done/error followed.
    Interrupting the upstream proxy after real tokens produced an SSE `error` event and
    clean close without done.
  - Portable Go 1.27.4 checks from `backend/`: `gofmt -l .`, `go vet ./...`,
    `go build ./...` and `git diff --check` all pass. No tests, fixtures or `go test`; no new
    commit or push. P5.2–P5.5, Phase 6, P7.1 and retrieval tuning remain untouched, and the
    Phase 5 exit criterion remains open.
- **2026-11-28 — P5.2 complete (`POST /api/search`):** Added the retrieval-only endpoint with an
  explicit `Searcher` interface, JSON validation and the current seven-field `sources` shape. The
  existing `rag.Retriever` remains the only production search dependency; `laws` is accepted but
  ignored until phase 8. Fake-backed `httptest` coverage includes success, empty results, invalid
  questions, malformed JSON and retrieval failure, and verifies that the ask/chat handler is not
  dispatched. Portable Go 1.27.4 `gofmt`, `go vet`, `go test`, `go build` and `git diff --check`
  passed. Commit `24ce5c3` was fast-forwarded into `main` and pushed.
- **2026-11-28 — Current PLAN checklist audit:** Reconciled `PLAN.md` §13 with the code,
  tests and recorded verification evidence. Tasks 1.1, 1.2, 3.3 and 4.3 were marked complete,
  bringing the checked total to 9 of 41 (5.1–5.5 were already checked). Tasks 3.3 and 4.3 rely
  on the recorded historical full-ingest and baseline-eval runs; repeat them if the pending
  ingestion/retrieval reconciliation changes the corpus or retrieval behavior. All other tasks
  remain unchecked, including partial implementations whose current contracts or Verify steps
  are still missing. `docs/BACKLOG.md` historical entries use superseded criteria and are not
  proof of completion for the current PLAN. The first unchecked task is 1.3; continuing with
  5.6 requires an explicit choice to work within Phase 5 despite the earlier gaps.
- **2026-11-28 — Plan reconciliation:** Aligned infrastructure documentation with Podman,
  recorded the ADCT and seven-field sources decisions, documented the length-prefixed content hash,
  corrected the SSE and not-found wording, added an explicit 5.2 Verify step, refreshed the backlog
  status and made `make check` run `go test ./...`. Code, schema and retrieval behavior were not
  changed; their remaining gaps stay open under the existing §13 reconciliation tasks.
- **2026-11-28 — PLAN task 1.3 verification complete (Config loader; no commit):**
  Reopened task 1.3 was verified without automated tests or production-code changes. The existing
  `backend/internal/config/config.go` satisfies PLAN §§11 and 13. Work stayed on
  `phase-1/config-verification`, created from clean `main` at
  `6d5dde95587c222e3d0fcc4e05234995def79471`; no commit, merge or push was made.
  - **Temporary inspector and isolation:** created uncommitted
    `backend/cmd/configinspect/main.go`, which called `config.Load()`, printed every Config field
    individually with its type, printed only `OpenCodeAPIKey present (bool)`, and printed
    `RequireDB()` / `RequireLLM()` for the loaded Config, `Config{}` and
    `Config{DatabaseURL:" "}`. It contained no assertions, network/database I/O or test harness.
    Through `C:\Program Files\Git\bin\bash.exe`, with Go 1.27.4 and GNU Make 4.4.1 supplied only in
    the session PATH, `gofmt -w cmd/configinspect/main.go`, `go build -o
    <temp>/bin/configinspect.exe ./cmd/configinspect` and `go build -o <temp>/bin/api.exe ./cmd/api`
    each exited 0. `go version` printed `go1.27.4 windows/amd64`; `make --version` printed
    `GNU Make 4.4.1`.
  - **Clean execution directory:** `<temp>` was
    `C:\Users\wakim\AppData\Local\Temp\opencode\config-verification-20261128-6d5dde9`, with an
    initially empty `clean/` directory outside the repository. `.env` existence checks (never file
    contents) reported absence in `clean/`, `<temp>/`, `Temp\opencode`, `Temp`, `Local`, `AppData`,
    the user home, `Users` and `C:\`. Every inspector/API execution used `env -i` from `clean/`; no
    synthetic `.env` was created. The real `.env` was not opened or printed by the agent, and no
    real secret was supplied to an execution.
  - **Defaults, no environment (`env -i ../bin/configinspect.exe`):** exit 0; stderr empty.
    Stdout was:

    ```text
    Load error: <nil>
    DatabaseURL (string) = "postgres://rag:rag@localhost:5432/rag?sslmode=disable"
    OpenCodeAPIKey present (bool) = false
    OpenCodeBaseURL (string) = "https://opencode.ai/inference/go/openai/v1/"
    EmbedModel (string) = "qwen3-embedding-8b"
    EmbedDims (int) = 1024
    EmbedQueryInstruction (string) = "Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondam"
    ChatModel (string) = "hy4-flash-free"
    CondenseModel (string) = "hy4-flash-free"
    HistoryTurns (int) = 4
    TopK (int) = 6
    MinScore (float64) = 0.35
    RetrieveCandidates (int) = 20
    RRFK (int) = 60
    APIAddr (string) = ":8080"
    CORSAllowedOrigins ([]string) = ["http://localhost:3000"]
    LogLevel (string) = "info"
    LawsFile (string) = "data/laws.yaml"
    RequireDB error: <nil>
    RequireLLM error: missing required LLM configuration: OPENCODE_API_KEY
    Config{}.RequireDB error: missing required database configuration: DATABASE_URL
    Config{}.RequireLLM error: missing required LLM configuration: OPENCODE_API_KEY, OPENCODE_BASE_URL
    Config{DatabaseURL:" "}.RequireDB error: missing required database configuration: DATABASE_URL
    Config{DatabaseURL:" "}.RequireLLM error: missing required LLM configuration: OPENCODE_API_KEY, OPENCODE_BASE_URL
    ```

  - **All 17 fictitious backend overrides (`env -i`):** exit 0; stderr empty. The input used
    `DATABASE_URL=postgres://fictitious:fictitious@127.0.0.1:1/fictitious?sslmode=disable`,
    `OPENCODE_API_KEY=<valor fictício omitido>` (non-empty fictitious value supplied),
    `OPENCODE_BASE_URL=https://example.invalid/opencode/v1/`,
    `EMBED_MODEL=fictitious-embed-model`, `EMBED_DIMS=768`,
    `EMBED_QUERY_INSTRUCTION=Fictitious query instruction`,
    `CHAT_MODEL=fictitious-chat-model`, `CONDENSE_MODEL=fictitious-condense-model`,
    `HISTORY_TURNS=7`, `TOP_K=9`, `MIN_SCORE=0.625`, `RETRIEVE_CANDIDATES=33`, `RRF_K=17`,
    `API_ADDR=:18080`, `CORS_ALLOWED_ORIGINS=  https://one.example  ,  https://two.example  `,
    `LOG_LEVEL=debug` and `LAWS_FILE=data/fictitious-laws.yaml`. Stdout confirmed each string,
    `int`, `float64` and `[]string` value/type exactly; key presence was `true` without printing
    the key; CORS became `["https://one.example" "https://two.example"]`; both loaded
    `RequireDB error` and `RequireLLM error` were `<nil>`. The direct empty/space Config errors
    were the same as in the defaults block above.
  - **Empty-value semantics:** `env -i CHAT_MODEL=fictitious-chat-model CONDENSE_MODEL=
    EMBED_QUERY_INSTRUCTION= ../bin/configinspect.exe` exited 0 with empty stderr and printed
    `ChatModel (string) = "fictitious-chat-model"`, `CondenseModel (string) =
    "fictitious-chat-model"` and `EmbedQueryInstruction (string) = ""`. Other fields retained
    their defaults; `RequireDB` was nil and `RequireLLM` named `OPENCODE_API_KEY`.
  - **Invalid numeric conversions:** each command ran individually under `env -i`, exited 1 and
    had empty stderr. Stdout began with the exact `Load error` below and then repeated the direct
    `Config{}` / `Config{DatabaseURL:" "}` errors shown above:

    | Assignment | Observed Load error |
    |---|---|
    | `EMBED_DIMS=abc` | `invalid EMBED_DIMS="abc": strconv.Atoi: parsing "abc": invalid syntax` |
    | `HISTORY_TURNS=abc` | `invalid HISTORY_TURNS="abc": strconv.Atoi: parsing "abc": invalid syntax` |
    | `TOP_K=abc` | `invalid TOP_K="abc": strconv.Atoi: parsing "abc": invalid syntax` |
    | `MIN_SCORE=abc` | `invalid MIN_SCORE="abc": strconv.ParseFloat: parsing "abc": invalid syntax` |
    | `RETRIEVE_CANDIDATES=abc` | `invalid RETRIEVE_CANDIDATES="abc": strconv.Atoi: parsing "abc": invalid syntax` |
    | `RRF_K=abc` | `invalid RRF_K="abc": strconv.Atoi: parsing "abc": invalid syntax` |

  - **Validation boundaries:** each assignment ran individually under `env -i`; stderr was empty
    in every case. Rejected cases exited 1 with the exact Load error below; accepted cases exited
    0 with `Load error: <nil>`, the observed field value and otherwise default output.

    | Assignment | Exit | Observed result |
    |---|---:|---|
    | `EMBED_DIMS=0` | 1 | `EMBED_DIMS must be greater than 0, got 0` |
    | `EMBED_DIMS=-1` | 1 | `EMBED_DIMS must be greater than 0, got -1` |
    | `TOP_K=0` | 1 | `TOP_K must be greater than 0, got 0` |
    | `TOP_K=-1` | 1 | `TOP_K must be greater than 0, got -1` |
    | `MIN_SCORE=-0.01` | 1 | `MIN_SCORE must be between 0 and 1, got -0.01` |
    | `MIN_SCORE=1.01` | 1 | `MIN_SCORE must be between 0 and 1, got 1.01` |
    | `MIN_SCORE=NaN` | 1 | `MIN_SCORE must be between 0 and 1, got NaN` |
    | `MIN_SCORE=0` | 0 | `MinScore (float64) = 0` |
    | `MIN_SCORE=1` | 0 | `MinScore (float64) = 1` |

  - **CORS validation:** each assignment ran individually under `env -i`; stderr was empty in
    every case. Rejected cases exited 1 with the exact Load error below; the valid case exited 0
    with `Load error: <nil>` and the trimmed slice shown.

    | Assignment | Exit | Observed result |
    |---|---:|---|
    | `CORS_ALLOWED_ORIGINS=*` | 1 | `CORS_ALLOWED_ORIGINS must not contain wildcards: "*"` |
    | `CORS_ALLOWED_ORIGINS=https://one.example,*` | 1 | `CORS_ALLOWED_ORIGINS must not contain wildcards: "*"` |
    | `CORS_ALLOWED_ORIGINS=` | 1 | `CORS_ALLOWED_ORIGINS must contain at least one origin` |
    | `CORS_ALLOWED_ORIGINS=   ` | 1 | `CORS_ALLOWED_ORIGINS must contain at least one origin` |
    | `CORS_ALLOWED_ORIGINS=, ,` | 1 | `CORS_ALLOWED_ORIGINS must contain at least one origin` |
    | `CORS_ALLOWED_ORIGINS=  https://one.example  ,  https://two.example  ` | 0 | `CORSAllowedOrigins ([]string) = ["https://one.example" "https://two.example"]` |

  - **Real `cmd/api` startup failures:** the compiled production binary ran from the same clean
    directory under `env -i`. All three scenarios had empty stdout, exit 1 and the exact stderr
    below. No valid API scenario was run, so startup never reached PostgreSQL or the provider.

    | Scenario | Observed stderr |
    |---|---|
    | no variables | `Erro: missing required LLM configuration: OPENCODE_API_KEY` |
    | `TOP_K=abc` | `Erro: invalid TOP_K="abc": strconv.Atoi: parsing "abc": invalid syntax` |
    | `CORS_ALLOWED_ORIGINS=*` | `Erro: CORS_ALLOWED_ORIGINS must not contain wildcards: "*"` |

  - **Source inspection — `.env` discovery and precedence:** `readDotEnv` uses `godotenv.Read`
    without mutating the process environment. `findDotEnv` checks the current directory and then
    each parent, returns the first non-directory `.env`, treats absence as success and reports
    stat/read errors. `env.lookup` checks `os.LookupEnv` first, so an explicitly present environment
    value wins over the file even when empty. `stringWithEmptyOverride` preserves an explicitly
    empty query instruction; integer/float parsers name invalid keys; CSV parsing trims entries,
    drops empty entries and validates empty lists/wildcards. These branches were inspected
    manually; no synthetic `.env` or automated precedence assertion was created.
  - **Out-of-scope Makefile observation:** `backend/Makefile` protects only non-empty values whose
    origin is `environment` before `-include ../.env`. An explicitly empty process variable can
    therefore be replaced by a non-empty `.env` value under make, unlike direct `config.Load`,
    where presence alone wins. This was recorded only; the Makefile was not changed.
  - **No external I/O or secrets:** all override credentials/URLs were fictitious; the inspector
    printed key presence only. No database, provider, Planalto or other network call was made. The
    API failures occurred during Load/required-setting checks, before pool creation. No secret,
    `.env` content or full Config dump was logged.
  - **Cleanup:** removed `backend/cmd/configinspect/` and the entire temporary root, including
    both binaries and all stdout/stderr logs. Existence checks printed
    `inspector_removed=true` and `temporary_artifacts_removed=true`; `git status --short --branch`
    then showed only `## phase-1/config-verification` with no artifacts.
  - **Static verification after cleanup:** commands ran from `backend/` through the explicit Git
    Bash executable with the portable Go/GNU make PATH above. `gofmt -l .` → no output, exit 0;
    `go vet ./...` → no output, exit 0; `go build ./...` → no output, exit 0; `make check` →
    printed `go vet ./...` and `go build ./...`, exit 0; `git diff --check` → no output, exit 0.
    No automated test command was run.
  - **Result:** PLAN checklist is now **11 complete, 30 open (41 total)**. Task 1.3 is complete;
    the next checkbox is **2.2 Canonical article ids**. No production code, dependency, schema,
    prompt, retrieval setting, Makefile or historical P1.3/P1.5 entry changed.

---

## Decision log

| Date | Decision |
|---|---|
| 2026-11-28 | Use Podman instead of Docker as the project's container runtime. Standard Compose configuration lives in `compose.yaml`. |
| 2026-11-28 | Superseded: the legacy no-tests policy is retained only as history. Current `AGENTS.md` requires unit/integration tests and `make check` runs `go test ./...`. |
| 2026-11-28 | Use the seven-field legacy `sources` shape for the current API; `match` and nullable scores require a later explicit contract revision. |
| 2026-11-28 | Keep CF ADCT articles in the corpus with `-ADCT` suffixes instead of stopping the CF at Art. 250. |
| 2026-11-30 | In hybrid RRF, guarantee the best vector candidate a `TOP_K` slot; if fusion drops it, it replaces the last item. |
| 2026-11-30 | Compose runs everything by default: no `app` profile, images are built by Compose when missing, and a one-shot `migrate` service applies goose before the API starts. `make` remains optional; `make db-up` still starts PostgreSQL only for host-mode development. |

## Completion rules

- Keep code, comments, and documentation in English; keep user-facing UI text in Portuguese.
- Mark an item **Done** only after its verification steps pass.
- Record retrieval, chunking, embedding-text, and prompt changes in `docs/EVAL_LOG.md` as required by the plan.
- Never commit `.env` files, API keys, or other secrets.
