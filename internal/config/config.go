package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ServiceEndpoints holds the base URLs for all internal services.
type ServiceEndpoints struct {
	MerchantServiceURL      string
	SubscriptionServiceURL  string
	BillingServiceURL       string
	PaymentServiceURL       string
	NotificationServiceURL  string
}

// Config holds all gateway configuration loaded from environment variables.
type Config struct {
	Port         string
	LogLevel     string
	Environment  string
	CORSOrigins  []string
	RateLimitRPS int
	Services     ServiceEndpoints
}

// Load reads configuration from environment variables.
func Load() (*Config, error) {
	cfg := &Config{
		Port:        getEnv("PORT", "8080"),
		LogLevel:    getEnv("LOG_LEVEL", "info"),
		Environment: getEnv("ENVIRONMENT", "development"),
		CORSOrigins: splitComma(getEnv("CORS_ORIGINS", "http://localhost:3000")),
		Services: ServiceEndpoints{
			MerchantServiceURL:     requireEnv("MERCHANT_SERVICE_URL"),
			SubscriptionServiceURL: requireEnv("SUBSCRIPTION_SERVICE_URL"),
			BillingServiceURL:      requireEnv("BILLING_SERVICE_URL"),
			PaymentServiceURL:      requireEnv("PAYMENT_SERVICE_URL"),
			NotificationServiceURL: requireEnv("NOTIFICATION_SERVICE_URL"),
		},
	}

	rps, err := strconv.Atoi(getEnv("RATE_LIMIT_RPS", "100"))
	if err != nil {
		return nil, fmt.Errorf("config: RATE_LIMIT_RPS must be an integer: %w", err)
	}
	cfg.RateLimitRPS = rps

	if cfg.Services.MerchantServiceURL == "" ||
		cfg.Services.SubscriptionServiceURL == "" ||
		cfg.Services.BillingServiceURL == "" ||
		cfg.Services.PaymentServiceURL == "" ||
		cfg.Services.NotificationServiceURL == "" {
		return nil, fmt.Errorf("config: all SERVICE_URL env vars are required")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func requireEnv(key string) string {
	return os.Getenv(key)
}

func splitComma(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
