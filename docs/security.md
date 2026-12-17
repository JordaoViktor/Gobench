# Security and responsible use

GoBench sends real network requests. It is **local-first and not an anonymous
public load-testing service**.

## Local-only defaults

- Native API listener defaults to `127.0.0.1:8080`.
- Native UI listener defaults to `localhost:3000`.
- Compose publishes only `127.0.0.1:8080` and `127.0.0.1:3000`; services bind
  inside their containers.
- Never expose the API or engine directly to the internet.

## API request policy

- `Host` header must match `GOBENCH_ALLOWED_HOSTS` (default: localhost/loopback
  names) to prevent DNS rebinding.
- Any `Origin` header must exactly match `GOBENCH_ALLOWED_ORIGINS` (default local
  UI/API origins). No permissive CORS headers are returned.
- State-changing `POST` endpoints require `Content-Type: application/json`.
- JSON bodies are limited to 8 KiB, decoded strictly (`DisallowUnknownFields` and
  single JSON value), with typed field validation errors.
- `POST /api/v1/runs` accepts one active run (409 otherwise); terminal runs are
  capped at 10 entries / 30 minutes.
- Run IDs are 128-bit cryptographically random hex strings.
- Optional local history stores only sanitized terminal metadata in SQLite
  (`GOBENCH_DB_PATH`): target URL query strings/fragments/userinfo are stripped,
  and response bodies/headers/credentials are never stored. History retains the
  latest 100 runs. File permissions follow the local user environment; keep the
  database local.
- Optional `/metrics` (disabled by default natively, enabled in Compose) exposes
  bounded counters/histograms and Go runtime/process metrics. Labels never
  include run IDs or target URLs. Prometheus/Grafana are loopback-published in
  the `observability` Compose profile; set a local Grafana password via
  `GRAFANA_ADMIN_PASSWORD`.
- Optional pprof (`GOBENCH_PPROF_ADDR`) is refused unless the listen address is
  loopback (`127.0.0.1`, `::1`, or `localhost`). It profiles GoBench itself, not
  the remote target; leave it disabled unless needed.

## Target URL and SSRF policy

- Only `http`/`https` URLs; no userinfo, fragments, opaque URLs, exotic schemes,
  or arbitrary headers.
- URLs are not logged with paths or query strings; the API logs only run IDs and
  counters. CLI JSON/text output prints the URL the user supplied, so avoid
  putting secrets in query strings.
- The default policy denies private, loopback, link-local, multicast, unspecified,
  reserved, documentation, CGNAT, IPv4-mapped private, NAT64/6to4/Teredo, and
  metadata addresses (`169.254.169.254` is covered by link-local denial).
- All A and AAAA answers are resolved and checked; if **any** answer is
  disallowed, the connection fails closed.
- Validation happens at dial time in a custom `DialContext`; GoBench connects
  directly to the vetted IP with no second uncontrolled DNS lookup.
- The original hostname is preserved for TLS SNI/certificate verification. TLS
  verification is not disabled.
- Environment proxies are disabled; redirects are not followed (3xx responses are
  reported as HTTP errors, not followed).
- Honoring the policy in both API and CLI is implemented in the engine/target
  package; the CLI uses the same validation and limits.

### Local development mode (explicit opt-in)

- `GOBENCH_ALLOW_LOCAL=true` enables local mode; otherwise it is off.
- `GOBENCH_LOCAL_ORIGINS` must list exact origins (`scheme://host[:port]`). When
  enabled without explicit origins, only the native demo origins
  `http://localhost:8081` and `http://127.0.0.1:8081` are allowed.
- Local mode permits loopback/private addresses only for those exact configured
  origins (e.g., the demo fixture in native or Compose networking). It never
  enables blanket private ranges, and link-local/metadata/multicast remain
  denied.
- Compose sets local mode only for the demo fixture origin set and documents it
  in the README.

## Scope limitations

- No credentials, cookies, custom authorization headers, raw response storage,
  or external telemetry in the MVP.
- The authorization checkbox/CLI flag is a user attestation, not proof of
  ownership. Only test endpoints you own or have explicit permission to test.
- GET requests may still have side effects; use a test environment.
- Public hosting requires separate design review, ownership verification,
  authentication, quotas, abuse prevention, and egress controls; it is out of
  scope for this local MVP.
