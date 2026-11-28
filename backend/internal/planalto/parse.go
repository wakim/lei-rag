package planalto

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Article is one canonical article extracted from a consolidated law text.
// Content holds the caput followed by every §, inciso and alínea block that
// belongs to the article; Notes holds the annotations stripped from Content;
// SourceURL is the official URL of the law the article came from.
type Article struct {
	Article   string
	Path      string
	Content   string
	Notes     string
	SourceURL string
}

// Hierarchy levels, in the order they are printed in a path. Opening a level
// clears every level below it.
const (
	levelPart = iota
	levelBook
	levelTitle
	levelChapter
	levelSection
	levelSubsection
	levelCount
)

var (
	levelNames  = [...]string{"PARTE", "LIVRO", "TÍTULO", "CAPÍTULO", "SEÇÃO", "SUBSEÇÃO"}
	levelTitles = [...]string{"Parte", "Livro", "Título", "Capítulo", "Seção", "Subseção"}
)

var (
	// The ordinal marker varies across Planalto pages ("Art. 1º", "Art. 1°",
	// "Art. 1o"), so all of them are accepted and normalized to "º". A block
	// may end right after the marker ("Art. 1º.").
	articleStartRE = regexp.MustCompile(`^Art\.\s*(\d+)([º°ªoO])?(?:-([A-Za-z]))?\.?(?:\s|$)`)
	// Some headings have no ordinal at all ("PARTE GERAL"); the label check is
	// also used to avoid consuming such a block as the previous heading's name.
	headingLabelRE = regexp.MustCompile(`(?i)^(PARTE|LIVRO|T[ÍI]TULO|CAP[ÍI]TULO|SUBSE[ÇC][ÃA]O|SE[ÇC][ÃA]O)\b`)
	// Headings keep the label on one line and the name on the next <p> block.
	// CleanText joins a <br> inside the heading block with a space, so both
	// "CAPÍTULO VI-A" + "DA PREVENÇÃO..." and "TÍTULO I Dos Direitos..." occur.
	// The identifier is optional: "SEÇÃO ÚNICA" and "PARTE GERAL" are valid.
	headingRE = regexp.MustCompile(`(?i)^(PARTE|LIVRO|T[ÍI]TULO|CAP[ÍI]TULO|SUBSE[ÇC][ÃA]O|SE[ÇC][ÃA]O)(?:\s+([IVXLCDM0-9]+(?:-[A-Za-z]+)?|ÚNIC[OA]))?\s*(.*)$`)
	noteRE    = regexp.MustCompile(`(?i)\((Reda[cç][aã]o dada|Inclu[ií]do|Revogado|Vide|Vig[eê]ncia)[^)]*\)`)
	// A whole article can be revoked without an annotation, e.g. "Revogado.".
	// "Revogam-se..." is not a standalone label and must be kept.
	revokedRE = regexp.MustCompile(`(?i)^revogad[oa]s?\.?$`)
	// Planalto sometimes leaves a bare "Vigência" link label at the end of a
	// block; it belongs in notes, not in the article text.
	bareVigenciaRE = regexp.MustCompile(`(?i)(?:^|\s+)Vig[eê]ncia\s*$`)
	// A single Planalto page can contain two documents that both restart
	// article numbering. The table of contents uses title case for the ADCT,
	// so requiring the uppercase heading avoids matching that TOC entry.
	adctHeadingRE = regexp.MustCompile(`^ATO DAS DISPOSIÇÕES CONSTITUCIONAIS TRANSITÓRIAS\s*$`)
	cltDecreeRE   = regexp.MustCompile(`^DECRETO-LEI Nº 5\.452\b`)
	cltCodeRE     = regexp.MustCompile(`^CONSOLIDAÇÃO DAS LEIS DO TRABALHO\s*$`)
)

