// Package config loads runtime settings from the environment and the nearest
// .env file, and validates the values that can be checked without I/O.
package config

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	defaultDatabaseURL           = "postgres://rag:rag@localhost:5432/rag?sslmode=disable"
	defaultOpenCodeBaseURL       = "https://opencode.ai/inference/go/openai/v1/"
	defaultEmbedModel            = "qwen3-embedding-8b"
	defaultEmbedDims             = 1024
	defaultEmbedQueryInstruction = "Dada uma pergunta sobre legislação brasileira, encontre os artigos de lei que a respondam"
	defaultChatModel             = "hy4-flash-free"
	defaultHistoryTurns          = 4
	defaultTopK                  = 6
	defaultMinScore              = 0.68
	defaultRetrieveCandidates    = 20
	defaultRRFK                  = 60
	defaultAPIAddr               = ":8080"
	defaultCORSOrigins           = "http://localhost:3000"
	defaultLogLevel              = "info"
	defaultLawsFile              = "data/laws.yaml"
	defaultNeighborRadius        = 0
	defaultNeighborAnchors       = 2
	defaultNeighborMax           = 2
	defaultRerankCandidates      = 0
	defaultRerankTimeoutSeconds  = 45
	defaultHistorySummaryChars   = 0
	defaultRateLimitPerMinute    = 0
	defaultRateLimitBurst        = 0
)

// Config is the complete set of runtime settings for the backend.
type Config struct {
	DatabaseURL           string
	OpenCodeAPIKey        string
	OpenCodeBaseURL       string
	EmbedModel            string
	EmbedDims             int
	EmbedQueryInstruction string
	ChatModel             string
	CondenseModel         string
	HistoryTurns          int
	TopK                  int
	MinScore              float64
	RetrieveCandidates    int
	RRFK                  int
	APIAddr               string
	CORSAllowedOrigins    []string
	LogLevel              string
	LawsFile              string
	NeighborRadius        int
	NeighborAnchors       int
	NeighborMax           int
	RerankCandidates      int
	RerankTimeoutSeconds  int
	HistorySummaryChars   int
	RateLimitPerMinute    int
	RateLimitBurst        int
	TrustedProxies        []string
}

