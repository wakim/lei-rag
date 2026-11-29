package planalto

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseCDCArt49ContentAndPath(t *testing.T) {
	articles := parseFixture(t, "cdc_art_49.htm", "cdc")
	article := requireArticle(t, articles, "Art. 49")

	wantPath := "Capítulo VI — Da Proteção Contratual > Seção I — Disposições Gerais"
	if article.Path != wantPath {
		t.Errorf("Art. 49 path = %q, want %q", article.Path, wantPath)
	}
	wantContent := "O consumidor pode desistir do contrato, no prazo de 7 dias a contar de sua " +
		"assinatura ou do ato de recebimento do produto ou serviço, sempre que a contratação de " +
		"fornecimento de produtos e serviços ocorrer fora do estabelecimento comercial, " +
		"especialmente por telefone ou a domicílio.\n" +
		"Parágrafo único. Se o consumidor exercitar o direito de arrependimento previsto neste " +
		"artigo, os valores eventualmente pagos, a qualquer título, durante o prazo de reflexão, " +
		"serão devolvidos, de imediato, monetariamente atualizados."
	if article.Content != wantContent {
		t.Errorf("Art. 49 content =\n%s\nwant:\n%s", article.Content, wantContent)
	}
	if article.Ordinal != 3 {
		t.Errorf("Art. 49 ordinal = %d, want 3", article.Ordinal)
	}
}

func TestParseHierarchyClearsLowerLevelsAndAcceptsNextBlockName(t *testing.T) {
	cdc49 := fixtureBlocks(t, "cdc_art_49.htm")
	cdcEarly := fixtureBlocks(t, "cdc_arts_1_7.htm")
	chapterVI := blockStarting(t, cdc49, "CAPÍTULO VI")
	label, _, found := strings.Cut(chapterVI, "Da Proteção Contratual")
	if !found {
		t.Fatal("CDC fixture does not contain the real Chapter VI name")
	}
	chapterIII := blockStarting(t, cdcEarly, "CAPÍTULO III")
	blocks := []string{
		strings.TrimSpace(label),
		strings.ToUpper(strings.TrimSpace(chapterVI[len(label):])),
		blockStarting(t, cdc49, "SEÇÃO I"),
		blockStarting(t, cdc49, "Art. 49."),
		chapterIII,
		blockStarting(t, cdcEarly, "Art. 6º"),
	}

	if !isHeadingName(blocks[1]) {
		t.Fatalf("real uppercase heading name %q was rejected", blocks[1])
	}
	articles, err := Parse(blocks, fixtureLaw(t, "cdc"))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	article49 := requireArticle(t, articles, "Art. 49")
	want49 := "Capítulo VI — DA PROTEÇÃO CONTRATUAL > Seção I — Disposições Gerais"
	if article49.Path != want49 {
		t.Errorf("Art. 49 path = %q, want %q", article49.Path, want49)
	}
	article6 := requireArticle(t, articles, "Art. 6")
	want6 := "Capítulo III — Dos Direitos Básicos do Consumidor"
	if article6.Path != want6 {
		t.Errorf("Art. 6 path = %q, want %q; lower levels were not cleared", article6.Path, want6)
	}
}

func TestParseSuffixedAndThousandsArticleIDs(t *testing.T) {
	clt := parseFixture(t, "clt_art_59_a.htm", "clt")
	requireArticle(t, clt, "Art. 59-A")

	cc := parseFixture(t, "cc_art_1000.htm", "cc")
	requireArticle(t, cc, "Art. 1000")
	for _, article := range cc {
		if article.Article == "Art. 1" {
			t.Fatal("Art. 1.000 was incorrectly parsed as Art. 1")
		}
	}
}

func TestParseExcludesCLTEnactingDecreePreamble(t *testing.T) {
	blocks := fixtureBlocks(t, "clt_preamble.htm")
	articles, err := Parse(blocks, fixtureLaw(t, "clt"))
	if err != nil {
		t.Fatalf("Parse(preamble) error = %v", err)
	}
	if len(articles) != 0 {
		t.Fatalf("Parse(preamble) returned non-CLT articles: %#v", articles)
	}

	body := blockStarting(t, fixtureBlocks(t, "clt_art_59_a.htm"), "Art. 59.")
	articles, err = Parse(append(blocks, body), fixtureLaw(t, "clt"))
	if err != nil {
		t.Fatalf("Parse(CLT body) error = %v", err)
	}
	if len(articles) != 1 || articles[0].Article != "Art. 59" {
		t.Fatalf("Parse(CLT body) = %#v, want only canonical Art. 59", articles)
	}
}

