// Command eval measures retrieval quality against eval/questions.yaml using the
// real embedding provider and PostgreSQL. With --answers it also generates
// each answer through the real chat provider and reports answer quality.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"leirag/internal/config"
	"leirag/internal/lawref"
	"leirag/internal/llm"
	"leirag/internal/planalto"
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

// evalTurn is one user or assistant message in a follow-up's history.
type evalTurn struct {
	Role    string `yaml:"role"`
	Content string `yaml:"content"`
}

// evalQuestion uses a pointer for Expect so a missing key can be rejected.
// An explicit empty list marks a question with no answer in the corpus.
// History is optional; a non-empty list marks a follow-up question.
type evalQuestion struct {
	Q       string             `yaml:"q"`
	Expect  *[]expectedArticle `yaml:"expect"`
	History []evalTurn         `yaml:"history"`
	turns   []rag.Turn         // validated history, filled by loadQuestions
}

type outcome struct {
	question   string
	expected   []expectedArticle
	results    []rag.Result
	history    []rag.Turn
	standalone string // question actually sent to the retriever
	condensed  bool   // true when the condensing Complete call was made
	fallback   bool   // true when Condense returned its fallback with an error
	answer     string // generated answer, filled only in --answers mode
	usage      llm.Usage
}

type articleKey struct {
	law     string
	article string
}

type runOptions struct {
	questionsPath   string
	query           string
	laws            string
	queryMode       bool
	noInstruction   bool
	noFTS           bool
	noArticleLookup bool
	noCondense      bool
	answers         bool
}

