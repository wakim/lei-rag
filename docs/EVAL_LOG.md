# Lei RAG — Evaluation Log

Retrieval evaluation results for the indexed federal-law corpus. Metrics use the first retrieved
chunk whose `(law slug, article)` pair matches an expected pair; chunk `part` is ignored.

---

## 2026-11-28 — P4.2 baseline

**Change evaluated:** added the initial 28-question evaluation set and `backend/cmd/eval`. Retrieval
v1, ingestion, chunking, embed text, stored embeddings, `TOP_K`, and `MIN_SCORE` were unchanged; no
retrieval tuning was performed.

**Run:** `go run ./cmd/eval` from `backend/`, using the portable Go 1.27.4 toolchain, the real
embedding provider, and PostgreSQL 19 + pgvector 0.8.7 in the `rag-postgres-1` Podman container.
The command exited 0.

**Dataset:** 24 answerable questions (three for each of the eight indexed laws) and four questions
with no answer in the corpus. No follow-up/history cases are included yet; those belong to P5.5.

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
