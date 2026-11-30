// Command ingest fetches laws, chunks their articles, embeds only new or
// changed chunks, and persists everything in PostgreSQL. --dry-run parses and
// prints without embedding or touching the database.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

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
	// defaultMaxDeleteRatio stops a sync that would delete more than a fifth of
	// a law's stored chunks (see checkDeleteRatio).
	defaultMaxDeleteRatio = 0.2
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

// deps groups the process-wide dependencies passed to each law. Sync
// dependencies are initialized lazily once, after the first duplicate-key guard.
type deps struct {
	cfg      config.Config
	fetcher  planalto.Fetcher
	pool     *pgxpool.Pool
	queries  *store.Queries
	embedder llm.Embedder
	dryRun   bool
	refetch  bool
	// maxDeleteRatio is the largest share of stored chunks one sync may delete.
	maxDeleteRatio float64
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
	dryRun := flag.Bool("dry-run", false, "imprime os chunks sem fazer embeddings nem gravações")
	refetch := flag.Bool("refetch", false, "baixa a página mesmo com cache")
	maxDeleteRatio := flag.Float64("max-delete-ratio", defaultMaxDeleteRatio,
		"fração máxima dos chunks gravados de uma lei que uma sincronização pode apagar (1 desativa a trava)")
	flag.Parse()
	if *maxDeleteRatio < 0 || *maxDeleteRatio > 1 {
		fmt.Fprintln(os.Stderr, "Erro: --max-delete-ratio deve estar entre 0 e 1")
		os.Exit(1)
	}

	if err := run(context.Background(), *slug, *dryRun, *refetch, *maxDeleteRatio); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, slug string, dryRun, refetch bool, maxDeleteRatio float64) error {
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
		dryRun:         dryRun,
		refetch:        refetch,
		maxDeleteRatio: maxDeleteRatio,
	}
	defer func() {
		if d.pool != nil {
			d.pool.Close()
		}
	}()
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
		d.cfg = cfg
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
// database or provider work for the law. A parser regression that repeats an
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

