package rag

import (
	"fmt"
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
	// [LAW, art. N], [LAW, arts. N e M] or [LAW, arts. N a M]. The law token may
	// have several words ("Lei do Inquilinato") and the article keyword is
	// matched in any case ("Art.", "arts.").
	citationRE = regexp.MustCompile(`\[([^\[\],\n]{1,60}?),\s*(?i:arts?)\.\s*([^\]\n]+)\]`)
	// articleListRE splits the article list of a citation on commas and the
	// conjunction "e", so "5º e 6º" and "5º, 6º e 7º" are handled alike.
	articleListRE = regexp.MustCompile(`\s*,\s*|\s+e\s+`)
	// articleRangeRE splits one list item into a range "5º a 7º" ("ao", "até").
	articleRangeRE = regexp.MustCompile(`^(.+?)\s+(?:a|ao|até)\s+(.+)$`)
)

// maxCitationRange is the longest plain numeric range expanded article by
// article. A longer range, or one with letter suffixes, is checked by its two
// endpoints only.
const maxCitationRange = 20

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
			for _, article := range citedArticles(raw) {
				pairs = append(pairs, Citation{
					Law:     law,
					Article: article,
					Label:   match[0],
				})
			}
		}
	}
	return pairs
}

// citedArticles normalizes one list item of a citation. The citation regex
// consumes the "art."/"arts." prefix, so it is added back before
// lawref.NormalizeArticle. A range "5º a 7º" of plain numbers expands to every
// number in it (up to maxCitationRange); other ranges yield their endpoints.
// An item that does not normalize yields one empty article, which keeps it
// visible to InvalidCitations.
func citedArticles(raw string) []string {
	raw = strings.TrimSpace(raw)
	parts := articleRangeRE.FindStringSubmatch(raw)
	if parts == nil {
		return []string{lawref.NormalizeArticle("Art. " + raw)}
	}
	first := lawref.NormalizeArticle("Art. " + parts[1])
	last := lawref.NormalizeArticle("Art. " + parts[2])
	if first == "" || last == "" {
		return []string{""}
	}
	from, fromSuffix := lawref.ArticleNumber(first)
	to, toSuffix := lawref.ArticleNumber(last)
	if fromSuffix != "" || toSuffix != "" || to < from || to-from >= maxCitationRange {
		return []string{first, last}
	}
	articles := make([]string, 0, to-from+1)
	for n := from; n <= to; n++ {
		articles = append(articles, fmt.Sprintf("Art. %d", n))
	}
	return articles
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
