package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func router(l *Limiter, trusted []string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	_ = r.SetTrustedProxies(trusted)
	r.POST("/a", l.Middleware(), func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/b", l.Middleware(), func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func hit(r *gin.Engine, path, remote, forwarded string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req.RemoteAddr = remote + ":5555"
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestLimiter(t *testing.T) {
	t.Run("[ACC-E24] a client over the limit per minute gets 429 TOO_MANY_REQUESTS with Retry-After, across both operations, and the handler does not run", func(t *testing.T) {
		c := &clock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
		l := New(3, time.Minute, c.Now)
		r := router(l, nil)

		assert.Equal(t, http.StatusOK, hit(r, "/a", "10.0.0.1", "").Code)
		assert.Equal(t, http.StatusOK, hit(r, "/b", "10.0.0.1", "").Code)
		assert.Equal(t, http.StatusOK, hit(r, "/a", "10.0.0.1", "").Code)
		w := hit(r, "/b", "10.0.0.1", "")
		assert.Equal(t, http.StatusTooManyRequests, w.Code)
		assert.Contains(t, w.Body.String(), `"code":"TOO_MANY_REQUESTS"`)
		assert.Equal(t, "60", w.Header().Get("Retry-After"))

		assert.Equal(t, http.StatusOK, hit(r, "/a", "10.0.0.2", "").Code, "another client has its own count")

		c.now = c.now.Add(time.Minute)
		assert.Equal(t, http.StatusOK, hit(r, "/a", "10.0.0.1", "").Code, "a new minute starts a new count")
	})

	t.Run("[ACC-E24] the client is the address that connects: X-Forwarded-For does not choose it unless the proxy is trusted", func(t *testing.T) {
		c := &clock{now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
		l := New(1, time.Minute, c.Now)
		r := router(l, nil)
		assert.Equal(t, http.StatusOK, hit(r, "/a", "10.0.0.1", "1.1.1.1").Code)
		assert.Equal(t, http.StatusTooManyRequests, hit(r, "/a", "10.0.0.1", "2.2.2.2").Code)

		behindProxy := router(New(1, time.Minute, c.Now), []string{"10.0.0.9"})
		assert.Equal(t, http.StatusOK, hit(behindProxy, "/a", "10.0.0.9", "1.1.1.1").Code)
		assert.Equal(t, http.StatusOK, hit(behindProxy, "/a", "10.0.0.9", "2.2.2.2").Code)
		assert.Equal(t, http.StatusTooManyRequests, hit(behindProxy, "/a", "10.0.0.9", "1.1.1.1").Code)
	})
}
