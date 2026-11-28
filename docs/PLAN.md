# Lei RAG — Implementation Plan

A learning project: a Retrieval-Augmented Generation (RAG) assistant that answers questions about
Brazilian **federal** legislation, citing the exact articles it used.

Status: **Phase 5 in progress — P5.1 verified; P5.2–P5.5 pending**.
Last updated: 2026-11-28.

Implementation progress is tracked in [BACKLOG.md](BACKLOG.md).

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

The backend/Postgres compatibility items were verified on **2026-11-28** with the portable Go 1.27.4
toolchain and the running `rag-postgres-1` Podman container: `sqlc generate`, the goose migration,
pgvector 0.8.7, and the HNSW index all work with the pinned versions (outcomes below).

### Runtime and infrastructure

| Component | Version | Notes |
|---|---|---|
| Go | **1.27.4** | `go 1.27` in `go.mod` |
| PostgreSQL | **19.0** | Just released |
| pgvector | **0.8.7** | Container image `pgvector/pgvector:0.8.7-pg19-trixie` (Postgres 19 + pgvector) |
| Node.js | **26.13.1 LTS** ("Lithium") | For the frontend |

### Backend (Go modules)

| Purpose | Module | Version | Notes |
|---|---|---|---|
| HTTP framework | `github.com/gin-gonic/gin` | v1.12.0 | SSE via `c.Stream` / `c.SSEvent` |
| CORS | `github.com/gin-contrib/cors` | v1.7.11 | Explicit origin allowlist from config |
| DB driver | `github.com/jackc/pgx/v5` | v5.13.0 | Connection pool `pgxpool` |
| Vector types | `github.com/pgvector/pgvector-go` | v0.4.1 | |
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

### Compatibility checks (Phase 1 outcomes, verified 2026-11-28)

- **sqlc v1.31.1 on Postgres 19 — verified.** `go tool sqlc generate` accepts `00001_init.sql` and
  both query files, including `tsvector`/`vector(1024)` columns and the generated `tsv` column. The
  generated `internal/store` package compiles with pgx/v5 v5.13.0 and pgvector-go v0.4.1;
  `vector` maps to `pgvector.Vector` via the explicit `go_type` override in `sqlc.yaml`.
- **pgvector 0.8.7 on Postgres 19 — verified.** The container reports server `19.0` and extension
  `vector 0.8.7`. The migration creates `vector(1024)`, the STORED generated `tsv`, and the HNSW index
  with `vector_cosine_ops`. A rolled-back check showed `EXPLAIN` choosing
  `Index Scan using chunks_embedding_hnsw` for cosine `ORDER BY embedding <=> $1`, with scores `1`
  (matching vector) and `0` (orthogonal vector).
- **TypeScript 7 — still to check in Phase 6 (frontend).** It is the new Go-based compiler. Check
  that the TanStack Start template builds and type-checks with it. If it doesn't, fall back to the
  latest 6.x until the template catches up. This is outside the Phase 1 backend/Postgres scope.

### Models and provider

| Layer | Choice | Notes |
|---|---|---|
| LLM provider | OpenCode Go subscription | Base `https://opencode.ai/inference/go` |
| Embedding model | `qwen3-embedding-8b` @ **1024 dims** | Default is 4096 — too large for an HNSW index |
| Chat model | `hy4-flash-free` | Free model; returns a `reasoning` field to ignore |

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
                                                                                (hy4-flash-free, stream)
            ◀──── SSE: sources → tokens → done ────────────────────────────┘
