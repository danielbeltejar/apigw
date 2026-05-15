package middleware

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"apigw/internal/config"
)

// rateLimiter implements a token bucket per key.
type rateLimiter struct {
	mu      sync.RWMutex
	buckets map[string]*bucket
	cfg     config.RateLimit
}

type bucket struct {
	tokens   float64
	lastSeen time.Time
}

func newRateLimiter(cfg config.RateLimit) *rateLimiter {
	rl := &rateLimiter{
		buckets: make(map[string]*bucket),
		cfg:     cfg,
	}
	go rl.cleanup()
	return rl
}

func (rl *rateLimiter) cleanup() {
	ticker := time.NewTicker(rl.cfg.TTL)
	defer ticker.Stop()
	for range ticker.C {
		rl.mu.Lock()
		now := time.Now()
		for k, b := range rl.buckets {
			if now.Sub(b.lastSeen) > rl.cfg.TTL {
				delete(rl.buckets, k)
			}
		}
		rl.mu.Unlock()
	}
}

func (rl *rateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.buckets[key]
	if !ok {
		b = &bucket{tokens: float64(rl.cfg.Burst) - 1, lastSeen: time.Now()}
		rl.buckets[key] = b
		return true
	}

	now := time.Now()
	elapsed := now.Sub(b.lastSeen).Seconds()
	b.tokens = min(float64(rl.cfg.Burst), b.tokens+elapsed*rl.cfg.RPS)
	b.lastSeen = now

	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// RateLimit returns a middleware that rate-limits requests by remote IP.
func RateLimit(cfg config.RateLimit) Middleware {
	if !cfg.Enabled {
		return func(next http.Handler) http.Handler { return next }
	}
	rl := newRateLimiter(cfg)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip, _, _ := net.SplitHostPort(r.RemoteAddr)
			if ip == "" {
				ip = r.RemoteAddr
			}
			key := ip
			if cfg.PerRoute {
				key = fmt.Sprintf("%s|%s", ip, r.URL.Path)
			}
			if !rl.allow(key) {
				w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%.0f", cfg.RPS))
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Retry-After", fmt.Sprintf("%.0f", 1/cfg.RPS))
				http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
