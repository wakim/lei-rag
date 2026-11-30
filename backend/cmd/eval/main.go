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
	"leirag/internal/lawref"
	"leirag/internal/llm"
	"leirag/internal/rag"
	"leirag/internal/store"

	"go.yaml.in/yaml/v4"
)

const (
	defaultQuestionsPath = "eval/questions.yaml"
	targetHit6           = 0.8
	previewRunes         = 120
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

type runOptions struct {
	questionsPath string
	query         string
	queryMode     bool
	noInstruction bool
	noFTS         bool
}

func main() {
	var opts runOptions
	flag.StringVar(&opts.questionsPath, "questions", defaultQuestionsPath, "arquivo YAML com as perguntas")
	flag.StringVar(&opts.query, "query", "", "inspeciona os chunks recuperados para uma pergunta")
	flag.BoolVar(&opts.noInstruction, "no-instruction", false, "desativa a instrução nas embeddings da pergunta")
	flag.BoolVar(&opts.noFTS, "no-fts", false, "desativa a busca full-text e a fusão híbrida")
	// Article lookup remains accepted as a compatibility flag but stays off
	// until its later task is implemented.
	flag.Bool("no-article-lookup", false, "article lookup permanece off (etapa ainda não implementada)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Uso: eval [opções]")
		flag.PrintDefaults()
	}
	flag.Parse()
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "query" {
			opts.queryMode = true
		}
	})
	if opts.queryMode && strings.TrimSpace(opts.query) == "" {
		fmt.Fprintln(os.Stderr, "Erro: --query precisa de uma pergunta não vazia")
		os.Exit(1)
	}
	if err := run(context.Background(), opts); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, opts runOptions) error {
	query := strings.TrimSpace(opts.query)
	var questions []evalQuestion
	if !opts.queryMode {
		var err error
		questions, err = loadQuestions(opts.questionsPath)
		if err != nil {
			return err
		}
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

	pool, err := store.OpenPool(ctx, cfg.DatabaseURL)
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
	retriever, err := rag.NewRetriever(
		embedder, store.New(pool), cfg.TopK, cfg.MinScore, cfg.EmbedQueryInstruction,
		cfg.RetrieveCandidates, cfg.RRFK,
	)
	if err != nil {
		return err
	}
	retrievalOptions := rag.Options{Instruction: !opts.noInstruction, FTS: !opts.noFTS}
	instructionEnabled := retrievalOptions.Instruction && strings.TrimSpace(cfg.EmbedQueryInstruction) != ""
	printRetrievalConfig(cfg, instructionEnabled, retrievalOptions.FTS)

	if opts.queryMode {
		results, err := retriever.Retrieve(ctx, query, retrievalOptions)
		if err != nil {
			return fmt.Errorf("inspecionar pergunta: %w", err)
		}
		printQuery(query, results)
		return nil
	}

	var answerable, unanswerable []outcome
	for i, question := range questions {
		results, err := retriever.Retrieve(ctx, question.Q, retrievalOptions)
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

func printRetrievalConfig(cfg config.Config, instructionEnabled, ftsEnabled bool) {
	fmt.Printf("Configuração: EMBED_MODEL=%s, EMBED_DIMS=%d, TOP_K=%d, MIN_SCORE=%s, RETRIEVE_CANDIDATES=%d, RRF_K=%d\n",
		cfg.EmbedModel, cfg.EmbedDims, cfg.TopK, decimal(cfg.MinScore), cfg.RetrieveCandidates, cfg.RRFK)
	instruction := "off"
	if instructionEnabled {
		instruction = "on"
	}
	fts := "off"
	if ftsEnabled {
		fts = "on"
	}
	fmt.Printf("Etapas: instruction=%s, fts=%s, article_lookup=off\n", instruction, fts)
	fmt.Println()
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
			label := strings.TrimSpace(expected.Article)
			if expected.Law == "" || label == "" {
				return nil, fmt.Errorf("pergunta %d (%q): expect %d precisa de law e article não vazios", i+1, q.Q, j+1)
			}
			canonical := lawref.NormalizeArticle(label)
			if canonical == "" {
				return nil, fmt.Errorf("pergunta %d (%q): article %q não é um rótulo de artigo", i+1, q.Q, label)
			}
			if canonical != label {
				return nil, fmt.Errorf("pergunta %d (%q): article %q não é canônico; use %q", i+1, q.Q, label, canonical)
			}
			expected.Article = canonical
			key := makeArticleKey(expected.Law, expected.Article)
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

func makeArticleKey(law, article string) articleKey {
	return articleKey{law: law, article: lawref.NormalizeArticle(article)}
}

func expectedKeys(expected []expectedArticle) map[articleKey]struct{} {
	keys := make(map[articleKey]struct{}, len(expected))
	for _, e := range expected {
		keys[makeArticleKey(e.Law, e.Article)] = struct{}{}
	}
	return keys
}

// deduplicateArticles keeps the first result for each law/article pair. Results
// are in retrieval-rank order, so the retained part has the best rank for that
// article and later parts cannot consume another metric rank.
func deduplicateArticles(results []rag.Result) []rag.Result {
	seen := make(map[articleKey]struct{}, len(results))
	unique := make([]rag.Result, 0, len(results))
	for _, result := range results {
		key := makeArticleKey(result.LawSlug, result.Article)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, result)
	}
	return unique
}

// firstRelevantRank returns the 1-based article rank of the first retrieved
// law/article pair matching an expected pair, or 0 when none matches.
func firstRelevantRank(results []rag.Result, expected map[articleKey]struct{}) int {
	for i, result := range deduplicateArticles(results) {
		key := makeArticleKey(result.LawSlug, result.Article)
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

	printRanks(answerable)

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
	fmt.Printf("  Abstiveram (recuperação vazia após o pré-filtro vetorial MIN_SCORE): %d\n", abstained)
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

func printRanks(answerable []outcome) {
	fmt.Println("Ranks das perguntas respondíveis (artigos deduplicados):")
	for i, o := range answerable {
		rank := firstRelevantRank(o.results, expectedKeys(o.expected))
		fmt.Printf("  [%d] rank=%d — %s\n", i+1, rank, o.question)
		printExpected(o.expected)
		if rank > 0 {
			result := deduplicateArticles(o.results)[rank-1]
			fmt.Printf("      Artigo correspondente: %s/%s (parte %d, match %s, score vetorial %s)\n",
				result.LawSlug, result.Article, result.Part, result.Match, vectorScore(result.Score, result.Match))
		}
	}
	fmt.Println()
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
	results = deduplicateArticles(results)
	if len(results) == 0 {
		fmt.Println("      Recuperados: nenhum")
		return
	}
	fmt.Println("      Recuperados (rank por artigo):")
	for i, result := range results {
		label := fmt.Sprintf("%s — %s", result.LawSlug, result.Article)
		if result.Part > 0 {
			label = fmt.Sprintf("%s (parte %d)", label, result.Part)
		}
		fmt.Printf("        %d. %s — match %s, score vetorial %s\n", i+1, label, result.Match, vectorScore(result.Score, result.Match))
	}
}

func printQuery(question string, results []rag.Result) {
	fmt.Printf("Pergunta: %s\n\n", question)
	if len(results) == 0 {
		fmt.Println("Nenhum trecho das leis indexadas atingiu o score mínimo configurado.")
		return
	}
	for i, result := range results {
		article := result.Article
		if result.Part > 0 {
			article = fmt.Sprintf("%s (parte %d)", article, result.Part)
		}
		fmt.Printf("[%d] %s — %s — lei %s\n", i+1, result.LawShortName, article, result.LawSlug)
		fmt.Printf("    Correspondência: %s\n", result.Match)
		fmt.Printf("    Score vetorial: %s\n", vectorScore(result.Score, result.Match))
		fmt.Printf("    Trecho: %s\n", preview(result.Content))
	}
}

// preview normalizes whitespace and prints at most the first 120 characters.
func preview(content string) string {
	content = strings.Join(strings.Fields(content), " ")
	runes := []rune(content)
	if len(runes) <= previewRunes {
		return content
	}
	return string(runes[:previewRunes]) + "…"
}

// vectorScore makes the absence of a vector score explicit for FTS-only hits.
func vectorScore(score float64, match string) string {
	if match == rag.MatchFTS {
		return "não disponível"
	}
	return decimal(score)
}

// decimal formats a number with a decimal comma for the Portuguese report.
func decimal(value float64) string {
	return strings.ReplaceAll(fmt.Sprintf("%.4f", value), ".", ",")
}
