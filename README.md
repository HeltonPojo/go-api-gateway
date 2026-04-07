# go-api-gateway

A lightweight, production-ready API Gateway written in Go. Handles authentication, rate limiting, CORS, request tracing, and reverse proxying — with zero external dependencies beyond the standard library and `golang.org/x/time/rate`.

---

## Features

- **JWT & API Key authentication** — delegates validation to a configurable auth service; injects `X-Merchant-ID` header for downstream services
- **Per-tenant rate limiting** — in-memory token bucket per merchant ID (`golang.org/x/time/rate`); returns `429` with `Retry-After` header
- **Reverse proxy routing** — URL prefix → backend service mapping using `net/http/httputil`; strips `/api/v1` prefix before forwarding
- **CORS** — strict origin allowlist, preflight caching, credentials support
- **Request ID propagation** — assigns UUID to every request; flows via `X-Request-ID` through all upstream calls
- **Structured logging** — JSON logs with `log/slog`; records method, path, status, duration, request ID
- **Panic recovery** — catches unhandled panics, logs stack trace, returns `500`
- **Graceful shutdown** — drains in-flight requests on `SIGINT`/`SIGTERM`

---

## Architecture

```
Client
  │
  ▼
API Gateway :8080
  │
  ├─ /health          → health check (no auth)
  │
  └─ /api/v1/*        → middleware chain
       Recovery
       → RequestID
       → Logger
       → CORS
       → RateLimit (per merchant)
       → Auth (JWT or API key → X-Merchant-ID)
       → ReverseProxy
            ├─ /api/v1/auth/*          → Auth Service
            ├─ /api/v1/plans/*         → Subscription Service
            ├─ /api/v1/customers/*     → Subscription Service
            ├─ /api/v1/subscriptions/* → Subscription Service
            ├─ /api/v1/sources/*       → Subscription Service
            ├─ /api/v1/analytics/*     → Subscription Service
            ├─ /api/v1/events/*        → Subscription Service
            ├─ /api/v1/public/*        → Subscription Service (no auth)
            ├─ /api/v1/invoices/*      → Billing Service
            ├─ /api/v1/payments/*      → Payment Service
            ├─ /api/v1/webhooks/*      → Payment Service (no auth)
            └─ /api/v1/notifications/* → Notification Service
```

### Authentication flow

```
Request with Authorization: Bearer <token>
  │
  ├─ token starts with "sk_"  → POST /merchants/validate-api-key {"api_key": "..."}
  └─ otherwise                → POST /merchants/validate-jwt     {"token": "..."}
                                        │
                                        ▼
                               Auth Service returns {"merchant_id": "uuid"}
                                        │
                                        ▼
                               Gateway injects X-Merchant-ID header
                               Result cached 5s (in-memory)
```

Public routes skip auth entirely: `/health`, `/api/v1/auth/*`, `/api/v1/public/*`, `/api/v1/webhooks/*`

---

## Quick Start

```bash
# Clone
git clone https://github.com/HeltonPojo/go-api-gateway
cd go-api-gateway

# Configure
cp .env.example .env
# Edit .env — set service URLs

# Run
go run ./cmd/gateway

# Or with Docker
make docker-build
make docker-run
```

---

## Configuration

All configuration via environment variables:

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | Port to listen on |
| `LOG_LEVEL` | `info` | Log level (`debug`, `info`) |
| `ENVIRONMENT` | `development` | Environment name |
| `CORS_ORIGINS` | `http://localhost:3000` | Comma-separated allowed origins |
| `RATE_LIMIT_RPS` | `100` | Max requests per second per merchant |
| `MERCHANT_SERVICE_URL` | — | Base URL of the auth/merchant service |
| `SUBSCRIPTION_SERVICE_URL` | — | Base URL of the subscription service |
| `BILLING_SERVICE_URL` | — | Base URL of the billing engine |
| `PAYMENT_SERVICE_URL` | — | Base URL of the payment service |
| `NOTIFICATION_SERVICE_URL` | — | Base URL of the notification service |

---

## Development

```bash
make test          # run all tests
make test-cover    # run tests with HTML coverage report
make lint          # run golangci-lint
make build         # compile to bin/gateway
```

---

## License

MIT
