# Lei RAG — Implementation Plan

A learning project: a Retrieval-Augmented Generation (RAG) assistant that answers questions about
Brazilian **federal** legislation, citing the exact articles it used.

Status: **legacy backend integrated; reconciliation with the current task plan pending**.
Last updated: 2026-11-30.

Work is done task by task from §13, following the workflow in `AGENTS.md`.

> **Integration note (2026-11-28):** `phase-2/fetch-parse` was merged into `main` with its
> ingestion, retrieval, evaluation and first-turn streaming API implementation. That code predates
> the current task contracts, `lawref` requirement and verification policy. The current runtime is Podman
> with `compose.yaml`; `/api/ask` and `/api/search` keep the legacy seven-field `sources` shape until
> retrieval reconciliation; and the CF corpus includes ADCT articles with `-ADCT` suffixes. The §13
> checkboxes therefore remain open until each current Verify step is satisfied. Historical results
> are preserved in `BACKLOG.md` and `EVAL_LOG.md`.

---

## 1. Goals and non-goals

### Goals
- Learn every RAG building block by implementing it by hand (no LangChain-style framework):
  ingestion → cleaning → chunking → embeddings → vector storage → retrieval → prompting → generation.
- Answer questions in Portuguese about a curated set of federal laws, always citing sources
  (e.g. `[CDC, art. 49]`) with links to the official text.
- Stream answers to the browser.
- Support follow-up questions in a chat (short-term **conversation memory** with question rewriting).
- Measure retrieval quality with a small evaluation set.

### Non-goals (for now)
- State/municipal legislation, bills in progress (Câmara/Senado APIs) — possible later phases.
- Authentication, multi-tenant, production deployment.
- Server-side conversation storage and long-term (cross-conversation) memory.
- Legal advice. The UI must state that answers are informational.

---

## 2. Tech stack

Versions verified on **2026-11-27** against go.dev, proxy.golang.org, Docker Hub, npm and nodejs.org.
Use these as minimums when scaffolding; run `go get -u` / `npm outdated` before each phase.

### Runtime and infrastructure

| Component | Version | Notes |
|---|---|---|
| Go | **1.27.4** | `go 1.27` in `go.mod` |
| PostgreSQL | **19.0** | Just released |
| pgvector | **0.8.7** | Podman image `pgvector/pgvector:0.8.7-pg19-trixie` (Postgres 19 + pgvector) |
| Node.js | **26.13.1 LTS** ("Lithium") | For the frontend |

### Backend (Go modules)

| Purpose | Module | Version | Notes |
|---|---|---|---|
| HTTP framework | `github.com/gin-gonic/gin` | v1.12.0 | SSE via the hand-written `writeEvent` helper (§8) |
| CORS | `github.com/gin-contrib/cors` | v1.7.11 | Explicit origin allowlist from config |
| DB driver | `github.com/jackc/pgx/v5` | v5.13.0 | Connection pool `pgxpool` |
| Vector types | `github.com/pgvector/pgvector-go` | v0.4.1 | |
| pgx vector codec | `github.com/pgvector/pgvector-go/pgx` | v0.4.1 | Separate module since pgvector-go v0.4.0; required by the pool's `AfterConnect` registration |
| Query layer | `github.com/sqlc-dev/sqlc` (CLI) | v1.31.1 | SQL in `.sql` files → typed Go code. No ORM. |
| Migrations | `github.com/pressly/goose/v3` | v3.30.2 | Same SQL files are sqlc's schema source |
| HTML parsing | `github.com/PuerkitoBio/goquery` | v1.14.0 | |
| Encoding | `golang.org/x/text` (`encoding/charmap`) | v0.44.0 | Planalto pages are Windows-1252 |
| LLM client | `github.com/openai/openai-go/v3` | v3.108.0 | Note the **`/v3`** import path. Pointed at OpenCode Go. |
| YAML (laws, eval) | `go.yaml.in/yaml/v4` | v4.0.0 | Maintained successor of `gopkg.in/yaml.v3` |
| UUIDs | `github.com/google/uuid` | v1.6.0 | |
| `.env` loading | `github.com/joho/godotenv` | v1.5.1 | Stable, no recent releases needed |

sqlc and goose are installed as tools: `go get -tool github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1`
(and the same for goose), then run them with `go tool sqlc` / `go tool goose`.

### Frontend (npm)

| Package | Version |
|---|---|
| `@tanstack/react-start` | 1.169.7 |
| `@tanstack/react-router` | 1.170.46 |
| `react` / `react-dom` | 19.3.1 |
| `vite` | 8.4.0 |
| `@vitejs/plugin-react` | 6.3.0 |
| `typescript` | 7.0.2 |
| `tailwindcss` / `@tailwindcss/vite` | 4.3.5 |
| `react-markdown` | 10.1.0 |

Scaffold with the official TanStack Start template, then bump to the versions above.

### Compatibility to verify in Phase 1

These versions are new, so a few combinations need a quick check:
- **sqlc v1.31.1** came out (April 2026) before Postgres 19. Its parser should handle our standard SQL.
  Check that `sqlc generate` accepts the migration and queries.
- **TypeScript 7** is the new Go-based compiler. Check that the TanStack Start template builds and
  type-checks with it. If it doesn't, fall back to the latest 6.x until the template catches up.
- **pgvector 0.8.7 on Postgres 19**: the official image exists. Confirm `CREATE EXTENSION vector` and
  the HNSW index work.

Verified on **2026-11-28**: sqlc v1.31.1 generated the reconciled Postgres 19 schema (goose migrations
through `00002`) and all 12 planned queries without errors. PostgreSQL reported `19.0` and pgvector
reported `0.8.7`. `EXPLAIN ANALYZE` used `Index Scan using chunks_embedding_hnsw` for cosine ordering
when sequential scans were disabled inside a rolled-back transaction; the default planner chose a
sequential scan for the current 3,266-row table.

The TypeScript 7 compatibility check was completed on **2026-11-30** during the Phase 6.1 scaffold.
With Node.js 26.13.1 and npm 11.20.0, the official TanStack Start template pinned to
`typescript@7.0.2` passed `npx tsc --noEmit` with no output and exit 0, and `npm run build` exited 0.
The 6.x fallback was not needed, so TypeScript **7.0.2** stays as the frontend version.

### Models and provider

| Layer | Choice | Notes |
|---|---|---|
| LLM provider | OpenCode Go subscription | OpenAI-compatible base `OPENCODE_BASE_URL` = `https://opencode.ai/inference/go/openai/v1/` |
| Embedding model | `qwen3-embedding-8b` @ **1024 dims** | Default is 4096 — too large for an HNSW index |
| Chat model | `hy4-flash` | Returns a `reasoning` field to ignore. Replaced `hy4-flash-free` on 2026-11-30 after it left the subscription |

All model names, dimensions and URLs live in config (`.env`), never hard-coded.

---

## 3. Architecture

```
            ┌──────────────── one-time / on demand ────────────────┐
            │                                                      │
 planalto.gov.br ──HTML──▶ Go ingest CLI ──chunks──▶ OpenCode Go   │
   (cached on disk)        (decode, clean,          /embeddings    │
                            chunk by article)     (qwen3-emb-8b)   │
                                 │                     │           │
                                 └──── UPSERT text + vector(1024) ─┼─▶ Postgres + pgvector
            └──────────────────────────────────────────────────────┘          ▲
                                                                              │ top-k search
 TanStack Start ──serves UI──▶ Browser
 (localhost:3000)               │ (question + history)
                                └──fetch, CORS──▶ Go API (Gin) ──condense (if history)──▶ OpenCode Go /chat
                                                  POST /api/ask (SSE)  ◀── standalone question ┘
                                                  (localhost:8080)
                                               │
                                               ├──embed standalone question───┤
                                               │◀──────── best articles ──────┘
                                               │
                                               └──prompt + history + context──▶ OpenCode Go /chat/completions
                                                                                (hy4-flash, stream)
            ◀──── SSE: sources → tokens → done ────────────────────────────┘
```

### Request flow (`POST /api/ask`)
1. Validate input (question non-empty, ≤ 1000 chars; only the last 40 history messages are read and
   each must be ≤ 4000 chars; older messages are ignored, never rejected).
2. **Condense** (only if history is non-empty): rewrite the follow-up into a standalone question
   using the history (non-streaming LLM call). See §7 "Conversation memory".
3. **Article lookup:** if the standalone question names an article and a law ("art. 7º da LGPD"),
   fetch those chunks directly. See §7.
4. Embed the standalone question with the query instruction prefix (`dimensions: 1024`).
5. Run vector search and full-text search (k = `RETRIEVE_CANDIDATES` each, restricted to the request's
   `laws[]` when present), merge with RRF, put direct article hits first, keep `TOP_K`.
6. If there are no direct hits and the best **vector** score < `MIN_SCORE` → stream a
   "not found in indexed laws" answer without a chat/generation call.
7. Build the prompt (system rules + recent history + numbered context blocks + original question).
8. Emit `meta` (standalone question) and `sources` events immediately.
9. Call chat completions with `stream: true`; forward `content` deltas as `token` events
   (drop `reasoning` deltas).
10. Emit `done` with usage/cost and `not_found` (true if the answer contains the fixed not-found
    sentence); log question, standalone question, chunk ids, scores, latency, tokens.

---

## 4. Data sources

All from Planalto (`planalto.gov.br/ccivil_03`), "compilado" versions (current consolidated text).
URLs verified reachable on 2026-11-27.

| slug | Law | URL | Size | Parsed articles |
|---|---|---|---|---:|
| `cf` | Constituição Federal de 1988 | `https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm` | 1.8 MB | 411 |
| `cdc` | Código de Defesa do Consumidor (Lei 8.078/1990) | `https://www.planalto.gov.br/ccivil_03/leis/l8078compilado.htm` | 170 KB | 118 |
| `clt` | CLT (Decreto-Lei 5.452/1943) | `https://www.planalto.gov.br/ccivil_03/decreto-lei/del5452compilado.htm` | 1.5 MB | 837 |
| `cc` | Código Civil (Lei 10.406/2002) | `https://www.planalto.gov.br/ccivil_03/leis/2002/l10406compilada.htm` | 920 KB | 2,018 |
| `cp` | Código Penal (Decreto-Lei 2.848/1940) | `https://www.planalto.gov.br/ccivil_03/decreto-lei/del2848compilado.htm` | 680 KB | 412 |
| `lgpd` | LGPD (Lei 13.709/2018) | `https://www.planalto.gov.br/ccivil_03/_ato2015-2018/2018/lei/l13709.htm` | 310 KB | 73 |
| `eca` | ECA (Lei 8.069/1990) | `https://www.planalto.gov.br/ccivil_03/leis/l8069compilado.htm` | 530 KB | 327 |
| `inquilinato` | Lei do Inquilinato (Lei 8.245/1991) | `https://www.planalto.gov.br/ccivil_03/leis/l8245compilado.htm` | 97 KB | 89 |

Parsed article counts are the kept articles observed in the cache-only task 2.9 dry runs on
2026-11-29; wholly vetoed/revoked articles are excluded. Chunk counts and dropped counts are
recorded in `BACKLOG.md`.

The list lives in `backend/data/laws.yaml` (slug, title, short name for citations, URL, aliases).
`aliases` are the names people use in questions, for article lookup (§7): e.g. CDC →
`["código de defesa do consumidor", "código do consumidor"]`, LGPD → `["lei geral de proteção de dados", "lei 13.709"]`.

### Observed quirks (checked 2026-11-27; extended 2026-11-29)
- **User-Agent:** Planalto **resets the connection** for non-browser User-Agents (`curl/x`, custom UAs).
  The fetcher must send a browser-like UA. Be polite: sequential requests, ≥ 2 s apart, download once.
- **Encoding:** pages are **Windows-1252** with no charset declared (header is just `text/html`).
  Decode with `charmap.Windows1252` before parsing. Never assume UTF-8.
- **Revoked text** is marked in several ways — all must be removed:
  `<strike>…</strike>`, `<s>…</s>`, and inline `style="text-decoration: line-through"`.
  (CLT: 106 `<strike>`; LGPD: 74 `<strike>` + 98 `line-through`; CDC: `<s>`.)
- Markup is old FrontPage HTML (tables, `<font>`, CRLF). Article starts are text patterns
  (`Art. 49.`, `Art. 1º`, `Art. 7º-A`), not reliable anchors.
- Annotations like `(Redação dada pela Lei nº …)`, `(Incluído pela Lei nº …)`, `(Vide …)` are kept in
  a separate `notes` field, stripped from the embedded text.
- **Quoted articles:** laws that amend other laws quote the new text, e.g. `"Art. 7º …"` (CDC arts.
  110–117, LGPD art. 60). These quoted articles belong to *another* law. A block whose text starts with
  a quote character (`"`, `“`, `”`, `'`) is **not** a new article: it is appended to the current
  article's content.
- **Constitution + ADCT:** after art. 250, the CF has the *Ato das Disposições Constitucionais
  Transitórias* (ADCT), which restarts numbering at Art. 1. **Decision for v1:** keep the ADCT in the
  CF corpus and disambiguate it with `-ADCT` suffixes (for example, `Art. 125-ADCT`). The main CF body
  still ends at Art. 250; ADCT articles form a separate namespace within the same law.
- **Legacy CLT separators:** many current caputs use `Art. 58 - A duração...` / `Art. 922 - O
  disposto...`. The spaced dash is punctuation, not an article suffix; only attached forms such as
  `Art. 58-A.` carry a letter suffix. The CLT annex starts in an `<h5>` and is a terminal boundary.
- **Split numeric labels:** LGPD Art. 57 is rendered as `Art. 5` + `7.` across inline spans. Join
  only a leading second numeric token followed by `.` or `:` before matching an article start.
