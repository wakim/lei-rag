package rag

import (
	"context"
	"fmt"
	"math"
	"strings"

	"leirag/internal/llm"
	"leirag/internal/store"

	pgvector "github.com/pgvector/pgvector-go"
)

// Options selects the optional retrieval stages. Instruction and FTS are
// implemented; ArticleLookup remains off until its later task lands.
type Options struct {
	Instruction   bool
	FTS           bool
	ArticleLookup bool
}

// Result is one retrieved chunk with the fields needed to cite it and link
// back to the official law text. Match is internal debug metadata. Score is
// always the vector cosine score; an FTS-only result has no vector score and
// uses zero, distinguished by MatchFTS.
type Result struct {
	ID           int64
	LawSlug      string
	LawShortName string
	Article      string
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
// rank scores to MinScore.
type Retriever struct {
	embedder           llm.Embedder
	queries            *store.Queries
	topK               int
	minScore           float64
	queryInstruction   string
	retrieveCandidates int
	rrfK               int
}

// NewRetriever wires an Embedder and a store.Queries into a Retriever. All
// numeric retrieval settings come from config and are validated here so bad
// wiring fails at startup rather than during a search.
func NewRetriever(
	embedder llm.Embedder,
	queries *store.Queries,
	topK int,
	minScore float64,
	queryInstruction string,
	retrieveCandidates int,
	rrfK int,
) (*Retriever, error) {
	if embedder == nil {
		return nil, fmt.Errorf("embedder is nil")
	}
	if queries == nil {
		return nil, fmt.Errorf("queries is nil")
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
	return &Retriever{
		embedder:           embedder,
		queries:            queries,
		topK:               topK,
		minScore:           minScore,
		queryInstruction:   queryInstruction,
		retrieveCandidates: retrieveCandidates,
		rrfK:               rrfK,
	}, nil
}

// Retrieve embeds question and retrieves chunks. With FTS enabled, vector and
// full-text searches run in parallel with RetrieveCandidates rows each, then
// MergeRRF caps the result at TopK. MinScore applies only to vector candidates.
// If no vector candidate passes and there are no direct article hits (article
// lookup is still off), the empty result triggers the planned not-found guard.
// An empty question is an error; ArticleLookup is rejected rather than ignored.
func (r *Retriever) Retrieve(ctx context.Context, question string, opts Options) ([]Result, error) {
	if opts.ArticleLookup {
		return nil, fmt.Errorf("article lookup ainda não implementado")
	}

	question = strings.TrimSpace(question)
	if question == "" {
		return nil, fmt.Errorf("pergunta vazia")
	}

	embeddingInput := question
	if opts.Instruction && strings.TrimSpace(r.queryInstruction) != "" {
		embeddingInput = fmt.Sprintf("Instruct: %s\nQuery: %s", r.queryInstruction, question)
	}

	if !opts.FTS {
		results, err := r.searchVector(ctx, embeddingInput)
		if err != nil {
			return nil, fmt.Errorf("recuperação vetorial: %w", err)
		}
		if len(results) == 0 {
			return []Result{}, nil
		}
		return MergeRRF(results, nil, r.rrfK, r.topK), nil
	}

	type searchOutcome struct {
		results []Result
		err     error
	}
	vectorDone := make(chan searchOutcome, 1)
	ftsDone := make(chan searchOutcome, 1)
	go func() {
		results, err := r.searchVector(ctx, embeddingInput)
		vectorDone <- searchOutcome{results: results, err: err}
	}()
	go func() {
		results, err := r.searchFTS(ctx, question)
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
	if len(vectorOutcome.results) == 0 {
		return []Result{}, nil
	}
	return MergeRRF(vectorOutcome.results, ftsOutcome.results, r.rrfK, r.topK), nil
}

func (r *Retriever) searchVector(ctx context.Context, embeddingInput string) ([]Result, error) {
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
			LawSlug:      row.LawSlug,
			LawShortName: row.LawShortName,
			Article:      row.Article,
			Part:         row.Part,
			Path:         row.Path,
			Score:        row.Score,
			Content:      row.Content,
			URL:          row.LawUrl,
		})
	}
	return results, nil
}

func (r *Retriever) searchFTS(ctx context.Context, question string) ([]Result, error) {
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
			LawSlug:      row.LawSlug,
			LawShortName: row.LawShortName,
			Article:      row.Article,
			Part:         row.Part,
			Path:         row.Path,
			Content:      row.Content,
			URL:          row.LawUrl,
		})
	}
	return results, nil
}

// Search preserves the interface used by the existing API and search command,
// enabling query instruction and hybrid retrieval by default. Call Retrieve
// with explicit Options when comparing retrieval stages.
func (r *Retriever) Search(ctx context.Context, question string) ([]Result, error) {
	return r.Retrieve(ctx, question, Options{Instruction: true, FTS: true})
}
