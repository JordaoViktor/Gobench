package api

import (
	"math"

	"gobench/internal/benchmark"
	"gobench/internal/history"
)

// MetricDelta reports baseline, current and percentage change for a metric.
// DeltaPercent is null when the baseline is missing or zero.
type MetricDelta struct {
	Baseline     *float64 `json:"baseline"`
	Current      *float64 `json:"current"`
	DeltaPercent *float64 `json:"deltaPercent"`
}

// Comparison describes two runs with the same effective parameters.
type Comparison struct {
	CurrentRunID  string      `json:"currentRunId"`
	BaselineRunID string      `json:"baselineRunId"`
	Compatible    bool        `json:"compatible"`
	Mismatches    []string    `json:"mismatches,omitempty"`
	Warnings      []string    `json:"warnings,omitempty"`
	P95Ms         MetricDelta `json:"p95Ms"`
	Throughput    MetricDelta `json:"throughput"`
	Note          string      `json:"note"`
}

const compareNote = "Comparison is descriptive only. Client, network, rate limits, target state, and machine load vary between runs; repeat measurements under similar conditions before drawing conclusions."

// CompareSnapshots compares p95 latency and finished throughput. Runs are
// compatible only when method, sanitized target URL and request parameters
// match. No missing values are synthesized.
func CompareSnapshots(current, baseline benchmark.Snapshot) Comparison {
	cmp := Comparison{
		CurrentRunID:  current.RunID,
		BaselineRunID: baseline.RunID,
		Compatible:    true,
		Note:          compareNote,
	}
	mismatches := compareConfigs(current.Config, baseline.Config)
	if len(mismatches) > 0 {
		cmp.Compatible = false
		cmp.Mismatches = mismatches
	}
	if current.Status != benchmark.StatusCompleted {
		cmp.Warnings = append(cmp.Warnings, "Current run was "+string(current.Status)+"; metrics may be partial.")
	}
	if baseline.Status != benchmark.StatusCompleted {
		cmp.Warnings = append(cmp.Warnings, "Baseline run was "+string(baseline.Status)+"; metrics may be partial.")
	}

	var currentP95, baselineP95, currentRPS, baselineRPS *float64
	if current.Result != nil {
		currentP95 = current.Result.LatencyMs.P95Ms
		currentRPS = current.Result.Throughput.FinishedPerSecond
	}
	if baseline.Result != nil {
		baselineP95 = baseline.Result.LatencyMs.P95Ms
		baselineRPS = baseline.Result.Throughput.FinishedPerSecond
	}
	cmp.P95Ms = metricDelta(baselineP95, currentP95)
	cmp.Throughput = metricDelta(baselineRPS, currentRPS)
	return cmp
}

func compareConfigs(a, b benchmark.Config) []string {
	var mismatches []string
	if history.SanitizedURL(a.URL) != history.SanitizedURL(b.URL) {
		mismatches = append(mismatches, "url")
	}
	if a.Method != b.Method {
		mismatches = append(mismatches, "method")
	}
	if a.Requests != b.Requests {
		mismatches = append(mismatches, "requests")
	}
	if a.Concurrency != b.Concurrency {
		mismatches = append(mismatches, "concurrency")
	}
	if a.TimeoutMs != b.TimeoutMs {
		mismatches = append(mismatches, "timeoutMs")
	}
	if a.MaxRPS != b.MaxRPS {
		mismatches = append(mismatches, "maxRps")
	}
	return mismatches
}

func metricDelta(baseline, current *float64) MetricDelta {
	delta := MetricDelta{Baseline: copyFloat(baseline), Current: copyFloat(current)}
	if baseline == nil || current == nil || *baseline == 0 {
		return delta
	}
	value := (*current - *baseline) / *baseline * 100
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return delta
	}
	delta.DeltaPercent = &value
	return delta
}

func copyFloat(v *float64) *float64 {
	if v == nil {
		return nil
	}
	copied := *v
	return &copied
}
