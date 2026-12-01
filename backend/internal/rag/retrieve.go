package rag

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"

	"leirag/internal/llm"
	"leirag/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
	pgvector "github.com/pgvector/pgvector-go"
)

// Options selects the optional retrieval stages. ArticleLookup resolves
// explicit references such as "art. 49 do CDC" directly from the database.
// LawIDs restricts vector, full-text and direct article retrieval to those
// indexed laws; empty means all laws.
type Options struct {
	Instruction   bool
	FTS           bool
	ArticleLookup bool
	LawIDs        []int32
	// Neighbors optionally appends adjacent articles after the ranked list
	// (task 9.6); the zero value disables it.
	Neighbors NeighborConfig
	// Rerank reorders the fused candidates with the configured Reranker
	// (task 9.7); it has no effect when no reranker is set.
	Rerank bool
}

// Result is one retrieved chunk with the fields needed to cite it and link
// back to the official law text. Match is internal debug metadata. Score is
// always the vector cosine score; an FTS-only result has no vector score and
// uses zero, distinguished by MatchFTS.
type Result struct {
	ID           int64
	LawID        int32 `json:"-"`
	LawSlug      string
	LawShortName string
	Article      string
	Ordinal      int32 `json:"-"`
	Part         int32
	Path         string
	Score        float64
	Content      string
	URL          string
	Match        string `json:"-"`
}

// Retriever embeds a question and retrieves candidate chunks with the sqlc
// SearchChunks and SearchChunksFTS queries. MinScore filters vector candidates
// only; reciprocal rank fusion orders the hybrid result without comparing its
// rank scores to MinScore. Laws is the article-lookup catalog built at startup
// from the database rows plus the project catalog's aliases. Pool starts the
// transaction that raises hnsw.ef_search for filtered vector searches.
type Retriever struct {
	embedder           llm.Embedder
	queries            *store.Queries
	pool               *pgxpool.Pool
	laws               []LawRef
	lawIDsBySlug       map[string]int32
	topK               int
	minScore           float64
	queryInstruction   string
	retrieveCandidates int
	rrfK               int
	neighbors          NeighborConfig
	reranker           Reranker
	rerankCandidates   int
}

// NewRetriever wires an Embedder, a store.Queries and the connection pool into
// a Retriever. All numeric retrieval settings come from config and are
// validated here so bad wiring fails at startup rather than during a search.
func NewRetriever(
	embedder llm.Embedder,
	queries *store.Queries,
	pool *pgxpool.Pool,
	topK int,
	minScore float64,
	queryInstruction string,
	retrieveCandidates int,
	rrfK int,
	laws []LawRef,
) (*Retriever, error) {
	if embedder == nil {
		return nil, fmt.Errorf("embedder is nil")
	}
	if queries == nil {
		return nil, fmt.Errorf("queries is nil")
	}
	if pool == nil {
		return nil, fmt.Errorf("pool is nil")
	}
	if topK <= 0 {
		return nil, fmt.Errorf("topK must be greater than 0, got %d", topK)
	}
	if minScore < 0 || minScore > 1 {
		return nil, fmt.Errorf("minScore must be between 0 and 1, got %v", minScore)
	}
	if retrieveCandidates <= 0 || retrieveCandidates > math.MaxInt32 {
		return nil, fmt.Errorf("retrieveCandidates must be between 1 and %d, got %d", math.MaxInt32, retrieveCandidates)
	}
	if rrfK <= 0 {
		return nil, fmt.Errorf("rrfK must be greater than 0, got %d", rrfK)
	}
	lawIDsBySlug := make(map[string]int32, len(laws))
	for _, law := range laws {
		slug := strings.ToLower(strings.TrimSpace(law.Slug))
		if slug == "" {
			continue
		}
		lawIDsBySlug[slug] = law.ID
	}
	return &Retriever{
		embedder:           embedder,
		queries:            queries,
		pool:               pool,
		laws:               laws,
		lawIDsBySlug:       lawIDsBySlug,
		topK:               topK,
		minScore:           minScore,
		queryInstruction:   queryInstruction,
		retrieveCandidates: retrieveCandidates,
		rrfK:               rrfK,
	}, nil
}

