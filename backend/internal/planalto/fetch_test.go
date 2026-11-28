package planalto

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestFetcherCacheHitMakesNoRequest(t *testing.T) {
	const cached = "cached law HTML"
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte("unexpected download"))
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	path := filepath.Join(cacheDir, "cdc.htm")
	if err := os.WriteFile(path, []byte(cached), 0o600); err != nil {
		t.Fatalf("write cache fixture: %v", err)
	}
	fetcher := Fetcher{Client: server.Client(), CacheDir: cacheDir}

	got, err := fetcher.Get(context.Background(), "cdc", server.URL, false)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !bytes.Equal(got, []byte(cached)) {
		t.Fatalf("Get() = %q, want %q", got, cached)
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("requests = %d, want 0", got)
	}
}

func TestFetcherRetriesAfter500AndCreatesCache(t *testing.T) {
	const downloaded = "downloaded law HTML"
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(downloaded))
	}))
	defer server.Close()

	cacheDir := filepath.Join(t.TempDir(), "nested", "raw")
	fetcher := Fetcher{Client: server.Client(), CacheDir: cacheDir}

	got, err := fetcher.Get(context.Background(), "cdc", server.URL, false)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !bytes.Equal(got, []byte(downloaded)) {
		t.Fatalf("Get() = %q, want %q", got, downloaded)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
	cached, err := os.ReadFile(filepath.Join(cacheDir, "cdc.htm"))
	if err != nil {
		t.Fatalf("read created cache: %v", err)
	}
	if !bytes.Equal(cached, []byte(downloaded)) {
		t.Fatalf("cache = %q, want %q", cached, downloaded)
	}
}

func TestFetcherSendsConfiguredUserAgent(t *testing.T) {
	const userAgent = "configured-desktop-browser/1.0"
	headers := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers <- r.UserAgent()
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	fetcher := Fetcher{
		Client:    server.Client(),
		CacheDir:  t.TempDir(),
		UserAgent: userAgent,
	}
	if _, err := fetcher.Get(context.Background(), "cdc", server.URL, false); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got := <-headers; got != userAgent {
		t.Fatalf("User-Agent = %q, want %q", got, userAgent)
	}
}

func TestFetcherRefetchIgnoresCache(t *testing.T) {
	const (
		cachedHTML = "cached law HTML"
		downloaded = "refetched law HTML"
	)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(downloaded))
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	path := filepath.Join(cacheDir, "cdc.htm")
	if err := os.WriteFile(path, []byte(cachedHTML), 0o600); err != nil {
		t.Fatalf("write cache fixture: %v", err)
	}
	fetcher := Fetcher{Client: server.Client(), CacheDir: cacheDir}

	got, err := fetcher.Get(context.Background(), "cdc", server.URL, false)
	if err != nil {
		t.Fatalf("Get() from cache error = %v", err)
	}
	if !bytes.Equal(got, []byte(cachedHTML)) {
		t.Fatalf("Get() from cache = %q, want %q", got, cachedHTML)
	}
	got, err = fetcher.Get(context.Background(), "cdc", server.URL, true)
	if err != nil {
		t.Fatalf("Get() with refetch error = %v", err)
	}
	if !bytes.Equal(got, []byte(downloaded)) {
		t.Fatalf("Get() with refetch = %q, want %q", got, downloaded)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	cached, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read replaced cache: %v", err)
	}
	if !bytes.Equal(cached, []byte(downloaded)) {
		t.Fatalf("replaced cache = %q, want %q", cached, downloaded)
	}
}
