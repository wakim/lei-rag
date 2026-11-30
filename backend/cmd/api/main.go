// Command api serves the RAG assistant over HTTP. It wires configuration,
// PostgreSQL, the retrieval pipeline and the streaming chat client into Gin.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"leirag/internal/config"
	"leirag/internal/httpapi"
	"leirag/internal/llm"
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
	retriever, err := rag.NewRetriever(
		embedder, queries, cfg.TopK, cfg.MinScore, cfg.EmbedQueryInstruction,
		cfg.RetrieveCandidates, cfg.RRFK,
	)
	if err != nil {
		return err
	}
	streamer, err := llm.NewOpenCodeChatStreamer(cfg)
	if err != nil {
		return err
	}

	router := httpapi.NewRouter(httpapi.Dependencies{
		DB:                 pool,
		Laws:               queries,
		Ask:                httpapi.NewHandler(retriever, streamer, cfg.HistoryTurns),
		Search:             retriever,
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
	})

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

func shutdown(server *http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("encerrar servidor: %w", err)
	}
	return nil
}
