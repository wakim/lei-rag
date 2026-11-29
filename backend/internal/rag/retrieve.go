package rag

import (
	"context"
	"fmt"
	"strings"

	"leirag/internal/llm"
	"leirag/internal/store"

	pgvector "github.com/pgvector/pgvector-go"
)

// Options selects the optional retrieval stages. Instruction is implemented;
// FTS and ArticleLookup remain off until later phases land.
type Options struct {
	Instruction   bool
	FTS           bool
	ArticleLookup bool
}

// Result is one chunk returned by vector retrieval, with the fields needed to
// cite it and to link back to the official law text.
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
}

// Retriever embeds a question and looks up the nearest chunks with the sqlc
// SearchChunks query. Scores below MinScore are filtered out, so callers never
// have to apply the not-found guardrail themselves.
type Retriever struct {
	embedder         llm.Embedder
	queries          *store.Queries
	topK             int
	minScore         float64
	queryInstruction string
}

// NewRetriever wires an Embedder and a store.Queries into a Retriever. topK,
// minScore and queryInstruction come from config. Numeric retrieval settings
// are validated here so bad wiring fails at startup rather than during a search.
func NewRetriever(embedder llm.Embedder, queries *store.Queries, topK int, minScore float64, queryInstruction string) (*Retriever, error) {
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
	return &Retriever{
		embedder:         embedder,
		queries:          queries,
		topK:             topK,
		minScore:         minScore,
		queryInstruction: queryInstruction,
	}, nil
}

// Retrieve embeds question, retrieves the top-k chunks by cosine similarity and
// keeps only those whose score is at least MinScore. An empty question is an
// error; an empty result slice means "not found in the indexed laws". FTS and
// article lookup are rejected rather than silently ignored until implemented.
func (r *Retriever) Retrieve(ctx context.Context, question string, opts Options) ([]Result, error) {
	if opts.FTS || opts.ArticleLookup {
		return nil, fmt.Errorf("etapas opcionais de retrieval ainda não implementadas: fts=%t article_lookup=%t",
			opts.FTS, opts.ArticleLookup)
	}

	question = strings.TrimSpace(question)
	if question == "" {
		return nil, fmt.Errorf("pergunta vazia")
	}

	embeddingInput := question
	if opts.Instruction && strings.TrimSpace(r.queryInstruction) != "" {
		embeddingInput = fmt.Sprintf("Instruct: %s\nQuery: %s", r.queryInstruction, question)
	}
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
		Limit:   int32(r.topK),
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

// Search preserves the interface used by the existing API and search command,
// enabling the configured query instruction by default. Call Retrieve with
// explicit Options when comparing retrieval stages.
func (r *Retriever) Search(ctx context.Context, question string) ([]Result, error) {
	return r.Retrieve(ctx, question, Options{Instruction: true})
}
