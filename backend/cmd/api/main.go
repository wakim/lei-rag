// Command api serves the RAG assistant over HTTP. It wires configuration,
// PostgreSQL, the retrieval pipeline and the streaming chat client into Gin.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"leirag/internal/config"
	"leirag/internal/httpapi"
	"leirag/internal/llm"
	"leirag/internal/planalto"
	"leirag/internal/rag"
	"leirag/internal/store"
)

const (
	startupPingTimeout = 5 * time.Second
	shutdownTimeout    = 10 * time.Second
	readHeaderTimeout  = 10 * time.Second
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	configureLogging(cfg.LogLevel)
	if err := cfg.RequireDB(); err != nil {
		return err
	}
	if err := cfg.RequireLLM(); err != nil {
		return err
	}

	pool, err := store.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("conectar ao banco: %w", err)
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, startupPingTimeout)
	err = pool.Ping(pingCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("verificar conexão com o banco: %w", err)
	}

	embedder, err := llm.NewOpenCodeEmbedder(cfg)
	if err != nil {
		return err
	}
	queries := store.New(pool)
	lawRows, err := queries.ListLaws(ctx)
	if err != nil {
		return fmt.Errorf("carregar catálogo de leis: %w", err)
	}
	catalog, err := planalto.LoadLaws(cfg.LawsFile)
	if err != nil {
		return fmt.Errorf("carregar catálogo de leis: %w", err)
	}
	retriever, err := rag.NewRetriever(
		embedder, queries, pool, cfg.TopK, cfg.MinScore, cfg.EmbedQueryInstruction,
		cfg.RetrieveCandidates, cfg.RRFK, rag.LawRefs(lawRows, catalog),
	)
	if err != nil {
		return err
	}
	if err := retriever.SetNeighbors(rag.NeighborConfig{
		Radius: cfg.NeighborRadius, Anchors: cfg.NeighborAnchors, Max: cfg.NeighborMax,
	}); err != nil {
		return err
	}
	streamer, err := llm.NewOpenCodeChatStreamer(cfg)
	if err != nil {
		return err
	}
	// /api/search stays embedding-only (PLAN §8): it gets a copy of the
	// retriever taken before the optional reranker (task 9.7) is attached.
	searchRetriever := *retriever
	if cfg.RerankCandidates > 0 {
		reranker, err := rag.NewLLMReranker(streamer, time.Duration(cfg.RerankTimeoutSeconds)*time.Second)
		if err != nil {
			return err
		}
		retriever.SetReranker(reranker, cfg.RerankCandidates)
	}

	askHandler := httpapi.NewHandler(retriever, streamer, cfg.HistoryTurns)
	if cfg.HistorySummaryChars > 0 {
		askHandler.EnableSummary(cfg.HistorySummaryChars)
	}

	router, err := httpapi.NewRouter(httpapi.Dependencies{
		DB:                 pool,
		Laws:               queries,
		Ask:                askHandler,
		Search:             &searchRetriever,
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
		RateLimitPerMinute: cfg.RateLimitPerMinute,
		RateLimitBurst:     cfg.RateLimitBurst,
		TrustedProxies:     cfg.TrustedProxies,
	})
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              cfg.APIAddr,
		Handler:           router,
		WriteTimeout:      0,
		ReadHeaderTimeout: readHeaderTimeout,
	}
	serveErr := make(chan error, 1)
	go func() {
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		return shutdown(server)
	case <-signals:
		return shutdown(server)
	}
}

// configureLogging installs the process-wide JSON logger. Only the configured
// level is read; no configuration values, bodies or credentials are logged.
func configureLogging(level string) {
	parsed, ok := parseLogLevel(level)
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parsed})))
	if !ok {
		slog.Warn("invalid LOG_LEVEL, using info")
	}
}

// parseLogLevel accepts the four documented slog levels. Anything else falls
// back to info without echoing the unrecognized value.
func parseLogLevel(raw string) (slog.Level, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, true
	case "info":
		return slog.LevelInfo, true
	case "warn":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	default:
		return slog.LevelInfo, false
	}
}

func shutdown(server *http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("encerrar servidor: %w", err)
	}
	return nil
}
