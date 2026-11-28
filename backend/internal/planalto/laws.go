// Package planalto fetches and parses the consolidated law texts published on Planalto.
package planalto

import (
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Law is one entry of laws.yaml: its identity, citation name, official URL and
// the lowercase names used to recognize it in questions.
type Law struct {
	Slug      string   `yaml:"slug"`
	Title     string   `yaml:"title"`
	ShortName string   `yaml:"short_name"`
	URL       string   `yaml:"url"`
	Aliases   []string `yaml:"aliases"`
}

// LoadLaws reads the law catalog at path and validates every entry. Every
// required field must be non-empty (whitespace-only counts as empty) and slugs
// must be unique. Values are returned as written in the file.
func LoadLaws(path string) ([]Law, error) {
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
				return nil, fmt.Errorf("law %d (%q): %s is empty", i+1, law.Slug, field.name)
			}
		}
		if len(law.Aliases) == 0 {
			return nil, fmt.Errorf("law %d (%q): aliases is empty", i+1, law.Slug)
		}
		for j, alias := range law.Aliases {
			if strings.TrimSpace(alias) == "" {
				return nil, fmt.Errorf("law %d (%q): aliases[%d] is empty", i+1, law.Slug, j)
			}
		}
		if _, ok := seen[law.Slug]; ok {
			return nil, fmt.Errorf("duplicate law slug %q", law.Slug)
		}
		seen[law.Slug] = struct{}{}
	}
	return laws, nil
}
