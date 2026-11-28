package lawref

import "testing"

func TestNormalizeArticle(t *testing.T) {
	tests := []struct {
		name  string
		label string
		want  string
	}{
		{name: "ordinal", label: "Art. 1º", want: "Art. 1"},
		{name: "letter o ordinal", label: "Art. 1o", want: "Art. 1"},
		{name: "degree ordinal", label: "Art. 1°", want: "Art. 1"},
		{name: "trailing period", label: "Art. 10.", want: "Art. 10"},
		{name: "thousands", label: "Art. 1.000", want: "Art. 1000"},
		{name: "suffixed", label: "Art. 7º-A", want: "Art. 7-A"},
		{name: "lowercase art", label: "art. 7", want: "Art. 7"},
		{name: "artigo", label: "artigo 49", want: "Art. 49"},
		{name: "lowercase suffix", label: "art. 59-a", want: "Art. 59-A"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeArticle(tt.label); got != tt.want {
				t.Errorf("NormalizeArticle(%q) = %q, want %q", tt.label, got, tt.want)
			}
		})
	}
}

func TestArticleNumber(t *testing.T) {
	tests := []struct {
		name      string
		canonical string
		want      int
		suffix    string
	}{
		{name: "single digit", canonical: "Art. 1", want: 1},
		{name: "two digits", canonical: "Art. 10", want: 10},
		{name: "thousands", canonical: "Art. 1000", want: 1000},
		{name: "four digits", canonical: "Art. 2046", want: 2046},
		{name: "single letter suffix", canonical: "Art. 7-A", want: 7, suffix: "A"},
		{name: "later letter suffix", canonical: "Art. 59-A", want: 59, suffix: "A"},
		{name: "multi letter suffix", canonical: "Art. 97-ADCT", want: 97, suffix: "ADCT"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, suffix := ArticleNumber(tt.canonical)
			if got != tt.want || suffix != tt.suffix {
				t.Errorf("ArticleNumber(%q) = (%d, %q), want (%d, %q)", tt.canonical, got, suffix, tt.want, tt.suffix)
			}
		})
	}
}
