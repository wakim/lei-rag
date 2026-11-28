package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var configEnvironmentKeys = []string{
	"DATABASE_URL",
	"OPENCODE_API_KEY",
	"OPENCODE_BASE_URL",
	"EMBED_MODEL",
	"EMBED_DIMS",
	"EMBED_QUERY_INSTRUCTION",
	"CHAT_MODEL",
	"CONDENSE_MODEL",
	"HISTORY_TURNS",
	"TOP_K",
	"MIN_SCORE",
	"RETRIEVE_CANDIDATES",
	"RRF_K",
	"API_ADDR",
	"CORS_ALLOWED_ORIGINS",
	"LOG_LEVEL",
	"LAWS_FILE",
}

func TestLoad(t *testing.T) {
	overrides := map[string]string{
		"DATABASE_URL":            "postgres://override:secret@db.example:5432/override",
		"OPENCODE_API_KEY":        "test-api-key",
		"OPENCODE_BASE_URL":       "https://llm.example/v1/",
		"EMBED_MODEL":             "override-embed-model",
		"EMBED_DIMS":              "768",
		"EMBED_QUERY_INSTRUCTION": "Instrução de consulta personalizada",
		"CHAT_MODEL":              "override-chat-model",
		"CONDENSE_MODEL":          "override-condense-model",
		"HISTORY_TURNS":           "8",
		"TOP_K":                   "3",
		"MIN_SCORE":               "0.75",
		"RETRIEVE_CANDIDATES":     "40",
		"RRF_K":                   "25",
		"API_ADDR":                "127.0.0.1:9090",
		"CORS_ALLOWED_ORIGINS":    " https://one.example , https://two.example ",
		"LOG_LEVEL":               "debug",
		"LAWS_FILE":               "custom/laws.yaml",
	}
	wantOverrides := Config{
		DatabaseURL:           "postgres://override:secret@db.example:5432/override",
		OpenCodeAPIKey:        "test-api-key",
		OpenCodeBaseURL:       "https://llm.example/v1/",
		EmbedModel:            "override-embed-model",
		EmbedDims:             768,
		EmbedQueryInstruction: "Instrução de consulta personalizada",
		ChatModel:             "override-chat-model",
		CondenseModel:         "override-condense-model",
		HistoryTurns:          8,
		TopK:                  3,
		MinScore:              0.75,
		RetrieveCandidates:    40,
		RRFK:                  25,
		APIAddr:               "127.0.0.1:9090",
		CORSAllowedOrigins:    []string{"https://one.example", "https://two.example"},
		LogLevel:              "debug",
		LawsFile:              "custom/laws.yaml",
	}

	wantCondenseFallback := defaultTestConfig()
	wantCondenseFallback.ChatModel = "custom-chat-model"
	wantCondenseFallback.CondenseModel = "custom-chat-model"

	wantEmptyQueryInstruction := defaultTestConfig()
	wantEmptyQueryInstruction.EmbedQueryInstruction = ""

	tests := []struct {
		name string
		env  map[string]string
		want Config
	}{
		{name: "defaults", want: defaultTestConfig()},
		{name: "overrides", env: overrides, want: wantOverrides},
		{
			name: "empty condense model falls back to chat model",
			env: map[string]string{
				"CHAT_MODEL":     "custom-chat-model",
				"CONDENSE_MODEL": "",
			},
			want: wantCondenseFallback,
		},
		{
			name: "empty query instruction disables prefix",
			env:  map[string]string{"EMBED_QUERY_INSTRUCTION": ""},
			want: wantEmptyQueryInstruction,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateConfig(t)
			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			got, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Load() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestLoadEnvironmentOverridesDotEnv(t *testing.T) {
	isolateConfig(t)
	writeEnvFile(t, ".env", `CHAT_MODEL=file-chat-model
CONDENSE_MODEL=file-condense-model
EMBED_QUERY_INSTRUCTION=file-query-instruction
OPENCODE_API_KEY=file-api-key
TOP_K=9
`)

	t.Setenv("CHAT_MODEL", "environment-chat-model")
	t.Setenv("CONDENSE_MODEL", "")
	t.Setenv("EMBED_QUERY_INSTRUCTION", "")
	t.Setenv("OPENCODE_API_KEY", "environment-api-key")
	t.Setenv("TOP_K", "2")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.ChatModel != "environment-chat-model" {
		t.Errorf("ChatModel = %q, want environment value", got.ChatModel)
	}
	if got.CondenseModel != "environment-chat-model" {
		t.Errorf("CondenseModel = %q, want fallback to environment CHAT_MODEL", got.CondenseModel)
	}
	if got.EmbedQueryInstruction != "" {
		t.Errorf("EmbedQueryInstruction = %q, want explicit empty environment value", got.EmbedQueryInstruction)
	}
	if got.OpenCodeAPIKey != "environment-api-key" {
		t.Errorf("OpenCodeAPIKey = %q, want environment value", got.OpenCodeAPIKey)
	}
	if got.TopK != 2 {
		t.Errorf("TopK = %d, want 2", got.TopK)
	}
}

func TestLoadUsesNearestDotEnv(t *testing.T) {
	isolateConfig(t)
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	nearest := filepath.Join(root, "nearest")
	leaf := filepath.Join(nearest, "nested")
	if err := os.MkdirAll(leaf, 0o755); err != nil {
		t.Fatalf("create nested directory: %v", err)
	}
	writeEnvFile(t, filepath.Join(root, ".env"), "CHAT_MODEL=parent-chat-model\nLOG_LEVEL=debug\n")
	nearestEnv := filepath.Join(nearest, ".env")
	writeEnvFile(t, nearestEnv, "CHAT_MODEL=nearest-chat-model\nTOP_K=9\n")
	t.Chdir(leaf)

	path, err := findDotEnv()
	if err != nil {
		t.Fatalf("findDotEnv() error = %v", err)
	}
	if path != nearestEnv {
		t.Fatalf("findDotEnv() = %q, want %q", path, nearestEnv)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.ChatModel != "nearest-chat-model" {
		t.Errorf("ChatModel = %q, want nearest .env value", got.ChatModel)
	}
	if got.TopK != 9 {
		t.Errorf("TopK = %d, want 9", got.TopK)
	}
	if got.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want default; parent .env must not be merged", got.LogLevel)
	}
}

func TestLoadWithoutDotEnv(t *testing.T) {
	isolateConfig(t)
	path, err := findDotEnv()
	if err != nil {
		t.Fatalf("findDotEnv() error = %v", err)
	}
	if path != "" {
		t.Fatalf("findDotEnv() = %q, want no .env", path)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if want := defaultTestConfig(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}
}

func TestLoadRejectsInvalidNumbers(t *testing.T) {
	tests := []struct {
		key   string
		value string
	}{
		{key: "EMBED_DIMS", value: "not-an-integer"},
		{key: "HISTORY_TURNS", value: "not-an-integer"},
		{key: "TOP_K", value: "not-an-integer"},
		{key: "MIN_SCORE", value: "not-a-float"},
		{key: "RETRIEVE_CANDIDATES", value: "not-an-integer"},
		{key: "RRF_K", value: "not-an-integer"},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			isolateConfig(t)
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), tt.key) {
				t.Fatalf("Load() error = %v, want error naming %s", err, tt.key)
			}
		})
	}
}

