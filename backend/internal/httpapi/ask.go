// Package httpapi holds the Gin handlers for the public JSON/SSE API.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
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
	maxQuestionRunes       = 1000
	maxHistoryContentRunes = 4000
	maxHistorySummaryRunes = 4000
	// maxHistoryMessages bounds how many of the most recent history messages
	// the server reads. Older messages are ignored rather than rejected, so a
	// long conversation never turns into a 400; TruncateHistory then keeps the
	// configured HISTORY_TURNS window.
	maxHistoryMessages = 40
	maxRequestBytes    = 1 << 20
	streamErrorText    = "Não foi possível concluir a resposta do modelo."
)

type askRequest struct {
	ConversationID string            `json:"conversation_id"`
	Question       string            `json:"question"`
	History        []askHistoryEntry `json:"history"`
	// Laws optionally restricts retrieval to these indexed law slugs.
	Laws []string `json:"laws"`
	// HistorySummary is the rolling summary the server returned in an earlier
	// meta event (task 9.9). It is ignored when summarization is disabled.
	HistorySummary string `json:"history_summary"`
}

type askHistoryEntry struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type metaEvent struct {
	StandaloneQuestion string `json:"standalone_question"`
	// HistorySummary and SummarizedMessages are set only when this request
	// folded its oldest history messages into a new summary (task 9.9): the
	// client stores the summary and stops sending that many leading messages.
	HistorySummary     string `json:"history_summary,omitempty"`
	SummarizedMessages int    `json:"summarized_messages,omitempty"`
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
	Usage            *llm.Usage `json:"usage,omitempty"`
	LatencyMS        int64      `json:"latency_ms"`
	NotFound         bool       `json:"not_found"`
	InvalidCitations []string   `json:"invalid_citations,omitempty"`
}

type errorEvent struct {
	Message string `json:"message"`
}

// askLog accumulates the safe fields of the single structured record emitted
// for every /api/ask request. It never holds history, headers or answer text.
type askLog struct {
	status             string
	question           string
	standaloneQuestion string
	chunkIDs           []int64
	scores             []float64
	usage              llm.Usage
	notFound           bool
	invalidCitations   []string
	summarizedMessages int
	started            time.Time
}

// attrs builds the planned fields. Cost appears only when the provider sent one.
func (l *askLog) attrs() []any {
	attrs := []any{
		"status", l.status,
		"question", l.question,
		"standalone_question", l.standaloneQuestion,
		"chunk_ids", l.chunkIDs,
		"scores", l.scores,
		"latency_ms", time.Since(l.started).Milliseconds(),
		"prompt_tokens", l.usage.PromptTokens,
		"completion_tokens", l.usage.CompletionTokens,
		"not_found", l.notFound,
		"invalid_citations", l.invalidCitations,
		"summarized_messages", l.summarizedMessages,
	}
	if l.usage.Cost != nil {
		attrs = append(attrs, "cost", *l.usage.Cost)
	}
	return attrs
}

// chunkLogFields extracts only the ids and scores of retrieved chunks.
func chunkLogFields(results []rag.Result) ([]int64, []float64) {
	ids := make([]int64, 0, len(results))
	scores := make([]float64, 0, len(results))
	for _, result := range results {
		ids = append(ids, result.ID)
		scores = append(scores, result.Score)
	}
	return ids, scores
}

// Handler serves POST /api/ask with the already wired retrieval and chat
// dependencies. It holds no request state: history is client-side.
type Handler struct {
	retriever    Searcher
	streamer     llm.ChatStreamer
	historyTurns int
	// summaryMaxRunes enables older-turn summarization when positive (task 9.9).
	summaryMaxRunes int
}

// NewHandler wires the retrieval and generation dependencies into an API
// handler. historyTurns is the configured number of user/assistant pairs kept
// from request history for condensing and the answer prompt.
func NewHandler(retriever Searcher, streamer llm.ChatStreamer, historyTurns int) *Handler {
	return &Handler{retriever: retriever, streamer: streamer, historyTurns: historyTurns}
}

// EnableSummary turns on older-turn summarization: history messages beyond the
// HISTORY_TURNS window are folded into a rolling summary of at most maxRunes.
func (h *Handler) EnableSummary(maxRunes int) {
	h.summaryMaxRunes = maxRunes
}

