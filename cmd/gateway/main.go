package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/HeltonPojo/go-api-gateway/internal/config"
	"github.com/HeltonPojo/go-api-gateway/internal/health"
	"github.com/HeltonPojo/go-api-gateway/internal/middleware"
	"github.com/HeltonPojo/go-api-gateway/internal/proxy"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}

	logLevel := slog.LevelInfo
	if cfg.LogLevel == "debug" {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel}))
	logger.Info("starting api gateway", slog.String("env", cfg.Environment), slog.String("port", cfg.Port))

	// --- Middleware ---
	auth := middleware.NewAuthMiddleware(cfg.Services.MerchantServiceURL)
	rateLimiter := middleware.NewRateLimitMiddleware(cfg.RateLimitRPS)
	defer rateLimiter.Stop()

	// --- Router ---
	router := proxy.NewRouter(cfg.Services)

	// --- Middleware chain: Recovery → RequestID → Logger → CORS → RateLimit → Auth → Proxy ---
	var handler http.Handler = router
	handler = auth.Handler(handler)
	handler = rateLimiter.Handler(handler)
	handler = middleware.CORS(cfg.CORSOrigins)(handler)
	handler = middleware.Logger(logger)(handler)
	handler = middleware.RequestID(handler)
	handler = middleware.Recovery(logger)(handler)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler)
	mux.Handle("/", handler)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 35 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// --- Graceful shutdown ---
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Info("gateway listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", slog.Any("err", err))
			os.Exit(1)
		}
	}()

	<-quit
	logger.Info("shutting down")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("shutdown error", slog.Any("err", err))
		os.Exit(1)
	}

	logger.Info("gateway stopped")
}
