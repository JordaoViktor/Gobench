package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"time"
)

// IsLoopbackListenAddr reports whether addr is a loopback-only listen address.
// Wildcard, empty host, and non-loopback addresses are rejected.
func IsLoopbackListenAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// PprofServer serves GoBench's own pprof endpoints on a loopback listener.
type PprofServer struct {
	server   *http.Server
	listener net.Listener
	logger   *slog.Logger
}

// StartPprof starts a local-only pprof server. It profiles GoBench itself,
// never the remote target.
func StartPprof(addr string, logger *slog.Logger) (*PprofServer, error) {
	if !IsLoopbackListenAddr(addr) {
		return nil, fmt.Errorf("pprof address %q must be a loopback host:port", addr)
	}
	if logger == nil {
		logger = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	p := &PprofServer{server: srv, listener: listener, logger: logger}
	logger.Info("pprof server listening (GoBench self-profile only)", "addr", listener.Addr().String())
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("pprof server error", "err", err)
		}
	}()
	return p, nil
}

func (p *PprofServer) Addr() string {
	if p == nil || p.listener == nil {
		return ""
	}
	return p.listener.Addr().String()
}

func (p *PprofServer) Shutdown(ctx context.Context) error {
	if p == nil || p.server == nil {
		return nil
	}
	return p.server.Shutdown(ctx)
}
