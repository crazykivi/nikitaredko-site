package middleware

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

func TestNewIPRateLimiter(t *testing.T) {
	rl := NewIPRateLimiter(60, 5)
	if want := rate.Limit(1.0); rl.rate != want {
		t.Errorf("rate = %v, want %v", rl.rate, want)
	}
	if rl.burst != 5 {
		t.Errorf("burst = %d, want 5", rl.burst)
	}
	if rl.limiters == nil {
		t.Error("limiters map is nil")
	}
}

func TestRateLimitBurstAnd429(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rl := &IPRateLimiter{
		limiters: make(map[string]*ipLimiter),
		rate:     0,
		burst:    2,
	}
	r := gin.New()
	_ = r.SetTrustedProxies(nil)

	var calls atomic.Int32
	r.GET("/test", rl.Middleware(), func(c *gin.Context) {
		calls.Add(1)
		c.Status(http.StatusOK)
	})

	doReq := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.RemoteAddr = "1.2.3.4:1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	for i := 0; i < 2; i++ {
		w := doReq()
		if w.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, w.Code)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("handler calls = %d, want 2", calls.Load())
	}

	w := doReq()
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("third request status = %d, want 429", w.Code)
	}
	if got := w.Header().Get("Retry-After"); got != "60" {
		t.Errorf("Retry-After = %q, want 60", got)
	}
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["error"] != "Too many requests. Please slow down." {
		t.Errorf("error = %q", body["error"])
	}
	if calls.Load() != 2 {
		t.Errorf("handler must not be called on 429, calls = %d", calls.Load())
	}
}

func TestRetryAfterSeconds(t *testing.T) {
	tests := []struct {
		name string
		rate rate.Limit
		want int
	}{
		{"no refill configured", 0, 60},
		{"60 per minute", rate.Limit(1), 1},
		{"1 per minute", rate.Limit(1) / 60, 60},
		{"120 per minute", rate.Limit(2), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := retryAfterSeconds(tt.rate); got != tt.want {
				t.Errorf("retryAfterSeconds(%v) = %d, want %d", tt.rate, got, tt.want)
			}
		})
	}
}

func TestRateLimitIPIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rl := &IPRateLimiter{
		limiters: make(map[string]*ipLimiter),
		rate:     0,
		burst:    1,
	}
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.GET("/test", rl.Middleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	doReq := func(ip string) int {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.RemoteAddr = ip + ":1234"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	if code := doReq("1.1.1.1"); code != http.StatusOK {
		t.Fatalf("first ip first request = %d, want 200", code)
	}
	if code := doReq("1.1.1.1"); code != http.StatusTooManyRequests {
		t.Fatalf("first ip second request = %d, want 429", code)
	}
	if code := doReq("2.2.2.2"); code != http.StatusOK {
		t.Fatalf("second ip first request = %d, want 200", code)
	}
}

func TestGetLimiter(t *testing.T) {
	rl := &IPRateLimiter{
		limiters: make(map[string]*ipLimiter),
		rate:     0,
		burst:    1,
	}

	first := rl.getLimiter("1.2.3.4")
	if len(rl.limiters) != 1 {
		t.Fatalf("limiters count = %d, want 1", len(rl.limiters))
	}
	second := rl.getLimiter("1.2.3.4")
	if first != second {
		t.Error("getLimiter must return same limiter for same ip")
	}

	old := time.Now().Add(-time.Hour)
	rl.limiters["1.2.3.4"].lastSeen = old
	rl.getLimiter("1.2.3.4")
	if !rl.limiters["1.2.3.4"].lastSeen.After(old) {
		t.Error("lastSeen should be updated on existing limiter")
	}

	rl.getLimiter("5.6.7.8")
	if len(rl.limiters) != 2 {
		t.Errorf("limiters count = %d, want 2", len(rl.limiters))
	}
}

func TestGetLimiterCapsMapSize(t *testing.T) {
	rl := &IPRateLimiter{
		limiters: make(map[string]*ipLimiter),
		rate:     0,
		burst:    1,
	}

	now := time.Now()
	for i := 0; i < maxTrackedIPs; i++ {
		rl.limiters[fmt.Sprintf("10.0.%d.%d", i/256, i%256)] = &ipLimiter{
			limiter:  rate.NewLimiter(0, 1),
			lastSeen: now,
		}
	}

	rl.getLimiter("9.9.9.9")

	if len(rl.limiters) > maxTrackedIPs {
		t.Errorf("limiters count = %d, want <= %d", len(rl.limiters), maxTrackedIPs)
	}
	if _, ok := rl.limiters["9.9.9.9"]; !ok {
		t.Error("new limiter must be present after eviction")
	}
}

func TestGetLimiterEvictsStaleBeforeCap(t *testing.T) {
	rl := &IPRateLimiter{
		limiters: make(map[string]*ipLimiter),
		rate:     0,
		burst:    1,
	}

	stale := time.Now().Add(-11 * time.Minute)
	for i := 0; i < maxTrackedIPs; i++ {
		rl.limiters[fmt.Sprintf("10.0.%d.%d", i/256, i%256)] = &ipLimiter{
			limiter:  rate.NewLimiter(0, 1),
			lastSeen: stale,
		}
	}

	rl.getLimiter("9.9.9.9")

	// Все записи были stale — stale-чистка должна была удалить их до cap,
	// поэтому в карте остаётся только новый IP.
	if len(rl.limiters) != 1 {
		t.Errorf("limiters count = %d, want 1 (stale entries evicted)", len(rl.limiters))
	}
	if _, ok := rl.limiters["9.9.9.9"]; !ok {
		t.Error("new limiter must be present")
	}
}

func TestCleanupOnce(t *testing.T) {
	now := time.Now()
	rl := &IPRateLimiter{
		limiters: map[string]*ipLimiter{
			"old":   {limiter: rate.NewLimiter(0, 1), lastSeen: now.Add(-11 * time.Minute)},
			"fresh": {limiter: rate.NewLimiter(0, 1), lastSeen: now},
			"edge":  {limiter: rate.NewLimiter(0, 1), lastSeen: now.Add(-9 * time.Minute)},
		},
		rate:  0,
		burst: 1,
	}

	rl.cleanupOnce()

	if _, ok := rl.limiters["old"]; ok {
		t.Error("stale limiter should be removed")
	}
	if _, ok := rl.limiters["fresh"]; !ok {
		t.Error("fresh limiter should remain")
	}
	if _, ok := rl.limiters["edge"]; !ok {
		t.Error("recent limiter (9m) should remain")
	}
}
