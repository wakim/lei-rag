package rag

import (
	"fmt"
	"strings"
)

// systemPrompt is the exact set of answer rules from the plan. It is sent as
// the system message for a first-turn answer.
const systemPrompt = `Você é um assistente que responde perguntas sobre legislação federal brasileira.
Regras:
- Responda APENAS com base nos trechos fornecidos em <contexto>.
- Se os trechos não forem suficientes, diga que não encontrou a resposta nas leis indexadas.
- Cite cada afirmação no formato [SIGLA, art. N] usando apenas artigos do contexto.
- Responda em português, de forma clara e objetiva.
- Não dê aconselhamento jurídico; informe que a resposta é informativa.`

// messageSystemPrompt is the exact system prompt from the plan for the
// multi-message answer path. BuildPrompt keeps its original legacy text.
const messageSystemPrompt = `Você é um assistente que responde perguntas sobre legislação federal brasileira.
Regras:
- Responda APENAS com base nos trechos fornecidos em <contexto>.
- Se os trechos não forem suficientes, responda exatamente:
  "Não encontrei a resposta nas leis indexadas."
- Cite cada afirmação no formato [SIGLA, art. N] usando apenas artigos do contexto.
- Responda em português, de forma clara e objetiva.
- Não dê aconselhamento jurídico; informe que a resposta é informativa.`

// Turn is one user or assistant message supplied as conversation history.
type Turn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Message is one message sent to the chat model.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Prompt is the pair of messages sent to the chat model. Keeping both fields
// explicit makes the boundary between instructions and retrieval context clear.
type Prompt struct {
	System string
	User   string
}

// BuildPrompt formats retrieved chunks as numbered context blocks followed by
// the original question. History and question condensing belong to later work.
func BuildPrompt(question string, results []Result) Prompt {
	var b strings.Builder
	b.WriteString("<contexto>\n")
	for i, result := range results {
		fmt.Fprintf(&b, "[%d] %s, %s (%s)\n", i+1, result.LawShortName, result.Article, result.Path)
		b.WriteString(result.Content)
		b.WriteString("\n")
	}
	b.WriteString("</contexto>\n\n")
	fmt.Fprintf(&b, "Pergunta: %s", question)
	return Prompt{System: systemPrompt, User: b.String()}
}

// BuildMessages builds the system message, recent history and numbered
// retrieval context required by the answer path. History is preserved as given;
// truncation and question condensing are handled separately.
func BuildMessages(question string, history []Turn, results []Result) []Message {
	return BuildMessagesWithSummary(question, "", history, results)
}

// summaryMessagePrefix introduces the rolling conversation summary (task 9.9)
// as a second system message. It is conversation context, never a source.
const summaryMessagePrefix = "Resumo da conversa anterior (apenas contexto da conversa; não é fonte para citações):\n"

// BuildMessagesWithSummary is BuildMessages with an optional rolling summary
// of turns that left the history window, sent as a second system message
// before the recent history. An empty summary produces exactly BuildMessages.
func BuildMessagesWithSummary(question, summary string, history []Turn, results []Result) []Message {
	messages := make([]Message, 0, len(history)+3)
	messages = append(messages, Message{Role: "system", Content: messageSystemPrompt})
	if summary = strings.TrimSpace(summary); summary != "" {
		messages = append(messages, Message{Role: "system", Content: summaryMessagePrefix + summary})
	}
	for _, turn := range history {
		messages = append(messages, Message{Role: turn.Role, Content: turn.Content})
	}
	messages = append(messages, Message{Role: "user", Content: buildContextMessage(question, results)})
	return messages
}

func buildContextMessage(question string, results []Result) string {
	var b strings.Builder
	b.WriteString("<contexto>\n")
	for i, result := range results {
		fmt.Fprintf(&b, "[%d] %s, %s (%s)\n", i+1, result.LawShortName, result.Article, result.Path)
		b.WriteString(result.Content)
		b.WriteString("\n")
	}
	b.WriteString("</contexto>\n\n")
	fmt.Fprintf(&b, "Pergunta: %s", question)
	return b.String()
}
