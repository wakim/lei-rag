package rag

import (
	"context"
	"fmt"
	"strings"
	"time"

	"leirag/internal/llm"
)

const (
	condenseTimeout = 5 * time.Second
	// summaryTimeout is longer than condenseTimeout: summarizing several turns
	// with the current reasoning model takes tens of seconds, and a timeout only
	// postpones folding to the next request.
	summaryTimeout = 30 * time.Second
)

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
	return CondenseWithSummary(ctx, question, "", history, historyTurns, streamer, conversationID)
}

// CondenseWithSummary is Condense with an optional rolling summary of the
// turns that already left the history window (task 9.9). An empty summary
// produces exactly the Condense prompt.
func CondenseWithSummary(
	ctx context.Context,
	question string,
	summary string,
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
			{Role: "user", Content: condensePrompt(question, summary, truncated)},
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

// condensePrompt builds the exact condensing request from PLAN §7. A
// non-empty summary adds a <resumo> block before the history (task 9.9).
func condensePrompt(question, summary string, history []Turn) string {
	var b strings.Builder
	b.WriteString("Reescreva a última pergunta do usuário como uma pergunta independente e completa, em português,\n")
	b.WriteString("usando o histórico apenas para resolver referências (ex.: \"isso\", \"e se\", \"nesse caso\").\n")
	b.WriteString("Não responda a pergunta. Retorne somente a pergunta reescrita.\n")
	if summary = strings.TrimSpace(summary); summary != "" {
		b.WriteString("\n<resumo>\n")
		b.WriteString(summary)
		b.WriteString("\n</resumo>\n")
	}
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

// SummarizeHistory folds the messages that left the history window into a
// rolling summary (task 9.9). It makes one non-streaming chat call through
// ChatStreamer.Complete with summaryTimeout. Bracketed citations are
// removed from the result so the answer model cannot cite an article from the
// summary instead of the retrieved context, and the result is cut to
// maxRunes. On failure the previous summary is returned with the error.
func SummarizeHistory(
	ctx context.Context,
	previous string,
	dropped []Turn,
	maxRunes int,
	streamer llm.ChatStreamer,
	conversationID string,
) (string, error) {
	previous = strings.TrimSpace(previous)
	if len(dropped) == 0 {
		return previous, nil
	}
	if streamer == nil {
		return previous, fmt.Errorf("summarize history: chat streamer is nil")
	}
	ctx, cancel := context.WithTimeout(ctx, summaryTimeout)
	defer cancel()

	reply, _, err := streamer.Complete(ctx, llm.ChatRequest{
		ConversationID: conversationID,
		Messages:       []llm.ChatMessage{{Role: "user", Content: summaryPrompt(previous, dropped, maxRunes)}},
	})
	if err != nil {
		return previous, fmt.Errorf("summarize history: %w", err)
	}
	summary := strings.Join(strings.Fields(citationRE.ReplaceAllString(reply, "")), " ")
	if summary == "" {
		return previous, fmt.Errorf("summarize history: empty response")
	}
	return truncateRunes(summary, maxRunes), nil
}

func summaryPrompt(previous string, dropped []Turn, maxRunes int) string {
	var b strings.Builder
	b.WriteString("Atualize o resumo de uma conversa sobre legislação brasileira, em português.\n")
	fmt.Fprintf(&b, "Em no máximo %d caracteres, mantenha a situação descrita pelo usuário (partes, fatos, ", maxRunes)
	b.WriteString("prazos), as leis e os temas discutidos e as conclusões principais.\n")
	b.WriteString("Não inclua citações entre colchetes. Retorne somente o resumo.\n")
	if previous != "" {
		b.WriteString("\n<resumo_anterior>\n")
		b.WriteString(previous)
		b.WriteString("\n</resumo_anterior>\n")
	}
	b.WriteString("\n<novas_mensagens>\n")
	for _, turn := range dropped {
		b.WriteString(condenseRole(turn.Role))
		b.WriteString(": ")
		b.WriteString(turn.Content)
		b.WriteString("\n")
	}
	b.WriteString("</novas_mensagens>")
	return b.String()
}
