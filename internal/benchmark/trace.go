package benchmark

import (
	"crypto/tls"
	"net/http/httptrace"
	"sync"
	"time"
)

type traceTimes struct {
	dns        time.Duration
	connect    time.Duration
	tls        time.Duration
	ttfb       time.Duration
	hasDNS     bool
	hasConnect bool
	hasTLS     bool
	hasTTFB    bool
}

// traceRecorder collects optional network phase timings for one attempt.
// httptrace callbacks can run concurrently and may fire multiple times
// (for example multiple connect attempts), so every update is guarded.
type traceRecorder struct {
	mu    sync.Mutex
	start time.Time

	dnsStart, dnsDone               time.Time
	hasDNSStart, hasDNSDone         bool
	connectStart, connectDone       time.Time
	hasConnectStart, hasConnectDone bool
	tlsStart, tlsDone               time.Time
	hasTLSStart, hasTLSDone         bool
	firstByte                       time.Time
	hasFirstByte                    bool
}

func newTraceRecorder(start time.Time) *traceRecorder {
	return &traceRecorder{start: start}
}

func (r *traceRecorder) ClientTrace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		DNSStart:             func(httptrace.DNSStartInfo) { r.recordDNSStart(time.Now()) },
		DNSDone:              func(info httptrace.DNSDoneInfo) { r.recordDNSDone(time.Now(), info.Err) },
		ConnectStart:         func(string, string) { r.recordConnectStart(time.Now()) },
		ConnectDone:          func(_, _ string, err error) { r.recordConnectDone(time.Now(), err) },
		TLSHandshakeStart:    func() { r.recordTLSStart(time.Now()) },
		TLSHandshakeDone:     func(_ tls.ConnectionState, err error) { r.recordTLSDone(time.Now(), err) },
		GotFirstResponseByte: func() { r.recordFirstByte(time.Now()) },
	}
}

func (r *traceRecorder) recordDNSStart(at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hasDNSStart || at.Before(r.dnsStart) {
		r.dnsStart = at
		r.hasDNSStart = true
	}
}

func (r *traceRecorder) recordDNSDone(at time.Time, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil || !r.hasDNSDone {
		r.dnsDone = at
		r.hasDNSDone = true
	}
}

func (r *traceRecorder) recordConnectStart(at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hasConnectStart || at.Before(r.connectStart) {
		r.connectStart = at
		r.hasConnectStart = true
	}
}

func (r *traceRecorder) recordConnectDone(at time.Time, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil || !r.hasConnectDone {
		r.connectDone = at
		r.hasConnectDone = true
	}
}

func (r *traceRecorder) recordTLSStart(at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hasTLSStart || at.Before(r.tlsStart) {
		r.tlsStart = at
		r.hasTLSStart = true
	}
}

func (r *traceRecorder) recordTLSDone(at time.Time, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil || !r.hasTLSDone {
		r.tlsDone = at
		r.hasTLSDone = true
	}
}

func (r *traceRecorder) recordFirstByte(at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hasFirstByte || at.Before(r.firstByte) {
		r.firstByte = at
		r.hasFirstByte = true
	}
}

func (r *traceRecorder) result() traceTimes {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out traceTimes
	if r.hasDNSStart && r.hasDNSDone && !r.dnsDone.Before(r.dnsStart) {
		out.dns = r.dnsDone.Sub(r.dnsStart)
		out.hasDNS = true
	}
	if r.hasConnectStart && r.hasConnectDone && !r.connectDone.Before(r.connectStart) {
		out.connect = r.connectDone.Sub(r.connectStart)
		out.hasConnect = true
	}
	if r.hasTLSStart && r.hasTLSDone && !r.tlsDone.Before(r.tlsStart) {
		out.tls = r.tlsDone.Sub(r.tlsStart)
		out.hasTLS = true
	}
	if r.hasFirstByte && !r.firstByte.Before(r.start) {
		out.ttfb = r.firstByte.Sub(r.start)
		out.hasTTFB = true
	}
	return out
}