- **Malformed revocation:** ECA Art. 233 has a terminal `(Revogado ...` annotation without its
  closing parenthesis; treat that terminal fragment as a revocation note so the article is dropped.
- **CLT preamble:** the Planalto page starts with the enacting decree's Art. 1/2 before the
  `CONSOLIDAÇÃO DAS LEIS DO TRABALHO` heading. **Decision for v1:** exclude that preamble from the CLT
  corpus instead of inventing a noncanonical namespace; excerpts without both headings are unchanged.
- **Vetoed / revoked articles** look like `Art. 3º (VETADO).` or `Art. 12. (Revogado pela Lei nº …)`.
  They are dropped (see §6 step 4).

### Article identifiers (one format everywhere)

Article numbers appear in many shapes: `Art. 1º`, `Art. 1o`, `Art. 1°`, `Art. 10.`, `Art. 1.000`,
`Art. 7º-A`, `art. 7`, `artigo 49`. Everything that stores, compares or looks up an article uses **one
canonical form**, produced by a single function `lawref.NormalizeArticle` in
`backend/internal/lawref/`. The parser, the article lookup (§7), the citation post-check (phase 7) and
the eval all call it. Never compare raw article strings.

- Canonical form: `Art. {number}` or `Art. {number}-{LETTERS}`: digits only (thousands dot removed),
  no `º`/`o`/`°`, letter suffix uppercase.
- Examples: `Art. 1º` → `Art. 1`; `Art. 1.000` → `Art. 1000`; `Art. 7º-A` → `Art. 7-A`;
  `art. 59-a` → `Art. 59-A`; `artigo 49` → `Art. 49`.
- Already-canonical ids round-trip unchanged, including ungrouped thousands (`Art. 1000`) and
  compound ADCT suffixes (`Art. 18-A-ADCT`, whose `ArticleNumber` suffix is `A-ADCT`).
- Number regex: `\d{1,3}(?:\.\d{3})*` then remove the dots. The Código Civil goes up to `Art. 2.046`;
  a plain `\d+` would read `Art. 1.000` as `Art. 1`.
- `chunks.article`, `expect.article` in `eval/questions.yaml` and the `GetChunksByArticle` parameter
  are always canonical. The UI shows the canonical form too (`[CC, art. 1000]` is fine).
- `lawref` also has `ArticleNumber(canonical) (int, suffix string)` for sorting and range checks.
- Verify every shape above through source inspection and representative cached-law dry runs; record the
  observed canonical ids manually. Do not create automated tests or fixtures.

---

## 5. Database schema

`backend/migrations/00001_init.sql` (goose format):

```sql
-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE laws (
  id          serial PRIMARY KEY,
  slug        text NOT NULL UNIQUE,          -- 'cdc'
  title       text NOT NULL,                 -- 'Código de Defesa do Consumidor'
  short_name  text NOT NULL,                 -- 'CDC' (used in citations)
  aliases     text[] NOT NULL DEFAULT '{}',  -- lowercase names used for article lookup
  url         text NOT NULL,
  fetched_at  timestamptz
);

CREATE TABLE chunks (
  id           bigserial PRIMARY KEY,
  law_id       int  NOT NULL REFERENCES laws(id) ON DELETE CASCADE,
  article      text NOT NULL,                -- canonical, see §4: 'Art. 49', 'Art. 7-A', 'Art. 1000'
  ordinal      int  NOT NULL,                -- position within the law (for neighbor lookup)
  part         int  NOT NULL DEFAULT 0,      -- >0 when a long article was split
  path         text NOT NULL,                -- 'Título I > Capítulo VI > Seção II'
  content      text NOT NULL,                -- clean article text shown to users
  notes        text,                         -- '(Redação dada pela Lei ...)' annotations
  source_url   text NOT NULL,                -- link to this article on Planalto (see §6 step 4)
  embed_text   text NOT NULL,                -- what was actually embedded (with context prefix)
  content_hash text NOT NULL,                -- sha256 of length-prefixed embed_text, model and dims (see below)
  embedding    vector(1024) NOT NULL,
  tsv          tsvector GENERATED ALWAYS AS (to_tsvector('portuguese', content)) STORED, -- pt_unaccent since 00003
  UNIQUE (law_id, article, part)
);

CREATE INDEX chunks_embedding_hnsw ON chunks USING hnsw (embedding vector_cosine_ops);
CREATE INDEX chunks_tsv_gin        ON chunks USING gin (tsv);
CREATE INDEX chunks_law_ordinal    ON chunks (law_id, ordinal);

-- +goose Down
DROP TABLE chunks;
DROP TABLE laws;
```

`content_hash` is SHA-256 over three fields in this order: `embed_text`, `model`, `dims`. Each field is
prefixed with its length as an unsigned 8-byte big-endian integer, so different field splits cannot
produce the same byte sequence.

> **Reconciliation note:** the applied `00001_init.sql` predates `laws.aliases` and `chunks.source_url`.
> `00002_reconcile_schema.sql` adds both columns, backfills `source_url` from `laws.url` (the parser's
> current source URL), then enforces `NOT NULL`; never edit the applied migration.

### sqlc queries (`backend/internal/store/queries/*.sql`)
- `UpsertLaw` — insert or update by slug, returns id.
- `GetLawIDBySlug(slug)` — find an indexed law before reading its chunk hashes.
- `GetChunkHashes(law_id)` — `id, article, part, content_hash` (for skip-if-unchanged and keep ids).
- `UpsertChunk` — insert every column except `tsv` (it is generated), return the inserted/updated id;
  `ON CONFLICT (law_id, article, part) DO UPDATE`.
- `UpdateChunkMetadata(id, ordinal, path, content, notes, embed_text, content_hash)` — for chunks whose
  hash did not change: refresh metadata while keeping the existing embedding. `source_url` is not part
  of this update; URL-only changes reach persisted rows through `UpsertChunk` when content changes or
  through a separately approved migration.
- `DeleteStaleChunks(law_id, keep_ids bigint[])` — delete rows of this law whose ids are not in
  `keep_ids`.
- `SearchChunks(query vector, k)` — `SELECT …, 1 - (embedding <=> $1) AS score … ORDER BY embedding <=> $1
  LIMIT $2`. Order by the **distance operator**, not by the `score` alias, or the HNSW index is not used.
- `SearchChunksFTS(query text, k)` — OR-query over the question's words (see note below), rank with
  `ts_rank_cd`, filter `tsv @@ query`.
- `SearchChunksByLaws(query vector, law_ids int[], k)` / `SearchChunksFTSByLaws(query text,
  law_ids int[], k)` — the same two searches restricted to `law_id = ANY(...)` for the phase 8
  `laws[]` filter.
- `GetChunksByArticle(law_id, article)` — all parts of one article, ordered by `part`.
- `GetChunksByOrdinalRange(law_id, from_ordinal, to_ordinal)` — every chunk between two article
  ordinals (inclusive), for explicit ranges (task 9.4).
- `ListLaws` — id, slug, short_name, aliases (loaded at API startup for article lookup; see the alias
  note below).
- `CountChunksByLaw` — slug, short_name, title, chunk count (for `GET /api/laws`).
- `GetNeighbors(law_id, ordinal, radius)` — adjacent articles (optional context expansion).

**Alias note (P4.6).** `UpsertLaw` writes only slug, title, short_name and url, so ingested laws have
an empty `aliases` array and `ListLaws` returns it empty. Until an ingest/query change is approved, the
API, eval and search commands merge each law's aliases and page URL from `data/laws.yaml` by slug; law
ids and names still come from `ListLaws`, and nothing is hard-coded.

**Full-text query note.** `websearch_to_tsquery` and `plainto_tsquery` **AND** every word, so a natural
question ("Quanto tempo dura o aviso prévio?") almost never matches any article. Build an **OR** query
instead:
```sql
to_tsquery('portuguese', replace(plainto_tsquery('portuguese', $1)::text, ' & ', ' | '))
```
If the question has only stopwords the query is empty and the search returns no rows; that is fine.
The `portuguese` config does not remove accents (`previo` ≠ `prévio`). Migration `00003_unaccent_fts.sql`
(task 9.3) adds the `unaccent` extension and a `pt_unaccent` configuration (`COPY = portuguese`, with
`unaccent, portuguese_stem` for words), regenerates `chunks.tsv` as
`to_tsvector('pt_unaccent'::regconfig, content)` and recreates `chunks_tsv_gin`; both FTS queries use
`pt_unaccent`. No embedding changes.
Task 1.4 reconciled `SearchChunksFTS` to use this OR query. Runtime hybrid retrieval and reciprocal
rank fusion remain pending in task 4.5 (phase 4).

**sqlc config** (`backend/sqlc.yaml`):
```yaml
version: "2"
sql:
  - engine: postgresql
    schema: migrations
    queries: internal/store/queries
    gen:
      go:
        package: store
        out: internal/store
        sql_package: pgx/v5
        overrides:
          - db_type: vector
            go_type:
              import: github.com/pgvector/pgvector-go
              package: pgvector
              type: Vector
```

**pgx + pgvector:** register the vector type on **every** pool connection, or queries with vectors fail
at runtime:
```go
cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
    return pgxvec.RegisterTypes(ctx, conn) // github.com/pgvector/pgvector-go/pgx
}
```

---

## 6. Ingestion pipeline (`cmd/ingest`)

```
ingest [--law cdc] [--refetch] [--dry-run] [--max-delete-ratio 0.2]
```

1. **Fetch** (`internal/planalto/fetch.go`)
   - Cache raw bytes at `backend/data/raw/<slug>.htm` (git-ignored). Skip download if cached
     unless `--refetch`.
   - Browser UA, 60 s timeout, 2 s delay between laws, retry ×3 with backoff on reset/5xx.
2. **Decode** — Windows-1252 → UTF-8.
3. **Clean** (`internal/planalto/clean.go`)
   - Remove `<strike>`, `<s>`, `<del>` and any element whose `style` contains `line-through`.
   - Drop header table (brasão / "Presidência da República"), scripts, images.
   - Extract text per `<p>` block, normalize whitespace and NBSP, keep line breaks between blocks.
     Also surface the CLT's `<h5>` `ANEXO` heading as a terminal block. `Blocks` returns the text as
     `[]string`; `BlocksWithAnchors` additionally retains each block's real `<a name>`/`<a id>` anchors
     in `Block{Text, Anchors}`.
4. **Parse structure** (`internal/planalto/parse.go`)
   - `Parse(blocks []string, law Law) ([]Article, error)` is the text-only contract and uses textual
     source fragments. `ParseWithAnchors(blocks []Block, law Law)` is the metadata-preserving variant
     used by ingest so real article anchors can be retained; `ParseWithAnchorsStats` additionally
     returns the dropped-article count for ingestion reports.
   - Normalize each block first: NBSP → space, collapse runs of whitespace, trim. Repair a split
     leading article number only when it has the shape `Art. 5 7.` / `Art. 5 7:`; ordinary prose such
     as `Art. 5 7 dias` is unchanged. Run the regexes below only on normalized text.
   - Walk blocks in order, tracking the current hierarchy from headings. Levels, highest first:
     `PARTE`, `LIVRO`, `TÍTULO`, `CAPÍTULO`, `SEÇÃO`, `SUBSEÇÃO`. A new heading **clears all lower
     levels** (a new `CAPÍTULO` clears `SEÇÃO` and `SUBSEÇÃO`).
   - Heading regex (case-insensitive, on block start):
     `^(PARTE|LIVRO|T[IÍ]TULO|CAP[IÍ]TULO|SE[CÇ][AÃ]O|SUBSE[CÇ][AÃ]O)\s+([IVXLCDM]+(?:-[A-Z])?|[ÚU]NIC[OA]|\w+)\b`.
     The heading's name ("DOS DIREITOS BÁSICOS DO CONSUMIDOR") is either the rest of the same block or
     the next block if that block is all uppercase and is not an article. Path element format:
     `Capítulo III — Dos Direitos Básicos do Consumidor` is nice but optional; plain
     `CAPÍTULO III - DOS DIREITOS BÁSICOS DO CONSUMIDOR` is acceptable. Join levels with ` > `.
   - Article start regex (on block start):
     `^Art\.?\s*(\d{1,3}(?:\.\d{3})*)(?:\s*(?:º|o|°))?(?:-\s*([A-Za-z]{1,2}))?(?:\s+-)?\s*[.:]?\s+`
     then build the canonical id with `lawref.NormalizeArticle` (§4). A suffix hyphen must attach to
     the number/ordinal; the legacy spaced dash is consumed separately and stays out of the id.
   - An article = its caput + all following blocks (`§`, incisos `I –`, alíneas `a)`, quoted text) until
     the next article start or heading.
   - Extract annotations into `notes` (case-insensitive):
     `\((Redação dada|Incluíd[oa]|Acrescid[oa]|Renumerad[oa]|Revogad[oa]|Vide|Vigência|Regulamento|Produção de efeitos?)[^)]*\)`.
     Several notes are joined with `\n`. Then normalize whitespace again. A terminal `(Revogado ...`
     fragment without `)` is also a revocation note.
   - Drop an article if, after removing notes, its text is only the article label plus `(VETADO)`,
     `VETADO`, `(Revogado)` or `Revogado` (any case, any trailing punctuation). Omit continuation
     blocks that contain only `(VETADO)`; after a veto-only caput, skip only short unnumbered
     heading-like blocks without sentence punctuation. Later operative provisions still count.
     Count dropped articles through `ParseWithAnchorsStats` and include the count in the ingestion
     report.
   - For the CLT, an `ANEXO` block is terminal: flush the current article and ignore the annex.
   - Do not treat quoted blocks as new articles (§4). For the CF, keep ADCT articles and append the
     `-ADCT` suffix to their canonical ids (§4).
   - Two chunks with the same `(article, part)` in one law → **return an error** listing them. Never
     overwrite silently.
   - **Source link:** if the article's block has a real anchor (`<a name="art49">` or similar), set
     `source_url = law.url + "#" + anchor`. Prefer an article-specific anchor; otherwise keep the
     first real anchor physically attached to the block, since Planalto sometimes uses a mistyped
     alias that still lands at the correct article. Without an anchor, use a text fragment containing
     the source-facing label with punctuation plus up to six leading caput words, for example
     `law.url + "#:~:text=" + urlencode("Art. 49. O consumidor pode desistir do contrato,")`. Bare
     labels can be repeated or fail to scroll reliably. The stored id remains canonical (`Art. 1000`).
     `Parse([]string, law)` has no anchor metadata and therefore always uses the fragment fallback;
     ingest uses `BlocksWithAnchors` + `ParseWithAnchorsStats`. Check a few links by hand per law in
     phase 2.