// Parse extracts the articles of one law from the text returned by CleanText.
// Blocks are read in order: headings build the hierarchy path, an article
// starts at an "Art. N" block and absorbs all following blocks until the next
// article or heading. Fully revoked articles (no text left after annotations
// are removed) are dropped. The order of the returned slice is the order in
// the law.
func Parse(text, sourceURL string) []Article {
	blocks := strings.Split(text, "\n")
	articles := make([]Article, 0, 128)
	var path [levelCount]string
	// labelSuffix disambiguates article labels of a second document inside the
	// same law (ADCT in the CF, the enacting decree in the CLT).
	var labelSuffix string

	var current *Article
	var lines []string
	var notes []string
	var revoked bool

	flush := func() {
		if current == nil {
			return
		}
		content := strings.TrimSpace(strings.Join(lines, "\n"))
		allNotes := joinNotes(notes)
		if blank(content) && (revoked || strings.Contains(strings.ToLower(allNotes), "revogado")) {
			current = nil
			lines = nil
			notes = nil
			revoked = false
			return
		}
		current.Content = content
		current.Notes = allNotes
		articles = append(articles, *current)
		current = nil
		lines = nil
		notes = nil
		revoked = false
	}

	for i := 0; i < len(blocks); i++ {
		block := strings.TrimSpace(blocks[i])
		if block == "" {
			continue
		}

		if suffix, component, ok := documentHeading(block, len(articles) > 0); ok {
			flush()
			labelSuffix = suffix
			path = [levelCount]string{}
			if component != "" {
				path[levelPart] = component
			}
			continue
		}

		if heading := headingRE.FindStringSubmatch(block); heading != nil {
			flush()
			level := levelFor(heading[1])
			name, _ := stripNotes(heading[3])
			if name == "" && i+1 < len(blocks) {
				// Some headings have the name in a separate block. Do not
				// consume an article, heading or annotation-only block.
				next := strings.TrimSpace(blocks[i+1])
				if next != "" && !headingLabelRE.MatchString(next) && !articleStartRE.MatchString(next) && !noteRE.MatchString(next) {
					name, _ = stripNotes(next)
					i++
				}
			}
			component := levelTitles[level]
			if heading[2] != "" {
				component += " " + heading[2]
			}
			if name != "" {
				component += " " + name
			}
			path[level] = component
			for j := level + 1; j < levelCount; j++ {
				path[j] = ""
			}
			continue
		}

		if start := articleStartRE.FindStringSubmatch(block); start != nil {
			flush()
			canonical := "Art. " + start[1]
			if start[2] != "" {
				// Source pages mix "º", "°" and "o"; citations use "º".
				canonical += "º"
			}
			if start[3] != "" {
				canonical += "-" + strings.ToUpper(start[3])
			}
			canonical += labelSuffix
			current = &Article{
				Article:   canonical,
				Path:      joinPath(path),
				SourceURL: sourceURL,
			}
			content, found := stripNotes(block[len(start[0]):])
			if revokedRE.MatchString(content) {
				revoked = true
			} else if content != "" {
				lines = append(lines, content)
			}
			notes = appendNotes(notes, found)
			continue
		}

		if current == nil {
			continue
		}
		content, found := stripNotes(block)
		if revokedRE.MatchString(content) {
			revoked = true
		} else if content != "" {
			lines = append(lines, content)
		}
		notes = appendNotes(notes, found)
	}
	flush()
	return articles
}

// documentHeading recognizes document-level divisions inside one Planalto page
// that restart article numbering. The suffix keeps the stored and cited labels
// unique; the component replaces the path inherited from the previous document.
// seenArticle distinguishes the real heading from a table-of-contents entry.
func documentHeading(block string, seenArticle bool) (suffix, component string, ok bool) {
	switch {
	case adctHeadingRE.MatchString(block) && seenArticle:
		return "-ADCT", "Ato das Disposições Constitucionais Transitórias", true
	case cltDecreeRE.MatchString(block) && !seenArticle:
		return " (Decreto-Lei)", "Decreto-Lei nº 5.452/1943", true
	case cltCodeRE.MatchString(block) && seenArticle:
		// The CLT proper starts here; clear the decree suffix and path.
		return "", "", true
	}
	return "", "", false
}

// levelFor maps the (possibly unaccented) heading label to its level.
func levelFor(label string) int {
	folded := fold(label)
	for i, name := range levelNames {
		if folded == fold(name) {
			return i
		}
	}
	return 0
}

func fold(s string) string {
	decomposed := norm.NFKD.String(strings.ToUpper(s))
	var b strings.Builder
	for _, r := range decomposed {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func joinPath(path [levelCount]string) string {
	parts := make([]string, 0, levelCount)
	for _, component := range path {
		if component != "" {
			parts = append(parts, component)
		}
	}
	return strings.Join(parts, " > ")
}

// stripNotes removes annotations from a text fragment and returns them.
func stripNotes(fragment string) (string, []string) {
	var found []string
	cleaned := noteRE.ReplaceAllStringFunc(fragment, func(match string) string {
		found = append(found, match)
		return ""
	})
	cleaned = bareVigenciaRE.ReplaceAllStringFunc(cleaned, func(_ string) string {
		found = append(found, "(Vigência)")
		return ""
	})
	return cleanFragment(cleaned), found
}

func cleanFragment(fragment string) string {
	fragment = strings.ReplaceAll(fragment, "\u00a0", " ")
	return strings.Join(strings.Fields(fragment), " ")
}

// blank reports whether a fragment has no text left, ignoring whitespace and
// leftover punctuation such as the period after "(Revogado)".
func blank(fragment string) bool {
	for _, r := range fragment {
		if !unicode.IsSpace(r) && !unicode.IsPunct(r) {
			return false
		}
	}
	return true
}

func appendNotes(dst, src []string) []string {
	for _, note := range src {
		duplicate := false
		for _, existing := range dst {
			if existing == note {
				duplicate = true
				break
			}
		}
		if !duplicate {
			dst = append(dst, note)
		}
	}
	return dst
}

func joinNotes(notes []string) string {
	return strings.Join(notes, "; ")
}
