package planalto

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadLaws(t *testing.T) {
	laws, err := LoadLaws(filepath.Join("testdata", "laws.yaml"))
	if err != nil {
		t.Fatalf("LoadLaws() error = %v", err)
	}

	want := []Law{{
		Slug:      "cf",
		Title:     "Constituição Federal de 1988",
		ShortName: "CF",
		URL:       "https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm",
		Aliases:   []string{"constituição", "constituição federal"},
	}}
	if !reflect.DeepEqual(laws, want) {
		t.Fatalf("LoadLaws() = %#v, want %#v", laws, want)
	}
}

func TestLoadLawsRejectsDuplicateSlug(t *testing.T) {
	path := writeLawsFile(t, `
- slug: "cf"
  title: "Constituição Federal de 1988"
  short_name: "CF"
  url: "https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm"
  aliases: ["constituição"]
- slug: "cf"
  title: "Outra lei"
  short_name: "CF"
  url: "https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm"
  aliases: ["constituição federal"]
`)

	_, err := LoadLaws(path)
	if err == nil || !strings.Contains(err.Error(), `duplicate law slug "cf"`) {
		t.Fatalf("LoadLaws() error = %v, want duplicate slug error", err)
	}
}

func TestLoadLawsRejectsEmptyRequiredFields(t *testing.T) {
	const validLaw = `slug: "cf"
  title: "Constituição Federal de 1988"
  short_name: "CF"
  url: "https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm"
  aliases: ["constituição"]
`

	tests := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "empty slug",
			old:  `slug: "cf"`,
			new:  `slug: ""`,
			want: "slug is empty",
		},
		{
			name: "whitespace slug",
			old:  `slug: "cf"`,
			new:  `slug: " \t "`,
			want: "slug is empty",
		},
		{
			name: "empty title",
			old:  `title: "Constituição Federal de 1988"`,
			new:  `title: ""`,
			want: "title is empty",
		},
		{
			name: "whitespace short name",
			old:  `short_name: "CF"`,
			new:  `short_name: "   "`,
			want: "short_name is empty",
		},
		{
			name: "missing URL",
			old:  "  url: \"https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm\"\n",
			new:  "",
			want: "url is empty",
		},
		{
			name: "whitespace URL",
			old:  `url: "https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm"`,
			new:  `url: " \t "`,
			want: "url is empty",
		},
		{
			name: "missing aliases",
			old:  "  aliases: [\"constituição\"]\n",
			new:  "",
			want: "aliases is empty",
		},
		{
			name: "empty aliases",
			old:  `aliases: ["constituição"]`,
			new:  `aliases: []`,
			want: "aliases is empty",
		},
		{
			name: "whitespace alias",
			old:  `aliases: ["constituição"]`,
			new:  `aliases: [" \t "]`,
			want: "aliases[0] is empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(validLaw, tt.old) {
				t.Fatalf("test fixture does not contain %q", tt.old)
			}
			contents := "- " + strings.Replace(validLaw, tt.old, tt.new, 1)
			path := writeLawsFile(t, contents)

			_, err := LoadLaws(path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadLaws() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestLoadLawsRejectsInvalidYAML(t *testing.T) {
	path := writeLawsFile(t, "- slug: [")

	_, err := LoadLaws(path)
	if err == nil || !strings.Contains(err.Error(), "parse law catalog") {
		t.Fatalf("LoadLaws() error = %v, want YAML parse error", err)
	}
}

func TestLoadLawsMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.yaml")

	_, err := LoadLaws(path)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadLaws() error = %v, want os.ErrNotExist", err)
	}
}

func TestRepositoryCatalog(t *testing.T) {
	laws, err := LoadLaws(filepath.Join("..", "..", "data", "laws.yaml"))
	if err != nil {
		t.Fatalf("LoadLaws(repository catalog) error = %v", err)
	}

	type expectedLaw struct {
		title     string
		shortName string
		url       string
	}
	want := map[string]expectedLaw{
		"cf": {
			title:     "Constituição Federal de 1988",
			shortName: "CF",
			url:       "https://www.planalto.gov.br/ccivil_03/constituicao/constituicao.htm",
		},
		"cdc": {
			title:     "Código de Defesa do Consumidor (Lei 8.078/1990)",
			shortName: "CDC",
			url:       "https://www.planalto.gov.br/ccivil_03/leis/l8078compilado.htm",
		},
		"clt": {
			title:     "CLT (Decreto-Lei 5.452/1943)",
			shortName: "CLT",
			url:       "https://www.planalto.gov.br/ccivil_03/decreto-lei/del5452compilado.htm",
		},
		"cc": {
			title:     "Código Civil (Lei 10.406/2002)",
			shortName: "CC",
			url:       "https://www.planalto.gov.br/ccivil_03/leis/2002/l10406compilada.htm",
		},
		"cp": {
			title:     "Código Penal (Decreto-Lei 2.848/1940)",
			shortName: "CP",
			url:       "https://www.planalto.gov.br/ccivil_03/decreto-lei/del2848compilado.htm",
		},
		"lgpd": {
			title:     "LGPD (Lei 13.709/2018)",
			shortName: "LGPD",
			url:       "https://www.planalto.gov.br/ccivil_03/_ato2015-2018/2018/lei/l13709.htm",
		},
		"eca": {
			title:     "ECA (Lei 8.069/1990)",
			shortName: "ECA",
			url:       "https://www.planalto.gov.br/ccivil_03/leis/l8069compilado.htm",
		},
		"inquilinato": {
			title:     "Lei do Inquilinato (Lei 8.245/1991)",
			shortName: "Lei do Inquilinato",
			url:       "https://www.planalto.gov.br/ccivil_03/leis/l8245compilado.htm",
		},
	}

	if len(laws) != len(want) {
		t.Fatalf("repository catalog has %d laws, want %d", len(laws), len(want))
	}
	for _, law := range laws {
		expected, ok := want[law.Slug]
		if !ok {
			t.Errorf("unexpected law slug %q", law.Slug)
			continue
		}
		if law.Title != expected.title {
			t.Errorf("law %q title = %q, want %q", law.Slug, law.Title, expected.title)
		}
		if law.ShortName != expected.shortName {
			t.Errorf("law %q short_name = %q, want %q", law.Slug, law.ShortName, expected.shortName)
		}
		if law.URL != expected.url {
			t.Errorf("law %q URL = %q, want %q", law.Slug, law.URL, expected.url)
		}
		if len(law.Aliases) == 0 {
			t.Errorf("law %q has no aliases", law.Slug)
		}
		for _, alias := range law.Aliases {
			if strings.TrimSpace(alias) == "" {
				t.Errorf("law %q has an empty alias", law.Slug)
			}
			if alias != strings.ToLower(alias) {
				t.Errorf("law %q alias %q is not lowercase", law.Slug, alias)
			}
		}
	}
}

func writeLawsFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "laws.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write laws fixture: %v", err)
	}
	return path
}
