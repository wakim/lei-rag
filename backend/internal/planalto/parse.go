package planalto

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"leirag/internal/lawref"
)

// Article is one canonical article extracted from a consolidated law text.
// Content holds the caput followed by every §, inciso and alínea block that
// belongs to the article; Notes holds the annotations stripped from Content.
// Ordinal is the zero-based position among the articles kept from the law.
type Article struct {
	Article   string
	Ordinal   int
	Path      string
	Content   string
	Notes     string
	SourceURL string
}

// ParseStats reports parser-level ingestion counts that do not fit in Article.
type ParseStats struct {
	Dropped int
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
	// PLAN §6 step 4 defines the article and heading patterns. Blocks are
	// normalized before either expression is applied.
	articleStartRE = regexp.MustCompile(`^Art\.?\s*(\d{1,3}(?:\.\d{3})*)(?:\s*(?:º|o|°))?(?:-\s*([A-Za-z]{1,2}))?(?:\s+-)?\s*[.:]?\s+`)
	// Planalto can split one article number across inline spans. Join only a
	// leading second numeric token followed by article punctuation, so ordinary
	// prose such as "Art. 5 7 dias" is left unchanged.
	splitArticleNumberRE = regexp.MustCompile(`(?i)^(Art\.?\s*\d{1,3})\s+(\d{1,3})\s*([.:])`)
	headingRE            = regexp.MustCompile(`(?i)^(PARTE|LIVRO|T[IÍ]TULO|CAP[ÍI]TULO|SE[CÇ][AÃ]O|SUBSE[CÇ][AÃ]O)\s+([IVXLCDM]+(?:-[A-Z])?|[ÚU]NIC[OA]|\w+)\b`)
	headingLabelRE       = regexp.MustCompile(`(?i)^(PARTE|LIVRO|T[ÍI]TULO|CAP[ÍI]TULO|SUBSE[ÇC][ÃA]O|SE[ÇC][ÃA]O)\b`)

	noteRE = regexp.MustCompile(`(?i)\((Redação\s+dada|Incluíd[oa]|Acrescid[oa]|Renumerad[oa]|Revogad[oa]|Vide|Vigência|Regulamento|Produção\s+de\s+efeitos?)[^)]*\)`)
	// ECA Art. 233 has a terminal revocation annotation with no closing parenthesis.
	malformedRevocationRE = regexp.MustCompile(`(?i)\(Revogad[oa][^)]*$`)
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

// Parse extracts the articles of one law from normalized text blocks. Because
// []string carries no HTML metadata, its source links use text fragments.
// ParseWithAnchors preserves real anchors when BlocksWithAnchors is used.
func Parse(blocks []string, law Law) ([]Article, error) {
	anchored := make([]Block, len(blocks))
	for i, block := range blocks {
		anchored[i].Text = block
	}
	return ParseWithAnchors(anchored, law)
}

// ParseWithAnchors extracts articles while retaining any real HTML anchors
// attached to their opening blocks. Articles absorb following blocks until the
// next article or heading. Duplicate canonical article ids are an error.
func ParseWithAnchors(blocks []Block, law Law) ([]Article, error) {
	articles, _, err := parseBlocks(blocks, law)
	return articles, err
}

// ParseWithAnchorsStats is ParseWithAnchors with the dropped-article count
// required by ingestion reports. The required Parse signature remains unchanged.
func ParseWithAnchorsStats(blocks []Block, law Law) ([]Article, ParseStats, error) {
	articles, dropped, err := parseBlocks(blocks, law)
	if err != nil {
		return nil, ParseStats{}, err
	}
	return articles, ParseStats{Dropped: dropped}, nil
}

func parseBlocks(blocks []Block, law Law) ([]Article, int, error) {
	normalized := make([]Block, len(blocks))
	for i, block := range blocks {
		normalized[i] = Block{
			Text:    splitArticleNumberRE.ReplaceAllString(normalizeSpace(block.Text), "$1$2$3"),
			Anchors: append([]string(nil), block.Anchors...),
		}
	}
	if strings.EqualFold(law.Slug, "clt") {
		normalized = excludeCLTPreamble(normalized)
	}

	articles := make([]Article, 0, 128)
	var path [levelCount]string
	// The CF ADCT is a separate article namespace inside the same law.
	var labelSuffix string
	seenArticleStart := false
	dropped := 0

	var current *Article
	var lines []string
	var notes []string

	flush := func() {
		if current == nil {
			return
		}
		content := strings.TrimSpace(strings.Join(lines, "\n"))
		if fullyVetoedOrRevoked(content, notes) {
			dropped++
			current = nil
			lines = nil
			notes = nil
			return
		}
		current.Ordinal = len(articles)
		current.Content = content
		current.Notes = joinNotes(notes)
		articles = append(articles, *current)
		current = nil
		lines = nil
		notes = nil
	}

	for i := 0; i < len(normalized); i++ {
		block := normalized[i]
		if block.Text == "" {
			continue
		}

		if strings.EqualFold(law.Slug, "clt") && strings.EqualFold(strings.Fields(block.Text)[0], "ANEXO") {
			flush()
			break
		}

		if suffix, component, ok := documentHeading(block.Text, seenArticleStart, law.Slug); ok {
			flush()
			labelSuffix = suffix
			path = [levelCount]string{}
			if component != "" {
				path[levelPart] = component
			}
			continue
		}

		if heading := headingRE.FindStringSubmatchIndex(block.Text); heading != nil {
			flush()
			level := levelFor(block.Text[heading[2]:heading[3]])
			ordinal := block.Text[heading[4]:heading[5]]
			name, _ := stripNotes(block.Text[heading[1]:])
			if name == "" && i+1 < len(normalized) {
				next := normalized[i+1].Text
				if isHeadingName(next) {
					name, _ = stripNotes(next)
					i++
				}
			}
			component := levelTitles[level] + " " + ordinal
			if name != "" {
				component += " — " + name
			}
			path[level] = component
			for j := level + 1; j < levelCount; j++ {
				path[j] = ""
			}
			continue
		}

		if start := articleStartRE.FindStringSubmatch(block.Text); start != nil {
			flush()
			seenArticleStart = true
			rawLabel := "Art. " + start[1]
			if start[2] != "" {
				rawLabel += "-" + start[2]
			}
			if labelSuffix == "-ADCT" {
				rawLabel += "-ADCT"
			}
			canonical := lawref.NormalizeArticle(rawLabel)
			if canonical == "" {
				return nil, 0, fmt.Errorf("normalize article label %q in %s", rawLabel, law.Slug)
			}
			anchor := articleAnchor(block.Anchors, start[1], start[2], labelSuffix == "-ADCT")
			sourceLabel := sourceArticleLabel(block.Text, len(start[0]))
			content, found := stripNotes(block.Text[len(start[0]):])
			current = &Article{
				Article:   canonical,
				Path:      joinPath(path),
				SourceURL: articleSourceURL(law.URL, sourceLabel, content, anchor),
			}
			if content != "" {
				lines = append(lines, content)
			}
			notes = appendNotes(notes, found)
			continue
		}

		if current == nil {
			continue
		}
		content, found := stripNotes(block.Text)
		// Veto-only blocks have no operative text. After a veto-only caput, skip
		// only short heading-like blocks; later operative provisions still count.
		vetoOnlyCaput := len(lines) == 1 && isVetoOnly(lines[0])
		if content != "" && !isVetoOnly(content) && !(vetoOnlyCaput && isUnlabeledSubheading(content)) {
			lines = append(lines, content)
		}
		notes = appendNotes(notes, found)
	}
	flush()

	if err := duplicateArticles(articles, law.Slug); err != nil {
		return nil, 0, err
	}
	return articles, dropped, nil
}

// documentHeading recognizes document-level divisions inside one Planalto page
// that restart article numbering. The suffix keeps the stored and cited labels
// unique; the component replaces the path inherited from the previous document.
func documentHeading(block string, seenArticle bool, slug string) (suffix, component string, ok bool) {
	if strings.EqualFold(slug, "cf") && adctHeadingRE.MatchString(block) && seenArticle {
		return "-ADCT", "Ato das Disposições Constitucionais Transitórias", true
	}
	return "", "", false
}

// excludeCLTPreamble removes the enacting decree that precedes the consolidated
// CLT on the same Planalto page. Its Art. 1/2 restart numbering and are not part
// of the CLT corpus; excerpts without both document headings are left intact.
func excludeCLTPreamble(blocks []Block) []Block {
	decree := -1
	for i, block := range blocks {
		if cltDecreeRE.MatchString(block.Text) {
			decree = i
			break
		}
	}
	if decree < 0 {
		return blocks
	}
	for i := decree + 1; i < len(blocks); i++ {
		if cltCodeRE.MatchString(blocks[i].Text) {
			return blocks[i+1:]
		}
	}
	return blocks
}

// isHeadingName accepts the optional next-block heading name from PLAN §6: it
// must be all uppercase and cannot itself be an article or another heading.
func isHeadingName(block string) bool {
	if block == "" || headingLabelRE.MatchString(block) || articleStartRE.MatchString(block) {
		return false
	}
	hasLetter := false
	for _, r := range block {
		if unicode.IsLetter(r) {
			hasLetter = true
			if !unicode.IsUpper(r) {
				return false
			}
		}
	}
	if !hasLetter {
		return false
	}
	content, _ := stripNotes(block)
	return content != ""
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
		found = append(found, normalizeSpace(match))
		return ""
	})
	cleaned = malformedRevocationRE.ReplaceAllStringFunc(cleaned, func(match string) string {
		found = append(found, normalizeSpace(match))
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

// fullyVetoedOrRevoked reports whether the complete article body consists only
// of a veto/revocation marker and punctuation after annotations were removed.
// A bare (Revogado) is itself an annotation, so punctuation-only content plus a
// revocation note also means the whole article was revoked.
func fullyVetoedOrRevoked(content string, notes []string) bool {
	marker := contentMarker(content)
	switch strings.ToLower(marker) {
	case "vetado", "revogado", "revogados":
		return true
	}
	if marker != "" {
		return false
	}
	for _, note := range notes {
		if strings.HasPrefix(strings.ToLower(note), "(revogad") {
			return true
		}
	}
	return false
}

func contentMarker(content string) string {
	return strings.TrimFunc(content, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r)
	})
}

