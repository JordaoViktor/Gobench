package benchmark

import (
	"errors"
	"testing"
	"time"

	"gobench/internal/target"
)

func TestPercentileNearestRank(t *testing.T) {
	samples := make([]time.Duration, 10)
	for i := range samples {
		samples[i] = time.Duration(i+1) * time.Millisecond
	}
	if got := percentile(samples, 0.50); got != 5*time.Millisecond {
		t.Fatalf("p50 = %v, want 5ms", got)
	}
	if got := percentile(samples, 0.95); got != 10*time.Millisecond {
		t.Fatalf("p95 = %v, want 10ms", got)
	}
	if got := percentile(samples, 0.99); got != 10*time.Millisecond {
		t.Fatalf("p99 = %v, want 10ms", got)
	}
	hundred := make([]time.Duration, 100)
	for i := range hundred {
		hundred[i] = time.Duration(i+1) * time.Millisecond
	}
	if got := percentile(hundred, 0.95); got != 95*time.Millisecond {
		t.Fatalf("p95(100) = %v, want 95ms", got)
	}
	if got := percentile(hundred, 0.99); got != 99*time.Millisecond {
		t.Fatalf("p99(100) = %v, want 99ms", got)
	}
}

func TestEmptyLatencyStatsAreNull(t *testing.T) {
	stats := summarizeDurations(nil)
	if stats.Samples != 0 {
		t.Fatalf("samples = %d, want 0", stats.Samples)
	}
	if stats.MinMs != nil || stats.MaxMs != nil || stats.MeanMs != nil ||
		stats.P50Ms != nil || stats.P95Ms != nil || stats.P99Ms != nil {
		t.Fatal("empty latency stats must be null pointers, not zeros")
	}
}

func TestSummaryZeroDenominatorIsNull(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	agg := newAggregator(10, now)
	summary := agg.summary(now)
	if summary.Throughput.SuccessRatePercent != nil {
		t.Fatal("success rate with zero finished must be null")
	}
	if summary.Throughput.FinishedPerSecond != nil {
		t.Fatal("throughput with zero measured seconds must be null")
	}
	if summary.Counts.Unstarted != 10 {
		t.Fatalf("unstarted = %d, want 10", summary.Counts.Unstarted)
	}
}

