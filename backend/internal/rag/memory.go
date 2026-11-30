package rag

import (
	"context"
	"fmt"
	"strings"
	"time"

	"leirag/internal/llm"
)

const condenseTimeout = 5 * time.Second

// TruncateHistory returns the last historyTurns user/assistant pairs (the last
// 2*historyTurns messages). The result is always a copy, so the caller may
// modify it without changing the request data. A non-positive historyTurns
// keeps no messages.
func TruncateHistory(history []Turn, historyTurns int) []Turn {
	if historyTurns <= 0 {
		return []Turn{}
	}
	// Comparing before doubling also avoids overflowing int for huge values.
	if historyTurns > len(history)/2 {
		out := make([]Turn, len(history))
		copy(out, history)
		return out
	}
	start := len(history) - 2*historyTurns
	out := make([]Turn, 2*historyTurns)
	copy(out, history[start:])
	return out
}

// Condense rewrites a follow-up question into a standalone question using only
// the recent history. It performs a single non-streaming chat call through the
// ChatStreamer's Complete method (which already uses CONDENSE_MODEL and strips
// reasoning). On any failure it returns the fallback question together with
// the error; callers can use the question and ignore the error. Nothing about
// the conversation or the provider is logged.
func Condense(
	ctx context.Context,
	question string,
	history []Turn,
	historyTurns int,
	streamer llm.ChatStreamer,
	conversationID string,
) (string, error) {
	truncated := TruncateHistory(history, historyTurns)
	fallback := condenseFallback(question, truncated)
	if streamer == nil {
		return fallback, fmt.Errorf("condense question: chat streamer is nil")
	}

	ctx, cancel := context.WithTimeout(ctx, condenseTimeout)
	defer cancel()

	answer, _, err := streamer.Complete(ctx, llm.ChatRequest{
		ConversationID: conversationID,
		Messages: []llm.ChatMessage{
			{Role: "user", Content: condensePrompt(question, truncated)},
		},
	})
	if err != nil {
		return fallback, fmt.Errorf("condense question: %w", err)
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return fallback, fmt.Errorf("condense question: empty response")
	}
	return answer, nil
}

// condensePrompt builds the exact condensing request from PLAN §7.
func condensePrompt(question string, history []Turn) string {
	var b strings.Builder
	b.WriteString("Reescreva a última pergunta do usuário como uma pergunta independente e completa, em português,\n")
	b.WriteString("usando o histórico apenas para resolver referências (ex.: \"isso\", \"e se\", \"nesse caso\").\n")
	b.WriteString("Não responda a pergunta. Retorne somente a pergunta reescrita.\n")
	b.WriteString("\n<historico>\n")
	for _, turn := range history {
		b.WriteString(condenseRole(turn.Role))
		b.WriteString(": ")
		b.WriteString(turn.Content)
		b.WriteString("\n")
	}
	b.WriteString("</historico>\n\n")
	b.WriteString("Última pergunta: ")
	b.WriteString(question)
	return b.String()
}

func condenseRole(role string) string {
	switch role {
	case "user":
		return "usuário"
	case "assistant":
		return "assistente"
	default:
		return role
	}
}

// condenseFallback pairs the last user turn in the truncated window with the
// original question. Without a user turn there is nothing to resolve, so the
// question is already standalone.
func condenseFallback(question string, history []Turn) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role != "user" {
			continue
		}
		last := strings.TrimSpace(history[i].Content)
		if last != "" {
			return last + " " + question
		}
	}
	return question
}