func isVetoOnly(content string) bool {
	return strings.EqualFold(contentMarker(content), "vetado")
}

// isUnlabeledSubheading recognizes short title-case or uppercase source labels
// such as "Violência política" and "DISPOSIÇÕES FINAIS". Sentence punctuation and
// provision labels keep operative blocks out of this exception.
func isUnlabeledSubheading(content string) bool {
	if strings.HasSuffix(content, ".") || strings.HasSuffix(content, "!") ||
		strings.HasSuffix(content, "?") || strings.HasSuffix(content, ":") ||
		strings.HasSuffix(content, ";") {
		return false
	}
	words := strings.Fields(content)
	if len(words) == 0 || len(words) > 8 {
		return false
	}
	allUpper := true
	for i, word := range words {
		upper := false
		for _, r := range word {
			upper = unicode.IsUpper(r)
			break
		}
		if i == 0 && !upper {
			return false
		}
		if !upper {
			allUpper = false
		}
	}
	return allUpper || len(words) <= 2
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
	return strings.Join(notes, "\n")
}

func duplicateArticles(articles []Article, slug string) error {
	seen := make(map[string]struct{}, len(articles))
	duplicates := make([]string, 0)
	listed := make(map[string]struct{})
	for _, article := range articles {
		if _, ok := seen[article.Article]; ok {
			if _, ok := listed[article.Article]; !ok {
				duplicates = append(duplicates, article.Article)
				listed[article.Article] = struct{}{}
			}
			continue
		}
		seen[article.Article] = struct{}{}
	}
	if len(duplicates) == 0 {
		return nil
	}
	return fmt.Errorf("duplicate (article, part) keys in %s: %s (part 0)", slug, strings.Join(duplicates, ", "))
}

