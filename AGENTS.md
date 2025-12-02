# shorter-url Codex Agent Brief

## Objective
- Build and maintain an in-memory URL shortener with full API, docs, tests, containerization, and benchmarking tooling.

## Stack & Constraints
- Language: Go 1.22 with Gin.
- Storage: in-memory map guarded by `sync.RWMutex`; optional JSON snapshot only.
- Logging: structured JSON; redact sensitive data.
- Auth: Bearer `API_KEY` for write endpoints; reads are public.
- Rate limiting: 60 requests/minute/IP (implemented in-process).

## Project Structure
- `cmd/server` entrypoint, `internal/` packages (config, core, http, store, rate, log), `docs/`, `tests/`, `k6/`, `scripts/`, Docker assets, CI workflows.

## Key Tasks
- Implement POST `/api/shorten`, GET `/:code`, GET `/api/stats/:code`, DELETE `/api/:code`, GET `/healthz`.
- Enforce validation (URL scheme, alias rules, TTL), expiry, hit tracking, auth, rate limiting, and consistent error schema.
- Deliver documentation (README, OpenAPI), test suites (unit ≥80% coverage, e2e), Docker setup, CI pipeline, k6 benchmarks, summarize-bench script.

## Quality Gates
- `golangci-lint run` clean.
- `go test ./... -coverprofile=coverage.out` ≥80% coverage.
- `docker-compose up -d` exposes service on :8080 and `/healthz` returns `{ "ok": true }`.
- Redirect latency <20ms locally; only in-memory store (no DB/Redis); JSON error envelope enforced.

## Run Commands
- `go mod tidy`
- `go test ./... -cover`
- `golangci-lint run`
- `docker build -t shorter-url .`
- `docker-compose up -d`
- `k6 run k6/redirect-smoke.js`
- `k6 run k6/redirect-load.js`
- `go run scripts/summarize-bench.go ./k6/results.json`
