package proxy_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HeltonPojo/go-api-gateway/internal/config"
	"github.com/HeltonPojo/go-api-gateway/internal/proxy"
)

// fakeBackend returns a test server that records the last request it received.
func fakeBackend(t *testing.T) (*httptest.Server, *http.Request) {
	t.Helper()
	var last *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = r
		w.WriteHeader(http.StatusOK)
	}))
	return srv, last
}

func makeEndpoints(t *testing.T) (config.ServiceEndpoints, map[string]*httptest.Server) {
	t.Helper()
	merchant := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	subscription := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", "subscription")
		w.Header().Set("X-Path", r.URL.Path)
		w.Header().Set("X-Merchant-ID", r.Header.Get("X-Merchant-ID"))
		w.Header().Set("X-Request-ID", r.Header.Get("X-Request-ID"))
		w.WriteHeader(200)
	}))
	billing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", "billing")
		w.WriteHeader(200)
	}))
	payment := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", "payment")
		w.WriteHeader(200)
	}))
	notification := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", "notification")
		w.WriteHeader(200)
	}))
	t.Cleanup(func() {
		merchant.Close()
		subscription.Close()
		billing.Close()
		payment.Close()
		notification.Close()
	})
	return config.ServiceEndpoints{
		MerchantServiceURL:     merchant.URL,
		SubscriptionServiceURL: subscription.URL,
		BillingServiceURL:      billing.URL,
		PaymentServiceURL:      payment.URL,
		NotificationServiceURL: notification.URL,
	}, map[string]*httptest.Server{
		"merchant":     merchant,
		"subscription": subscription,
		"billing":      billing,
		"payment":      payment,
		"notification": notification,
	}
}

func TestRouter_CorrectBackendRouting(t *testing.T) {
	endpoints, _ := makeEndpoints(t)
	router := proxy.NewRouter(endpoints)

	cases := []struct {
		path    string
		backend string
	}{
		{"/api/v1/auth/login", ""},          // no X-Backend header from merchant fake
		{"/api/v1/plans", "subscription"},
		{"/api/v1/customers/abc", "subscription"},
		{"/api/v1/subscriptions", "subscription"},
		{"/api/v1/invoices/123", "billing"},
		{"/api/v1/payments/charge", "payment"},
		{"/api/v1/webhooks/mercadopago", "payment"},
		{"/api/v1/notifications/abc", "notification"},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("%s: expected 200, got %d", tc.path, rr.Code)
		}
		if tc.backend != "" {
			got := rr.Header().Get("X-Backend")
			if got != tc.backend {
				t.Errorf("%s: expected backend %q, got %q", tc.path, tc.backend, got)
			}
		}
	}
}

func TestRouter_StripsPrefixBeforeForwarding(t *testing.T) {
	endpoints, _ := makeEndpoints(t)
	router := proxy.NewRouter(endpoints)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/plans/abc-123", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	forwardedPath := rr.Header().Get("X-Path")
	if forwardedPath != "/plans/abc-123" {
		t.Errorf("expected forwarded path /plans/abc-123, got %s", forwardedPath)
	}
}

func TestRouter_PropagatesHeaders(t *testing.T) {
	endpoints, _ := makeEndpoints(t)
	router := proxy.NewRouter(endpoints)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/subscriptions", nil)
	req.Header.Set("X-Merchant-ID", "merchant-xyz")
	req.Header.Set("X-Request-ID", "req-abc")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Header().Get("X-Merchant-ID") != "merchant-xyz" {
		t.Errorf("X-Merchant-ID not propagated, got: %s", rr.Header().Get("X-Merchant-ID"))
	}
	if rr.Header().Get("X-Request-ID") != "req-abc" {
		t.Errorf("X-Request-ID not propagated, got: %s", rr.Header().Get("X-Request-ID"))
	}
}

func TestRouter_UnknownPath_Returns404(t *testing.T) {
	endpoints, _ := makeEndpoints(t)
	router := proxy.NewRouter(endpoints)

	req := httptest.NewRequest(http.MethodGet, "/unknown/path", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}
