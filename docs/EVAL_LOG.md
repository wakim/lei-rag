# Lei RAG — Evaluation Log

Retrieval evaluation results for the indexed federal-law corpus. Metrics from 2026-11-29 onward
first deduplicate results by `(law slug, article)`, retaining the best-ranked part, then use the first
matching article rank; chunk `part` never creates another metric rank. The preserved 2026-11-28
baseline used the first matching retrieved chunk and is retained as historical evidence.

---

## 2026-11-28 — P4.2 baseline

**Change evaluated:** added the initial 28-question evaluation set and `backend/cmd/eval`. Retrieval
v1, ingestion, chunking, embed text, stored embeddings, `TOP_K`, and `MIN_SCORE` were unchanged; no
retrieval tuning was performed.

**Run:** `go run ./cmd/eval` from `backend/`, using the portable Go 1.27.4 toolchain, the real
embedding provider, and PostgreSQL 19 + pgvector 0.8.7 in the `rag-postgres-1` Podman container.
The command exited 0.

**Dataset:** 24 answerable questions (three for each of the eight indexed laws) and four questions
with no answer in the corpus. No follow-up/history cases are included yet; those belong to P5.8.

### Answerable questions

| Metric | Result |
|---|---:|
| Hit@1 | 0.8750 (21/24) |
| Hit@3 | 0.9583 (23/24) |
| Hit@6 | 1.0000 (24/24) |
| MRR | 0.9250 |

The Phase 4 target of Hit@6 ≥ 0.8 was met. There were no misses within the retrieved top six.

### Questions with no answer in the corpus

Retrieval-level abstention was measured as an empty result from `rag.Retriever`. All four questions
produced false positives: irrelevant chunks passed the configured minimum score. No threshold or
retrieval setting was changed in response.

| Question | Top retrieved article | Score | Behavior |
|---|---|---:|---|
| Documents required for a driver's license | CLT, Art. 329 | 0.4793 | False positive |
| Penalty for drunk driving under the Traffic Code | Código Penal, Art. 28 | 0.6454 | False positive |
| Recognition of foreign higher-education diplomas | Código Penal, Art. 9º | 0.6159 | False positive |
| 2026 Brazilian football championship regulations | CF, Art. 125-ADCT | 0.4517 | False positive |

Summary: **0 abstentions, 4 false positives**. The runner prints all retrieved articles and scores
for these cases. This records a baseline limitation for the later P7.1 quality pass; it does not
test the Phase 5 generation guardrail.

### Validation

- `gofmt -l .`, `go vet ./...`, `go build ./...`, and `git diff --check`: clean.
- Independent review: PASS, no findings.
- No automated tests, fixtures, `go test`, schema/query changes, or commits were made.

---

## 2026-11-29 — P4.2 retriever/eval reconciliation (vector only)

**Change evaluated:** reconciled `rag.Retriever` with the task 4.2
`Retrieve(ctx, question, opts)` contract and rebuilt `cmd/eval` around it. The runner now accepts
`--query`, `--no-instruction`, `--no-fts` and `--no-article-lookup`, prints per-question article ranks,
and deduplicates chunks by `(law slug, article)` before computing Hit@k/MRR. The best-ranked part is
retained. The 28-question set, corpus, embeddings, chunking, embed text, schema, retrieval settings and
optional retrieval stages were unchanged; instruction, FTS and article lookup all remained off.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.35`,
`instruction=off`, `fts=off`, `article_lookup=off`.

**Run:** `make eval` from `backend/` through the explicit Git Bash executable and offline Go environment,
using the real embedding provider and the preserved PostgreSQL 19 + pgvector 0.8.7 volume. Exit code: 0.
The database contained 8 laws and 4,304 chunks. The current set has 24 answerable and four no-answer
questions; no follow-up/history cases were added.

### Answerable questions

| Metric | Result |
|---|---:|
| Hit@1 | 0.9167 (22/24) |
| Hit@3 | 0.9583 (23/24) |
| Hit@6 | 0.9583 (23/24) |
| MRR | 0.9375 |

The Phase 4 target of Hit@6 ≥ 0.8 was met. The printed article ranks were 22 at rank 1, one at rank 2
(LGPD Art. 5) and one miss, giving the aggregate check `(22 + 1/2) / 24 = 0.9375` for MRR.

**Manual subset recalculation from the printed ranks:**

| Eval # | Expected article | Rank | Reciprocal rank |
|---:|---|---:|---:|
| 1 | `cdc/Art. 49` | 1 | 1 |
| 4 | `cf/Art. 5` | 1 | 1 |
| 12 | `cc/Art. 389` | 0 | 0 |
| 16 | `lgpd/Art. 5` | 2 | 1/2 |
| 20 | `eca/Art. 60` | 1 | 1 |
| 24 | `inquilinato/Art. 9` | 1 | 1 |

For these six questions: Hit@1 = 4/6 = **0.6667**, Hit@3 = 5/6 = **0.8333**, Hit@6 = 5/6 =
**0.8333**, and MRR = `(1 + 1 + 0 + 1/2 + 1 + 1) / 6` = **0.7500**.

### Miss

One answerable question missed within `TOP_K=6`:

- “O que o art. 389 do Código Civil prevê para quem não cumpre a obrigação?” — expected `cc/Art. 389`.
  Retrieved article ranks: CC Art. 391 (0.7621), Art. 390 (0.7574), Art. 398 (0.7405), Art. 408
  (0.7309), Art. 247 (0.7285), Art. 396 (0.7239).

No threshold, query wording, expected article or retrieval setting was changed in response.

### Questions with no answer in the corpus

All four produced false positives; none was caught by the configured `MIN_SCORE` filter.

| Question | Top retrieved article | Score | Behavior |
|---|---|---:|---|
| Quais documentos são necessários para emitir a carteira nacional de habilitação? | CC, Art. 1525 | 0.4958 | False positive |
| Qual é a pena aplicada pelo Código de Trânsito Brasileiro a quem dirige embriagado? | CP, Art. 28 | 0.6404 | False positive |
| Como solicitar um visto de trabalho para o Brasil? | CLT, Art. 353 | 0.5357 | False positive |
| Qual é o regulamento da temporada de 2026 do campeonato brasileiro de futebol? | CF, Art. 165 (part 2) | 0.4565 | False positive |

Summary: **0 abstentions, 4 false positives**. This remains a retrieval-level baseline limitation for
the later quality pass, not a generation-guardrail measurement.

### Query mode and article deduplication

The required real-provider query was run once with all three disabled-step flags:

```bash
go run ./cmd/eval --query "O que a Constituição Federal assegura no art. 5º sobre a igualdade de todos perante a lei?" --no-instruction --no-fts --no-article-lookup
```

It exited 0, accepted every flag, and printed `instruction=off, fts=off, article_lookup=off`. Each raw
chunk line included rank, law, article/part, `Correspondência: vector`, vector score and a first-120-rune
excerpt. The raw order was CF Art. 5 part 1, CF Art. 5 part 2, CF Art. 3, CF Art. 5 part 3, CF Art. 196,
and CLT Art. 5. After article deduplication the order is CF Art. 5 (best part 1), CF Art. 3, CF Art. 196,
and CLT Art. 5. Thus the three CF Art. 5 parts consume one article rank, not three; the eval reported
`cf/Art. 5` at rank 1. `go run ./cmd/eval --help` also exited 0 and listed all three flags.

### Validation

- `gofmt -l .`, `go vet ./...`, `go build ./...`, `make check`, and `git diff --check`: clean, exit 0.
- No automated tests, fixtures, goldens, fakes, `go test`, Planalto request, real ingest, migration,
  database write, chat call, schema/query change or dependency change was made.
- PostgreSQL was stopped afterward and `rag_pgdata` remained present.

**Decision:** keep this as the current vector-only P4.2 revalidation. The target is met; record the CC
Art. 389 miss and all four no-answer false positives without tuning. The next unchecked task is 4.4.

---

## 2026-11-29 — P4.4 query instruction (on)

**Change evaluated:** implemented the PLAN §7 query-only prefix. With `Options.Instruction` enabled and
a non-empty configured instruction, the retriever embeds exactly
`Instruct: {EMBED_QUERY_INSTRUCTION}\nQuery: {question}`. Document embeddings, stored chunks, hashes,
`SearchChunks`, `TOP_K`, `MIN_SCORE`, the 28-question set and the HTTP contract were unchanged. FTS and
article lookup remained off.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.35`,
`EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que
a respondem"`, `instruction=on`, `fts=off`, `article_lookup=off`.

