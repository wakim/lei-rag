// Command eval measures retrieval quality against eval/questions.yaml using the
// real embedding provider and PostgreSQL. No chat model or generation is used.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"leirag/internal/config"
	"leirag/internal/llm"
	"leirag/internal/rag"
	"leirag/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v4"
)

const (
	defaultQuestionsPath = "eval/questions.yaml"
	targetHit6           = 0.8
)

// hitCutoffs are metric definitions, not retrieval settings. Top-K and the
// minimum score come only from config via rag.Retriever.
var hitCutoffs = []int{1, 3, 6}

type expectedArticle struct {
	Law     string `yaml:"law"`
	Article string `yaml:"article"`
}

// evalQuestion uses a pointer for Expect so a missing key can be rejected.
// An explicit empty list marks a question with no answer in the corpus.
type evalQuestion struct {
	Q      string             `yaml:"q"`
	Expect *[]expectedArticle `yaml:"expect"`
}

type outcome struct {
	question string
	expected []expectedArticle
	results  []rag.Result
}

type articleKey struct {
	law     string
	article string
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Uso: eval [--questions arquivo]")
	}
	path := flag.String("questions", defaultQuestionsPath, "arquivo YAML com as perguntas")
	flag.Parse()
	if err := run(context.Background(), *path); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, path string) error {
	questions, err := loadQuestions(path)
	if err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := cfg.RequireDB(); err != nil {
		return err
	}
	if err := cfg.RequireLLM(); err != nil {
		return err
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("conectar ao banco: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("verificar conexão com o banco: %w", err)
	}

	embedder, err := llm.NewOpenCodeEmbedder(cfg)
	if err != nil {
		return err
	}
	retriever, err := rag.NewRetriever(embedder, store.New(pool), cfg.TopK, cfg.MinScore)
	if err != nil {
		return err
	}

	var answerable, unanswerable []outcome
	for i, question := range questions {
		results, err := retriever.Search(ctx, question.Q)
		if err != nil {
			return fmt.Errorf("pergunta %d (%q): %w", i+1, question.Q, err)
		}
		o := outcome{question: question.Q, expected: *question.Expect, results: results}
		if len(o.expected) == 0 {
			unanswerable = append(unanswerable, o)
		} else {
			answerable = append(answerable, o)
		}
	}
	printReport(answerable, unanswerable)
	return nil
}

// loadQuestions reads and validates the whole set before any external call.
func loadQuestions(path string) ([]evalQuestion, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ler arquivo de perguntas %s: %w", path, err)
	}
	var questions []evalQuestion
	if err := yaml.Unmarshal(data, &questions); err != nil {
		return nil, fmt.Errorf("analisar arquivo de perguntas %s: %w", path, err)
	}
	if len(questions) == 0 {
		return nil, fmt.Errorf("arquivo %s não contém perguntas", path)
	}

	seenQuestions := make(map[string]struct{}, len(questions))
	answerable := 0
	for i := range questions {
		q := &questions[i]
		q.Q = strings.TrimSpace(q.Q)
		if q.Q == "" {
			return nil, fmt.Errorf("pergunta %d: campo q está vazio", i+1)
		}
		if _, ok := seenQuestions[q.Q]; ok {
			return nil, fmt.Errorf("pergunta %d: pergunta duplicada %q", i+1, q.Q)
		}
		seenQuestions[q.Q] = struct{}{}
		if q.Expect == nil {
			return nil, fmt.Errorf("pergunta %d (%q): campo expect ausente (use [] quando não há resposta)", i+1, q.Q)
		}

		seenArticles := make(map[articleKey]struct{}, len(*q.Expect))
		for j, expected := range *q.Expect {
			expected.Law = strings.TrimSpace(expected.Law)
			expected.Article = strings.TrimSpace(expected.Article)
			if expected.Law == "" || expected.Article == "" {
				return nil, fmt.Errorf("pergunta %d (%q): expect %d precisa de law e article não vazios", i+1, q.Q, j+1)
			}
			if !strings.HasPrefix(expected.Article, "Art.") {
				return nil, fmt.Errorf("pergunta %d (%q): article %q não é um rótulo de artigo", i+1, q.Q, expected.Article)
			}
			key := articleKey{law: expected.Law, article: expected.Article}
			if _, ok := seenArticles[key]; ok {
				return nil, fmt.Errorf("pergunta %d (%q): expect duplicado %s/%s", i+1, q.Q, expected.Law, expected.Article)
			}
			seenArticles[key] = struct{}{}
			(*q.Expect)[j] = expected
		}
		if len(*q.Expect) > 0 {
			answerable++
		}
	}
	if answerable == 0 {
		return nil, fmt.Errorf("arquivo %s não contém perguntas respondíveis", path)
	}
	return questions, nil
}

