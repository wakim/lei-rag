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

const testConversationID = "123e4567-e89b-12d3-a456-426614174000"

type fakeAskSearcher struct {
	results   []rag.Result
	err       error
	questions []string
}

func (f *fakeAskSearcher) Search(_ context.Context, question string) ([]rag.Result, error) {
	f.questions = append(f.questions, question)
	return f.results, f.err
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

	rec := serveAskRequest(NewHandler(searcher, streamer), `{"conversation_id":"`+testConversationID+`","question":"  Pergunta de teste?  "}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", got)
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
	if done.Usage == nil || *done.Usage != streamer.Usage {
		t.Errorf("done usage = %+v, want %+v", done.Usage, streamer.Usage)
	}

	if want := []string{"Pergunta de teste?"}; !reflect.DeepEqual(searcher.questions, want) {
		t.Errorf("search questions = %q, want %q", searcher.questions, want)
	}
	if len(streamer.StreamRequests) != 1 {
		t.Fatalf("Stream calls = %d, want 1", len(streamer.StreamRequests))
	}
	chatReq := streamer.StreamRequests[0]
	if chatReq.ConversationID != testConversationID {
		t.Errorf("conversation id = %q, want %q", chatReq.ConversationID, testConversationID)
	}
	if len(chatReq.Messages) != 2 || chatReq.Messages[0].Role != "system" || chatReq.Messages[1].Role != "user" {
		t.Errorf("chat messages = %+v, want system and user messages", chatReq.Messages)
	}
}

func TestAskNotFoundSkipsChat(t *testing.T) {
	searcher := &fakeAskSearcher{}
	streamer := &llm.FakeChatStreamer{Tokens: []string{"não deve ser usado"}}

	rec := serveAskRequest(NewHandler(searcher, streamer), `{"conversation_id":"`+testConversationID+`","question":"Pergunta sem resultado"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	events := parseAskSSE(t, rec.Body.String())
	assertAskEventNames(t, events, "meta", "sources", "token", "done")
	var sources []sourceEvent
	decodeAskEvent(t, events[1], &sources)
	if len(sources) != 0 {
		t.Errorf("sources = %+v, want empty", sources)
	}
	var token tokenEvent
	decodeAskEvent(t, events[2], &token)
	if token.Text != notFoundText {
		t.Errorf("token = %q, want %q", token.Text, notFoundText)
	}
	var done doneEvent
	decodeAskEvent(t, events[3], &done)
	if done.Usage != nil {
		t.Errorf("done usage = %+v, want nil", done.Usage)
	}
	if len(streamer.StreamRequests) != 0 {
		t.Errorf("Stream calls = %d, want 0", len(streamer.StreamRequests))
	}
}

func TestAskChatFailureEmitsSSEError(t *testing.T) {
	searcher := &fakeAskSearcher{results: []rag.Result{{
		LawShortName: "Lei de teste",
		Article:      "Art. 1",
		Content:      "Trecho recuperado de teste.",
	}}}
	streamer := &llm.FakeChatStreamer{StreamErr: errors.New("chat indisponível")}

	rec := serveAskRequest(NewHandler(searcher, streamer), `{"conversation_id":"`+testConversationID+`","question":"Pergunta de teste?"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", got)
	}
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

func serveAskRequest(handler *Handler, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/ask", handler.Ask)
	req := httptest.NewRequest(http.MethodPost, "/api/ask", strings.NewReader(body))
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
