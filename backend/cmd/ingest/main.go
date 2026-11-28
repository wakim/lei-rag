// Command ingest fetches a law, cleans and parses its articles, and prints
// them for manual inspection. Only the dry run exists in phase 2.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"leirag/internal/planalto"
)

const (
	catalogPath  = "data/laws.yaml"
	cacheDir     = "data/raw"
	previewRunes = 120
)

func main() {
	slug := flag.String("law", "", "slug da lei em data/laws.yaml (ex.: cdc)")
	dryRun := flag.Bool("dry-run", false, "imprime os artigos sem fazer embeddings")
	refetch := flag.Bool("refetch", false, "baixa a página mesmo com cache")
	flag.Parse()

	if !*dryRun {
		fmt.Fprintln(os.Stderr, "Nesta fase o ingest só suporta --dry-run; ainda não há persistência.")
		os.Exit(2)
	}
	if strings.TrimSpace(*slug) == "" {
		fmt.Fprintln(os.Stderr, "Informe a lei com --law (ex.: --law cdc).")
		os.Exit(2)
	}
	if err := run(*slug, *refetch); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func run(slug string, refetch bool) error {
	laws, err := planalto.LoadCatalog(catalogPath)
	if err != nil {
		return err
	}
	law, ok := findLaw(laws, slug)
	if !ok {
		return fmt.Errorf("lei %q não encontrada em %s (slugs: %s)", slug, catalogPath, slugs(laws))
	}

	fetcher := planalto.Fetcher{CacheDir: cacheDir}
	raw, err := fetcher.Get(context.Background(), law.Slug, law.URL, refetch)
	if err != nil {
		return fmt.Errorf("buscar %s: %w", law.Slug, err)
	}
	decoded, err := planalto.Decode(raw)
	if err != nil {
		return err
	}
	cleaned, err := planalto.CleanText(decoded)
	if err != nil {
		return err
	}
	articles := planalto.Parse(cleaned, law.URL)

	fmt.Printf("Lei: %s (%s)\n", law.ShortName, law.Title)
	fmt.Printf("Fonte: %s\n", law.URL)
	fmt.Printf("Artigos: %d\n\n", len(articles))
	for i, article := range articles {
		fmt.Printf("[%d] %s\n", i+1, article.Article)
		fmt.Printf("    Caminho: %s\n", article.Path)
		fmt.Printf("    Fonte: %s\n", article.SourceURL)
		fmt.Printf("    Conteúdo: %s\n", preview(article.Content))
	}
	return nil
}

func findLaw(laws []planalto.Law, slug string) (planalto.Law, bool) {
	for _, law := range laws {
		if law.Slug == slug {
			return law, true
		}
	}
	return planalto.Law{}, false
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