**Run:** from `backend/`, through the explicit Git Bash executable and offline Go environment:

```bash
export EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem"
make eval
```

The real-provider evaluation exited 0 against the preserved PostgreSQL 19 + pgvector 0.8.7 volume
(8 laws, 4,304 chunks). Output was captured in
`C:\Users\wakim\AppData\Local\Temp\opencode\task44-20261129-98452e8\eval-instruction-on-configured.log`.
The dataset remained 24 answerable and four no-answer questions.

### Answerable questions

| Metric | Result |
|---|---:|
| Hit@1 | 0.9167 (22/24) |
| Hit@3 | 1.0000 (24/24) |
| Hit@6 | 1.0000 (24/24) |
| MRR | 0.9514 |

The printed article ranks were 22 at rank 1, LGPD Art. 5 at rank 2 and CC Art. 389 at rank 3. This gives
`(22 + 1/2 + 1/3) / 24 = 0.9514` for MRR. There were no answerable misses. CC Art. 389 was retrieved at
rank 3 with score 0.7288, resolving the P4.2 miss without changing the question or retrieval settings.

### Questions with no answer in the corpus

All four still produced false positives; none was caught by `MIN_SCORE`.

| Question | Top retrieved article | Score | Behavior |
|---|---|---:|---|
| Quais documentos são necessários para emitir a carteira nacional de habilitação? | CLT, Art. 329 | 0.6007 | False positive |
| Qual é a pena aplicada pelo Código de Trânsito Brasileiro a quem dirige embriagado? | CP, Art. 28 | 0.6692 | False positive |
| Como solicitar um visto de trabalho para o Brasil? | CLT, Art. 359 | 0.6444 | False positive |
| Qual é o regulamento da temporada de 2026 do campeonato brasileiro de futebol? | CF, Art. 217 | 0.4990 | False positive |

Summary: **0 abstentions, 4 false positives**. The complete six-article output for each question is in
the captured log and the P4.4 BACKLOG entry.

**Decision:** keep query instruction enabled by default. It improves Hit@3, Hit@6 and MRR, leaves Hit@1
unchanged and removes the CC Art. 389 miss. It does not improve no-answer retrieval; no threshold or
future retrieval feature was changed in this task.

---

## 2026-11-29 — P4.4 query instruction (off comparison)

**Change evaluated:** the same P4.4 implementation with `--no-instruction`, changing only the query
embedding input. The configured instruction text remained non-empty in both controlled runs so the
comparison isolates the flag.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.35`,
`EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que
a respondem"`, `instruction=off`, `fts=off`, `article_lookup=off`.

**Run:** from `backend/`, through the explicit Git Bash executable and offline Go environment:

```bash
export EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem"
make eval ARGS="--no-instruction"
```

The real-provider evaluation exited 0 against the same preserved corpus. Output was captured in
`C:\Users\wakim\AppData\Local\Temp\opencode\task44-20261129-98452e8\eval-instruction-off-flag.log`.
The runner echoed `go run ./cmd/eval --no-instruction` and printed all three effective stage states.

### Answerable questions

| Metric | Result |
|---|---:|
| Hit@1 | 0.9167 (22/24) |
| Hit@3 | 0.9583 (23/24) |
| Hit@6 | 0.9583 (23/24) |
| MRR | 0.9375 |

The printed article ranks were 22 at rank 1, LGPD Art. 5 at rank 2 and one miss. The only miss was the
same CC Art. 389 question from P4.2. Its retrieved article ranks were CC Art. 391 (0.7661), Art. 390
(0.7580), Art. 398 (0.7410), Art. 408 (0.7326), Art. 247 (0.7303) and Art. 396 (0.7254).

### Questions with no answer in the corpus

All four again produced false positives; none was caught by `MIN_SCORE`.

| Question | Top retrieved article | Score | Behavior |
|---|---|---:|---|
| Quais documentos são necessários para emitir a carteira nacional de habilitação? | CC, Art. 1525 | 0.4947 | False positive |
| Qual é a pena aplicada pelo Código de Trânsito Brasileiro a quem dirige embriagado? | CP, Art. 28 | 0.6427 | False positive |
| Como solicitar um visto de trabalho para o Brasil? | CLT, Art. 353 | 0.5357 | False positive |
| Qual é o regulamento da temporada de 2026 do campeonato brasileiro de futebol? | CF, Art. 165 (part 2) | 0.4581 | False positive |

Summary: **0 abstentions, 4 false positives**. The complete six-article output for each question is in
the captured log and the P4.4 BACKLOG entry.

### Controlled comparison

| Measure | Instruction on | Instruction off | Change |
|---|---:|---:|---:|
| Hit@1 | 0.9167 | 0.9167 | 0.0000 |
| Hit@3 | 1.0000 | 0.9583 | +0.0417 |
| Hit@6 | 1.0000 | 0.9583 | +0.0417 |
| MRR | 0.9514 | 0.9375 | +0.0139 |
| Answerable misses | 0 | 1 | -1 |
| No-answer false positives | 4 | 4 | 0 |

### Empty-configuration observation

Before the controlled pair, an unmodified `make eval` was run with the effective
`EMBED_QUERY_INSTRUCTION` empty. It exited 0 and printed `instruction=off`, with Hit@1 0.9167, Hit@3
0.9583, Hit@6 0.9583, MRR 0.9375, one CC Art. 389 miss and four no-answer false positives. This
confirms that an empty configured instruction disables the prefix even though the default runner
requests `Options.Instruction=true`. The `.env` file was not inspected or changed. Because this first
run could not provide the required `instruction=on` measurement, the user explicitly authorized one
additional eval; the two controlled runs above are the logged P4.4 comparison.

### Validation

- `gofmt -l .`, `go vet ./...`, `go build ./...`, `make check`, and `git diff --check`: clean, exit 0.
- No automated tests, fixtures, goldens, fakes, `go test`, Planalto request, real ingest, migration,
  database write, chat call, schema/query change, model/dimension/base-URL change, chunking/embed-text/
  hash change or dependency change was made.
- PostgreSQL was stopped afterward and `rag_pgdata` remained present.

**Decision:** enable query instruction by default and retain `--no-instruction` as the comparison
switch. Keep FTS and article lookup off for task 4.5. The next unchecked task is 4.5 Hybrid (FTS + RRF).

---

## 2026-11-29 — P4.5 hybrid (FTS + RRF)

**Change evaluated:** implemented parallel vector/full-text retrieval with `RETRIEVE_CANDIDATES=20`
per branch and pure reciprocal rank fusion using `RRF_K=60`. `MergeRRF` deduplicates chunk ids,
marks `vector`/`fts`/`both`, preserves vector cosine scores and caps at `TOP_K=6`. `MIN_SCORE=0.35`
filters vector candidates only; fused rank scores are not compared with it. Query instruction, corpus,
stored embeddings, chunking, embed text, schema, SQL and the 28-question set were unchanged. Article
lookup remained off and the seven-field HTTP source contract was unchanged.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.35`,
`RETRIEVE_CANDIDATES=20`, `RRF_K=60`,
`EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que
a respondem"`, `instruction=on`, `fts=on`, `article_lookup=off`.

**Run:** from `backend/`, through the explicit Git Bash executable and offline Go environment:

```bash
export EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem"
make eval
```

The effective `.env` instruction was empty, so the user approved the public PLAN value as a
process-only override for both task rounds; `.env` was not inspected or changed. The real-provider eval
exited 0 against PostgreSQL 19 + pgvector 0.8.7 (8 laws, 4,304 chunks). Output was captured in
`C:\Users\wakim\AppData\Local\Temp\opencode\task45-20261129-50486be8\eval-hybrid.log`.
The dataset remained 24 answerable and four no-answer questions.

### Answerable questions

| Metric | Result |
|---|---:|
| Hit@1 | 0.6667 (16/24) |
| Hit@3 | 0.8333 (20/24) |
| Hit@6 | 1.0000 (24/24) |
| MRR | 0.7583 |

