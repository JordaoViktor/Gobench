package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"gobench/internal/benchmark"
	"gobench/internal/history"
	"gobench/internal/target"
)

type localResolver struct{ ip netip.Addr }

func (r localResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{r.ip}, nil
}

type testEnv struct {
	fixture *httptest.Server
	api     *httptest.Server
	manager *Manager
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	body := make([]byte, 2<<20)
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		case "/error":
			w.WriteHeader(http.StatusInternalServerError)
		case "/slow":
			ms := 1500
			if raw := r.URL.Query().Get("ms"); raw != "" {
				if d, err := time.ParseDuration(raw + "ms"); err == nil {
					ms = int(d / time.Millisecond)
				}
			}
			timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
			defer timer.Stop()
			select {
			case <-r.Context().Done():
				return
			case <-timer.C:
				w.WriteHeader(http.StatusOK)
			}
		case "/large":
			_, _ = w.Write(body)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(fixture.Close)

	policy, err := target.NewPolicy(true, []string{fixture.URL})
	if err != nil {
		t.Fatal(err)
	}
	policy.WithResolver(localResolver{ip: netip.MustParseAddr("127.0.0.1")})
	store, err := history.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	metrics := NewMetrics()
	manager := NewManager(policy).
		WithHistory(store).
		WithObserver(metrics).
		WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv, err := NewServer(Config{
		Manager:        manager,
		AllowedOrigins: []string{"http://localhost:3000"},
		AllowedHosts:   []string{"127.0.0.1", "localhost"},
		Metrics:        metrics,
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	apiSrv := httptest.NewServer(srv)
	t.Cleanup(apiSrv.Close)
	return &testEnv{fixture: fixture, api: apiSrv, manager: manager}
}

func (e *testEnv) runConfig(path string) benchmark.Config {
	cfg := benchmark.DefaultConfig()
	cfg.URL = e.fixture.URL + path
	cfg.Requests = 10
	cfg.Concurrency = 3
	cfg.TimeoutMs = 2000
	cfg.MaxRPS = 50
	cfg.Authorized = true
	return cfg
}

func (e *testEnv) postRun(t *testing.T, cfg benchmark.Config) *http.Response {
	t.Helper()
	body, _ := json.Marshal(cfg)
	req, err := http.NewRequest(http.MethodPost, e.api.URL+"/api/v1/runs", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func decodeSnapshot(t *testing.T, r io.Reader) benchmark.Snapshot {
	t.Helper()
	var snap benchmark.Snapshot
	if err := json.NewDecoder(r).Decode(&snap); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	return snap
}

func (e *testEnv) waitTerminal(t *testing.T, id string, timeout time.Duration) benchmark.Snapshot {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		resp, err := http.Get(e.api.URL + "/api/v1/runs/" + id)
		if err != nil {
			t.Fatal(err)
		}
		snap := decodeSnapshot(t, resp.Body)
		_ = resp.Body.Close()
		if snap.Status != benchmark.StatusRunning {
			return snap
		}
		if time.Now().After(deadline) {
			t.Fatalf("run %s did not finish in %v", id, timeout)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestHealthz(t *testing.T) {
	env := newTestEnv(t)
	resp, err := http.Get(env.api.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("unexpected body: %+v", body)
	}
}

func TestStrictJSONAndContentType(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/ok")
	body, _ := json.Marshal(cfg)

	// Unknown field is rejected.
	unknown := bytes.Replace(body, []byte(`"method":"GET"`), []byte(`"method":"GET","bogus":1`), 1)
	resp, err := http.Post(env.api.URL+"/api/v1/runs", "application/json", bytes.NewReader(unknown))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want 400", resp.StatusCode)
	}

	// Trailing JSON value is rejected.
	trailing := append(append([]byte{}, body...), []byte(`{"extra":true}`)...)
	resp, err = http.Post(env.api.URL+"/api/v1/runs", "application/json", bytes.NewReader(trailing))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("trailing JSON status = %d, want 400", resp.StatusCode)
	}

	// Wrong content type.
	resp, err = http.Post(env.api.URL+"/api/v1/runs", "text/plain", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("content type status = %d, want 415", resp.StatusCode)
	}

	// Oversized body.
	big := bytes.Repeat([]byte("a"), maxRequestBodyBytes+10)
	resp, err = http.Post(env.api.URL+"/api/v1/runs", "application/json", bytes.NewReader(big))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413", resp.StatusCode)
	}
}

func TestValidationErrorsAreTyped(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/ok")
	cfg.Requests = 0
	cfg.Authorized = false
	resp := env.postRun(t, cfg)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	var payload struct {
		Error struct {
			Code   string `json:"code"`
			Fields []struct {
				Field   string `json:"field"`
				Message string `json:"message"`
			} `json:"fields"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Error.Code != "invalid_request" {
		t.Fatalf("code = %q", payload.Error.Code)
	}
	if len(payload.Error.Fields) < 2 {
		t.Fatalf("expected multiple field errors, got %+v", payload.Error.Fields)
	}
}

func TestHostAndOriginPolicy(t *testing.T) {
	env := newTestEnv(t)
	// Bad Host header.
	req, _ := http.NewRequest(http.MethodGet, env.api.URL+"/healthz", nil)
	req.Host = "evil.example"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad host status = %d, want 403", resp.StatusCode)
	}

	// Bad Origin header.
	req, _ = http.NewRequest(http.MethodGet, env.api.URL+"/healthz", nil)
	req.Header.Set("Origin", "http://evil.example")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad origin status = %d, want 403", resp.StatusCode)
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("API must not return permissive CORS headers")
	}

	// Allowed Origin works.
	req, _ = http.NewRequest(http.MethodGet, env.api.URL+"/healthz", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed origin status = %d, want 200", resp.StatusCode)
	}
}

func TestStartRunAndSnapshot(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/ok")
	cfg.Requests = 24
	cfg.Concurrency = 4
	resp := env.postRun(t, cfg)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	if !strings.HasPrefix(resp.Header.Get("Location"), "/api/v1/runs/") {
		t.Fatalf("Location = %q", resp.Header.Get("Location"))
	}
	created := decodeSnapshot(t, resp.Body)
	_ = resp.Body.Close()
	if len(created.RunID) != 32 {
		t.Fatalf("run id length = %d, want 32 hex chars", len(created.RunID))
	}
	final := env.waitTerminal(t, created.RunID, 5*time.Second)
	if final.Status != benchmark.StatusCompleted {
		t.Fatalf("final status = %s", final.Status)
	}
	if final.Result == nil || final.Result.Counts.Success != 24 {
		t.Fatalf("unexpected final result: %+v", final.Result)
	}
	if final.Result.LatencyMs.Samples != 24 {
		t.Fatalf("samples = %d, want 24", final.Result.LatencyMs.Samples)
	}
}

func TestConflictWhileActiveAndIdempotentCancel(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/slow?ms=1500")
	cfg.Requests = 3
	cfg.Concurrency = 2
	cfg.MaxRPS = 50

	first := env.postRun(t, cfg)
	if first.StatusCode != http.StatusAccepted {
		t.Fatalf("first status = %d", first.StatusCode)
	}
	created := decodeSnapshot(t, first.Body)
	_ = first.Body.Close()

	second := env.postRun(t, env.runConfig("/ok"))
	_ = second.Body.Close()
	if second.StatusCode != http.StatusConflict {
		t.Fatalf("second concurrent start status = %d, want 409", second.StatusCode)
	}

	time.Sleep(100 * time.Millisecond)
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodPost, env.api.URL+"/api/v1/runs/"+created.RunID+"/cancel", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("cancel #%d status = %d", i+1, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}

	final := env.waitTerminal(t, created.RunID, 3*time.Second)
	if final.Status != benchmark.StatusCanceled {
		t.Fatalf("final status = %s, want canceled", final.Status)
	}
	c := final.Result.Counts
	if c.Started != c.Finished+c.Canceled {
		t.Fatalf("invariant broken: started=%d finished=%d canceled=%d", c.Started, c.Finished, c.Canceled)
	}
	if c.Requested != c.Started+c.Unstarted {
		t.Fatalf("invariant broken: requested=%d started=%d unstarted=%d", c.Requested, c.Started, c.Unstarted)
	}

	// After completion, a new run can start.
	next := env.postRun(t, env.runConfig("/ok"))
	nextSnap := decodeSnapshot(t, next.Body)
	_ = next.Body.Close()
	if next.StatusCode != http.StatusAccepted {
		t.Fatalf("new run after terminal status = %d, want 202", next.StatusCode)
	}
	_ = env.waitTerminal(t, nextSnap.RunID, 5*time.Second)
}

func TestCancelUnknownRun(t *testing.T) {
	env := newTestEnv(t)
	req, _ := http.NewRequest(http.MethodPost, env.api.URL+"/api/v1/runs/does-not-exist/cancel", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}

type sseEvent struct {
	name string
	data benchmark.Snapshot
}

func readSSEUntilTerminal(t *testing.T, url string, timeout time.Duration) []sseEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("SSE content-type = %q", ct)
	}
	if resp.Header.Get("Cache-Control") == "" {
		t.Fatal("SSE must set no-cache headers")
	}
	scanner := bufio.NewScanner(resp.Body)
	var events []sseEvent
	current := sseEvent{}
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			current.name = strings.TrimPrefix(line, "event: ")
		} else if strings.HasPrefix(line, "data: ") {
			payload := strings.TrimPrefix(line, "data: ")
			if err := json.Unmarshal([]byte(payload), &current.data); err != nil {
				t.Fatalf("parse SSE data: %v", err)
			}
		} else if line == "" && current.name != "" {
			events = append(events, current)
			if current.name == "completed" || current.name == "canceled" || current.name == "failed" {
				return events
			}
			current = sseEvent{}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("SSE scan error after %d events: %v", len(events), err)
	}
	t.Fatalf("SSE stream ended before terminal event; got %d events", len(events))
	return nil
}

func TestSSEProgressAndReconnect(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/slow?ms=50")
	cfg.Requests = 10
	cfg.Concurrency = 2
	cfg.MaxRPS = 10
	resp := env.postRun(t, cfg)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	created := decodeSnapshot(t, resp.Body)
	_ = resp.Body.Close()

	events := readSSEUntilTerminal(t, env.api.URL+"/api/v1/runs/"+created.RunID+"/events", 5*time.Second)
	if len(events) < 2 {
		t.Fatalf("expected progress plus terminal events, got %d", len(events))
	}
	for _, ev := range events[:len(events)-1] {
		if ev.name != "progress" {
			t.Fatalf("unexpected non-terminal event %q", ev.name)
		}
	}
	last := events[len(events)-1]
	if last.name != "completed" {
		t.Fatalf("terminal event = %q, want completed", last.name)
	}
	if last.data.Status != benchmark.StatusCompleted || last.data.Result == nil {
		t.Fatalf("terminal snapshot incomplete: %+v", last.data)
	}
	if last.data.Result.Counts.Success != 10 {
		t.Fatalf("success = %d, want 10", last.data.Result.Counts.Success)
	}

	// Reconnect after completion returns the final terminal snapshot.
	reconnect := readSSEUntilTerminal(t, env.api.URL+"/api/v1/runs/"+created.RunID+"/events", 2*time.Second)
	if len(reconnect) != 1 || reconnect[0].name != "completed" {
		t.Fatalf("reconnect events = %+v", reconnect)
	}
}

func TestDisconnectedSSEDoesNotCancelRun(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/slow?ms=120")
	cfg.Requests = 4
	cfg.Concurrency = 1
	cfg.MaxRPS = 20
	resp := env.postRun(t, cfg)
	created := decodeSnapshot(t, resp.Body)
	_ = resp.Body.Close()

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, env.api.URL+"/api/v1/runs/"+created.RunID+"/events", nil)
	sseResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	// Read one chunk then disconnect.
	buf := make([]byte, 64)
	_, _ = sseResp.Body.Read(buf)
	cancel()
	_ = sseResp.Body.Close()

	final := env.waitTerminal(t, created.RunID, 5*time.Second)
	if final.Status != benchmark.StatusCompleted {
		t.Fatalf("disconnect should not cancel run; status = %s", final.Status)
	}
}

func TestManagerCacheAndTTL(t *testing.T) {
	env := newTestEnv(t)
	for i := 0; i < 12; i++ {
		resp := env.postRun(t, env.runConfig("/ok"))
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("run %d status = %d", i, resp.StatusCode)
		}
		created := decodeSnapshot(t, resp.Body)
		_ = resp.Body.Close()
		_ = env.waitTerminal(t, created.RunID, 5*time.Second)
	}
	env.manager.mu.Lock()
	count := len(env.manager.runs)
	var anyID string
	for id := range env.manager.runs {
		anyID = id
		break
	}
	env.manager.mu.Unlock()
	if count > maxCachedRuns {
		t.Fatalf("cache size = %d, want <= %d", count, maxCachedRuns)
	}

	// Force expiry of one cached run and ensure it is dropped on Get.
	run, ok := env.manager.Get(anyID)
	if !ok {
		t.Fatal("expected run in cache")
	}
	run.mu.Lock()
	run.expiresAt = time.Now().Add(-time.Minute)
	run.mu.Unlock()
	if _, ok := env.manager.Get(anyID); ok {
		t.Fatal("expired run should not be returned")
	}
}

func TestUnknownRouteJSON404(t *testing.T) {
	env := newTestEnv(t)
	resp, err := http.Get(env.api.URL + "/api/v1/nope")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content-type = %q", ct)
	}
}

func TestSlowSSEClientDoesNotBlockRun(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/slow?ms=20")
	cfg.Requests = 8
	cfg.Concurrency = 2
	cfg.MaxRPS = 50
	resp := env.postRun(t, cfg)
	created := decodeSnapshot(t, resp.Body)
	_ = resp.Body.Close()

	// Open an SSE connection and never read from it.
	req, _ := http.NewRequest(http.MethodGet, env.api.URL+"/api/v1/runs/"+created.RunID+"/events", nil)
	sseResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sseResp.Body.Close() }()

	final := env.waitTerminal(t, created.RunID, 5*time.Second)
	if final.Result.Counts.Success != 8 {
		t.Fatalf("success = %d, want 8", final.Result.Counts.Success)
	}
}

func TestHistorySanitizationAndCompare(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/ok?token=secret")
	cfg.Requests = 8
	cfg.Concurrency = 2
	firstResp := env.postRun(t, cfg)
	if firstResp.StatusCode != http.StatusAccepted {
		t.Fatalf("first status = %d", firstResp.StatusCode)
	}
	first := decodeSnapshot(t, firstResp.Body)
	_ = firstResp.Body.Close()
	firstFinal := env.waitTerminal(t, first.RunID, 5*time.Second)
	if firstFinal.Status != benchmark.StatusCompleted {
		t.Fatalf("first status = %s", firstFinal.Status)
	}

	// History stores sanitized metadata (no query string).
	listResp, err := http.Get(env.api.URL + "/api/v1/history?limit=10")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listResp.Body.Close() }()
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("history status = %d", listResp.StatusCode)
	}
	var listPayload struct {
		Runs []benchmark.Snapshot `json:"runs"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listPayload); err != nil {
		t.Fatal(err)
	}
	if len(listPayload.Runs) != 1 {
		t.Fatalf("history runs = %d, want 1", len(listPayload.Runs))
	}
	if listPayload.Runs[0].Config.URL != env.fixture.URL+"/ok" {
		t.Fatalf("history URL not sanitized: %q", listPayload.Runs[0].Config.URL)
	}
	if strings.Contains(listPayload.Runs[0].Config.URL, "secret") {
		t.Fatal("history leaked query string")
	}

	// Second identical run.
	secondResp := env.postRun(t, cfg)
	second := decodeSnapshot(t, secondResp.Body)
	_ = secondResp.Body.Close()
	if secondResp.StatusCode != http.StatusAccepted {
		t.Fatalf("second status = %d", secondResp.StatusCode)
	}
	secondFinal := env.waitTerminal(t, second.RunID, 5*time.Second)
	if secondFinal.Status != benchmark.StatusCompleted {
		t.Fatalf("second status = %s", secondFinal.Status)
	}

	// Remove baseline from in-memory cache to force history fallback.
	env.manager.mu.Lock()
	delete(env.manager.runs, first.RunID)
	env.manager.order = removeID(env.manager.order, first.RunID)
	env.manager.mu.Unlock()

	compareResp, err := http.Get(env.api.URL + "/api/v1/runs/" + second.RunID + "/compare?baseline=" + first.RunID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = compareResp.Body.Close() }()
	if compareResp.StatusCode != http.StatusOK {
		t.Fatalf("compare status = %d", compareResp.StatusCode)
	}
	var comparison Comparison
	if err := json.NewDecoder(compareResp.Body).Decode(&comparison); err != nil {
		t.Fatal(err)
	}
	if !comparison.Compatible {
		t.Fatalf("identical runs should be compatible: %+v", comparison.Mismatches)
	}
	if comparison.P95Ms.Baseline == nil || comparison.P95Ms.Current == nil || comparison.P95Ms.DeltaPercent == nil {
		t.Fatalf("expected p95 values and delta: %+v", comparison.P95Ms)
	}
	if comparison.Throughput.Baseline == nil || comparison.Throughput.Current == nil || comparison.Throughput.DeltaPercent == nil {
		t.Fatalf("expected throughput values and delta: %+v", comparison.Throughput)
	}

	// Incompatible parameters are reported without inventing a comparison.
	diffCfg := cfg
	diffCfg.Requests = 4
	diffCfg.Concurrency = 2
	thirdResp := env.postRun(t, diffCfg)
	third := decodeSnapshot(t, thirdResp.Body)
	_ = thirdResp.Body.Close()
	_ = env.waitTerminal(t, third.RunID, 5*time.Second)
	incompatResp, err := http.Get(env.api.URL + "/api/v1/runs/" + third.RunID + "/compare?baseline=" + first.RunID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = incompatResp.Body.Close() }()
	var incompat Comparison
	if err := json.NewDecoder(incompatResp.Body).Decode(&incompat); err != nil {
		t.Fatal(err)
	}
	if incompat.Compatible {
		t.Fatal("runs with different request counts must be incompatible")
	}
	foundRequests := false
	for _, m := range incompat.Mismatches {
		if m == "requests" {
			foundRequests = true
		}
	}
	if !foundRequests {
		t.Fatalf("expected requests mismatch, got %+v", incompat.Mismatches)
	}

	missing, err := http.Get(env.api.URL + "/api/v1/runs/" + second.RunID + "/compare?baseline=missing")
	if err != nil {
		t.Fatal(err)
	}
	_ = missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing baseline status = %d, want 404", missing.StatusCode)
	}
	noParam, err := http.Get(env.api.URL + "/api/v1/runs/" + second.RunID + "/compare")
	if err != nil {
		t.Fatal(err)
	}
	_ = noParam.Body.Close()
	if noParam.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing baseline param status = %d, want 400", noParam.StatusCode)
	}
}

func TestMetricsEndpointSelfMonitoring(t *testing.T) {
	env := newTestEnv(t)
	cfg := env.runConfig("/ok")
	cfg.Requests = 3
	cfg.Concurrency = 1
	resp := env.postRun(t, cfg)
	created := decodeSnapshot(t, resp.Body)
	_ = resp.Body.Close()
	_ = env.waitTerminal(t, created.RunID, 5*time.Second)

	metricsResp, err := http.Get(env.api.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = metricsResp.Body.Close() }()
	if metricsResp.StatusCode != http.StatusOK {
		t.Fatalf("metrics status = %d", metricsResp.StatusCode)
	}
	body, err := io.ReadAll(metricsResp.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, needle := range []string{
		"gobench_runs_started_total 1",
		`gobench_runs_terminal_total{status="completed"} 1`,
		"gobench_active_runs 0",
		`gobench_run_attempts_total{outcome="success"} 3`,
		"gobench_http_requests_total",
		"gobench_run_duration_seconds_bucket",
		"go_goroutines",
	} {
		if !strings.Contains(text, needle) {
			t.Errorf("metrics output missing %q", needle)
		}
	}
	if strings.Contains(text, created.RunID) {
		t.Error("metrics must not include high-cardinality run IDs")
	}
	if strings.Contains(text, env.fixture.URL) {
		t.Error("metrics must not include target URLs")
	}
}
