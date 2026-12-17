package benchmark

import (
	"math"
	"sort"
	"time"
)

var histogramBoundsMs = []float64{1, 2, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000}

type aggregator struct {
	requested    int
	counts       Progress
	latencies    []time.Duration
	fullBody     []time.Duration
	truncated    []time.Duration
	statusCodes  map[string]int
	errs         ErrorBreakdown
	histogram    []int
	perSecond    map[int]*PerSecondBucket
	startedAt    time.Time
	traceDNS     []time.Duration
	traceConnect []time.Duration
	traceTLS     []time.Duration
	traceTTFB    []time.Duration
}

func newAggregator(requested int, startedAt time.Time) *aggregator {
	return &aggregator{
		requested:   requested,
		counts:      Progress{Requested: requested},
		statusCodes: make(map[string]int),
		histogram:   make([]int, len(histogramBoundsMs)+1),
		perSecond:   make(map[int]*PerSecondBucket),
		startedAt:   startedAt,
	}
}

func (a *aggregator) add(ev attemptEvent) {
	if ev.started {
		a.counts.Started++
		return
	}
	if ev.trace.hasDNS {
		a.traceDNS = append(a.traceDNS, ev.trace.dns)
	}
	if ev.trace.hasConnect {
		a.traceConnect = append(a.traceConnect, ev.trace.connect)
	}
	if ev.trace.hasTLS {
		a.traceTLS = append(a.traceTLS, ev.trace.tls)
	}
	if ev.trace.hasTTFB {
		a.traceTTFB = append(a.traceTTFB, ev.trace.ttfb)
	}
	a.counts.Finished++
	switch ev.outcome {
	case OutcomeSuccess:
		a.counts.Success++
	case OutcomeHTTPError:
		a.counts.HTTPErrors++
	case OutcomeTransportError:
		a.counts.TransportErrors++
	case OutcomeTruncated:
		a.counts.Truncated++
	case OutcomeCanceled:
		a.counts.Canceled++
		a.counts.Finished--
		a.counts.Unstarted = a.requested - a.counts.Started
		return
	}
	a.counts.Unstarted = a.requested - a.counts.Started

	if ev.outcome == OutcomeTransportError {
		a.errs.TransportErrors++
		switch ev.errKind {
		case "timeout":
			a.errs.Timeouts++
		case "dns":
			a.errs.DNS++
		case "connect":
			a.errs.Connect++
		case "tls":
			a.errs.TLS++
		case "read":
			a.errs.Read++
		default:
			a.errs.Other++
		}
	}

	if ev.status > 0 {
		a.statusCodes[statusKey(ev.status)]++
	}

	if ev.outcome == OutcomeSuccess || ev.outcome == OutcomeHTTPError || ev.outcome == OutcomeTruncated {
		a.latencies = append(a.latencies, ev.latency)
		bucket := latencyBucketIndex(ev.latency)
		a.histogram[bucket]++
		if ev.outcome == OutcomeTruncated {
			a.truncated = append(a.truncated, ev.latency)
		} else {
			a.fullBody = append(a.fullBody, ev.latency)
		}
		bucketSecond := int(ev.at.Sub(a.startedAt) / time.Second)
		if bucketSecond < 0 {
			bucketSecond = 0
		}
		b, ok := a.perSecond[bucketSecond]
		if !ok {
			b = &PerSecondBucket{Second: bucketSecond}
			a.perSecond[bucketSecond] = b
		}
		b.Finished++
		switch ev.outcome {
		case OutcomeSuccess:
			b.Success++
		case OutcomeHTTPError:
			b.HTTPErrors++
		case OutcomeTruncated:
			b.Truncated++
		}
	} else if ev.outcome == OutcomeTransportError {
		bucketSecond := int(ev.at.Sub(a.startedAt) / time.Second)
		if bucketSecond < 0 {
			bucketSecond = 0
		}
		b, ok := a.perSecond[bucketSecond]
		if !ok {
			b = &PerSecondBucket{Second: bucketSecond}
			a.perSecond[bucketSecond] = b
		}
		b.Finished++
		b.TransportErrors++
	}
}