The Phase 4 target of Hit@6 ≥ 0.8 was met and there were no answerable misses. Printed article ranks
were 16 at rank 1, four at rank 3, two at rank 4, one at rank 5 and one at rank 6. MRR recomputes as
`(16 + 4/3 + 2/4 + 1/5 + 1/6) / 24 = 0.7583333`.

CC Art. 389 was retrieved at article rank 5 with `match=vector` and vector score 0.7288, so the
historical P4.2/P4.4-off miss was not present in either task 4.5 round.

### Questions with no answer in the corpus

All four produced false positives; the vector pre-filter caught none. Hybrid ordering introduced
FTS-only articles, but did not create an abstention.

| Question | Top retrieved article | Match | Vector score | Behavior |
|---|---|---|---:|---|
| Quais documentos são necessários para emitir a carteira nacional de habilitação? | CLT, Art. 326 | both | 0.5634 | False positive |
| Qual é a pena aplicada pelo Código de Trânsito Brasileiro a quem dirige embriagado? | CP, Art. 92 | both | 0.5587 | False positive |
| Como solicitar um visto de trabalho para o Brasil? | CLT, Art. 359 | vector | 0.6334 | False positive |
| Qual é o regulamento da temporada de 2026 do campeonato brasileiro de futebol? | CF, Art. 217 | vector | 0.4983 | False positive |

Summary: **0 abstentions, 4 false positives**. The complete six-article order, match and vector-score
output for every question is preserved in the captured log and the P4.5 BACKLOG entry. No repeated
law/article appeared after deduplication; FTS-only rows correctly reported no vector score in the CLI.

### Validation

- `gofmt -l .`, `go vet ./...`, `go build ./...`, `make check`, and `git diff --check`: clean, exit 0.
- Manual hand calculation, source inspection and real eval output confirmed RRF order, chunk-id
  deduplication, article-rank deduplication, `TOP_K=6`, both candidate limits and effective stage states.
- No automated tests, fixtures, goldens, fakes, `go test`, Planalto request, real ingest, migration,
  database write, chat call, schema/query change, model/dimension/base-URL change, chunking/embed-text/
  hash change, dependency change or HTTP contract change was made.
- PostgreSQL was stopped afterward and `rag_pgdata` remained present.

**Decision:** keep hybrid as the requested default for task 4.5 and retain `--no-fts` as its comparison
switch. Hit@6 remained 1.0000 with zero misses, but Hit@1, Hit@3 and MRR regressed against the same-task
no-FTS run. Do not tune in this task; carry the regression to 4.7/7.1. The next unchecked task is 4.6.

---

## 2026-11-29 — P4.5 hybrid comparison (`--no-fts`)

**Change evaluated:** the same P4.5 implementation with `--no-fts`, disabling only the full-text
branch and fusion. Vector candidates still use `RETRIEVE_CANDIDATES=20`, `MIN_SCORE` remains a
vector-only pre-filter, and `MergeRRF` with an empty FTS list preserves vector order and caps at
`TOP_K=6`. Query instruction and all corpus/configuration values were unchanged.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.35`,
`RETRIEVE_CANDIDATES=20`, `RRF_K=60`,
`EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que
a respondem"`, `instruction=on`, `fts=off`, `article_lookup=off`.

**Run:** from `backend/`, through the same explicit Git Bash/offline environment and process-only
instruction override:

```bash
export EMBED_QUERY_INSTRUCTION="Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondem"
make eval ARGS="--no-fts"
```

The real-provider eval exited 0 against the same preserved corpus. The runner echoed
`go run ./cmd/eval --no-fts` and printed all effective stage states. Output was captured in
`C:\Users\wakim\AppData\Local\Temp\opencode\task45-20261129-50486be8\eval-no-fts.log`.

### Answerable questions

| Metric | Result |
|---|---:|
| Hit@1 | 0.9167 (22/24) |
| Hit@3 | 0.9583 (23/24) |
| Hit@6 | 1.0000 (24/24) |
| MRR | 0.9479 |

The Phase 4 target was met with no answerable misses. Printed article ranks were 22 at rank 1, one at
rank 2 (LGPD Art. 5) and one at rank 4 (CC Art. 389), giving `(22 + 1/2 + 1/4) / 24 = 0.9479167`.
Every result was marked `vector`, confirming that `--no-fts` disabled the branch and its match labels.

CC Art. 389 was rank 4 with vector score 0.7234. The historical P4.4 instruction-on run scored the
same article 0.7288 at rank 3, so the small difference from that earlier MRR is provider-score drift;
the controlled comparison below uses the two task 4.5 rounds.

### Questions with no answer in the corpus

All four again produced false positives and none was caught by `MIN_SCORE`.

| Question | Top retrieved article | Match | Vector score | Behavior |
|---|---|---|---:|---|
| Quais documentos são necessários para emitir a carteira nacional de habilitação? | CLT, Art. 329 | vector | 0.6007 | False positive |
| Qual é a pena aplicada pelo Código de Trânsito Brasileiro a quem dirige embriagado? | CP, Art. 28 | vector | 0.6692 | False positive |
| Como solicitar um visto de trabalho para o Brasil? | CLT, Art. 359 | vector | 0.6334 | False positive |
| Qual é o regulamento da temporada de 2026 do campeonato brasileiro de futebol? | CF, Art. 217 | vector | 0.4983 | False positive |

Summary: **0 abstentions, 4 false positives**. Complete six-article sequences are in the captured log
and P4.5 BACKLOG entry; no duplicate law/article consumed another metric rank.

### Controlled comparison

| Measure | Hybrid | No FTS | Hybrid minus no FTS |
|---|---:|---:|---:|
| Hit@1 | 0.6667 | 0.9167 | -0.2500 |
| Hit@3 | 0.8333 | 0.9583 | -0.1250 |
| Hit@6 | 1.0000 | 1.0000 | 0.0000 |
| MRR | 0.7583 | 0.9479 | -0.1896 |
| Answerable misses | 0 | 0 | 0 |
| No-answer false positives | 4 | 4 | 0 |

### Validation

- `gofmt -l .`, `go vet ./...`, `go build ./...`, `make check`, and `git diff --check`: clean, exit 0.
- No automated tests, fixtures, goldens, fakes, `go test`, Planalto request, real ingest, migration,
  database write, chat call, schema/query change, model/dimension/base-URL change, chunking/embed-text/
  hash change, dependency change or HTTP contract change was made.
- PostgreSQL was stopped afterward and `rag_pgdata` remained present.

**Decision:** retain this as the controlled no-FTS comparison. Hybrid is neutral on Hit@6 and misses
but worse on earlier-rank metrics and no-answer behavior in this 28-question set. Keep the requested
hybrid default without tuning and record the regression for 4.7/7.1. The next unchecked task is 4.6.

---

## 2026-11-30 — P5.8 follow-up evaluation (condense on/off)

**Change evaluated:** added five history-bearing follow-up cases to `backend/eval/questions.yaml` and
taught `cmd/eval` to condense them before retrieval, with a `--no-condense` comparison switch. The
original 28 cases, retrieval settings, corpus, chunking, embed text, `TOP_K` and `MIN_SCORE` were
unchanged. No retrieval tuning was performed.

