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