func main() {
	var opts runOptions
	flag.StringVar(&opts.questionsPath, "questions", defaultQuestionsPath, "arquivo YAML com as perguntas")
	flag.StringVar(&opts.query, "query", "", "inspeciona os chunks recuperados para uma pergunta")
	flag.StringVar(&opts.laws, "laws", "", "filtra a recuperação por slugs de leis separados por vírgula (ex.: cdc,clt)")
	flag.BoolVar(&opts.noInstruction, "no-instruction", false, "desativa a instrução nas embeddings da pergunta")
	flag.BoolVar(&opts.noFTS, "no-fts", false, "desativa a busca full-text e a fusão híbrida")
	flag.BoolVar(&opts.noArticleLookup, "no-article-lookup", false, "desativa a consulta direta de referências explícitas a artigos")
	flag.BoolVar(&opts.noCondense, "no-condense", false, "follow-ups: recupera com a pergunta original, sem reescrever")
	flag.BoolVar(&opts.answers, "answers", false, "gera respostas com o chat e reporta validade das citações, recall e not-found")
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
	if opts.queryMode && opts.answers {
		fmt.Fprintln(os.Stderr, "Erro: --answers não pode ser combinado com --query")
		os.Exit(1)
	}
	if err := run(context.Background(), opts); err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, opts runOptions) error {
	query := strings.TrimSpace(opts.query)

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

	var questions []evalQuestion
	if !opts.queryMode {
		questions, err = loadQuestions(opts.questionsPath, cfg.HistoryTurns)
		if err != nil {
			return err
		}
	}

	// The project catalog supplies article-lookup aliases and the law page URL;
	// law ids and slugs come from the database. In answer mode it also resolves
	// the dataset's law slugs before any provider call, so a typo cannot skew
	// citation recall.
	catalogLaws, err := planalto.LoadLaws(cfg.LawsFile)
	if err != nil {
		return err
	}
	var catalog lawCatalog
	if opts.answers {
		catalog = newLawCatalog(catalogLaws)
		if err := validateExpectedLaws(questions, catalog); err != nil {
			return err
		}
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
	queries := store.New(pool)
	lawRows, err := queries.ListLaws(ctx)
	if err != nil {
		return fmt.Errorf("carregar catálogo de leis: %w", err)
	}
	retriever, err := rag.NewRetriever(
		embedder, queries, pool, cfg.TopK, cfg.MinScore, cfg.EmbedQueryInstruction,
		cfg.RetrieveCandidates, cfg.RRFK, rag.LawRefs(lawRows, catalogLaws),
	)
	if err != nil {
		return err
	}
	lawSlugs := splitLawSlugs(opts.laws)
	lawIDs, err := retriever.ResolveLaws(lawSlugs)
	if err != nil {
		return err
	}
	retrievalOptions := rag.Options{
		Instruction:   !opts.noInstruction,
		FTS:           !opts.noFTS,
		ArticleLookup: !opts.noArticleLookup,
		LawIDs:        lawIDs,
		Neighbors: rag.NeighborConfig{
			Radius: cfg.NeighborRadius, Anchors: cfg.NeighborAnchors, Max: cfg.NeighborMax,
		},
	}
	// Optional LLM reranking (task 9.7): one extra chat call per retrieval.
	if cfg.RerankCandidates > 0 {
		rerankStreamer, err := llm.NewOpenCodeChatStreamer(cfg)
		if err != nil {
			return err
		}
		reranker, err := rag.NewLLMReranker(rerankStreamer, time.Duration(cfg.RerankTimeoutSeconds)*time.Second)
		if err != nil {
			return err
		}
		retriever.SetReranker(reranker, cfg.RerankCandidates)
		retrievalOptions.Rerank = true
	}
	instructionEnabled := retrievalOptions.Instruction && strings.TrimSpace(cfg.EmbedQueryInstruction) != ""
	condenseEnabled := !opts.noCondense
	printRetrievalConfig(cfg, instructionEnabled, retrievalOptions.FTS, retrievalOptions.ArticleLookup, condenseEnabled, lawSlugs)
	if opts.answers {
		fmt.Printf("Respostas: CHAT_MODEL=%s, CONDENSE_MODEL=%s, prompt e histórico do /api/ask, HISTORY_TURNS=%d\n\n",
			cfg.ChatModel, cfg.CondenseModel, cfg.HistoryTurns)
	}

	if opts.queryMode {
		results, err := retriever.Retrieve(ctx, query, retrievalOptions)
		if err != nil {
			return fmt.Errorf("inspecionar pergunta: %w", err)
		}
		printQuery(query, results)
		return nil
	}

	// Condensing and answer generation are real provider calls; --query mode
	// never reaches this path. --answers needs the chat client even with
	// --no-condense.
	var streamer llm.ChatStreamer
	if condenseEnabled || opts.answers {
		streamer, err = llm.NewOpenCodeChatStreamer(cfg)
		if err != nil {
			return err
		}
	}

	var singleAnswerable, singleUnanswerable []outcome
	var followAnswerable, followUnanswerable []outcome
	condenseFallbacks := 0
	var answerTotals answerUsage
	for i, question := range questions {
		o := outcome{
			question:   question.Q,
			expected:   *question.Expect,
			standalone: question.Q,
		}
		conversationID := fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
		if len(question.turns) > 0 {
			o.history = question.turns
			if condenseEnabled {
				standalone, condenseErr := rag.Condense(
					ctx, question.Q, question.turns, cfg.HistoryTurns, streamer,
					conversationID,
				)
				o.standalone = standalone
				o.condensed = true
				if condenseErr != nil {
					o.fallback = true
					condenseFallbacks++
					fmt.Fprintf(os.Stderr, "Aviso: pergunta %d usou fallback no condense.\n", i+1)
				}
			}
		}
		results, err := retriever.Retrieve(ctx, o.standalone, retrievalOptions)
		if err != nil {
			return fmt.Errorf("pergunta %d (%q): %w", i+1, question.Q, err)
		}
		o.results = results
		if opts.answers {
			o.answer, o.usage, err = generateAnswer(
				ctx, streamer, conversationID, question.Q, o.history, cfg.HistoryTurns, results,
			)
			if err != nil {
				return fmt.Errorf("pergunta %d (%q): %w", i+1, question.Q, err)
			}
			answerTotals.add(o.usage)
		}
		if len(o.history) > 0 {
			if len(o.expected) == 0 {
				followUnanswerable = append(followUnanswerable, o)
			} else {
				followAnswerable = append(followAnswerable, o)
			}
		} else if len(o.expected) == 0 {
			singleUnanswerable = append(singleUnanswerable, o)
		} else {
			singleAnswerable = append(singleAnswerable, o)
		}
	}
	printReport("single-turn", singleAnswerable, singleUnanswerable, 0, false)
	printReport("follow-ups", followAnswerable, followUnanswerable, condenseFallbacks, true)
	if opts.answers {
		printAnswerReport("single-turn", singleAnswerable, singleUnanswerable, catalog)
		printAnswerReport("follow-ups", followAnswerable, followUnanswerable, catalog)
		printAnswerUsage(answerTotals)
	}
	return nil
}

func printRetrievalConfig(cfg config.Config, instructionEnabled, ftsEnabled, lookupEnabled, condenseEnabled bool, lawSlugs []string) {
	fmt.Printf("Configuração: EMBED_MODEL=%s, EMBED_DIMS=%d, TOP_K=%d, MIN_SCORE=%s, RETRIEVE_CANDIDATES=%d, RRF_K=%d\n",
		cfg.EmbedModel, cfg.EmbedDims, cfg.TopK, decimal(cfg.MinScore), cfg.RetrieveCandidates, cfg.RRFK)
	laws := "todas"
	if len(lawSlugs) > 0 {
		laws = strings.Join(lawSlugs, ", ")
	}
	fmt.Printf("Leis: %s\n", laws)
	instruction := "off"
	if instructionEnabled {
		instruction = "on"
	}
	fts := "off"
	if ftsEnabled {
		fts = "on"
	}
	lookup := "off"
	if lookupEnabled {
		lookup = "on"
	}
	condense := "off"
	if condenseEnabled {
		condense = "on"
	}
	fmt.Printf("Etapas: instruction=%s, fts=%s, article_lookup=%s, condense=%s, neighbors=raio %d/âncoras %d/máx %d, rerank_candidates=%d\n",
		instruction, fts, lookup, condense, cfg.NeighborRadius, cfg.NeighborAnchors, cfg.NeighborMax, cfg.RerankCandidates)
	fmt.Println()
}

// splitLawSlugs parses the comma-separated --laws value into lowercase slugs.
func splitLawSlugs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	slugs := make([]string, 0, strings.Count(raw, ",")+1)
	for _, part := range strings.Split(raw, ",") {
		slug := strings.ToLower(strings.TrimSpace(part))
		if slug == "" {
			continue
		}
		slugs = append(slugs, slug)
	}
	return slugs
}

