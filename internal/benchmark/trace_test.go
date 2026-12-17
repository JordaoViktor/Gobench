package benchmark

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTraceRecorderMultipleCallbacks(t *testing.T) {
	base := time.Unix(0, 0)
	r := newTraceRecorder(base)

	// Multiple DNS callbacks: earliest start and successful done are kept.
	r.recordDNSStart(base.Add(10 * time.Millisecond))
	r.recordDNSStart(base.Add(20 * time.Millisecond))
	r.recordDNSDone(base.Add(30*time.Millisecond), nil)
	r.recordDNSDone(base.Add(40*time.Millisecond), errors.New("late failure"))

	// Multiple connect attempts: earliest start and successful done are kept.
	r.recordConnectStart(base.Add(5 * time.Millisecond))
	r.recordConnectStart(base.Add(15 * time.Millisecond))
	r.recordConnectDone(base.Add(25*time.Millisecond), errors.New("first attempt failed"))
	r.recordConnectDone(base.Add(35*time.Millisecond), nil)

	r.recordTLSStart(base.Add(50 * time.Millisecond))
	r.recordTLSDone(base.Add(70*time.Millisecond), nil)

	// Multiple first-byte callbacks keep the earliest.
	r.recordFirstByte(base.Add(120 * time.Millisecond))
	r.recordFirstByte(base.Add(100 * time.Millisecond))

	got := r.result()
	if !got.hasDNS || got.dns != 20*time.Millisecond {
		t.Fatalf("dns = %v (has=%v), want 20ms", got.dns, got.hasDNS)
	}
	if !got.hasConnect || got.connect != 30*time.Millisecond {
		t.Fatalf("connect = %v (has=%v), want 30ms", got.connect, got.hasConnect)
	}
	if !got.hasTLS || got.tls != 20*time.Millisecond {
		t.Fatalf("tls = %v (has=%v), want 20ms", got.tls, got.hasTLS)
	}
	if !got.hasTTFB || got.ttfb != 100*time.Millisecond {
		t.Fatalf("ttfb = %v (has=%v), want 100ms", got.ttfb, got.hasTTFB)
	}
}

func TestTraceRecorderMissingPhasesAreAbsent(t *testing.T) {
	base := time.Unix(0, 0)
	r := newTraceRecorder(base)
	// Simulate a reused connection: only TTFB is observed.
	r.recordFirstByte(base.Add(5 * time.Millisecond))
	got := r.result()
	if got.hasDNS || got.hasConnect || got.hasTLS {
		t.Fatalf("expected skipped phases to be absent: %+v", got)
	}
	if !got.hasTTFB || got.ttfb != 5*time.Millisecond {
		t.Fatalf("ttfb = %v (has=%v), want 5ms", got.ttfb, got.hasTTFB)
	}
}

func TestSummaryTraceMissingPhasesAreNull(t *testing.T) {
	now := time.Unix(0, 0)
	agg := newAggregator(1, now)
	agg.add(attemptEvent{started: true})
	agg.add(attemptEvent{outcome: OutcomeSuccess, status: 200, latency: time.Millisecond, at: now, trace: traceTimes{hasTTFB: true, ttfb: 2 * time.Millisecond}})
	summary := agg.summary(now.Add(time.Second))
	if summary.Trace.TTFB.Samples != 1 || summary.Trace.TTFB.P50Ms == nil {
		t.Fatalf("expected TTFB sample, got %+v", summary.Trace.TTFB)
	}
	if summary.Trace.DNS.Samples != 0 || summary.Trace.DNS.P95Ms != nil {
		t.Fatalf("missing DNS phase must be null, got %+v", summary.Trace.DNS)
	}
	if summary.Trace.Connect.Samples != 0 || summary.Trace.Connect.MinMs != nil {
		t.Fatalf("missing connect phase must be null, got %+v", summary.Trace.Connect)
	}
}

func TestRunTracePhasesAndReuse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	cfg := baseConfig(srv.URL + "/demo/ok")
	cfg.Requests = 3
	cfg.Concurrency = 1
	cfg.MaxRPS = 50
	policy := testPolicy(t, srv.URL)

	snap, err := Run(context.Background(), cfg, policy, Options{})
	if err != nil {
		t.Fatal(err)
	}
	tr := snap.Result.Trace
	if tr.TTFB.Samples != 3 || tr.TTFB.P95Ms == nil {
		t.Fatalf("expected TTFB for all 3 responses, got %+v", tr.TTFB)
	}
	if tr.Connect.Samples < 1 || tr.Connect.Samples >= 3 {
		t.Fatalf("expected connection phase to be skipped on reused connections; connect samples = %d", tr.Connect.Samples)
	}
	if tr.DNS.Samples != tr.Connect.Samples {
		t.Fatalf("expected DNS hooks only when a new connection dials: dns=%d connect=%d", tr.DNS.Samples, tr.Connect.Samples)
	}
	if tr.TLS.Samples != 0 || tr.TLS.MinMs != nil {
		t.Fatalf("plain HTTP must leave TLS phase null, got %+v", tr.TLS)
	}
}
