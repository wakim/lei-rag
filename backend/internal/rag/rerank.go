package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"leirag/internal/llm"

	"github.com/google/uuid"
)

const (
	// rerankContentRunes truncates each candidate in the rerank prompt so 12–20
	// candidates stay a small request.
	rerankContentRunes = 600
)

// Reranker reorders retrieval candidates by relevance to the question. It
// returns every candidate exactly once.
type Reranker interface {
	Rerank(ctx context.Context, question string, candidates []Result) ([]Result, error)
}

// LLMReranker asks the chat model, in one non-streaming call through
// ChatStreamer.Complete (CONDENSE_MODEL, temperature 0), for the candidate
// numbers ordered by relevance (task 9.7). It is listwise: one call ranks the
// whole candidate list.
type LLMReranker struct {
	streamer llm.ChatStreamer
	timeout  time.Duration
}

// NewLLMReranker wires the chat client used for reranking. timeout bounds the
// extra chat call; on timeout retrieval keeps the RRF order.
func NewLLMReranker(streamer llm.ChatStreamer, timeout time.Duration) (*LLMReranker, error) {
	if streamer == nil {
		return nil, fmt.Errorf("chat streamer is nil")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("rerank timeout must be positive, got %s", timeout)
	}
	return &LLMReranker{streamer: streamer, timeout: timeout}, nil
}

// Rerank sends the question and the truncated candidates and parses the JSON
// array of numbers in the reply. Numbers the model omits keep their original
// relative order after the ranked ones; unknown or repeated numbers are
// ignored. A reply without a usable array is an error, so the caller can fall
// back to the incoming order. The call uses its own provider session id: the
// retrieval interface does not carry the conversation id.
func (r *LLMReranker) Rerank(ctx context.Context, question string, candidates []Result) ([]Result, error) {
	if len(candidates) < 2 {
		return candidates, nil
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	reply, _, err := r.streamer.Complete(ctx, llm.ChatRequest{
		ConversationID: uuid.NewString(),
		Messages:       []llm.ChatMessage{{Role: "user", Content: rerankPrompt(question, candidates)}},
	})
	if err != nil {
		return nil, fmt.Errorf("rerank: %w", err)
	}
	order, err := parseRerankOrder(reply, len(candidates))
	if err != nil {
		return nil, fmt.Errorf("rerank: %w", err)
	}
	reranked := make([]Result, 0, len(candidates))
	used := make([]bool, len(candidates))
	for _, n := range order {
		reranked = append(reranked, candidates[n-1])
		used[n-1] = true
	}
	for i, candidate := range candidates {
		if !used[i] {
			reranked = append(reranked, candidate)
		}
	}
	return reranked, nil
}

func rerankPrompt(question string, candidates []Result) string {
	var b strings.Builder
	b.WriteString("Ordene os trechos de lei abaixo pela relevância para responder à pergunta.\n")
	b.WriteString("Considere apenas se o trecho responde à pergunta, não a semelhança de palavras.\n\n")
	fmt.Fprintf(&b, "Pergunta: %s\n\n<trechos>\n", question)
	for i, candidate := range candidates {
		fmt.Fprintf(&b, "[%d] %s, %s (%s)\n%s\n", i+1, candidate.LawShortName, candidate.Article, candidate.Path,
			truncateRunes(candidate.Content, rerankContentRunes))
	}
	b.WriteString("</trechos>\n\n")
	b.WriteString("Responda somente com um array JSON com os números de todos os trechos, do mais relevante ")
	b.WriteString("ao menos relevante. Exemplo: [3, 1, 2]")
	return b.String()
}

// parseRerankOrder extracts the first JSON array of integers from reply and
// keeps the valid, first-seen numbers in 1..n.
func parseRerankOrder(reply string, n int) ([]int, error) {
	start := strings.Index(reply, "[")
	end := strings.Index(reply[max(start, 0):], "]")
	if start < 0 || end < 0 {
		return nil, fmt.Errorf("resposta sem array JSON")
	}
	var numbers []int
	if err := json.Unmarshal([]byte(reply[start:start+end+1]), &numbers); err != nil {
		return nil, fmt.Errorf("array JSON inválido: %w", err)
	}
	order := make([]int, 0, len(numbers))
	seen := make(map[int]struct{}, len(numbers))
	for _, number := range numbers {
		if number < 1 || number > n {
			continue
		}
		if _, duplicate := seen[number]; duplicate {
			continue
		}
		seen[number] = struct{}{}
		order = append(order, number)
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("array sem números válidos")
	}
	return order, nil
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit]) + "…"
}
