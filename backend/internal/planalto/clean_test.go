package planalto

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

var expectedFixtureBlocks = []string{
	"Art. 1º A proteção do consumidor.",
	"Parte válida final.",
	"Primeira linha segunda linha.",
	"Tabela de vigência permanece.",
	"Último bloco.",
}

func TestDecodeWindows1252Fixture(t *testing.T) {
	raw := readFixture(t)
	if !bytes.Contains(raw, []byte{0xe7, 0xe3, 0x6f}) {
		t.Fatal("fixture does not contain the Windows-1252 bytes for 'ção' (E7 E3 6F)")
	}

	decoded, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if !utf8.ValidString(decoded) {
		t.Fatal("Decode() returned invalid UTF-8")
	}
	for _, want := range []string{"Art. 1º", "proteção", "Tabela de vigência", "Último bloco"} {
		if !strings.Contains(decoded, want) {
			t.Errorf("Decode() output does not contain %q", want)
		}
	}
}

func TestBlocksWindows1252Fixture(t *testing.T) {
	blocks, err := Blocks(decodeFixture(t))
	if err != nil {
		t.Fatalf("Blocks() error = %v", err)
	}
	if !reflect.DeepEqual(blocks, expectedFixtureBlocks) {
		t.Fatalf("Blocks() = %#v, want %#v", blocks, expectedFixtureBlocks)
	}

	joined := strings.Join(blocks, "\n")
	for _, removed := range []string{
		"CABEÇALHO_REMOVIDO",
		"REVOGADO_STRIKE",
		"REVOGADO_S",
		"REVOGADO_DEL",
		"REVOGADO_STYLE",
		"CONTEUDO_SCRIPT",
		"CONTEUDO_IMAGEM",
	} {
		if strings.Contains(joined, removed) {
			t.Errorf("Blocks() output still contains removed text %q", removed)
		}
	}
	for i, block := range blocks {
		if strings.Contains(block, "\u00a0") {
			t.Errorf("block %d still contains NBSP: %q", i, block)
		}
		if normalized := strings.Join(strings.Fields(block), " "); normalized != block {
			t.Errorf("block %d is not normalized: %q", i, block)
		}
	}
}

func TestCleanTextMatchesBlocks(t *testing.T) {
	html := decodeFixture(t)
	blocks, err := Blocks(html)
	if err != nil {
		t.Fatalf("Blocks() error = %v", err)
	}
	cleaned, err := CleanText(html)
	if err != nil {
		t.Fatalf("CleanText() error = %v", err)
	}
	want := strings.Join(expectedFixtureBlocks, "\n")
	if cleaned != want || !reflect.DeepEqual(blocks, expectedFixtureBlocks) {
		t.Fatalf("CleanText() = %q, blocks = %#v, want %q", cleaned, blocks, want)
	}
}

func readFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "decode_clean.htm"))
	if err != nil {
		t.Fatalf("read decode/clean fixture: %v", err)
	}
	return raw
}

func decodeFixture(t *testing.T) string {
	t.Helper()
	decoded, err := Decode(readFixture(t))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	return decoded
}
