// Package llm contains the OpenCode Go clients used by the ingestion and
// retrieval pipelines. This file implements the embeddings client only.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"leirag/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
)

const (
	// maxBatchInputs is the largest number of texts sent in one upstream request.
	maxBatchInputs = 64
	// maxRetries counts retries after the initial attempt of a batch request.
	maxRetries     = 5
	initialBackoff = time.Second
)

// OpenCodeEmbedder embeds text through the OpenCode Go OpenAI-compatible API.
// The model, dimensions and base URL all come from config.Config.
type OpenCodeEmbedder struct {
	client *openai.Client
	model  string
	dims   int
}

var _ Embedder = (*OpenCodeEmbedder)(nil)

// NewOpenCodeEmbedder builds an Embedder from the application configuration.
func NewOpenCodeEmbedder(cfg config.Config) (*OpenCodeEmbedder, error) {
	if err := cfg.RequireLLM(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.EmbedModel) == "" {
		return nil, fmt.Errorf("invalid EmbedModel: must not be empty")
	}
	if cfg.EmbedDims <= 0 {
		return nil, fmt.Errorf("invalid EmbedDims: must be greater than 0, got %d", cfg.EmbedDims)
	}

	client := openai.NewClient(
		option.WithAPIKey(cfg.OpenCodeAPIKey),
		option.WithBaseURL(cfg.OpenCodeBaseURL),
		// Retries are handled in createBatch so that only 429/5xx/network errors
		// are retried; the SDK must not retry underneath that policy.
		option.WithMaxRetries(0),
	)
	return &OpenCodeEmbedder{
		client: &client,
		model:  cfg.EmbedModel,
		dims:   cfg.EmbedDims,
	}, nil
}

// Embed embeds texts in batches of at most maxBatchInputs and returns the
// vectors in the same order as the inputs. Usage is summed over successful
// upstream requests. Empty input makes no request.
func (e *OpenCodeEmbedder) Embed(ctx context.Context, inputs []string) ([][]float32, Usage, error) {
	if len(inputs) == 0 {
		return [][]float32{}, Usage{}, nil
	}
	for i, input := range inputs {
		if input == "" {
			return nil, Usage{}, fmt.Errorf("embed input %d is empty", i)
		}
	}

	out := make([][]float32, len(inputs))
	var usage Usage
	for start := 0; start < len(inputs); start += maxBatchInputs {
		end := min(start+maxBatchInputs, len(inputs))
		if err := ctx.Err(); err != nil {
			return nil, Usage{}, err
		}
		vectors, batchUsage, err := e.embedBatch(ctx, inputs[start:end])
		if err != nil {
			return nil, Usage{}, fmt.Errorf("embed inputs %d-%d: %w", start, end-1, err)
		}
		copy(out[start:end], vectors)
		addUsage(&usage, batchUsage)
	}
	return out, usage, nil
}

// embedBatch sends one batch, splitting it in half when the provider rejects
// it as too large. Each half occupies its original position, so concatenating
// the successful results preserves order without dropping or duplicating a
// vector. A single input that is still rejected fails instead of splitting
// forever.
func (e *OpenCodeEmbedder) embedBatch(ctx context.Context, batch []string) ([][]float32, Usage, error) {
	res, status, err := e.createBatch(ctx, batch)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, Usage{}, ctxErr
		}
		if len(batch) > 1 && (status == http.StatusRequestEntityTooLarge || status == http.StatusBadRequest) {
			slog.Debug("splitting embeddings batch", "inputs", len(batch), "status", status)
			mid := len(batch) / 2
			left, leftUsage, err := e.embedBatch(ctx, batch[:mid])
			if err != nil {
				return nil, Usage{}, err
			}
			right, rightUsage, err := e.embedBatch(ctx, batch[mid:])
			if err != nil {
				return nil, Usage{}, err
			}
			vectors := make([][]float32, 0, len(batch))
			vectors = append(vectors, left...)
			vectors = append(vectors, right...)
			var usage Usage
			addUsage(&usage, leftUsage)
			addUsage(&usage, rightUsage)
			return vectors, usage, nil
		}
		return nil, Usage{}, err
	}

	vectors, err := e.decodeBatch(batch, res)
	if err != nil {
		return nil, Usage{}, err
	}
	usage := usageFromEmbedding(res.Usage)
	slog.Debug("embeddings batch complete", "inputs", len(batch), "prompt_tokens", usage.PromptTokens)
	return vectors, usage, nil
}

// createBatch makes one upstream request, retrying only rate limits (429),
// server errors (5xx) and network/transport errors with exponential backoff.
// Context cancellation stops both in-flight requests and backoff waits; other
// failures fail immediately. The returned status is zero when no HTTP response
// was received.
func (e *OpenCodeEmbedder) createBatch(ctx context.Context, batch []string) (*openai.CreateEmbeddingResponse, int, error) {
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		var httpRes *http.Response
		res, err := e.client.Embeddings.New(ctx, openai.EmbeddingNewParams{
			Input:      openai.EmbeddingNewParamsInputUnion{OfArrayOfStrings: batch},
			Model:      e.model,
			Dimensions: param.NewOpt(int64(e.dims)),
		}, option.WithResponseInto(&httpRes))
		if err == nil {
			return res, responseStatus(httpRes), nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, responseStatus(httpRes), ctxErr
		}

		status := responseStatus(httpRes)
		if status == 0 {
			status = apiErrorStatus(err)
		}
		if !retryable(status, err) || attempt == maxRetries {
			return nil, status, fmt.Errorf("embeddings request failed: %w", err)
		}
		delay := backoff(attempt)
		slog.Warn("retrying embeddings request",
			"attempt", attempt+1, "status", status, "delay_ms", delay.Milliseconds())
		if err := wait(ctx, delay); err != nil {
			return nil, status, fmt.Errorf("embeddings retry cancelled: %w", err)
		}
	}
}