func TestParseParagraphUniqueStaysInsideArticle(t *testing.T) {
	for _, test := range []struct {
		fixture string
		slug    string
		article string
	}{
		{fixture: "cdc_art_49.htm", slug: "cdc", article: "Art. 49"},
		{fixture: "clt_art_59_a.htm", slug: "clt", article: "Art. 59-A"},
	} {
		t.Run(test.article, func(t *testing.T) {
			article := requireArticle(t, parseFixture(t, test.fixture, test.slug), test.article)
			if !strings.Contains(article.Content, "\nParágrafo único.") {
				t.Errorf("%s content does not contain its Parágrafo único:\n%s", test.article, article.Content)
			}
		})
	}
}

func TestParseIncisosAndAlineasStayInsideArticle(t *testing.T) {
	article := requireArticle(t, parseFixture(t, "cdc_arts_1_7.htm", "cdc"), "Art. 4")
	for _, marker := range []string{"\nI -", "\nII -", "\na)", "\nb)", "\nc)", "\nd)"} {
		if !strings.Contains(article.Content, marker) {
			t.Errorf("Art. 4 content does not contain %q", marker)
		}
	}
}

func TestParseNotesExtractedAndRemovedFromContent(t *testing.T) {
	article := requireArticle(t, parseFixture(t, "clt_art_59_a.htm", "clt"), "Art. 59-A")
	wantNotes := "(Incluído pela Lei nº 13.467, de 2017)\n(Vigência)"
	if article.Notes != wantNotes {
		t.Errorf("Art. 59-A notes = %q, want %q", article.Notes, wantNotes)
	}
	for _, removed := range []string{"Incluído", "Vigência"} {
		if strings.Contains(article.Content, removed) {
			t.Errorf("Art. 59-A content still contains annotation %q", removed)
		}
	}
}

func TestParseDropsVetoedAndRevokedArticles(t *testing.T) {
	for _, test := range []struct {
		fixture string
		slug    string
	}{
		{fixture: "cdc_art_54_e.htm", slug: "cdc"},
		{fixture: "clt_art_235_h.htm", slug: "clt"},
	} {
		t.Run(test.fixture, func(t *testing.T) {
			articles := parseFixture(t, test.fixture, test.slug)
			if len(articles) != 0 {
				t.Fatalf("Parse() returned %d articles, want 0: %#v", len(articles), articles)
			}
			blocks, err := BlocksWithAnchors(decodePlanaltoFixture(t, test.fixture))
			if err != nil {
				t.Fatalf("BlocksWithAnchors() error = %v", err)
			}
			_, stats, err := ParseWithAnchorsStats(blocks, fixtureLaw(t, test.slug))
			if err != nil {
				t.Fatalf("ParseWithAnchorsStats() error = %v", err)
			}
			if stats.Dropped != 1 {
				t.Errorf("dropped = %d, want 1", stats.Dropped)
			}
		})
	}
}

func TestParseQuotedBlockIsNotNewArticle(t *testing.T) {
	articles := parseFixture(t, "cdc_art_110_quoted.htm", "cdc")
	if len(articles) != 1 {
		t.Fatalf("Parse() returned %d articles, want 1", len(articles))
	}
	article := requireArticle(t, articles, "Art. 110")
	if !strings.Contains(article.Content, `"IV - a qualquer outro interesse difuso ou coletivo".`) {
		t.Errorf("quoted block is missing from Art. 110 content:\n%s", article.Content)
	}
}

func TestParseKeepsCFADCTArticlesWithSuffix(t *testing.T) {
	articles := parseFixture(t, "cf_arts_249_250_adct_1.htm", "cf")
	var ids []string
	for _, article := range articles {
		ids = append(ids, article.Article)
	}
	want := []string{"Art. 249", "Art. 250", "Art. 1-ADCT"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("article ids = %#v, want %#v", ids, want)
	}
	adct := requireArticle(t, articles, "Art. 1-ADCT")
	if adct.Path != "Ato das Disposições Constitucionais Transitórias" {
		t.Errorf("ADCT path = %q", adct.Path)
	}
	if adct.Ordinal != 2 {
		t.Errorf("ADCT ordinal = %d, want 2", adct.Ordinal)
	}
}

func TestParseDuplicateArticleIDsReturnError(t *testing.T) {
	blocks := fixtureBlocks(t, "cdc_art_49.htm")
	opening := blockStarting(t, blocks, "Art. 49.")
	blocks = append(blocks, opening)

	_, err := Parse(blocks, fixtureLaw(t, "cdc"))
	if err == nil {
		t.Fatal("Parse() error = nil, want duplicate article error")
	}
	if !strings.Contains(err.Error(), "duplicate (article, part)") || !strings.Contains(err.Error(), "Art. 49") {
		t.Fatalf("Parse() error = %q, want duplicate Art. 49", err)
	}
}