func expectedKeys(expected []expectedArticle) map[articleKey]struct{} {
	keys := make(map[articleKey]struct{}, len(expected))
	for _, e := range expected {
		keys[articleKey{law: e.Law, article: e.Article}] = struct{}{}
	}
	return keys
}

// firstRelevantRank returns the 1-based rank of the first retrieved chunk
// matching an expected law/article pair, or 0 when none matches. chunk.part is
// deliberately ignored: only the law and the persisted article label count.
func firstRelevantRank(results []rag.Result, expected map[articleKey]struct{}) int {
	for i, result := range results {
		key := articleKey{law: result.LawSlug, article: result.Article}
		if _, ok := expected[key]; ok {
			return i + 1
		}
	}
	return 0
}

func printReport(answerable, unanswerable []outcome) {
	total := len(answerable)
	hits := make(map[int]int, len(hitCutoffs))
	var reciprocal float64
	var misses []outcome
	for _, o := range answerable {
		rank := firstRelevantRank(o.results, expectedKeys(o.expected))
		if rank == 0 {
			misses = append(misses, o)
			continue
		}
		reciprocal += 1 / float64(rank)
		for _, k := range hitCutoffs {
			if rank <= k {
				hits[k]++
			}
		}
	}

	fmt.Printf("Avaliação de recuperação — %d perguntas respondíveis, %d sem resposta no corpus\n\n",
		total, len(unanswerable))
	fmt.Println("Métricas (somente perguntas respondíveis):")
	for _, k := range hitCutoffs {
		fmt.Printf("  Hit@%d: %s (%d/%d)\n", k, decimal(float64(hits[k])/float64(total)), hits[k], total)
	}
	fmt.Printf("  MRR: %s\n", decimal(reciprocal/float64(total)))
	status := "atingida"
	if float64(hits[6])/float64(total) < targetHit6 {
		status = "não atingida"
	}
	fmt.Printf("  Meta Hit@6 ≥ 0,8: %s\n\n", status)

	fmt.Printf("Erros em perguntas respondíveis (%d):\n", len(misses))
	if len(misses) == 0 {
		fmt.Println("  Nenhum.")
	}
	for i, o := range misses {
		fmt.Printf("  [%d] %s\n", i+1, o.question)
		printExpected(o.expected)
		printRetrieved(o.results)
	}
	fmt.Println()

	fmt.Printf("Perguntas sem resposta no corpus (%d):\n", len(unanswerable))
	abstained, falsePositives := 0, 0
	for _, o := range unanswerable {
		if len(o.results) == 0 {
			abstained++
		} else {
			falsePositives++
		}
	}
	fmt.Printf("  Abstiveram (recuperação vazia): %d\n", abstained)
	fmt.Printf("  Falsos positivos (recuperação não vazia): %d\n", falsePositives)
	for i, o := range unanswerable {
		situation := "falso positivo"
		if len(o.results) == 0 {
			situation = "abstinência"
		}
		fmt.Printf("  [%d] %s\n", i+1, o.question)
		fmt.Printf("      Situação: %s\n", situation)
		printRetrieved(o.results)
	}
}

func printExpected(expected []expectedArticle) {
	if len(expected) == 0 {
		fmt.Println("      Esperado: nenhum")
		return
	}
	parts := make([]string, 0, len(expected))
	for _, e := range expected {
		parts = append(parts, e.Law+"/"+e.Article)
	}
	fmt.Printf("      Esperado: %s\n", strings.Join(parts, ", "))
}

func printRetrieved(results []rag.Result) {
	if len(results) == 0 {
		fmt.Println("      Recuperados: nenhum")
		return
	}
	fmt.Println("      Recuperados:")
	for i, result := range results {
		label := fmt.Sprintf("%s — %s", result.LawSlug, result.Article)
		if result.Part > 0 {
			label = fmt.Sprintf("%s (parte %d)", label, result.Part)
		}
		fmt.Printf("        %d. %s — %s\n", i+1, label, decimal(result.Score))
	}
}

// decimal formats a number with a decimal comma for the Portuguese report.
func decimal(value float64) string {
	return strings.ReplaceAll(fmt.Sprintf("%.4f", value), ".", ",")
}