5. **Chunk** (`internal/rag/chunk.go`)
   - Unit = one article. If `content` > ~1,500 tokens (approx. 6,000 chars), split on `§`/inciso
     boundaries into parts (`part = 1..n`), each repeating the caput as a prefix.
   - `embed_text` = context prefix + content:
     `"{title} ({short_name}) > {path} — {article}: {content}"`
6. **Embed** (`internal/llm/embed.go`)
   - Batch 64 inputs per request, `dimensions: EMBED_DIMS`. If the provider rejects a batch as too
     large (HTTP 400/413), halve the batch and retry.
   - Retry 429/5xx/network errors with backoff 1 s, 2 s, 4 s, 8 s, 16 s, then fail.
   - Check every returned vector has exactly `EMBED_DIMS` values; otherwise fail.
7. **Store** — per law, in this order:
   1. `UpsertLaw` → `law_id`.
   2. `GetChunkHashes(law_id)` → map `(article, part) → {id, hash}`.
   3. Split parsed chunks into *unchanged* (same hash) and *changed/new*.
   4. Embed only the changed/new ones (step 6). Embedding happens **before** opening the transaction.
   5. Open a transaction: `UpsertChunk` for changed/new, `UpdateChunkMetadata` by id for unchanged,
      `DeleteStaleChunks` with every kept id, set `laws.fetched_at`. Commit.
   Before embedding, `checkDeleteRatio` aborts the law if the sync would delete more than
   `--max-delete-ratio` (default 0.2; 1 disables) of its stored chunks — a sudden drop usually means
   Planalto changed its HTML.
8. **Report** — one line per law, e.g.
   `cdc: 112 articles, 3 dropped, 114 chunks, 114 embedded, 0 unchanged, 0 deleted, 41230 tokens`.

**Dry run** (`--dry-run`) fetches (or reads the cache), parses and chunks, then prints one line per chunk
(`ordinal | article | part | path | first 120 chars`) and the report line, **without** embedding or
touching the DB. It needs neither `DATABASE_URL` nor `OPENCODE_API_KEY`. It is the main tool while
iterating on the parser.

---

## 7. Retrieval and generation (`internal/rag`)

### Retrieval (phase 4)

Built in steps, running `make eval` after each one and recording it in `docs/EVAL_LOG.md`, so each
piece's effect is visible:

1. **Vector only** (baseline): embed the question → `SearchChunks(k=TOP_K)`.
2. **Query instruction:** Qwen3-Embedding expects queries (not documents) to carry a task
   instruction. Embed the question as
   `"Instruct: {EMBED_QUERY_INSTRUCTION}\nQuery: {question}"`; documents are embedded unchanged.
   Default instruction:
   `Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem`.
   An empty `EMBED_QUERY_INSTRUCTION` disables it (for comparing).
3. **Hybrid:** run vector and full-text (`SearchChunksFTS`) in parallel, k = `RETRIEVE_CANDIDATES`
   (20) each, merge with **Reciprocal Rank Fusion**: `score = Σ 1 / (RRF_K + rank)`, `RRF_K = 60`;
   keep `TOP_K`. Legal text is full of exact terms ("aviso prévio", "usucapião") that FTS matches well.
   `MIN_SCORE` remains a vector-cosine pre-filter applied before fusion; RRF scores are used only for
   ordering and are never compared with it. If no vector candidate passes and there are no direct
   article hits, retrieval is empty for the not-found guard. `Result.Score` keeps the vector cosine;
   an FTS-only result uses zero with `Match=fts`, while fused scores remain internal to the merge.
   Because RRF favors chunks present in both lists, the best vector candidate is guaranteed a slot:
   if it falls outside `TOP_K` after fusion, it replaces the last item. `TOP_K` is unchanged.
4. **Article lookup** (`internal/rag/articleref.go`): a regex finds explicit references like
   `art. 49 do CDC`, `artigo 7º da LGPD`, `arts. 5º e 6º da CF`. The law is matched by `slug`,
   `short_name` or `aliases` (case- and accent-insensitive). Each match →
   `GetChunksByArticle`; these chunks go **first**, ahead of the RRF list, deduplicated, and the total
   is still capped at `TOP_K`. References without a recognizable law are ignored (no guessing).
   Pure function; exercise the phrasings below manually through `cmd/eval --query` and inspect direct
   hits before the merged results. Direct hits bypass `MIN_SCORE` and count as retrieval; the not-found
   guard still requires no direct hit **and** an empty vector list. A direct-only chunk has no cosine,
   so it keeps `score: 0` with the internal `match=article` (the FTS-only zero-score precedent) and its
   `url` is the law page from the catalog; the public seven-field `sources` shape is unchanged.
   `laws.aliases` is not persisted by ingest yet, so the commands merge the aliases and the law URL
   from `data/laws.yaml` into the `ListLaws` rows by slug at startup.

Article lookup matching (run on the question after lowercasing and removing accents):
1. Find `art`, `art.`, `arts.`, `artigo` or `artigos` followed by one or more article numbers
   (`\d{1,3}(?:\.\d{3})*`, optional `º`/`o`/`°`, optional `-x` suffix) separated by `,` or ` e `.
   Ranges (`arts. 5 a 7`, `ao`, `até`) are captured too (task 9.4): the pair becomes one reference
   with `RangeEnd`, and lookup resolves both endpoints to ordinals and reads every chunk between them
   with `GetChunksByOrdinalRange` (so `arts. 59 a 61 da CLT` includes 59-A and 59-B), capped at
   `TOP_K` articles from the start. A reversed range is read forwards; a missing endpoint leaves only
   the endpoint that exists.
2. Right after the numbers, look for `do|da|de|na|no` + a law name. Compare against every law's slug,
   short_name and aliases (also lowercased and unaccented); take the **longest** match.
3. No law found → ignore the reference. Normalize each number with `lawref.NormalizeArticle`.

Example table for manual verification:

| Input | Result |
|---|---|
| `o que diz o art. 49 do CDC?` | `cdc / Art. 49` |
| `artigo 7º da LGPD` | `lgpd / Art. 7` |
| `arts. 5º e 6º da Constituição` | `cf / Art. 5`, `cf / Art. 6` (alias `constituição`) |
| `art. 1.228 do código civil` | `cc / Art. 1228` |
| `art. 59-A da CLT` | `clt / Art. 59-A` |
| `o art. 5 fala de quê?` | nothing (no law named) |
| `arts. 5 a 7 da LGPD` | `lgpd / Art. 5..7` (range by ordinal) |
| `arts. 59 ao 61 da CLT` | `clt / Art. 59, 59-A, 59-B, 60, 61` |
| `artigos 1.196 até 1.224 do código civil` | first `TOP_K` articles from `cc / Art. 1196` |
| `arts. 5 a 7` | nothing (no law named) |
| `art. 49 da lei xyz` | nothing (unknown law) |
| `art. 10 do ADCT` | `cf / Art. 10-ADCT` (section alias, task 9.5) |
| `arts. 1 a 3 do Ato das Disposições Constitucionais Transitórias` | `cf / Art. 1-ADCT..3-ADCT` |
| `art. 18-a do adct` | `cf / Art. 18-A-ADCT` |

A law entry may declare `sections` in `laws.yaml` (`suffix` + `aliases`): a section alias matches like
a law name but appends `-{suffix}` to every resolved id. The CF declares `ADCT`, so the ADCT stays
inside the CF corpus (§4 decision) while `art. 10 do ADCT` resolves to `Art. 10-ADCT`.

### Neighbor expansion (task 9.6, opt-in)

`NEIGHBOR_RADIUS` (default 0 = off), `NEIGHBOR_ANCHORS` (2) and `NEIGHBOR_MAX` (2): after the ranked
`TOP_K` list, `GetNeighbors` reads the articles within the radius of the first `NEIGHBOR_ANCHORS`
results; a neighbor must share its anchor's `path` (no chapter or CF/ADCT crossing) and at most
`NEIGHBOR_MAX` chunks are appended, so `sources` may hold up to `TOP_K + NEIGHBOR_MAX` entries when
enabled (shape unchanged). Neighbors carry internal `match=neighbor` and `score: 0`, sit after the
ranked list (rank metrics unchanged) and count as retrieved for the citation post-check.

### LLM reranking (task 9.7, opt-in)

`RERANK_CANDIDATES` (default 0 = off): RRF keeps `max(TOP_K, RERANK_CANDIDATES)` candidates, then
`rag.LLMReranker` sends one non-streaming `Complete` call (CONDENSE_MODEL, temperature 0, own session
id) with the question and each candidate truncated to 600 characters, asking for a JSON array of
candidate numbers by relevance. Omitted numbers keep their RRF order after the ranked ones; a failure
or `RERANK_TIMEOUT_SECONDS` (45) timeout logs a warning and keeps the plain RRF list. The list is then
cut to `TOP_K`; direct article hits still go first; `MIN_SCORE` still filters before fusion. The
best-vector guarantee applies to the pool, and the reranker may move it below `TOP_K`. `score` stays
the vector cosine. `/api/search` stays embedding-only: it uses a copy of the retriever without the
reranker. Cross-encoders remain out of scope.

### Not-found handling (two layers)
- **Before chat/generation:** if there are no direct article hits and the best *vector* cosine score
  < `MIN_SCORE`, answer "not found" without calling the chat model. RRF scores are ranks, not similarities,
  so they are never compared with `MIN_SCORE`. Calibrate it on the eval's no-answer questions; keep it
  loose enough to preserve every answerable question, because cosine scores from this model cluster in a
  narrow band. The calibrated value is **0.68** (tasks 4.7/7.3): it sits between the highest no-answer
  best vector score (0.6676) and the lowest answerable best vector score (0.7071). When no vector
  candidate passes, retrieval is empty even if full-text returned chunks, so the not-found guard runs.
- **In the LLM:** the prompt tells the model to answer with a fixed sentence when the context is not
  enough (see the prompt below). The API checks the finished answer for that sentence and sets
  `not_found: true` in the `done` event and in the log. Nothing is buffered; the sentence is shown as is.
  Detection: lowercase both, remove accents, quotes and final punctuation, collapse whitespace, then
  `strings.Contains(answer, sentence)`.
- When the pre-check triggers, the API still emits `meta`, then `sources` as `[]`, then the fixed
  sentence as one `token` event, then `done` with `not_found: true` and zero usage.

### Law filter (phase 8)
- Optional `laws[]` (slugs) in `/api/ask` and `/api/search` restricts vector, full-text and direct
  article lookup to those laws. Handlers resolve slugs to ids through the `ListLaws` catalog during
  request validation; an unknown or empty slug is a 400 **before** condensing or any chat call, and
  duplicate slugs collapse to one id.
- Filtered vector and full-text searches use `SearchChunksByLaws` / `SearchChunksFTSByLaws`
  (`law_id = ANY($n)`). The filtered vector query runs in a transaction with
  `SET LOCAL hnsw.ef_search = max(40, RETRIEVE_CANDIDATES * 4)` (80 with the defaults), because an
  HNSW filter can otherwise return fewer than `k` rows. Direct references to laws outside the filter
  are discarded before `GetChunksByArticle`.
- Empty or absent `laws` keeps the unfiltered queries and the existing behavior. When the filter
  removes every vector candidate and there is no direct hit, the not-found guard still applies.

### Prompt (`internal/rag/prompt.go`)

System:
```
Você é um assistente que responde perguntas sobre legislação federal brasileira.
Regras:
- Responda APENAS com base nos trechos fornecidos em <contexto>.
- Se os trechos não forem suficientes, responda exatamente:
  "Não encontrei a resposta nas leis indexadas."
- Cite cada afirmação no formato [SIGLA, art. N] usando apenas artigos do contexto.
- Responda em português, de forma clara e objetiva.
- Não dê aconselhamento jurídico; informe que a resposta é informativa.
```

`rag.Citations` (task 9.2) extracts `[SIGLA, art. N]` with a multi-word `SIGLA` (up to 60 characters,
no comma or bracket), `art.`/`arts.` in any case, lists split on `,`/` e `, and ranges `N a M`
(`ao`, `até`): plain numeric ranges of up to 20 articles expand, others are checked by endpoints.

User:
```
<contexto>
[1] CDC, Art. 49 (Título I > Capítulo VI > Seção II)
O consumidor pode desistir do contrato, no prazo de 7 dias ...
[2] ...
</contexto>

Pergunta: {question}
```

### Conversation memory (`internal/rag/memory.go`)

LLMs are stateless; memory = resending recent turns. In RAG a follow-up like
"E se eu comprei na loja física?" retrieves poorly on its own, so memory has two parts:

