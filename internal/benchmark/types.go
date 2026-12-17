package benchmark

import "time"

// Status is the lifecycle state of a run.
type Status string

const (
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusCanceled  Status = "canceled"
	StatusFailed    Status = "failed"
)

// Outcome classifies a terminal attempt result.
type Outcome string

const (
	OutcomeSuccess        Outcome = "success"
	OutcomeHTTPError      Outcome = "httpError"
	OutcomeTransportError Outcome = "transportError"
	OutcomeTruncated      Outcome = "truncated"
	OutcomeCanceled       Outcome = "canceled"
)

// Progress contains attempt counters with documented invariants:
//   - requested = started + unstarted (at any point; unstarted includes pending)
//   - started = finished + canceled (at terminal)
//   - finished = success + httpErrors + transportErrors + truncated
type Progress struct {
	Requested       int `json:"requested"`
	Started         int `json:"started"`
	Finished        int `json:"finished"`
	Canceled        int `json:"canceled"`
	Unstarted       int `json:"unstarted"`
	Success         int `json:"success"`
	HTTPErrors      int `json:"httpErrors"`
	TransportErrors int `json:"transportErrors"`
	Truncated       int `json:"truncated"`
}

// LatencyStats summarizes a set of duration samples in milliseconds.
// Values are null when Samples is zero.
type LatencyStats struct {
	Samples int      `json:"samples"`
	MinMs   *float64 `json:"minMs"`
	MaxMs   *float64 `json:"maxMs"`
	MeanMs  *float64 `json:"meanMs"`
	P50Ms   *float64 `json:"p50Ms"`
	P95Ms   *float64 `json:"p95Ms"`
	P99Ms   *float64 `json:"p99Ms"`
}

// Throughput reports rates based on measured wall execution time.
type Throughput struct {
	MeasuredSeconds    float64  `json:"measuredSeconds"`
	Finished           int      `json:"finished"`
	FinishedPerSecond  *float64 `json:"finishedPerSecond"`
	SuccessPerSecond   *float64 `json:"successPerSecond"`
	SuccessRatePercent *float64 `json:"successRatePercent"`
}

// ErrorBreakdown partitions transport and read failures. Timeouts are a
// category of transport error and are also reported separately.
type ErrorBreakdown struct {
	TransportErrors int `json:"transportErrors"`
	Timeouts        int `json:"timeouts"`
	DNS             int `json:"dns"`
	Connect         int `json:"connect"`
	TLS             int `json:"tls"`
	Read            int `json:"read"`
	Other           int `json:"other"`
}

// PerSecondBucket counts finished attempts by completion second offset.
type PerSecondBucket struct {
	Second          int `json:"second"`
	Finished        int `json:"finished"`
	Success         int `json:"success"`
	HTTPErrors      int `json:"httpErrors"`
	TransportErrors int `json:"transportErrors"`
	Truncated       int `json:"truncated"`
}

// HistogramBucket counts response samples by upper latency bound.
// UpperBoundMs is null for the overflow bucket.
type HistogramBucket struct {
	UpperBoundMs *float64 `json:"upperBoundMs"`
	Count        int      `json:"count"`
}

// TraceSummary aggregates optional network phase timings. Phases that did
// not occur (for example reused keep-alive connections or plain HTTP TLS) have
// Samples == 0 and null statistics.
type TraceSummary struct {
	DNS     LatencyStats `json:"dns"`
	Connect LatencyStats `json:"connect"`
	TLS     LatencyStats `json:"tls"`
	TTFB    LatencyStats `json:"ttfb"`
}

// Summary is the complete metrics contract for a run.
type Summary struct {
	Counts             Progress          `json:"counts"`
	LatencyMs          LatencyStats      `json:"latencyMs"`
	FullBodyLatencyMs  LatencyStats      `json:"fullBodyLatencyMs"`
	TruncatedLatencyMs LatencyStats      `json:"truncatedLatencyMs"`
	Throughput         Throughput        `json:"throughput"`
	StatusCounts       map[string]int    `json:"statusCounts"`
	Errors             ErrorBreakdown    `json:"errors"`
	PerSecond          []PerSecondBucket `json:"perSecond"`
	Histogram          []HistogramBucket `json:"histogram"`
	Trace              TraceSummary      `json:"trace"`
}

// Snapshot is the API/SSE representation of a run at a point in time.
type Snapshot struct {
	RunID      string     `json:"runId"`
	Status     Status     `json:"status"`
	Reason     string     `json:"reason,omitempty"`
	Config     Config     `json:"config"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	ElapsedMs  int64      `json:"elapsedMs"`
	Progress   Progress   `json:"progress"`
	Result     *Summary   `json:"result,omitempty"`
}

type attemptEvent struct {
	started bool
	outcome Outcome
	status  int
	latency time.Duration
	at      time.Time
	errKind string
	trace   traceTimes
}
