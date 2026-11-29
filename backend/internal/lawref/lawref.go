// Package lawref provides canonical identifiers for law articles.
package lawref

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	articleRE          = regexp.MustCompile(`(?i)^(?:Art\.\s*|artigo\s+)(\d{1,3}(?:\.\d{3})*)(?:\s*(?:º|o|°))?(?:-\s*([A-Za-z]+))?\s*\.?$`)
	canonicalArticleRE = regexp.MustCompile(`^Art\. ([0-9]+)(?:-([A-Z]+(?:-[A-Z]+)*))?$`)
)

// NormalizeArticle converts a supported article label to its canonical form.
// Unrecognized labels produce an empty string.
func NormalizeArticle(label string) string {
	label = strings.TrimSpace(label)
	// Parsed ids are already canonical. Accept them directly so ungrouped
	// thousands (Art. 1000) and compound suffixes (Art. 18-A-ADCT) round-trip.
	if canonicalArticleRE.MatchString(label) {
		return label
	}
	match := articleRE.FindStringSubmatch(label)
	if match == nil {
		return ""
	}

	number := strings.ReplaceAll(match[1], ".", "")
	canonical := "Art. " + number
	if match[2] != "" {
		canonical += "-" + strings.ToUpper(match[2])
	}
	return canonical
}

// ArticleNumber splits a canonical article identifier into its numeric part
// and uppercase letter suffix. Invalid identifiers produce zero values.
func ArticleNumber(canonical string) (int, string) {
	match := canonicalArticleRE.FindStringSubmatch(canonical)
	if match == nil {
		return 0, ""
	}

	number, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, ""
	}
	return number, match[2]
}
