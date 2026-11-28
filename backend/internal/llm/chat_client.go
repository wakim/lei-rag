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

// OpenCodeChat implements the callback-based ChatStreamer contract. It shares
// the upstream streaming implementation with the legacy iterator client so the
// existing POST /api/ask behavior remains unchanged until task 5.5.
type OpenCodeChat struct {
	streamer      *legacyOpenCodeChat
	condenseModel string
}

var _ ChatStreamer = (*OpenCodeChat)(nil)

// NewOpenCodeChatStreamer builds a chat client from the application config.
// Stream uses CHAT_MODEL; Complete uses CONDENSE_MODEL, falling back to
// CHAT_MODEL when no separate condense model is configured.
func NewOpenCodeChatStreamer(cfg config.Config) (*OpenCodeChat, error) {
	streamer, err := newLegacyOpenCodeChat(cfg)
	if err != nil {
		return nil, err
	}
	condenseModel := cfg.CondenseModel
	if strings.TrimSpace(condenseModel) == "" {
		condenseModel = cfg.ChatModel
	}
	return &OpenCodeChat{streamer: streamer, condenseModel: condenseModel}, nil
}

// Stream forwards only non-empty delta.content values to onToken. Reasoning
// and other delta fields never reach the callback. Returning from onToken stops
// the upstream stream and propagates its error.
func (c *OpenCodeChat) Stream(ctx context.Context, req ChatRequest, onToken func(string) error) (Usage, error) {
	if onToken == nil {
		return Usage{}, fmt.Errorf("chat token callback is nil")
	}
	stream, err := c.streamer.Stream(ctx, req)
	if err != nil {
		return Usage{}, err
	}
	defer stream.Close()

	for stream.Next() {
		text := stream.Text()
		if text == "" {
			continue
		}
		if err := onToken(text); err != nil {
			return stream.Usage(), fmt.Errorf("handle chat token: %w", err)
		}
	}
	usage := stream.Usage()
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

	res, err := c.streamer.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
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
