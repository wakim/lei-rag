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

	"leirag/internal/rag"

	"github.com/gin-gonic/gin"
)

type fakeSearcher struct {
	results   []rag.Result
	err       error
	questions []string
	calls     int
}

func (f *fakeSearcher) Search(_ context.Context, question string) ([]rag.Result, error) {
	f.calls++
	f.questions = append(f.questions, question)
	return f.results, f.err
}

func newSearchTestRouter(searcher Searcher) (*gin.Engine, *fakeAskHandler) {
	gin.SetMode(gin.TestMode)
	ask := &fakeAskHandler{}
	router := NewRouter(Dependencies{
		DB:                 &fakePinger{},
		Ask:                ask,
		Search:             searcher,
		CORSAllowedOrigins: []string{allowedOrigin},
	})
	return router, ask
}

func serveSearchRequest(router *gin.Engine, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/search", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestSearchSuccess(t *testing.T) {
	searcher := &fakeSearcher{results: []rag.Result{
		{
			LawShortName: "CDC",
			Article:      "Art. 49",
			Path:         "Título I",
			Score:        0.91,
			Content:      "O consumidor pode desistir do contrato.",
			URL:          "https://www.planalto.gov.br/ccivil_03/leis/l8078comp.htm#art49",
		},
		{
			LawShortName: "LGPD",
			Article:      "Art. 7",
			Path:         "Capítulo II",
			Score:        0.72,
			Content:      "Tratamento de dados pessoais.",
			URL:          "https://www.planalto.gov.br/ccivil_03/_ato2015-2018/2015/lei/l13709.htm#art7",
		},
	}}
	router, ask := newSearchTestRouter(searcher)

	rec := serveSearchRequest(router, `{"question":"  Posso desistir do contrato?  ","laws":["lgpd"]}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if ask.called {
		t.Error("search invoked the ask/chat handler")
	}
	if searcher.calls != 1 {
		t.Fatalf("Search calls = %d, want 1", searcher.calls)
	}
	if want := []string{"Posso desistir do contrato?"}; !reflect.DeepEqual(searcher.questions, want) {
		t.Errorf("questions = %q, want %q", searcher.questions, want)
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response envelope: %v", err)
	}
	if len(envelope) != 1 || envelope["results"] == nil {
		t.Fatalf("response fields = %v, want only results", envelope)
	}
	var objects []map[string]json.RawMessage
	if err := json.Unmarshal(envelope["results"], &objects); err != nil {
		t.Fatalf("decode result objects: %v", err)
	}
	wantKeys := []string{"n", "law", "article", "path", "url", "score", "content"}
	if len(objects) != 2 {
		t.Fatalf("result count = %d, want 2", len(objects))
	}
	for i, object := range objects {
		if len(object) != len(wantKeys) {
			t.Errorf("result[%d] has %d fields, want %d: %v", i, len(object), len(wantKeys), object)
		}
		for _, key := range wantKeys {
			if _, ok := object[key]; !ok {
				t.Errorf("result[%d] is missing field %q", i, key)
			}
		}
	}

	var body searchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := searchResponse{Results: []sourceEvent{
		{N: 1, Law: "CDC", Article: "Art. 49", Path: "Título I", Score: 0.91, Content: "O consumidor pode desistir do contrato.", URL: "https://www.planalto.gov.br/ccivil_03/leis/l8078comp.htm#art49"},
		{N: 2, Law: "LGPD", Article: "Art. 7", Path: "Capítulo II", Score: 0.72, Content: "Tratamento de dados pessoais.", URL: "https://www.planalto.gov.br/ccivil_03/_ato2015-2018/2015/lei/l13709.htm#art7"},
	}}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("response = %+v, want %+v", body, want)
	}
}

func TestSearchEmpty(t *testing.T) {
	searcher := &fakeSearcher{}
	router, ask := newSearchTestRouter(searcher)

	rec := serveSearchRequest(router, `{"question":"Pergunta sem resultados","laws":[]}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got, want := rec.Body.String(), `{"results":[]}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if searcher.calls != 1 {
		t.Errorf("Search calls = %d, want 1", searcher.calls)
	}
	if ask.called {
		t.Error("search invoked the ask/chat handler")
	}
}

func TestSearchInvalidQuestion(t *testing.T) {
	longQuestion, err := json.Marshal(map[string]string{"question": strings.Repeat("á", maxQuestionRunes+1)})
	if err != nil {
		t.Fatalf("marshal long question: %v", err)
	}
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "missing", body: `{}`, want: `{"error":"O campo question não pode ser vazio."}`},
		{name: "blank", body: `{"question":" \n\t "}`, want: `{"error":"O campo question não pode ser vazio."}`},
		{name: "too long", body: string(longQuestion), want: `{"error":"O campo question deve ter no máximo 1000 caracteres."}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			searcher := &fakeSearcher{}
			router, ask := newSearchTestRouter(searcher)

			rec := serveSearchRequest(router, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if got := rec.Body.String(); got != tt.want {
				t.Errorf("body = %q, want %q", got, tt.want)
			}
			if searcher.calls != 0 {
				t.Errorf("Search calls = %d, want 0", searcher.calls)
			}
			if ask.called {
				t.Error("search invoked the ask/chat handler")
			}
		})
	}
}

func TestSearchMalformedJSON(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "invalid", body: `{"question":`, want: `{"error":"Não foi possível interpretar o JSON da requisição."}`},
		{name: "multiple objects", body: `{"question":"Pergunta"} {"question":"Outra"}`, want: `{"error":"O corpo da requisição deve conter apenas um objeto JSON."}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			searcher := &fakeSearcher{}
			router, _ := newSearchTestRouter(searcher)

			rec := serveSearchRequest(router, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if got := rec.Body.String(); got != tt.want {
				t.Errorf("body = %q, want %q", got, tt.want)
			}
			if searcher.calls != 0 {
				t.Errorf("Search calls = %d, want 0", searcher.calls)
			}
		})
	}
}

func TestSearchRetrievalFailure(t *testing.T) {
	searcher := &fakeSearcher{err: errors.New("retrieval unavailable")}
	router, ask := newSearchTestRouter(searcher)

	rec := serveSearchRequest(router, `{"question":"Pergunta válida"}`)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusInternalServerError, rec.Body.String())
	}
	if got, want := rec.Body.String(), `{"error":"Não foi possível buscar trechos das leis."}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if searcher.calls != 1 {
		t.Errorf("Search calls = %d, want 1", searcher.calls)
	}
	if ask.called {
		t.Error("search invoked the ask/chat handler")
	}
}
