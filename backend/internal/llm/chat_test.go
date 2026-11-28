package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"leirag/internal/config"

	"github.com/openai/openai-go/v3"
)

const recordedChatSSE = `data: {"id":"chatcmpl-test","object":"chat.completion.chunk","created":1,"model":"chat-model-from-config","choices":[{"index":0,"delta":{"role":"assistant","reasoning":"raciocínio privado"},"finish_reason":null}]}

data: {"id":"chatcmpl-test","object":"chat.completion.chunk","created":1,"model":"chat-model-from-config","choices":[{"index":0,"delta":{"content":"Primeiro "},"finish_reason":null}]}

data: {"id":"chatcmpl-test","object":"chat.completion.chunk","created":1,"model":"chat-model-from-config","choices":[{"index":0,"delta":{"reasoning":"mais raciocínio privado","content":"token."},"finish_reason":null}]}

data: {"id":"chatcmpl-test","object":"chat.completion.chunk","created":1,"model":"chat-model-from-config","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: {"id":"chatcmpl-test","object":"chat.completion.chunk","created":1,"model":"chat-model-from-config","choices":[],"usage":{"prompt_tokens":11,"completion_tokens":5,"total_tokens":16,"cost":0.001}}

data: [DONE]

`

const recordedChatCompletion = `{"id":"chatcmpl-test","object":"chat.completion","created":1,"model":"condense-model-from-config","choices":[{"index":0,"message":{"role":"assistant","content":"Pergunta reescrita de teste.","reasoning":"raciocínio privado"},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":4,"total_tokens":12,"cost":0.002}}`

type chatStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type capturedChatRequest struct {
	Model         string             `json:"model"`
	Messages      []ChatMessage      `json:"messages"`
	Temperature   float64            `json:"temperature"`
	Stream        bool               `json:"stream"`
	StreamOptions *chatStreamOptions `json:"stream_options"`
}

type chatRequestObservation struct {
	Path   string
	Header http.Header
	Body   capturedChatRequest
	Err    error
}

func TestOpenCodeChatStreamForwardsOnlyContentAndUsage(t *testing.T) {
	server, requests := newRecordedChatServer(t, http.StatusOK, "text/event-stream", recordedChatSSE)
	defer server.Close()
	client := newTestOpenCodeChat(t, server.URL)
	req := testChatRequest()

	var tokens []string
	usage, err := client.Stream(context.Background(), req, func(token string) error {
		tokens = append(tokens, token)
		return nil
	})
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	wantTokens := []string{"Primeiro ", "token."}
	if !reflect.DeepEqual(tokens, wantTokens) {
		t.Errorf("tokens = %q, want %q", tokens, wantTokens)
	}
	if strings.Contains(strings.Join(tokens, ""), "raciocínio") {
		t.Errorf("reasoning reached onToken: %q", tokens)
	}
	wantCost := 0.001
	wantUsage := Usage{PromptTokens: 11, CompletionTokens: 5, Cost: &wantCost}
	if !reflect.DeepEqual(usage, wantUsage) {
		t.Errorf("usage = %+v, want %+v", usage, wantUsage)
	}

	obs := <-requests
	assertChatObservation(t, obs, req.Messages, "chat-model-from-config", chatTemperature, true)
	if obs.Body.StreamOptions == nil || !obs.Body.StreamOptions.IncludeUsage {
		t.Errorf("stream_options = %+v, want include_usage=true", obs.Body.StreamOptions)
	}
}

func TestOpenCodeChatComplete(t *testing.T) {
	server, requests := newRecordedChatServer(t, http.StatusOK, "application/json", recordedChatCompletion)
	defer server.Close()
	client := newTestOpenCodeChat(t, server.URL)
	req := testChatRequest()

	text, usage, err := client.Complete(context.Background(), req)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if text != "Pergunta reescrita de teste." {
		t.Errorf("Complete() text = %q, want %q", text, "Pergunta reescrita de teste.")
	}
	if strings.Contains(text, "raciocínio") {
		t.Errorf("reasoning reached Complete() result: %q", text)
	}
	wantCost := 0.002
	wantUsage := Usage{PromptTokens: 8, CompletionTokens: 4, Cost: &wantCost}
	if !reflect.DeepEqual(usage, wantUsage) {
		t.Errorf("usage = %+v, want %+v", usage, wantUsage)
	}

	obs := <-requests
	assertChatObservation(t, obs, req.Messages, "condense-model-from-config", condenseTemperature, false)
	if obs.Body.StreamOptions != nil {
		t.Errorf("stream_options = %+v, want nil for Complete", obs.Body.StreamOptions)
	}
}