// SetNeighbors sets the neighbor expansion that Search applies (from config).
// Retrieve callers pass their own Options.Neighbors.
func (r *Retriever) SetNeighbors(cfg NeighborConfig) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	r.neighbors = cfg
	return nil
}

// SetReranker enables reranking for Search: the top `candidates` fused results
// (at least TopK) are reordered by reranker before the TopK cut. A nil
// reranker or non-positive candidates disables it.
func (r *Retriever) SetReranker(reranker Reranker, candidates int) {
	if reranker == nil || candidates <= 0 {
		r.reranker, r.rerankCandidates = nil, 0
		return
	}
	r.reranker, r.rerankCandidates = reranker, candidates
}

// fuse merges vector and full-text candidates with RRF and, when requested,
// reranks a larger RRF pool before cutting to TopK. A rerank failure is
// logged and the plain RRF list is used, so retrieval never fails because of
// the extra call. The best-vector guarantee of MergeRRF applies to the pool;
// the reranker may then move that candidate below TopK.
func (r *Retriever) fuse(ctx context.Context, question string, vector, fts []Result, rerank bool) []Result {
	if !rerank || r.reranker == nil {
		return MergeRRF(vector, fts, r.rrfK, r.topK)
	}
	pool := MergeRRF(vector, fts, r.rrfK, max(r.topK, r.rerankCandidates))
	reranked, err := r.reranker.Rerank(ctx, question, pool)
	if err != nil {
		slog.Warn("rerank failed; keeping RRF order", "error", err)
		return MergeRRF(vector, fts, r.rrfK, r.topK)
	}
	if len(reranked) > r.topK {
		reranked = reranked[:r.topK]
	}
	return reranked
}

// UnknownLawError reports a request law slug that is not in the indexed
// catalog. HTTP handlers map it to a 400 response.
type UnknownLawError struct {
	Slug string
}

func (e *UnknownLawError) Error() string {
	if e.Slug == "" {
		return "slug de lei vazio"
	}
	return fmt.Sprintf("lei não indexada: %s", e.Slug)
}

