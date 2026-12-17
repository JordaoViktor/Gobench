package benchmark

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gobench/internal/target"
)

type localResolver struct {
	ip netip.Addr
}

func (r localResolver) LookupNetIP(_ context.Context, _, _ string) ([]netip.Addr, error) {
	return []netip.Addr{r.ip}, nil
}

func testPolicy(t *testing.T, origins ...string) *target.Policy {
	t.Helper()
	p, err := target.NewPolicy(true, origins)
	if err != nil {
		t.Fatal(err)
	}
	return p.WithResolver(localResolver{ip: netip.MustParseAddr("127.0.0.1")})
}

func baseConfig(url string) Config {
	cfg := DefaultConfig()
	cfg.URL = url
	cfg.Requests = 10
	cfg.Concurrency = 3
	cfg.TimeoutMs = 2000
	cfg.MaxRPS = 50
	cfg.Authorized = true
	return cfg
}

func TestRunSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/demo/ok")
	policy := testPolicy(t, srv.URL)

	var updates int
	snap, err := Run(context.Background(), cfg, policy, Options{OnProgress: func(Snapshot) { updates++ }})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != StatusCompleted {
		t.Fatalf("status = %s, want completed", snap.Status)
	}
	if snap.Result == nil {
		t.Fatal("result summary missing")
	}
	c := snap.Result.Counts
	if c.Requested != 10 || c.Started != 10 || c.Finished != 10 || c.Unstarted != 0 || c.Canceled != 0 {
		t.Fatalf("unexpected counts: %+v", c)
	}
	if c.Success != 10 || c.HTTPErrors != 0 || c.TransportErrors != 0 || c.Truncated != 0 {
		t.Fatalf("unexpected outcomes: %+v", c)
	}
	if snap.Result.LatencyMs.Samples != 10 || snap.Result.FullBodyLatencyMs.Samples != 10 {
		t.Fatalf("unexpected samples: all=%d full=%d", snap.Result.LatencyMs.Samples, snap.Result.FullBodyLatencyMs.Samples)
	}
	if snap.Result.StatusCounts["200"] != 10 {
		t.Fatalf("status counts = %+v", snap.Result.StatusCounts)
	}
	if snap.Result.Throughput.SuccessRatePercent == nil || *snap.Result.Throughput.SuccessRatePercent != 100 {
		t.Fatalf("success rate = %v", snap.Result.Throughput.SuccessRatePercent)
	}
	if snap.Result.Throughput.FinishedPerSecond == nil || *snap.Result.Throughput.FinishedPerSecond <= 0 {
		t.Fatal("expected positive throughput")
	}
	if updates == 0 {
		t.Fatal("expected at least one progress update")
	}
}

