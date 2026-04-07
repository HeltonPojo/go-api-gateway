package config_test

import (
	"os"
	"testing"

	"github.com/HeltonPojo/go-api-gateway/internal/config"
)

func setEnv(t *testing.T, kvs map[string]string) {
	t.Helper()
	for k, v := range kvs {
		t.Setenv(k, v)
	}
}

func allServiceURLs() map[string]string {
	return map[string]string{
		"MERCHANT_SERVICE_URL":      "http://merchant:8084",
		"SUBSCRIPTION_SERVICE_URL":  "http://subscription:8081",
		"BILLING_SERVICE_URL":       "http://billing:8082",
		"PAYMENT_SERVICE_URL":       "http://payment:8083",
		"NOTIFICATION_SERVICE_URL":  "http://notification:8085",
	}
}

func TestLoad_Defaults(t *testing.T) {
	setEnv(t, allServiceURLs())

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("expected port 8080, got %s", cfg.Port)
	}
	if cfg.RateLimitRPS != 100 {
		t.Errorf("expected rate limit 100, got %d", cfg.RateLimitRPS)
	}
	if len(cfg.CORSOrigins) != 1 || cfg.CORSOrigins[0] != "http://localhost:3000" {
		t.Errorf("unexpected CORS origins: %v", cfg.CORSOrigins)
	}
}

func TestLoad_CustomValues(t *testing.T) {
	setEnv(t, allServiceURLs())
	t.Setenv("PORT", "9090")
	t.Setenv("RATE_LIMIT_RPS", "50")
	t.Setenv("CORS_ORIGINS", "https://app.example.com, https://admin.example.com")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Port != "9090" {
		t.Errorf("expected port 9090, got %s", cfg.Port)
	}
	if cfg.RateLimitRPS != 50 {
		t.Errorf("expected rate limit 50, got %d", cfg.RateLimitRPS)
	}
	if len(cfg.CORSOrigins) != 2 {
		t.Errorf("expected 2 CORS origins, got %d", len(cfg.CORSOrigins))
	}
}

func TestLoad_ServiceURLs(t *testing.T) {
	setEnv(t, allServiceURLs())

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Services.MerchantServiceURL != "http://merchant:8084" {
		t.Errorf("unexpected merchant URL: %s", cfg.Services.MerchantServiceURL)
	}
	if cfg.Services.SubscriptionServiceURL != "http://subscription:8081" {
		t.Errorf("unexpected subscription URL: %s", cfg.Services.SubscriptionServiceURL)
	}
}

func TestLoad_InvalidRateLimit(t *testing.T) {
	setEnv(t, allServiceURLs())
	t.Setenv("RATE_LIMIT_RPS", "not-a-number")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error for invalid RATE_LIMIT_RPS")
	}
}

func TestLoad_MissingServiceURL(t *testing.T) {
	// Set only some service URLs — leave BILLING_SERVICE_URL unset
	t.Setenv("MERCHANT_SERVICE_URL", "http://merchant:8084")
	t.Setenv("SUBSCRIPTION_SERVICE_URL", "http://subscription:8081")
	t.Setenv("BILLING_SERVICE_URL", "")
	t.Setenv("PAYMENT_SERVICE_URL", "http://payment:8083")
	t.Setenv("NOTIFICATION_SERVICE_URL", "http://notification:8085")
	os.Unsetenv("BILLING_SERVICE_URL")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error when service URLs are missing")
	}
}
