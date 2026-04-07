package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HeltonPojo/go-api-gateway/internal/middleware"
)

func TestRateLimit_AllowsUnderLimit(t *testing.T) {
	rl := middleware.NewRateLimitMiddleware(10)
	defer rl.Stop()

	handler := rl.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
		req.Header.Set("X-Merchant-ID", "merchant-abc")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rr.Code)
		}
	}
}

func TestRateLimit_BlocksOverLimit(t *testing.T) {
	// RPS of 1 — burst of 1. Second request should be rejected.
	rl := middleware.NewRateLimitMiddleware(1)
	defer rl.Stop()

	handler := rl.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	got429 := false
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
		req.Header.Set("X-Merchant-ID", "merchant-abc")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code == http.StatusTooManyRequests {
			got429 = true
			// Verify Retry-After header is set
			if rr.Header().Get("Retry-After") == "" {
				t.Error("expected Retry-After header on 429")
			}
			break
		}
	}

	if !got429 {
		t.Error("expected at least one 429 response")
	}
}

func TestRateLimit_IsolatedPerMerchant(t *testing.T) {
	// RPS of 1 — exhaust merchant-a, merchant-b should still pass.
	rl := middleware.NewRateLimitMiddleware(1)
	defer rl.Stop()

	handler := rl.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Exhaust merchant-a
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
		req.Header.Set("X-Merchant-ID", "merchant-a")
		httptest.NewRecorder()
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}

	// merchant-b should still get through
	req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
	req.Header.Set("X-Merchant-ID", "merchant-b")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("merchant-b should not be rate limited, got %d", rr.Code)
	}
}

func TestRateLimit_NoMerchantIDPassesThrough(t *testing.T) {
	// Public routes have no X-Merchant-ID — should not be rate limited.
	rl := middleware.NewRateLimitMiddleware(1)
	defer rl.Stop()

	handler := rl.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d without merchant ID: expected 200, got %d", i, rr.Code)
		}
	}
}