```

### Request flow (`POST /api/ask`)
1. Validate input (question non-empty, ≤ 1000 chars; history ≤ `HISTORY_TURNS` turns, each ≤ 4000 chars).
2. **Condense** (only if history is non-empty): rewrite the follow-up into a standalone question
   using the history (non-streaming LLM call). See §7 "Conversation memory".
3. Embed the (standalone) question (`dimensions: 1024`).
4. Retrieve top-k chunks (k = 6 initially) by cosine distance.
5. If best score < `MIN_SCORE` → stream a "not found in indexed laws" answer, no LLM call.
6. Build the prompt (system rules + recent history + numbered context blocks + original question).
7. Emit `meta` (standalone question) and `sources` events immediately.
8. Call chat completions with `stream: true`; forward `content` deltas as `token` events
   (drop `reasoning` deltas).
9. Emit `done` with usage/cost; log question, standalone question, chunk ids, scores, latency, tokens.

---

## 4. Data sources

All from Planalto (`planalto.gov.br/ccivil_03`), "compilado" versions (current consolidated text).
URLs verified reachable on 2026-11-27.

| slug | Law | URL | Size |
|---|---|---|---|
| `cf` | Constituição Federal de 1988 | `https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm` | 1.8 MB |
| `cdc` | Código de Defesa do Consumidor (Lei 8.078/1990) | `https://www.planalto.gov.br/ccivil_03/leis/l8078compilado.htm` | 170 KB |
| `clt` | CLT (Decreto-Lei 5.452/1943) | `https://www.planalto.gov.br/ccivil_03/decreto-lei/del5452compilado.htm` | 1.5 MB |
| `cc` | Código Civil (Lei 10.406/2002) | `https://www.planalto.gov.br/ccivil_03/leis/2002/l10406compilada.htm` | 920 KB |
| `cp` | Código Penal (Decreto-Lei 2.848/1940) | `https://www.planalto.gov.br/ccivil_03/decreto-lei/del2848compilado.htm` | 680 KB |
| `lgpd` | LGPD (Lei 13.709/2018) | `https://www.planalto.gov.br/ccivil_03/_ato2015-2018/2018/lei/l13709.htm` | 310 KB |
| `eca` | ECA (Lei 8.069/1990) | `https://www.planalto.gov.br/ccivil_03/leis/l8069compilado.htm` | 530 KB |
| `inquilinato` | Lei do Inquilinato (Lei 8.245/1991) | `https://www.planalto.gov.br/ccivil_03/leis/l8245compilado.htm` | 97 KB |

The list lives in `backend/data/laws.yaml` (slug, title, short name for citations, URL).

### Observed quirks (checked 2026-11-27)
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
  url         text NOT NULL,
  fetched_at  timestamptz
);

CREATE TABLE chunks (
  id           bigserial PRIMARY KEY,
  law_id       int  NOT NULL REFERENCES laws(id) ON DELETE CASCADE,
  article      text NOT NULL,                -- 'Art. 49'
  ordinal      int  NOT NULL,                -- position within the law (for neighbor lookup)
  part         int  NOT NULL DEFAULT 0,      -- >0 when a long article was split
  path         text NOT NULL,                -- 'Título I > Capítulo VI > Seção II'
  content      text NOT NULL,                -- clean article text shown to users
  notes        text,                         -- '(Redação dada pela Lei ...)' annotations
  embed_text   text NOT NULL,                -- what was actually embedded (with context prefix)
  content_hash text NOT NULL,                -- sha256(embed_text + model + dims)
  embedding    vector(1024) NOT NULL,
  tsv          tsvector GENERATED ALWAYS AS (to_tsvector('portuguese', content)) STORED,
  UNIQUE (law_id, article, part)
);

CREATE INDEX chunks_embedding_hnsw ON chunks USING hnsw (embedding vector_cosine_ops);
CREATE INDEX chunks_tsv_gin        ON chunks USING gin (tsv);
CREATE INDEX chunks_law_ordinal    ON chunks (law_id, ordinal);

