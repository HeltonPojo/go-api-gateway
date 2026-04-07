package proxy

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/HeltonPojo/go-api-gateway/internal/config"
)

const requestTimeout = 30 * time.Second

// route maps a URL prefix to a backend service URL.
type route struct {
	prefix  string
	backend string
}

// Router holds the ordered route table and dispatches requests to backends.
type Router struct {
	routes []route
	client *http.Client
}

// NewRouter builds the route table from the service config.
func NewRouter(svc config.ServiceEndpoints) *Router {
	return &Router{
		routes: []route{
			{"/api/v1/auth/", svc.MerchantServiceURL},
			{"/api/v1/plans/", svc.SubscriptionServiceURL},
			{"/api/v1/plans", svc.SubscriptionServiceURL},
			{"/api/v1/customers/", svc.SubscriptionServiceURL},
			{"/api/v1/customers", svc.SubscriptionServiceURL},
			{"/api/v1/subscriptions/", svc.SubscriptionServiceURL},
			{"/api/v1/subscriptions", svc.SubscriptionServiceURL},
			{"/api/v1/sources/", svc.SubscriptionServiceURL},
			{"/api/v1/sources", svc.SubscriptionServiceURL},
			{"/api/v1/analytics/", svc.SubscriptionServiceURL},
			{"/api/v1/events/", svc.SubscriptionServiceURL},
			{"/api/v1/events", svc.SubscriptionServiceURL},
			{"/api/v1/public/", svc.SubscriptionServiceURL},
			{"/api/v1/invoices/", svc.BillingServiceURL},
			{"/api/v1/invoices", svc.BillingServiceURL},
			{"/api/v1/payments/", svc.PaymentServiceURL},
			{"/api/v1/webhooks/", svc.PaymentServiceURL},
			{"/api/v1/notifications/", svc.NotificationServiceURL},
		},
		client: &http.Client{Timeout: requestTimeout},
	}
}

// ServeHTTP dispatches the request to the correct backend.
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	backend := rt.match(r.URL.Path)
	if backend == "" {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	target, err := url.Parse(backend)
	if err != nil {
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
		return
	}

	proxy := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = target.Scheme
			req.URL.Host = target.Host
			// Strip /api/v1 prefix before forwarding
			req.URL.Path = strings.TrimPrefix(req.URL.Path, "/api/v1")
			if req.URL.Path == "" {
				req.URL.Path = "/"
			}
			req.Host = target.Host
			// Propagate tracing headers
			if id := r.Header.Get("X-Request-ID"); id != "" {
				req.Header.Set("X-Request-ID", id)
			}
			if id := r.Header.Get("X-Merchant-ID"); id != "" {
				req.Header.Set("X-Merchant-ID", id)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprintf(w, `{"error":"upstream service unavailable"}`)
		},
	}

	proxy.ServeHTTP(w, r)
}

// match returns the backend URL for the first matching prefix, or empty string.
func (rt *Router) match(path string) string {
	for _, r := range rt.routes {
		if strings.HasPrefix(path, r.prefix) {
			return r.backend
		}
	}
	return ""
}
