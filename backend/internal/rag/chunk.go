// Package rag contains the retrieval-augmented generation building blocks:
// article chunking (this file), and later retrieval, prompting and answering.
package rag

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"regexp"
	"strconv"
	"strings"

	"leirag/internal/planalto"
)

const (
	// maxChunkChars is the size at which an article is split. Portuguese text
	// averages roughly four characters per token, so 6,000 characters is about
	// 1,500 tokens.
	maxChunkChars = 6000
)

var (
	// A "paragraph boundary" is the start of a §, an inciso or an alínea.
	// Parse keeps every such block on its own line inside Article.Content.
	paragraphUniqueRE = regexp.MustCompile(`(?i)^par[áa]grafo\s+[úu]nico\b`)
	incisoRE          = regexp.MustCompile(`^[IVXLCDM]{1,6}\s*[–—-]\s`)
	alineaRE          = regexp.MustCompile(`^[a-z]\)\s`)
)

// Chunk is one unit stored in the chunks table. Every part of a split article
// carries the same Ordinal; Part is 0 for whole articles and 1..n for split
// ones. Notes belong to the source article and are repeated on every part.
type Chunk struct {
	Article     string
	Ordinal     int32
	Part        int32
	Path        string
	Content     string
	Notes       string
	SourceURL   string
	EmbedText   string
	ContentHash string
}

// ChunkArticles converts parsed articles into deterministic chunks in article
// order. Ordinal is the zero-based position of the article in the law; all
// parts of one article share it. The embedding model and dimensions are part
// of the hash so changing either forces a re-embedding.
func ChunkArticles(articles []planalto.Article, law planalto.Law, model string, dims int) []Chunk {
	chunks := make([]Chunk, 0, len(articles))
	for i, article := range articles {
		parts := splitArticle(article.Content)
		for j, content := range parts {
			part := int32(0)
			if len(parts) > 1 {
				part = int32(j + 1)
			}
			embedText := fmt.Sprintf("%s (%s) > %s — %s: %s",
				law.Title, law.ShortName, article.Path, article.Article, content)
			chunks = append(chunks, Chunk{
				Article:     article.Article,
				Ordinal:     int32(i),
				Part:        part,
				Path:        article.Path,
				Content:     content,
				Notes:       article.Notes,
				SourceURL:   article.SourceURL,
				EmbedText:   embedText,
				ContentHash: ContentHash(embedText, model, dims),
			})
		}
	}
	return chunks
}

// splitArticle returns the content pieces for one article. Short articles
// produce a single piece. Long articles are divided at §/inciso/alínea
// boundaries; every piece after the first starts with the article caput so
// the chunk is understandable on its own. The first piece already contains
// the caput, so it is never duplicated there.
func splitArticle(content string) []string {
	if len(content) <= maxChunkChars {
		return []string{content}
	}

	lines := strings.Split(content, "\n")
	caputEnd := -1
	for i, line := range lines {
		if i > 0 && isBoundary(line) {
			caputEnd = i
			break
		}
	}
	// Without a boundary to split on, keep the (oversized) article whole:
	// cutting inside a sentence would be worse than one large chunk.
	if caputEnd < 0 {
		return []string{content}
	}

	caput := strings.Join(lines[:caputEnd], "\n")
	units := make([]string, 0, len(lines)-caputEnd)
	start := caputEnd
	for i := caputEnd + 1; i <= len(lines); i++ {
		if i == len(lines) || isBoundary(lines[i]) {
			units = append(units, strings.Join(lines[start:i], "\n"))
			start = i
		}
	}

	parts := make([]string, 0, 4)
	current := make([]string, 0, len(units))
	for _, unit := range units {
		candidate := append(append([]string{}, current...), unit)
		if len(current) > 0 && len(joinPiece(caput, candidate)) > maxChunkChars {
			parts = append(parts, joinPiece(caput, current))
			current = []string{unit}
			continue
		}
		current = candidate
	}
	if len(current) > 0 {
		parts = append(parts, joinPiece(caput, current))
	}
	if len(parts) == 0 {
		return []string{content}
	}
	return parts
}

// joinPiece rebuilds one piece from the caput and its units. A caput is added
// exactly once, including for the first piece; a single unit that is itself
// larger than maxChunkChars is kept whole rather than cut mid-sentence.
func joinPiece(caput string, units []string) string {
	if caput == "" {
		return strings.Join(units, "\n")
	}
	if len(units) == 0 {
		return caput
	}
	return caput + "\n" + strings.Join(units, "\n")
}

func isBoundary(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, "§") ||
		paragraphUniqueRE.MatchString(line) ||
		incisoRE.MatchString(line) ||
		alineaRE.MatchString(line)
}

// ContentHash returns the SHA-256 of the embed text, the embedding model and
// the dimensions. Each field is length-prefixed so different field splits can
// never produce the same hash (and a model or dimension change forces a new
// embedding).
func ContentHash(embedText, model string, dims int) string {
	h := sha256.New()
	writeHashField(h, embedText)
	writeHashField(h, model)
	writeHashField(h, strconv.Itoa(dims))
	return hex.EncodeToString(h.Sum(nil))
}

func writeHashField(h hash.Hash, value string) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = h.Write(length[:])
	_, _ = h.Write([]byte(value))
}
