package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	headerMerchantID = "X-Merchant-ID"
	cacheTTL         = 5 * time.Second
)

// publicPrefixes are routes that skip authentication entirely.
var publicPrefixes = []string{
	"/health",
	"/api/v1/auth/",
	"/api/v1/public/",
	"/api/v1/webhooks/",
}

type cacheEntry struct {
	merchantID string
	expiresAt  time.Time
}

// AuthMiddleware validates credentials by calling the Merchant Service.
type AuthMiddleware struct {
	merchantServiceURL string
	client             *http.Client
	mu                 sync.Mutex
	cache              map[string]cacheEntry
}

// NewAuthMiddleware constructs an AuthMiddleware.
func NewAuthMiddleware(merchantServiceURL string) *AuthMiddleware {
	return &AuthMiddleware{
		merchantServiceURL: merchantServiceURL,
		client:             &http.Client{Timeout: 5 * time.Second},
		cache:              make(map[string]cacheEntry),
	}
}

// Handler returns the auth middleware http.Handler wrapper.
func (m *AuthMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicRoute(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		token := extractBearer(r)
		if token == "" {
			http.Error(w, `{"error":"missing Authorization header"}`, http.StatusUnauthorized)
			return
		}

		merchantID, err := m.resolve(r, token)
		if err != nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}

		r.Header.Set(headerMerchantID, merchantID)
		next.ServeHTTP(w, r)
	})
}

// resolve checks the cache first, then calls the Merchant Service.
func (m *AuthMiddleware) resolve(r *http.Request, token string) (string, error) {
	if id, ok := m.fromCache(token); ok {
		return id, nil
	}

	var merchantID string
	var err error

	if isAPIKey(token) {
		merchantID, err = m.validateAPIKey(r, token)
	} else {
		merchantID, err = m.validateJWT(r, token)
	}

	if err != nil {
		return "", err
	}

	m.setCache(token, merchantID)
	return merchantID, nil
}

func (m *AuthMiddleware) validateAPIKey(r *http.Request, key string) (string, error) {
	body, _ := json.Marshal(map[string]string{"api_key": key})
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost,
		m.merchantServiceURL+"/merchants/validate-api-key", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	propagateRequestID(r, req)

	resp, err := m.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", errUnauthorized
	}

	var result struct {
		MerchantID string `json:"merchant_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.MerchantID, nil
}

func (m *AuthMiddleware) validateJWT(r *http.Request, token string) (string, error) {
	body, _ := json.Marshal(map[string]string{"token": token})
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost,
		m.merchantServiceURL+"/merchants/validate-jwt", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	propagateRequestID(r, req)

	resp, err := m.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", errUnauthorized
	}

	var result struct {
		MerchantID string `json:"merchant_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.MerchantID, nil
}

func (m *AuthMiddleware) fromCache(token string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.cache[token]
	if !ok || time.Now().After(entry.expiresAt) {
		return "", false
	}
	return entry.merchantID, true
}

func (m *AuthMiddleware) setCache(token, merchantID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cache[token] = cacheEntry{merchantID: merchantID, expiresAt: time.Now().Add(cacheTTL)}
}

func isPublicRoute(path string) bool {
	for _, prefix := range publicPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// isAPIKey returns true if the token looks like an API key (starts with "sk_").
func isAPIKey(token string) bool {
	return strings.HasPrefix(token, "sk_")
}

func extractBearer(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if after, ok := strings.CutPrefix(auth, "Bearer "); ok {
		return strings.TrimSpace(after)
	}
	return ""
}

func propagateRequestID(from, to *http.Request) {
	if id := from.Header.Get("X-Request-ID"); id != "" {
		to.Header.Set("X-Request-ID", id)
	}
}

var errUnauthorized = &authError{}

type authError struct{}

func (e *authError) Error() string { return "unauthorized" }