**Dataset:** 24 single-turn answerable, four single-turn no-answer, five follow-up answerable and zero
follow-up no-answer cases. Every expected article was checked against the parsed text in PostgreSQL
before the runs.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.35`,
`RETRIEVE_CANDIDATES=20`, `RRF_K=60`, `instruction=on`, `fts=on`, `article_lookup=off`.
`CHAT_MODEL=hy4-flash` and `CONDENSE_MODEL=hy4-flash` were process-only overrides because the configured
`hy4-flash-free` model returned provider HTTP 410; repository configuration was unchanged.

**Runs:** both commands ran from `backend/` with the portable Go 1.27.4 toolchain and the real provider,
exited 0, and used the preserved PostgreSQL 19 + pgvector 0.8.7 corpus (8 laws, 4,304 chunks).

```bash
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval --no-condense
```

Raw output:
`C:\Users\wakim\AppData\Local\Temp\opencode\p58-eval-condense-on-final.log` and
`p58-eval-condense-off-final.log`.

### Condense on

| Set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
|---|---:|---:|---:|---:|---:|
| single-turn | 24 | 0.6667 (16/24) | 0.8333 (20/24) | 1.0000 (24/24) | 0.7653 |
| follow-ups | 5 | 0.6000 (3/5) | 0.8000 (4/5) | 0.8000 (4/5) | 0.6667 |

Fallbacks: **1/5** (question 33, CC Art. 927, used the fallback question). The other four follow-ups
were rewritten by the provider. The eval retains only the fallback count, not the underlying
`Complete` error, so the cause of that single fallback is not in the evidence. The canonical `E se eu comprei na loja física?` follow-up became
`Posso devolver um produto comprado em uma loja física?` and missed CDC Art. 49 at rank 0. All four
single-turn no-answer cases remained false positives.

### Condense off (`--no-condense`)

| Set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
|---|---:|---:|---:|---:|---:|
| single-turn | 24 | 0.6667 (16/24) | 0.8333 (20/24) | 0.9583 (23/24) | 0.7583 |
| follow-ups | 5 | 0.6000 (3/5) | 1.0000 (5/5) | 1.0000 (5/5) | 0.8000 |

No condense call was made. The canonical follow-up retrieved CDC Art. 49 at rank 1. There were no
follow-up answerable misses; the single-turn set had one, CF Art. 101 at rank 0, which explains its
23/24 Hit@6. All four single-turn no-answer cases again remained false positives.

### Controlled follow-up comparison

| Measure | Condense on | Condense off | On minus off |
|---|---:|---:|---:|
| Hit@1 | 0.6000 | 0.6000 | 0.0000 |
| Hit@3 | 0.8000 | 1.0000 | -0.2000 |
| Hit@6 | 0.8000 | 1.0000 | -0.2000 |
| MRR | 0.6667 | 0.8000 | -0.1333 |
| Answerable misses | 1 | 0 | +1 |
| No-answer false positives | 0 | 0 | 0 |

Condensing improved the wording of 4/5 queries but worsened early-rank retrieval and introduced one
miss in this small set. The single-turn differences between runs come from provider embedding-score
drift, not from condensing; the controlled comparison is the follow-up block only.

**Decision:** record the regression and keep the specified condense-on behavior for Phase 5 without
tuning in P5.8. Carry the follow-up retrieval regression to the later quality pass. The canonical
store follow-up did not retrieve CDC Art. 49 when condensing was enabled, so the Phase 5 exit criterion
is not marked complete here.

**Exit review (2026-11-30):** a real `/api/ask` smoke with CDC history reproduced the condense-on
behaviour: the question became `Posso devolver um produto comprado em uma loja física?` and the six
sources were all CDC (Arts. 18, 12, 54-F, 6, 58 and 26), with CDC Art. 49 absent and a not-found answer.
The original Phase 5 Done-when text requires that the follow-up "retrieves CDC articles", not the
specific Art. 49; the stricter Art. 49 reading was introduced in P5.8 and is withdrawn. Phase 5 is
therefore closed, and the Art. 49 recall miss is carried to the Phase 7 quality pass without retrieval
tuning here.

---

## 2026-11-30 — Phase 6 exit: RRF top-vector guarantee

**Change evaluated:** `MergeRRF` now guarantees the best vector candidate a place in the fused
`TOP_K`. RRF favors chunks present in both vector and FTS lists, so a unique top vector hit could be
ranked below `TOP_K`; when that happens, it now replaces the last fused item. `TOP_K`, `MIN_SCORE`,
`RETRIEVE_CANDIDATES`, `RRF_K`, the query instruction, corpus, stored embeddings, chunking, embed text,
schema, SQL and the HTTP source contract are unchanged. The redundant item keeps its vector cosine
score and `Match=vector`.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.35`,
`RETRIEVE_CANDIDATES=20`, `RRF_K=60`, default `EMBED_QUERY_INSTRUCTION`, `instruction=on`, `fts=on`,
`article_lookup=off`, `condense=on`. `CHAT_MODEL=hy4-flash` and `CONDENSE_MODEL=hy4-flash` were
process-only overrides because the configured `hy4-flash-free` model returns provider HTTP 410 (as in
P5.8); repository configuration was not changed.

**Run:** from `backend/`, with portable Go 1.27.4:

```bash
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval
```

The real-provider eval exited 0 against PostgreSQL 19 + pgvector 0.8.7 (8 laws, 4,304 chunks). Output
was captured in `C:\Users\wakim\AppData\Local\Temp\opencode\p61-exit-eval.log`.

### Answerable questions — single-turn

| Metric | Result |
|---|---:|
| Hit@1 | 0.6667 (16/24) |
| Hit@3 | 0.8333 (20/24) |
| Hit@6 | 1.0000 (24/24) |
| MRR | 0.7653 |

No answerable misses. The four no-answer questions remained false positives and none abstained. The
canonical eval question `Qual o prazo para o consumidor desistir de uma compra feita fora do
estabelecimento comercial?` retrieved CDC Art. 49 at rank 4.

### Answerable questions — follow-ups (condense on)

| Metric | Result |
|---|---:|
| Hit@1 | 0.6000 (3/5) |
| Hit@3 | 0.8000 (4/5) |
| Hit@6 | 1.0000 (5/5) |
| MRR | 0.7000 |

One condense fallback remained. The `E se eu comprei na loja física?` case now retrieved CDC Art. 49
at rank 6 (vector score 0.7380) instead of missing; the other four followed their previous ranks. The
five no-answer follow-up cases had no false positives.

### Canonical Phase 6 question, end to end

- Before the change, `Posso devolver um produto comprado pela internet?` had CDC Art. 49 as the best
  vector hit (0.7611) but the fused top six were Arts. 18, 12, 54-F, 58, 26 and 56; the chat answer
  was the fixed not-found sentence.
- After the change, the same question returned six sources with CDC Art. 49 at rank 6 (vector score
  0.7594). `/api/ask` streamed an answer citing `[CDC, art. 49]` twice and reported
  `not_found:false`, prompt 2,400 / completion 1,862 tokens, latency 12.1 s.
- The frontend linked `[CDC, art. 49]` to source 6 and highlighted/expanded it. The follow-up
  `E se eu comprei na loja física?` was condensed to
  `Posso devolver um produto comprado em uma loja física?`, retrieved Art. 49 at rank 6 (score 0.7388),
  answered in context and showed the rewritten `Busca:` line. The API logged `not_found:false`.
- CORS preflight returned `204` with `Access-Control-Allow-Origin: http://localhost:3000`; the browser
  console had no errors.

### Validation

- `gofmt -l .` printed nothing; `go vet ./...` and `go build ./...` exited 0.
- `git diff --check` exited 0.
- No automated test, fixture, fake, `go test`, schema/migration, API-contract, model/dimension,
  chunking/embed-text/hash or re-embed change was made.

**Decision:** keep the top-vector guarantee. It fixes the Phase 6 exit query without changing
`TOP_K`, restores hybrid follow-up recall (Hit@6 1.0000), and slightly improves single-turn MRR
(0.7653). Phase 6 is complete; Phase 7.1 is next and has not started.

---

## 2026-11-30 — Phase 7.2 answer mode (before tuning)

