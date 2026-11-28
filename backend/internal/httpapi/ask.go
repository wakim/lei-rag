// Package httpapi holds the Gin handlers for the public JSON/SSE API.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"leirag/internal/llm"
	"leirag/internal/rag"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	maxQuestionRunes = 1000
	maxRequestBytes  = 1 << 20
	notFoundText     = "Não encontrei a resposta nas leis indexadas."
	streamErrorText  = "Não foi possível concluir a resposta do modelo."
)

type askRequest struct {
	ConversationID string            `json:"conversation_id"`
	Question       string            `json:"question"`
	History        []askHistoryEntry `json:"history"`
	// Laws is accepted for compatibility with the planned request shape but is
	// not used here: filtering arrives in a later phase.
	Laws []string `json:"laws"`
}

type askHistoryEntry struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type metaEvent struct {
	StandaloneQuestion string `json:"standalone_question"`
}

type sourceEvent struct {
	N       int     `json:"n"`
	Law     string  `json:"law"`
	Article string  `json:"article"`
	Path    string  `json:"path"`
	URL     string  `json:"url"`
	Score   float64 `json:"score"`
	Content string  `json:"content"`
}

type tokenEvent struct {
	Text string `json:"text"`
}

type doneEvent struct {
	Usage     *llm.ChatUsage `json:"usage,omitempty"`
	LatencyMS int64          `json:"latency_ms"`
}

type errorEvent struct {
	Message string `json:"message"`
}

// Handler serves POST /api/ask with the already wired retrieval and chat
// dependencies. It holds no request state: history is client-side.
type Handler struct {
	retriever *rag.Retriever
	streamer  llm.LegacyChatStreamer
}

// NewHandler wires the retrieval and generation dependencies into an API
// handler.
func NewHandler(retriever *rag.Retriever, streamer llm.LegacyChatStreamer) *Handler {
	return &Handler{retriever: retriever, streamer: streamer}
}

// Ask handles a first-turn question. Validation, retrieval and upstream setup
// failures are plain JSON errors; once SSE headers are written, every failure
// is reported as an SSE error event instead.
func (h *Handler) Ask(c *gin.Context) {
	ctx := c.Request.Context()

	var req askRequest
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

	question, problem := validateAsk(req)
	if problem != "" {
		jsonError(c, http.StatusBadRequest, problem)
		return
	}

	started := time.Now()
	results, err := h.retriever.Search(ctx, question)
	if err != nil {
		jsonError(c, http.StatusInternalServerError, "Não foi possível buscar trechos das leis.")
		return
	}
	prompt := rag.BuildPrompt(question, results)
	meta := metaEvent{StandaloneQuestion: question}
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

	if len(results) == 0 {
		h.writeNotFound(ctx, c, meta, started)
		return
	}

	stream, err := h.streamer.Stream(ctx, llm.ChatRequest{
		ConversationID: req.ConversationID,
		Messages: []llm.ChatMessage{
			{Role: "system", Content: prompt.System},
			{Role: "user", Content: prompt.User},
		},
	})
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			status = http.StatusGatewayTimeout
		}
		jsonError(c, status, "Não foi possível iniciar a resposta do modelo.")
		return
	}
	defer stream.Close()

	if ctx.Err() != nil {
		return
	}
	setSSEHeaders(c)
	if err := writeEvent(ctx, c, "meta", meta); err != nil {
		return
	}
	if err := writeEvent(ctx, c, "sources", sources); err != nil {
		return
	}

	for stream.Next() {
		text := stream.Text()
		if text == "" {
			continue
		}
		if err := writeEvent(ctx, c, "token", tokenEvent{Text: text}); err != nil {
			return
		}
	}
	// A disconnected client cancels ctx, so an upstream error at that point is
	// expected and must not produce a misleading error event.
	if ctx.Err() != nil {
		return
	}
	if err := stream.Err(); err != nil {
		_ = writeEvent(ctx, c, "error", errorEvent{Message: streamErrorText})
		return
	}

	done := doneEvent{LatencyMS: time.Since(started).Milliseconds()}
	usage := stream.Usage()
	if usage.PromptTokens > 0 || usage.CompletionTokens > 0 || usage.Cost != nil {
		done.Usage = &usage
	}
	_ = writeEvent(ctx, c, "done", done)
}

// validateAsk returns the normalized question and, on failure, a Portuguese
// message for the client.
func validateAsk(req askRequest) (string, string) {
	question := strings.TrimSpace(req.Question)
	if strings.TrimSpace(req.ConversationID) == "" {
		return "", "O campo conversation_id é obrigatório."
	}
	if _, err := uuid.Parse(req.ConversationID); err != nil {
		return "", "O campo conversation_id deve ser um UUID válido."
	}
	if question == "" {
		return "", "O campo question não pode ser vazio."
	}
	if utf8.RuneCountInString(question) > maxQuestionRunes {
		return "", fmt.Sprintf("O campo question deve ter no máximo %d caracteres.", maxQuestionRunes)
	}
	if len(req.History) > 0 {
		return "", "Perguntas de acompanhamento ainda não estão disponíveis. Envie apenas a primeira pergunta."
	}
	return question, ""
}

// writeNotFound streams the plan's not-found answer without calling the model
// and without inventing token usage.
func (h *Handler) writeNotFound(ctx context.Context, c *gin.Context, meta metaEvent, started time.Time) {
	setSSEHeaders(c)
	if err := writeEvent(ctx, c, "meta", meta); err != nil {
		return
	}
	if err := writeEvent(ctx, c, "sources", []sourceEvent{}); err != nil {
		return
	}
	if err := writeEvent(ctx, c, "token", tokenEvent{Text: notFoundText}); err != nil {
		return
	}
	_ = writeEvent(ctx, c, "done", doneEvent{LatencyMS: time.Since(started).Milliseconds()})
}

func setSSEHeaders(c *gin.Context) {
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
}

// writeEvent writes and flushes one SSE event. The context check keeps a
// client that has gone away from receiving misleading done/error events.
func writeEvent(ctx context.Context, c *gin.Context, name string, data any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", name, payload); err != nil {
		return err
	}
	c.Writer.Flush()
	return nil
}

func jsonError(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}