func TestParseNormalizesBlocksBeforeMatching(t *testing.T) {
	opening := blockStarting(t, fixtureBlocks(t, "cdc_art_49.htm"), "Art. 49.")
	messy := "\u00a0\t" + strings.Replace(opening, "Art. 49.", "Art.\u00a049.\u00a0", 1) + "  "
	articles, err := Parse([]string{messy}, fixtureLaw(t, "cdc"))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	requireArticle(t, articles, "Art. 49")
}

func TestParseSourceURLsUseRealAnchorsOrTextFragments(t *testing.T) {
	for _, test := range []struct {
		fixture string
		slug    string
		article string
		wantURL string
	}{
		{
			fixture: "lgpd_art_7.htm", slug: "lgpd", article: "Art. 7",
			wantURL: "https://www.planalto.gov.br/ccivil_03/_ato2015-2018/2018/lei/l13709.htm#art7",
		},
		{
			fixture: "clt_art_59_a.htm", slug: "clt", article: "Art. 59-A",
			wantURL: "https://www.planalto.gov.br/ccivil_03/decreto-lei/del5452compilado.htm#art59a",
		},
		{
			fixture: "cf_arts_249_250_adct_1.htm", slug: "cf", article: "Art. 1-ADCT",
			wantURL: "https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm#art1adct",
		},
		{
			fixture: "cdc_art_49.htm", slug: "cdc", article: "Art. 49",
			wantURL: "https://www.planalto.gov.br/ccivil_03/leis/l8078compilado.htm#~:text=Art.%2049",
		},
		{
			fixture: "cc_art_1000.htm", slug: "cc", article: "Art. 1000",
			wantURL: "https://www.planalto.gov.br/ccivil_03/leis/2002/l10406compilada.htm#~:text=Art.%201.000",
		},
	} {
		t.Run(test.article, func(t *testing.T) {
			law := fixtureLaw(t, test.slug)
			blocks, err := BlocksWithAnchors(decodePlanaltoFixture(t, test.fixture))
			if err != nil {
				t.Fatalf("BlocksWithAnchors() error = %v", err)
			}
			articles, err := ParseWithAnchors(blocks, law)
			if err != nil {
				t.Fatalf("ParseWithAnchors() error = %v", err)
			}
			article := requireArticle(t, articles, test.article)
			if article.SourceURL != test.wantURL {
				t.Errorf("SourceURL = %q, want %q", article.SourceURL, test.wantURL)
			}
		})
	}
}

func TestParseTextOnlyContractUsesFragmentEvenWhenFixtureHasAnchor(t *testing.T) {
	blocks := fixtureBlocks(t, "lgpd_art_7.htm")
	articles, err := Parse(blocks, fixtureLaw(t, "lgpd"))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	article := requireArticle(t, articles, "Art. 7")
	want := "https://www.planalto.gov.br/ccivil_03/_ato2015-2018/2018/lei/l13709.htm#~:text=Art.%207%C2%BA"
	if article.SourceURL != want {
		t.Errorf("text-only SourceURL = %q, want %q", article.SourceURL, want)
	}
}

func parseFixture(t *testing.T, fixture, slug string) []Article {
	t.Helper()
	blocks, err := Blocks(decodePlanaltoFixture(t, fixture))
	if err != nil {
		t.Fatalf("Blocks(%s) error = %v", fixture, err)
	}
	articles, err := Parse(blocks, fixtureLaw(t, slug))
	if err != nil {
		t.Fatalf("Parse(%s) error = %v", fixture, err)
	}
	return articles
}

func fixtureBlocks(t *testing.T, fixture string) []string {
	t.Helper()
	blocks, err := Blocks(decodePlanaltoFixture(t, fixture))
	if err != nil {
		t.Fatalf("Blocks(%s) error = %v", fixture, err)
	}
	return blocks
}

func decodePlanaltoFixture(t *testing.T, fixture string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatalf("read fixture %s: %v", fixture, err)
	}
	decoded, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode(%s) error = %v", fixture, err)
	}
	return decoded
}

func fixtureLaw(t *testing.T, slug string) Law {
	t.Helper()
	laws, err := LoadLaws(filepath.Join("..", "..", "data", "laws.yaml"))
	if err != nil {
		t.Fatalf("LoadLaws() error = %v", err)
	}
	for _, law := range laws {
		if law.Slug == slug {
			return law
		}
	}
	t.Fatalf("law %q not found", slug)
	return Law{}
}

func requireArticle(t *testing.T, articles []Article, id string) Article {
	t.Helper()
	for _, article := range articles {
		if article.Article == id {
			return article
		}
	}
	t.Fatalf("article %q not found in %#v", id, articles)
	return Article{}
}

func blockStarting(t *testing.T, blocks []string, prefix string) string {
	t.Helper()
	for _, block := range blocks {
		if strings.HasPrefix(block, prefix) {
			return block
		}
	}
	t.Fatalf("block starting with %q not found", prefix)
	return ""
}