// loadQuestions reads and validates the whole set before any external call.
func loadQuestions(path string, historyTurns int) ([]evalQuestion, error) {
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
		turns, err := parseHistory(q.History, historyTurns, i+1, q.Q)
		if err != nil {
			return nil, err
		}
		q.turns = turns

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

// parseHistory validates an optional follow-up history. The cap is in messages
// (two per user/assistant pair) so the eval window matches HISTORY_TURNS.
func parseHistory(history []evalTurn, historyTurns int, index int, question string) ([]rag.Turn, error) {
	if len(history) == 0 {
		return nil, nil
	}
	if max := 2 * historyTurns; len(history) > max {
		return nil, fmt.Errorf("pergunta %d (%q): history tem %d mensagens, máximo %d (2*HISTORY_TURNS)",
			index, question, len(history), max)
	}
	turns := make([]rag.Turn, 0, len(history))
	for j, turn := range history {
		role := strings.TrimSpace(turn.Role)
		if role != "user" && role != "assistant" {
			return nil, fmt.Errorf("pergunta %d (%q): history %d tem role %q inválido (use user ou assistant)",
				index, question, j+1, turn.Role)
		}
		if strings.TrimSpace(turn.Content) == "" {
			return nil, fmt.Errorf("pergunta %d (%q): history %d tem content vazio", index, question, j+1)
		}
		turns = append(turns, rag.Turn{Role: role, Content: turn.Content})
	}
	return turns, nil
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

func printReport(label string, answerable, unanswerable []outcome, condenseFallbacks int, reportFallbacks bool) {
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

	fmt.Printf("Avaliação de recuperação — %s — %d perguntas respondíveis, %d sem resposta no corpus\n\n",
		label, total, len(unanswerable))
	fmt.Println("Métricas (somente perguntas respondíveis):")
	if total == 0 {
		fmt.Println("  Nenhuma pergunta respondível neste conjunto.")
	} else {
		for _, k := range hitCutoffs {
			fmt.Printf("  Hit@%d: %s (%d/%d)\n", k, decimal(float64(hits[k])/float64(total)), hits[k], total)
		}
		fmt.Printf("  MRR: %s\n", decimal(reciprocal/float64(total)))
		status := "atingida"
		if float64(hits[6])/float64(total) < targetHit6 {
			status = "não atingida"
		}
		fmt.Printf("  Meta Hit@6 ≥ 0,8: %s\n", status)
	}
	if reportFallbacks {
		fmt.Printf("  Fallbacks do condense (pergunta retornada pelo fallback): %d\n", condenseFallbacks)
	}
	fmt.Println()

	printRanks(label, answerable)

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

func printRanks(label string, answerable []outcome) {
	fmt.Printf("Ranks das perguntas respondíveis — %s (artigos deduplicados):\n", label)
	for i, o := range answerable {
		rank := firstRelevantRank(o.results, expectedKeys(o.expected))
		fmt.Printf("  [%d] rank=%d — %s\n", i+1, rank, o.question)
		if len(o.history) > 0 {
			search := "Busca (pergunta original, sem condense)"
			if o.condensed {
				search = "Busca (pergunta isolada)"
				if o.fallback {
					search = "Busca (fallback do condense)"
				}
			}
			fmt.Printf("      %s: %s\n", search, o.standalone)
		}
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

// vectorScore makes the absence of a vector score explicit for FTS-only and
// direct article hits.
func vectorScore(score float64, match string) string {
	if match == rag.MatchFTS || match == rag.MatchArticle {
		return "não disponível"
	}
	return decimal(score)
}

// decimal formats a number with a decimal comma for the Portuguese report.
func decimal(value float64) string {
	return strings.ReplaceAll(fmt.Sprintf("%.4f", value), ".", ",")
}