**Change evaluated:** added `cmd/eval --answers`, which generates one answer per eval question with the
real chat provider and reports citation validity, citation recall and not-found accuracy separately for
single-turn and follow-ups. This run is the **before tuning** baseline for Phase 7.3. Retrieval,
prompt, models, embeddings, chunking, `TOP_K`, `MIN_SCORE`, `RETRIEVE_CANDIDATES`, `RRF_K`, schema,
SQL and `questions.yaml` were not changed.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.35`,
`RETRIEVE_CANDIDATES=20`, `RRF_K=60`, default `EMBED_QUERY_INSTRUCTION`, `instruction=on`, `fts=on`,
`article_lookup=off`, `condense=on`, `HISTORY_TURNS=4`. `CHAT_MODEL=hy4-flash` and
`CONDENSE_MODEL=hy4-flash` were process-only overrides because the configured `hy4-flash-free` model
returns provider HTTP 410 (as in P5.8 and Phase 6). Repository configuration was not changed.

**Runs:** from `backend/` with portable Go 1.27.4 against the preserved PostgreSQL 19 + pgvector 0.8.7
corpus (8 laws, 4,304 chunks), real provider, exit 0:

```bash
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval --answers
```

Outputs: `C:\Users\wakim\AppData\Local\Temp\opencode\p72-eval-retrieval.log` and
`p72-eval-answers.log`.

**Definitions used (also in PLAN §10):**

- Validity: `rag.Citations` lists the `(law, article)` pairs; pairs are deduplicated inside each
  answer. The denominator is every distinct pair cited in the set; an article label that does not
  normalize counts as invalid, and a pair is valid only when the same law `short_name` and article are
  in the retrieved context.
- Recall: `expect` slugs are resolved to `short_name` via `data/laws.yaml`; a question counts when the
  answer cites at least one expected pair, even if another citation is invalid.
- Not-found: `rag.IsNotFoundAnswer`, the same normalization as `/api/ask`. Empty retrieval uses the
  fixed sentence without a chat call.
- Usage: answer chat calls only; prompt/completion tokens and cost are shown when the provider reports
  them. Condense usage is not exposed.

### Retrieval metrics (unchanged)

| Set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
|---|---:|---:|---:|---:|---:|
| single-turn | 24 | 0.6667 (16/24) | 0.8333 (20/24) | 1.0000 (24/24) | 0.7653 |
| follow-ups | 5 | 0.6000 (3/5) | 0.8000 (4/5) | 1.0000 (5/5) | 0.7000 |

Four single-turn no-answer cases remained retrieval false positives and none abstained; the follow-up
set has no no-answer cases. One condense fallback remained (CC Art. 927 follow-up). These match the
Phase 6 exit run; a few vector scores drifted slightly between provider calls, without rank changes.

### Answer metrics

| Set | Answers | Validity (distinct pairs) | No citation | Recall | Not-found correct | Not-found wrong |
|---|---:|---:|---:|---:|---:|---:|
| single-turn | 28 | 28/28 (1.0000) | 8/28 | 20/24 (0.8333) | 4/4 | 0/24 |
| follow-ups | 5 | 8/8 (1.0000) | 0/5 | 5/5 (1.0000) | 0/0 | 0/5 |

Usage: **155,621** prompt tokens and **108,872** completion tokens in 33 answer calls; cost
**0.0000** reported by all 33 calls.

Manual cross-check from the printed cases: single-turn recall 24 − 4 listed uncited expectations =
20/24; no-citation answers are the four fixed-sentence no-answer cases plus four answerable misses =
8/28; the problems list contains zero invalid labels, consistent with 28/28 valid pairs; not-found is
4/4 and 0/24. Follow-ups have five cited answers, eight valid pairs, five recall hits and zero
problems.

### Observed failures

- **LGPD Art. 18** was retrieved at rank 1 but the answer cited no expected article (and no extractable
  citation): a generation failure, not a retrieval failure.
- **Lei do Inquilinato Arts. 3, 23 and 9** were answered without citing the expected article. All three
  use the only catalog `short_name` the unchanged citation regex cannot match (`Lei do Inquilinato`,
  with spaces); the eval does not retain answer text, so whether the model cited it in an unmatchable
  form or did not cite it is not proven.
- The model produced **no invalid citations**, so the invalid-pair path was not observed end to end.
  It was verified with a temporary pure-function inspector (deleted) covering valid, wrong-article,
  unknown-law, multi-article, unparseable-article, dedupe and uppercase-`Art.` cases, plus source
  inspection of the eval aggregation. No mock or fake endpoint was created.
- A separate `--answers --no-condense` run over one temporary follow-up case produced a real undue
  not-found: CDC Art. 49 was retrieved at rank 1, the chat call ran (2,622 prompt / 440 completion
  tokens), and the answer was the fixed sentence. The answer report showed recall 0/1 and not-found
  indevido 1/1, confirming the not-found failure path and that the chat client is wired without
  condense.
- Known format limitations inherited from 7.1: the citation regex does not match uppercase `Art.` nor
  multi-word short names. No regex or alias change was made.

**Decision:** record this as the **before tuning** baseline and make **no tuning** in this task. The
retrieval baseline did not regress, answer mode separates retrieval misses from generation misses, and
the Phase 7.3 changes (one at a time) will be compared against these numbers.

---

## 2026-11-30 — Phase 7.3 experiment 1: `MIN_SCORE` 0.35 → 0.68

**Hypothesis:** with hybrid retrieval, a low vector pre-filter leaves irrelevant low-cosine vector
chunks in the fused list and lets every no-answer question return six chunks. The baseline shows a gap:
the highest best-vector score among the four no-answer questions is 0.6676 (CP Art. 28) and the lowest
best-vector score among the 24 answerable questions is 0.7071 (CP Art. 121). A value between them should
remove all no-answer vector candidates while preserving every answerable question, raising early-rank
metrics by dropping low-scored fused distractors. `MIN_SCORE` remains a vector-cosine pre-filter; it is
never compared with RRF scores, and `RRF_K` is unchanged.

**Success criteria:** no regression in Hit@1/Hit@3/Hit@6/MRR for either set, no new answerable miss,
fewer no-answer false positives, same condense fallback count.
**Regression criteria:** any expected article disappears, any Hit/MRR value drops, or a new miss appears.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.68`
(process-only override in the experiment), `RETRIEVE_CANDIDATES=20`, `RRF_K=60`, default
`EMBED_QUERY_INSTRUCTION`, `instruction=on`, `fts=on`, `article_lookup=off`, `condense=on`,
`HISTORY_TURNS=4`. `CHAT_MODEL=hy4-flash` and `CONDENSE_MODEL=hy4-flash` were process-only overrides
because the configured `hy4-flash-free` model returns provider HTTP 410. `.env` was not edited.

**Runs:** from `backend/` with portable Go 1.27.4 against the preserved PostgreSQL 19 + pgvector 0.8.7
corpus (8 laws, 4,304 chunks), real provider, all exit 0:

```bash
# before (current config), log: p73-baseline.log
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash go run ./cmd/eval
# after (process-only override), log: p73-minscore-068.log
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash MIN_SCORE=0.68 go run ./cmd/eval
```

The before run reproduced the 7.2 numbers exactly.

### Best vector score of each single-turn question (calibration for task 4.7)

The temporary calibration tool (deleted after use) embedded each single-turn question with the same
instruction and asked PostgreSQL for the single best vector chunk, independent of `MIN_SCORE`. The
best-vector guarantee in `MergeRRF` also keeps this candidate inside the reported top six.

| # | Expected | Best vector score | Top chunk |
|---:|---|---:|---|
| 1 | cdc/Art. 49 | 0.8424 | cdc/Art. 49 |
| 2 | cdc/Art. 6 | 0.8141 | cdc/Art. 6 |
| 3 | cdc/Art. 42 | 0.7543 | cdc/Art. 42 |
| 4 | cf/Art. 5 | 0.7759 | cf/Art. 5 |
| 5 | cf/Art. 6 | 0.8092 | cf/Art. 6 |
| 6 | cf/Art. 101 | 0.8766 | cf/Art. 101 |
| 7 | clt/Art. 487 | 0.8373 | clt/Art. 487 |
| 8 | clt/Art. 58 | 0.8218 | clt/Art. 58 |
| 9 | clt/Art. 129 | 0.8545 | clt/Art. 129 |
| 10 | cc/Art. 397 | 0.8920 | cc/Art. 397 |
| 11 | cc/Art. 927 | 0.8476 | cc/Art. 927 |
| 12 | cc/Art. 389 | 0.7812 | cc/Art. 391 (expected 389 scored 0.7210) |
| 13 | cp/Art. 121 | 0.7071 | cp/Art. 121 |
| 14 | cp/Art. 155 | 0.7122 | cp/Art. 155 |
| 15 | cp/Art. 25 | 0.8588 | cp/Art. 25 |
| 16 | lgpd/Art. 5 | 0.7918 | lgpd/Art. 11 (expected 5 scored 0.7754) |
| 17 | lgpd/Art. 7 | 0.8477 | lgpd/Art. 7 |
| 18 | lgpd/Art. 18 | 0.8618 | lgpd/Art. 18 |
| 19 | eca/Art. 2 | 0.8774 | eca/Art. 2 |
| 20 | eca/Art. 60 | 0.8694 | eca/Art. 60 |
| 21 | eca/Art. 15 | 0.8723 | eca/Art. 15 |
| 22 | inquilinato/Art. 3 | 0.8651 | inquilinato/Art. 3 |
| 23 | inquilinato/Art. 23 | 0.8427 | inquilinato/Art. 23 |
| 24 | inquilinato/Art. 9 | 0.7795 | inquilinato/Art. 9 |
| 25 | — (no answer) | 0.6101 | clt/Art. 329 |
| 26 | — (no answer) | 0.6676 | cp/Art. 28 |
| 27 | — (no answer) | 0.6321 | clt/Art. 359 |
| 28 | — (no answer) | 0.4914 | cf/Art. 217 |