// Ask handles a question with optional conversation history. Validation and
// retrieval failures are plain JSON errors. Once SSE starts, chat failures are
// reported as error events.
func (h *Handler) Ask(c *gin.Context) {
	ctx := c.Request.Context()
	log := askLog{
		status:           "invalid_request",
		started:          time.Now(),
		chunkIDs:         []int64{},
		scores:           []float64{},
		invalidCitations: []string{},
	}
	defer func() {
		// A disconnected client cancels ctx, so an upstream failure seen at
		// that point is a cancellation rather than a server error.
		if ctx.Err() != nil && (log.status == "retrieval_failed" || log.status == "stream_failed") {
			log.status = "cancelled"
		}
		slog.Info("ask request", log.attrs()...)
	}()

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
	log.question = question
	if problem != "" {
		jsonError(c, http.StatusBadRequest, problem)
		return
	}
	// Resolve the optional law filter before condensing or retrieving so an
	// unknown slug is a plain 400 without an LLM call.
	lawIDs, err := h.retriever.ResolveLaws(req.Laws)
	if err != nil {
		writeLawFilterError(c, err)
		return
	}

	// History is client-side: keep only the configured window and rewrite a
	// follow-up into a standalone question before retrieval. A condense error is
	// non-fatal: Condense returns the fallback standalone question with it.
	var history []rag.Turn
	var truncated []rag.Turn
	if recent := recentHistory(req.History); len(recent) > 0 {
		history = make([]rag.Turn, len(recent))
		for i, entry := range recent {
			history[i] = rag.Turn{Role: entry.Role, Content: entry.Content}
		}
		truncated = rag.TruncateHistory(history, h.historyTurns)
	}
	// Optional rolling summary (task 9.9): messages that fall outside the window
	// are folded into it; a failed summary call keeps the previous one and
	// folds nothing, so the client simply sends those messages again.
	var summary string
	var meta metaEvent
	if h.summaryMaxRunes > 0 {
		summary = strings.TrimSpace(req.HistorySummary)
		if keep := 2 * h.historyTurns; len(history) > keep {
			dropped := history[:len(history)-keep]
			folded, err := rag.SummarizeHistory(ctx, summary, dropped, h.summaryMaxRunes, h.streamer, req.ConversationID)
			if err != nil {
				// Only the error is logged, never the conversation text.
				slog.Warn("history summary failed; keeping the previous summary", "error", err)
			} else {
				summary = folded
				meta.HistorySummary = folded
				meta.SummarizedMessages = len(dropped)
				log.summarizedMessages = len(dropped)
			}
		}
	}

	standaloneQuestion := question
	if len(history) > 0 {
		standaloneQuestion, _ = rag.CondenseWithSummary(ctx, question, summary, truncated, h.historyTurns, h.streamer, req.ConversationID)
	}
	log.standaloneQuestion = standaloneQuestion
	meta.StandaloneQuestion = standaloneQuestion

	started := time.Now()
	results, err := h.retriever.Search(ctx, standaloneQuestion, lawIDs)
	if err != nil {
		log.status = "retrieval_failed"
		jsonError(c, http.StatusInternalServerError, "Não foi possível buscar trechos das leis.")
		return
	}
	log.chunkIDs, log.scores = chunkLogFields(results)
	if len(results) == 0 {
		log.status = "not_found"
		log.notFound = true
		h.writeNotFound(ctx, c, meta, started)
		return
	}
	log.status = "stream_failed"
	sources := sourceEvents(results)

	setSSEHeaders(c)
	if err := writeActiveEvent(ctx, c.Writer, "meta", meta); err != nil {
		return
	}
	if err := writeActiveEvent(ctx, c.Writer, "sources", sources); err != nil {
		return
	}

	promptMessages := rag.BuildMessagesWithSummary(question, summary, truncated, results)
	messages := make([]llm.ChatMessage, len(promptMessages))
	for i, message := range promptMessages {
		messages[i] = llm.ChatMessage{Role: message.Role, Content: message.Content}
	}

	var answer strings.Builder
	var tokenWriteErr error
	usage, err := h.streamer.Stream(ctx, llm.ChatRequest{
		ConversationID: req.ConversationID,
		Messages:       messages,
	}, func(text string) error {
		if text == "" {
			return nil
		}
		answer.WriteString(text)
		tokenWriteErr = writeActiveEvent(ctx, c.Writer, "token", tokenEvent{Text: text})
		return tokenWriteErr
	})
	log.usage = usage
	// A disconnected client cancels ctx, so an upstream error at that point is
	// expected and must not produce a misleading error event.
	if tokenWriteErr != nil || ctx.Err() != nil {
		return
	}
	if err != nil {
		// The client only receives the fixed Portuguese message; log the
		// provider error so a rejected model or upstream failure is diagnosable.
		slog.Error("chat stream failed", "error", err)
		_ = writeActiveEvent(ctx, c.Writer, "error", errorEvent{Message: streamErrorText})
		return
	}

	invalidCitations := rag.InvalidCitations(answer.String(), results)
	log.invalidCitations = invalidCitations
	done := doneEvent{
		LatencyMS:        time.Since(started).Milliseconds(),
		NotFound:         rag.IsNotFoundAnswer(answer.String()),
		InvalidCitations: invalidCitations,
	}
	log.notFound = done.NotFound
	if usage.PromptTokens > 0 || usage.CompletionTokens > 0 || usage.Cost != nil {
		done.Usage = &usage
	}
	if err := writeActiveEvent(ctx, c.Writer, "done", done); err == nil {
		log.status = "ok"
	}
}

