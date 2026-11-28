// Package llm contains the OpenCode Go clients used by the ingestion and
// retrieval pipelines. This file implements the embeddings client only.
package llm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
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
	maxRetries     = 3
	initialBackoff = 500 * time.Millisecond
	maxBackoff     = 8 * time.Second
)

// Embedder converts texts into one embedding vector per input, in input order.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// EmbedResult pairs the vectors with the token usage actually reported by the
// provider. No token count is estimated by this package.
type EmbedResult struct {
	Vectors      [][]float32
	PromptTokens int64
}

// UsageEmbedder is an Embedder that also exposes provider token usage. It is an
// optional extension: callers that only need vectors keep using Embedder.
// Embed and EmbedWithUsage return the same vectors for the same inputs.
type UsageEmbedder interface {
	Embedder
	EmbedWithUsage(ctx context.Context, texts []string) (EmbedResult, error)
}

// OpenCodeEmbedder embeds text through the OpenCode Go OpenAI-compatible API.
// The model, dimensions and base URL all come from config.Config.
type OpenCodeEmbedder struct {
	client *openai.Client
	model  string
	dims   int
}

var (
	_ Embedder      = (*OpenCodeEmbedder)(nil)
	_ UsageEmbedder = (*OpenCodeEmbedder)(nil)
)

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
		// Retries are handled in createBatch so that only 429/5xx are retried;
		// the SDK must not retry underneath that policy.
		option.WithMaxRetries(0),
	)
	return &OpenCodeEmbedder{
		client: &client,
		model:  cfg.EmbedModel,
		dims:   cfg.EmbedDims,
	}, nil
}

// Embed embeds texts in batches of at most maxBatchInputs and returns the
// vectors in the same order as the inputs. An empty input makes no request.
func (e *OpenCodeEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	result, err := e.EmbedWithUsage(ctx, texts)
	if err != nil {
		return nil, err
	}
	return result.Vectors, nil
}

// EmbedWithUsage behaves like Embed and additionally returns the prompt tokens
// reported by the provider, summed over all batches. It never estimates usage.
func (e *OpenCodeEmbedder) EmbedWithUsage(ctx context.Context, texts []string) (EmbedResult, error) {
	if len(texts) == 0 {
		return EmbedResult{Vectors: [][]float32{}}, nil
	}
	for i, text := range texts {
		if text == "" {
			return EmbedResult{}, fmt.Errorf("embed input %d is empty", i)
		}
	}

	out := make([][]float32, len(texts))
	var promptTokens int64
	for start := 0; start < len(texts); start += maxBatchInputs {
		end := min(start+maxBatchInputs, len(texts))
		if err := ctx.Err(); err != nil {
			return EmbedResult{}, err
		}
		res, err := e.createBatch(ctx, texts[start:end])
		if err != nil {
			return EmbedResult{}, fmt.Errorf("embed inputs %d-%d: %w", start, end-1, err)
		}
		vectors, err := e.decodeBatch(texts[start:end], res)
		if err != nil {
			return EmbedResult{}, fmt.Errorf("embed inputs %d-%d: %w", start, end-1, err)
		}
		copy(out[start:end], vectors)
		promptTokens += res.Usage.PromptTokens
		slog.Debug("embeddings batch complete", "inputs", end-start, "prompt_tokens", res.Usage.PromptTokens)
	}
	return EmbedResult{Vectors: out, PromptTokens: promptTokens}, nil
}

// createBatch makes one upstream request, retrying only rate limits (429) and
// server errors (5xx) with exponential backoff. Context cancellation stops
// both in-flight requests and backoff waits; other failures fail immediately.
func (e *OpenCodeEmbedder) createBatch(ctx context.Context, batch []string) (*openai.CreateEmbeddingResponse, error) {
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		res, err := e.client.Embeddings.New(ctx, openai.EmbeddingNewParams{
			Input:      openai.EmbeddingNewParamsInputUnion{OfArrayOfStrings: batch},
			Model:      e.model,
			Dimensions: param.NewOpt(int64(e.dims)),
		})
		if err == nil {
			return res, nil
		}
		lastErr = err
		status, retryable := retryStatus(err)
		if !retryable || attempt == maxRetries {
			return nil, fmt.Errorf("embeddings request failed: %w", lastErr)
		}
		delay := backoff(attempt)
		slog.Warn("retrying embeddings request",
			"attempt", attempt+1, "status", status, "delay_ms", delay.Milliseconds())
		if err := wait(ctx, delay); err != nil {
			return nil, fmt.Errorf("embeddings retry cancelled: %w", err)
		}
	}
	return nil, fmt.Errorf("embeddings request failed: %w", lastErr)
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
	for _, item := range res.Data {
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
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("embedding %d has non-finite value at position %d", i, j)
			}
			vec[j] = float32(value)
		}
		out[i] = vec
	}
	return out, nil
}

// retryStatus reports the HTTP status of an SDK error and whether that status
// is safe to retry. Non-API errors are never retried here.
func retryStatus(err error) (int, bool) {
	var apiErr *openai.Error
	if !errors.As(err, &apiErr) || apiErr == nil {
		return 0, false
	}
	status := apiErr.StatusCode
	return status, status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

// backoff returns the delay before the next retry, with jitter to avoid a
// burst if several batches fail at the same time.
func backoff(retry int) time.Duration {
	delay := initialBackoff << retry
	if delay > maxBackoff {
		delay = maxBackoff
	}
	if jitter := delay / 4; jitter > 0 {
		delay -= time.Duration(rand.Int64N(int64(jitter)))
	}
	return delay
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
