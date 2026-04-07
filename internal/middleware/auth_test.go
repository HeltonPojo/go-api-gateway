package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HeltonPojo/go-api-gateway/internal/middleware"
)

// fakeMerchantServer returns a test server that simulates the Merchant Service.
func fakeMerchantServer(t *testing.T, apiKeyMerchantID, jwtMerchantID string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/merchants/validate-api-key":
			var req struct {
				APIKey string `json:"api_key"`
			}
			json.NewDecoder(r.Body).Decode(&req)
			if req.APIKey == "sk_validkey" {
				w.WriteHeader(http.StatusOK)
				json.NewEncoder(w).Encode(map[string]string{"merchant_id": apiKeyMerchantID})
			} else {
				w.WriteHeader(http.StatusUnauthorized)
			}
		case "/merchants/validate-jwt":
			var req struct {
				Token string `json:"token"`
			}
			json.NewDecoder(r.Body).Decode(&req)
			if req.Token == "validjwt" {
				w.WriteHeader(http.StatusOK)
				json.NewEncoder(w).Encode(map[string]string{"merchant_id": jwtMerchantID})
			} else {
				w.WriteHeader(http.StatusUnauthorized)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func okHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"merchant_id": r.Header.Get("X-Merchant-ID"),
	})
}

func TestAuth_ValidAPIKey(t *testing.T) {
	const merchantID = "merchant-abc"
	srv := fakeMerchantServer(t, merchantID, "")
	defer srv.Close()

	auth := middleware.NewAuthMiddleware(srv.URL)
	handler := auth.Handler(http.HandlerFunc(okHandler))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
	req.Header.Set("Authorization", "Bearer sk_validkey")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var body map[string]string
	json.NewDecoder(rr.Body).Decode(&body)
	if body["merchant_id"] != merchantID {
		t.Errorf("expected merchant_id %s, got %s", merchantID, body["merchant_id"])
	}
}

func TestAuth_ValidJWT(t *testing.T) {
	const merchantID = "merchant-jwt"
	srv := fakeMerchantServer(t, "", merchantID)
	defer srv.Close()

	auth := middleware.NewAuthMiddleware(srv.URL)
	handler := auth.Handler(http.HandlerFunc(okHandler))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/subscriptions", nil)
	req.Header.Set("Authorization", "Bearer validjwt")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var body map[string]string
	json.NewDecoder(rr.Body).Decode(&body)
	if body["merchant_id"] != merchantID {
		t.Errorf("expected merchant_id %s, got %s", merchantID, body["merchant_id"])
	}
}

func TestAuth_InvalidToken(t *testing.T) {
	srv := fakeMerchantServer(t, "", "")
	defer srv.Close()

	auth := middleware.NewAuthMiddleware(srv.URL)
	handler := auth.Handler(http.HandlerFunc(okHandler))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
	req.Header.Set("Authorization", "Bearer invalidtoken")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestAuth_MissingHeader(t *testing.T) {
	srv := fakeMerchantServer(t, "", "")
	defer srv.Close()

	auth := middleware.NewAuthMiddleware(srv.URL)
	handler := auth.Handler(http.HandlerFunc(okHandler))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestAuth_PublicRouteSkipsAuth(t *testing.T) {
	srv := fakeMerchantServer(t, "", "")
	defer srv.Close()

	auth := middleware.NewAuthMiddleware(srv.URL)
	handler := auth.Handler(http.HandlerFunc(okHandler))

	publicRoutes := []string{
		"/health",
		"/api/v1/auth/login",
		"/api/v1/public/subscribe",
		"/api/v1/webhooks/mercadopago",
	}

	for _, path := range publicRoutes {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Errorf("path %s: expected 200, got %d", path, rr.Code)
		}
	}
}

func TestAuth_CacheHit(t *testing.T) {
	const merchantID = "merchant-cached"
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"merchant_id": merchantID})
	}))
	defer srv.Close()

	auth := middleware.NewAuthMiddleware(srv.URL)
	handler := auth.Handler(http.HandlerFunc(okHandler))

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil)
		req.Header.Set("Authorization", "Bearer sk_validkey")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rr.Code)
		}
	}

	if callCount != 1 {
		t.Errorf("expected 1 call to merchant service (cached), got %d", callCount)
	}
}
