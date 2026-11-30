package httpapi

import (
	"fmt"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// maxRateBuckets bounds the per-client map. When it is exceeded, buckets that
// have refilled completely (idle clients) are dropped.
const maxRateBuckets = 10000

// rateLimiter is a per-client token bucket: each client may spend up to burst
// requests at once, refilled at perMinute requests per minute. It holds only
// client keys and counters, never request data.
type rateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*rateBucket
	perSecond float64
	burst     float64
	now       func() time.Time
}

type rateBucket struct {
	tokens float64
	last   time.Time
}

// newRateLimiter returns nil when perMinute is not positive, which disables
// limiting. A non-positive burst defaults to perMinute.
func newRateLimiter(perMinute, burst int) *rateLimiter {
	if perMinute <= 0 {
		return nil
	}
	if burst <= 0 {
		burst = perMinute
	}
	return &rateLimiter{
		buckets:   make(map[string]*rateBucket),
		perSecond: float64(perMinute) / 60,
		burst:     float64(burst),
		now:       time.Now,
	}
}

// allow spends one token for key. When none is left it returns false and how
// long until the next token is available.
func (l *rateLimiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxRateBuckets {
			l.pruneLocked(now)
		}
		b = &rateBucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.perSecond)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.perSecond * float64(time.Second))
	return false, wait
}

func (l *rateLimiter) pruneLocked(now time.Time) {
	for key, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.perSecond >= l.burst {
			delete(l.buckets, key)
		}
	}
}

// rateLimitMiddleware rejects a client over its budget with JSON 429 before the
// handler reads the body, so no retrieval or provider call happens. It is
// registered per route after CORS, so 429 responses still carry the CORS
// headers the browser needs to read them. A nil limiter passes everything.
func rateLimitMiddleware(limiter *rateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil {
			c.Next()
			return
		}
		ok, wait := limiter.allow(c.ClientIP())
		if ok {
			c.Next()
			return
		}
		seconds := int(math.Ceil(wait.Seconds()))
		if seconds < 1 {
			seconds = 1
		}
		c.Header("Retry-After", fmt.Sprint(seconds))
		jsonError(c, http.StatusTooManyRequests,
			fmt.Sprintf("Muitas requisições. Tente novamente em %d s.", seconds))
	}
}
