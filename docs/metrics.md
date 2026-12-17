# Metrics contract

All durations are reported in milliseconds as numeric JSON values. Elapsed run
time uses actual wall time. Missing metrics are `null`, never fabricated zeros.

## Counter invariants

`Snapshot.progress` (and `Summary.counts`) contains:

- `requested` — configured request count.
- `started` — attempts that began an HTTP request.
- `finished` — attempts that reached a terminal outcome.
- `canceled` — started attempts interrupted by run cancellation.
- `unstarted` — `requested - started` (queued or never started).
- `success` — HTTP 2xx response whose bounded body read completed without hitting
  the 1 MiB cap.
- `httpErrors` — non-2xx HTTP response whose body was read within the cap.
- `transportErrors` — DNS/connect/TLS/read/timeout/cancellation-unrelated
  transport failures. `errors.timeouts` is a subset/category of transport errors.
- `truncated` — any completed HTTP response whose body exceeded 1 MiB.

Invariants at terminal state:

- `requested = started + unstarted`
- `started = finished + canceled`
- `finished = success + httpErrors + transportErrors + truncated`

During a run, `unstarted` includes requests not yet started. Canceled in-flight
attempts are not counted as finished. HTTP error status and transport failure are
distinct concepts.

## Latency

- Percentiles use **nearest-rank** on sorted durations: index `ceil(p*n)-1`.
- Latency samples are completed bounded HTTP responses (including non-2xx).
- Transport failures, read errors, per-request timeouts, and canceled attempts
  are excluded and reported separately. Excluding timeouts can bias latency
  downward.
- `latencyMs` includes all response samples (full-body and truncated).
- `fullBodyLatencyMs` covers non-truncated responses.
- `truncatedLatencyMs` covers responses whose body hit the 1 MiB cap; truncated
  samples are disclosed and reported separately from full-body latency.
- With zero eligible samples, all percentile/min/max/mean values are `null` and
  `samples` is `0`.
- `p99` is unstable in small samples (e.g., 10 requests); interpret with the
  reported sample count.

## Throughput and success rate

- Throughput = `finished / measured wall seconds`, including terminal failures
  and truncated responses, excluding canceled/unstarted attempts.
- `successPerSecond = success / measured wall seconds` (informational).
- Success rate = `success / finished × 100`. With `finished = 0`, it is `null`.
- The exact denominator (`throughput.finished`) and `measuredSeconds` are
  reported alongside rates.

## Network phase timings (`trace`)

Optional `net/http/httptrace` phases are aggregated separately as nearest-rank
latency statistics:

- `trace.dns` — DNS resolution duration (start to done).
- `trace.connect` — TCP connect duration.
- `trace.tls` — TLS handshake duration (plain HTTP has no TLS phase).
- `trace.ttfb` — time from request start to the first response byte.

Each phase has its own `samples` count and `minMs`/`p50Ms`/`p95Ms`/etc. Reused
keep-alive connections do not repeat DNS/connect/TLS, so those phases may have
fewer samples than `requests`; missing phases have `samples: 0` and null stats.
Multiple httptrace callbacks (for example parallel connect attempts) are guarded
and reduced to the earliest start and successful done. These timings profile
observed client-side connection phases, not server internals.

## Baseline comparison

`GET /api/v1/runs/{id}/compare?baseline={baselineId}` compares p95 latency and
finished throughput with a previous run. Runs are compatible only when method,
sanitized target URL (scheme/host/path), requests, concurrency, timeout, and max
RPS are identical. `deltaPercent = (current - baseline) / baseline * 100`; it is
`null` when the baseline value is missing or zero. Partial (canceled/failed)
runs produce warnings. Comparison is descriptive only: environment, client,
network, rate limits, and target state vary between runs.

## Per-second buckets and histogram

- Per-second buckets group finished attempts by completion time offset from run
  start, with counts for success, HTTP errors, transport errors, and truncated.
- The histogram uses fixed upper bounds in milliseconds:
  `1, 2, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000`, plus an overflow
  bucket (`upperBoundMs: null`, labelled `> 10 s`).
- Histogram samples are all completed response samples (full-body + truncated).

## Interpretation

- GoBench measures observed client-side performance from the machine running it,
  not the target server's absolute capacity.
- Configured concurrency is a worker count, **not** a count of simultaneous users.
- Observed requests/second is influenced by the client, network, global rate cap,
  timeouts, and the target; it is not server capacity.
- HTTP non-2xx responses and transport failures are measured outcomes; a run can
  finish as `completed` while reporting target errors.
- `canceled` and `failed` runs report partial counts/results; no missing attempts
  are invented.
