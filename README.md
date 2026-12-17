# GoBench

**Local-first API performance tester built with Go and Next.js.**

![Status](https://img.shields.io/badge/status-local%20MVP%20%2B%20enhancements-green)
![Go](https://img.shields.io/badge/Go-net%2Fhttp-00ADD8?logo=go&logoColor=white)
![Next.js](https://img.shields.io/badge/Next.js-TypeScript-000000?logo=nextdotjs)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)
![CI](https://img.shields.io/badge/CI-GitHub%20Actions-green)
![License](https://img.shields.io/badge/license-MIT-blue)

GoBench answers a quick developer question: *what does this endpoint look like from my machine right now?* It sends bounded GET requests, streams live progress over Server-Sent Events, and reports client-side observed latency, throughput, success rate, errors, and status distribution. It runs locally without accounts, API keys, paid cloud services, or external telemetry.

Implemented: bounded worker-pool engine with global pacing and cancellation, GET-only REST + SSE API, shared CLI, one-page Next.js UI with Recharts and accessible tables, JSON/CSV export, local demo fixture, SSRF/target policy, optional `httptrace` network phase timings, baseline comparison with local SQLite history, loopback-only `pprof`, Prometheus/Grafana self-monitoring, OpenAPI 3.1 contract, CI, Docker Compose, and an optional **study-only** AWS Terraform scaffold + guarded cloud deploy runbook (nothing provisioned/applied by default).

![GoBench single-page UI after a real local run with network phases and baseline comparison](docs/screenshot.png)

## Scope (MVP)

- Single responsive page: endpoint URL, fixed `GET`, requests, concurrency, timeout, optional max requests/second, authorization checkbox.
- One active run at a time; live progress, cancel, partial/failed/canceled outcomes shown clearly.
- In-memory results with JSON and CSV export; no synthetic sample data.
- REST + SSE API and a CLI that share the same Go engine, validation, limits, and target policy.
- Local demo fixture server with controlled routes.
- Conservative safety limits: 1–1,000 requests, 1–20 workers, 1–15 s timeout, 1–50 global requests/s, 120 s global deadline, 1 MiB body cap.
- **Enhancement — HTTP tracing**: optional `net/http/httptrace` DNS, TCP connect, TLS handshake, and time-to-first-byte phases with null/sample handling.
- **Enhancement — baseline comparison**: local SQLite history (sanitized metadata only) and p95/throughput deltas for identical parameter sets, with environmental-variability caveats.
- **Enhancement — profiling/observability**: loopback-only `pprof` for GoBench itself, Prometheus `/metrics`, and an optional Compose `observability` profile with Prometheus + provisioned Grafana dashboard.
- **Enhancement — OpenAPI 3.1**: documented REST/SSE/comparison contract in `docs/openapi.yaml`.

Not implemented: POST/PUT/other methods, custom headers, authentication, distributed workers, real cloud provisioning/public hosting (only a guarded study-only Terraform scaffold exists), or an OpenTelemetry collector (considered; Prometheus/Grafana self-monitoring plus Go runtime metrics were chosen to keep the local dependency footprint small).

## Quick start (native)

Prerequisites: Go 1.24+, Node.js 24+, npm.

```bash
# from the repository root
cd web && npm ci && cd ..
make dev
```

Open <http://localhost:3000>. If port 3000 is busy use `make dev WEB_PORT=3001`. `make dev` builds/runs the fixture server (`127.0.0.1:8081`), the Go API (`127.0.0.1:8080`), and the Next.js UI (`localhost:3000`). It enables local development mode only for the exact demo fixture origins `http://localhost:8081` and `http://127.0.0.1:8081`.

Click **Use demo endpoint**, tick **I am authorized to test this endpoint**, and run a benchmark.

You can also run the three processes separately:

```bash
# terminal 1: controlled fixture server
go run ./cmd/gobench-fixture

# terminal 2: Go API (loopback only; local dev mode explicitly enabled for demo origins)
GOBENCH_ALLOW_LOCAL=true \
GOBENCH_LOCAL_ORIGINS=http://localhost:8081,http://127.0.0.1:8081 \
go run ./cmd/gobench-api

# terminal 3: Next.js UI
cd web
GOBENCH_API_URL=http://127.0.0.1:8080 \
GOBENCH_DEMO_URL=http://localhost:8081/demo/ok \
npm run dev
```

## CLI

The CLI invokes the engine directly (not the API) and uses the same validation and target policy.

```bash
# one-shot demo: starts the fixture briefly and runs a real benchmark
make demo

# run manually against the local fixture (local dev mode is explicit opt-in)
GOBENCH_ALLOW_LOCAL=true go run ./cmd/gobench \
  --url http://localhost:8081/demo/ok \
  --requests 100 --concurrency 10 --timeout 5s --max-rps 20 --authorized
```

`--allow-local` is equivalent to `GOBENCH_ALLOW_LOCAL=true`; `--local-origins` overrides `GOBENCH_LOCAL_ORIGINS`. Use `--format json` for the complete snapshot JSON.

Exit codes: `0` run completed (target HTTP/transport errors are measured outcomes, not engine failures), `1` engine failure, `2` invalid arguments/configuration, `130` canceled (Ctrl+C).

## Cloud deployment scaffold (study-only, nothing provisioned)

Like the DocuMind repo format, GoBench includes an optional guarded cloud scaffold:

- `infra/terraform/aws/` — AWS Terraform scaffold (VPC/NAT, ECR, ECS Fargate API, ALB, CloudWatch, security groups) with `GOBENCH_ALLOW_LOCAL=false`, exact `web_origin` allowlisting, and no secrets/databases provisioned. Study-only; **do not `terraform apply`** without explicit approval, cost review, and the public-hosting controls listed in the runbook.
- `docs/runbooks/cloud-deploy.md` — guarded runbook covering AWS plan/image push, Vercel frontend preview guardrails, ephemeral SQLite history note, and teardown.
- CI validates `terraform fmt` + `init -backend=false` + `validate` without cloud credentials; no deploy/apply automation exists.

GoBench is local-first and not an anonymous public load-testing service; public hosting requires separate design review (authentication, ownership verification, quotas, abuse prevention, egress controls, TLS) per [docs/security.md](docs/security.md).

## Docker Compose

Prerequisites: Docker Engine or a compatible local runtime (Docker Desktop licensing depends on your use).

```bash
make up      # docker compose up --build
make down    # docker compose down --remove-orphans
```

- UI: <http://localhost:3000> (published as `127.0.0.1:3000:3000`)
- API: <http://127.0.0.1:8080> (published loopback only)
- Demo fixture: internal service `demo:8081` (published only inside the Compose network)

Compose sets `GOBENCH_DEMO_URL=http://demo:8081/demo/ok` for the UI and enables local development mode only for `http://localhost:8081`, `http://127.0.0.1:8081`, and `http://demo:8081`. The web container reaches the API at `http://api:8080` via its runtime Node proxy route; no rebuild is needed to change `GOBENCH_API_URL`. Both images use multi-stage builds, non-root runtime users, and health checks.

## Architecture

```mermaid
flowchart LR
  UI[Next.js single page] -->|REST / SSE via same-origin proxy| API[Go HTTP API]
  CLI[Go CLI] --> ENGINE
  API --> ENGINE[Benchmark engine]
  ENGINE --> POOL[Bounded worker pool]
  POOL -->|Authorized HTTP requests| TARGET[Test endpoint]
  POOL --> AGG[Metrics aggregator]
  AGG --> ENGINE
  ENGINE --> API
```

- **Backend**: Go standard library (`net/http`, `encoding/json`, `context`, `sync`, `time`, `log/slog`), REST + SSE, strict JSON, bounded run manager (1 active, 10-result/30-minute cache).
- **Engine**: unbuffered jobs channel, fixed workers, one aggregator goroutine, shared global start pacer, per-run `http.Client`/`Transport` with keep-alive and timeouts.
- **Web**: Next.js App Router, React 19, TypeScript strict, Tailwind CSS v4, shadcn/ui-style components, Lucide icons, Recharts.
- **Proxy**: `web/app/api/[...path]/route.ts` streams upstream responses without buffering (tested by Playwright SSE runs).
- **History/comparison**: pure-Go SQLite (`modernc.org/sqlite`) stores the latest 100 sanitized terminal snapshots (`GOBENCH_DB_PATH`, default `gobench-history.db`, gitignored); baseline compare requires identical method, sanitized target URL, and request parameters.
- **Self-monitoring**: optional Prometheus `/metrics` with bounded labels (no run IDs/target URLs), Go runtime/process collectors, and loopback-only `pprof` for GoBench itself.

API endpoints:

| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | Local liveness |
| POST | `/api/v1/runs` | Validate/start run → `202` + run ID; `409` if active |
| GET | `/api/v1/runs/{id}` | Latest snapshot or final result |
| GET | `/api/v1/runs/{id}/events` | SSE `progress` then terminal `completed`/`canceled`/`failed` |
| POST | `/api/v1/runs/{id}/cancel` | Idempotent cancellation |
| GET | `/api/v1/history?limit=20` | Recent sanitized terminal runs from local SQLite history |
| GET | `/api/v1/runs/{id}/compare?baseline={id}` | p95/throughput baseline comparison for identical parameters |
| GET | `/metrics` | Prometheus self-monitoring when `GOBENCH_METRICS_ENABLED=true` |

SSE semantics, schemas, and comparison fields are documented in [docs/openapi.yaml](docs/openapi.yaml) (validated with Redocly CLI).

Example request:

```json
{
  "url": "http://localhost:8081/demo/ok",
  "method": "GET",
  "requests": 100,
  "concurrency": 10,
  "timeoutMs": 5000,
  "maxRps": 20,
  "authorized": true
}
```

See [docs/architecture.md](docs/architecture.md), [docs/metrics.md](docs/metrics.md), [docs/security.md](docs/security.md), and [docs/openapi.yaml](docs/openapi.yaml).

## Metrics definitions (summary)

- **Counters** obey: `requested = started + unstarted`, `started = finished + canceled`, `finished = success + httpErrors + transportErrors + truncated`.
- **Latency** in ms uses nearest-rank percentiles (`ceil(p*n)-1`) over completed bounded responses, including non-2xx. Transport failures, timeouts, and canceled attempts are excluded; timeouts are counted separately and excluding them can bias latency downward. Empty samples return `null`, never zero.
- **Truncation**: bodies over 1 MiB are capped and counted separately; `latencyMs` includes all response samples, while `fullBodyLatencyMs` and `truncatedLatencyMs` distinguish full vs truncated bodies.
- **Throughput** = finished attempts / measured wall seconds (includes terminal failures; excludes canceled/unstarted). Success rate = success / finished × 100 (`null` when finished is 0). Exact denominator and duration are shown.
- **Per-second buckets** group finished attempts by completion second; histogram uses fixed ms upper bounds plus overflow.
- **Network phases (`trace`)** aggregate optional `httptrace` DNS, TCP connect, TLS handshake, and time-to-first-byte timings with their own sample counts; reused connections skip DNS/connect/TLS (null stats, not zero), and multiple callbacks are handled safely (earliest start, successful done).
- **Baseline comparison** reports baseline/current and percentage change for p95 and finished req/s; delta is null when the baseline is missing or zero; incompatible parameters are reported explicitly and comparison is descriptive only.
- GoBench reports observed client-side performance from this machine. Configured concurrency is not simultaneous users, and req/s is not server capacity.

## Security and responsible use

- Local-first: native API defaults to `127.0.0.1:8080`; Compose publishes only loopback ports. Do not expose the engine to the internet.
- API enforces `Host` allowlist, exact `Origin` allowlist (no permissive CORS), JSON content type for state changes, 8 KiB request bodies, strict JSON decoding, and typed validation errors.
- Target policy accepts only valid `http`/`https` URLs (no userinfo/fragments), denies private/loopback/link-local/multicast/unspecified/reserved/metadata ranges by default (including IPv4-mapped IPv6), resolves all A/AAAA answers and fails closed if any is disallowed, validates again at dial time, dials the vetted IP directly (no second DNS lookup), preserves TLS verification, disables environment proxies, and does not follow redirects.
- Local development mode (`GOBENCH_ALLOW_LOCAL=true` + exact `GOBENCH_LOCAL_ORIGINS`) permits loopback/private only for configured fixture origins; metadata/link-local stay denied. Never configure arbitrary internal ranges.
- No credentials, cookies, custom auth headers, response body storage, or external analytics. Target URLs/query strings are not logged by the API. The authorization checkbox/flag is an attestation, not proof of ownership: only test endpoints you own or are explicitly authorized to test. Even GET can have side effects; use a test environment.
- Public hosting requires separate design review and is out of scope.

Optional history/observability controls:

- `GOBENCH_DB_PATH` — local SQLite history path (default `gobench-history.db`; Compose uses `/data/gobench-history.db` in a named volume). Stored metadata strips URL query strings/fragments/userinfo and never includes headers or response bodies.
- `GOBENCH_METRICS_ENABLED=true` — expose `/metrics` on the API (default false natively; enabled in Compose). Labels stay bounded (no run IDs or target URLs).
- `GOBENCH_PPROF_ADDR=127.0.0.1:6060` — optional pprof server for GoBench itself; non-loopback/wildcard addresses are refused.
- Compose `observability` profile: `docker compose --profile observability up --build` starts Prometheus (`127.0.0.1:9090`) and Grafana (`127.0.0.1:3001`, user `admin`, password `${GRAFANA_ADMIN_PASSWORD:-gobench-local}`) with the GoBench dashboard provisioned. Example profile commands:

```bash
# GoBench self-profile (never the remote target)
GOBENCH_PPROF_ADDR=127.0.0.1:6060 make dev
go tool pprof 'http://127.0.0.1:6060/debug/pprof/profile?seconds=10'

# Native Prometheus metrics
GOBENCH_METRICS_ENABLED=true make dev
curl -s http://127.0.0.1:8080/metrics | head
```

Full details: [docs/security.md](docs/security.md).

## Make targets

| Target | What it does |
|---|---|
| `make dev` | Builds Go binaries if needed, runs fixture + API + Next.js dev UI |
| `make demo` | Runs a real local CLI benchmark (100 requests, concurrency 10, max 20 rps) against the fixture |
| `make test` | `go test -race -cover ./cmd/... ./internal/...` + Vitest unit/component tests |
| `make lint` | `gofmt` check, `go vet`, optional local `golangci-lint`, ESLint, TypeScript |
| `make build` | Builds Go binaries into `bin/` and the Next.js production bundle |
| `make bench` | `go test -bench=. -benchmem ./cmd/... ./internal/...` |
| `make e2e` | Playwright Chromium E2E (starts fixture, API, and Next.js dev server) |
| `make up` / `make down` | Docker Compose start/stop |

## Verification (actual local runs)

Environment: macOS (arm64, Apple M4 Pro), Go 1.24.6, Node.js 24.22.2, npm 11.19.1.

Commands run and results observed:

- `go vet ./cmd/... ./internal/...` — passed.
- `go test -race -cover ./cmd/... ./internal/...` — passed:
  - `internal/api`: 81.3% statements
  - `internal/benchmark`: 88.5% statements
  - `internal/history`: 71.1% statements
  - `internal/target`: 70.2% statements
- `npm test` (Vitest) — 3 test files, 29 tests passed.
- `npm run lint` — passed (ESLint).
- `npm run typecheck` — passed (`next typegen && tsc --noEmit`).
- `npm run build` — passed (Next.js 16.5.2 production build).
- `npx playwright test` / `make e2e` — 3 Chromium tests passed, including the expanded real benchmark run that runs again, compares against the first run through SQLite history, and exports JSON/CSV, plus cancellation and keyboard navigation.
- `go test -bench=. -benchmem ./cmd/... ./internal/...` — measured:
  - `BenchmarkAggregatorAdd-14`: ~42.06 ns/op, 104 B/op, 1 alloc/op
  - `BenchmarkPacerWait-14`: ~1000 ns/op, 64 B/op, 0 allocs/op
- `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./cmd/... ./internal/...` — 0 called vulnerabilities. Known module-only exception: `GO-2026-5024` in `golang.org/x/sys@v0.36.0` (Windows `NewNTUnicodeString` overflow) is in the module graph but not called by GoBench; fixed in `x/sys@v0.44.0`, which requires Go 1.25, so the Go 1.24 baseline keeps `v0.36.0` pending a toolchain bump.
- `npx @redocly/cli@latest lint docs/openapi.yaml` — valid OpenAPI 3.1 (0 errors; 2 minor warnings).
- Terraform 1.17.3 (temporary local binary) — `terraform fmt -check -recursive`, `terraform init -backend=false`, `terraform validate` — valid AWS scaffold; nothing was planned/applied and no cloud account was touched.
- `make demo` (real local fixture, 100 requests, concurrency 10, maxRps 20): completed 100/100 success, 20.20 req/s, measured 4.951 s, mean 0.31 ms, p50 0.24 ms, p95 0.48 ms, p99 1.56 ms, max 4.28 ms.

Not verified locally:

- `golangci-lint` was not installed on the local machine; `make lint` skips it locally with a notice. CI installs and runs pinned `golangci-lint v2.16.0` against `./cmd/... ./internal/...`.
- Docker image builds / Compose startup (including the `observability` profile) were not run locally because the local Docker daemon did not respond during verification. `compose.yaml` was authored with multi-stage non-root images, health checks, a persistent history volume, and pinned Prometheus `v3.17.0` / Grafana `13.3` images; CI runs `docker compose config --quiet`, `docker build -f Dockerfile.api .`, and `docker build -f web/Dockerfile web`.

No performance or test numbers above are fabricated or extrapolated; they come from the recorded local runs.

## Sequential vs concurrent on the local fixture

Controlled fixture: `GET http://127.0.0.1:8081/demo/slow?ms=50` (sleeps 50 ms, then 200). Configuration: 20 requests, `maxRps=50`, timeout 5 s, same machine (Apple M4 Pro, loopback). Results from two CLI runs:

| Concurrency | Outcome | Elapsed | Finished req/s | Mean latency | p50 | p95 | p99 |
|---:|---|---:|---:|---:|---:|---:|---:|
| 1 | 20/20 success | 1029 ms | 19.42 | 51.45 ms | 51.37 ms | 52.26 ms | 53.91 ms |
| 5 | 20/20 success | 432 ms | 46.25 | 51.44 ms | 51.36 ms | 52.06 ms | 52.56 ms |

Observation: with the same 50 ms fixture delay and 50 rps global cap, concurrency 5 overlaps waits and raises observed throughput from ~19.4 to ~46.3 req/s while per-request latency stays near ~51 ms. This is a loopback client-side observation on a controlled fixture, not a claim of server capacity or production scale.

## Architecture decisions

1. **Bounded worker pool + channels** instead of goroutine-per-request: fixed worker count, unbuffered jobs, global pacer, and a single aggregator owner make limits, cancellation, and counter invariants deterministic and race-testable.
2. **SSE instead of WebSockets**: progress is one-way, works through a plain HTTP proxy stream, reconnects automatically, and pairs with `GET /api/v1/runs/{id}` for recovery without adding another protocol.
3. **In-memory cache by default; SQLite only as an enhancement**: the MVP keeps results ephemeral; the baseline-comparison enhancement adds a small pure-Go SQLite store for sanitized terminal snapshots, with a 100-run cap and no headers/bodies/query strings, instead of introducing a server or ORM.

## Project layout

```text
cmd/gobench-api          REST + SSE server
cmd/gobench              CLI
cmd/gobench-fixture      demo HTTP fixture
internal/benchmark       validation, engine, pacer, metrics, types
internal/api             server, handlers, SSE, run manager
internal/target          URL/SSRF policy, transport
internal/fixtures        fixture routes
web/                     Next.js single page + proxy route + tests
docs/                    architecture, metrics, security, screenshot
Dockerfile.api           Go multi-stage image (API + fixture + CLI)
web/Dockerfile           Next.js standalone multi-stage image
compose.yaml             local loopback-published stack (+ observability profile)
observability/           Prometheus config, Grafana provisioning + dashboard
infra/terraform/aws/     Optional study-only AWS scaffold (ECS/ECR/ALB/VPC)
docs/runbooks/           Guarded cloud deploy runbook (study-only)
docs/openapi.yaml        OpenAPI 3.1 REST/SSE/comparison contract
.github/workflows/ci.yml backend, frontend, E2E, Docker verification
```

## Known limitations and optional work

- GET only, one active run, in-memory run cache (10 results / 30 minutes) plus optional local SQLite history (latest 100 sanitized runs), no auth or custom headers.
- OpenTelemetry export was considered but not implemented (no local collector dependency added); Prometheus/Grafana self-monitoring and Go runtime/pprof metrics cover the local observability goal.
- TypeScript client generation from OpenAPI was optional and not added; the typed client surface lives in `web/lib/types.ts` and was written against the same contract.
- Docker builds were not executed locally in this environment; see Verification above. Terraform scaffold was validated locally (no plan/apply); no cloud resources were provisioned or deployed.

Licensed under the [MIT License](LICENSE).
