package planalto

import (
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/encoding/charmap"
)

// Decode converts the raw bytes of a Planalto page from Windows-1252 to UTF-8.
// Planalto serves these pages without a charset declaration, so the encoding
// must be applied explicitly before the HTML is parsed.
func Decode(data []byte) (string, error) {
	decoded, err := charmap.Windows1252.NewDecoder().Bytes(data)
	if err != nil {
		return "", fmt.Errorf("decode Windows-1252: %w", err)
	}
	return string(decoded), nil
}

// Block is one normalized <p> element, plus the CLT's terminal ANEXO heading.
// Anchors contains the real name/id anchors found in that block, in document
// order, so the parser can build article-specific source links without exposing
// HTML to legal-text consumers.
type Block struct {
	Text    string
	Anchors []string
}

// Blocks strips Planalto-specific markup from decoded HTML and returns one
// normalized block per <p> element, in document order, plus a terminal ANEXO
// heading when present. Revoked text (strike/s/del/line-through), the header
// table, scripts and images are removed. Empty blocks are discarded.
func Blocks(html string) ([]string, error) {
	blocks, err := BlocksWithAnchors(html)
	if err != nil {
		return nil, err
	}
	texts := make([]string, len(blocks))
	for i, block := range blocks {
		texts[i] = block.Text
	}
	return texts, nil
}

// BlocksWithAnchors is Blocks with the source anchors retained. Anchor metadata
// is collected before revoked markup is removed because some Planalto pages put
// an otherwise empty article anchor inside a line-through span.
func BlocksWithAnchors(html string) ([]Block, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("parse Planalto HTML: %w", err)
	}

	anchorsByNode := make(map[any][]string)
	doc.Find("p, h5").Each(func(_ int, block *goquery.Selection) {
		if isContentBlock(block) {
			anchorsByNode[block.Get(0)] = blockAnchors(block)
		}
	})

	removeRevoked(doc)
	removeHeader(doc)
	doc.Find("script, img").Remove()

	// A <br> inside a block separates words, not blocks: turn it into a space
	// so that only the newline between blocks survives normalization.
	doc.Find("br").Each(func(_ int, br *goquery.Selection) {
		br.ReplaceWithHtml(" ")
	})

	blocks := make([]Block, 0)
	doc.Find("p, h5").Each(func(_ int, p *goquery.Selection) {
		if !isContentBlock(p) {
			return
		}
		if block := normalizeSpace(p.Text()); block != "" {
			blocks = append(blocks, Block{Text: block, Anchors: anchorsByNode[p.Get(0)]})
		}
	})
	return blocks, nil
}

// isContentBlock keeps ordinary paragraphs and surfaces only the CLT annex
// heading, which is an <h5> rather than a <p> in the cached Planalto HTML.
func isContentBlock(selection *goquery.Selection) bool {
	if selection.Get(0).Data != "h5" {
		return true
	}
	for _, anchor := range blockAnchors(selection) {
		if strings.EqualFold(anchor, "anexo") {
			return true
		}
	}
	return strings.HasPrefix(strings.ToUpper(normalizeSpace(selection.Text())), "ANEXO")
}

func blockAnchors(p *goquery.Selection) []string {
	var anchors []string
	p.Find("a[name], a[id]").Each(func(_ int, anchor *goquery.Selection) {
		name, ok := anchor.Attr("name")
		if !ok {
			name, _ = anchor.Attr("id")
		}
		if name = strings.TrimSpace(name); name != "" {
			duplicate := false
			for _, existing := range anchors {
				if existing == name {
					duplicate = true
					break
				}
			}
			if !duplicate {
				anchors = append(anchors, name)
			}
		}
	})
	return anchors
}

// CleanText preserves the legacy newline-joined representation as a
// compatibility view. New callers should use Blocks to keep block boundaries
// explicit, or BlocksWithAnchors when source-link metadata is needed.
func CleanText(html string) (string, error) {
	blocks, err := Blocks(html)
	if err != nil {
		return "", err
	}
	return strings.Join(blocks, "\n"), nil
}

// removeRevoked deletes whole subtrees whose text was revoked by the legislator.
func removeRevoked(doc *goquery.Document) {
	doc.Find("strike, s, del").Remove()
	doc.Find("*").Each(func(_ int, el *goquery.Selection) {
		style, ok := el.Attr("style")
		if ok && strings.Contains(strings.ToLower(style), "line-through") {
			el.Remove()
		}
	})
}

// removeHeader deletes the "Presidência da República / Casa Civil" table at the
// top of Planalto pages. Other tables (for example the law's "Vigência" table)
// are left alone: the phrase must be accompanied by Casa Civil or by a brasão
// image before a table is considered a header.
func removeHeader(doc *goquery.Document) {
	doc.Find("table").Each(func(_ int, table *goquery.Selection) {
		text := normalizeSpace(table.Text())
		lower := strings.ToLower(text)
		if !strings.Contains(lower, "presidência da república") {
			return
		}
		if strings.Contains(lower, "casa civil") || hasBrasao(table) {
			table.Remove()
		}
	})
}

func hasBrasao(table *goquery.Selection) bool {
	found := false
	table.Find("img").Each(func(_ int, img *goquery.Selection) {
		src, _ := img.Attr("src")
		if strings.Contains(strings.ToLower(src), "bras") {
			found = true
		}
	})
	return found
}

// normalizeSpace collapses all runs of whitespace (including NBSP) into a
// single plain space and trims the result.
func normalizeSpace(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.Join(strings.Fields(s), " ")
}