1. **Question condensing (before retrieval).** If `history` is non-empty, call the chat model
   (non-streaming, `temperature: 0`) to produce a standalone question:
   ```
   Reescreva a última pergunta do usuário como uma pergunta independente e completa, em português,
   usando o histórico apenas para resolver referências (ex.: "isso", "e se", "nesse caso").
   Não responda a pergunta. Retorne somente a pergunta reescrita.

   <historico>
   usuário: Posso devolver um produto comprado pela internet?
   assistente: Sim, em até 7 dias [CDC, art. 49].
   </historico>

   Última pergunta: E se eu comprei na loja física?
   ```
   → `"Posso devolver um produto comprado em loja física? Existe direito de arrependimento nesse caso?"`
   - The standalone question is what gets embedded and searched.
   - On condense failure/timeout (5 s) → fall back to `last user message + original question`.
   - Use `CONDENSE_MODEL` (defaults to `CHAT_MODEL`); strip the `reasoning` field.
2. **History in the answer prompt.** The last `HISTORY_TURNS` (default 4) user/assistant pairs are
   inserted between the system message and the context block, as normal `user`/`assistant` messages.
   Assistant messages are sent as plain text (citations kept, sources not re-sent — they are
   re-retrieved).

Storage: **client-side** for v1. The frontend keeps the message list and sends `history[]` with every
request; the server is stateless. Reload = new conversation. (Server-side tables
`conversations`/`messages` are a later option.)

Window: the server truncates to the last `HISTORY_TURNS` pairs regardless of what the client sends.