func TestAggregatorCountersAndInvariants(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	agg := newAggregator(7, now)

	agg.add(attemptEvent{started: true})
	agg.add(attemptEvent{started: true})
	agg.add(attemptEvent{started: true})
	agg.add(attemptEvent{outcome: OutcomeSuccess, status: 200, latency: 10 * time.Millisecond, at: now.Add(100 * time.Millisecond)})
	agg.add(attemptEvent{outcome: OutcomeHTTPError, status: 500, latency: 30 * time.Millisecond, at: now.Add(1100 * time.Millisecond)})
	agg.add(attemptEvent{outcome: OutcomeTransportError, errKind: "timeout", latency: 1000 * time.Millisecond, at: now.Add(1100 * time.Millisecond)})
	agg.add(attemptEvent{started: true})
	agg.add(attemptEvent{outcome: OutcomeTruncated, status: 200, latency: 20 * time.Millisecond, at: now.Add(1200 * time.Millisecond)})
	agg.add(attemptEvent{started: true})
	agg.add(attemptEvent{outcome: OutcomeCanceled, at: now.Add(1300 * time.Millisecond)})

	summary := agg.summary(now.Add(2 * time.Second))
	c := summary.Counts
	if c.Requested != 7 || c.Started != 5 || c.Finished != 4 || c.Canceled != 1 || c.Unstarted != 2 {
		t.Fatalf("unexpected counts: %+v", c)
	}
	if c.Success != 1 || c.HTTPErrors != 1 || c.TransportErrors != 1 || c.Truncated != 1 {
		t.Fatalf("unexpected outcome counts: %+v", c)
	}
	if c.Started != c.Finished+c.Canceled {
		t.Fatal("started must equal finished + canceled")
	}
	if c.Requested != c.Started+c.Unstarted {
		t.Fatal("requested must equal started + unstarted")
	}
	if c.Finished != c.Success+c.HTTPErrors+c.TransportErrors+c.Truncated {
		t.Fatal("finished must equal terminal outcome partition")
	}
	if summary.StatusCounts["200"] != 2 || summary.StatusCounts["500"] != 1 {
		t.Fatalf("unexpected status counts: %+v", summary.StatusCounts)
	}
	if summary.Errors.TransportErrors != 1 || summary.Errors.Timeouts != 1 {
		t.Fatalf("unexpected errors: %+v", summary.Errors)
	}
	if summary.LatencyMs.Samples != 3 {
		t.Fatalf("all response samples = %d, want 3", summary.LatencyMs.Samples)
	}
	if summary.FullBodyLatencyMs.Samples != 2 {
		t.Fatalf("full body samples = %d, want 2", summary.FullBodyLatencyMs.Samples)
	}
	if summary.TruncatedLatencyMs.Samples != 1 {
		t.Fatalf("truncated samples = %d, want 1", summary.TruncatedLatencyMs.Samples)
	}
	if summary.Throughput.Finished != 4 {
		t.Fatalf("throughput finished = %d, want 3", summary.Throughput.Finished)
	}
	if summary.Throughput.SuccessRatePercent == nil || *summary.Throughput.SuccessRatePercent != 25 {
		t.Fatalf("success rate = %v, want 25", summary.Throughput.SuccessRatePercent)
	}
	if len(summary.PerSecond) != 2 {
		t.Fatalf("per-second buckets = %d, want 2", len(summary.PerSecond))
	}
	if summary.PerSecond[0].Finished != 1 || summary.PerSecond[1].Finished != 3 {
		t.Fatalf("unexpected per-second buckets: %+v", summary.PerSecond)
	}
	totalHist := 0
	for _, b := range summary.Histogram {
		totalHist += b.Count
	}
	if totalHist != 3 {
		t.Fatalf("histogram total = %d, want 3", totalHist)
	}
}

func TestConfigValidation(t *testing.T) {
	policy, _ := target.NewPolicy(true, []string{"http://127.0.0.1:8081"})
	base := DefaultConfig()
	base.URL = "http://127.0.0.1:8081/demo/ok"
	base.Authorized = true
	if err := ValidateWithPolicy(base, policy); err != nil {
		t.Fatalf("base config should be valid: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
		field  string
	}{
		{"requests low", func(c *Config) { c.Requests = 0 }, "requests"},
		{"requests high", func(c *Config) { c.Requests = 1001 }, "requests"},
		{"concurrency low", func(c *Config) { c.Concurrency = 0 }, "concurrency"},
		{"concurrency high", func(c *Config) { c.Concurrency = 21 }, "concurrency"},
		{"concurrency over requests", func(c *Config) { c.Requests = 2; c.Concurrency = 3 }, "concurrency"},
		{"timeout low", func(c *Config) { c.TimeoutMs = 999 }, "timeoutMs"},
		{"timeout high", func(c *Config) { c.TimeoutMs = 15001 }, "timeoutMs"},
		{"max rps low", func(c *Config) { c.MaxRPS = 0 }, "maxRps"},
		{"max rps high", func(c *Config) { c.MaxRPS = 51 }, "maxRps"},
		{"method", func(c *Config) { c.Method = "POST" }, "method"},
		{"authorized", func(c *Config) { c.Authorized = false }, "authorized"},
		{"url", func(c *Config) { c.URL = "ftp://example.com" }, "url"},
		{"deadline", func(c *Config) { c.Requests = 1000; c.Concurrency = 20; c.MaxRPS = 1; c.TimeoutMs = 1000 }, "maxRps"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatal("expected validation error")
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected ValidationError, got %T", err)
			}
			found := false
			for _, f := range ve.Fields {
				if f.Field == tc.field {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected field %q in %+v", tc.field, ve.Fields)
			}
		})
	}
}
