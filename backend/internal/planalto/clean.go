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

// Blocks strips Planalto-specific markup from decoded HTML and returns one
// normalized block per <p> element, in document order. Revoked text
// (strike/s/del/line-through), the header table, scripts and images are removed.
// Empty blocks are discarded.
func Blocks(html string) ([]string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("parse Planalto HTML: %w", err)
	}

	removeRevoked(doc)
	removeHeader(doc)
	doc.Find("script, img").Remove()

	// A <br> inside a block separates words, not blocks: turn it into a space
	// so that only the newline between blocks survives normalization.
	doc.Find("br").Each(func(_ int, br *goquery.Selection) {
		br.ReplaceWithHtml(" ")
	})

	blocks := make([]string, 0)
	doc.Find("p").Each(func(_ int, p *goquery.Selection) {
		if block := normalizeSpace(p.Text()); block != "" {
			blocks = append(blocks, block)
		}
	})
	return blocks, nil
}

// CleanText preserves the legacy newline-joined representation used by Parse.
// New callers should use Blocks to keep block boundaries explicit.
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
