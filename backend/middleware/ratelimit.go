package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type ipLimiter struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type IPRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*ipLimiter
	rate     rate.Limit
	burst    int
}

func NewIPRateLimiter(ratePerMinute int, burst int) *IPRateLimiter {
	rl := &IPRateLimiter{
		limiters: make(map[string]*ipLimiter),
		rate:     rate.Limit(float64(ratePerMinute) / 60.0),
		burst:    burst,
	}
	go rl.cleanup()
	return rl
}

// maxTrackedIPs — жёсткий потолок размера карты лимитеров. При IPv6-ротации
// (много адресов из одной /64) карта иначе растёт неограниченно между чистками.
const maxTrackedIPs = 10000

func (rl *IPRateLimiter) getLimiter(ip string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	v, exists := rl.limiters[ip]
	if !exists {
		// Перед добавлением нового IP освобождаем место: сначала stale-чистка,
		// а если и она не помогла — вытесняем самый старый запись (жёсткий cap).
		if len(rl.limiters) >= maxTrackedIPs {
			rl.evictStaleLocked()
			if len(rl.limiters) >= maxTrackedIPs {
				rl.evictOldestLocked()
			}
		}
		limiter := rate.NewLimiter(rl.rate, rl.burst)
		rl.limiters[ip] = &ipLimiter{limiter: limiter, lastSeen: time.Now()}
		return limiter
	}

	v.lastSeen = time.Now()
	return v.limiter
}

func (rl *IPRateLimiter) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		rl.cleanupOnce()
	}
}

func (rl *IPRateLimiter) cleanupOnce() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.evictStaleLocked()
}

// evictStaleLocked удаляет записи, не обновлявшиеся дольше 10 минут.
// Вызывается под захваченным rl.mu.
func (rl *IPRateLimiter) evictStaleLocked() {
	cutoff := time.Now().Add(-10 * time.Minute)
	for ip, v := range rl.limiters {
		if v.lastSeen.Before(cutoff) {
			delete(rl.limiters, ip)
		}
	}
}

// evictOldestLocked удаляет запись с самым старым lastSeen — жёсткий cap на
// размер карты, когда stale-чистка не освободила достаточно места.
// Вызывается под захваченным rl.mu.
func (rl *IPRateLimiter) evictOldestLocked() {
	var oldestIP string
	var oldest time.Time
	found := false
	for ip, v := range rl.limiters {
		if !found || v.lastSeen.Before(oldest) {
			oldestIP = ip
			oldest = v.lastSeen
			found = true
		}
	}
	if found {
		delete(rl.limiters, oldestIP)
	}
}

func (rl *IPRateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		limiter := rl.getLimiter(ip)

		if !limiter.Allow() {
			c.Header("Retry-After", strconv.Itoa(retryAfterSeconds(rl.rate)))
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "Too many requests. Please slow down.",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// retryAfterSeconds returns how many seconds a client should wait before the
// next request is likely allowed. rate is tokens per second, so a token bucket
// refills one token every 1/rate seconds. A non-positive rate means no refill
// is configured, so fall back to a minute.
func retryAfterSeconds(rate rate.Limit) int {
	if rate <= 0 {
		return 60
	}
	secs := int(math.Ceil(1.0 / float64(rate)))
	if secs < 1 {
		secs = 1
	}
	return secs
}
