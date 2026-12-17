package api

import (
	"math"
	"testing"
	"time"

	"gobench/internal/benchmark"
)

func floatPtr(v float64) *float64 { return &v }

func compareSnapshot(status benchmark.Status, p95, rps *float64) benchmark.Snapshot {
	cfg := benchmark.DefaultConfig()
	cfg.URL = "http://127.0.0.1:8081/demo/ok"
	cfg.Authorized = true
	return benchmark.Snapshot{
		RunID:  "run",
		Status: status,
		Config: cfg,
		Result: &benchmark.Summary{
			LatencyMs:  benchmark.LatencyStats{P95Ms: p95},
			Throughput: benchmark.Throughput{FinishedPerSecond: rps},
		},
	}
}

func TestCompareSnapshotsDeltas(t *testing.T) {
	base := compareSnapshot(benchmark.StatusCompleted, floatPtr(10), floatPtr(20))
	base.RunID = "baseline"
	base.Config.URL = "http://127.0.0.1:8081/demo/ok?old=1"
	current := compareSnapshot(benchmark.StatusCompleted, floatPtr(12.5), floatPtr(10))
	current.RunID = "current"
	current.Config.URL = "http://127.0.0.1:8081/demo/ok?new=2"

	cmp := CompareSnapshots(current, base)
	if !cmp.Compatible {
		t.Fatalf("sanitized URLs match and parameters match: %+v", cmp.Mismatches)
	}
	if cmp.P95Ms.DeltaPercent == nil || math.Abs(*cmp.P95Ms.DeltaPercent-25) > 0.001 {
		t.Fatalf("p95 delta = %v, want 25%%", cmp.P95Ms.DeltaPercent)
	}
	if cmp.Throughput.DeltaPercent == nil || math.Abs(*cmp.Throughput.DeltaPercent-(-50)) > 0.001 {
		t.Fatalf("throughput delta = %v, want -50%%", cmp.Throughput.DeltaPercent)
	}
	if len(cmp.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %+v", cmp.Warnings)
	}
}

func TestCompareSnapshotsMissingAndZeroBaseline(t *testing.T) {
	base := compareSnapshot(benchmark.StatusCompleted, floatPtr(0), nil)
	base.RunID = "baseline"
	base.StartedAt = time.Unix(0, 0)
	current := compareSnapshot(benchmark.StatusCompleted, floatPtr(5), floatPtr(10))
	current.RunID = "current"
	base.Config.Requests = 1
	current.Config.Requests = 2

	cmp := CompareSnapshots(current, base)
	if cmp.Compatible {
		t.Fatal("different requests should be incompatible")
	}
	if cmp.P95Ms.DeltaPercent != nil {
		t.Fatalf("zero baseline must yield null delta, got %v", *cmp.P95Ms.DeltaPercent)
	}
	if cmp.Throughput.DeltaPercent != nil {
		t.Fatalf("missing baseline must yield null delta, got %v", *cmp.Throughput.DeltaPercent)
	}
	if cmp.Throughput.Baseline != nil {
		t.Fatalf("missing baseline value should stay null, got %v", *cmp.Throughput.Baseline)
	}
}

func TestCompareSnapshotsWarningsForPartialRuns(t *testing.T) {
	base := compareSnapshot(benchmark.StatusCanceled, floatPtr(10), floatPtr(20))
	base.RunID = "baseline"
	current := compareSnapshot(benchmark.StatusFailed, floatPtr(11), floatPtr(15))
	current.RunID = "current"
	cmp := CompareSnapshots(current, base)
	if len(cmp.Warnings) != 2 {
		t.Fatalf("expected warnings for both partial runs, got %+v", cmp.Warnings)
	}
	if !cmp.Compatible {
		t.Fatalf("parameters match; got mismatches %+v", cmp.Mismatches)
	}
}
