package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"leirag/internal/llm"
	"leirag/internal/rag"

	"github.com/gin-gonic/gin"
)

const (
	testConversationID = "123e4567-e89b-12d3-a456-426614174000"
	testHistoryTurns   = 4
)

type fakeAskSearcher struct {
	results   []rag.Result
	err       error
	questions []string
	calls     int
}

func (f *fakeAskSearcher) Search(_ context.Context, question string) ([]rag.Result, error) {
	f.calls++
	f.questions = append(f.questions, question)
	return f.results, f.err
}

type cancelingChatStreamer struct {
	cancel          context.CancelFunc
	streamCalls     int
	completeCalls   int
	sawCancellation bool
}

func (f *cancelingChatStreamer) Stream(ctx context.Context, _ llm.ChatRequest, onToken func(string) error) (llm.Usage, error) {
	f.streamCalls++
	if err := onToken("Antes do cancelamento. "); err != nil {
		return llm.Usage{}, err
	}
	f.cancel()
	<-ctx.Done()
	f.sawCancellation = errors.Is(ctx.Err(), context.Canceled)
	return llm.Usage{}, ctx.Err()
}

func (f *cancelingChatStreamer) Complete(context.Context, llm.ChatRequest) (string, llm.Usage, error) {
	f.completeCalls++
	return "", llm.Usage{}, errors.New("Complete não deve ser chamado")
}

type askSSEEvent struct {
	name string
	data json.RawMessage
}