// openSyncDeps opens the database and constructs the provider client once,
// after the current law has passed the duplicate-key guard.
func openSyncDeps(ctx context.Context, d *deps) error {
	pool, err := store.OpenPool(ctx, d.cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("conectar ao banco: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("verificar conexão com o banco: %w", err)
	}
	embedder, err := llm.NewOpenCodeEmbedder(d.cfg)
	if err != nil {
		pool.Close()
		return err
	}
	d.pool = pool
	d.queries = store.New(pool)
	d.embedder = embedder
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
	if d.pool == nil {
		if err := openSyncDeps(ctx, d); err != nil {
			return report, err
		}
	}

	lawID, err := d.queries.UpsertLaw(ctx, store.UpsertLawParams{
		Slug:      law.Slug,
		Title:     law.Title,
		ShortName: law.ShortName,
		Url:       law.URL,
	})
	if err != nil {
		return report, fmt.Errorf("salvar lei %s: %w", law.Slug, err)
	}
	existing, err := existingChunks(ctx, d.queries, lawID)
	if err != nil {
		return report, err
	}
	if err := checkDeleteRatio(chunks, existing, d.maxDeleteRatio, law.Slug); err != nil {
		return report, err
	}
	planned, inputs, inputIndex := planChunks(chunks, existing)

	// Network calls happen before the transaction so no DB connection is held
	// open while the provider is being called.
	vectors, usage, err := d.embedder.Embed(ctx, inputs)
	if err != nil {
		return report, fmt.Errorf("embedir %s: %w", law.Slug, err)
	}
	report.Tokens = usage.PromptTokens
	if len(vectors) != len(inputs) {
		return report, fmt.Errorf("provedor retornou %d vetores para %d textos", len(vectors), len(inputs))
	}

	if err := persistLaw(ctx, d, lawID, planned, inputIndex, vectors, &report); err != nil {
		return report, err
	}
	return report, nil
}

// checkDeleteRatio refuses a sync that would delete more than maxRatio of the
// law's stored chunks. A sudden drop in parsed articles usually means Planalto
// changed its HTML and the parser missed articles; deleting their chunks would
// silently shrink the corpus. It runs before any embedding call.
func checkDeleteRatio(chunks []rag.Chunk, existing map[chunkKey]existingChunk, maxRatio float64, slug string) error {
	if len(existing) == 0 || maxRatio >= 1 {
		return nil
	}
	parsed := make(map[chunkKey]struct{}, len(chunks))
	for _, chunk := range chunks {
		parsed[chunkKey{article: chunk.Article, part: chunk.Part}] = struct{}{}
	}
	stale := 0
	for key := range existing {
		if _, ok := parsed[key]; !ok {
			stale++
		}
	}
	ratio := float64(stale) / float64(len(existing))
	if ratio > maxRatio {
		return fmt.Errorf("%s: a sincronização apagaria %d de %d chunks (%.0f%%), acima de --max-delete-ratio=%.2f; confira o parser ou rode com um limite maior",
			slug, stale, len(existing), ratio*100, maxRatio)
	}
	return nil
}

// existingChunks reads the current hashes (and row ids) of an upserted law.
// A law that has never been indexed simply has no existing chunks.
func existingChunks(ctx context.Context, q *store.Queries, lawID int32) (map[chunkKey]existingChunk, error) {
	rows, err := q.GetChunkHashes(ctx, lawID)
	if err != nil {
		return nil, fmt.Errorf("buscar hashes da lei %d: %w", lawID, err)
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

// persistLaw writes all chunk changes and fetched_at for one law in one
// transaction. UpsertLaw and embedding have already happened; any failure
// rolls back every chunk write and the fetched_at update for that law.
func persistLaw(ctx context.Context, d *deps, lawID int32, planned []plannedChunk,
	inputIndex map[int]int, vectors [][]float32, report *lawReport) error {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("iniciar transação de %s: %w", report.Slug, err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after a successful commit
	q := store.New(tx)

	keepIDs := make([]int64, 0, len(planned))
	// Changed/new chunks are upserted first, in parsed corpus order.
	for i, p := range planned {
		if p.id != 0 {
			continue
		}
		chunk := p.chunk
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

	// Unchanged chunks keep their stored vectors and only refresh metadata.
	for _, p := range planned {
		if p.id == 0 {
			continue
		}
		chunk := p.chunk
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
	}

	deleted, err := q.DeleteStaleChunks(ctx, store.DeleteStaleChunksParams{
		LawID:   lawID,
		Column2: keepIDs,
	})
	if err != nil {
		return fmt.Errorf("remover chunks obsoletos de %s: %w", report.Slug, err)
	}
	report.Deleted = deleted

	if err := q.UpdateLawFetchedAt(ctx, lawID); err != nil {
		return fmt.Errorf("atualizar fetched_at de %s: %w", report.Slug, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar transação de %s: %w", report.Slug, err)
	}
	slog.Info("law persisted", "slug", report.Slug, "embedded", report.Embedded,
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
	tokens := fmt.Sprintf("%d tokens", r.Tokens)
	if r.DryRun {
		tokens = "0 tokens (dry-run: nenhum embedding)"
	}
	fmt.Printf("%s: %d artigos, %d descartados, %d chunks, %d embeddings, %d inalterados, %d removidos, %s\n",
		r.Slug, r.Articles, r.Dropped, r.Chunks, r.Embedded, r.Unchanged, r.Deleted, tokens)
}

func printDryRun(law planalto.Law, articles []planalto.Article, chunks []rag.Chunk) {
	fmt.Printf("Lei: %s (%s)\n", law.ShortName, law.Title)
	fmt.Printf("Fonte: %s\n", law.URL)
	fmt.Printf("Artigos: %d\n\n", len(articles))
	for _, chunk := range chunks {
		fmt.Printf("%d | %s | %d | %s | %s\n",
			chunk.Ordinal, chunk.Article, chunk.Part, chunk.Path, preview(chunk.Content))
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
	return string(runes[:previewRunes])
}
