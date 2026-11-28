package httpapi

import (
	"context"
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

// AskHandler serves the legacy streaming question endpoint.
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
}

// NewRouter builds the public HTTP router, including CORS, the legacy ask
// handler and the retrieval-only search endpoint.
func NewRouter(deps Dependencies) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(corsMiddleware(deps.CORSAllowedOrigins))

	router.GET("/health", healthHandler(deps.DB))
	router.GET("/api/laws", lawsHandler(deps.Laws))
	router.POST("/api/ask", deps.Ask.Ask)
	router.POST("/api/search", searchHandler(deps.Search))

	return router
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
