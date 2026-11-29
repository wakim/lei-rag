// Command ingest fetches laws, chunks their articles, embeds only new or
// changed chunks, and persists everything in PostgreSQL. --dry-run parses and
// prints without embedding or touching the database.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	pgvector "github.com/pgvector/pgvector-go"

	"leirag/internal/config"
	"leirag/internal/llm"
	"leirag/internal/planalto"
	"leirag/internal/rag"
	"leirag/internal/store"
)

const (
	catalogPath  = "data/laws.yaml"
	cacheDir     = "data/raw"
	previewRunes = 120
)

// lawReport is the per-law summary printed after ingestion.
type lawReport struct {
	Slug      string
	ShortName string
	Articles  int
	Dropped   int
	Chunks    int
	Embedded  int
	Unchanged int
	Deleted   int64
	Tokens    int64
	DryRun    bool
}

// deps groups the process-wide dependencies passed to each law. It is built
// once per run and never mutated concurrently.
type deps struct {
	cfg      config.Config
	fetcher  planalto.Fetcher
	pool     *pgxpool.Pool
	queries  *store.Queries
	embedder llm.UsageEmbedder
	dryRun   bool
	refetch  bool
}

type chunkKey struct {
	article string
	part    int32
}

type existingChunk struct {
	id   int64
	hash string
}

// plannedChunk couples a current chunk with the id of an existing row to keep
// (non-zero) or with zero to indicate it still needs a new embedding.
type plannedChunk struct {
	chunk rag.Chunk
	id    int64
}

func main() {
	slug := flag.String("law", "", "slug da lei em data/laws.yaml (omitido processa todas)")
	dryRun := flag.Bool("dry-run", false, "imprime os artigos sem fazer embeddings nem gravações")
	refetch := flag.Bool("refetch", false, "baixa a página mesmo com cache")
	flag.Parse()

	if err := run(context.Background(), *slug, *dryRun, *refetch); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, slug string, dryRun, refetch bool) error {
	laws, err := planalto.LoadLaws(catalogPath)
	if err != nil {
		return err
	}
	selected, err := selectLaws(laws, slug)
	if err != nil {
		return err
	}

	d := deps{
		fetcher: planalto.Fetcher{
			CacheDir:  cacheDir,
			UserAgent: planalto.DefaultUserAgent,
			Delay:     planalto.DefaultDelay,
		},
		dryRun:  dryRun,
		refetch: refetch,
	}
	// Dry-run is parser/cache-only: no config, database or provider is needed.
	if !dryRun {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if err := cfg.RequireDB(); err != nil {
			return err
		}
		if err := cfg.RequireLLM(); err != nil {
			return err
		}
		pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			return fmt.Errorf("conectar ao banco: %w", err)
		}
		defer pool.Close()
		if err := pool.Ping(ctx); err != nil {
			return fmt.Errorf("verificar conexão com o banco: %w", err)
		}
		embedder, err := llm.NewOpenCodeEmbedder(cfg)
		if err != nil {
			return err
		}
		d.cfg = cfg
		d.pool = pool
		d.queries = store.New(pool)
		d.embedder = embedder
	}

	var failed []string
	for _, law := range selected {
		report, err := ingestLaw(ctx, &d, law)
		if err != nil {
			slog.Error("ingest failed for law", "slug", law.Slug, "error", err)
			failed = append(failed, law.Slug)
			continue
		}
		printReport(report)
	}
	if len(failed) > 0 {
		return fmt.Errorf("falha ao processar %d de %d leis: %s",
			len(failed), len(selected), strings.Join(failed, ", "))
	}
	return nil
}

// selectLaws returns the whole catalog when slug is empty, otherwise the one
// requested law.
func selectLaws(laws []planalto.Law, slug string) ([]planalto.Law, error) {
	if strings.TrimSpace(slug) == "" {
		return laws, nil
	}
	for _, law := range laws {
		if law.Slug == slug {
			return []planalto.Law{law}, nil
		}
	}
	return nil, fmt.Errorf("lei %q não encontrada em %s (slugs: %s)", slug, catalogPath, slugs(laws))
}