func TestOpenCodeChatCompleteError(t *testing.T) {
	server, requests := newRecordedChatServer(t, http.StatusBadGateway, "application/json", `{"error":{"message":"falha simulada"}}`)
	defer server.Close()
	client := newTestOpenCodeChat(t, server.URL)

	text, usage, err := client.Complete(context.Background(), testChatRequest())
	if err == nil {
		t.Fatal("Complete() error = nil, want an error")
	}
	if text != "" {
		t.Errorf("Complete() text = %q, want empty on error", text)
	}
	if usage != (Usage{}) {
		t.Errorf("Complete() usage = %+v, want zero usage on error", usage)
	}
	var apiErr *openai.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("Complete() error = %v, want wrapped *openai.Error", err)
	}
	if apiErr.StatusCode != http.StatusBadGateway {
		t.Errorf("status = %d, want %d", apiErr.StatusCode, http.StatusBadGateway)
	}
	<-requests
}

func TestOpenCodeChatStreamStopsOnCallbackError(t *testing.T) {
	server, requests := newRecordedChatServer(t, http.StatusOK, "text/event-stream", recordedChatSSE)
	defer server.Close()
	client := newTestOpenCodeChat(t, server.URL)
	callbackErr := errors.New("callback interrompido")
	var tokens []string

	_, err := client.Stream(context.Background(), testChatRequest(), func(token string) error {
		tokens = append(tokens, token)
		return callbackErr
	})
	if !errors.Is(err, callbackErr) {
		t.Fatalf("Stream() error = %v, want wrapped callback error", err)
	}
	if want := []string{"Primeiro "}; !reflect.DeepEqual(tokens, want) {
		t.Errorf("tokens = %q, want %q", tokens, want)
	}
	<-requests
}

func TestLegacyChatStreamerPreservesIteratorContract(t *testing.T) {
	server, requests := newRecordedChatServer(t, http.StatusOK, "text/event-stream", recordedChatSSE)
	defer server.Close()
	client, err := NewLegacyOpenCodeChatStreamer(config.Config{
		OpenCodeAPIKey:  "test-api-key",
		OpenCodeBaseURL: server.URL + "/v1/",
		ChatModel:       "chat-model-from-config",
	})
	if err != nil {
		t.Fatalf("NewLegacyOpenCodeChatStreamer() error = %v", err)
	}
	stream, err := client.Stream(context.Background(), testChatRequest())
	if err != nil {
		t.Fatalf("legacy Stream() error = %v", err)
	}
	defer stream.Close()

	var tokens []string
	for stream.Next() {
		if text := stream.Text(); text != "" {
			tokens = append(tokens, text)
		}
	}
	if err := stream.Err(); err != nil {
		t.Fatalf("legacy stream error = %v", err)
	}
	if want := []string{"Primeiro ", "token."}; !reflect.DeepEqual(tokens, want) {
		t.Errorf("legacy tokens = %q, want %q", tokens, want)
	}
	wantCost := 0.001
	wantUsage := Usage{PromptTokens: 11, CompletionTokens: 5, Cost: &wantCost}
	if got := stream.Usage(); !reflect.DeepEqual(got, wantUsage) {
		t.Errorf("legacy usage = %+v, want %+v", got, wantUsage)
	}
	<-requests
}

