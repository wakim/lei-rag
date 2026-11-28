package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"leirag/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/packages/ssestream"
)

const (
	// Version is the project version used in the User-Agent of provider calls.
	Version = "0.1.0"
	// chatUserAgent identifies this project to the provider.
	chatUserAgent   = "lei-rag/" + Version
	chatTemperature = 0.2
)

// ChatMessage is one message in the answer prompt. Only the roles used by the
// answer path are supported here.
type ChatMessage struct {
	Role    string
	Content string
}

// ChatRequest carries the prompt and the conversation id used as the provider
// session header.
type ChatRequest struct {
	ConversationID string
	Messages       []ChatMessage
}

// ChatUsage is an alias kept for the pre-5.5 HTTP handler.
type ChatUsage = Usage

// ChatStream iterates over the content deltas of one upstream chat call.
// Reasoning deltas are never exposed through Text.
type ChatStream interface {
	Next() bool
	Text() string
	Usage() ChatUsage
	Err() error
	Close() error
}

// LegacyChatStreamer opens a streaming chat completion. Opening the stream is a
// separate step so setup failures can be reported as plain HTTP errors before
// any SSE response is started. The current POST /api/ask handler uses this
// contract until task 5.5 replaces it.
type LegacyChatStreamer interface {
	Stream(ctx context.Context, req ChatRequest) (ChatStream, error)
}

// legacyOpenCodeChat is the iterator-based client used by the existing handler.
// Model, base URL and API key all come from config.Config.
type legacyOpenCodeChat struct {
	client *openai.Client
	model  string
}

var _ LegacyChatStreamer = (*legacyOpenCodeChat)(nil)

// NewLegacyOpenCodeChatStreamer builds the iterator-based client required by
// the current POST /api/ask handler.
func NewLegacyOpenCodeChatStreamer(cfg config.Config) (LegacyChatStreamer, error) {
	return newLegacyOpenCodeChat(cfg)
}

func newLegacyOpenCodeChat(cfg config.Config) (*legacyOpenCodeChat, error) {
	if err := cfg.RequireLLM(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.ChatModel) == "" {
		return nil, fmt.Errorf("invalid ChatModel: must not be empty")
	}
	client := openai.NewClient(
		option.WithAPIKey(cfg.OpenCodeAPIKey),
		option.WithBaseURL(cfg.OpenCodeBaseURL),
		option.WithMaxRetries(0),
	)
	return &legacyOpenCodeChat{client: &client, model: cfg.ChatModel}, nil
}

// Stream opens the upstream request and returns an iterator over its deltas.
// An error here means no stream was established, so callers can still answer
// with a normal JSON error.
func (c *legacyOpenCodeChat) Stream(ctx context.Context, req ChatRequest) (ChatStream, error) {
	if err := validateChatRequest(ctx, req); err != nil {
		return nil, err
	}
	messages, err := buildChatMessages(req.Messages)
	if err != nil {
		return nil, err
	}

	stream := c.client.Chat.Completions.NewStreaming(ctx, openai.ChatCompletionNewParams{
		Messages:      messages,
		Model:         c.model,
		Temperature:   param.NewOpt(chatTemperature),
		StreamOptions: openai.ChatCompletionStreamOptionsParam{IncludeUsage: param.NewOpt(true)},
	},
		option.WithHeader("x-opencode-session", req.ConversationID),
		option.WithHeader("User-Agent", chatUserAgent),
	)
	if err := stream.Err(); err != nil {
		_ = stream.Close()
		return nil, fmt.Errorf("start chat stream: %w", err)
	}
	return &openCodeChatStream{stream: stream}, nil
}

func validateChatRequest(ctx context.Context, req ChatRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(req.ConversationID) == "" {
		return fmt.Errorf("conversation id is empty")
	}
	if len(req.Messages) == 0 {
		return fmt.Errorf("chat request has no messages")
	}
	return nil
}

func buildChatMessages(messages []ChatMessage) ([]openai.ChatCompletionMessageParamUnion, error) {
	params := make([]openai.ChatCompletionMessageParamUnion, 0, len(messages))
	for i, message := range messages {
		switch message.Role {
		case "system":
			params = append(params, openai.SystemMessage(message.Content))
		case "user":
			params = append(params, openai.UserMessage(message.Content))
		case "assistant":
			params = append(params, openai.AssistantMessage(message.Content))
		default:
			return nil, fmt.Errorf("message %d has unsupported role %q", i, message.Role)
		}
	}
	return params, nil
}

// openCodeChatStream adapts the SDK stream to ChatStream. It deliberately reads
// only delta.content from each chunk: other delta fields, including reasoning,
// are ignored.
type openCodeChatStream struct {
	stream *ssestream.Stream[openai.ChatCompletionChunk]
	usage  ChatUsage
}

var _ ChatStream = (*openCodeChatStream)(nil)

func (s *openCodeChatStream) Next() bool {
	if !s.stream.Next() {
		return false
	}
	s.captureUsage(s.stream.Current())
	return true
}

func (s *openCodeChatStream) Text() string {
	chunk := s.stream.Current()
	if len(chunk.Choices) == 0 {
		return ""
	}
	return chunk.Choices[0].Delta.Content
}

func (s *openCodeChatStream) Usage() ChatUsage {
	return s.usage
}

func (s *openCodeChatStream) Err() error {
	return s.stream.Err()
}

// Close releases the upstream response body. The SDK stream closes itself at
// the end of iteration, and Close is idempotent, so early returns are safe.
func (s *openCodeChatStream) Close() error {
	return s.stream.Close()
}

// captureUsage records provider usage only when the provider actually reported
// it. A cost is forwarded only when present as a finite JSON number.
func (s *openCodeChatStream) captureUsage(chunk openai.ChatCompletionChunk) {
	if !chunk.Usage.JSON.PromptTokens.Valid() && !chunk.Usage.JSON.CompletionTokens.Valid() {
		return
	}
	s.usage = usageFromCompletion(chunk.Usage)
}

func usageFromCompletion(reported openai.CompletionUsage) Usage {
	if !reported.JSON.PromptTokens.Valid() && !reported.JSON.CompletionTokens.Valid() {
		return Usage{}
	}
	usage := Usage{
		PromptTokens:     reported.PromptTokens,
		CompletionTokens: reported.CompletionTokens,
	}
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
