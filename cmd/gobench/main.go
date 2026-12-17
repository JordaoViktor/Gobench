package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gobench/internal/benchmark"
	"gobench/internal/target"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	defaults := benchmark.DefaultConfig()
	fs := flag.NewFlagSet("gobench", flag.ContinueOnError)
	fs.SetOutput(stderr)
	urlFlag := fs.String("url", "", "target HTTP(S) URL (authorized endpoints only)")
	requests := fs.Int("requests", defaults.Requests, "number of requests (1-1000)")
	concurrency := fs.Int("concurrency", defaults.Concurrency, "simultaneous workers (1-20)")
	timeout := fs.Duration("timeout", time.Duration(defaults.TimeoutMs)*time.Millisecond, "per-request timeout (1s-15s)")
	maxRPS := fs.Int("max-rps", defaults.MaxRPS, "global maximum request starts per second (1-50)")
	authorized := fs.Bool("authorized", false, "confirm you own or are authorized to test the endpoint")
	format := fs.String("format", "text", "output format: text or json")
	allowLocal := fs.Bool("allow-local", false, "enable local development mode for configured fixture origins")
	localOrigins := fs.String("local-origins", "", "comma-separated exact local fixture origins (scheme://host:port)")
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: gobench --url <url> --authorized [options]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, "unexpected positional arguments")
		return 2
	}
	if *format != "text" && *format != "json" {
		_, _ = fmt.Fprintln(stderr, "invalid --format: must be text or json")
		return 2
	}

	cfg := benchmark.Config{
		URL:         strings.TrimSpace(*urlFlag),
		Method:      "GET",
		Requests:    *requests,
		Concurrency: *concurrency,
		TimeoutMs:   int(*timeout / time.Millisecond),
		MaxRPS:      *maxRPS,
		Authorized:  *authorized,
	}

	envAllowLocal, _ := strconv.ParseBool(os.Getenv("GOBENCH_ALLOW_LOCAL"))
	useLocal := *allowLocal || envAllowLocal
	originsRaw := *localOrigins
	if originsRaw == "" {
		originsRaw = os.Getenv("GOBENCH_LOCAL_ORIGINS")
	}
	policy, err := target.PolicyFromEnv(useLocal, originsRaw)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "configuration error:", err)
		return 2
	}
	if err := benchmark.ValidateWithPolicy(cfg, policy); err != nil {
		if *format == "json" {
			writeJSON(stdout, map[string]any{"error": errorPayload(err)})
		} else {
			_, _ = fmt.Fprintln(stderr, "invalid configuration:", err)
		}
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	lastProgress := -1
	snapshot, err := benchmark.Run(ctx, cfg, policy, benchmark.Options{
		OnProgress: func(s benchmark.Snapshot) {
			if *format == "json" {
				return
			}
			if s.Status == benchmark.StatusRunning && s.Progress.Finished != lastProgress {
				lastProgress = s.Progress.Finished
				_, _ = fmt.Fprintf(stderr, "\rprogress: %d/%d finished", s.Progress.Finished, s.Progress.Requested)
			}
		},
	})
	if *format == "text" && lastProgress >= 0 {
		_, _ = fmt.Fprintln(stderr)
	}
	if err != nil {
		if *format == "json" {
			writeJSON(stdout, map[string]any{"error": errorPayload(err)})
		} else {
			_, _ = fmt.Fprintln(stderr, "engine error:", err)
		}
		return 1
	}

	if *format == "json" {
		writeJSON(stdout, snapshot)
	} else {
		printHuman(stdout, snapshot)
	}

	switch snapshot.Status {
	case benchmark.StatusCanceled:
		return 130
	case benchmark.StatusFailed:
		return 1
	default:
		return 0
	}
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func errorPayload(err error) map[string]any {
	var ve *benchmark.ValidationError
	if errors.As(err, &ve) {
		return map[string]any{"code": "invalid_request", "message": ve.Error(), "fields": ve.Fields}
	}
	return map[string]any{"code": "engine_error", "message": err.Error()}
}

func printHuman(w io.Writer, s benchmark.Snapshot) {
	_, _ = fmt.Fprintf(w, "GoBench run result: %s\n", s.Status)
	if s.Reason != "" {
		_, _ = fmt.Fprintf(w, "Reason: %s\n", s.Reason)
	}
	_, _ = fmt.Fprintf(w, "Target: %s %s\n", s.Config.Method, s.Config.URL)
	_, _ = fmt.Fprintf(w, "Configuration: requests=%d concurrency=%d timeoutMs=%d maxRps=%d\n",
		s.Config.Requests, s.Config.Concurrency, s.Config.TimeoutMs, s.Config.MaxRPS)
	_, _ = fmt.Fprintf(w, "Elapsed: %.2fs\n", float64(s.ElapsedMs)/1000)
	if s.Result == nil {
		return
	}
	r := s.Result
	_, _ = fmt.Fprintln(w, "\nAttempts:")
	_, _ = fmt.Fprintf(w, "  requested=%d started=%d finished=%d success=%d httpErrors=%d transportErrors=%d truncated=%d canceled=%d unstarted=%d\n",
		r.Counts.Requested, r.Counts.Started, r.Counts.Finished, r.Counts.Success,
		r.Counts.HTTPErrors, r.Counts.TransportErrors, r.Counts.Truncated, r.Counts.Canceled, r.Counts.Unstarted)
	_, _ = fmt.Fprintln(w, "\nLatency (ms, completed response samples):")
	printLatency(w, "  all", r.LatencyMs)
	printLatency(w, "  full body", r.FullBodyLatencyMs)
	printLatency(w, "  truncated body", r.TruncatedLatencyMs)
	_, _ = fmt.Fprintln(w, "\nThroughput:")
	_, _ = fmt.Fprintf(w, "  finished=%.2f req/s success=%.2f req/s successRate=%s measured=%.3fs (denominator=%d finished)\n",
		ptrOr(r.Throughput.FinishedPerSecond), ptrOr(r.Throughput.SuccessPerSecond),
		fmtPct(r.Throughput.SuccessRatePercent), r.Throughput.MeasuredSeconds, r.Throughput.Finished)
	_, _ = fmt.Fprintln(w, "\nHTTP status counts:")
	if len(r.StatusCounts) == 0 {
		_, _ = fmt.Fprintln(w, "  none")
	}
	for _, code := range sortedKeys(r.StatusCounts) {
		_, _ = fmt.Fprintf(w, "  %s: %d\n", code, r.StatusCounts[code])
	}
	_, _ = fmt.Fprintln(w, "\nErrors:")
	_, _ = fmt.Fprintf(w, "  transport=%d timeouts=%d dns=%d connect=%d tls=%d read=%d other=%d\n",
		r.Errors.TransportErrors, r.Errors.Timeouts, r.Errors.DNS, r.Errors.Connect, r.Errors.TLS, r.Errors.Read, r.Errors.Other)
	_, _ = fmt.Fprintln(w, "\nNetwork phases (ms, optional; reused connections skip phases):")
	printLatency(w, "  dns", r.Trace.DNS)
	printLatency(w, "  connect", r.Trace.Connect)
	printLatency(w, "  tls", r.Trace.TLS)
	printLatency(w, "  ttfb", r.Trace.TTFB)
	_, _ = fmt.Fprintln(w, "\nNotes: results are observed client-side from this machine; requests may still have effects on the target. Timeout and transport failures are excluded from latency percentiles.")
}

func printLatency(w io.Writer, label string, l benchmark.LatencyStats) {
	_, _ = fmt.Fprintf(w, "%s: samples=%d min=%s p50=%s p95=%s p99=%s max=%s mean=%s\n",
		label, l.Samples, fmtMs(l.MinMs), fmtMs(l.P50Ms), fmtMs(l.P95Ms), fmtMs(l.P99Ms), fmtMs(l.MaxMs), fmtMs(l.MeanMs))
}

func fmtMs(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", *v)
}

func fmtPct(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", *v)
}

func ptrOr(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