// decodeBatch checks the provider response and maps embeddings back to their
// input positions using the returned index, so caller order is preserved.
func (e *OpenCodeEmbedder) decodeBatch(batch []string, res *openai.CreateEmbeddingResponse) ([][]float32, error) {
	if res == nil {
		return nil, fmt.Errorf("nil embeddings response")
	}
	if len(res.Data) != len(batch) {
		return nil, fmt.Errorf("got %d embeddings for %d inputs", len(res.Data), len(batch))
	}

	out := make([][]float32, len(batch))
	seen := make([]bool, len(batch))
	for position, item := range res.Data {
		if !item.JSON.Index.Valid() {
			return nil, fmt.Errorf("embedding at response position %d has no valid index", position)
		}
		if item.Index < 0 || item.Index >= int64(len(batch)) {
			return nil, fmt.Errorf("embedding index %d out of range for %d inputs", item.Index, len(batch))
		}
		i := int(item.Index)
		if seen[i] {
			return nil, fmt.Errorf("duplicate embedding index %d", i)
		}
		seen[i] = true
		if len(item.Embedding) != e.dims {
			return nil, fmt.Errorf("embedding %d has %d dimensions, want %d", i, len(item.Embedding), e.dims)
		}
		vec := make([]float32, e.dims)
		for j, value := range item.Embedding {
			converted := float32(value)
			if math.IsNaN(float64(converted)) || math.IsInf(float64(converted), 0) {
				return nil, fmt.Errorf("embedding %d has non-finite value at position %d", i, j)
			}
			vec[j] = converted
		}
		out[i] = vec
	}
	return out, nil
}

func usageFromEmbedding(reported openai.CreateEmbeddingResponseUsage) Usage {
	if !reported.JSON.PromptTokens.Valid() {
		return Usage{}
	}
	usage := Usage{PromptTokens: reported.PromptTokens}
	var extra struct {
		Cost *float64 `json:"cost"`
	}
	if raw := reported.RawJSON(); raw != "" {
		_ = json.Unmarshal([]byte(raw), &extra)
	}
	if extra.Cost != nil && !math.IsNaN(*extra.Cost) && !math.IsInf(*extra.Cost, 0) {
		usage.Cost = extra.Cost
	}
	return usage
}

func addUsage(total *Usage, next Usage) {
	total.PromptTokens += next.PromptTokens
	total.CompletionTokens += next.CompletionTokens
	if next.Cost != nil {
		cost := *next.Cost
		if total.Cost != nil {
			cost += *total.Cost
		}
		total.Cost = &cost
	}
}

func responseStatus(res *http.Response) int {
	if res == nil {
		return 0
	}
	return res.StatusCode
}

func apiErrorStatus(err error) int {
	var apiErr *openai.Error
	if errors.As(err, &apiErr) && apiErr != nil {
		return apiErr.StatusCode
	}
	return 0
}

// retryable reports whether a failed request is safe to replay under PLAN §6.
// HTTP failures other than 429/5xx are not retried; without an HTTP error
// status, only network/transport failures are retried.
func retryable(status int, err error) bool {
	if status == http.StatusTooManyRequests || (status >= http.StatusInternalServerError && status < 600) {
		return true
	}
	if status >= http.StatusMultipleChoices {
		return false
	}
	return isNetworkError(err)
}

// isNetworkError excludes deterministic URL/setup/policy failures while
// recognizing connection, DNS, timeout, protocol and truncated-response
// transport failures.
func isNetworkError(err error) bool {
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr != nil {
		// http.Client.Do wraps request-execution failures in *url.Error, even
		// when the underlying protocol error does not implement net.Error.
		return !deterministicRequestError(urlErr)
	}
	var protocolErr *http.ProtocolError
	if errors.As(err, &protocolErr) {
		return true
	}
	var networkErr net.Error
	return errors.As(err, &networkErr)
}

// deterministicRequestError identifies URL parsing, SDK/client policy and
// request-setup failures that replaying the same request cannot fix.
func deterministicRequestError(err *url.Error) bool {
	if err == nil || err.Op == "parse" || err.Err == nil {
		return true
	}
	message := err.Err.Error()
	switch {
	case strings.HasPrefix(message, "requestconfig:"),
		strings.HasPrefix(message, "failed to parse Location header "),
		message == "stopped after 10 redirects",
		strings.HasPrefix(message, "unsupported protocol scheme"),
		strings.HasPrefix(message, "net/http: invalid method "),
		strings.HasPrefix(message, "net/http: invalid header "),
		strings.HasPrefix(message, "net/http: invalid trailer "),
		message == "http: no Host in request URL",
		message == "http: nil Request.URL":
		return true
	default:
		return false
	}
}

// backoff returns the delay before each retry: 1 s, 2 s, 4 s, 8 s, 16 s.
func backoff(retry int) time.Duration {
	return initialBackoff << retry
}

// wait sleeps for delay, or returns early when the context is cancelled.
func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
