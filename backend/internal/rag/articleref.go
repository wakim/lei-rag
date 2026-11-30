package rag

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"leirag/internal/lawref"
	"leirag/internal/planalto"
	"leirag/internal/store"
)

// LawRef is one indexed law used to recognize explicit article references such
// as "art. 49 do CDC". Law ids come from store.ListLaws; aliases and the law
// page URL come from the project catalog because ingest does not persist
// aliases yet. Nothing is hard-coded here.
type LawRef struct {
	ID        int32
	Slug      string
	ShortName string
	Aliases   []string
	URL       string
	// Sections are suffixed article namespaces named in questions by their own
	// aliases, e.g. the CF's ADCT ("art. 10 do ADCT" -> "Art. 10-ADCT").
	Sections []planalto.LawSection
}

// ArticleRef is one canonical article named by an explicit reference in a
// question, together with the law it belongs to. RangeEnd is set for a range
// such as "arts. 5 a 7": Article is its first article and RangeEnd its last;
// the articles in between are resolved by ordinal at lookup time.
type ArticleRef struct {
	LawID        int32
	LawSlug      string
	LawShortName string
	LawURL       string
	Article      string
	RangeEnd     string
}

// articleQueryRE finds an article keyword followed by one or more numbers.
// Numbers are separated by a comma, by " e ", or by a range word ("a", "ao",
// "ate"; the question is unaccented first) as in "arts. 5 a 7".
var articleQueryRE = regexp.MustCompile(`\b(?:artigos?|arts?\.?)\s*(\d{1,3}(?:\.\d{3})*(?:\s*(?:º|o|°))?(?:-[a-z]{1,2})?(?:\s*(?:,\s*|e\s+|ao\s+|ate\s+|a\s+)\d{1,3}(?:\.\d{3})*(?:\s*(?:º|o|°))?(?:-[a-z]{1,2})?)*)`)

// rangeSeparatorRE recognizes the text between the two numbers of a range.
var rangeSeparatorRE = regexp.MustCompile(`^\s*(?:ao|ate|a)\s+$`)

// articleNumberInQueryRE extracts each number from a captured list together with its
// optional ordinal mark and letter suffix.
var articleNumberInQueryRE = regexp.MustCompile(`\d{1,3}(?:\.\d{3})*(?:\s*(?:º|o|°))?(?:-[a-z]{1,2})?`)

// lawConnectorRE matches the preposition that links the numbers to a law name.
var lawConnectorRE = regexp.MustCompile(`^\s*(?:do|da|de|na|no)\s+`)

// FindArticleRefs returns the explicit article references in question, in
// question order and deduplicated. Questions and catalog names are compared
// lowercased and without accents, and the longest matching law name wins. A
// reference with no recognizable law right after its numbers is ignored, never
// guessed. Every number is normalized through lawref.NormalizeArticle.
func FindArticleRefs(question string, laws []LawRef) []ArticleRef {
	if len(laws) == 0 {
		return nil
	}
	normalized := normalizeText(question)
	names := catalogLawNames(laws)

	var refs []ArticleRef
	seen := make(map[ArticleRef]struct{})
	for _, loc := range articleQueryRE.FindAllStringSubmatchIndex(normalized, -1) {
		law, suffix, ok := matchCatalogLaw(normalized[loc[1]:], names)
		if !ok {
			continue
		}
		withSuffix := func(article string) string {
			if article == "" || suffix == "" {
				return article
			}
			return article + "-" + suffix
		}
		numbers := normalized[loc[2]:loc[3]]
		spans := articleNumberInQueryRE.FindAllStringIndex(numbers, -1)
		for i := 0; i < len(spans); i++ {
			article := withSuffix(lawref.NormalizeArticle("Art. " + numbers[spans[i][0]:spans[i][1]]))
			if article == "" {
				continue
			}
			ref := ArticleRef{
				LawID:        law.ID,
				LawSlug:      law.Slug,
				LawShortName: law.ShortName,
				LawURL:       law.URL,
				Article:      article,
			}
			// "5 a 7": the next number closes a range that starts here.
			if i+1 < len(spans) && rangeSeparatorRE.MatchString(numbers[spans[i][1]:spans[i+1][0]]) {
				end := withSuffix(lawref.NormalizeArticle("Art. " + numbers[spans[i+1][0]:spans[i+1][1]]))
				if end != "" && end != article {
					ref.RangeEnd = end
				}
				i++
			}
			if _, duplicate := seen[ref]; duplicate {
				continue
			}
			seen[ref] = struct{}{}
			refs = append(refs, ref)
		}
	}
	return refs
}