func TestLoadValidation(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		wantErr string
	}{
		{name: "zero embed dimensions", key: "EMBED_DIMS", value: "0", wantErr: "EMBED_DIMS"},
		{name: "negative embed dimensions", key: "EMBED_DIMS", value: "-1", wantErr: "EMBED_DIMS"},
		{name: "zero top k", key: "TOP_K", value: "0", wantErr: "TOP_K"},
		{name: "negative top k", key: "TOP_K", value: "-1", wantErr: "TOP_K"},
		{name: "negative min score", key: "MIN_SCORE", value: "-0.01", wantErr: "MIN_SCORE"},
		{name: "min score above one", key: "MIN_SCORE", value: "1.01", wantErr: "MIN_SCORE"},
		{name: "nan min score", key: "MIN_SCORE", value: "NaN", wantErr: "MIN_SCORE"},
		{name: "empty cors", key: "CORS_ALLOWED_ORIGINS", value: "", wantErr: "CORS_ALLOWED_ORIGINS"},
		{name: "whitespace cors", key: "CORS_ALLOWED_ORIGINS", value: "   ", wantErr: "CORS_ALLOWED_ORIGINS"},
		{name: "empty cors entries", key: "CORS_ALLOWED_ORIGINS", value: ", ,", wantErr: "CORS_ALLOWED_ORIGINS"},
		{name: "wildcard cors", key: "CORS_ALLOWED_ORIGINS", value: "https://example.com, *", wantErr: "wildcards"},
		{name: "minimum valid boundaries", key: "EMBED_DIMS", value: "1"},
		{name: "minimum min score", key: "MIN_SCORE", value: "0"},
		{name: "maximum min score", key: "MIN_SCORE", value: "1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateConfig(t)
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Load() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load() error = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestRequireConfiguration(t *testing.T) {
	valid := defaultTestConfig()
	valid.OpenCodeAPIKey = "test-api-key"

	missingLLMBase := valid
	missingLLMBase.OpenCodeBaseURL = ""
	missingAllLLM := Config{}
	missingDB := valid
	missingDB.DatabaseURL = "   "

	tests := []struct {
		name string
		cfg  Config
		want []string
	}{
		{name: "missing llm key", cfg: defaultTestConfig(), want: []string{"OPENCODE_API_KEY"}},
		{name: "missing llm base url", cfg: missingLLMBase, want: []string{"OPENCODE_BASE_URL"}},
		{name: "missing all llm settings", cfg: missingAllLLM, want: []string{"OPENCODE_API_KEY", "OPENCODE_BASE_URL"}},
		{name: "missing database url", cfg: missingDB, want: []string{"DATABASE_URL"}},
		{name: "required settings present", cfg: valid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var err error
			if strings.Contains(tt.name, "database") {
				err = tt.cfg.RequireDB()
			} else {
				err = tt.cfg.RequireLLM()
			}

			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("required configuration error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("required configuration error = nil, want %v", tt.want)
			}
			for _, key := range tt.want {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("error %q does not name %s", err, key)
				}
			}
		})
	}
}

func defaultTestConfig() Config {
	return Config{
		DatabaseURL:           "postgres://rag:rag@localhost:5432/rag?sslmode=disable",
		OpenCodeAPIKey:        "",
		OpenCodeBaseURL:       "https://opencode.ai/inference/go/openai/v1/",
		EmbedModel:            "qwen3-embedding-8b",
		EmbedDims:             1024,
		EmbedQueryInstruction: "Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondam",
		ChatModel:             "hy4-flash-free",
		CondenseModel:         "hy4-flash-free",
		HistoryTurns:          4,
		TopK:                  6,
		MinScore:              0.35,
		RetrieveCandidates:    20,
		RRFK:                  60,
		APIAddr:               ":8080",
		CORSAllowedOrigins:    []string{"http://localhost:3000"},
		LogLevel:              "info",
		LawsFile:              "data/laws.yaml",
	}
}

func isolateConfig(t *testing.T) {
	t.Helper()
	for _, key := range configEnvironmentKeys {
		// t.Setenv registers restoration of the original value. Unset it again
		// so each test starts with a genuinely absent variable.
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
	}
	t.Chdir(t.TempDir())
}

func writeEnvFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
