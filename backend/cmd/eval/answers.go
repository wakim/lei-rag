package main

import (
	"context"
	"fmt"
	"strings"

	"leirag/internal/llm"
	"leirag/internal/planalto"
	"leirag/internal/rag"
)

// citationPair is a (law, article) pair used to compare citations with the
// retrieved context and with the expected articles. Law is a lowercase short
// name, matching InvalidCitations' comparison rule and the citation format.
type citationPair struct {
	law     string
	article string
}

// lawCatalog maps a catalog slug (as used in questions.yaml) to the law's
// citation short name (as used in answers and in Result.LawShortName).
type lawCatalog map[string]string

// loadLawCatalog reads the project law catalog; answer mode uses it to resolve
// the eval dataset's slugs without creating aliases.
func loadLawCatalog(path string) (lawCatalog, error) {
	laws, err := planalto.LoadLaws(path)
	if err != nil {
		return nil, err
	}
	catalog := make(lawCatalog, len(laws))
	for _, law := range laws {
		catalog[strings.ToLower(strings.TrimSpace(law.Slug))] = law.ShortName
	}
	return catalog, nil
}

// validateExpectedLaws rejects an eval question whose law slug is not in the
// catalog, so recall never silently counts a question that cannot be resolved.
func validateExpectedLaws(questions []evalQuestion, catalog lawCatalog) error {
	for i, question := range questions {
		for _, expected := range *question.Expect {
			slug := strings.ToLower(strings.TrimSpace(expected.Law))
			if _, ok := catalog[slug]; !ok {
				return fmt.Errorf("pergunta %d (%q): lei %q não está em %s",
					i+1, question.Q, expected.Law, "data/laws.yaml")
			}
		}
	}
	return nil
}

// expectedPairs resolves the dataset's slug-based expectations to the same
// short-name/article pairs used by citations. Callers validate the catalog
// before reporting.
func expectedPairs(expected []expectedArticle, catalog lawCatalog) []citationPair {
	pairs := make([]citationPair, 0, len(expected))
	for _, e := range expected {
		pairs = append(pairs, citationPair{
			law:     strings.ToLower(strings.TrimSpace(catalog[strings.ToLower(strings.TrimSpace(e.Law))])),
			article: e.Article,
		})
	}
	return pairs
}

// retrievedPairs builds the set of law/article pairs present in the retrieved
// context, using the same short-name comparison as InvalidCitations.
func retrievedPairs(results []rag.Result) map[citationPair]struct{} {
	pairs := make(map[citationPair]struct{}, len(results))
	for _, result := range results {
		law := strings.ToLower(strings.TrimSpace(result.LawShortName))
		if law == "" || result.Article == "" {
			continue
		}
		pairs[citationPair{law: law, article: result.Article}] = struct{}{}
	}
	return pairs
}

// citedPairs deduplicates the pairs cited inside one answer. An article label
// that did not normalize is kept with an empty Article so it still counts as a
// cited but invalid pair.
func citedPairs(answer string) map[citationPair]struct{} {
	pairs := make(map[citationPair]struct{})
	for _, citation := range rag.Citations(answer) {
		pairs[citationPair{
			law:     strings.ToLower(strings.TrimSpace(citation.Law)),
			article: citation.Article,
		}] = struct{}{}
	}
	return pairs
}

func citesExpected(pairs map[citationPair]struct{}, expected []citationPair) bool {
	for _, want := range expected {
		if _, ok := pairs[want]; ok {
			return true
		}
	}
	return false
}

// answerUsage accumulates the token usage reported by the answer chat calls.
// Condense usage is not included because Condense discards it.
type answerUsage struct {
	calls            int
	promptTokens     int64
	completionTokens int64
	cost             float64
	costCalls        int
}

func (u *answerUsage) add(usage llm.Usage) {
	u.calls++
	u.promptTokens += usage.PromptTokens
	u.completionTokens += usage.CompletionTokens
	if usage.Cost != nil {
		u.cost += *usage.Cost
		u.costCalls++
	}
}

// generateAnswer mirrors /api/ask's answer path: empty retrieval short-circuits
// to the fixed sentence without a chat call; otherwise the answer prompt gets
// the original question, the truncated history and the retrieved context.
func generateAnswer(
	ctx context.Context,
	streamer llm.ChatStreamer,
	conversationID string,
	question string,
	history []rag.Turn,
	historyTurns int,
	results []rag.Result,
) (string, llm.Usage, error) {
	if len(results) == 0 {
		return rag.NotFoundSentence, llm.Usage{}, nil
	}
	if streamer == nil {
		return "", llm.Usage{}, fmt.Errorf("gerar resposta: chat streamer não configurado")
	}
	messages := rag.BuildMessages(question, rag.TruncateHistory(history, historyTurns), results)
	chatMessages := make([]llm.ChatMessage, len(messages))
	for i, message := range messages {
		chatMessages[i] = llm.ChatMessage{Role: message.Role, Content: message.Content}
	}

	var answer strings.Builder
	usage, err := streamer.Stream(ctx, llm.ChatRequest{
		ConversationID: conversationID,
		Messages:       chatMessages,
	}, func(text string) error {
		answer.WriteString(text)
		return nil
	})
	if err != nil {
		return "", usage, fmt.Errorf("gerar resposta: %w", err)
	}
	return answer.String(), usage, nil
}

