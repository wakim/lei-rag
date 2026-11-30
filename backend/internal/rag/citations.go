package rag

import (
	"regexp"
	"strings"

	"leirag/internal/lawref"
)

var (
	// citationRE matches the citation format requested in the answer prompt:
	// [LAW, art. N] or [LAW, arts. N e M].
	citationRE = regexp.MustCompile(`\[([A-Za-z]+),\s*arts?\.\s*([^\]]+)\]`)
	// articleListRE splits the article list of a citation on commas and the
	// conjunction "e", so "5º e 6º" and "5º, 6º e 7º" are handled alike.
	articleListRE = regexp.MustCompile(`\s*,\s*|\s+e\s+`)
)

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
	for _, match := range citationRE.FindAllStringSubmatch(answer, -1) {
		label := match[0]
		if _, ok := seen[label]; ok {
			continue
		}

		law := strings.ToLower(strings.TrimSpace(match[1]))
		articles := retrieved[law]
		valid := len(articles) > 0
		for _, raw := range articleListRE.Split(strings.TrimSpace(match[2]), -1) {
			// The citation regex consumes the "art."/"arts." prefix, so add it
			// back before normalizing the bare article label.
			article := lawref.NormalizeArticle("Art. " + raw)
			if article == "" {
				valid = false
				break
			}
			if _, ok := articles[article]; !ok {
				valid = false
				break
			}
		}
		if !valid {
			seen[label] = struct{}{}
			invalid = append(invalid, label)
		}
	}
	return invalid
}
