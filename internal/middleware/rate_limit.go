package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	cleanupInterval = 1 * time.Minute
	limiterIdleTime = 3 * time.Minute
)

type merchantLimiter struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimitMiddleware enforces a per-merchant token bucket rate limit.
type RateLimitMiddleware struct {
	rps      int
	mu       sync.Mutex
	limiters map[string]*merchantLimiter
	stop     chan struct{}
}

// NewRateLimitMiddleware constructs a RateLimitMiddleware and starts the cleanup goroutine.
func NewRateLimitMiddleware(rps int) *RateLimitMiddleware {
	m := &RateLimitMiddleware{
		rps:      rps,
		limiters: make(map[string]*merchantLimiter),
		stop:     make(chan struct{}),
	}
	go m.cleanup()
	return m
}

// Handler returns the rate limit http.Handler wrapper.
func (m *RateLimitMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		merchantID := r.Header.Get(headerMerchantID)
		if merchantID == "" {
			next.ServeHTTP(w, r)
			return
		}

		limiter := m.getLimiter(merchantID)
		if !limiter.Allow() {
			w.Header().Set("Retry-After", "1")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprintf(w, `{"error":"rate limit exceeded"}`)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// Stop halts the background cleanup goroutine.
func (m *RateLimitMiddleware) Stop() {
	close(m.stop)
}

func (m *RateLimitMiddleware) getLimiter(merchantID string) *rate.Limiter {
	m.mu.Lock()
	defer m.mu.Unlock()

	ml, ok := m.limiters[merchantID]
	if !ok {
		ml = &merchantLimiter{
			limiter: rate.NewLimiter(rate.Limit(m.rps), m.rps),
		}
		m.limiters[merchantID] = ml
	}
	ml.lastSeen = time.Now()
	return ml.limiter
}

func (m *RateLimitMiddleware) cleanup() {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.mu.Lock()
			for id, ml := range m.limiters {
				if time.Since(ml.lastSeen) > limiterIdleTime {
					delete(m.limiters, id)
				}
			}
			m.mu.Unlock()
		case <-m.stop:
			return
		}
	}
}
