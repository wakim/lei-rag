package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"leirag/internal/store"

	"github.com/gin-gonic/gin"
)

// Pinger checks whether the database is reachable.
type Pinger interface {
	Ping(context.Context) error
}

// LawCounter lists indexed laws with their chunk counts.
type LawCounter interface {
	CountChunksByLaw(context.Context) ([]store.CountChunksByLawRow, error)
}

// AskHandler serves the streaming question endpoint.
type AskHandler interface {
	Ask(*gin.Context)
}

// Dependencies contains the explicit collaborators used by the HTTP router.
type Dependencies struct {
	DB                 Pinger
	Laws               LawCounter
	Ask                AskHandler
	Search             Searcher
	CORSAllowedOrigins []string
	// RateLimitPerMinute and RateLimitBurst configure the per-client limit on
	// /api/ask and /api/search; a non-positive per-minute value disables it.
	RateLimitPerMinute int
	RateLimitBurst     int
	// TrustedProxies lists the proxy addresses whose forwarding headers may
	// set the client IP. Empty trusts none, so the socket address is used.
	TrustedProxies []string
}

// NewRouter builds the public HTTP router, including CORS, the ask handler and
// the retrieval-only search endpoint. The optional rate limit applies only to
// the two endpoints that call the provider.
func NewRouter(deps Dependencies) (*gin.Engine, error) {
	router := gin.New()
	if err := router.SetTrustedProxies(deps.TrustedProxies); err != nil {
		return nil, fmt.Errorf("configurar proxies confiáveis: %w", err)
	}
	router.Use(gin.Recovery())
	router.Use(corsMiddleware(deps.CORSAllowedOrigins))

	limit := rateLimitMiddleware(newRateLimiter(deps.RateLimitPerMinute, deps.RateLimitBurst))
	router.GET("/health", healthHandler(deps.DB))
	router.GET("/api/laws", lawsHandler(deps.Laws))
	router.POST("/api/ask", limit, deps.Ask.Ask)
	router.POST("/api/search", limit, searchHandler(deps.Search))

	return router, nil
}

func healthHandler(pinger Pinger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := pinger.Ping(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "indisponível"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}

type lawSummary struct {
	Slug       string `json:"slug"`
	ShortName  string `json:"short_name"`
	Title      string `json:"title"`
	ChunkCount int64  `json:"chunk_count"`
}

func lawsHandler(counter LawCounter) gin.HandlerFunc {
	return func(c *gin.Context) {
		rows, err := counter.CountChunksByLaw(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Não foi possível listar as leis indexadas."})
			return
		}

		laws := make([]lawSummary, 0, len(rows))
		for _, row := range rows {
			laws = append(laws, lawSummary{
				Slug:       row.Slug,
				ShortName:  row.ShortName,
				Title:      row.Title,
				ChunkCount: row.ChunkCount,
			})
		}
		c.JSON(http.StatusOK, gin.H{"laws": laws})
	}
}
