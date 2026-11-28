package config

import (
	"os"
	"strings"
	"testing"
)

func TestCORSOriginsDefaultOnlyWhenAbsent(t *testing.T) {
	const key = "CORS_ALLOWED_ORIGINS"
	previous, existed := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, previous)
			return
		}
		_ = os.Unsetenv(key)
	})

	got := (env{}).csv(key, defaultCORSOrigins)
	if len(got) != 1 || got[0] != defaultCORSOrigins {
		t.Fatalf("csv() = %q, want [%q]", got, defaultCORSOrigins)
	}
}

func TestLookupFallsBackToFileWhenEnvironmentValueIsEmpty(t *testing.T) {
	const key = "OPENCODE_API_KEY"
	t.Setenv(key, "")
	e := env{file: map[string]string{key: "from-file"}}

	got, ok := e.lookup(key)
	if !ok || got != "from-file" {
		t.Fatalf("lookup() = %q, %v; want %q, true", got, ok, "from-file")
	}
}

func TestCORSOriginsRejectExplicitEmptyAndWildcard(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: "must contain at least one origin"},
		{name: "whitespace", raw: "   ", want: "must contain at least one origin"},
		{name: "empty entries", raw: ", ,", want: "must contain at least one origin"},
		{name: "wildcard", raw: "*", want: "must not contain wildcards"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const key = "CORS_ALLOWED_ORIGINS"
			t.Setenv(key, tt.raw)
			origins := (env{}).csv(key, defaultCORSOrigins)
			cfg := Config{
				EmbedDims:          defaultEmbedDims,
				TopK:               defaultTopK,
				MinScore:           defaultMinScore,
				CORSAllowedOrigins: origins,
			}
			err := cfg.validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("validate() error = %v, want containing %q", err, tt.want)
			}
		})
	}
}