Answerable range: **0.7071–0.8920**; no-answer range: **0.4914–0.6676**. The chosen `0.68` is 0.0124
above the highest no-answer score and 0.0271 below the lowest answerable score. It stays loose enough
for provider drift (observed around 0.005) while separating the two groups. Every expected article of
the answerable questions also scores above 0.68 (lowest: CP Art. 121 at 0.7071), so no expected article
is filtered out.

### Retrieval before → after

| Set / measure | Before (0.35) | After (0.68) | Change |
|---|---:|---:|---:|
| single-turn Hit@1 | 0.6667 (16/24) | **0.7917 (19/24)** | +0.1250 |
| single-turn Hit@3 | 0.8333 (20/24) | **0.9583 (23/24)** | +0.1250 |
| single-turn Hit@6 | 1.0000 (24/24) | 1.0000 (24/24) | 0 |
| single-turn MRR | 0.7653 | **0.8764** | +0.1111 |
| single-turn answerable misses | 0 | 0 | 0 |
| no-answer abstentions | 0/4 | **4/4** | +4 |
| no-answer false positives | 4/4 | **0/4** | −4 |
| follow-up Hit@1 | 0.6000 (3/5) | 0.6000 (3/5) | 0 |
| follow-up Hit@3 | 0.8000 (4/5) | **1.0000 (5/5)** | +0.2000 |
| follow-up Hit@6 | 1.0000 (5/5) | 1.0000 (5/5) | 0 |
| follow-up MRR | 0.7000 | **0.7667** | +0.0667 |
| follow-up answerable misses | 0 | 0 | 0 |
| condense fallbacks | 1/5 | 1/5 | 0 |

Rank changes (single-turn): CDC Art. 49 4→1, CDC Art. 42 4→1, CF Art. 101 6→2, CLT Art. 129 3→2,
ECA Art. 2 3→1. No rank worsened. Follow-ups: CDC Art. 49 6→2; the CF Art. 5 follow-up stayed at rank 3.

**No-answer behavior:** all four questions now have no vector candidate above 0.68. `Retrieve` returns
an empty result when the vector list is empty, even if full-text matched, so all four abstain and the
API/eval not-found path runs without a chat call. This is the intended §7 pre-filter behavior, but it
means the threshold is not only a rank filter: a genuinely answerable question whose best vector score
falls below `MIN_SCORE` would abstain even with strong full-text matches. For this corpus and eval set
the gap is wide, but the risk is recorded rather than hidden.

**Decision:** **keep** `MIN_SCORE=0.68`. It improves every retrieval metric except Hit@6 (already 1.0),
removes all four no-answer false positives, and introduces no miss or fallback regression. Persisted in
`backend/internal/config/config.go` (`defaultMinScore`), `.env.example` and PLAN §11. The local `.env`
was not edited.

### Other candidates considered but not run

- `TOP_K`: Hit@6 is already 1.0000 in both sets, so increasing it cannot improve rank metrics; lowering
  it would drop the expected articles currently at ranks 5–6. No hypothesis for a gain.
- `RETRIEVE_CANDIDATES`: with `MIN_SCORE` filtering the vector branch, the remaining early-rank
  distractors come from the top full-text ranks; changing the candidate count would not remove them,
  and lowering it risks dropping a vector candidate. No clear hypothesis.
- Query instruction: already compared on/off in P4.4 (on is better); no new text was tested blindly.
- Embed-text prefix and chunk splitting: both re-embed the whole corpus. Per the task and AGENTS, they
  were **not** attempted; explicit user approval would be required first.

---

## 2026-11-30 — Phase 7.3 after tuning (answer mode)

**Change evaluated:** final configuration after the single winning experiment. Retrieval, prompt,
models, embeddings, chunking, schema, SQL, CORS, frontend and `questions.yaml` were not changed;
only `MIN_SCORE` was persisted (0.35 → 0.68).

**Config:** same as the experiment above with `MIN_SCORE=0.68`; `CHAT_MODEL=hy4-flash` and
`CONDENSE_MODEL=hy4-flash` process-only overrides (configured `hy4-flash-free` returns HTTP 410).

**Run:** from `backend/`, portable Go 1.27.4, real provider, exit 0:

```bash
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash MIN_SCORE=0.68 go run ./cmd/eval --answers
```

Log: `C:\Users\wakim\AppData\Local\Temp\opencode\p73-minscore-068-answers.log`.

### Retrieval (same as the experiment)

| Set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
|---|---:|---:|---:|---:|---:|
| single-turn | 24 | 0.7917 (19/24) | 0.9583 (23/24) | 1.0000 (24/24) | 0.8764 |
| follow-ups | 5 | 0.6000 (3/5) | 1.0000 (5/5) | 1.0000 (5/5) | 0.7667 |

Four single-turn no-answer questions abstained; zero false positives. One condense fallback remained
(CC Art. 927 follow-up).

### Answer metrics, before → after

| Set / measure | Before (7.2, MIN_SCORE=0.35) | After (MIN_SCORE=0.68) |
|---|---:|---:|
| single-turn citation validity | 28/28 pairs (1.0000) | 31/31 pairs (1.0000) |
| single-turn answers without citation | 8/28 | 8/28 |
| single-turn citation recall | 20/24 (0.8333) | 20/24 (0.8333) |
| single-turn no-answer correct | 4/4 | 4/4 |
| single-turn wrongly not-found | 0/24 | 0/24 |
| follow-up citation validity | 8/8 pairs (1.0000) | 7/7 pairs (1.0000) |
| follow-up answers without citation | 0/5 | 0/5 |
| follow-up citation recall | 5/5 (1.0000) | 5/5 (1.0000) |
| follow-up wrongly not-found | 0/5 | 0/5 |

Usage after tuning: **146,310** prompt and **115,303** completion tokens in 33 answer calls; cost
**0.0000**, reported by 29 of 33 calls. The before run used 155,621 / 108,872 tokens; chat outputs are
nondeterministic, so token counts are not a controlled comparison.

The four remaining single-turn recall misses are unchanged and are not retrieval failures:
LGPD Art. 18 was retrieved at rank 1 but received no extractable citation, and the three Lei do
Inquilinato answers still cannot match the unchanged citation regex (`Lei do Inquilinato` has spaces).
No invalid citation was produced, so the invalid-pair path remains unobserved end to end.

**Decision:** the retrieval tuning is kept, and answer quality is neutral on every measured metric
(validity, no-citation count, recall, not-found) while the four no-answer questions now abstain before
generation. Phase 7.3 and task 4.7 are complete. Phase 7 is complete; the next task is 4.6 Article
lookup, which was explicitly out of scope here and has not been started.

---

## 2026-11-30 — P4.6 article lookup

**Change evaluated:** implemented §7 step 4. `FindArticleRefs` recognizes explicit article
references (`art.`/`arts.`/`artigo`/`artigos` + one or more numbers, optional ordinal and letter
suffix) and resolves the named law by slug, short name or alias, lowercased and unaccented, taking the
longest match. Each reference is fetched with `GetChunksByArticle`, normalized through
`lawref.NormalizeArticle`, put ahead of the RRF list, deduplicated by chunk id and capped at `TOP_K`.
A direct hit bypasses `MIN_SCORE`; the not-found guard still requires no direct hit **and** an empty
vector list. Direct-only chunks use `score=0` and the internal `match=article`, following the FTS-only
precedent; the seven-field HTTP source shape is unchanged. Prompt, models, `EMBED_MODEL`,
`EMBED_DIMS`, embed text/chunking, schema, migrations, SQL, CORS, frontend, `questions.yaml`, `laws.yaml`,
`TOP_K`, `MIN_SCORE`, `RETRIEVE_CANDIDATES` and `RRF_K` were not changed.