// ResolveLaws maps request law slugs to indexed law ids. Empty input means no
// filter. A slug missing from the startup catalog returns UnknownLawError;
// duplicate slugs resolve to one id.
func (r *Retriever) ResolveLaws(slugs []string) ([]int32, error) {
	if len(slugs) == 0 {
		return nil, nil
	}
	ids := make([]int32, 0, len(slugs))
	seen := make(map[int32]struct{}, len(slugs))
	for _, raw := range slugs {
		slug := strings.ToLower(strings.TrimSpace(raw))
		id, ok := r.lawIDsBySlug[slug]
		if !ok {
			return nil, &UnknownLawError{Slug: strings.TrimSpace(raw)}
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

// Retrieve embeds question and retrieves chunks. With ArticleLookup enabled,
// explicit article references are fetched first and bypass MinScore. LawIDs
// restricts all three retrieval paths to the selected laws. With FTS enabled,
// vector and full-text searches run in parallel with RetrieveCandidates rows
// each, then MergeRRF caps the result at TopK. MinScore applies only to vector
// candidates. The not-found guard triggers only when there is no direct article
// hit and no vector candidate passes. An empty question is an error.
func (r *Retriever) Retrieve(ctx context.Context, question string, opts Options) ([]Result, error) {
	question = strings.TrimSpace(question)
	if question == "" {
		return nil, fmt.Errorf("pergunta vazia")
	}

	var direct []Result
	if opts.ArticleLookup {
		refs := filterArticleRefs(FindArticleRefs(question, r.laws), opts.LawIDs)
		var err error
		direct, err = r.lookupArticles(ctx, refs)
		if err != nil {
			return nil, fmt.Errorf("consulta direta de artigos: %w", err)
		}
	}

	embeddingInput := question
	if opts.Instruction && strings.TrimSpace(r.queryInstruction) != "" {
		embeddingInput = fmt.Sprintf("Instruct: %s\nQuery: %s", r.queryInstruction, question)
	}

	if !opts.FTS {
		results, err := r.searchVector(ctx, embeddingInput, opts.LawIDs)
		if err != nil {
			return nil, fmt.Errorf("recuperação vetorial: %w", err)
		}
		if len(results) == 0 && len(direct) == 0 {
			return []Result{}, nil
		}
		fused := r.fuse(ctx, question, results, nil, opts.Rerank)
		return r.expandNeighbors(ctx, mergeDirectHits(direct, fused, r.topK), opts.Neighbors)
	}

	type searchOutcome struct {
		results []Result
		err     error
	}
	vectorDone := make(chan searchOutcome, 1)
	ftsDone := make(chan searchOutcome, 1)
	go func() {
		results, err := r.searchVector(ctx, embeddingInput, opts.LawIDs)
		vectorDone <- searchOutcome{results: results, err: err}
	}()
	go func() {
		results, err := r.searchFTS(ctx, question, opts.LawIDs)
		ftsDone <- searchOutcome{results: results, err: err}
	}()

	vectorOutcome := <-vectorDone
	ftsOutcome := <-ftsDone
	if vectorOutcome.err != nil {
		return nil, fmt.Errorf("recuperação vetorial: %w", vectorOutcome.err)
	}
	if ftsOutcome.err != nil {
		return nil, fmt.Errorf("recuperação full-text: %w", ftsOutcome.err)
	}
	if len(vectorOutcome.results) == 0 && len(direct) == 0 {
		return []Result{}, nil
	}
	fused := r.fuse(ctx, question, vectorOutcome.results, ftsOutcome.results, opts.Rerank)
	return r.expandNeighbors(ctx, mergeDirectHits(direct, fused, r.topK), opts.Neighbors)
}

// lookupArticles fetches every part of each directly referenced article. A
// range reference resolves its endpoints to ordinals and fetches every article
// between them, capped at TopK articles. A direct hit has no vector score, so
// it keeps zero and MatchArticle marks the absence of a cosine score,
// following the FTS-only precedent.
func (r *Retriever) lookupArticles(ctx context.Context, refs []ArticleRef) ([]Result, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	results := make([]Result, 0, len(refs))
	seen := make(map[int64]struct{}, len(refs))
	for _, ref := range refs {
		rows, err := r.articleRows(ctx, ref)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if _, duplicate := seen[row.ID]; duplicate {
				continue
			}
			seen[row.ID] = struct{}{}
			results = append(results, Result{
				ID:           row.ID,
				LawID:        ref.LawID,
				LawSlug:      ref.LawSlug,
				LawShortName: ref.LawShortName,
				Article:      row.Article,
				Ordinal:      row.Ordinal,
				Part:         row.Part,
				Path:         row.Path,
				Score:        0,
				Content:      row.Content,
				URL:          ref.LawURL,
				Match:        MatchArticle,
			})
		}
	}
	return results, nil
}

// articleRows returns the chunks of one reference in reading order. For a
// range whose endpoint is missing from the law, only the endpoint that exists
// is returned; a reversed range is read forwards.
func (r *Retriever) articleRows(ctx context.Context, ref ArticleRef) ([]store.GetChunksByArticleRow, error) {
	first, err := r.queries.GetChunksByArticle(ctx, store.GetChunksByArticleParams{LawID: ref.LawID, Article: ref.Article})
	if err != nil {
		return nil, fmt.Errorf("buscar %s/%s: %w", ref.LawSlug, ref.Article, err)
	}
	if ref.RangeEnd == "" {
		return first, nil
	}
	last, err := r.queries.GetChunksByArticle(ctx, store.GetChunksByArticleParams{LawID: ref.LawID, Article: ref.RangeEnd})
	if err != nil {
		return nil, fmt.Errorf("buscar %s/%s: %w", ref.LawSlug, ref.RangeEnd, err)
	}
	if len(first) == 0 || len(last) == 0 {
		return append(first, last...), nil
	}
	from, to := first[0].Ordinal, last[0].Ordinal
	if from > to {
		from, to = to, from
	}
	if maxTo := from + int32(r.topK) - 1; to > maxTo {
		to = maxTo
	}
	rangeRows, err := r.queries.GetChunksByOrdinalRange(ctx, store.GetChunksByOrdinalRangeParams{
		LawID:       ref.LawID,
		FromOrdinal: from,
		ToOrdinal:   to,
	})
	if err != nil {
		return nil, fmt.Errorf("buscar %s/%s a %s: %w", ref.LawSlug, ref.Article, ref.RangeEnd, err)
	}
	rows := make([]store.GetChunksByArticleRow, len(rangeRows))
	for i, row := range rangeRows {
		rows[i] = store.GetChunksByArticleRow(row)
	}
	return rows, nil
}

// mergeDirectHits puts direct article hits ahead of the fused list, keeps one
// entry per chunk, and caps the total at topK. When a direct hit also appears in
// the fused list, the fused entry wins so its vector score and match survive.
func mergeDirectHits(direct, fused []Result, topK int) []Result {
	if len(direct) == 0 {
		return fused
	}
	fusedByID := make(map[int64]Result, len(fused))
	for _, result := range fused {
		fusedByID[result.ID] = result
	}
	merged := make([]Result, 0, topK)
	seen := make(map[int64]struct{}, len(direct)+len(fused))
	for _, result := range direct {
		if _, duplicate := seen[result.ID]; duplicate {
			continue
		}
		seen[result.ID] = struct{}{}
		if enriched, ok := fusedByID[result.ID]; ok {
			result = enriched
		}
		merged = append(merged, result)
		if len(merged) == topK {
			return merged
		}
	}
	for _, result := range fused {
		if _, duplicate := seen[result.ID]; duplicate {
			continue
		}
		seen[result.ID] = struct{}{}
		merged = append(merged, result)
		if len(merged) == topK {
			break
		}
	}
	return merged
}

// filterArticleRefs drops references whose law is outside the optional filter.
func filterArticleRefs(refs []ArticleRef, lawIDs []int32) []ArticleRef {
	if len(lawIDs) == 0 || len(refs) == 0 {
		return refs
	}
	allowed := make(map[int32]struct{}, len(lawIDs))
	for _, id := range lawIDs {
		allowed[id] = struct{}{}
	}
	filtered := make([]ArticleRef, 0, len(refs))
	for _, ref := range refs {
		if _, ok := allowed[ref.LawID]; ok {
			filtered = append(filtered, ref)
		}
	}
	return filtered
}

func (r *Retriever) searchVector(ctx context.Context, embeddingInput string, lawIDs []int32) ([]Result, error) {
	vectors, _, err := r.embedder.Embed(ctx, []string{embeddingInput})
	if err != nil {
		return nil, fmt.Errorf("embedir pergunta: %w", err)
	}
	if len(vectors) != 1 {
		return nil, fmt.Errorf("provedor retornou %d vetores para 1 pergunta", len(vectors))
	}
	if len(vectors[0]) == 0 {
		return nil, fmt.Errorf("vetor da pergunta está vazio")
	}

	if len(lawIDs) > 0 {
		return r.searchFilteredVector(ctx, vectors[0], lawIDs)
	}
	rows, err := r.queries.SearchChunks(ctx, store.SearchChunksParams{
		Column1: pgvector.NewVector(vectors[0]),
		Limit:   int32(r.retrieveCandidates),
	})
	if err != nil {
		return nil, fmt.Errorf("buscar chunks: %w", err)
	}

	results := make([]Result, 0, len(rows))
	for _, row := range rows {
		if row.Score < r.minScore {
			continue
		}
		results = append(results, Result{
			ID:           row.ID,
			LawID:        row.LawID,
			LawSlug:      row.LawSlug,
			LawShortName: row.LawShortName,
			Article:      row.Article,
			Ordinal:      row.Ordinal,
			Part:         row.Part,
			Path:         row.Path,
			Score:        row.Score,
			Content:      row.Content,
			URL:          row.LawUrl,
		})
	}
	return results, nil
}

// searchFilteredVector raises hnsw.ef_search inside the query's transaction so
// the law filter cannot starve the HNSW candidate set and return fewer than
// RetrieveCandidates rows when matching chunks exist.
func (r *Retriever) searchFilteredVector(ctx context.Context, vector []float32, lawIDs []int32) ([]Result, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	efSearch := r.hnswEFSearch()
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL hnsw.ef_search = %d", efSearch)); err != nil {
		return nil, fmt.Errorf("configurar hnsw.ef_search: %w", err)
	}
	rows, err := r.queries.WithTx(tx).SearchChunksByLaws(ctx, store.SearchChunksByLawsParams{
		Column1: pgvector.NewVector(vector),
		Column2: lawIDs,
		Limit:   int32(r.retrieveCandidates),
	})
	if err != nil {
		return nil, fmt.Errorf("buscar chunks: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("confirmar transação: %w", err)
	}

	results := make([]Result, 0, len(rows))
	for _, row := range rows {
		if row.Score < r.minScore {
			continue
		}
		results = append(results, Result{
			ID:           row.ID,
			LawID:        row.LawID,
			LawSlug:      row.LawSlug,
			LawShortName: row.LawShortName,
			Article:      row.Article,
			Ordinal:      row.Ordinal,
			Part:         row.Part,
			Path:         row.Path,
			Score:        row.Score,
			Content:      row.Content,
			URL:          row.LawUrl,
		})
	}
	return results, nil
}

// hnswEFSearch is the HNSW candidate budget for filtered vector queries. The
// pgvector default is 40; keep at least four candidates per requested row.
func (r *Retriever) hnswEFSearch() int {
	const pgvectorDefaultEFSearch = 40
	efSearch := r.retrieveCandidates * 4
	if efSearch < pgvectorDefaultEFSearch {
		return pgvectorDefaultEFSearch
	}
	return efSearch
}

func (r *Retriever) searchFTS(ctx context.Context, question string, lawIDs []int32) ([]Result, error) {
	if len(lawIDs) > 0 {
		rows, err := r.queries.SearchChunksFTSByLaws(ctx, store.SearchChunksFTSByLawsParams{
			Column1: question,
			Column2: lawIDs,
			Limit:   int32(r.retrieveCandidates),
		})
		if err != nil {
			return nil, fmt.Errorf("buscar chunks: %w", err)
		}
		results := make([]Result, 0, len(rows))
		for _, row := range rows {
			results = append(results, Result{
				ID:           row.ID,
				LawID:        row.LawID,
				LawSlug:      row.LawSlug,
				LawShortName: row.LawShortName,
				Article:      row.Article,
				Ordinal:      row.Ordinal,
				Part:         row.Part,
				Path:         row.Path,
				Content:      row.Content,
				URL:          row.LawUrl,
			})
		}
		return results, nil
	}

	rows, err := r.queries.SearchChunksFTS(ctx, store.SearchChunksFTSParams{
		Column1: question,
		Limit:   int32(r.retrieveCandidates),
	})
	if err != nil {
		return nil, fmt.Errorf("buscar chunks: %w", err)
	}

	results := make([]Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, Result{
			ID:           row.ID,
			LawID:        row.LawID,
			LawSlug:      row.LawSlug,
			LawShortName: row.LawShortName,
			Article:      row.Article,
			Ordinal:      row.Ordinal,
			Part:         row.Part,
			Path:         row.Path,
			Content:      row.Content,
			URL:          row.LawUrl,
		})
	}
	return results, nil
}

// Search preserves the interface used by the API and search command, enabling
// query instruction, hybrid retrieval and article lookup by default. lawIDs is
// the optional law filter resolved by ResolveLaws; empty means all laws. Call
// Retrieve with explicit Options when comparing retrieval stages.
func (r *Retriever) Search(ctx context.Context, question string, lawIDs []int32) ([]Result, error) {
	return r.Retrieve(ctx, question, Options{
		Instruction:   true,
		FTS:           true,
		ArticleLookup: true,
		LawIDs:        lawIDs,
		Neighbors:     r.neighbors,
		Rerank:        r.reranker != nil,
	})
}
