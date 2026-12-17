package benchmark

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"time"

	"gobench/internal/target"
)

// Options controls engine progress reporting.
type Options struct {
	OnProgress func(Snapshot)
}

// Run validates the config, creates a per-run HTTP client and executes the
// benchmark. It always returns a Snapshot describing the actual outcome.
func Run(ctx context.Context, cfg Config, policy *target.Policy, opts Options) (Snapshot, error) {
	if err := ValidateWithPolicy(cfg, policy); err != nil {
		return Snapshot{}, err
	}
	targetURL, err := target.ParseTargetURL(cfg.URL)
	if err != nil {
		return Snapshot{}, err
	}

	startedAt := time.Now().UTC()
	runCtx, cancel := context.WithTimeout(ctx, GlobalDeadline)
	defer cancel()

	client, transport := target.NewClient(policy, targetURL, cfg.Concurrency, cfg.Timeout())
	defer transport.CloseIdleConnections()

	jobs := make(chan int)
	events := make(chan attemptEvent, cfg.Concurrency*2+1)

	var workers sync.WaitGroup
	go produceJobs(runCtx, cfg.Requests, jobs)

	p := newPacer(cfg.MaxRPS)
	for i := 0; i < cfg.Concurrency; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			worker(runCtx, ctx, jobs, events, p, client, cfg, targetURL)
		}()
	}
	go func() {
		workers.Wait()
		close(events)
	}()

	agg := newAggregator(cfg.Requests, startedAt)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	emit := func(snap Snapshot) {
		if opts.OnProgress != nil {
			opts.OnProgress(snap)
		}
	}

	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return finalize(ctx, runCtx, cfg, startedAt, agg, emit), nil
			}
			agg.add(ev)
		case <-ticker.C:
			emit(Snapshot{
				Status:    StatusRunning,
				Config:    cfg,
				StartedAt: startedAt,
				ElapsedMs: time.Since(startedAt).Milliseconds(),
				Progress:  agg.progress(),
			})
		}
	}
}

func finalize(parentCtx, runCtx context.Context, cfg Config, startedAt time.Time, agg *aggregator, emit func(Snapshot)) Snapshot {
	finishedAt := time.Now().UTC()
	status := StatusCompleted
	reason := ""
	if parentCtx.Err() != nil {
		status = StatusCanceled
		reason = "canceled"
	} else if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		status = StatusFailed
		reason = "deadline_exceeded"
	}
	summary := agg.summary(finishedAt)
	snap := Snapshot{
		Status:     status,
		Reason:     reason,
		Config:     cfg,
		StartedAt:  startedAt,
		FinishedAt: &finishedAt,
		ElapsedMs:  finishedAt.Sub(startedAt).Milliseconds(),
		Progress:   summary.Counts,
		Result:     &summary,
	}
	emit(snap)
	return snap
}

func produceJobs(ctx context.Context, requests int, jobs chan<- int) {
	defer close(jobs)
	for i := 0; i < requests; i++ {
		select {
		case jobs <- i:
		case <-ctx.Done():
			return
		}
	}
}

type pacer struct {
	mu       sync.Mutex
	next     time.Time
	interval time.Duration
}

func newPacer(maxRPS int) *pacer {
	interval := time.Second / time.Duration(maxRPS)
	if interval <= 0 {
		interval = time.Nanosecond
	}
	return &pacer{interval: interval}
}