func TestRunStatusClassification(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := count.Add(1)
		switch n {
		case 1:
			w.WriteHeader(http.StatusTooManyRequests)
		case 2:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/demo/mixed")
	cfg.Requests = 4
	cfg.Concurrency = 1
	policy := testPolicy(t, srv.URL)

	snap, err := Run(context.Background(), cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	r := snap.Result
	if r.Counts.Success != 2 || r.Counts.HTTPErrors != 2 || r.Counts.TransportErrors != 0 {
		t.Fatalf("unexpected counts: %+v", r.Counts)
	}
	if r.StatusCounts["200"] != 2 || r.StatusCounts["429"] != 1 || r.StatusCounts["500"] != 1 {
		t.Fatalf("unexpected status counts: %+v", r.StatusCounts)
	}
	if r.LatencyMs.Samples != 4 {
		t.Fatalf("non-2xx responses must be included in latency samples, got %d", r.LatencyMs.Samples)
	}
	if r.Throughput.SuccessRatePercent == nil || *r.Throughput.SuccessRatePercent != 50 {
		t.Fatalf("success rate = %v, want 50", r.Throughput.SuccessRatePercent)
	}
}

func TestRunTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		timer := time.NewTimer(1500 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
		case <-timer.C:
		}
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/slow")
	cfg.Requests = 1
	cfg.Concurrency = 1
	cfg.TimeoutMs = 1000
	policy := testPolicy(t, srv.URL)

	start := time.Now()
	snap, err := Run(context.Background(), cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 1400*time.Millisecond {
		t.Fatalf("timeout took too long: %v", time.Since(start))
	}
	r := snap.Result
	if snap.Status != StatusCompleted {
		t.Fatalf("per-request timeout should still complete the run, status=%s", snap.Status)
	}
	if r.Counts.TransportErrors != 1 || r.Errors.Timeouts != 1 {
		t.Fatalf("unexpected errors: %+v %+v", r.Counts, r.Errors)
	}
	if r.LatencyMs.Samples != 0 || r.LatencyMs.P95Ms != nil {
		t.Fatalf("transport failure must not produce latency samples: %+v", r.LatencyMs)
	}
	if r.Throughput.Finished != 1 || r.Throughput.SuccessRatePercent == nil || *r.Throughput.SuccessRatePercent != 0 {
		t.Fatalf("unexpected throughput: %+v", r.Throughput)
	}
}

func TestRunTruncatedBody(t *testing.T) {
	body := make([]byte, 2<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/large")
	cfg.Requests = 2
	cfg.Concurrency = 1
	policy := testPolicy(t, srv.URL)

	snap, err := Run(context.Background(), cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	r := snap.Result
	if r.Counts.Truncated != 2 || r.Counts.Success != 0 || r.Counts.Finished != 2 {
		t.Fatalf("unexpected counts: %+v", r.Counts)
	}
	if r.FullBodyLatencyMs.Samples != 0 || r.TruncatedLatencyMs.Samples != 2 || r.LatencyMs.Samples != 2 {
		t.Fatalf("unexpected latency sample split: all=%d full=%d trunc=%d",
			r.LatencyMs.Samples, r.FullBodyLatencyMs.Samples, r.TruncatedLatencyMs.Samples)
	}
	if r.StatusCounts["200"] != 2 {
		t.Fatalf("status counts = %+v", r.StatusCounts)
	}
}

func TestRunConcurrencyCap(t *testing.T) {
	var current, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := current.Add(1)
		for {
			p := peak.Load()
			if cur <= p || peak.CompareAndSwap(p, cur) {
				break
			}
		}
		time.Sleep(80 * time.Millisecond)
		current.Add(-1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/concurrency")
	cfg.Requests = 12
	cfg.Concurrency = 4
	cfg.MaxRPS = 50
	policy := testPolicy(t, srv.URL)

	snap, err := Run(context.Background(), cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Result.Counts.Success != 12 {
		t.Fatalf("success = %d, want 12", snap.Result.Counts.Success)
	}
	if got := peak.Load(); got > 4 {
		t.Fatalf("peak concurrency = %d, want <= 4", got)
	} else if got < 2 {
		t.Fatalf("peak concurrency = %d, expected parallel workers to be used", got)
	}
}

func TestRunGlobalRateCap(t *testing.T) {
	var mu sync.Mutex
	var starts []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		starts = append(starts, time.Now())
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/rate")
	cfg.Requests = 6
	cfg.Concurrency = 6
	cfg.MaxRPS = 10
	policy := testPolicy(t, srv.URL)

	snap, err := Run(context.Background(), cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Result.Counts.Success != 6 {
		t.Fatalf("success = %d, want 6", snap.Result.Counts.Success)
	}
	measured := snap.Result.Throughput.MeasuredSeconds
	if measured < 0.35 {
		t.Fatalf("measured seconds = %.3f, expected pacing at ~10 rps to take at least ~0.35s for 6 requests", measured)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(starts) != 6 {
		t.Fatalf("handler calls = %d, want 6", len(starts))
	}
	if span := starts[len(starts)-1].Sub(starts[0]); span < 300*time.Millisecond {
		t.Fatalf("request start span = %v, expected global pacing", span)
	}
}

func TestRunCancellation(t *testing.T) {
	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
			return
		case <-timer.C:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/slow")
	cfg.Requests = 100
	cfg.Concurrency = 5
	cfg.MaxRPS = 50
	policy := testPolicy(t, srv.URL)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	snap, err := Run(ctx, cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 1500*time.Millisecond {
		t.Fatalf("cancellation took too long: %v", time.Since(start))
	}
	if snap.Status != StatusCanceled || snap.Reason != "canceled" {
		t.Fatalf("status = %s reason = %q, want canceled", snap.Status, snap.Reason)
	}
	c := snap.Result.Counts
	if c.Started == 0 {
		t.Fatal("expected at least one started request")
	}
	if c.Started != c.Finished+c.Canceled {
		t.Fatalf("started (%d) != finished (%d) + canceled (%d)", c.Started, c.Finished, c.Canceled)
	}
	if c.Requested != c.Started+c.Unstarted {
		t.Fatalf("requested (%d) != started (%d) + unstarted (%d)", c.Requested, c.Started, c.Unstarted)
	}
	if c.Canceled == 0 {
		t.Fatal("expected in-flight requests to be counted as canceled")
	}
	if c.Unstarted == 0 {
		t.Fatal("expected remaining requests to be counted as unstarted")
	}
}

func TestRunImmediateCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/demo/ok")
	cfg.Requests = 5
	cfg.Concurrency = 2
	policy := testPolicy(t, srv.URL)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	snap, err := Run(ctx, cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Status != StatusCanceled {
		t.Fatalf("status = %s, want canceled", snap.Status)
	}
	c := snap.Result.Counts
	if c.Started != 0 || c.Unstarted != 5 || c.Finished != 0 {
		t.Fatalf("unexpected counts for immediate cancel: %+v", c)
	}
}

func TestRunDoesNotFollowRedirects(t *testing.T) {
	var targetHits atomic.Int32
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL+"/secret", http.StatusFound)
	}))
	defer redirectSrv.Close()

	cfg := baseConfig(redirectSrv.URL + "/start")
	cfg.Requests = 2
	cfg.Concurrency = 1
	policy := testPolicy(t, redirectSrv.URL, targetSrv.URL)

	snap, err := Run(context.Background(), cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Result.Counts.HTTPErrors != 2 || snap.Result.StatusCounts["302"] != 2 {
		t.Fatalf("redirect should be reported as HTTP error status 302: %+v", snap.Result.Counts)
	}
	if targetHits.Load() != 0 {
		t.Fatalf("redirect target was contacted %d times", targetHits.Load())
	}
}

func TestRunFailsClosedForDisallowedTarget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	policy, _ := target.NewPolicy(false, nil)
	policy.WithResolver(localResolver{ip: netip.MustParseAddr("127.0.0.1")})
	cfg := baseConfig(srv.URL + "/private")
	cfg.Requests = 2
	cfg.Concurrency = 1

	snap, err := Run(context.Background(), cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Result.Counts.TransportErrors != 2 {
		t.Fatalf("expected fail-closed transport errors, got %+v", snap.Result.Counts)
	}
	if snap.Result.StatusCounts["200"] != 0 {
		t.Fatalf("target should never have been reached: %+v", snap.Result.StatusCounts)
	}
}

func TestRunRejectsInvalidConfig(t *testing.T) {
	policy := testPolicy(t, "http://127.0.0.1:8081")
	cfg := baseConfig("http://127.0.0.1:8081/demo/ok")
	cfg.Authorized = false
	_, err := Run(context.Background(), cfg, policy, Options{})
	if err == nil {
		t.Fatal("expected validation error")
	}
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError, got %T: %v", err, err)
	}
}

func BenchmarkAggregatorAdd(b *testing.B) {
	now := time.Now()
	agg := newAggregator(b.N, now)
	ev := attemptEvent{outcome: OutcomeSuccess, status: 200, latency: 12 * time.Millisecond, at: now}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		agg.add(attemptEvent{started: true})
		agg.add(ev)
	}
	_ = agg.summary(now.Add(time.Second))
}

func BenchmarkPacerWait(b *testing.B) {
	// Measure pacing scheduling overhead without sleeping by using a very high rate.
	p := newPacer(1000000)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := p.Wait(ctx); err != nil {
			b.Fatal(err)
		}
	}
}