**Rolling summary (task 9.9, opt-in).** With `HISTORY_SUMMARY_MAX_CHARS` > 0, when the received history
is longer than the window, `rag.SummarizeHistory` folds the messages that fall outside it into the
previous summary (one `Complete` call, CONDENSE_MODEL, 30 s timeout; bracketed citations stripped;
cut to the limit). The summary goes into the condense prompt as a `<resumo>` block before
`<historico>`, and into the answer prompt as a second system message ("Resumo da conversa anterior
(apenas contexto da conversa; não é fonte para citações): …"). The server stays stateless: it returns
the new summary in `meta` (`history_summary`, `summarized_messages` = how many leading history
messages it folded) and the client sends it back as `history_summary`, dropping those messages from
later `history`. A failed summary call logs a warning, keeps the previous summary and folds nothing.
Disabled (default), the field is ignored and the prompts are exactly the ones above.
Any history length is accepted: the server reads at most the last 40 messages (older ones are ignored
without validation) and keeps the `HISTORY_TURNS` window. The frontend sends at most the last 20
non-empty messages, each cut to 4,000 characters, so a long conversation never produces a 400.

### Chat call
- `POST {OPENCODE_BASE_URL}/chat/completions`, `model=CHAT_MODEL`, `stream: true`,
  `stream_options: {include_usage: true}`, `temperature: 0.2`.
- Headers: `x-opencode-session: <conversation_id>` (generated by the frontend once per conversation and
  sent with every request, so condense + answer calls of one conversation share it),
  `User-Agent: lei-rag/<version>`.
- Read only `delta.content`; ignore `delta.reasoning`.

---

## 8. HTTP API (`cmd/api`, Gin)

| Method | Path | Description |
|---|---|---|
| GET | `/health` | DB ping + config sanity |
| POST | `/api/ask` | SSE stream (below) |
| POST | `/api/search` | Debug: returns retrieved chunks + scores as JSON, embedding only (no chat) |
| GET | `/api/laws` | Indexed laws with chunk counts |

### `POST /api/ask`
Request:
```json
{
  "conversation_id": "7f3c2a9e-…",
  "question": "E se eu comprei na loja física?",
  "history": [
    { "role": "user", "content": "Posso devolver um produto comprado pela internet?" },
    { "role": "assistant", "content": "Sim, em até 7 dias [CDC, art. 49]. …" }
  ],
  "laws": ["cdc"]
}
```
`conversation_id` required (UUID); `history` optional (empty = first turn); `laws` optional (phase 8)
and restricts retrieval to those slugs; `history_summary` optional (≤ 4,000 chars, task 9.9, see §7).
When summarization folds history, `meta` also carries `history_summary` and `summarized_messages`
(both omitted otherwise). An unknown or empty slug returns JSON 400 before condensing,
retrieval or any chat call; `/api/search` applies the same validation.

Response: `Content-Type: text/event-stream`
```
event: meta
data: {"standalone_question":"Posso devolver um produto comprado em loja física? …"}

event: sources
data: [{"n":1,"law":"CDC","article":"Art. 49","path":"…","url":"<source_url>","score":0.71,"content":"…"}]

event: token
data: {"text":"Sim. "}

event: token
data: {"text":"O CDC garante ..."}

event: done
data: {"usage":{"prompt_tokens":812,"completion_tokens":143,"cost":0},"latency_ms":2310,"not_found":false,"invalid_citations":["[CDC, art. 50]"]}

event: error
data: {"message":"..."}
```

The current v1 `sources` shape has seven fields: `n`, `law`, `article`, `path`, `url`, `score` and
`content`. The shape is unchanged in the hybrid phase and `score` remains the vector cosine
similarity. Internal `match` metadata is not emitted; an FTS-only source has no vector score and uses
zero in the legacy numeric field, and the same zero applies to a source that only came from a direct
article lookup. Nullable scores or an emitted `match` still require an explicit later contract
revision.

`done.invalid_citations` is optional and lists the answer citations that do not match the retrieved
article set, using the original bracketed labels. It is omitted when every citation is valid (and in
the not-found path output). Laws are compared case-insensitively by `short_name`, each article is
normalized with `lawref.NormalizeArticle`, and a citation with several articles (`arts. 5º e 6º`) is
valid only when all of them were retrieved. The same list is written to the `ask request` log.

Errors before streaming starts → normal JSON `4xx/5xx` with body `{"error":"..."}`. Errors mid-stream →
`error` event, then close. "Before streaming" = everything up to and including retrieval (validation,
condense, embed, search); the first byte written is the `meta` event.
Handle client disconnect (`c.Request.Context().Done()`) by cancelling the upstream LLM call.
SSE responses also set `Cache-Control: no-cache` and `X-Accel-Buffering: no`, and flush after each event.

SSE implementation details:
- Write events by hand with one helper, `writeEvent(w, name string, v any)`: it writes
  `event: {name}\ndata: {json.Marshal(v)}\n\n` and flushes. Do not use `c.SSEvent` (it formats strings
  and structs differently). Inspect the helper and confirm its exact framing in a manual `curl -N`
  stream, including a token with an escaped newline.
- `data` is always a single line of JSON, so tokens containing newlines are safe.
- The `http.Server` must have `WriteTimeout: 0` (streams can be long); use `ReadHeaderTimeout: 10s`.

### Rate limiting (`internal/httpapi/ratelimit.go`, task 9.10)

Optional per-client token bucket on `POST /api/ask` and `POST /api/search` only, keyed by
`c.ClientIP()`. Gin trusts only `TRUSTED_PROXIES` (empty = none), so `X-Forwarded-For` cannot spoof
the key. The middleware runs after CORS and before the handler reads the body: an over-budget client
gets JSON `429 {"error":"Muitas requisições. Tente novamente em N s."}` with `Retry-After` (not
exposed to the browser; the wait is in the message) and no retrieval or provider call. Disabled by
default (`RATE_LIMIT_PER_MINUTE=0`). The frontend already shows the JSON `error` text.

### CORS (`internal/httpapi/cors.go`)

The browser calls the Go API directly from a different origin (`http://localhost:3000` →
`http://localhost:8080`), so the API must answer CORS correctly.

Why a preflight happens: `POST /api/ask` sends `Content-Type: application/json`, which is not a
"simple" request, so the browser first sends `OPTIONS /api/ask` with `Origin`,
`Access-Control-Request-Method: POST` and `Access-Control-Request-Headers: content-type`. If that
fails, the real request is never sent.

Configuration (`gin-contrib/cors`, registered before all routes so `OPTIONS` is handled):

| Setting | Value | Notes |
|---|---|---|
| `AllowOrigins` | from `CORS_ALLOWED_ORIGINS` (comma-separated), e.g. `http://localhost:3000` | Exact matches; never `*` |
| `AllowMethods` | `GET, POST, OPTIONS` | |
| `AllowHeaders` | `Content-Type` | Add others only when the frontend sends them |
| `ExposeHeaders` | none | Not needed: the stream body is readable without it |
| `AllowCredentials` | `false` | No cookies/auth. If ever `true`, origins must stay explicit |
| `MaxAge` | `12h` | Caches the preflight in the browser |

Rules:
- Startup fails if `CORS_ALLOWED_ORIGINS` is empty or contains `*`.
- Unknown origins get no `Access-Control-Allow-Origin` header (the browser blocks them). Log them at
  debug level.
- The response must include `Vary: Origin` (gin-contrib/cors does this).
- `localhost` and `127.0.0.1` are different origins. List both if you use both.
- CORS only protects browsers. It is not authentication: `curl` can still call the API.

Checks (phase 5):
```
# Preflight from an allowed origin → 204 with Access-Control-Allow-Origin: http://localhost:3000
curl -i -X OPTIONS http://localhost:8080/api/ask \
  -H "Origin: http://localhost:3000" \
  -H "Access-Control-Request-Method: POST" \
  -H "Access-Control-Request-Headers: content-type"

# Preflight from a disallowed origin → no Access-Control-Allow-Origin header
curl -i -X OPTIONS http://localhost:8080/api/ask \
  -H "Origin: http://evil.example" \
  -H "Access-Control-Request-Method: POST"
```
Run both checks manually against the local API and inspect the status and headers; do not create
`httptest` cases.

---

## 9. Frontend (`frontend/`, TanStack Start)

Single route `/`, a three-column **workspace** (Phase 10; spec in
`docs/design/OPTION_B_WORKSPACE_PLAN.md`):
- **Left rail** (`conversation-rail.tsx`): brand, "Nova consulta" (clears messages and generates a new
  `conversation_id` with `crypto.randomUUID()`), the "Conversas" list and the law list.
- **Center**: header (title from the first question or "Nova consulta", "N perguntas · N fontes",
  "x de y leis", light/dark toggle), the scrolling thread (`chat-thread.tsx`, empty state with example
  questions that only fill the composer), and the composer (`composer.tsx`: Enter sends, Shift+Enter
  new line, IME respected, auto-grows to 160 px, send turns into "Parar resposta" while streaming).
- **Right inspector** (`source-inspector.tsx`, >= 1120 px): the active source (law, article, path,
  score, full excerpt, Planalto link) and "Outras fontes" of the same answer. The page owns
  `activeSource`; a new answer auto-selects its first source, a citation chip or a source row selects
  another, and opening/starting a conversation resets it.
- Responsive: 3 columns >= 1120 px, rail + center >= 880 px, single column below with the rail in a
  native `<dialog>` drawer (menu button, "Fechar painel", Esc, backdrop; closes after a choice). Below
  1120 px each answer's inline sources panel replaces the inspector.
- Assistant message renders tokens as they arrive (Markdown). A stopped answer is kept in history
  as-is and shows "Resposta interrompida.".
- Each assistant message has its own sources: law, article, path, score (`similaridade 0,842`, or
  "busca textual" when `score === 0`), expandable article text, link to Planalto. Citations
  `[CDC, art. 49]` render as chips without brackets that select the matching source.
- Small muted line "Busca: {standalone_question}" under follow-up answers (from the `meta` event) —
  useful to see what condensing did.
- Theme: light/dark tokens in `styles.css` (`data-theme` on `<html>`), `lib/theme.ts` and an inline
  init script in `<head>` so there is no flash; the choice is stored in `localStorage["leirag-theme"]`;
  with no stored choice the OS preference is followed.
- Conversation state lives in React state and, since task 9.8, in this browser's `localStorage`
  (`lib/conversations.ts`, the only module touching it): key `lei-rag:conversations:v1` (newest first,
  capped at 50, oldest dropped when storage is full) and `lei-rag:active-conversation:v1`. A reload
  reopens the active conversation; the rail lists saved conversations to reopen or delete (deleting the
  active one starts a new conversation). Storage is read after mount (never during SSR) and written
  only after a question was sent, so opening a conversation never changes its date. Each stored
  conversation also keeps the rolling summary state of task 9.9. Nothing is stored on the server.
- Footer disclaimer: "Respostas informativas; não substituem orientação jurídica."
- Law filter: the "Leis" checklist in the rail (`law-list.tsx`) with "N trechos indexados" counts,
  loaded from `GET /api/laws` on mount. All laws start checked; a proper subset sends exactly those
  slugs in `laws[]` with every ask. When every law is checked the payload is `laws: []`, which the API
  treats as no filter and keeps the unfiltered retrieval path. The last checked law cannot be
  unchecked, so the UI never produces an ambiguous empty selection. A failed `GET /api/laws` leaves the
  filter off and offers a retry. The selection is not persisted.

Data flow:
- The browser calls the Go API **directly**: `fetch(`${import.meta.env.VITE_API_URL}/api/ask`, …)`.
  TanStack Start only serves the app; there is no server-side proxy.
- `VITE_API_URL` is set in `frontend/.env` (e.g. `http://localhost:8080`). It is public (bundled into
  client JS), which is fine: the API has no secrets in its URL.
- The Go API must allow the frontend's origin via CORS (§8). In dev, TanStack Start runs on
  `http://localhost:3000`, so `CORS_ALLOWED_ORIGINS=http://localhost:3000`.
- The `fetch` call runs only in the browser (event handler), never during SSR.
- Client parses SSE from `fetch` (`ReadableStream` + `TextDecoder`), not `EventSource`
  (EventSource can't POST). Use `fetch(..., { mode: "cors", signal })` and no `credentials`.
- `GET /api/laws` can also be called from the browser (e.g. to show which laws are indexed).

SSE client (`src/lib/ask.ts`, phase 6.2):
- `ask(request, handlers, signal)` POSTs the JSON request and dispatches `meta`, `sources`, `token`,
  `done` and `error` to optional handlers with those names.
- It keeps a text buffer, extracts complete `event:`/`data:` frames (LF, CRLF or CR separators) and
  decodes bytes with a streaming `TextDecoder`, so frames and UTF-8 sequences may split across chunks.
  Unknown events are ignored; `done` and a handled `error` are terminal.
- HTTP/network/malformed-stream failures reject with `AskError` (with `status` for HTTP errors).
  Cancelling the signal rejects with the original `AbortError`.

Sources and citations (`src/lib/lawref.ts`, `src/lib/citations.ts`, phase 6.4):
- Each assistant message keeps its own `sources` array from the `sources` event. The panel shows number,
  law, article, path, score, expandable article text and a Planalto link.
- `lawref.ts` ports `NormalizeArticle` with the same canonical rules (ordinal removal, thousands dot
  removal, uppercase suffix, canonical round-trip). `citations.ts` indexes sources by normalized
  law + article and turns a matching `[LAW, art. N]` into an in-page link. Clicking it opens the panel,
  expands and scrolls to that source and highlights it. Unmatched citations stay plain text.

Styling: Tailwind CSS 4 with the design tokens in `styles.css` (no `dark:` variants, no component
library, inline SVG icons in `components/icons.tsx`).

---

## 10. Evaluation (`backend/eval/`)

- `eval/questions.yaml`: 25–30 entries:
  ```yaml
  - q: "Qual o prazo para desistir de uma compra feita pela internet?"
    expect: [{ law: cdc, article: "Art. 49" }]
  - q: "Quanto tempo dura o aviso prévio?"
    expect: [{ law: clt, article: "Art. 487" }, { law: cf, article: "Art. 7" }]
  ```
  Cover each law; include questions using exact terms ("art. 7º da LGPD") and paraphrases;
  include 3–4 questions with **no** answer in the corpus (should trigger "not found"), written with
  `expect: []`.
- **Every `expect` must be verified against the parsed text**, never written from memory: find the
  article in the `ingest --dry-run --law <slug>` output (or in the DB) and confirm its text answers the
  question. Article numbers are canonical (§4). The user reviews the file before the baseline is run.
- **Metrics.** Results are first deduplicated by article (several parts of one article count once, at
  the rank of the best part). For each answerable question, `rank` = position of the first retrieved
  article that is in `expect`. Hit@k = share of questions with `rank ≤ k`. MRR = mean of `1/rank`
  (0 when not found within `TOP_K`). No-answer questions are excluded from Hit@k/MRR and reported
  separately.
- `go run ./cmd/eval --query "pergunta"` prints the retrieved chunks for one question (rank, law,
  article, match, vector score, first 120 chars). It is the debugging tool for phase 4 (before the API
  exists).
- Include 4–5 **follow-up** cases with a `history` field; eval condenses first, then retrieves:
  ```yaml
  - history:
      - { role: user, content: "Posso devolver um produto comprado pela internet?" }
      - { role: assistant, content: "Sim, em até 7 dias [CDC, art. 49]." }
    q: "E se eu comprei na loja física?"
    expect: [{ law: cdc, article: "Art. 49" }]
  ```
  Report follow-up metrics separately, and also with condensing disabled, to see what it adds.
- `go run ./cmd/eval` reports **Hit@1, Hit@3, Hit@6, MRR**, and lists misses with retrieved articles.
  For no-answer questions it reports how many the `MIN_SCORE` filter caught.
- Flags to compare retrieval steps (§7): `--no-instruction`, `--no-fts`, `--no-article-lookup`
  (each stage is on by default), `--no-condense` (follow-ups only). The printed `Etapas:` line shows
  the effective state of all four.
- `--laws cdc,clt` applies the same law filter as the API to any eval run; the printed `Leis:` line
  shows the effective selection (`todas` when absent). Unknown slugs exit 1.
- **Answer mode** (`--answers`, uses chat tokens): also generates each answer and reports
  - *citation validity*: share of cited articles that were in the retrieved context (the phase 7
    post-check, reused);
  - *citation recall*: share of questions whose answer cites at least one `expect` article;
  - *not-found accuracy*: no-answer questions that got the not-found sentence, and answerable ones
    that wrongly got it.
  This separates retrieval failures (right article never retrieved) from generation failures
  (retrieved but not used, or invented).
- Definitions used from 7.2 on:
  - *Citation validity:* `rag.Citations` extracts every `(law, article)` pair; pairs are deduplicated
    inside each answer. The denominator is all distinct pairs cited in the set, and a pair whose
    article label does not normalize counts as invalid. A pair is valid only when the same law
    `short_name` and article are in the retrieved context.
  - *Citation recall:* `expect` slugs are resolved to `short_name` through `data/laws.yaml` (no new
    aliases). A question counts when its answer cites at least one expected pair, even if another
    citation is invalid.
  - *Not-found:* `rag.IsNotFoundAnswer`, the same normalization `/api/ask` uses. Empty retrieval
    answers with the fixed sentence without a chat call, mirroring the API pre-check.
  - *Usage:* answer-mode totals cover the answer chat calls; prompt/completion tokens and cost are
    reported only when the provider sends them. Condense usage is not included because `Condense`
    discards it.
- Run after every change to chunking, embedding text, or retrieval. Record results in
  `docs/EVAL_LOG.md` (date, change, metrics). Run answer mode after prompt changes and at the end of
  each phase.
- `EVAL_LOG.md` entry format (newest at the bottom):
  ```markdown
  ## 2026-12-05 — vector only (baseline)
  Change: first run, vector search only.
  Config: EMBED_MODEL=qwen3-embedding-8b, EMBED_DIMS=1024, TOP_K=6, instruction=off, fts=off, lookup=off

  | set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
  |---|---|---|---|---|---|
  | single-turn | 24 | 0.54 | 0.71 | 0.79 | 0.63 |

  No-answer: 2/4 caught by MIN_SCORE=0.35.
  Misses: "Quanto tempo dura o aviso prévio?" → got CLT Art. 477, CLT Art. 491, …
  Decision: keep (baseline).
  ```
  The numbers above are an example of the format, not targets.

---

## 11. Configuration (`.env`)

See `.env.example`. The file lives at the **repo root** (`rag/.env`). The config loader looks for
`.env` in the current directory and then in parent directories (stop at the first one found), so
commands run from `backend/` find it. Real environment variables win over `.env` values. A missing
`.env` is not an error.

Required variables are checked per command, not globally: `ingest --dry-run` needs none,
`ingest` needs `DATABASE_URL` + `OPENCODE_API_KEY`, `api` and `eval` need both too. Every other variable
has the default below. Startup fails with a clear message naming the missing/invalid variable.

| Var | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | `postgres://rag:rag@localhost:5432/rag?sslmode=disable` | |
| `OPENCODE_API_KEY` | — | Secret. Never commit. Never log it. |
| `OPENCODE_BASE_URL` | `https://opencode.ai/inference/go/openai/v1/` | Go subscription path |
| `EMBED_MODEL` | `qwen3-embedding-8b` | Changing it requires full re-embed |
| `EMBED_DIMS` | `1024` | Must match `vector(N)` in schema |
| `EMBED_QUERY_INSTRUCTION` | see §7 | Prefix for query embeddings only; empty disables |
| `CHAT_MODEL` | `hy4-flash` | Models can leave the subscription — swap here |
| `CONDENSE_MODEL` | empty → use `CHAT_MODEL` | Model for follow-up rewriting |
| `HISTORY_TURNS` | `4` | Max user/assistant pairs kept from history |
| `TOP_K` | `6` | |
| `MIN_SCORE` | `0.68` | Calibrated in 4.7/7.3 with the eval; vector cosine only |
| `RETRIEVE_CANDIDATES` | `20` | k for each of vector and full-text before RRF |
| `RRF_K` | `60` | RRF constant |
| `API_ADDR` | `:8080` | Go API listen address |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:3000` | Comma-separated exact origins; `*` rejected |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` (slog) |
| `LAWS_FILE` | `data/laws.yaml` | Relative to `backend/` |
| `NEIGHBOR_RADIUS` | `0` | Adjacent articles read around each anchor; 0 disables neighbor expansion (§7) |
| `NEIGHBOR_ANCHORS` | `2` | How many top results are expanded |
| `NEIGHBOR_MAX` | `2` | Max chunks appended after `TOP_K` |
| `RERANK_CANDIDATES` | `0` | RRF candidates reordered by the LLM reranker; 0 disables (§7) |
| `RERANK_TIMEOUT_SECONDS` | `45` | Rerank call timeout; on timeout the RRF order is kept |
| `HISTORY_SUMMARY_MAX_CHARS` | `0` | Rolling summary size for older turns; 0 disables (§7, task 9.9) |
| `RATE_LIMIT_PER_MINUTE` | `0` | Per-client requests/minute on `/api/ask` and `/api/search`; 0 disables (§8) |
| `RATE_LIMIT_BURST` | `0` | Bucket size; 0 = `RATE_LIMIT_PER_MINUTE` |
| `TRUSTED_PROXIES` | empty | Comma-separated proxy addresses allowed to set the client IP via forwarding headers; empty trusts none |
| `VITE_API_URL` (frontend/.env) | `http://localhost:8080` | Go API base URL used by the browser |

---

## 12. Repository layout

```
rag/
├── AGENTS.md                 # instructions for coding agents (CLAUDE.md points here)
├── CLAUDE.md
├── .env.example
├── .gitignore
├── compose.yaml              # Podman Compose: postgres + pgvector
├── docs/
│   ├── PLAN.md               # this file
│   ├── BACKLOG.md            # historical implementation record
│   └── EVAL_LOG.md           # retrieval metrics over time
├── backend/
│   ├── go.mod
│   ├── Makefile              # db-up, migrate, sqlc, ingest, api, eval, check
│   ├── sqlc.yaml
│   ├── cmd/
│   │   ├── ingest/main.go
│   │   ├── api/main.go
│   │   ├── eval/main.go
│   │   └── search/main.go
│   ├── internal/
│   │   ├── config/           # env loading + validation
│   │   ├── lawref/           # canonical article ids (NormalizeArticle), shared by all packages
│   │   ├── planalto/         # laws.yaml loader, fetch, decode, clean, parse
│   │   ├── llm/              # embeddings + streaming chat client
│   │   ├── store/            # sqlc generated code + queries/
│   │   ├── rag/              # chunk, retrieve, memory (condense), prompt, answer
│   │   └── httpapi/          # Gin handlers, SSE
│   ├── migrations/
│   ├── data/
│   │   ├── laws.yaml
│   │   └── raw/              # cached HTML (git-ignored)
│   └── eval/questions.yaml
└── frontend/                 # TanStack Start app
```

---

## 13. Phases and acceptance criteria

Each phase is split into small **tasks**. Do them in order, one at a time, following the workflow in
`AGENTS.md`. Each task lists the files it touches, what to build, and a **Verify** step that must pass
before ticking its checkbox. Verification uses static checks, cache-only dry runs, real infrastructure,
and manual API/browser inspection as specified below; automated tests and test-only fixtures are
prohibited. A phase is done when its **Done when** passes. Don't start the next phase before that.

### Execution waves

Remaining work is executed in waves to reduce orchestration overhead. Waves group tasks only: every
original checkbox and **Verify** step remains mandatory. Task 2.8 stays independent and may be handled
separately.

| Wave | Scope | Exit gate |
|---|---|---|
| 1. Corpus reliability | 2.9 | All eight laws parse from cache with the expected final articles, clean text and working source links. |
| 2. Complete ingestion | 3.1, 3.2; revalidate 3.3 | Real provider/PostgreSQL ingest succeeds, counts match the dry run, and a second run embeds zero chunks. |
| 3. Retrieval and evaluation | 4.1, 4.2, 4.4–4.7; revalidate 4.3 | Eval set/runner, query instruction, hybrid/RRF, article lookup and first-pass calibration are measured and logged. |
| 4. API foundation | 5.1–5.4 | Server/CORS, search, prompt builder and chat client are verified against the real API/provider. |
| 5. Conversational API | 5.5–5.8 | Single-turn SSE, memory, structured logging and follow-up evaluation pass. |
| 6. Frontend chat | 6.1–6.4 | TanStack Start UI streams answers, handles history/cancellation and renders working citations. |
| 7. Quality pass | 7.1–7.3 | Citation post-check and answer-mode metrics are recorded before and after approved tuning. |
| 8. Law filters | 8.1–8.2 | API and UI filter retrieval by one or several law slugs with the expected HNSW behavior. |

Orchestration rules:

- Start with read-only parallel audits when an implementation already exists; implement only the verified
  gaps.
- One integrator owns documentation and commits. Parallel implementation must use disjoint files or
  separate worktrees/branches.
- Provider calls, database mutations, embeddings, eval runs and tuning stay sequential. Re-embedding or
  changing chunking/embed text requires explicit user approval.
- A wave is complete only when every included checklist item has current evidence. Unless explicitly
  changed, keep one commit per task; a wave is an execution batch, not a replacement acceptance item.

Commands below are written for `backend/` as the working directory unless stated otherwise.

### Phase 1 — Setup

- [x] **1.1 Postgres in Podman.** `compose.yaml` at the repo root: service `postgres`, image
  `pgvector/pgvector:0.8.7-pg19-trixie`, env `POSTGRES_USER=rag`, `POSTGRES_PASSWORD=rag`,
  `POSTGRES_DB=rag`, port `5432:5432`, named volume `pgdata` on `/var/lib/postgresql`, healthcheck
  `pg_isready -U rag -d rag` (interval 5 s).
  *Verify* (repo root): `podman compose up -d --wait`, then
  `podman compose exec postgres psql -U rag -d rag -c "CREATE EXTENSION IF NOT EXISTS vector; SELECT extversion FROM pg_extension WHERE extname='vector';"`
  prints `0.8.7`. (Postgres 18+ images store data under `/var/lib/postgresql/<major>/`; if the
  container fails to start because of the volume path, check the image docs and note the fix here.)
- [x] **1.2 Go module.** `backend/go.mod` with `module leirag` and `go 1.27`. Add sqlc and goose as
  tools: `go get -tool github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1` and
  `go get -tool github.com/pressly/goose/v3/cmd/goose@v3.30.2`. Add other dependencies only in the task
  that first imports them (`go mod tidy` drops unused ones).
  *Verify:* `go tool sqlc version` and `go tool goose --version` print the pinned versions.
- [x] **1.3 Config loader.** `internal/config/config.go`: `Load() (Config, error)` reads every variable
  in §11 with its default and type (`int`, `float64`, `[]string` for `CORS_ALLOWED_ORIGINS`,
  `CONDENSE_MODEL` falling back to `CHAT_MODEL`), plus `RequireDB()` / `RequireLLM()` methods that return
  an error naming the missing variable. `.env` lookup rules in §11. Validate: `EMBED_DIMS > 0`,
  `TOP_K > 0`, `0 ≤ MIN_SCORE ≤ 1`, no `*` in CORS origins.
  *Verify:* inspect the loader against every §11 variable and validation branch. Manually run a real
  command with defaults and selected overrides, then with an invalid number, a wildcard CORS origin,
  and a missing required key; confirm the observed values or named errors and record them in
  `BACKLOG.md`. Run `make check`.
- [x] **1.4 Migration + sqlc.** Reconcile the schema with §5; `sqlc.yaml` as §5;
  `internal/store/queries/laws.sql` and `chunks.sql` with the queries in §5 (all of them now, even ones
  used later, so the schema is checked once). The applied `00001_init.sql` lacks `laws.aliases`: add it
  with a new migration and never edit the applied migration. Commit the generated code.
  *Verify:* `go tool goose -dir migrations postgres "$DATABASE_URL" up` succeeds;
  `podman compose exec postgres psql -U rag -d rag -c "\d chunks"` shows both indexes and `tsv`;
  `go tool sqlc generate` has no errors; `go build ./...` passes. This also covers the sqlc + Postgres 19
  and HNSW compatibility checks from §2. Record the outcome in §2.
- [x] **1.5 Makefile.** `backend/Makefile` with the targets listed in `AGENTS.md` → Commands. It loads
  `../.env` if present (`-include ../.env` + `export`). Recipes must work in Git Bash on Windows (no
  bash-only syntax beyond POSIX sh).
  *Verify:* `make db-up migrate sqlc check` runs cleanly from `backend/`; inspect `make -n` to confirm
  the exported environment and that no automated-test target is invoked.
- **Done when:** `make db-up migrate` creates the tables; `go build ./...` and `go vet ./...` pass.

### Phase 2 — Fetch + parse (no embeddings)

- [x] **2.1 `laws.yaml` + loader.** `data/laws.yaml` with all 8 laws from §4: `slug`, `title`,
  `short_name`, `url`, `aliases` (lowercase). Loader `internal/planalto/laws.go`:
  `LoadLaws(path) ([]Law, error)`; error on duplicate slug or empty field.
  *Verify:* run a cache-only ingest dry run for all eight laws so `LoadLaws` reads the repository
  catalog, inspect every required field/alias, and review the duplicate-slug and empty-field error
  paths in source. Record the observed law count and slugs; run `make check`.
- [x] **2.2 Canonical article ids.** `internal/lawref/lawref.go`: `NormalizeArticle`, `ArticleNumber`
  (§4).
  *Verify:* inspect `NormalizeArticle` and `ArticleNumber`, then manually confirm every §4 example
  through representative cached-law dry runs or a documented read-only inspection of parsed output.
  Record the canonical ids and numeric/suffix results; run `make check`.
- [x] **2.3 Fetcher with cache.** `internal/planalto/fetch.go`: `Fetcher{Client *http.Client, CacheDir,
  UserAgent string, Delay time.Duration}` and `Get(ctx, slug, url string, refetch bool) ([]byte, error)`.
  Cache hit → read the file, no request. Rules in §6 step 1. Use a current desktop Chrome UA string.
  *Verify:* review the cache, retry/backoff, timeout, delay, and browser User-Agent branches in source.
  Once, by hand: `go run ./cmd/ingest --law cdc --dry-run` creates
  `data/raw/cdc.htm`; a second run with network access blocked logs a cache hit and makes no request.
  Record both outputs and run `make check`.
- [x] **2.4 Decode + clean.** `internal/planalto/clean.go`: `Decode([]byte) (string, error)`
  (Windows-1252 → UTF-8) and `Blocks(html string) ([]string, error)` (§6 steps 2–3).
  *Verify:* inspect the decoder/cleaner branches, then use cached CDC and LGPD dry runs to confirm
  correct accents and the absence of text marked by `<strike>`, `<s>`, `<del>`, and `line-through` in
  the source HTML. Spot-check representative output against Planalto in the browser; record the
  observations and run `make check`. Do not create fixtures.
- [x] **2.5 Test-only fixture retirement.** The former real-fixture task is complete as a policy
  change: all test-only fixtures/goldens and their binary `.gitattributes` rule have been removed.
  Historical creation and byte-level verification remain recorded in `BACKLOG.md`; no replacement
  fixtures may be created.
  *Verify:* a filesystem search under `backend/internal/` for `*_test.go`, `testdata/`, and `*.golden`
  prints nothing, and `make check` passes.
- [x] **2.6 Parser.** `internal/planalto/parse.go`: `Parse(blocks []string, law Law) ([]Article, error)`
  with `Article{Article, Ordinal, Path, Content, Notes, SourceURL}`, following every rule in §6 step 4
  (source link included). `ParseWithAnchors` preserves real source anchors alongside the text-only
  contract, and `ParseWithAnchorsStats` supplies the dropped-article report count.
  *Verify:* run cache-only dry runs and manually inspect: CDC Art. 49 content and path;
  `Art. 7-A`-style ids; `Parágrafo único` stays inside its article; incisos stay inside; notes extracted
  and removed from content; vetoed and revoked articles dropped; quoted article not split out; CF keeps
  ADCT articles with `-ADCT` suffixes;
  `Art. 1.000` → `Art. 1000`. Review the duplicate-id error path in source and confirm the ingest
  duplicate guard is reached before provider/database work. Record the dry-run observations and run
  `make check`; do not create fixtures.
- [x] **2.7 Chunker.** `internal/rag/chunk.go`:
  `ChunkArticles(articles []Article, law Law, model string, dims int) []Chunk`, §6 step 5.
  Go types and functions share a package namespace, so the existing `ChunkArticles` name is retained
  alongside `type Chunk`; model and dimensions are required by the §5 `content_hash`.
  *Verify:* inspect short-article and split paths in source. In a real ingest, confirm short articles
  use `part = 0`, long articles split on `§`/inciso boundaries into contiguous parts `1..n`, every part
  repeats the caput, and stored `embed_text` exactly matches §6 step 5. When a safe boundary exists,
  confirm parts stay within the ~6,000-character target; indivisible units or articles without a safe
  boundary may exceed it and must be recorded rather than cut mid-unit. Record the report/database
  observations and run `make check`; do not create synthetic fixtures.
- [x] **2.8 `cmd/ingest --dry-run`.** Flags `--law`, `--dry-run`, `--refetch`; output format in §6.
  *Verify:* `go run ./cmd/ingest --law cdc --dry-run` runs without `.env`.
- [x] **2.9 All 8 laws.** Run the dry run for every law and fix the parser, verifying each fix with
  cache-only dry runs and manual browser inspection rather than new fixtures or automated tests, until
  the checks below pass. Expected last article in each law's main body: CF 250,
  CDC 119, CLT 922, CC 2046, CP 361, LGPD 65, ECA 267, Inquilinato 90. CF ADCT articles are additional
  and must use the `-ADCT` suffix.
  *Verify per law:* no error; the highest main-body article number equals the expected last article; no line
  contains `(VETADO)` as the whole content; no garbled accents (`Ã§`, `Ã£`, `�`); spot-check 3 articles
  against Planalto in the browser (text matches, struck text absent, source link opens the right spot).
- **Done when:** `ingest --dry-run --law cdc` prints 118 kept article labels (130 source starts
  minus 12 wholly vetoed articles; 119 base numbers plus suffixed articles before drops) with correct
  paths, no revoked text, correct accents; Art. 49 and Art. 6 match Planalto and their source links
  work; all 8 laws pass 2.9. Parsed article counts per law are recorded in §4's table.

### Phase 3 — Embed + store

- [x] **3.1 Embeddings client.** `internal/llm/llm.go` defines
  `type Embedder interface { Embed(ctx context.Context, inputs []string) ([][]float32, Usage, error) }`.
  `internal/llm/embed.go` implements it with `openai-go/v3` (base URL, key, model, dims from config),
  batching and retries from §6 step 6. No fake implementation is kept.
  *Verify:* inspect batching, retry, cancellation, and vector-validation branches in source. Make one
  deliberate real-provider call that embeds `"teste"` and prints `len = 1024`; for a larger manual
  batch, record the observed request grouping. Run `make check` and document the provider output.
- [x] **3.2 Store sync.** `internal/rag/ingest.go` (or `cmd/ingest`): the per-law algorithm in §6 step 7,
  using `Embedder` and the sqlc queries; pgx pool with `AfterConnect` registering pgvector (§5).
  *Verify:* against Podman Postgres with the real provider, run a first sync and record N inserted chunks;
  run a second sync and confirm 0 embeddings and unchanged ids/hashes. In a disposable manual scenario,
  change one cached article and confirm exactly 1 re-embed, then remove it and confirm exactly 1 stale
  deletion; restore the cached source/corpus afterward. Record SQL counts, ingest reports, and provider
  usage, then run `make check`. Do not create integration-test files or fake embedders.
- [x] **3.3 Full ingest.** `make ingest` for all laws.
  *Verify:* report lines printed; second `make ingest` reports `0 embedded` for every law;
  `SELECT l.slug, count(*) FROM chunks c JOIN laws l ON l.id = c.law_id GROUP BY 1;` matches the dry-run
  chunk counts.
- **Done when:** full ingest completes, the second run embeds 0 chunks, DB counts match the dry run.

### Phase 4 — Retrieval + eval

- [x] **4.1 Eval set.** `eval/questions.yaml` with 25–30 entries as described in §10: ≥ 2 per law,
  ~5 with explicit article references, 3–4 with `expect: []`. Every `expect` checked against the dry-run
  output (§10). **Stop and ask the user to review the file** before 4.3.
  *Verify:* manually inspect every `expect.law` against `laws.yaml`, confirm every `expect.article` is
  already canonical, and confirm each expected article answers its question using dry-run output or the
  DB. Record the review and obtain the user's review before 4.3; run `make check`.
- [x] **4.2 Retriever + `cmd/eval`.** `internal/rag/retrieve.go`:
  `Retriever.Retrieve(ctx, question string, opts Options) ([]Result, error)` where `Options` has
  `Instruction`, `FTS`, `ArticleLookup` booleans (all off for now). `cmd/eval` loads the questions, runs
  retrieval, prints the metrics table (§10) and misses; `--query` mode; flags `--no-instruction`,
  `--no-fts`, `--no-article-lookup` (unimplemented steps are simply off).
  *Verify:* run `make eval` and `go run ./cmd/eval --query "..."`; manually recompute Hit@k/MRR from
  the printed ranks for a small documented subset, inspect misses/no-answer output, and confirm the
  disabled-step flags are accepted. Record the results and run `make check`.
- [x] **4.3 Baseline (vector only).** Run `make eval`, append the entry to `docs/EVAL_LOG.md`.
- [x] **4.4 Query instruction.** Implement §7 step 2. Run eval with and without `--no-instruction`;
  log both.
- [x] **4.5 Hybrid (FTS + RRF).** `internal/rag/rrf.go`: pure function
  `MergeRRF(vector, fts []Result, k int, topK int) []Result` setting `match` (`vector`/`fts`/`both`) and
  keeping the vector score. Inspect a hand-computed merge example in source review, then compare manual
  `--no-fts`/hybrid eval output for ordering, deduplication, and `match`. Run eval and log it.
- [x] **4.6 Article lookup.** `internal/rag/articleref.go` (§7 step 4); manually run every example in
  §7 through `cmd/eval --query`, confirming direct hits first, deduplication, and the `TOP_K` cap.
  Run eval and log it.
  *Verified 2026-11-30:* lookup on vs off moved single-turn Hit@1 0.7917 → 0.8333, Hit@3 0.9583 →
  1.0000 (Hit@6 1.0000) and MRR 0.8764 → 0.9097; follow-ups stayed 0.6000/1.0000/1.0000 with MRR
  0.7667; 4/4 no-answer questions abstained and the single condense fallback remained in both runs.
  Only CC Art. 389 changed rank (5 → 1). All seven §7 examples were run through `cmd/eval --query`;
  a `MIN_SCORE=0.99` run proved direct hits bypass the pre-filter, and `--no-article-lookup` disabled
  them. Output and limitations are in `EVAL_LOG.md`.
- [x] **4.7 Calibrate `MIN_SCORE` (first pass).** From the eval output, print the best vector score of
  each answerable and each no-answer question; pick a value that keeps all answerable questions above
  it (loose filter, §7). Write the value in `.env.example` and the reasoning in `EVAL_LOG.md`.
  *Verified 2026-11-30 during 7.3:* best vector scores were printed for all 24 answerable and 4
  no-answer single-turn questions (answerable 0.7071–0.8920, no-answer 0.4914–0.6676). `0.68` was
  persisted in `.env.example` and `config.go`; the full table and reasoning are in `EVAL_LOG.md`.
- **Done when:** all rows are in `docs/EVAL_LOG.md` and the final setup reaches Hit@6 ≥ 0.8. Keep a step
  only if it helps (or is neutral and needed, like article lookup for exact references). If Hit@6 stays
  below 0.8, stop and report the misses to the user instead of tuning blindly.
  *Revalidated 2026-11-30 after 4.6:* the final setup (instruction + hybrid + lookup, `MIN_SCORE=0.68`)
  reaches Hit@6 1.0000 and Hit@3 1.0000 on single-turn questions and Hit@6 1.0000 on follow-ups.
  **Phase 4 is complete.**

### Phase 5 — API with streaming + conversation memory

- [x] **5.1 Server skeleton.** `internal/httpapi/server.go` (`NewRouter(deps) *gin.Engine`),
  `cors.go` (§8), `cmd/api/main.go` (`http.Server` settings from §8, graceful shutdown on Ctrl+C).
  Routes `GET /health`, `GET /api/laws` and the legacy `POST /api/ask`.
  *Verify:* start the real API and run both manual `curl` preflight checks in §8 (allowed → 204 plus
  `Access-Control-Allow-Origin`; disallowed → no allow-origin header). Request `/health` and
  `/api/laws`, inspect their status/JSON, and confirm `/api/ask` reaches the wired handler with a real
  request. Record headers/bodies and run `make check`; no fakes or `httptest`.
  *Reconciliation note (2026-11-30):* the requested P5.1 scope also audited the existing prompt
  builder, chat streamer and first-turn `/api/ask` path. Real SSE/provider smoke checks passed; the
  evidence and the inherited P4.2 source-URL limitation are recorded in `BACKLOG.md`.
- [x] **5.2 `POST /api/search`.** Body `{"question": "...", "laws": []}`; returns
  `{"results": [...same fields as the sources event...]}`. No LLM except the embedding. `laws` is
  accepted but ignored until phase 8.
  *Verify:* with the real API, use `curl` to check success, empty results, an invalid/overlong question,
  malformed JSON, and a controlled retrieval failure. Assert the seven-field JSON shape by inspection
  and confirm from source/logs that search never dispatches the ask/chat handler. Record status/bodies
  and run `make check`; no fake searcher.
  *Reconciliation note (2026-11-30):* the existing handler already met this contract; no code change
  was needed. Real API/provider smoke checks and the metadata-only no-chat observation are recorded
  in `BACKLOG.md`.
- [x] **5.3 Prompt builder.** `internal/rag/prompt.go`:
  `BuildMessages(question string, history []Turn, results []Result) []Message` (system, history, user
  with `<contexto>`), exactly the texts in §7.
  *Verify:* inspect `BuildMessages` against the exact §7 system text, history/context ordering, and
  empty-context construction; `/api/ask` cannot reach an empty context because its not-found pre-check
  returns first. Use real `/api/ask` requests only for no-history and multiple-context construction,
  with provider-request observation or debug logging that never exposes secrets. Confirm history
  ordering in source now and in a real follow-up when 5.6 lands. Record the comparison and run
  `make check`; no golden files.
  *Reconciliation note (2026-11-30):* the existing builder already met this contract; no code change
  was needed. Source inspection confirmed the exact system text, ordering and empty-context output.
  A real no-history `/api/ask` request produced six context blocks; sanitized provider metadata and the
  independent review are recorded in `BACKLOG.md`.
- [x] **5.4 Chat streaming client.** `ChatStreamer` interface in `internal/llm/llm.go`:
  `Stream(ctx, req ChatRequest, onToken func(string) error) (Usage, error)` and
  `Complete(ctx, req ChatRequest) (string, Usage, error)` (for condense). Headers from §7 "Chat call".
  Only `delta.content` is forwarded. No fake implementation is kept.
  *Verify:* inspect the streaming/completion branches, then make deliberate real-provider calls for
  both `Stream` and `Complete`. Confirm content-only token forwarding, final usage, configured models,
  `x-opencode-session`, and project User-Agent through client output and a metadata-only local proxy or
  provider logs. Record observations and run `make check`; no recorded-stream server or fake.
  *Reconciliation note (2026-11-30):* the existing client already met this contract; no code change
  was needed. Deliberate real-provider `Stream` and `Complete` calls returned content and usage, while
  sanitized proxy metadata confirmed configured models, both headers, content-only streaming and no
  exposed reasoning. Independent review and full evidence are recorded in `BACKLOG.md`.
- [x] **5.5 `POST /api/ask` (single turn).** Request validation (§3 step 1), retrieval, not-found
  pre-check, events `meta → sources → token… → done`, `error` event, disconnect cancels upstream.
  `meta.standalone_question` equals the question when there is no history.
  *Verify:* use real `curl -N` requests to confirm the exact `meta → sources → token… → done` sequence,
  `meta.standalone_question`, the seven-field sources shape, exact `event:`/`data:` framing including an
  escaped newline, JSON error/SSE error behavior, and disconnect cancellation. Force the not-found
  pre-check in a local smoke process and confirm through a metadata-only proxy/logs that no chat request
  occurs. Record the raw stream and run `make check`; no fake retriever/streamer.
  *Reconciliation note (2026-11-30):* the existing handler already met this contract; no code change
  was needed. Real API/provider smokes covered validation, success, not-found without chat, disconnect
  cancellation, a controlled database failure and an SSE `error` event from a real provider 401. Sanitized
  proxy metadata and independent review are recorded in `BACKLOG.md`.
- [x] **5.6 Conversation memory.** `internal/rag/memory.go`: `TruncateHistory`, `Condense` (§7) with
  5 s timeout and fallback.
  *Verify:* inspect truncation/condense control flow, then use real `/api/ask` requests to confirm that
  history is cut to the last `HISTORY_TURNS`, empty history skips condensing, and controlled condense
  error/timeout cases use the fallback standalone question. Observe request counts/metadata without
  logging secrets or full history; record the streams and run `make check`.
  *Reconciliation note (2026-11-30):* `TruncateHistory` and `Condense` were added, and `/api/ask` now
  condenses follow-ups before retrieval and resends the truncated history in the answer prompt. Empty
  history remains a pure first turn. The §3 validation cap still rejects histories larger than the
  window, so over-window truncation was verified by source inspection and a direct manual call; real
  API requests confirmed the window, condense ordering and both fallback paths. Evidence and the
  independent review are recorded in `BACKLOG.md`.
- [x] **5.7 Logging.** One `slog` record per request with the fields in §3 step 10. Never log the API key
  or full history.
  *Verify:* inspect the log call and manually exercise success, validation failure, retrieval failure,
  and not-found requests. Confirm one structured record per request, the planned fields, and absence of
  secrets/full history; record redacted samples and run `make check`.
  *Reconciliation note (2026-11-30):* the API now installs a JSON `slog` handler from `LOG_LEVEL` and
  emits exactly one `ask request` record per request with the §3 fields. Real smokes covered success,
  validation failure, retrieval failure, not-found and a follow-up; no history array, Authorization or
  API key was logged. Redacted samples and independent review are recorded in `BACKLOG.md`.
- [x] **5.8 Follow-up eval.** Add the 4–5 follow-up cases (§10); `make eval` reports them with and
  without condensing (`--no-condense`). Log in `EVAL_LOG.md`.
  *Reconciliation note (2026-11-30):* five verified follow-up cases and separate single-turn/follow-up
  reports were added. Real condense-on and `--no-condense` runs both exited 0; condensing worsened
  follow-up Hit@3/Hit@6 and introduced one miss, recorded without tuning in `EVAL_LOG.md`. The missing
  CDC Art. 49 was reviewed by the Phase 5 exit audit below.
- **Done when:** `curl -N -X POST localhost:8080/api/ask -H "Content-Type: application/json"
  -d '{"conversation_id":"…","question":"..."}'` streams `meta → sources → token… → done`; an off-topic
  question returns the not-found message without a chat call; the follow-up "E se eu comprei na loja
  física?" (with CDC history) retrieves CDC articles.
  *Exit review (2026-11-30):* the literal criterion is met. A real `/api/ask` smoke with CDC history
  condensed the follow-up into "Posso devolver um produto comprado em uma loja física?" and returned
  six sources, all from the CDC (Arts. 18, 12, 54-F, 6, 58 and 26); CDC Art. 49 was not among them and
  the answer was the fixed not-found sentence. The stricter reading recorded during P5.8 — requiring
  Art. 49 itself — was not part of the original Done-when text and is withdrawn. The recall miss is
  carried to the Phase 7 quality pass (7.3) instead of blocking this phase. **Phase 5 is complete.**

### Phase 6 — Frontend (chat)

- [x] **6.1 Scaffold.** Official TanStack Start template in `frontend/` (React, TypeScript, Tailwind, no
  extra add-ons), bumped to the versions in §2. Dev server on port 3000. `frontend/.env.example` with
  `VITE_API_URL=http://localhost:8080`. TypeScript 7 check from §2; record the outcome there.
  *Verify:* `npm run build` and `npx tsc --noEmit` pass; `npm run dev` shows the page.
- [x] **6.2 SSE client.** `frontend/src/lib/ask.ts`: `ask(req, handlers, signal)` using `fetch` +
  `ReadableStream` (§9), parsing `event:`/`data:` frames that may be split across chunks.
  *Verify:* inspect the frame buffer and UTF-8 decoder, then verify in the browser with DevTools network
  throttling: `event:`/`data:` frames split across chunks, multi-byte Portuguese text, stop/cancel, and
  malformed/error events. Record the observed console/network behavior; do not add Vitest or other
  automated tests.
- [x] **6.3 Chat UI.** Route `/` with everything in §9 (messages, streaming Markdown, Parar, Nova
  conversa, history, `conversation_id`, disclaimer, "Busca:" line).
  *Verify:* run `npm run build`, then exercise every interaction manually in the browser, including
  stop/new conversation and a follow-up; record the observed UI behavior and console output.
- [x] **6.4 Sources and citations.** Per-message sources panel; `[CDC, art. 49]` in the answer links to
  the matching source (match with the same normalization as `lawref`, ported to TS in
  `frontend/src/lib/lawref.ts`).
  *Verify:* manually ask questions that produce multiple sources and citations, expand source text,
  and open every Planalto link. Confirm citation links select the matching normalized article and
  record the browser/console observations.
- **Done when:** asking "Posso devolver um produto comprado pela internet?" streams an answer citing
  `[CDC, art. 49]` with a working source link; the follow-up "E se eu comprei na loja física?" answers
  in context (showing the rewritten search question); the browser console has no CORS errors and
  DevTools → Network shows the `OPTIONS` preflight with `204`.

**Verified on 2026-11-30:** the hybrid RRF step now guarantees the best vector candidate a slot. The
canonical question streamed an answer citing `[CDC, art. 49]`, the UI linked that citation to source 6
(`CDC, Art. 49`), the follow-up showed `Busca: Posso devolver um produto comprado em uma loja física?`
and answered in context, the console had no errors, and the preflight returned `204`. **Phase 6 is
complete.**

### Phase 7 — Quality pass

- [x] **7.1 Citation post-check.** `internal/rag/citations.go`: extract citations with
  `\[([A-Za-z]+),\s*arts?\.\s*([^\]]+)\]`, normalize law (short_name, case-insensitive) and article
  (`lawref`), compare with the retrieved set. Invalid citations are logged and listed in
  `done.invalid_citations` (new optional field; update §8).
  *Verify:* inspect extraction/normalization and manually exercise valid, wrong-article, unknown-law,
  and `arts. 5º e 6º` citations through real API/eval answer output. Confirm invalid citations are logged
  and listed in `done.invalid_citations`; record redacted examples and run `make check`.
  *Verified on 2026-11-30:* the real aviso-prévio answer cited only retrieved CLT Art. 487 and CF Art. 7,
  so `done.invalid_citations` was omitted and the log recorded `[]`; controlled pure-function cases
  covered valid, wrong-article, unknown-law and multi-article citations. Evidence is in `BACKLOG.md`.
- [x] **7.2 Eval answer mode** (`--answers`): citation validity, citation recall, not-found accuracy
  (§10). Log a "before tuning" entry.
  *Verified on 2026-11-30:* `go run ./cmd/eval --answers` generated 33 answers (28 single-turn + 5
  follow-ups) with the real provider and the `/api/ask` prompt; retrieval metrics were unchanged.
  Single-turn: citation validity 28/28 pairs, 20/24 recall, not-found 4/4 correct and 0/24 wrongly
  not-found. Follow-ups: 8/8 pairs, 5/5 recall, 0 answers wrongly not-found. A `--no-condense` run
  produced one real undue not-found, `--query --answers` was rejected with exit 1, and the refactored
  `rag.Citations`/`InvalidCitations` kept the 7.1 behavior in manual pure-function checks. Evidence is
  in `BACKLOG.md` and `EVAL_LOG.md`.
- [x] **7.3 Tuning.** Try `MIN_SCORE`, `TOP_K`, `RETRIEVE_CANDIDATES`, embed-text prefix, query
  instruction and chunk splitting, **one change at a time**, logging each run. Changing the embed-text
  prefix or chunking re-embeds everything: ask the user first.
  *Verified 2026-11-30:* one controlled experiment (`MIN_SCORE` 0.35 → 0.68) raised single-turn Hit@1
  0.6667 → 0.7917, Hit@3 0.8333 → 0.9583 and MRR 0.7653 → 0.8764, raised follow-up Hit@3 0.8000 →
  1.0000 and MRR 0.7000 → 0.7667, removed all four no-answer false positives and kept Hit@6 1.0000 with
  zero misses. `TOP_K`, `RETRIEVE_CANDIDATES` and the query instruction were not changed; embed-text
  prefix and chunk splitting would require a re-embed and were not attempted. Answer-mode metrics before
  and after are in `EVAL_LOG.md`.
- **Done when:** answer-mode metrics are recorded in `EVAL_LOG.md` before and after tuning.
  **Verified 2026-11-30:** both `--answers` runs exited 0; validity was 1.0000 before and after
  (28/28 → 31/31 single-turn, 8/8 → 7/7 follow-ups), recall stayed 20/24 single-turn and 5/5
  follow-ups, and not-found stayed 4/4 correct and 0/24 wrong. **Phase 7 is complete.**

### Phase 8 — Law filters

- [x] **8.1 API.** Optional `laws[]` (slugs) in `/api/ask` and `/api/search`; unknown slug → 400. Add a
  `law_id = ANY($n)` filter to the three retrieval queries (new sqlc queries or a nullable array
  parameter). With HNSW, a filter can return fewer than `k` rows: set `hnsw.ef_search` to at least
  `RETRIEVE_CANDIDATES * 4` in that query's transaction (`SET LOCAL`), or enable iterative scans
  (`SET LOCAL hnsw.iterative_scan = relaxed_order`, pgvector ≥ 0.8).
  *Verified 2026-11-30:* added `SearchChunksByLaws` and `SearchChunksFTSByLaws`; filtered vector
  queries run in a transaction with `SET LOCAL hnsw.ef_search = 80` (the higher of 40 and
  `RETRIEVE_CANDIDATES * 4`), and direct article references outside the filter are dropped. Real API
  checks: `/api/search` with `laws:["cdc"]` returned six CDC sources, `laws:["cdc","clt"]` returned
  only selected laws, `laws:["CDC"]` resolved case-insensitively, `laws:["xyz"]` and `[""]` returned
  400, and `/api/ask` with `laws:["clt"]` streamed six CLT-only sources while `laws:["cdc"]` on an
  aviso-prévio question abstained without a chat call. `cmd/eval --laws` matched the same behavior and
  an unknown slug exited 1. `EXPLAIN` with sequence scans disabled and sorting discouraged used
  `Index Scan using chunks_embedding_hnsw ... Filter: (law_id = ANY (...))`; `SET LOCAL` reported 80.
  Unfiltered eval metrics were unchanged. Full evidence is in `BACKLOG.md` and `EVAL_LOG.md`.
- [x] **8.2 UI.** Checkboxes for laws (from `GET /api/laws`), sent with every request.
  *Verify:* manually select/deselect laws in the browser, inspect request payloads in DevTools, and
  confirm displayed sources obey the selection; record console/network observations.
  *Verified 2026-11-30:* real Edge headless browser against the dev server and API (CDP). The page
  loaded eight checkboxes all checked (`8/8`); deselecting all but CLT left `clt` checked and
  disabled (last box), and the `/api/ask` payload was
  `{"question":"Quanto tempo dura o aviso prévio?","history":[],"laws":["clt"],…}` with six CLT-only
  sources. After "Nova conversa", selecting only CDC sent `laws:["cdc"]` and returned six CDC sources
  with CDC Art. 49 first. The last checked box stayed checked and disabled after a click, and the
  console had zero errors. `npx tsc --noEmit` and `npm run build` exited 0. Details in `BACKLOG.md`.
- **Done when:** filtering by `cdc` only ever returns CDC sources, and still returns `TOP_K` results.
  *Verified 2026-11-30:* `/api/search`, `/api/ask` and the browser UI with `laws:["cdc"]` returned
  only CDC sources and six results. **Phase 8 is complete.**

### Phase 9 — Later/optional items (approved 2026-11-30)

Decisions taken with the user on 2026-11-30: provider-paid verification (`make eval` and `--answers`)
is approved for these tasks; ADCT gets a query-side alias instead of a separate law; conversations are
kept in the browser (`localStorage`), not in server tables; rate limiting, container images, an ingest
deletion guard and older-turn summarization are in scope. New retrieval stages are opt-in through
config and default to off, so the default `/api/ask` behavior and eval baseline stay unchanged.

- [x] **9.1 History truncation.** The API reads only the last 40 history messages (older ones ignored,
  not validated) and keeps the `HISTORY_TURNS` window instead of returning 400 for long
  conversations; the frontend sends at most the last 20 non-empty messages, each cut to 4,000
  characters. *Verify:* real API: 12 messages with an invalid last role → 400 naming `history[12]`;
  50 messages with an invalid first role plus `laws:["xyz"]` → the law 400 (old entry ignored);
  10-message follow-up streams `meta`/`sources`/`token`/`done`. `make check`, `tsc` exit 0.
- [x] **9.2 Citation post-check coverage.** `citationRE` accepts multi-word short names (`Lei do
  Inquilinato`) and `Art.`/`Arts.` in any case; article lists accept ranges (`5º a 7º`; plain numeric
  ranges up to 20 expand article by article, others check both endpoints). The frontend linker
  (`citations.ts`) already accepted multi-word names and any case, so it is unchanged.
  *Verify (2026-11-30):* throwaway program over `Citations`/`InvalidCitations` (removed) and
  `cmd/eval --answers`: recall 20/24 → 24/24, validity 36/36; details in `EVAL_LOG.md`.
- [x] **9.3 Accent-insensitive full-text.** Migration `00003`: `unaccent` + `pt_unaccent` config,
  `chunks.tsv` regenerated with it; FTS queries use `pt_unaccent`. No re-embed.
- [x] **9.4 Article ranges.** `arts. 5 a 7 da LGPD` expands by ordinal through
  `GetChunksByOrdinalRange`, capped at `TOP_K` articles. *Verify:* `cmd/eval --query` on the §7 range
  rows; `make eval` unchanged (no eval question uses a range).
- [x] **9.5 ADCT query alias.** `do ADCT` / `ato das disposições constitucionais transitórias` resolve
  to CF ids with the `-ADCT` suffix through a `sections` entry in `laws.yaml`. No re-embed, no schema
  change. *Verify:* `--query` on the §7 ADCT rows; `make eval` unchanged.
- [x] **9.6 Neighbor expansion (opt-in).** `NEIGHBOR_RADIUS` (default 0) adds adjacent articles of the
  top results through `GetNeighbors`.
- [x] **9.7 LLM reranking (opt-in).** `RERANK_CANDIDATES` (default 0 = off) reorders RRF candidates
  with one non-streaming chat call; fallback to RRF order on failure or timeout.
- [x] **9.8 Browser conversation list.** Conversations persisted in `localStorage`, with a list to
  reopen or delete them.
- [x] **9.9 Older-turn summarization (opt-in).** `HISTORY_SUMMARY_MAX_CHARS` (default 0 = off) folds
  messages beyond the window into a rolling summary carried by the client.
- [x] **9.10 Rate limiting (opt-in).** Per-IP token bucket on `/api/ask` and `/api/search`
  (`RATE_LIMIT_PER_MINUTE`, default 0 = off).
- [x] **9.11 Ingest deletion guard.** `ingest` aborts a law whose sync would delete more than
  `--max-delete-ratio` of its stored chunks.
- [x] **9.12 Container images.** Containerfiles for the API and frontend and Compose services.
  `docker compose up` starts everything: missing images are built by Compose, a one-shot `migrate`
  service applies goose before the API starts, and `make db-up` targets PostgreSQL only. Ingest
  stays a host step.

### Phase 10 — Workspace UI (approved 2026-11-30)

Full spec: `docs/design/OPTION_B_WORKSPACE_PLAN.md` (read §1.4 first: the W0 audit found the task 9.8
browser store, which is reused as-is). Frontend only; no new dependency, route or API change.

- [x] **10.1 Theme foundation** (W1). Tokens for both themes, `lib/theme.ts`, `icons.tsx`,
  `theme-toggle.tsx`, no-flash init script. *Verify:* `tsc`/`build` exit 0; toggle persists across
  reload with no flash; OS preference on first visit; console clean.
- [x] **10.2 Workspace shell and header** (W2). 3-column grid, header with title/subtitle/scope/theme
  toggle. *Verify:* 1440/1000/800 px → 3/2/1 columns, no page scrollbar.
- [x] **10.3 Law list in the rail** (W3). `law-list.tsx` replaces `law-filter.tsx`; counts, locked
  last law. *Verify:* only CDC → `laws:["cdc"]`, CDC-only sources, scope "1 de N".
- [x] **10.4 Thread, empty state, composer, bubbles** (W4). *Verify:* streaming, Enter/Shift+Enter,
  auto-grow, stop keeps partial text, "Busca:" line, header title.
- [x] **10.5 Citation chips and inline sources** (W5). *Verify:* chips without brackets open and
  highlight the source; "busca textual" for `score === 0`.
- [x] **10.6 Source inspector** (W6). *Verify:* ≥ 1120 px inspector follows chips and "Outras fontes";
  below it the inline panel is used.
- [x] **10.7 Conversation rail, drawer, responsive polish** (W7). Rail lists the existing store
  (open/delete); `<dialog>` drawer below 880 px. *Verify:* design plan §1.4 A7 and drawer checks.
- [x] **10.8 Docs, accessibility and final pass** (W8). PLAN §9 rewritten for the workspace UI.
  *Verify:* design plan §9 behavior matrix with the real API; console clean; CORS preflight unchanged.
  *Verified 2026-11-30* in the browser against the real API and database (details in `BACKLOG.md`,
  P10.8). **Phase 10 is complete.**

### Later / optional (not scheduled)
- Cross-encoder reranking (needs a reranker endpoint or a local runtime outside PLAN §2).
- Server-side conversation storage (`conversations` / `messages` tables); needs authentication first.
- Move ADCT articles to a separate `adct` law entry (re-embeds every ADCT chunk).
- More laws via Senado Dados Abertos API; scheduled re-ingest.

---

## 14. Verification strategy (no automated tests)

Automated tests are prohibited. Do not add `*_test.go`, test-only `testdata/`, golden files, fake
implementations, `httptest` cases, frontend test runners, `go test`, or Makefile test targets.

- **Static:** `gofmt -l .` must print nothing; `go vet ./...` and `go build ./...` must exit 0.
  `make check` runs exactly those checks.
- **Parser/ingestion:** use the existing disk cache and `ingest --dry-run`; inspect article text,
  hierarchy, canonical ids, revocation removal, accents, source links, chunking, and counts manually.
  Compare representative articles with Planalto in the browser. Do not create fixtures.
- **Database/infrastructure:** run deliberate migrations, real ingests, SQL inspections, and API
  smoke requests against Podman Postgres. Record commands, output, and exit codes in `BACKLOG.md`.
- **API/UI:** inspect source and use `curl` plus browser DevTools for validation, SSE ordering, CORS,
  cancellation, logging, citation links, and conversation behavior. Do not create fakes or test servers.
- **LLM:** keep the `Embedder` / `ChatStreamer` interfaces, but verify with deliberate real-provider
  calls and metadata-only observation; never log secrets.
- **Retrieval quality:** the eval set and `docs/EVAL_LOG.md` remain mandatory for retrieval/prompt work.
  Evaluation is a measurement workflow, not an automated test suite, and is preserved.

---

## 15. Risks and decisions

| Topic | Decision / mitigation |
|---|---|
| Chat model may leave the subscription | `CHAT_MODEL` in config; any chat-completions model in the Go plan works |
| Provider model terms may change | Acceptable for public-law questions; don't send personal data |
| Embedding model change | Requires full re-embed; `content_hash` includes model + dims so this happens automatically |
| 4096-dim default vectors | Use `dimensions: 1024` (verified working) to stay under HNSW's 2000-dim limit |
| Planalto blocks/changes HTML | Disk cache; cache-only dry runs plus manual browser comparison; browser UA; polite rate |
| Go plan usage limits (5 h / weekly / monthly) | Ingest is tiny (≈1–2 M tokens); check `GET /inference/go/v1/usage` if requests start failing |
| Hallucinated citations | Prompt rules + Go post-check that cited articles are in the retrieved set |
| Condense step adds latency (extra LLM call) | Only runs when history exists; 5 s timeout with fallback; can use a faster `CONDENSE_MODEL` |
| Browser calls Go API directly | CORS allowlist from config, no `*`, no credentials; API URL is public by design |
| Client-side history can be tampered with | Acceptable (no auth, no per-user data); server enforces size/turn limits |
| No ORM | sqlc + pgx: SQL stays explicit, which is the point for learning |
| Vector search misses article numbers / exact terms | Direct article lookup + full-text search merged with RRF, from phase 4 |
| `laws.aliases` is not persisted by ingest | `ListLaws` supplies ids and names; the commands merge aliases and law page URLs from `data/laws.yaml` until an approved ingest/query change populates the column |
| Planalto has no reliable per-article anchors | Store `source_url` per chunk: real anchor if found, else a `#:~:text=` fragment |
| Fixed `MIN_SCORE` too strict or too loose | Keep it loose as a pre-filter; the LLM's fixed not-found sentence is the second layer, both measured by eval |
| Good retrieval, bad answer goes unnoticed | Eval answer mode measures citation validity/recall separately from Hit@k |
| Container runtime | Podman with `compose.yaml`; Docker-specific commands and filenames are legacy |
| Application images (9.12) | `backend/Containerfile` (golang:1.27 build → `gcr.io/distroless/static-debian12:nonroot`, copies `data/laws.yaml`) and `frontend/Containerfile` (`node:26.13.1-slim`, `VITE_API_URL` build arg, served by `vite preview` because TanStack Start builds a fetch handler, not a Node server). `backend/Containerfile` also has a `migrate` target (goose + `migrations/`), run by the one-shot Compose service `migrate`. All services start with plain `docker compose up`/`podman compose up`, which builds missing images automatically; `make images` builds them ahead of time with `podman build` (honors `.containerignore`). Migrations also stay a host step for host-mode development (`make migrate`). |
| CF ADCT corpus | Keep ADCT articles in the CF law with `-ADCT` suffixes (`A-ADCT` when the source article also has an intrinsic suffix); the main body still ends at Art. 250 |
| Current `sources` contract | Seven legacy fields; `match` and nullable scores require an explicit later contract revision |
| Chunk content hash | SHA-256 over length-prefixed `embed_text`, `model` and `dims`, matching the persisted hashes |
