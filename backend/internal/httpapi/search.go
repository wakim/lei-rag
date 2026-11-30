package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"leirag/internal/rag"

	"github.com/gin-gonic/gin"
)

// Searcher resolves optional law filters and retrieves law chunks for a
// question. The existing rag.Retriever satisfies this interface, including the
// question embedding and database query.
type Searcher interface {
	ResolveLaws([]string) ([]int32, error)
	Search(context.Context, string, []int32) ([]rag.Result, error)
}

type searchRequest struct {
	Question string `json:"question"`
	// Laws optionally restricts retrieval to these indexed law slugs.
	Laws []string `json:"laws"`
}

type searchResponse struct {
	Results []sourceEvent `json:"results"`
}

func searchHandler(searcher Searcher) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req searchRequest
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBytes))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			jsonError(c, http.StatusBadRequest, "Não foi possível interpretar o JSON da requisição.")
			return
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			jsonError(c, http.StatusBadRequest, "O corpo da requisição deve conter apenas um objeto JSON.")
			return
		}

		question := strings.TrimSpace(req.Question)
		if question == "" {
			jsonError(c, http.StatusBadRequest, "O campo question não pode ser vazio.")
			return
		}
		if utf8.RuneCountInString(question) > maxQuestionRunes {
			jsonError(c, http.StatusBadRequest, "O campo question deve ter no máximo 1000 caracteres.")
			return
		}

		lawIDs, err := searcher.ResolveLaws(req.Laws)
		if err != nil {
			writeLawFilterError(c, err)
			return
		}
		results, err := searcher.Search(c.Request.Context(), question, lawIDs)
		if err != nil {
			jsonError(c, http.StatusInternalServerError, "Não foi possível buscar trechos das leis.")
			return
		}

		c.JSON(http.StatusOK, searchResponse{Results: sourceEvents(results)})
	}
}

// sourceEvents keeps the debug response identical to the fields currently
// emitted by the ask endpoint's sources event.
func sourceEvents(results []rag.Result) []sourceEvent {
	sources := make([]sourceEvent, 0, len(results))
	for i, result := range results {
		sources = append(sources, sourceEvent{
			N:       i + 1,
			Law:     result.LawShortName,
			Article: result.Article,
			Path:    result.Path,
			URL:     result.URL,
			Score:   result.Score,
			Content: result.Content,
		})
	}
	return sources
}
