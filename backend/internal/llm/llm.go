package llm

import "context"

// Usage is the token usage reported by the provider. Cost stays nil when the
// provider does not report one; no tokens or cost are estimated.
type Usage struct {
	PromptTokens     int64    `json:"prompt_tokens"`
	CompletionTokens int64    `json:"completion_tokens"`
	Cost             *float64 `json:"cost,omitempty"`
}

// Embedder converts texts into one embedding vector per input, in input order,
// and returns the token usage reported by the provider.
type Embedder interface {
	Embed(ctx context.Context, inputs []string) ([][]float32, Usage, error)
}

// ChatStreamer streams answer tokens or completes a non-streaming chat request.
// Only message content is returned; provider reasoning is ignored.
type ChatStreamer interface {
	Stream(ctx context.Context, req ChatRequest, onToken func(string) error) (Usage, error)
	Complete(ctx context.Context, req ChatRequest) (string, Usage, error)
}
