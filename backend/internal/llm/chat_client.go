package llm

import (
	"context"
	"fmt"
	"strings"

	"leirag/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
)

const condenseTemperature = 0.0

// OpenCodeChat implements ChatStreamer through the OpenCode Go OpenAI-compatible
// API. Model, base URL and API key all come from config.Config.
type OpenCodeChat struct {
	client        *openai.Client
	model         string
	condenseModel string
}

var _ ChatStreamer = (*OpenCodeChat)(nil)

// NewOpenCodeChatStreamer builds a chat client from the application config.
// Stream uses CHAT_MODEL; Complete uses CONDENSE_MODEL, falling back to
// CHAT_MODEL when no separate condense model is configured.
func NewOpenCodeChatStreamer(cfg config.Config) (*OpenCodeChat, error) {
	if err := cfg.RequireLLM(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.ChatModel) == "" {
		return nil, fmt.Errorf("invalid ChatModel: must not be empty")
	}
	condenseModel := cfg.CondenseModel
	if strings.TrimSpace(condenseModel) == "" {
		condenseModel = cfg.ChatModel
	}
	client := openai.NewClient(
		option.WithAPIKey(cfg.OpenCodeAPIKey),
		option.WithBaseURL(cfg.OpenCodeBaseURL),
		option.WithMaxRetries(0),
	)
	return &OpenCodeChat{
		client:        &client,
		model:         cfg.ChatModel,
		condenseModel: condenseModel,
	}, nil
}

// Stream forwards only non-empty delta.content values to onToken. Reasoning
// and other delta fields never reach the callback. Returning an error from
// onToken stops the upstream stream and propagates that error.
func (c *OpenCodeChat) Stream(ctx context.Context, req ChatRequest, onToken func(string) error) (Usage, error) {
	if onToken == nil {
		return Usage{}, fmt.Errorf("chat token callback is nil")
	}
	if err := validateChatRequest(ctx, req); err != nil {
		return Usage{}, err
	}
	messages, err := buildChatMessages(req.Messages)
	if err != nil {
		return Usage{}, err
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
		return Usage{}, fmt.Errorf("start chat stream: %w", err)
	}
	defer stream.Close()

	var usage Usage
	for stream.Next() {
		chunk := stream.Current()
		if chunk.Usage.JSON.PromptTokens.Valid() || chunk.Usage.JSON.CompletionTokens.Valid() {
			usage = usageFromCompletion(chunk.Usage)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		text := chunk.Choices[0].Delta.Content
		if text == "" {
			continue
		}
		if err := onToken(text); err != nil {
			return usage, fmt.Errorf("handle chat token: %w", err)
		}
	}
	if err := stream.Err(); err != nil {
		return usage, fmt.Errorf("read chat stream: %w", err)
	}
	return usage, nil
}

// Complete makes a non-streaming chat request and returns only message content.
// It is intended for question condensing; no condensing logic lives in this
// client. Provider reasoning is ignored.
func (c *OpenCodeChat) Complete(ctx context.Context, req ChatRequest) (string, Usage, error) {
	if err := validateChatRequest(ctx, req); err != nil {
		return "", Usage{}, err
	}
	messages, err := buildChatMessages(req.Messages)
	if err != nil {
		return "", Usage{}, err
	}

	res, err := c.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Messages:    messages,
		Model:       c.condenseModel,
		Temperature: param.NewOpt(condenseTemperature),
	},
		option.WithHeader("x-opencode-session", req.ConversationID),
		option.WithHeader("User-Agent", chatUserAgent),
	)
	if err != nil {
		return "", Usage{}, fmt.Errorf("chat completion: %w", err)
	}
	if res == nil {
		return "", Usage{}, fmt.Errorf("chat completion returned no response")
	}

	usage := usageFromCompletion(res.Usage)
	if len(res.Choices) == 0 {
		return "", usage, fmt.Errorf("chat completion has no choices")
	}
	return res.Choices[0].Message.Content, usage, nil
}
