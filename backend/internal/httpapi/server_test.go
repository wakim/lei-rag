package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"leirag/internal/store"

	"github.com/gin-gonic/gin"
)

const allowedOrigin = "http://localhost:3000"

type fakePinger struct {
	err   error
	calls int
}

func (f *fakePinger) Ping(context.Context) error {
	f.calls++
	return f.err
}

type fakeLawCounter struct {
	rows []store.CountChunksByLawRow
	err  error
}

func (f *fakeLawCounter) CountChunksByLaw(context.Context) ([]store.CountChunksByLawRow, error) {
	return f.rows, f.err
}

type fakeAskHandler struct {
	called bool
}

func (f *fakeAskHandler) Ask(c *gin.Context) {
	f.called = true
	c.Status(http.StatusNoContent)
}

func newTestRouter(db Pinger, laws LawCounter) *gin.Engine {
	gin.SetMode(gin.TestMode)
	return NewRouter(Dependencies{
		DB:                 db,
		Laws:               laws,
		Ask:                &fakeAskHandler{},
		CORSAllowedOrigins: []string{allowedOrigin},
	})
}

func TestCORSAllowedOriginPreflight(t *testing.T) {
	router := newTestRouter(&fakePinger{}, nil)
	req := httptest.NewRequest(http.MethodOptions, "/api/ask", nil)
	req.Header.Set("Origin", allowedOrigin)
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != allowedOrigin {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, allowedOrigin)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET,POST,OPTIONS" {
		t.Errorf("Access-Control-Allow-Methods = %q, want %q", got, "GET,POST,OPTIONS")
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type" {
		t.Errorf("Access-Control-Allow-Headers = %q, want %q", got, "Content-Type")
	}
	if got := rec.Header().Get("Access-Control-Max-Age"); got != "43200" {
		t.Errorf("Access-Control-Max-Age = %q, want %q", got, "43200")
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("Access-Control-Allow-Credentials = %q, want empty", got)
	}
	if got := rec.Header().Get("Access-Control-Expose-Headers"); got != "" {
		t.Errorf("Access-Control-Expose-Headers = %q, want empty", got)
	}
	if got := rec.Header().Get("Vary"); !strings.Contains(got, "Origin") {
		t.Errorf("Vary = %q, want Origin", got)
	}
}

func TestCORSDisallowedOriginPreflight(t *testing.T) {
	router := newTestRouter(&fakePinger{}, nil)
	req := httptest.NewRequest(http.MethodOptions, "/api/ask", nil)
	req.Header.Set("Origin", "http://evil.example")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
	}
	if got := rec.Header().Get("Vary"); !strings.Contains(got, "Origin") {
		t.Errorf("Vary = %q, want Origin", got)
	}
}

func TestCORSRegexLookingOriginIsMatchedLiterally(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(Dependencies{
		DB:                 &fakePinger{},
		Ask:                &fakeAskHandler{},
		CORSAllowedOrigins: []string{`/https://.+/`},
	})
	req := httptest.NewRequest(http.MethodOptions, "/api/ask", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
	}
}

func TestHealth(t *testing.T) {
	pinger := &fakePinger{}
	router := newTestRouter(pinger, nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got, want := rec.Body.String(), `{"status":"ok"}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if pinger.calls != 1 {
		t.Errorf("Ping calls = %d, want 1", pinger.calls)
	}
}

func TestHealthDatabaseFailure(t *testing.T) {
	pinger := &fakePinger{err: errors.New("database unavailable")}
	router := newTestRouter(pinger, nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestLaws(t *testing.T) {
	counter := &fakeLawCounter{rows: []store.CountChunksByLawRow{
		{Slug: "cdc", ShortName: "CDC", Title: "Código de Defesa do Consumidor", ChunkCount: 114},
		{Slug: "lgpd", ShortName: "LGPD", Title: "Lei Geral de Proteção de Dados", ChunkCount: 72},
	}}
	router := newTestRouter(&fakePinger{}, counter)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/laws", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body struct {
		Laws []lawSummary `json:"laws"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := []lawSummary{
		{Slug: "cdc", ShortName: "CDC", Title: "Código de Defesa do Consumidor", ChunkCount: 114},
		{Slug: "lgpd", ShortName: "LGPD", Title: "Lei Geral de Proteção de Dados", ChunkCount: 72},
	}
	if len(body.Laws) != len(want) {
		t.Fatalf("laws count = %d, want %d", len(body.Laws), len(want))
	}
	for i := range want {
		if body.Laws[i] != want[i] {
			t.Errorf("law[%d] = %+v, want %+v", i, body.Laws[i], want[i])
		}
	}
}

func TestLawsEmpty(t *testing.T) {
	router := newTestRouter(&fakePinger{}, &fakeLawCounter{})
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/laws", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got, want := rec.Body.String(), `{"laws":[]}`; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestAskRouteUsesInjectedHandler(t *testing.T) {
	ask := &fakeAskHandler{}
	gin.SetMode(gin.TestMode)
	router := NewRouter(Dependencies{
		DB:                 &fakePinger{},
		Ask:                ask,
		CORSAllowedOrigins: []string{allowedOrigin},
	})
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ask", nil))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !ask.called {
		t.Error("injected ask handler was not called")
	}
}
