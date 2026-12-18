// Package ratelimit limits how many requests a client makes per window (ACC-E24). The count lives
// in the memory of the api: there is a single instance (DEC-T02).
package ratelimit

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Limiter counts requests per client address in fixed windows.
type Limiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	windows map[string]*window
	swept   time.Time
}

type window struct {
	start time.Time
	count int
}

// New allows limit requests per window to each client; now is the clock (time.Now in production).
func New(limit int, per time.Duration, now func() time.Time) *Limiter {
	return &Limiter{limit: limit, window: per, now: now, windows: map[string]*window{}}
}

// allow counts a request of key and says whether it is within the limit, and if not, how long
// until the window ends.
func (l *Limiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.swept) >= l.window {
		for k, w := range l.windows {
			if now.Sub(w.start) >= l.window {
				delete(l.windows, k)
			}
		}
		l.swept = now
	}
	w, ok := l.windows[key]
	if !ok || now.Sub(w.start) >= l.window {
		w = &window{start: now}
		l.windows[key] = w
	}
	if w.count >= l.limit {
		return false, w.start.Add(l.window).Sub(now)
	}
	w.count++
	return true, 0
}

// Middleware rejects, with 429 TOO_MANY_REQUESTS and Retry-After, the requests of a client over the
// limit. The client is gin's ClientIP: the connecting address, or the X-Forwarded-For of a trusted
// proxy (TRUSTED_PROXIES), never an address the client chooses.
func (l *Limiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, retry := l.allow(c.ClientIP())
		if !ok {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Too many requests: try again later",
				"code":  "TOO_MANY_REQUESTS",
			})
			return
		}
		c.Next()
	}
}
