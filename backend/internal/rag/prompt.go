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
