package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func corsMiddleware(origins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowed[origin] = struct{}{}
	}

	handler := cors.New(cors.Config{
		// gin-contrib/cors treats slash-delimited AllowOrigins as regular
		// expressions. An exact matcher keeps the configured allowlist literal.
		AllowOriginFunc: func(origin string) bool {
			_, ok := allowed[origin]
			if !ok {
				slog.Debug("CORS origin rejected", "origin", origin)
			}
			return ok
		},
		AllowMethods:              []string{http.MethodGet, http.MethodPost, http.MethodOptions},
		AllowHeaders:              []string{"Content-Type"},
		ExposeHeaders:             []string{},
		AllowCredentials:          false,
		MaxAge:                    12 * time.Hour,
		AllowWildcard:             false,
		AllowAllOrigins:           false,
		OptionsResponseStatusCode: http.StatusNoContent,
	})

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if _, ok := allowed[origin]; !ok {
				// gin-contrib/cors rejects the origin before generating its Vary
				// headers, so retain Origin variation for this response as well.
				c.Writer.Header().Add("Vary", "Origin")
			}
		}
		handler(c)
	}
}