func TestFakeChatStreamer(t *testing.T) {
	wantCost := 0.0
	fake := &FakeChatStreamer{
		Tokens:       []string{"um ", "dois"},
		CompleteText: "resposta completa",
		Usage:        Usage{PromptTokens: 3, CompletionTokens: 2, Cost: &wantCost},
	}
	req := testChatRequest()
	var tokens []string
	usage, err := fake.Stream(context.Background(), req, func(token string) error {
		tokens = append(tokens, token)
		return nil
	})
	if err != nil {
		t.Fatalf("fake Stream() error = %v", err)
	}
	if want := []string{"um ", "dois"}; !reflect.DeepEqual(tokens, want) {
		t.Errorf("fake tokens = %q, want %q", tokens, want)
	}
	if !reflect.DeepEqual(usage, fake.Usage) {
		t.Errorf("fake stream usage = %+v, want %+v", usage, fake.Usage)
	}
	text, usage, err := fake.Complete(context.Background(), req)
	if err != nil {
		t.Fatalf("fake Complete() error = %v", err)
	}
	if text != fake.CompleteText {
		t.Errorf("fake Complete() text = %q, want %q", text, fake.CompleteText)
	}
	if !reflect.DeepEqual(usage, fake.Usage) {
		t.Errorf("fake complete usage = %+v, want %+v", usage, fake.Usage)
	}
	if len(fake.StreamRequests) != 1 || !reflect.DeepEqual(fake.StreamRequests[0], req) {
		t.Errorf("fake stream requests = %+v, want one %+v", fake.StreamRequests, req)
	}
	if len(fake.CompleteRequests) != 1 || !reflect.DeepEqual(fake.CompleteRequests[0], req) {
		t.Errorf("fake complete requests = %+v, want one %+v", fake.CompleteRequests, req)
	}
}

func testChatRequest() ChatRequest {
	return ChatRequest{
		ConversationID: "conversation-de-teste",
		Messages: []ChatMessage{
			{Role: "system", Content: "Você é um assistente de teste."},
			{Role: "user", Content: "Pergunta de teste."},
		},
	}
}

func newTestOpenCodeChat(t *testing.T, serverURL string) *OpenCodeChat {
	t.Helper()
	client, err := NewOpenCodeChatStreamer(config.Config{
		OpenCodeAPIKey:  "test-api-key",
		OpenCodeBaseURL: serverURL + "/v1/",
		ChatModel:       "chat-model-from-config",
		CondenseModel:   "condense-model-from-config",
	})
	if err != nil {
		t.Fatalf("NewOpenCodeChatStreamer() error = %v", err)
	}
	return client
}

func newRecordedChatServer(t *testing.T, status int, contentType, body string) (*httptest.Server, <-chan chatRequestObservation) {
	t.Helper()
	requests := make(chan chatRequestObservation, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		obs := chatRequestObservation{Path: r.URL.Path, Header: r.Header.Clone()}
		obs.Err = json.NewDecoder(r.Body).Decode(&obs.Body)
		requests <- obs
		if obs.Err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	return server, requests
}

func assertChatObservation(t *testing.T, obs chatRequestObservation, messages []ChatMessage, model string, temperature float64, stream bool) {
	t.Helper()
	if obs.Err != nil {
		t.Fatalf("decode request: %v", obs.Err)
	}
	if obs.Path != "/v1/chat/completions" {
		t.Errorf("path = %q, want %q", obs.Path, "/v1/chat/completions")
	}
	if got, want := obs.Header.Get("Authorization"), "Bearer test-api-key"; got != want {
		t.Errorf("Authorization = %q, want %q", got, want)
	}
	if got, want := obs.Header.Get("x-opencode-session"), "conversation-de-teste"; got != want {
		t.Errorf("x-opencode-session = %q, want %q", got, want)
	}
	if got, want := obs.Header.Get("User-Agent"), "lei-rag/"+Version; got != want {
		t.Errorf("User-Agent = %q, want %q", got, want)
	}
	if obs.Body.Model != model {
		t.Errorf("model = %q, want %q", obs.Body.Model, model)
	}
	if !reflect.DeepEqual(obs.Body.Messages, messages) {
		t.Errorf("messages = %+v, want %+v", obs.Body.Messages, messages)
	}
	if obs.Body.Temperature != temperature {
		t.Errorf("temperature = %v, want %v", obs.Body.Temperature, temperature)
	}
	if obs.Body.Stream != stream {
		t.Errorf("stream = %v, want %v", obs.Body.Stream, stream)
	}
}