// validateUniqueKeys rejects duplicate (article, part) keys before any
// provider call or database write. A parser regression that repeats an
// article label must fail loudly instead of silently overwriting rows.
func validateUniqueKeys(chunks []rag.Chunk, slug string) error {
	seen := make(map[chunkKey]struct{}, len(chunks))
	for _, chunk := range chunks {
		key := chunkKey{article: chunk.Article, part: chunk.Part}
		if _, exists := seen[key]; exists {
			return fmt.Errorf("chaves de chunk duplicadas em %s: %s (parte %d)", slug, chunk.Article, chunk.Part)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func ingestLaw(ctx context.Context, d *deps, law planalto.Law) (lawReport, error) {
	report := lawReport{
		Slug:      law.Slug,
		ShortName: law.ShortName,
		DryRun:    d.dryRun,
	}

	raw, err := d.fetcher.Get(ctx, law.Slug, law.URL, d.refetch)
	if err != nil {
		return report, fmt.Errorf("buscar %s: %w", law.Slug, err)
	}
	decoded, err := planalto.Decode(raw)
	if err != nil {
		return report, err
	}
	blocks, err := planalto.BlocksWithAnchors(decoded)
	if err != nil {
		return report, err
	}
	articles, stats, err := planalto.ParseWithAnchorsStats(blocks, law)
	if err != nil {
		return report, err
	}
	chunks := rag.ChunkArticles(articles, law, d.cfg.EmbedModel, d.cfg.EmbedDims)
	report.Articles = len(articles)
	report.Dropped = stats.Dropped
	report.Chunks = len(chunks)
	// The schema keys chunks by (law_id, article, part). Refuse to embed or
	// write anything if the current parse would collide with itself.
	if err := validateUniqueKeys(chunks, law.Slug); err != nil {
		return report, err
	}

	if d.dryRun {
		printDryRun(law, articles, chunks)
		return report, nil
	}

	existing, err := existingChunks(ctx, d.queries, law.Slug)
	if err != nil {
		return report, err
	}
	planned, inputs, inputIndex := planChunks(chunks, existing)

	// Network calls happen before the transaction so no DB connection is held
	// open while the provider is being called.
	result, err := d.embedder.EmbedWithUsage(ctx, inputs)
	if err != nil {
		return report, fmt.Errorf("embedir %s: %w", law.Slug, err)
	}
	report.Tokens = result.PromptTokens
	if len(result.Vectors) != len(inputs) {
		return report, fmt.Errorf("provedor retornou %d vetores para %d textos", len(result.Vectors), len(inputs))
	}

	if err := persistLaw(ctx, d, law, planned, inputIndex, result.Vectors, &report); err != nil {
		return report, err
	}
	return report, nil
}

// existingChunks reads the current hashes (and row ids) of a law. A law that
// has never been indexed simply has no existing chunks.
func existingChunks(ctx context.Context, q *store.Queries, slug string) (map[chunkKey]existingChunk, error) {
	lawID, err := q.GetLawIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[chunkKey]existingChunk{}, nil
		}
		return nil, fmt.Errorf("buscar lei %s: %w", slug, err)
	}
	rows, err := q.GetChunkHashes(ctx, lawID)
	if err != nil {
		return nil, fmt.Errorf("buscar hashes de %s: %w", slug, err)
	}
	existing := make(map[chunkKey]existingChunk, len(rows))
	for _, row := range rows {
		existing[chunkKey{article: row.Article, part: row.Part}] = existingChunk{
			id:   row.ID,
			hash: row.ContentHash,
		}
	}
	return existing, nil
}

// planChunks classifies chunks by (article, part) plus hash. A chunk is
// skipped only when the same key already exists with the same hash; a hash
// that moved to a different key still needs a new embedding. inputIndex maps
// a planned chunk position to its position in the embedding input slice.
func planChunks(chunks []rag.Chunk, existing map[chunkKey]existingChunk) ([]plannedChunk, []string, map[int]int) {
	planned := make([]plannedChunk, len(chunks))
	inputs := make([]string, 0, len(chunks))
	inputIndex := make(map[int]int, len(chunks))
	for i, chunk := range chunks {
		prev, ok := existing[chunkKey{article: chunk.Article, part: chunk.Part}]
		if ok && prev.hash == chunk.ContentHash {
			planned[i] = plannedChunk{chunk: chunk, id: prev.id}
			continue
		}
		planned[i] = plannedChunk{chunk: chunk}
		inputIndex[i] = len(inputs)
		inputs = append(inputs, chunk.EmbedText)
	}
	return planned, inputs, inputIndex
}

// persistLaw writes the law and all of its chunks in one transaction. Any
// failure rolls back both the law row and every chunk write for that law.
func persistLaw(ctx context.Context, d *deps, law planalto.Law, planned []plannedChunk,
	inputIndex map[int]int, vectors [][]float32, report *lawReport) error {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("iniciar transação de %s: %w", law.Slug, err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after a successful commit
	q := store.New(tx)

	lawID, err := q.UpsertLaw(ctx, store.UpsertLawParams{
		Slug:      law.Slug,
		Title:     law.Title,
		ShortName: law.ShortName,
		Url:       law.URL,
	})
	if err != nil {
		return fmt.Errorf("salvar lei %s: %w", law.Slug, err)
	}

	keepIDs := make([]int64, 0, len(planned))
	for i, p := range planned {
		chunk := p.chunk
		if p.id != 0 {
			// Unchanged hash: keep the stored vector, refresh metadata only.
			if err := q.UpdateChunkMetadata(ctx, store.UpdateChunkMetadataParams{
				ID:          p.id,
				Ordinal:     chunk.Ordinal,
				Path:        chunk.Path,
				Content:     chunk.Content,
				Notes:       nullable(chunk.Notes),
				EmbedText:   chunk.EmbedText,
				ContentHash: chunk.ContentHash,
			}); err != nil {
				return fmt.Errorf("atualizar metadados de %s: %w", chunk.Article, err)
			}
			keepIDs = append(keepIDs, p.id)
			report.Unchanged++
			continue
		}
		pos, ok := inputIndex[i]
		if !ok || pos < 0 || pos >= len(vectors) {
			return fmt.Errorf("vetor ausente para %s (parte %d)", chunk.Article, chunk.Part)
		}
		id, err := q.UpsertChunk(ctx, store.UpsertChunkParams{
			LawID:       lawID,
			Article:     chunk.Article,
			Ordinal:     chunk.Ordinal,
			Part:        chunk.Part,
			Path:        chunk.Path,
			Content:     chunk.Content,
			Notes:       nullable(chunk.Notes),
			SourceUrl:   chunk.SourceURL,
			EmbedText:   chunk.EmbedText,
			ContentHash: chunk.ContentHash,
			Column11:    pgvector.NewVector(vectors[pos]),
		})
		if err != nil {
			return fmt.Errorf("salvar chunk %s: %w", chunk.Article, err)
		}
		keepIDs = append(keepIDs, id)
		report.Embedded++
	}

	deleted, err := q.DeleteStaleChunks(ctx, store.DeleteStaleChunksParams{
		LawID:   lawID,
		Column2: keepIDs,
	})
	if err != nil {
		return fmt.Errorf("remover chunks obsoletos de %s: %w", law.Slug, err)
	}
	report.Deleted = deleted

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar transação de %s: %w", law.Slug, err)
	}
	slog.Info("law persisted", "slug", law.Slug, "embedded", report.Embedded,
		"unchanged", report.Unchanged, "deleted", deleted)
	return nil
}

func nullable(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func printReport(r lawReport) {
	tokens := fmt.Sprintf("%d (prompt_tokens do provedor)", r.Tokens)
	if r.DryRun {
		tokens = "0 (dry-run: nenhum embedding)"
	}
	fmt.Printf("\nRelatório — %s:\n", r.ShortName)
	fmt.Printf("  Artigos processados: %d\n", r.Articles)
	fmt.Printf("  Artigos descartados (vetados/revogados): %d\n", r.Dropped)
	fmt.Printf("  Chunks gerados: %d\n", r.Chunks)
	fmt.Printf("  Embeddings criados: %d\n", r.Embedded)
	fmt.Printf("  Chunks inalterados (sem re-embedding): %d\n", r.Unchanged)
	fmt.Printf("  Chunks obsoletos removidos: %d\n", r.Deleted)
	fmt.Printf("  Tokens usados: %s\n", tokens)
}

func printDryRun(law planalto.Law, articles []planalto.Article, chunks []rag.Chunk) {
	parts := make(map[int32]int, len(articles))
	for _, chunk := range chunks {
		parts[chunk.Ordinal]++
	}
	fmt.Printf("Lei: %s (%s)\n", law.ShortName, law.Title)
	fmt.Printf("Fonte: %s\n", law.URL)
	fmt.Printf("Artigos: %d\n\n", len(articles))
	for i, article := range articles {
		label := article.Article
		if n := parts[int32(i)]; n > 1 {
			label = fmt.Sprintf("%s (%d partes)", label, n)
		}
		fmt.Printf("[%d] %s\n", i+1, label)
		fmt.Printf("    Caminho: %s\n", article.Path)
		fmt.Printf("    Fonte: %s\n", article.SourceURL)
		fmt.Printf("    Conteúdo: %s\n", preview(article.Content))
	}
}

func slugs(laws []planalto.Law) string {
	values := make([]string, 0, len(laws))
	for _, law := range laws {
		values = append(values, law.Slug)
	}
	return strings.Join(values, ", ")
}

func preview(content string) string {
	content = strings.Join(strings.Fields(content), " ")
	runes := []rune(content)
	if len(runes) <= previewRunes {
		return content
	}
	return string(runes[:previewRunes]) + "…"
}