func TestAskStreamsExpectedEventSequence(t *testing.T) {
	searcher := &fakeAskSearcher{results: []rag.Result{{
		LawShortName: "Lei de teste",
		Article:      "Art. 1",
		Path:         "Seção de teste",
		Score:        0.9,
		Content:      "Trecho recuperado de teste.",
		URL:          "https://example.test/artigo-1",
	}}}
	streamer := &llm.FakeChatStreamer{
		Tokens: []string{"Primeiro ", "token."},
		Usage:  llm.Usage{PromptTokens: 7, CompletionTokens: 2},
	}

	rec := serveAskRequest(NewHandler(searcher, streamer, testHistoryTurns), `{"conversation_id":"`+testConversationID+`","question":"  Pergunta de teste?  ","history":[]}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	assertSSEHeaders(t, rec)
	if !rec.Flushed {
		t.Error("response was not flushed")
	}
	events := parseAskSSE(t, rec.Body.String())
	assertAskEventNames(t, events, "meta", "sources", "token", "token", "done")

	var meta metaEvent
	decodeAskEvent(t, events[0], &meta)
	if meta.StandaloneQuestion != "Pergunta de teste?" {
		t.Errorf("standalone_question = %q, want %q", meta.StandaloneQuestion, "Pergunta de teste?")
	}
	var sources []sourceEvent
	decodeAskEvent(t, events[1], &sources)
	wantSources := []sourceEvent{{
		N:       1,
		Law:     "Lei de teste",
		Article: "Art. 1",
		Path:    "Seção de teste",
		URL:     "https://example.test/artigo-1",
		Score:   0.9,
		Content: "Trecho recuperado de teste.",
	}}
	if !reflect.DeepEqual(sources, wantSources) {
		t.Errorf("sources = %+v, want %+v", sources, wantSources)
	}
	assertSourceFields(t, events[1])
	var firstToken, secondToken tokenEvent
	decodeAskEvent(t, events[2], &firstToken)
	decodeAskEvent(t, events[3], &secondToken)
	if firstToken.Text != "Primeiro " || secondToken.Text != "token." {
		t.Errorf("tokens = %q, %q", firstToken.Text, secondToken.Text)
	}
	var done doneEvent
	decodeAskEvent(t, events[4], &done)
	if done.LatencyMS < 0 {
		t.Errorf("latency_ms = %d, want non-negative", done.LatencyMS)
	}
	if done.NotFound {
		t.Error("not_found = true, want false")
	}
	if done.Usage == nil || *done.Usage != streamer.Usage {
		t.Errorf("done usage = %+v, want %+v", done.Usage, streamer.Usage)
	}

	if want := []string{"Pergunta de teste?"}; !reflect.DeepEqual(searcher.questions, want) {
		t.Errorf("search questions = %q, want %q", searcher.questions, want)
	}
	if len(streamer.StreamRequests) != 1 {
		t.Fatalf("Stream calls = %d, want 1", len(streamer.StreamRequests))
	}
	if len(streamer.CompleteRequests) != 0 {
		t.Errorf("Complete calls = %d, want 0", len(streamer.CompleteRequests))
	}
	chatReq := streamer.StreamRequests[0]
	if chatReq.ConversationID != testConversationID {
		t.Errorf("conversation id = %q, want %q", chatReq.ConversationID, testConversationID)
	}
	wantPrompt := rag.BuildMessages("Pergunta de teste?", nil, searcher.results)
	wantMessages := make([]llm.ChatMessage, len(wantPrompt))
	for i, message := range wantPrompt {
		wantMessages[i] = llm.ChatMessage{Role: message.Role, Content: message.Content}
	}
	if !reflect.DeepEqual(chatReq.Messages, wantMessages) {
		t.Errorf("chat messages = %+v, want %+v", chatReq.Messages, wantMessages)
	}
}

func TestAskNotFoundSkipsChat(t *testing.T) {
	searcher := &fakeAskSearcher{}
	streamer := &llm.FakeChatStreamer{Tokens: []string{"não deve ser usado"}}

	rec := serveAskRequest(NewHandler(searcher, streamer, testHistoryTurns), `{"conversation_id":"`+testConversationID+`","question":"Pergunta sem resultado"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	assertSSEHeaders(t, rec)
	events := parseAskSSE(t, rec.Body.String())
	assertAskEventNames(t, events, "meta", "sources", "token", "done")
	if got := string(events[1].data); got != "[]" {
		t.Errorf("sources data = %s, want []", got)
	}
	var token tokenEvent
	decodeAskEvent(t, events[2], &token)
	if token.Text != notFoundText {
		t.Errorf("token = %q, want %q", token.Text, notFoundText)
	}
	var done doneEvent
	decodeAskEvent(t, events[3], &done)
	if !done.NotFound {
		t.Error("not_found = false, want true")
	}
	if done.Usage == nil || *done.Usage != (llm.Usage{}) {
		t.Errorf("done usage = %+v, want zero usage", done.Usage)
	}
	if len(streamer.StreamRequests) != 0 {
		t.Errorf("Stream calls = %d, want 0", len(streamer.StreamRequests))
	}
	if len(streamer.CompleteRequests) != 0 {
		t.Errorf("Complete calls = %d, want 0", len(streamer.CompleteRequests))
	}
}

func TestAskChatFailureEmitsSSEError(t *testing.T) {
	searcher := &fakeAskSearcher{results: []rag.Result{{
		LawShortName: "Lei de teste",
		Article:      "Art. 1",
		Content:      "Trecho recuperado de teste.",
	}}}
	streamer := &llm.FakeChatStreamer{StreamErr: errors.New("chat indisponível")}

	rec := serveAskRequest(NewHandler(searcher, streamer, testHistoryTurns), `{"conversation_id":"`+testConversationID+`","question":"Pergunta de teste?"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	assertSSEHeaders(t, rec)
	events := parseAskSSE(t, rec.Body.String())
	assertAskEventNames(t, events, "meta", "sources", "error")
	var streamErr errorEvent
	decodeAskEvent(t, events[2], &streamErr)
	if streamErr.Message != streamErrorText {
		t.Errorf("error message = %q, want %q", streamErr.Message, streamErrorText)
	}
	if len(streamer.StreamRequests) != 1 {
		t.Errorf("Stream calls = %d, want 1", len(streamer.StreamRequests))
	}
}

func TestAskModelNotFoundMarksDone(t *testing.T) {
	searcher := &fakeAskSearcher{results: []rag.Result{{
		LawShortName: "Lei de teste",
		Article:      "Art. 1",
		Content:      "Trecho recuperado de teste.",
	}}}
	streamer := &llm.FakeChatStreamer{Tokens: []string{"  \"NÃO ENCONTREI A RESPOSTA NAS LEIS INDEXADAS!\"\n"}}

	rec := serveAskRequest(NewHandler(searcher, streamer, testHistoryTurns), `{"conversation_id":"`+testConversationID+`","question":"Pergunta de teste?"}`)

	events := parseAskSSE(t, rec.Body.String())
	assertAskEventNames(t, events, "meta", "sources", "token", "done")
	var done doneEvent
	decodeAskEvent(t, events[3], &done)
	if !done.NotFound {
		t.Error("not_found = false, want true")
	}
	if len(streamer.StreamRequests) != 1 {
		t.Errorf("Stream calls = %d, want 1", len(streamer.StreamRequests))
	}
}

func TestAskClientCancellationStopsWithoutTerminalEvent(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	searcher := &fakeAskSearcher{results: []rag.Result{{
		LawShortName: "Lei de teste",
		Article:      "Art. 1",
		Content:      "Trecho recuperado de teste.",
	}}}
	streamer := &cancelingChatStreamer{cancel: cancel}

	rec := serveAskRequestWithContext(ctx, NewHandler(searcher, streamer, testHistoryTurns), `{"conversation_id":"`+testConversationID+`","question":"Pergunta de teste?"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	events := parseAskSSE(t, rec.Body.String())
	assertAskEventNames(t, events, "meta", "sources", "token")
	if !streamer.sawCancellation {
		t.Error("upstream streamer did not observe request cancellation")
	}
	if streamer.streamCalls != 1 {
		t.Errorf("Stream calls = %d, want 1", streamer.streamCalls)
	}
	if streamer.completeCalls != 0 {
		t.Errorf("Complete calls = %d, want 0", streamer.completeCalls)
	}
}

func TestAskRetrievalFailureIsJSON(t *testing.T) {
	searcher := &fakeAskSearcher{err: errors.New("retrieval unavailable")}
	streamer := &llm.FakeChatStreamer{}

	rec := serveAskRequest(NewHandler(searcher, streamer, testHistoryTurns), `{"conversation_id":"`+testConversationID+`","question":"Pergunta válida"}`)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusInternalServerError, rec.Body.String())
	}
	if got, want := rec.Body.String(), `{"error":"Não foi possível buscar trechos das leis."}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if len(streamer.StreamRequests) != 0 {
		t.Errorf("Stream calls = %d, want 0", len(streamer.StreamRequests))
	}
}

func TestValidateAsk(t *testing.T) {
	valid := askRequest{ConversationID: testConversationID, Question: "  Pergunta válida?  "}
	longQuestion := valid
	longQuestion.Question = strings.Repeat("á", maxQuestionRunes+1)
	longHistoryContent := valid
	longHistoryContent.History = []askHistoryEntry{{Role: "user", Content: strings.Repeat("á", maxHistoryContentRunes+1)}}
	tooMuchHistory := valid
	tooMuchHistory.History = []askHistoryEntry{
		{Role: "user", Content: "Pergunta anterior"},
		{Role: "assistant", Content: "Resposta anterior"},
		{Role: "user", Content: "Outra pergunta"},
		{Role: "assistant", Content: "Outra resposta"},
		{Role: "user", Content: "Terceira pergunta"},
	}
	withinHistoryLimits := valid
	withinHistoryLimits.History = []askHistoryEntry{
		{Role: "user", Content: strings.Repeat("á", maxHistoryContentRunes)},
		{Role: "assistant", Content: "Resposta anterior"},
		{Role: "user", Content: "Outra pergunta"},
		{Role: "assistant", Content: "Outra resposta"},
	}

	tests := []struct {
		name         string
		request      askRequest
		historyTurns int
		wantQuestion string
		wantProblem  string
	}{
		{name: "valid without history", request: valid, historyTurns: testHistoryTurns, wantQuestion: "Pergunta válida?"},
		{name: "valid empty history", request: askRequest{ConversationID: testConversationID, Question: "Pergunta válida?", History: []askHistoryEntry{}}, historyTurns: testHistoryTurns, wantQuestion: "Pergunta válida?"},
		{name: "missing conversation id", request: askRequest{Question: "Pergunta válida?"}, historyTurns: testHistoryTurns, wantProblem: "O campo conversation_id é obrigatório."},
		{name: "invalid conversation id", request: askRequest{ConversationID: "not-a-uuid", Question: "Pergunta válida?"}, historyTurns: testHistoryTurns, wantProblem: "O campo conversation_id deve ser um UUID válido."},
		{name: "blank question", request: askRequest{ConversationID: testConversationID, Question: " \n\t "}, historyTurns: testHistoryTurns, wantProblem: "O campo question não pode ser vazio."},
		{name: "question too long", request: longQuestion, historyTurns: testHistoryTurns, wantProblem: "O campo question deve ter no máximo 1000 caracteres."},
		{name: "history too long", request: tooMuchHistory, historyTurns: 2, wantProblem: "O campo history deve ter no máximo 2 turnos (4 mensagens)."},
		{name: "invalid history role", request: askRequest{ConversationID: testConversationID, Question: "Pergunta válida?", History: []askHistoryEntry{{Role: "system", Content: "Conteúdo"}}}, historyTurns: testHistoryTurns, wantProblem: "O campo history[1].role deve ser \"user\" ou \"assistant\"."},
		{name: "blank history content", request: askRequest{ConversationID: testConversationID, Question: "Pergunta válida?", History: []askHistoryEntry{{Role: "user", Content: " \n\t "}}}, historyTurns: testHistoryTurns, wantProblem: "O campo history[1].content não pode ser vazio."},
		{name: "history content too long", request: longHistoryContent, historyTurns: testHistoryTurns, wantProblem: "O campo history[1].content deve ter no máximo 4000 caracteres."},
		{name: "valid history still unsupported", request: withinHistoryLimits, historyTurns: 2, wantProblem: "Perguntas de acompanhamento ainda não estão disponíveis. Envie apenas a primeira pergunta."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			question, problem := validateAsk(tt.request, tt.historyTurns)
			if question != tt.wantQuestion {
				t.Errorf("question = %q, want %q", question, tt.wantQuestion)
			}
			if problem != tt.wantProblem {
				t.Errorf("problem = %q, want %q", problem, tt.wantProblem)
			}
		})
	}
}

func TestAskRejectsHistoryBeforeRetrieval(t *testing.T) {
	searcher := &fakeAskSearcher{}
	streamer := &llm.FakeChatStreamer{}
	body := `{"conversation_id":"` + testConversationID + `","question":"Pergunta de acompanhamento?","history":[{"role":"user","content":"Pergunta anterior"}]}`

	rec := serveAskRequest(NewHandler(searcher, streamer, testHistoryTurns), body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	if got, want := rec.Body.String(), `{"error":"Perguntas de acompanhamento ainda não estão disponíveis. Envie apenas a primeira pergunta."}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if searcher.calls != 0 {
		t.Errorf("Search calls = %d, want 0", searcher.calls)
	}
	if len(streamer.StreamRequests) != 0 || len(streamer.CompleteRequests) != 0 {
		t.Errorf("chat calls = %d Stream, %d Complete; want 0, 0", len(streamer.StreamRequests), len(streamer.CompleteRequests))
	}
}

func TestWriteEventExactOutput(t *testing.T) {
	rec := httptest.NewRecorder()

	err := writeEvent(rec, "token", tokenEvent{Text: "linha 1\nlinha 2"})

	if err != nil {
		t.Fatalf("writeEvent() error = %v", err)
	}
	want := "event: token\ndata: {\"text\":\"linha 1\\nlinha 2\"}\n\n"
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if !rec.Flushed {
		t.Error("event was not flushed")
	}
}

func TestWriteEventRejectsUnencodableData(t *testing.T) {
	rec := httptest.NewRecorder()

	err := writeEvent(rec, "token", make(chan int))

	if err == nil {
		t.Fatal("writeEvent() error = nil, want encoding error")
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
	if rec.Flushed {
		t.Error("unencodable event was flushed")
	}
}

func serveAskRequest(handler *Handler, body string) *httptest.ResponseRecorder {
	return serveAskRequestWithContext(context.Background(), handler, body)
}

func serveAskRequestWithContext(ctx context.Context, handler *Handler, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/ask", handler.Ask)
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/ask", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func parseAskSSE(t *testing.T, body string) []askSSEEvent {
	t.Helper()
	body = strings.TrimSuffix(body, "\n\n")
	if body == "" {
		t.Fatal("SSE body is empty")
	}
	blocks := strings.Split(body, "\n\n")
	events := make([]askSSEEvent, 0, len(blocks))
	for _, block := range blocks {
		var event askSSEEvent
		for _, line := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(line, "event: "):
				event.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				event.data = json.RawMessage(strings.TrimPrefix(line, "data: "))
			}
		}
		if event.name == "" || len(event.data) == 0 {
			t.Fatalf("invalid SSE block %q", block)
		}
		events = append(events, event)
	}
	return events
}

func assertAskEventNames(t *testing.T, events []askSSEEvent, want ...string) {
	t.Helper()
	got := make([]string, len(events))
	for i, event := range events {
		got[i] = event.name
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("event names = %q, want %q", got, want)
	}
}

func decodeAskEvent(t *testing.T, event askSSEEvent, dst any) {
	t.Helper()
	if err := json.Unmarshal(event.data, dst); err != nil {
		t.Fatalf("decode %s event: %v; data = %s", event.name, err, event.data)
	}
}

func assertSSEHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
	if got := rec.Header().Get("X-Accel-Buffering"); got != "no" {
		t.Errorf("X-Accel-Buffering = %q, want no", got)
	}
}

func assertSourceFields(t *testing.T, event askSSEEvent) {
	t.Helper()
	var objects []map[string]json.RawMessage
	if err := json.Unmarshal(event.data, &objects); err != nil {
		t.Fatalf("decode sources event: %v", err)
	}
	wantKeys := []string{"n", "law", "article", "path", "url", "score", "content"}
	if len(objects) != 1 {
		t.Fatalf("source count = %d, want 1", len(objects))
	}
	if len(objects[0]) != len(wantKeys) {
		t.Errorf("source has %d fields, want %d: %v", len(objects[0]), len(wantKeys), objects[0])
	}
	for _, key := range wantKeys {
		if _, ok := objects[0][key]; !ok {
			t.Errorf("source is missing field %q", key)
		}
	}
}