// Wait reserves the next global request start slot and waits for it.
func (p *pacer) Wait(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	now := time.Now()
	if p.next.IsZero() {
		p.next = now
	}
	wait := p.next.Sub(now)
	if wait < 0 {
		wait = 0
	}
	p.next = p.next.Add(p.interval)
	p.mu.Unlock()
	if wait <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func worker(runCtx, parentCtx context.Context, jobs <-chan int, events chan<- attemptEvent, p *pacer, client *http.Client, cfg Config, targetURL *url.URL) {
	for {
		select {
		case <-runCtx.Done():
			return
		case _, ok := <-jobs:
			if !ok {
				return
			}
		}

		if err := p.Wait(runCtx); err != nil {
			return
		}
		if runCtx.Err() != nil {
			return
		}

		select {
		case events <- attemptEvent{started: true}:
		case <-runCtx.Done():
			return
		}

		ev := execute(runCtx, parentCtx, client, cfg, targetURL)
		events <- ev
		if runCtx.Err() != nil {
			return
		}
	}
}

func execute(runCtx, parentCtx context.Context, client *http.Client, cfg Config, targetURL *url.URL) attemptEvent {
	reqCtx, cancel := context.WithTimeout(runCtx, cfg.Timeout())
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL.String(), nil)
	if err != nil {
		return attemptEvent{outcome: OutcomeTransportError, errKind: "other", at: time.Now().UTC()}
	}

	start := time.Now()
	recorder := newTraceRecorder(start)
	req = req.WithContext(httptrace.WithClientTrace(reqCtx, recorder.ClientTrace()))
	withTrace := func(ev attemptEvent) attemptEvent {
		ev.trace = recorder.result()
		return ev
	}

	resp, err := client.Do(req)
	if err != nil {
		at := time.Now().UTC()
		if runCtx.Err() != nil {
			if parentCtx.Err() != nil || errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				return withTrace(attemptEvent{outcome: OutcomeCanceled, at: at})
			}
		}
		return withTrace(attemptEvent{outcome: OutcomeTransportError, latency: time.Since(start), at: at, errKind: classifyError(err)})
	}

	n, readErr := io.Copy(io.Discard, io.LimitReader(resp.Body, MaxBodyBytes+1))
	closeErr := resp.Body.Close()
	latency := time.Since(start)
	at := time.Now().UTC()

	if readErr == nil && closeErr != nil {
		readErr = closeErr
	}
	if readErr != nil {
		if runCtx.Err() != nil && (parentCtx.Err() != nil || errors.Is(runCtx.Err(), context.DeadlineExceeded)) {
			return withTrace(attemptEvent{outcome: OutcomeCanceled, latency: latency, at: at})
		}
		return withTrace(attemptEvent{outcome: OutcomeTransportError, latency: latency, at: at, errKind: classifyError(readErr)})
	}

	if n > MaxBodyBytes {
		return withTrace(attemptEvent{outcome: OutcomeTruncated, status: resp.StatusCode, latency: latency, at: at})
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return withTrace(attemptEvent{outcome: OutcomeSuccess, status: resp.StatusCode, latency: latency, at: at})
	}
	return withTrace(attemptEvent{outcome: OutcomeHTTPError, status: resp.StatusCode, latency: latency, at: at})
}

func classifyError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns"
	}
	var certVerifyErr *tls.CertificateVerificationError
	var unknownAuthErr x509.UnknownAuthorityError
	var hostnameErr x509.HostnameError
	var recordErr tls.RecordHeaderError
	var alertErr tls.AlertError
	if errors.As(err, &certVerifyErr) || errors.As(err, &unknownAuthErr) || errors.As(err, &hostnameErr) ||
		errors.As(err, &recordErr) || errors.As(err, &alertErr) {
		return "tls"
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		switch opErr.Op {
		case "dial":
			return "connect"
		case "read":
			return "read"
		}
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "x509:") || strings.Contains(msg, "tls:"):
		return "tls"
	case strings.Contains(msg, "no such host") || strings.Contains(msg, "lookup "):
		return "dns"
	case strings.Contains(msg, "connection refused") || strings.Contains(msg, "dial tcp"):
		return "connect"
	case strings.Contains(msg, "unexpected eof") || strings.Contains(msg, "connection reset") || strings.Contains(msg, "broken pipe"):
		return "read"
	default:
		return "other"
	}
}