// printAnswerReport prints the answer-mode metrics for one set. Retrieval
// metrics stay in printReport; this only adds validity, recall and not-found.
func printAnswerReport(label string, answerable, unanswerable []outcome, catalog lawCatalog) {
	all := make([]outcome, 0, len(answerable)+len(unanswerable))
	all = append(all, answerable...)
	all = append(all, unanswerable...)

	citedAnswers, noCitationAnswers := 0, 0
	totalPairs, validPairs := 0, 0
	recallCited := 0
	notFoundCorrect, notFoundWrong := 0, 0

	for _, o := range all {
		pairs := citedPairs(o.answer)
		if len(pairs) == 0 {
			noCitationAnswers++
		} else {
			citedAnswers++
		}
		retrieved := retrievedPairs(o.results)
		for pair := range pairs {
			totalPairs++
			if _, ok := retrieved[pair]; ok && pair.article != "" {
				validPairs++
			}
		}
		notFound := rag.IsNotFoundAnswer(o.answer)
		if len(o.expected) == 0 {
			if notFound {
				notFoundCorrect++
			}
			continue
		}
		if citesExpected(pairs, expectedPairs(o.expected, catalog)) {
			recallCited++
		}
		if notFound {
			notFoundWrong++
		}
	}

	fmt.Printf("Avaliação de respostas — %s — %d respondíveis, %d sem resposta no corpus\n\n",
		label, len(answerable), len(unanswerable))
	fmt.Println("Validade das citações (pares lei/artigo distintos dentro de cada resposta):")
	if totalPairs == 0 {
		fmt.Println("  Nenhum par citado.")
	} else {
		fmt.Printf("  Pares citados: %d; válidos no contexto: %d (%s); inválidos: %d\n",
			totalPairs, validPairs, decimal(float64(validPairs)/float64(totalPairs)), totalPairs-validPairs)
	}
	fmt.Printf("  Respostas sem nenhuma citação: %d/%d (respostas com citação: %d)\n",
		noCitationAnswers, len(all), citedAnswers)

	fmt.Println("\nCitation recall (respondíveis que citam ao menos um artigo esperado):")
	if len(answerable) == 0 {
		fmt.Println("  Nenhuma pergunta respondível neste conjunto.")
	} else {
		fmt.Printf("  %d/%d (%s)\n", recallCited, len(answerable), decimal(float64(recallCited)/float64(len(answerable))))
	}

	fmt.Println("\nNot-found (mesma normalização do /api/ask):")
	fmt.Printf("  Sem resposta no corpus com a frase fixa: %d/%d\n", notFoundCorrect, len(unanswerable))
	fmt.Printf("  Respondíveis com a frase fixa indevidamente: %d/%d\n", notFoundWrong, len(answerable))
	fmt.Println()

	printAnswerProblems(all, catalog)
}

// printAnswerProblems lists only the questions that failed one of the answer
// checks. It prints citation labels and expectations, never the full answer or
// the conversation history.
func printAnswerProblems(all []outcome, catalog lawCatalog) {
	type problem struct {
		question      string
		invalid       []string
		uncitedExpect []expectedArticle
		missingFixed  bool
		wronglyFixed  bool
	}
	problems := make([]problem, 0)
	for _, o := range all {
		invalid := rag.InvalidCitations(o.answer, o.results)
		notFound := rag.IsNotFoundAnswer(o.answer)
		p := problem{question: o.question, invalid: invalid}
		if len(o.expected) == 0 {
			p.missingFixed = !notFound
		} else {
			if !citesExpected(citedPairs(o.answer), expectedPairs(o.expected, catalog)) {
				p.uncitedExpect = o.expected
			}
			p.wronglyFixed = notFound
		}
		if len(p.invalid) > 0 || len(p.uncitedExpect) > 0 || p.missingFixed || p.wronglyFixed {
			problems = append(problems, p)
		}
	}

	fmt.Printf("Problemas por pergunta (%d):\n", len(problems))
	if len(problems) == 0 {
		fmt.Println("  Nenhum.")
		fmt.Println()
		return
	}
	for i, p := range problems {
		fmt.Printf("  [%d] %s\n", i+1, p.question)
		if len(p.invalid) > 0 {
			fmt.Printf("      Citações inválidas: %s\n", strings.Join(p.invalid, ", "))
		}
		if len(p.uncitedExpect) > 0 {
			parts := make([]string, 0, len(p.uncitedExpect))
			for _, e := range p.uncitedExpect {
				parts = append(parts, e.Law+"/"+e.Article)
			}
			fmt.Printf("      Expectativa não citada: %s\n", strings.Join(parts, ", "))
		}
		if p.wronglyFixed {
			fmt.Println("      Not-found indevido: sim")
		}
		if p.missingFixed {
			fmt.Println("      Frase fixa ausente: sim")
		}
	}
	fmt.Println()
}

func printAnswerUsage(usage answerUsage) {
	fmt.Printf("Tokens de chat (respostas): prompt=%d, completion=%d em %d chamadas\n",
		usage.promptTokens, usage.completionTokens, usage.calls)
	if usage.costCalls == 0 {
		fmt.Println("Custo informado pelo provider: não informado")
		fmt.Println()
		return
	}
	fmt.Printf("Custo informado pelo provider: %s (%d/%d chamadas)\n",
		decimal(usage.cost), usage.costCalls, usage.calls)
	fmt.Println()
}
