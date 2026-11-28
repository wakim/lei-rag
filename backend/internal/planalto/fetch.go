package planalto

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultDelay is the polite minimum gap between requests to Planalto.
	DefaultDelay = 2 * time.Second
	// RequestTimeout caps each individual HTTP request.
	RequestTimeout = 60 * time.Second
	// DefaultRetryBackoff is the first wait before retrying a transient failure.
	DefaultRetryBackoff = 500 * time.Millisecond
	// maxAttempts counts the original request and its retries.
	maxAttempts = 3
	// DefaultUserAgent looks like a current desktop Chrome browser: Planalto
	// resets connections opened by non-browser clients.
	DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"
)

// Fetcher downloads law HTML and caches the raw bytes on disk. Reuse one
// Fetcher for a whole ingest run so the delay applies between all requests.
type Fetcher struct {
	Client       *http.Client
	CacheDir     string
	UserAgent    string
	Delay        time.Duration
	RetryBackoff time.Duration // initial backoff; tests may shorten it

	mu          sync.Mutex
	lastRequest time.Time
}

// Get returns the cached bytes for slug, downloading url when no cache exists
// or when refetch is true. Only complete 2xx responses are written to the
// cache. A cache hit makes no HTTP request.
func (f *Fetcher) Get(ctx context.Context, slug, url string, refetch bool) ([]byte, error) {
	if err := validateSlug(slug); err != nil {
		return nil, err
	}
	if strings.TrimSpace(url) == "" {
		return nil, fmt.Errorf("empty URL for law %q", slug)
	}

	dir := f.CacheDir
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache directory %s: %w", dir, err)
	}
	path := filepath.Join(dir, slug+".htm")

	if !refetch {
		data, err := os.ReadFile(path)
		if err == nil {
			return data, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read cache %s: %w", path, err)
		}
	}

	data, err := f.download(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := writeCache(path, data); err != nil {
		return nil, err
	}
	return data, nil
}

func validateSlug(slug string) error {
	if strings.TrimSpace(slug) == "" {
		return fmt.Errorf("empty law slug")
	}
	if slug == "." || slug == ".." || strings.ContainsAny(slug, `/\#:`) {
		return fmt.Errorf("invalid law slug %q: must be a plain file name", slug)
	}
	return nil
}

// download performs the (possibly retried) HTTP request for url.
func (f *Fetcher) download(ctx context.Context, url string) ([]byte, error) {
	client := f.Client
	if client == nil {
		client = &http.Client{}
	}
	ua := f.UserAgent
	if strings.TrimSpace(ua) == "" {
		ua = DefaultUserAgent
	}
	delay := f.Delay
	if delay <= 0 {
		delay = DefaultDelay
	}
	backoff := f.RetryBackoff
	if backoff <= 0 {
		backoff = DefaultRetryBackoff
	}

	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := f.wait(ctx, delay); err != nil {
			return nil, err
		}
		body, retryable, err := f.fetchOnce(ctx, client, ua, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retryable || attempt == maxAttempts-1 {
			return nil, err
		}
		if err := sleep(ctx, backoff<<attempt); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

// fetchOnce makes one request and reports whether a transport/5xx failure is
// worth retrying. Ordinary 4xx responses are never retried.
func (f *Fetcher) fetchOnce(ctx context.Context, client *http.Client, ua, url string) ([]byte, bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, fmt.Errorf("create request for %s: %w", url, err)
	}
	req.Header.Set("User-Agent", ua)

	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, false, fmt.Errorf("GET %s: %w", url, err)
		}
		// Transport errors include connection resets; treat them as transient.
		return nil, true, fmt.Errorf("GET %s: %w", url, err)
	}
	body, readErr := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	if readErr != nil {
		return nil, true, fmt.Errorf("read response from %s: %w", url, readErr)
	}
	if closeErr != nil {
		return nil, false, fmt.Errorf("close response from %s: %w", url, closeErr)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		err := fmt.Errorf("GET %s: unexpected status %s", url, resp.Status)
		return nil, resp.StatusCode >= http.StatusInternalServerError, err
	}
	return body, false, nil
}

// wait reserves a request slot at least delay after the previous request
// started. It applies to retries as well as to a new law.
func (f *Fetcher) wait(ctx context.Context, delay time.Duration) error {
	f.mu.Lock()
	slot := time.Now()
	if !f.lastRequest.IsZero() {
		if earliest := f.lastRequest.Add(delay); slot.Before(earliest) {
			slot = earliest
		}
	}
	f.lastRequest = slot
	f.mu.Unlock()

	if wait := time.Until(slot); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return fmt.Errorf("wait before request: %w", ctx.Err())
		}
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("retry backoff: %w", ctx.Err())
	}
}

// writeCache writes to a temporary file in the cache directory and renames it
// into place, so an interrupted download cannot leave a partial cache file.
func writeCache(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary cache file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write cache file %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close cache file %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace cache file %s: %w", path, err)
	}
	return nil
}
