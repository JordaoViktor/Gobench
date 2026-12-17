package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"gobench/internal/benchmark"
)

// Metrics exposes self-monitoring Prometheus metrics for GoBench itself.
// It never uses run IDs or target URLs as labels.
type Metrics struct {
	registry      *prometheus.Registry
	runsStarted   prometheus.Counter
	runsTerminal  *prometheus.CounterVec
	activeRuns    prometheus.Gauge
	attempts      *prometheus.CounterVec
	runDuration   prometheus.Histogram
	runThroughput prometheus.Histogram
	httpRequests  *prometheus.CounterVec
	httpDuration  *prometheus.HistogramVec
}

func NewMetrics() *Metrics {
	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	m := &Metrics{
		registry: registry,
		runsStarted: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "gobench_runs_started_total",
			Help: "Total benchmark runs started.",
		}),
		runsTerminal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "gobench_runs_terminal_total",
			Help: "Total terminal benchmark runs by status.",
		}, []string{"status"}),
		activeRuns: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "gobench_active_runs",
			Help: "Number of currently active benchmark runs (0 or 1).",
		}),
		attempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "gobench_run_attempts_total",
			Help: "Attempt outcomes counted from terminal benchmark runs.",
		}, []string{"outcome"}),
		runDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "gobench_run_duration_seconds",
			Help:    "Wall duration of terminal benchmark runs in seconds.",
			Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30, 60, 120},
		}),
		runThroughput: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "gobench_run_finished_requests_per_second",
			Help:    "Observed finished requests per second of terminal benchmark runs.",
			Buckets: []float64{0.1, 1, 5, 10, 20, 50, 100, 200, 500, 1000},
		}),
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "gobench_http_requests_total",
			Help: "API HTTP requests by method, normalized route and status.",
		}, []string{"method", "route", "status"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "gobench_http_request_duration_seconds",
			Help:    "API HTTP request duration in seconds.",
			Buckets: []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5},
		}, []string{"method", "route"}),
	}
	registry.MustRegister(
		m.runsStarted,
		m.runsTerminal,
		m.activeRuns,
		m.attempts,
		m.runDuration,
		m.runThroughput,
		m.httpRequests,
		m.httpDuration,
	)
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *Metrics) RunStarted() {
	m.runsStarted.Inc()
	m.activeRuns.Inc()
}

func (m *Metrics) RunTerminal(snapshot benchmark.Snapshot) {
	m.activeRuns.Dec()
	m.runsTerminal.WithLabelValues(string(snapshot.Status)).Inc()
	m.runDuration.Observe(float64(snapshot.ElapsedMs) / 1000)
	c := snapshot.Progress
	m.attempts.WithLabelValues("success").Add(float64(c.Success))
	m.attempts.WithLabelValues("http_error").Add(float64(c.HTTPErrors))
	m.attempts.WithLabelValues("transport_error").Add(float64(c.TransportErrors))
	m.attempts.WithLabelValues("truncated").Add(float64(c.Truncated))
	m.attempts.WithLabelValues("canceled").Add(float64(c.Canceled))
	m.attempts.WithLabelValues("unstarted").Add(float64(c.Unstarted))
	if snapshot.Result != nil && snapshot.Result.Throughput.FinishedPerSecond != nil {
		m.runThroughput.Observe(*snapshot.Result.Throughput.FinishedPerSecond)
	}
}

func (m *Metrics) ObserveHTTPRequest(method, route string, status int, elapsed time.Duration) {
	if route == "" {
		route = "unmatched"
	}
	method = normalizeMethod(method)
	m.httpRequests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.httpDuration.WithLabelValues(method, route).Observe(elapsed.Seconds())
}

func normalizeMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodHead, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}
