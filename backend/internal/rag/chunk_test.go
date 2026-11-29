package rag

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"leirag/internal/planalto"
)

func TestChunkShortArticle(t *testing.T) {
	law := planalto.Law{Title: "Lei de teste", ShortName: "LT"}
	article := planalto.Article{
		Article:   "Art. 1",
		Path:      "Título I",
		Content:   "Conteúdo sintético curto.",
		Notes:     "(Nota sintética)",
		SourceURL: "https://example.test/lei#art1",
	}

	chunks := ChunkArticles([]planalto.Article{article}, law, "modelo-teste", 1024)
	if len(chunks) != 1 {
		t.Fatalf("ChunkArticles() returned %d chunks, want 1", len(chunks))
	}

	wantEmbedText := "Lei de teste (LT) > Título I — Art. 1: Conteúdo sintético curto."
	want := Chunk{
		Article:     article.Article,
		Ordinal:     0,
		Part:        0,
		Path:        article.Path,
		Content:     article.Content,
		Notes:       article.Notes,
		SourceURL:   article.SourceURL,
		EmbedText:   wantEmbedText,
		ContentHash: ContentHash(wantEmbedText, "modelo-teste", 1024),
	}
	if chunks[0] != want {
		t.Errorf("ChunkArticles() = %#v, want %#v", chunks[0], want)
	}
}

func TestChunkSplitsLongArticleAtParagraphBoundaries(t *testing.T) {
	const targetChars = 15000
	caput := "Caput sintético."
	var content strings.Builder
	content.WriteString(caput)
	charCount := utf8.RuneCountInString(caput)

	for i := 1; i <= 15; i++ {
		marker := fmt.Sprintf("\n§ %dº ", i)
		content.WriteString(marker)
		charCount += utf8.RuneCountInString(marker)

		fillerChars := 980
		if i == 15 {
			fillerChars = targetChars - charCount
		}
		if fillerChars < 0 {
			t.Fatalf("synthetic article exceeded %d characters before section %d", targetChars, i)
		}
		content.WriteString(strings.Repeat("x", fillerChars))
		charCount += fillerChars
	}
	if charCount != targetChars {
		t.Fatalf("synthetic article has %d characters, want %d", charCount, targetChars)
	}

	law := planalto.Law{Title: "Lei de teste", ShortName: "LT"}
	article := planalto.Article{
		Article: "Art. 1",
		Path:    "Título I",
		Content: content.String(),
	}
	chunks := ChunkArticles([]planalto.Article{article}, law, "modelo-teste", 1024)
	if len(chunks) < 2 {
		t.Fatalf("ChunkArticles() returned %d chunk, want a split article", len(chunks))
	}

	for i, chunk := range chunks {
		if want := int32(i + 1); chunk.Part != want {
			t.Errorf("chunk %d part = %d, want %d", i, chunk.Part, want)
		}
		if !strings.HasPrefix(chunk.Content, caput) {
			t.Errorf("chunk %d does not start with the caput", i)
		}
		if count := strings.Count(chunk.Content, caput); count != 1 {
			t.Errorf("chunk %d contains the caput %d times, want exactly once", i, count)
		}
		if len(chunk.Content) > 6000 {
			t.Errorf("chunk %d has %d bytes, want at most approximately 6000", i, len(chunk.Content))
		}
		if rest := strings.TrimPrefix(chunk.Content, caput); !strings.HasPrefix(rest, "\n§ ") {
			t.Errorf("chunk %d does not begin at a § boundary after the caput", i)
		}
	}
}

func TestChunkEmbedTextFormat(t *testing.T) {
	law := planalto.Law{Title: "Lei de Teste", ShortName: "LT"}
	article := planalto.Article{
		Article: "Art. 7",
		Path:    "Título I > Capítulo II",
		Content: "Conteúdo sintético.",
	}

	chunks := ChunkArticles([]planalto.Article{article}, law, "modelo-teste", 1024)
	if len(chunks) != 1 {
		t.Fatalf("ChunkArticles() returned %d chunks, want 1", len(chunks))
	}
	want := "Lei de Teste (LT) > Título I > Capítulo II — Art. 7: Conteúdo sintético."
	if chunks[0].EmbedText != want {
		t.Errorf("EmbedText = %q, want %q", chunks[0].EmbedText, want)
	}
}