// LawRefs builds the lookup catalog from the sqlc ListLaws rows. Aliases and the
// law page URL are completed from the project catalog by slug; the database
// remains the source of every indexed law id and name.
func LawRefs(rows []store.ListLawsRow, catalog []planalto.Law) []LawRef {
	bySlug := make(map[string]planalto.Law, len(catalog))
	for _, law := range catalog {
		bySlug[strings.ToLower(strings.TrimSpace(law.Slug))] = law
	}

	refs := make([]LawRef, 0, len(rows))
	for _, row := range rows {
		ref := LawRef{
			ID:        row.ID,
			Slug:      row.Slug,
			ShortName: row.ShortName,
			Aliases:   row.Aliases,
		}
		if law, ok := bySlug[strings.ToLower(strings.TrimSpace(row.Slug))]; ok {
			ref.Aliases = mergeNames(ref.Aliases, law.Aliases)
			ref.URL = law.URL
			ref.Sections = law.Sections
		}
		refs = append(refs, ref)
	}
	return refs
}

// mergeNames keeps the first occurrence of each name, compared case- and
// accent-insensitively.
func mergeNames(first, second []string) []string {
	merged := make([]string, 0, len(first)+len(second))
	seen := make(map[string]struct{}, len(first)+len(second))
	for _, list := range [][]string{first, second} {
		for _, name := range list {
			key := strings.TrimSpace(normalizeText(name))
			if key == "" {
				continue
			}
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, name)
		}
	}
	return merged
}

// lawName is one normalized catalog name and the law it identifies. Suffix is
// set when the name designates a section of the law (the ADCT of the CF).
type lawName struct {
	name   string
	law    LawRef
	suffix string
}

// catalogLawNames flattens every law's slug, short name and aliases into
// normalized names sorted by decreasing length, so the longest match wins.
func catalogLawNames(laws []LawRef) []lawName {
	names := make([]lawName, 0, len(laws)*4)
	seen := make(map[string]struct{}, len(laws)*4)
	add := func(raw string, law LawRef, suffix string) {
		name := strings.TrimSpace(normalizeText(raw))
		if name == "" {
			return
		}
		if _, duplicate := seen[name]; duplicate {
			return
		}
		seen[name] = struct{}{}
		names = append(names, lawName{name: name, law: law, suffix: suffix})
	}
	for _, law := range laws {
		add(law.Slug, law, "")
		add(law.ShortName, law, "")
		for _, alias := range law.Aliases {
			add(alias, law, "")
		}
		for _, section := range law.Sections {
			for _, alias := range section.Aliases {
				add(alias, law, section.Suffix)
			}
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		return len(names[i].name) > len(names[j].name)
	})
	return names
}

// matchCatalogLaw looks for the connector and the longest catalog name right
// after an article list. The name must end at a word boundary so "cdc" does not
// match the start of a longer word. It also returns the section suffix when the
// name designates a section ("adct").
func matchCatalogLaw(rest string, names []lawName) (LawRef, string, bool) {
	loc := lawConnectorRE.FindStringIndex(rest)
	if loc == nil {
		return LawRef{}, "", false
	}
	afterConnector := rest[loc[1]:]
	for _, candidate := range names {
		if !strings.HasPrefix(afterConnector, candidate.name) {
			continue
		}
		after := afterConnector[len(candidate.name):]
		if after != "" {
			next, _ := utf8.DecodeRuneInString(after)
			if unicode.IsLetter(next) || unicode.IsDigit(next) {
				continue
			}
		}
		return candidate.law, candidate.suffix, true
	}
	return LawRef{}, "", false
}

// normalizeText lowercases text and removes combining accents, so "Código
// Civil" and "codigo civil" compare equal without changing punctuation such as
// thousands dots or ordinal marks.
func normalizeText(text string) string {
	text = strings.ToLower(text)
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range norm.NFD.String(text) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
