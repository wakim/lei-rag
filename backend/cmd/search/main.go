// Command search embeds a question and prints the best matching law articles
// with their scores and official links. It performs retrieval only: no chat or
// generation is involved.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"leirag/internal/config"
	"leirag/internal/llm"
	"leirag/internal/planalto"
	"leirag/internal/rag"
	"leirag/internal/store"
)

const previewRunes = 300

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	if help(os.Args[1]) {
		usage()
		return
	}
	question := strings.Join(os.Args[1:], " ")
	if err := run(context.Background(), question); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`Uso: search "pergunta"`)
}

func help(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "help"
}

func run(ctx context.Context, question string) error {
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

	pool, err := store.OpenPool(ctx, cfg.DatabaseURL)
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
	queries := store.New(pool)
	lawRows, err := queries.ListLaws(ctx)
	if err != nil {
		return fmt.Errorf("carregar catálogo de leis: %w", err)
	}
	catalog, err := planalto.LoadLaws(cfg.LawsFile)
	if err != nil {
		return fmt.Errorf("carregar catálogo de leis: %w", err)
	}
	retriever, err := rag.NewRetriever(
		embedder, queries, pool, cfg.TopK, cfg.MinScore, cfg.EmbedQueryInstruction,
		cfg.RetrieveCandidates, cfg.RRFK, rag.LawRefs(lawRows, catalog),
	)
	if err != nil {
		return err
	}
	if err := retriever.SetNeighbors(rag.NeighborConfig{
		Radius: cfg.NeighborRadius, Anchors: cfg.NeighborAnchors, Max: cfg.NeighborMax,
	}); err != nil {
		return err
	}

	results, err := retriever.Search(ctx, question, nil)
	if err != nil {
		return err
	}
	printResults(question, results)
	return nil
}

func printResults(question string, results []rag.Result) {
	fmt.Printf("Pergunta: %s\n\n", strings.TrimSpace(question))
	if len(results) == 0 {
		fmt.Println("Nenhum trecho das leis indexadas atingiu o score mínimo configurado. Tente reformular a pergunta.")
		return
	}
	for i, result := range results {
		article := result.Article
		if result.Part > 0 {
			article = fmt.Sprintf("%s (parte %d)", article, result.Part)
		}
		fmt.Printf("[%d] %s — %s\n", i+1, result.LawShortName, article)
		fmt.Printf("    Lei: %s (%s)\n", result.LawShortName, result.LawSlug)
		fmt.Printf("    Caminho: %s\n", result.Path)
		fmt.Printf("    Correspondência: %s\n", result.Match)
		fmt.Printf("    Score vetorial: %s\n", vectorScore(result.Score, result.Match))
		fmt.Printf("    Trecho: %s\n", preview(result.Content))
		fmt.Printf("    URL oficial: %s\n\n", result.URL)
	}
}

// vectorScore makes the absence of a vector score explicit for FTS-only and
// direct article hits.
func vectorScore(score float64, match string) string {
	if match == rag.MatchFTS || match == rag.MatchArticle {
		return "não disponível"
	}
	return portugueseScore(score)
}

// portugueseScore formats the score with a decimal comma.
func portugueseScore(score float64) string {
	return strings.ReplaceAll(fmt.Sprintf("%.4f", score), ".", ",")
}

func preview(content string) string {
	content = strings.Join(strings.Fields(content), " ")
	runes := []rune(content)
	if len(runes) <= previewRunes {
		return content
	}
	return string(runes[:previewRunes]) + "…"
}
