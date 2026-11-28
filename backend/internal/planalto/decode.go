package planalto

import (
	"fmt"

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
