// Package planalto fetches and parses the consolidated law texts published on Planalto.
package planalto

import (
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Law is one entry of laws.yaml: its identity, the name used in citations and
// the official URL of its consolidated text.
type Law struct {
	Slug      string `yaml:"slug"`
	Title     string `yaml:"title"`
	ShortName string `yaml:"short_name"`
	URL       string `yaml:"url"`
}

// LoadCatalog reads the law catalog at path and validates every entry. Every
// required field must be non-empty (whitespace-only counts as empty) and slugs
// must be unique. Values are returned as written in the file.
func LoadCatalog(path string) ([]Law, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read law catalog %s: %w", path, err)
	}
	var laws []Law
	if err := yaml.Unmarshal(data, &laws); err != nil {
		return nil, fmt.Errorf("parse law catalog %s: %w", path, err)
	}

	seen := make(map[string]struct{}, len(laws))
	for i, law := range laws {
		for _, field := range []struct{ name, value string }{
			{"slug", law.Slug},
			{"title", law.Title},
			{"short_name", law.ShortName},
			{"url", law.URL},
		} {
			if strings.TrimSpace(field.value) == "" {
				return nil, fmt.Errorf("law %d (%q): %s is empty", i, law.Slug, field.name)
			}
		}
		if _, ok := seen[law.Slug]; ok {
			return nil, fmt.Errorf("duplicate law slug %q", law.Slug)
		}
		seen[law.Slug] = struct{}{}
	}
	return laws, nil
}