func (a *aggregator) progress() Progress {
	p := a.counts
	p.Unstarted = a.requested - p.Started
	if p.Unstarted < 0 {
		p.Unstarted = 0
	}
	return p
}

func (a *aggregator) summary(now time.Time) Summary {
	elapsed := now.Sub(a.startedAt)
	if elapsed < 0 {
		elapsed = 0
	}
	seconds := elapsed.Seconds()
	tp := Throughput{
		MeasuredSeconds: seconds,
		Finished:        a.counts.Finished,
	}
	if seconds > 0 {
		rps := float64(a.counts.Finished) / seconds
		tp.FinishedPerSecond = &rps
		srps := float64(a.counts.Success) / seconds
		tp.SuccessPerSecond = &srps
	}
	if a.counts.Finished > 0 {
		rate := float64(a.counts.Success) / float64(a.counts.Finished) * 100
		tp.SuccessRatePercent = &rate
	}

	statuses := make(map[string]int, len(a.statusCodes))
	for k, v := range a.statusCodes {
		statuses[k] = v
	}

	return Summary{
		Counts:             a.progress(),
		LatencyMs:          summarizeDurations(a.latencies),
		FullBodyLatencyMs:  summarizeDurations(a.fullBody),
		TruncatedLatencyMs: summarizeDurations(a.truncated),
		Throughput:         tp,
		StatusCounts:       statuses,
		Errors:             a.errs,
		PerSecond:          a.perSecondBuckets(),
		Histogram:          a.histogramBuckets(),
		Trace: TraceSummary{
			DNS:     summarizeDurations(a.traceDNS),
			Connect: summarizeDurations(a.traceConnect),
			TLS:     summarizeDurations(a.traceTLS),
			TTFB:    summarizeDurations(a.traceTTFB),
		},
	}
}

func (a *aggregator) perSecondBuckets() []PerSecondBucket {
	if len(a.perSecond) == 0 {
		return []PerSecondBucket{}
	}
	maxSecond := 0
	for s := range a.perSecond {
		if s > maxSecond {
			maxSecond = s
		}
	}
	out := make([]PerSecondBucket, 0, maxSecond+1)
	for s := 0; s <= maxSecond; s++ {
		if b, ok := a.perSecond[s]; ok {
			out = append(out, *b)
		} else {
			out = append(out, PerSecondBucket{Second: s})
		}
	}
	return out
}

func (a *aggregator) histogramBuckets() []HistogramBucket {
	out := make([]HistogramBucket, 0, len(histogramBoundsMs)+1)
	for i, upper := range histogramBoundsMs {
		u := upper
		out = append(out, HistogramBucket{UpperBoundMs: &u, Count: a.histogram[i]})
	}
	out = append(out, HistogramBucket{UpperBoundMs: nil, Count: a.histogram[len(histogramBoundsMs)]})
	return out
}

func latencyBucketIndex(d time.Duration) int {
	ms := float64(d) / float64(time.Millisecond)
	for i, bound := range histogramBoundsMs {
		if ms <= bound {
			return i
		}
	}
	return len(histogramBoundsMs)
}

func statusKey(code int) string {
	return itoa(code)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func summarizeDurations(samples []time.Duration) LatencyStats {
	if len(samples) == 0 {
		return LatencyStats{Samples: 0}
	}
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var sum time.Duration
	for _, d := range sorted {
		sum += d
	}
	minMs := toMs(sorted[0])
	maxMs := toMs(sorted[len(sorted)-1])
	meanMs := toMs(sum / time.Duration(len(sorted)))
	p50 := toMs(percentile(sorted, 0.50))
	p95 := toMs(percentile(sorted, 0.95))
	p99 := toMs(percentile(sorted, 0.99))
	return LatencyStats{
		Samples: len(sorted),
		MinMs:   &minMs,
		MaxMs:   &maxMs,
		MeanMs:  &meanMs,
		P50Ms:   &p50,
		P95Ms:   &p95,
		P99Ms:   &p99,
	}
}

// percentile implements nearest-rank on sorted samples with index ceil(p*n)-1.
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func toMs(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}