// Load reads configuration from the process environment, falling back to the
// closest .env file (current directory, then parents) and finally to defaults.
// Real environment variables always win over .env values.
func Load() (Config, error) {
	values, err := readDotEnv()
	if err != nil {
		return Config{}, err
	}
	e := env{file: values}

	var cfg Config
	cfg.DatabaseURL = e.string("DATABASE_URL", defaultDatabaseURL)
	cfg.OpenCodeAPIKey = e.optionalString("OPENCODE_API_KEY")
	cfg.OpenCodeBaseURL = e.string("OPENCODE_BASE_URL", defaultOpenCodeBaseURL)
	cfg.EmbedModel = e.string("EMBED_MODEL", defaultEmbedModel)
	cfg.EmbedQueryInstruction = e.stringWithEmptyOverride("EMBED_QUERY_INSTRUCTION", defaultEmbedQueryInstruction)
	cfg.ChatModel = e.string("CHAT_MODEL", defaultChatModel)
	cfg.CondenseModel = e.optionalString("CONDENSE_MODEL")
	cfg.APIAddr = e.string("API_ADDR", defaultAPIAddr)
	cfg.CORSAllowedOrigins = e.csv("CORS_ALLOWED_ORIGINS", defaultCORSOrigins)
	cfg.LogLevel = e.string("LOG_LEVEL", defaultLogLevel)
	cfg.LawsFile = e.string("LAWS_FILE", defaultLawsFile)
	cfg.TrustedProxies = e.csv("TRUSTED_PROXIES", "")

	if cfg.EmbedDims, err = e.integer("EMBED_DIMS", defaultEmbedDims); err != nil {
		return Config{}, err
	}
	if cfg.HistoryTurns, err = e.integer("HISTORY_TURNS", defaultHistoryTurns); err != nil {
		return Config{}, err
	}
	if cfg.TopK, err = e.integer("TOP_K", defaultTopK); err != nil {
		return Config{}, err
	}
	if cfg.MinScore, err = e.float("MIN_SCORE", defaultMinScore); err != nil {
		return Config{}, err
	}
	if cfg.RetrieveCandidates, err = e.integer("RETRIEVE_CANDIDATES", defaultRetrieveCandidates); err != nil {
		return Config{}, err
	}
	if cfg.RRFK, err = e.integer("RRF_K", defaultRRFK); err != nil {
		return Config{}, err
	}
	if cfg.NeighborRadius, err = e.integer("NEIGHBOR_RADIUS", defaultNeighborRadius); err != nil {
		return Config{}, err
	}
	if cfg.NeighborAnchors, err = e.integer("NEIGHBOR_ANCHORS", defaultNeighborAnchors); err != nil {
		return Config{}, err
	}
	if cfg.NeighborMax, err = e.integer("NEIGHBOR_MAX", defaultNeighborMax); err != nil {
		return Config{}, err
	}
	if cfg.RerankCandidates, err = e.integer("RERANK_CANDIDATES", defaultRerankCandidates); err != nil {
		return Config{}, err
	}
	if cfg.RerankTimeoutSeconds, err = e.integer("RERANK_TIMEOUT_SECONDS", defaultRerankTimeoutSeconds); err != nil {
		return Config{}, err
	}
	if cfg.HistorySummaryChars, err = e.integer("HISTORY_SUMMARY_MAX_CHARS", defaultHistorySummaryChars); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitPerMinute, err = e.integer("RATE_LIMIT_PER_MINUTE", defaultRateLimitPerMinute); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitBurst, err = e.integer("RATE_LIMIT_BURST", defaultRateLimitBurst); err != nil {
		return Config{}, err
	}

	if cfg.CondenseModel == "" {
		cfg.CondenseModel = cfg.ChatModel
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.EmbedDims <= 0 {
		return fmt.Errorf("EMBED_DIMS must be greater than 0, got %d", c.EmbedDims)
	}
	if c.TopK <= 0 {
		return fmt.Errorf("TOP_K must be greater than 0, got %d", c.TopK)
	}
	if !(c.MinScore >= 0 && c.MinScore <= 1) {
		return fmt.Errorf("MIN_SCORE must be between 0 and 1, got %v", c.MinScore)
	}
	if c.RetrieveCandidates <= 0 || c.RetrieveCandidates > math.MaxInt32 {
		return fmt.Errorf("RETRIEVE_CANDIDATES must be between 1 and %d, got %d", math.MaxInt32, c.RetrieveCandidates)
	}
	if c.RRFK <= 0 {
		return fmt.Errorf("RRF_K must be greater than 0, got %d", c.RRFK)
	}
	if c.NeighborRadius < 0 || c.NeighborAnchors < 0 || c.NeighborMax < 0 {
		return fmt.Errorf("NEIGHBOR_RADIUS, NEIGHBOR_ANCHORS and NEIGHBOR_MAX must not be negative")
	}
	if c.RerankTimeoutSeconds <= 0 {
		return fmt.Errorf("RERANK_TIMEOUT_SECONDS must be greater than 0, got %d", c.RerankTimeoutSeconds)
	}
	if c.RerankCandidates < 0 {
		return fmt.Errorf("RERANK_CANDIDATES must not be negative, got %d", c.RerankCandidates)
	}
	if c.HistorySummaryChars < 0 || c.HistorySummaryChars > 4000 {
		return fmt.Errorf("HISTORY_SUMMARY_MAX_CHARS must be between 0 and 4000, got %d", c.HistorySummaryChars)
	}
	if c.RateLimitPerMinute < 0 || c.RateLimitBurst < 0 {
		return fmt.Errorf("RATE_LIMIT_PER_MINUTE and RATE_LIMIT_BURST must not be negative")
	}
	if len(c.CORSAllowedOrigins) == 0 {
		return fmt.Errorf("CORS_ALLOWED_ORIGINS must contain at least one origin")
	}
	for _, origin := range c.CORSAllowedOrigins {
		if strings.Contains(origin, "*") {
			return fmt.Errorf("CORS_ALLOWED_ORIGINS must not contain wildcards: %q", origin)
		}
	}
	return nil
}

// RequireDB reports required database settings that are missing.
func (c Config) RequireDB() error {
	var missing []string
	if strings.TrimSpace(c.DatabaseURL) == "" {
		missing = append(missing, "DATABASE_URL")
	}
	return missingError("database", missing)
}

// RequireLLM reports required LLM settings that are missing.
func (c Config) RequireLLM() error {
	var missing []string
	if strings.TrimSpace(c.OpenCodeAPIKey) == "" {
		missing = append(missing, "OPENCODE_API_KEY")
	}
	if strings.TrimSpace(c.OpenCodeBaseURL) == "" {
		missing = append(missing, "OPENCODE_BASE_URL")
	}
	return missingError("LLM", missing)
}

func missingError(what string, missing []string) error {
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("missing required %s configuration: %s", what, strings.Join(missing, ", "))
}

// env resolves a value from the real environment first, then from a .env file.
// A variable explicitly present in the environment wins even when it is empty.
type env struct {
	file map[string]string
}

func (e env) lookup(key string) (string, bool) {
	if v, ok := os.LookupEnv(key); ok {
		return v, true
	}
	v, ok := e.file[key]
	return v, ok
}

func (e env) string(key, def string) string {
	v, ok := e.lookup(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func (e env) optionalString(key string) string {
	v, ok := e.lookup(key)
	if !ok || strings.TrimSpace(v) == "" {
		return ""
	}
	return v
}

// stringWithEmptyOverride uses def only when key is absent. An explicitly
// empty value is preserved for settings where empty has its own meaning.
func (e env) stringWithEmptyOverride(key, def string) string {
	v, ok := e.lookup(key)
	if !ok {
		return def
	}
	if strings.TrimSpace(v) == "" {
		return ""
	}
	return v
}

func (e env) integer(key string, def int) (int, error) {
	raw, ok := e.lookup(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: %w", key, raw, err)
	}
	return v, nil
}

func (e env) float(key string, def float64) (float64, error) {
	raw, ok := e.lookup(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return def, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: %w", key, raw, err)
	}
	return v, nil
}

func (e env) csv(key, def string) []string {
	raw, ok := e.lookup(key)
	if !ok {
		raw = def
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// readDotEnv finds the first .env in the current directory or any parent and
// parses it without mutating the process environment.
func readDotEnv() (map[string]string, error) {
	path, err := findDotEnv()
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, nil
	}
	values, err := godotenv.Read(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return values, nil
}

func findDotEnv() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	for {
		path := filepath.Join(dir, ".env")
		info, err := os.Stat(path)
		switch {
		case err == nil && !info.IsDir():
			return path, nil
		case err != nil && !os.IsNotExist(err):
			return "", fmt.Errorf("stat %s: %w", path, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}