func articleSourceURL(lawURL, sourceLabel, content, anchor string) string {
	base := strings.SplitN(lawURL, "#", 2)[0]
	if anchor != "" {
		return base + "#" + url.PathEscape(anchor)
	}
	return base + "#~:text=" + url.PathEscape(sourceArticleFragment(sourceLabel, content))
}

// sourceArticleLabel keeps the rendered spelling and punctuation (for example
// Art. 1.000 or Art. 7º) for browser text matching, while Article.Article stays canonical.
func sourceArticleLabel(block string, prefixLen int) string {
	return strings.TrimSpace(block[:prefixLen])
}

// sourceArticleFragment includes a short caput prefix because bare labels such
// as "Art. 49" can be repeated or fail to scroll reliably in Chromium.
func sourceArticleFragment(sourceLabel, content string) string {
	words := make([]string, 0, 6)
	for _, word := range strings.Fields(content) {
		if strings.TrimFunc(word, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }) == "" {
			continue
		}
		words = append(words, word)
		if len(words) == 6 {
			break
		}
	}
	if len(words) == 0 {
		return sourceLabel
	}
	return sourceLabel + " " + strings.Join(words, " ")
}

// articleAnchor prefers the source's article-specific name when a block has
// several aliases, then falls back to the first real anchor in that block.
func articleAnchor(anchors []string, number, suffix string, adct bool) string {
	available := make([]string, 0, len(anchors))
	for _, anchor := range anchors {
		if anchor = strings.TrimSpace(anchor); anchor != "" {
			available = append(available, anchor)
		}
	}
	n := strings.ReplaceAll(number, ".", "")
	letter := strings.ToLower(suffix)
	candidates := []string{"art" + n + letter}
	if adct {
		candidates = []string{
			"art" + n + letter + "adct",
			"art" + n + "adct",
			"adctart" + n + letter,
			"sadctart" + n + letter,
			n + letter + "adct",
		}
	}
	for _, candidate := range candidates {
		for _, anchor := range available {
			if strings.EqualFold(strings.TrimRight(anchor, "."), candidate) {
				return anchor
			}
		}
	}
	if len(available) > 0 {
		return available[0]
	}
	return ""
}