-- +goose Down
DROP TABLE chunks;
DROP TABLE laws;
```

`UNIQUE (law_id, article, part)` is the chunk identity; no migration beyond `00001_init.sql` was
needed. Article labels must therefore be unique within a law. The parser disambiguates the two
documents inside a single Planalto page that restart numbering: CF ADCT articles are labeled
`Art. 1º-ADCT … Art. 138-ADCT`, and the CLT enacting decree's articles are
`Art. 1º (Decreto-Lei)` / `Art. 2º (Decreto-Lei)`. Ingest additionally refuses duplicate current
`(article, part)` keys before any provider call or database write, so a parser regression cannot
silently overwrite rows.

### sqlc queries (`backend/internal/store/queries/*.sql`)
- `UpsertLaw` — insert or update by slug, returns id; `fetched_at` is set with `now()` on both
  insert and conflict update.
- `GetLawIDBySlug` — read the existing law id before embedding, so hash reads and provider calls
  do not hold a write transaction open.
- `GetChunkHashes(law_id)` — returns `id, article, part, content_hash`; the hash drives the
  skip-if-unchanged check and the id feeds the `keep_ids` list.
- `UpsertChunk` — `ON CONFLICT (law_id, article, part) DO UPDATE`; `tsv` is generated by Postgres.
- `UpdateChunkMetadata` — refresh ordinal/path/content/notes/embed_text/hash of an unchanged chunk
  by id while keeping its existing embedding vector.
- `DeleteStaleChunks(law_id, keep_ids[])` — `:execrows` delete of chunks whose ids are not in
  `keep_ids` (articles no longer present).
- `SearchChunks(query vector, k)` — vector top-k with `1 - (embedding <=> $1) AS score`.
- `SearchChunksFTS(query text, k)` — `websearch_to_tsquery('portuguese', $1)`, `ts_rank_cd` (phase 8).
- `GetNeighbors(law_id, ordinal, radius)` — adjacent articles nearest first, **excluding** the
  chunk at the center `ordinal` (optional context expansion).

sqlc config maps `vector` → `github.com/pgvector/pgvector-go` `pgvector.Vector` using the explicit
`go_type` map override. Unnamed query placeholders appear as `Column1`/`Column2` in generated param
structs; the SQL comments give them their intended names.

---

## 6. Ingestion pipeline (`cmd/ingest`)

```
ingest [--law cdc] [--refetch] [--dry-run]
```

Omitting `--law` ingests the full catalog. `--dry-run` is parser/cache-only: it makes no database
or provider calls and does not load LLM/API/CORS config.

1. **Fetch** (`internal/planalto/fetch.go`)
   - Cache raw bytes at `backend/data/raw/<slug>.htm` (git-ignored). Skip download if cached
     unless `--refetch`.
   - Browser UA, 60 s timeout, 2 s delay between laws, retry ×3 with backoff on reset/5xx.
2. **Decode** — Windows-1252 → UTF-8.
3. **Clean** (`internal/planalto/clean.go`)
   - Remove `<strike>`, `<s>`, `<del>` and any element whose `style` contains `line-through`.
   - Drop header table (brasão / "Presidência da República"), scripts, images.
   - Extract text per `<p>` block, normalize whitespace and NBSP, keep line breaks between blocks.
4. **Parse structure** (`internal/planalto/parse.go`)
   - Walk blocks in order, tracking the current hierarchy from headings:
     `PARTE`, `LIVRO`, `TÍTULO`, `CAPÍTULO`, `SEÇÃO`, `SUBSEÇÃO` (+ the heading's name on the next line).
   - Article start regex (on block start): `^Art\.\s*(\d+)(?:º|o)?(?:-([A-Z]))?\.?\s`
   - An article = its caput + all following `§`, incisos (`I –`), alíneas (`a)`) until the next article
     or heading.
   - Extract annotations `\((Redação dada|Incluído|Revogado|Vide|Vigência)[^)]*\)` into `notes`.
   - Drop articles whose whole content is revoked (e.g. only `(Revogado)`).
   - Disambiguate document-level divisions inside one page that restart numbering: CF ADCT
     articles become `Art. 1º-ADCT … Art. 138-ADCT`; the CLT enacting decree's articles become
     `Art. 1º (Decreto-Lei)` / `Art. 2º (Decreto-Lei)`. Each replaces the stale inherited path.
5. **Chunk** (`internal/rag/chunk.go`)
   - Unit = one article: an unsplit article produces one chunk with `part = 0`, so the number of
     chunks can exceed the number of distinct articles.
   - If `content` > ~1,500 tokens (approx. 6,000 chars), split on `§`/inciso/alínea boundaries
     into parts `part = 1..n`. Every part repeats the caput exactly once as its prefix (the first
     part already contains it, so it is never duplicated), and all parts of an article share that
     article's zero-based `ordinal`.
   - Articles with no safe `§`/inciso/alínea boundary, and single boundary units that are
     themselves oversized, stay whole; no arbitrary mid-sentence cuts are made.
   - `content_hash` = SHA-256 over length-prefixed `embed_text`, embedding model and dimensions;
     changing the model or dimensions forces re-embedding.
   - `embed_text` = context prefix + content:
     `"{title} ({short_name}) > {path} — {article}: {content}"`
6. **Embed** (`internal/llm/embed.go`)
   - Skip chunks whose `(article, part)` and hash both match the DB (no re-embedding), while
     refreshing their metadata without replacing the stored vector.
   - Batch 64 inputs per request, `dimensions: 1024`, retry on 429/5xx with backoff.
7. **Store** — upsert law + chunks in one transaction per law; delete stale chunks. Provider calls
   happen before the transaction is opened.
8. **Report** — per law: articles parsed, chunks generated, embeddings newly created, unchanged
   skips, stale deletions and tokens used (actual provider `prompt_tokens`, no estimate).

**Dry run** prints parsed articles (path, article, first 120 chars) without embedding — the main
tool while iterating on the parser.

---

## 7. Retrieval and generation (`internal/rag`)

### Retrieval v1 (phase 4)
- Embed question → `SearchChunks(k=6)`.
- Config: `TOP_K=6`, `MIN_SCORE` (calibrate with the eval set; start at 0.35).

### Retrieval v2 — hybrid (phase 8)
- Run vector (k=20) and full-text (k=20) in parallel.
- Merge with **Reciprocal Rank Fusion**: `score = Σ 1 / (60 + rank)`; keep top 6.
- Optional: law filter (`law_slugs[]` in the request).

### Prompt (`internal/rag/prompt.go`)

System:
```
Você é um assistente que responde perguntas sobre legislação federal brasileira.
Regras:
- Responda APENAS com base nos trechos fornecidos em <contexto>.
- Se os trechos não forem suficientes, diga que não encontrou a resposta nas leis indexadas.
- Cite cada afirmação no formato [SIGLA, art. N] usando apenas artigos do contexto.
- Responda em português, de forma clara e objetiva.
- Não dê aconselhamento jurídico; informe que a resposta é informativa.
```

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
| POST | `/api/search` | Debug: returns retrieved chunks + scores as JSON, no LLM |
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
`conversation_id` required (UUID); `history` optional (empty = first turn); `laws` optional (phase 8).

Response: `Content-Type: text/event-stream`
```
event: meta
data: {"standalone_question":"Posso devolver um produto comprado em loja física? …"}

event: sources
data: [{"n":1,"law":"CDC","article":"Art. 49","path":"…","url":"…#art49","score":0.71,"content":"…"}]

event: token
data: {"text":"Sim. "}

event: token
data: {"text":"O CDC garante ..."}

event: done
data: {"usage":{"prompt_tokens":812,"completion_tokens":143,"cost":0},"latency_ms":2310}

event: error
data: {"message":"..."}
```

Errors before streaming starts → normal JSON `4xx/5xx`. Errors mid-stream → `error` event, then close.
Handle client disconnect (`c.Request.Context().Done()`) by cancelling the upstream LLM call.
SSE responses also set `Cache-Control: no-cache` and `X-Accel-Buffering: no`, and flush after each event.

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
Check both cases manually with the `curl` commands above.

---

## 9. Frontend (`frontend/`, TanStack Start)

Single route `/`, chat layout:
- Message list (user + assistant bubbles); input at the bottom, "Enviar" button (Enter sends,
  Shift+Enter new line), disabled while streaming.
- Assistant message renders tokens as they arrive (Markdown), with a "Parar" button (AbortController).
  A stopped answer is kept in history as-is.
- Each assistant message has its own sources: law, article, path, score, expandable article text,
  link to Planalto. Citations `[CDC, art. 49]` link to the matching source.
- Small muted line "Busca: {standalone_question}" under follow-up answers (from the `meta` event) —
  useful to see what condensing did.
- "Nova conversa" button: clears messages and generates a new `conversation_id` (`crypto.randomUUID()`).
- Conversation state lives in React state only (no persistence in v1).
- Footer disclaimer: "Respostas informativas; não substituem orientação jurídica."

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

Styling: keep minimal (Tailwind or plain CSS). No component library needed.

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
  include 3–4 questions with **no** answer in the corpus (should trigger "not found").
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
- Run after every change to chunking, embedding text, or retrieval. Record results in
  `docs/EVAL_LOG.md` (date, change, metrics).

---

## 11. Configuration (`.env`)

See `.env.example`. Key variables:

| Var | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | `postgres://rag:rag@localhost:5432/rag?sslmode=disable` | |
| `OPENCODE_API_KEY` | — | Secret. Never commit. |
| `OPENCODE_BASE_URL` | `https://opencode.ai/inference/go/openai/v1/` | Go subscription path |
| `EMBED_MODEL` | `qwen3-embedding-8b` | Changing it requires full re-embed |
| `EMBED_DIMS` | `1024` | Must match `vector(N)` in schema |
| `CHAT_MODEL` | `hy4-flash-free` | Free models can disappear — swap here |
| `CONDENSE_MODEL` | `$CHAT_MODEL` | Model for follow-up rewriting |
| `HISTORY_TURNS` | `4` | Max user/assistant pairs kept from history |
| `TOP_K` | `6` | |
| `MIN_SCORE` | `0.35` | Calibrate with eval |
| `API_ADDR` | `:8080` | Go API listen address |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:3000` | Comma-separated exact origins; `*` rejected |
| `VITE_API_URL` (frontend/.env) | `http://localhost:8080` | Go API base URL used by the browser |

---

## 12. Repository layout

```
rag/
├── AGENTS.md                 # instructions for coding agents (CLAUDE.md points here)
├── CLAUDE.md
├── .env.example
├── .gitignore
├── compose.yaml              # postgres + pgvector (Podman)
├── docs/
│   ├── PLAN.md               # this file
│   ├── BACKLOG.md            # implementation progress
│   └── EVAL_LOG.md           # retrieval metrics over time
├── backend/
│   ├── go.mod
│   ├── Makefile              # db-up, migrate, sqlc, ingest, api, eval, check
│   ├── sqlc.yaml
│   ├── cmd/
│   │   ├── ingest/main.go
│   │   ├── api/main.go
│   │   └── eval/main.go
│   ├── internal/
│   │   ├── config/           # env loading + validation
│   │   ├── planalto/         # fetch, decode, clean, parse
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

Each phase ends with something runnable. Don't start the next until the current one's criteria pass.
Validation for every phase: `gofmt -l .`, `go vet ./...`, `go build ./...` (no automated tests), plus
the manual dry-run or smoke checks listed for the phase.

### Phase 1 — Setup
- [x] `compose.yaml` with `pgvector/pgvector:0.8.7-pg19-trixie` on Podman, volume, healthcheck, port 5432.
- [x] Run the compatibility checks from §2 (sqlc + Postgres 19, pgvector extension).
- [x] `backend/go.mod`, `Makefile`, config loader that fails fast on missing vars.
- [x] goose migration `00001_init.sql`; `sqlc.yaml`; `sqlc generate` generates code.
- **Done when:** `make db-up migrate` creates the tables; `go build ./...` passes. Verified on
  2026-11-28 with the raw `go tool goose` / `go build` equivalents (GNU make is not installed locally).

### Phase 2 — Fetch + parse (no embeddings)
- [x] `laws.yaml`, fetcher with disk cache + browser UA + delay.
- [x] Windows-1252 decoding; cleaning of `<strike>`/`<s>`/`line-through`.
- [x] Structure parser (hierarchy path + articles + notes).
- **Done when:** `ingest --dry-run --law cdc` prints the articles with correct paths, no revoked text,
  correct accents; spot-check Art. 49 and Art. 6 manually. Then all 8 laws parse without errors.
  **Verified on 2026-11-28:** the CDC dry run printed 130 articles (119 base numbers + 11 suffixed:
  42-A, 54-A–54-G, 104-A–104-C), all with paths and official source links, no empty previews, correct
  accents, Art. 6 / Art. 49 spot-checked, and no revoked-text or `Vigência` remnants; all eight laws
  parsed without errors (see BACKLOG, P2.3).

### Phase 3 — Embed + store
- [x] OpenCode embeddings client (batching, `dimensions`, retries).
- [x] Hash-based skip; upsert; stale deletion; per-law transaction.
- **Done when:** full ingest completes; the DB chunk count equals the sum of the per-law
  `Chunks gerados` values in the ingest report (split articles produce `part = 1..n`, so this can
  exceed the distinct-article count); a second run embeds **0** chunks; `(article, part)` keys are
  unique and the persisted per-law article/chunk counts match the report. **Verified on 2026-11-28**
  (see BACKLOG, P3.2).

### Phase 4 — Retrieval + eval
- [x] `SearchChunks`; `/api/search` or a CLI `search "pergunta"`.
- [x] `eval/questions.yaml` + `cmd/eval`.
- **Done when:** eval runs and baseline metrics are recorded in `docs/EVAL_LOG.md`. Target to aim for:
  Hit@6 ≥ 0.8. **Verified on 2026-11-28:** Hit@1 0.8750, Hit@3 0.9583, Hit@6 1.0000 and
  MRR 0.9250 on 24 answerable questions; the target was met. Four no-answer questions produced
  retrieval false positives, recorded separately in `EVAL_LOG.md` without tuning.

### Phase 5 — API with streaming + conversation memory
- [x] Prompt builder, streaming chat client, SSE handler, not-found guardrail, disconnect handling.
  **Verified on 2026-11-28:** real PostgreSQL/provider smoke streamed CDC Art. 49 sources, content
  tokens and done with usage/cost/latency; not-found skipped chat, disconnect cancelled upstream,
  and a mid-stream failure emitted `error`.
- [ ] CORS middleware from `CORS_ALLOWED_ORIGINS`, with manual allowed/disallowed preflight checks (`curl`).
- [ ] Conversation memory: `history` + `conversation_id` in the request, condense step with fallback,
      history window in the answer prompt, `meta` event.
- [ ] Structured logging (`log/slog`): question, standalone question, chunk ids, scores, latency,
      tokens, cost.
- [ ] Follow-up cases added to the eval set; `make eval` reports them with and without condensing.
- **Done when:** `curl -N -X POST localhost:8080/api/ask -d '{"conversation_id":"…","question":"..."}'`
  streams `meta → sources → token… → done`; an off-topic question returns the not-found message without
  an LLM call; the follow-up "E se eu comprei na loja física?" (with CDC history) retrieves CDC articles.

### Phase 6 — Frontend (chat)
- [ ] TanStack Start app calling the Go API directly (`VITE_API_URL`), SSE parsing, chat message list
      with per-message sources, stop button, "Nova conversa", history sent on every request.
- [ ] No CORS errors in the browser console; the preflight `OPTIONS` shows `204` in DevTools → Network.
- **Done when:** asking "Posso devolver um produto comprado pela internet?" streams an answer citing
  `[CDC, art. 49]` with a working source link, and the follow-up "E se eu comprei na loja física?"
  answers in context (showing the rewritten search question).

### Phase 7 — Quality pass
- [ ] Tune `MIN_SCORE`, `TOP_K`, embed-text prefix, chunk splitting using the eval set.
- [ ] Check citations only reference retrieved articles (post-check in Go; flag otherwise).

### Phase 8 — Hybrid search + filters
- [ ] `SearchChunksFTS` + RRF merge; optional `laws` filter in API and UI.
- **Done when:** eval Hit@3 improves vs. vector-only (record both in `EVAL_LOG.md`).

### Later / optional
- Reranking (LLM-based or cross-encoder).
- Server-side conversation storage (`conversations` / `messages` tables), history list in the UI.
- Summarizing older turns instead of a fixed window.
- Neighbor expansion (include adjacent articles via `GetNeighbors`).
- More laws via Senado Dados Abertos API; scheduled re-ingest.
- Rate limiting; container images for API and frontend.

---

## 14. Validation strategy

Automated tests are not used or required in this project: no `_test.go` files, no `httptest`, no HTML
fixtures, and no fake-based unit tests. Validate changes with raw, portable Go commands locally:

- `gofmt -l .` → prints nothing.
- `go vet ./...` → exits 0.
- `go build ./...` → exits 0.
- Manual dry-run or smoke checks where a phase calls for them — for example `ingest --dry-run --law cdc`,
  the `curl` preflight checks in §8, and manual `/api/ask` requests in §13.

Retrieval quality is measured with the eval set (§10, phase 4+), not with unit tests. Record metrics in
`docs/EVAL_LOG.md` after every change to chunking, embedding text, or retrieval.

---

## 15. Risks and decisions

| Topic | Decision / mitigation |
|---|---|
| Free chat model may be removed | `CHAT_MODEL` in config; any chat-completions model in the Go plan works |
| Free models may use data for training | Acceptable for public-law questions; don't send personal data |
| Embedding model change | Requires full re-embed; `content_hash` includes model + dims so this happens automatically |
| 4096-dim default vectors | Use `dimensions: 1024` (verified working) to stay under HNSW's 2000-dim limit |
| Planalto blocks/changes HTML | Disk cache; manual dry-run spot checks; browser UA; polite rate |
| Go plan usage limits (5 h / weekly / monthly) | Ingest is tiny (≈1–2 M tokens); check `GET /inference/go/v1/usage` if requests start failing |
| Hallucinated citations | Prompt rules + Go post-check that cited articles are in the retrieved set |
| Condense step adds latency (extra LLM call) | Only runs when history exists; 5 s timeout with fallback; can use a faster `CONDENSE_MODEL` |
| Browser calls Go API directly | CORS allowlist from config, no `*`, no credentials; API URL is public by design |
| Client-side history can be tampered with | Acceptable (no auth, no per-user data); server enforces size/turn limits |
| No ORM | sqlc + pgx: SQL stays explicit, which is the point for learning |