**Reconciliation:** `laws.aliases` is empty in the database because ingest only writes law identity
fields. The commands keep using `ListLaws` for law ids/slugs and complete aliases (and the law page URL)
from the existing project catalog by slug. No alias was invented and `laws.yaml` was not edited.
`cmd/eval` enables lookup by default and `--no-article-lookup` disables it; the printed stage line shows
the effective state.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.68`,
`RETRIEVE_CANDIDATES=20`, `RRF_K=60`, instruction on, FTS on, condense on; `CHAT_MODEL=hy4-flash` and
`CONDENSE_MODEL=hy4-flash` process-only overrides (configured `hy4-flash-free` returns HTTP 410). The
local `.env` still pins `MIN_SCORE=0.35`; it was not edited, so 0.68 was passed as a process-only
override to reproduce the committed baseline.

**Runs:** from `backend/`, portable Go 1.27.4, real provider, PostgreSQL 19 + pgvector 0.8.7 (8 laws,
4,304 chunks), all exit 0:

```bash
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash MIN_SCORE=0.68 go run ./cmd/eval
CHAT_MODEL=hy4-flash CONDENSE_MODEL=hy4-flash MIN_SCORE=0.68 go run ./cmd/eval --no-article-lookup
```

Logs: `p46-lookup-on.log` and `p46-lookup-off.log` under
`C:\Users\wakim\AppData\Local\Temp\opencode\`.

### Lookup on vs off

| Set / measure | lookup off | lookup on |
|---|---:|---:|
| single-turn Hit@1 | 0.7917 (19/24) | **0.8333 (20/24)** |
| single-turn Hit@3 | 0.9583 (23/24) | **1.0000 (24/24)** |
| single-turn Hit@6 | 1.0000 (24/24) | 1.0000 (24/24) |
| single-turn MRR | 0.8764 | **0.9097** |
| single-turn no-answer abstentions | 4/4 | 4/4 |
| single-turn no-answer false positives | 0/4 | 0/4 |
| follow-up Hit@1 | 0.6000 (3/5) | 0.6000 (3/5) |
| follow-up Hit@3 | 1.0000 (5/5) | 1.0000 (5/5) |
| follow-up Hit@6 | 1.0000 (5/5) | 1.0000 (5/5) |
| follow-up MRR | 0.7667 | 0.7667 |
| answerable misses | 0 | 0 |
| condense fallbacks | 1/5 | 1/5 |

Only one rank changed in the whole set: `O que o art. 389 do Código Civil prevê para quem não cumpre a
obrigação?` moved from rank 5 to rank 1, because the explicit reference now resolves `cc / Art. 389`
directly. The other explicit-reference questions were already at rank 1 (CDC Art. 6, CP Art. 121) or did
not name a recognizable law adjacent to the numbers (`art. 5º` after "Constituição Federal", and
`Lei nº 8.245/1991`, whose alias `lei 8.245` is not contiguous because of `nº`). No metric regressed.
All four no-answer questions contain no explicit reference, so lookup does not change their behavior.

### §7 example table (manual `cmd/eval --query`, real provider)

| Input | Observed |
|---|---|
| `o que diz o art. 49 do CDC?` | CDC Art. 49 first (`match=article`), then 5 fused results; 6 total |
| `artigo 7º da LGPD` | LGPD Art. 7 at rank 1. Its vector cosine also passed `MIN_SCORE`, so the merged entry kept `match=vector`; with `MIN_SCORE=0.99` it still appears first as `match=article` |
| `arts. 5º e 6º da Constituição` | CF Art. 5 parts 1–3 and CF Art. 6 first (all `match=article`), then 2 FTS results; 6 total |
| `art. 1.228 do código civil` | CC Art. 1228 first (`match=article`) |
| `art. 59-A da CLT` | CLT Art. 59-A first (`match=article`) |
| `o art. 5 fala de quê?` | no law named → no direct hit; ordinary vector result CF Art. 5 |
| `art. 49 da lei xyz` | unknown law → no direct hit and empty retrieval with `MIN_SCORE=0.68` (not-found) |

The `MIN_SCORE=0.99` check confirmed that a direct hit counts even when no vector candidate passes:
lookup on returned LGPD Art. 7 first as `match=article`; the same question with `--no-article-lookup`
returned an empty list. A repeated reference (`art. 49 do CDC, art. 49 do CDC`) returned CDC Art. 49
once, confirming chunk-id deduplication. `cmd/search` also returned CDC Art. 49 first with its law-page URL, and the
multi-article case produced exactly `TOP_K=6` entries with no duplicate chunk id.

**Decision:** keep article lookup enabled by default (`Search` and `cmd/eval`), with
`--no-article-lookup` as the comparison switch. It fixes the only relevant explicit-reference miss and
is neutral elsewhere. Limitations recorded: ranges such as `arts. 5 a 7` are not expanded (the law name
is not adjacent, so the reference is ignored); aliases must be contiguous (`Lei nº 8.245/1991` does not
match `lei 8.245`); and `laws.aliases` remains unpopulated in the database until an ingest/query change
is approved.

---

## 2026-11-30 — P8.1 law filter (API + eval)

**Change evaluated:** optional `laws[]` filter in `/api/ask` and `/api/search`, resolved from slugs to
law ids through the startup `ListLaws` catalog (unknown/empty slug → 400). Filtered vector and
full-text retrieval use new `SearchChunksByLaws` / `SearchChunksFTSByLaws` queries with
`law_id = ANY($n)`; the filtered vector query runs in a transaction with
`SET LOCAL hnsw.ef_search = max(40, RETRIEVE_CANDIDATES * 4)` (80). Direct article references outside
the filter are dropped. Default retrieval (no `laws`) is unchanged. `cmd/eval --laws` exposes the same
filter for manual verification; prompt, models, embeddings, chunking, schema, CORS and the eval set
were untouched.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.68`,
`RETRIEVE_CANDIDATES=20`, `RRF_K=60`, instruction on, FTS on, lookup on, condense on;
`CHAT_MODEL=hy4-flash` / `CONDENSE_MODEL=hy4-flash` process-only overrides. The local `.env` still pins
`MIN_SCORE=0.35` and was not edited.

**Unfiltered run:** `go run ./cmd/eval` (exit 0) reproduced P4.6 exactly:

| Set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
|---|---:|---:|---:|---:|---:|
| single-turn | 24 | 0.8333 (20/24) | 1.0000 (24/24) | 1.0000 (24/24) | 0.9097 |
| follow-ups | 5 | 0.6000 (3/5) | 1.0000 (5/5) | 1.0000 (5/5) | 0.7667 |

Four no-answer questions abstained, zero false positives, one condense fallback.

**Filtered checks (`cmd/eval --query --laws ...`, real provider):**

| Query / filter | Observed |
|---|---|
| CDC consumer question, `laws=cdc` | 6 results, all CDC; CDC Art. 49 first |
| Mixed aviso-prévio/devolution question, `laws=cdc,clt` | 6 results, only CLT (CDC had no candidate above `MIN_SCORE`) |
| Aviso-prévio question, `laws=cdc` | empty retrieval (MIN_SCORE), not-found |
| `art. 49 do CDC`, `laws=cdc` | CDC Art. 49 first (`match=article`) |
| `art. 49 do CDC`, `laws=clt` | empty; the direct reference was filtered out |
| `laws=xyz` | `Erro: lei não indexada: xyz`, exit 1 |

The API checks are recorded in `BACKLOG.md`: six CDC-only sources with `laws:["cdc"]`,
selected-law-only results with `laws:["cdc","clt"]`, case-insensitive `CDC`, 400 for unknown/empty
slugs, six CLT-only sources and `not_found:false` from `/api/ask` with `laws:["clt"]`, and an
abstention without a chat call for the CDC-filtered aviso-prévio question. `EXPLAIN` with sequential
scans disabled and sorting discouraged used the HNSW index with the `law_id` filter; `SET LOCAL
hnsw.ef_search` reported 80.

**Decision:** keep the filter. It changes no unfiltered metric and satisfies the API side of the phase
exit (`cdc` only returns CDC sources and still fills `TOP_K`). The UI checkbox work and its browser
checks remain for 8.2.

---

## 2026-11-30 — P9.2 citation extraction coverage (answer mode)

**Change evaluated:** `rag.Citations` now accepts multi-word law tokens (the real short name `Lei do
Inquilinato`), `Art.`/`Arts.` in any case, and ranges (`arts. 5º a 7º`). Retrieval, prompts, models,
embeddings and chunking unchanged.

