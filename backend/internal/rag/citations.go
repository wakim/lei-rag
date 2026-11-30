package rag

import (
	"regexp"
	"strings"
	"unicode"

	"leirag/internal/lawref"

	"golang.org/x/text/unicode/norm"
)

// NotFoundSentence is the exact answer the prompt requires when the retrieved
// context is insufficient. The API emits it without calling the chat model
// when retrieval returns nothing.
const NotFoundSentence = "Não encontrei a resposta nas leis indexadas."

var (
	// citationRE matches the citation format requested in the answer prompt:
	// [LAW, art. N] or [LAW, arts. N e M].
	citationRE = regexp.MustCompile(`\[([A-Za-z]+),\s*arts?\.\s*([^\]]+)\]`)
	// articleListRE splits the article list of a citation on commas and the
	// conjunction "e", so "5º e 6º" and "5º, 6º e 7º" are handled alike.
	articleListRE = regexp.MustCompile(`\s*,\s*|\s+e\s+`)
)

// Citation is one (law, article) pair named inside a bracketed citation.
type Citation struct {
	// Law is the original law token from the brackets, without surrounding
	// whitespace and without changing its case (e.g. "CDC" from "[cdc, art. 1]").
	Law string
	// Article is the canonical article id from lawref.NormalizeArticle (e.g.
	// "Art. 5"). It is empty when the cited article label is not valid.
	Article string
	// Label is the original bracketed citation, e.g. "[CF, arts. 5º e 6º]".
	// Pairs from the same bracketed citation share this value.
	Label string
}

// Citations lists every law/article pair named in answer's bracketed
// citations, in order of appearance. Multi-article citations produce one pair
// per article; repeated pairs are kept, so callers that need per-answer
// counting can deduplicate them. An article label that does not normalize is
// returned with an empty Article, which keeps unparseable citations visible to
// InvalidCitations.
func Citations(answer string) []Citation {
	pairs := make([]Citation, 0)
	for _, match := range citationRE.FindAllStringSubmatch(answer, -1) {
		law := strings.TrimSpace(match[1])
		for _, raw := range articleListRE.Split(strings.TrimSpace(match[2]), -1) {
			// The citation regex consumes the "art."/"arts." prefix, so add it
			// back before normalizing the bare article label.
			pairs = append(pairs, Citation{
				Law:     law,
				Article: lawref.NormalizeArticle("Art. " + raw),
				Label:   match[0],
			})
		}
	}
	return pairs
}

// InvalidCitations extracts the citations from answer and returns the original
// bracketed labels that do not match the retrieved (LawShortName, Article)
// pairs. Laws are compared case-insensitively by short name only; article
// labels go through lawref.NormalizeArticle. A citation listing several
// articles is valid only when every article was retrieved. The result keeps
// first-occurrence order and removes duplicate labels; an answer with no
// invalid citation produces an empty slice.
func InvalidCitations(answer string, results []Result) []string {
	retrieved := make(map[string]map[string]struct{}, len(results))
	for _, result := range results {
		law := strings.ToLower(strings.TrimSpace(result.LawShortName))
		if law == "" || result.Article == "" {
			continue
		}
		articles, ok := retrieved[law]
		if !ok {
			articles = make(map[string]struct{})
			retrieved[law] = articles
		}
		articles[result.Article] = struct{}{}
	}

	invalid := make([]string, 0)
	seen := make(map[string]struct{})
	for _, citation := range Citations(answer) {
		if _, ok := seen[citation.Label]; ok {
			continue
		}
		articles := retrieved[strings.ToLower(citation.Law)]
		if citation.Article == "" || len(articles) == 0 {
			seen[citation.Label] = struct{}{}
			invalid = append(invalid, citation.Label)
			continue
		}
		if _, ok := articles[citation.Article]; !ok {
			seen[citation.Label] = struct{}{}
			invalid = append(invalid, citation.Label)
		}
	}
	return invalid
}

// IsNotFoundAnswer applies the API's normalization before looking for the
// fixed not-found sentence in an answer, so eval and /api/ask agree on when a
// response abstained.
func IsNotFoundAnswer(answer string) bool {
	return strings.Contains(normalizeNotFoundText(answer), normalizeNotFoundText(NotFoundSentence))
}

func normalizeNotFoundText(text string) string {
	decomposed := norm.NFKD.String(strings.ToLower(text))
	cleaned := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		switch r {
		case '"', '\'', '“', '”', '‘', '’':
			return -1
		default:
			return r
		}
	}, decomposed)
	cleaned = strings.TrimRightFunc(cleaned, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r)
	})
	return strings.Join(strings.Fields(cleaned), " ")
}
