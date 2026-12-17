# Architecture

GoBench is a modular monolith made of two local processes:

- `cmd/gobench-api` — Go HTTP API (REST + Server-Sent Events) and run manager.
- `web` — Next.js single-page UI that proxies API requests server-side.
- `cmd/gobench` — Go CLI that invokes the benchmark engine directly (not the API).
- `internal/fixtures` — controlled local demo HTTP server.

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

## Request path

1. The UI posts JSON to `/api/v1/runs`, which Next.js forwards to the Go API with
   the original `Origin` header.
2. `internal/benchmark.Config.Validate` checks limits and URL syntax. The target
   `Policy` validates the URL and the per-run transport validates resolved IPs at
   dial time.
3. The API `Manager` enforces one active run, creates a 128-bit crypto-random run
   ID, starts the engine in a goroutine with an explicit cancel context, and
   returns `202 Accepted`.
4. The engine uses one producer into an unbuffered `jobs` channel, `N` bounded
   workers, a shared global pacer, and one results channel owned by a single
   aggregator goroutine. Progress is coalesced to four updates per second.
5. The UI connects to `/api/v1/runs/{id}/events` (SSE). Each change notifies
   subscribers without blocking workers: subscribers wait on a broadcast channel
   that is swapped under a mutex, while slow SSE writes are bounded by write
   deadlines and heartbeats. Terminal events are `completed`, `canceled`, or
   `failed`.
6. Cancellation is explicit through `POST /api/v1/runs/{id}/cancel`. A browser
   disconnect does not leave an unbounded run; the run finishes or is canceled by
   the user/API.

## Engine details

- **Concurrency**: `concurrency` workers (1–20, never more than `requests`).
- **Global pacing**: every worker calls the same pacer immediately before starting
  a request; `maxRps` (1–50, default 20) caps global request starts, not per
  worker.
- **No retries, no unbounded queues**: `jobs` is unbuffered; the number of worker
  goroutines is fixed.
- **HTTP client**: one shared `http.Client`/`http.Transport` per run with
  keep-alive, connection limits matching concurrency, dial/TLS/header timeouts,
  `DisableCompression`, redirects disabled (`http.ErrUseLastResponse`), and
  `CloseIdleConnections` on completion.
- **Target policy**: default denies private, loopback, link-local, multicast,
  unspecified, reserved, documentation, CGNAT, IPv4-mapped private, and metadata
  addresses. Every A/AAAA answer is resolved and validated at dial time; any
  disallowed answer fails closed. The transport dials the vetted IP directly and
  preserves the original hostname for TLS SNI/verification.
- **Local development mode**: explicit opt-in (`GOBENCH_ALLOW_LOCAL=true` plus
  exact `GOBENCH_LOCAL_ORIGINS`). It permits loopback/private addresses only for
  those exact origins; link-local/metadata and multicast remain denied.
- **Body handling**: response bodies are discarded through an `io.LimitReader`
  capped at 1 MiB + 1 byte to detect truncation. Bodies are always closed. No
  body content is stored or logged.
- **Timing**: each request uses monotonic time from immediately before
  `client.Do` until bounded body consumption/close. The run uses actual wall time.
- **Cancellation**: global deadline is 120 s; configurations whose minimum paced
  duration + timeout exceeds it are rejected up front. Per-request timeout is
  1–15 s (default 5 s).
- **Tracing**: each attempt attaches a `net/http/httptrace.ClientTrace` and the
  target policy emits DNS hooks around its custom validated resolver, exposing
  optional DNS/TCP/TLS/time-to-first-byte phases. Missing phases stay null.
- **History and comparison (enhancement)**: optional local SQLite history
  (`GOBENCH_DB_PATH`, default `gobench-history.db`, pure-Go
  `modernc.org/sqlite`) stores terminal snapshots after stripping URL query
  strings/fragments. It retains the latest 100 runs. `GET /api/v1/history` lists
  them and `GET /api/v1/runs/{id}/compare?baseline={id}` reports p95 and
  throughput deltas for identical parameters. History can be disabled if the
  database cannot be opened; in-memory behavior continues.
- **Self-monitoring (enhancement)**: when `GOBENCH_METRICS_ENABLED=true`, the API
  exposes `/metrics` in Prometheus exposition format with Go runtime/process
  collectors and bounded GoBench counters/histograms (no run IDs or target URLs
  as labels). When `GOBENCH_PPROF_ADDR` is set (loopback only), a separate local
  pprof server profiles GoBench itself, never the remote target.
- **OpenAPI (enhancement)**: `docs/openapi.yaml` documents REST endpoints, SSE
  semantics, comparison/history, and schemas (OpenAPI 3.1).

## Run storage

Runs are kept in memory only:

- one active run at a time (`409 Conflict` for simultaneous starts);
- bounded in-memory cache of 10 terminal runs with a 30-minute TTL;
- optional local SQLite history of the latest 100 terminal runs for baseline
  comparison (sanitized metadata only); no Redis or external infrastructure.

## API proxy

`web/app/api/[...path]/route.ts` is a Node runtime route handler that proxies
`/api/*` to `GOBENCH_API_URL` (default `http://127.0.0.1:8080`) at request time.
It forwards method, JSON body, `Content-Type`, `Accept`, and `Origin`, and passes
the upstream response stream directly back with `X-Accel-Buffering: no`. This
keeps SSE unbuffered and lets Compose point the web container at `http://api:8080`
without rebuilding the frontend.

## Directory map

```text
cmd/gobench-api         REST + SSE API server
cmd/gobench             CLI sharing the same engine
cmd/gobench-fixture     local demo fixture server
internal/benchmark      config validation, runner, worker/pacer, metrics, types
internal/api            server, handlers, SSE, run manager
internal/target         URL/SSRF policy and per-run HTTP transport
internal/fixtures       controlled demo routes
web/                    Next.js App Router single page
docs/                   architecture, metrics, security
```

## Architecture decisions

1. **Bounded worker pool + channels instead of goroutine-per-request.**
   Fixed worker count, unbuffered jobs, and a single aggregator goroutine make
   concurrency limits, pacing, cancellation, and counter invariants easy to
   reason about and race-test. It matches the conservative local scale (≤1000
   requests, ≤20 workers).
2. **SSE instead of WebSockets.** Progress is server-to-client only. SSE works
   through a plain HTTP proxy stream (and the Next route handler), reconnects
   automatically, and reconnecting clients can recover the latest state from
   `GET /api/v1/runs/{id}` without a second protocol.
3. **In-memory cache by default; SQLite only as optional enhancement.** The MVP
   holds runs in memory. The later baseline-comparison enhancement adds a small
   pure-Go SQLite store for sanitized terminal snapshots so comparisons survive
   restarts without introducing a server or ORM. Exports (JSON/CSV) remain
   synchronous and local.