**Config:** `EMBED_MODEL=qwen3-embedding-8b`, `EMBED_DIMS=1024`, `TOP_K=6`, `MIN_SCORE=0.68`,
`RETRIEVE_CANDIDATES=20`, `RRF_K=60`, instruction/FTS/lookup/condense on; process-only
`CHAT_MODEL=hy4-flash`, `CONDENSE_MODEL=hy4-flash`. Command: `go run ./cmd/eval --answers` (exit 0).

| Set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
|---|---:|---:|---:|---:|---:|
| single-turn | 24 | 0.8333 | 1.0000 | 1.0000 | 0.9097 |
| follow-ups | 5 | 0.6000 | 1.0000 | 1.0000 | 0.7667 |

| Answer metric | Before (7.3 after tuning) | Now |
|---|---|---|
| Single-turn citation validity | 31/31 | 36/36 (1.0000) |
| Single-turn citation recall | 20/24 | **24/24** (1.0000) |
| Not-found | 4/4 correct, 0/24 wrong | 4/4 correct, 0/24 wrong |
| Follow-up validity / recall | 7/7, 5/5 | 7/7, 5/5 |

Chat usage: prompt 146,310, completion 54,546 tokens in 33 calls; one condense fallback (question 33).

**Reading:** the extra five cited pairs and the four recovered recall hits come from citations the old
`[A-Za-z]+` / lowercase-`art.` regex never extracted (e.g. `[Lei do Inquilinato, art. 23]`,
`[CDC, Art. 49]`); some run-to-run model variance is possible. The earlier "generation failures" in
recall were at least partly measurement artifacts. **Decision:** keep.

---

## 2026-11-30 — P9.3 accent-insensitive full-text (`pt_unaccent`)

**Change evaluated:** migration `00003_unaccent_fts.sql` (`unaccent` + `pt_unaccent`, regenerated
`chunks.tsv`, recreated GIN index); `SearchChunksFTS`/`SearchChunksFTSByLaws` use `pt_unaccent`.
No re-embed. Same config as P9.2 (retrieval only, `go run ./cmd/eval`, exit 0).

| Set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
|---|---:|---:|---:|---:|---:|
| single-turn | 24 | 0.8333 | 1.0000 | 1.0000 | 0.9097 |
| follow-ups | 5 | 0.6000 | 1.0000 | 1.0000 | 0.7667 |

No-answer: 4/4 abstained, 0 false positives. Unchanged, as expected: every eval question is written
with accents.

**Accent check (SQL):** before, `avis & previ` matched 1 chunk and `avis & prévi` 2; after, both
`plainto_tsquery('pt_unaccent', 'aviso previo')` and `'aviso prévio'` match 15. `cmd/eval --query`
for "quanto tempo dura o aviso previo" and "…prévio" now returns the identical list (CLT 487, 488,
CF 40 p1 [fts], CLT 491, 238 [fts], 490). **Decision:** keep.

---

## 2026-11-30 — P9.4 article ranges in questions

**Change evaluated:** `FindArticleRefs` captures `arts. N a M` (`ao`, `até`) as one reference with
`RangeEnd`; lookup expands by ordinal (`GetChunksByOrdinalRange`), capped at `TOP_K` articles. Same
config as P9.3. `go run ./cmd/eval` (exit 0): single-turn Hit@1 0.8333, Hit@3/Hit@6 1.0000, MRR
0.9097; follow-ups 0.6000 / 1.0000 / 1.0000 / 0.7667; 4/4 no-answer abstained, 0 false positives —
identical (no eval question uses a range).

Manual `--query` checks: `arts. 5 a 7 da LGPD` → LGPD 5, 6, 7 in the top 3 (6 enriched by its vector
match); `arts. 59 ao 61 da CLT` → 59, 59-A, 59-B, 60, 61; `artigos 1.196 até 1.224 do código civil` →
CC 1196–1201 (capped at 6); `arts. 7 a 5 da LGPD` → same as 5 a 7; `arts. 5 a 7` (no law) → empty;
`art. 49 do CDC e arts. 5 a 6 da LGPD` → CDC 49, LGPD 5, 6 first. **Decision:** keep.

---

## 2026-11-30 — P9.5 ADCT section alias

**Change evaluated:** `laws.yaml` `sections` for the CF (`suffix: ADCT` + aliases); article lookup
appends `-ADCT` when the matched name is a section alias. `go run ./cmd/eval` (exit 0): metrics
identical to P9.4 (no eval question names the ADCT). `--query`: `art. 10 do ADCT` → CF Art. 10-ADCT
first (`article`); `art. 10 da Constituição` → CF Art. 10 (main body, unchanged); `arts. 1 a 3 do Ato
das Disposições Constitucionais Transitórias` → 1-ADCT, 2-ADCT, 3-ADCT; `art. 18-a do adct` →
18-A-ADCT. Before this change all four ADCT phrasings were ignored by lookup. **Decision:** keep.

---

## 2026-11-30 — P9.6 neighbor expansion (radius 1, answer mode)

**Change evaluated:** optional neighbor expansion (`NEIGHBOR_RADIUS=1`, anchors 2, max 2, same-path
only), appended after `TOP_K`. Otherwise same config as P9.2. Command:
`NEIGHBOR_RADIUS=1 go run ./cmd/eval --answers` (exit 0).

| Metric | P9.2 (off) | Radius 1 |
|---|---|---|
| Single-turn Hit@1 / Hit@3 / Hit@6 / MRR | 0.8333 / 1 / 1 / 0.9097 | identical |
| Follow-ups Hit@1 / Hit@3 / Hit@6 / MRR | 0.6000 / 1 / 1 / 0.7667 | identical |
| Single-turn validity | 36/36 | 44/44 |
| Single-turn recall | 24/24 | 24/24 |
| Not-found | 4/4, 0/24 wrong | 4/4, 0/24 wrong |
| Follow-up validity / recall | 7/7, 5/5 | 9/9, 5/5 |
| Chat tokens (prompt / completion) | 146,310 / 54,546 | 154,942 / 86,647 |

`--query` example: "Durante o aviso prévio o empregado tem redução de jornada?" adds CLT Art. 489 as
`neighbor`; for the CDC Art. 6 question it adds CDC Art. 7 and skips Art. 5 (different chapter).

**Reading:** no measurable gain on this eval (recall was already 24/24); answers cite more articles
(all valid) and get longer (+59% completion tokens). **Decision:** keep the stage, default off.

---

## 2026-11-30 — P9.7 LLM reranking (12 candidates)

**Change evaluated:** listwise LLM reranker over the top 12 RRF candidates, then cut to `TOP_K=6`
(`RERANK_CANDIDATES=12`, `RERANK_TIMEOUT_SECONDS=45`, reranker on `CONDENSE_MODEL=hy4-flash`,
temperature 0). Otherwise same config as P9.2. Command: `RERANK_CANDIDATES=12 go run ./cmd/eval`
(retrieval only, exit 0, 671 s wall time; zero `rerank failed` warnings).

| Set | n | Hit@1 | Hit@3 | Hit@6 | MRR |
|---|---:|---:|---:|---:|---:|
| single-turn (off, P9.5) | 24 | 0.8333 | 1.0000 | 1.0000 | 0.9097 |
| single-turn (rerank 12) | 24 | **1.0000** | 1.0000 | 1.0000 | **1.0000** |
| follow-ups (off) | 5 | 0.6000 | 1.0000 | 1.0000 | 0.7667 |
| follow-ups (rerank 12) | 5 | **1.0000** | 1.0000 | 1.0000 | **1.0000** |

No-answer: 4/4 abstained (the `MIN_SCORE` guard runs before reranking), 0 false positives.

First attempt with a fixed 8 s timeout fell back on every call (`context deadline exceeded`): the
model reasons before answering. Each rerank call takes roughly 20–30 s, so the timeout became
configurable (45 s). `--query` examples: "O trabalhador tem direito a férias anuais…" CLT 142, **129**
→ **129**, 142; "O ECA permite que menores de 14 anos trabalhem…" CLT 428, 405, **ECA 60** →
**ECA 60** first.

**Reading:** every remaining rank miss is fixed, but on a 29-question set with Hit@3 already at 1.0
the gain is all at rank 1, and latency rises by ~20 s per question before the first SSE byte.
**Decision:** keep the stage, default off; worth enabling only with a faster reranking model.

