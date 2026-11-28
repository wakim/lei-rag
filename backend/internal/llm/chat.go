package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/openai/openai-go/v3"
)

const (
	// Version is the project version used in the User-Agent of provider calls.
	Version = "0.1.0"
	// chatUserAgent identifies this project to the provider.
	chatUserAgent   = "lei-rag/" + Version
	chatTemperature = 0.2
)

// ChatMessage is one message in a chat request.
type ChatMessage struct {
	Role    string
	Content string
}

// ChatRequest carries the messages and conversation id used as the provider
// session header.
type ChatRequest struct {
	ConversationID string
	Messages       []ChatMessage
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

// usageFromCompletion records provider usage only when the provider actually
// reported it. A cost is forwarded only when present as a finite JSON number.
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