// recentHistory returns the last maxHistoryMessages entries of history. Older
// entries are ignored, never validated or used.
func recentHistory(history []askHistoryEntry) []askHistoryEntry {
	if len(history) <= maxHistoryMessages {
		return history
	}
	return history[len(history)-maxHistoryMessages:]
}

// validateAsk returns the normalized question and, on failure, a Portuguese
// message for the client. Any history length is accepted: only the most recent
// maxHistoryMessages entries are validated, and Ask truncates them to the
// configured HISTORY_TURNS window.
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
	if utf8.RuneCountInString(req.HistorySummary) > maxHistorySummaryRunes {
		return "", fmt.Sprintf("O campo history_summary deve ter no máximo %d caracteres.", maxHistorySummaryRunes)
	}

	recent := recentHistory(req.History)
	offset := len(req.History) - len(recent)
	for i, entry := range recent {
		position := offset + i + 1
		if entry.Role != "user" && entry.Role != "assistant" {
			return "", fmt.Sprintf("O campo history[%d].role deve ser \"user\" ou \"assistant\".", position)
		}
		if strings.TrimSpace(entry.Content) == "" {
			return "", fmt.Sprintf("O campo history[%d].content não pode ser vazio.", position)
		}
		if utf8.RuneCountInString(entry.Content) > maxHistoryContentRunes {
			return "", fmt.Sprintf("O campo history[%d].content deve ter no máximo %d caracteres.", position, maxHistoryContentRunes)
		}
	}
	return question, ""
}

// writeNotFound streams the plan's not-found answer without calling the model
// and reports zero usage rather than estimating tokens or cost.
func (h *Handler) writeNotFound(ctx context.Context, c *gin.Context, meta metaEvent, started time.Time) {
	setSSEHeaders(c)
	if err := writeActiveEvent(ctx, c.Writer, "meta", meta); err != nil {
		return
	}
	if err := writeActiveEvent(ctx, c.Writer, "sources", []sourceEvent{}); err != nil {
		return
	}
	if err := writeActiveEvent(ctx, c.Writer, "token", tokenEvent{Text: rag.NotFoundSentence}); err != nil {
		return
	}
	_ = writeActiveEvent(ctx, c.Writer, "done", doneEvent{
		Usage:     &llm.Usage{},
		LatencyMS: time.Since(started).Milliseconds(),
		NotFound:  true,
	})
}

func setSSEHeaders(c *gin.Context) {
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
}

// writeActiveEvent suppresses writes after the request context is cancelled.
func writeActiveEvent(ctx context.Context, w http.ResponseWriter, name string, data any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeEvent(w, name, data)
}

// writeEvent writes and flushes one SSE event using the exact framing required
// by the API contract. JSON encoding keeps every data payload on one line.
func writeEvent(w http.ResponseWriter, name string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode %s event: %w", name, err)
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("response writer does not support SSE flushing")
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, payload); err != nil {
		return fmt.Errorf("write %s event: %w", name, err)
	}
	flusher.Flush()
	return nil
}

func jsonError(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}

// writeLawFilterError maps an unknown law slug to 400 and any other resolution
// failure to 500.
func writeLawFilterError(c *gin.Context, err error) {
	var unknown *rag.UnknownLawError
	if errors.As(err, &unknown) {
		if unknown.Slug == "" {
			jsonError(c, http.StatusBadRequest, "O campo laws não pode conter slugs vazios.")
			return
		}
		jsonError(c, http.StatusBadRequest, fmt.Sprintf("O campo laws contém uma lei não indexada: %s.", unknown.Slug))
		return
	}
	jsonError(c, http.StatusInternalServerError, "Não foi possível validar as leis solicitadas.")
}
