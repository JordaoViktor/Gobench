package api

import (
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Config configures the local API server.
type Config struct {
	Manager        *Manager
	AllowedOrigins []string
	AllowedHosts   []string
	Metrics        *Metrics
	Logger         *slog.Logger
}

type Server struct {
	manager        *Manager
	allowedOrigins map[string]struct{}
	allowedHosts   map[string]struct{}
	metrics        *Metrics
	logger         *slog.Logger
	handler        http.Handler
}

// NewServer builds the HTTP handler with host/origin policy middleware.
func NewServer(cfg Config) (*Server, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	origins := make(map[string]struct{}, len(cfg.AllowedOrigins))
	for _, raw := range cfg.AllowedOrigins {
		norm, err := normalizeOrigin(raw)
		if err != nil {
			return nil, err
		}
		origins[norm] = struct{}{}
	}
	hosts := make(map[string]struct{}, len(cfg.AllowedHosts))
	for _, raw := range cfg.AllowedHosts {
		h := strings.ToLower(strings.TrimSpace(raw))
		if h != "" {
			hosts[h] = struct{}{}
		}
	}
	s := &Server{
		manager:        cfg.Manager,
		allowedOrigins: origins,
		allowedHosts:   hosts,
		metrics:        cfg.Metrics,
		logger:         cfg.Logger,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("POST /api/v1/runs", s.handleStartRun)
	mux.HandleFunc("GET /api/v1/runs/{id}", s.handleGetRun)
	mux.HandleFunc("GET /api/v1/runs/{id}/events", s.handleRunEvents)
	mux.HandleFunc("POST /api/v1/runs/{id}/cancel", s.handleCancelRun)
	mux.HandleFunc("GET /api/v1/runs/{id}/compare", s.handleCompare)
	mux.HandleFunc("GET /api/v1/history", s.handleHistory)
	if cfg.Metrics != nil {
		mux.Handle("GET /metrics", cfg.Metrics.Handler())
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "route not found", nil)
	})
	s.handler = s.middleware(mux)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")

		if !s.hostAllowed(r.Host) {
			writeError(w, http.StatusForbidden, "host_not_allowed", "Host is not allowed", nil)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			norm, err := normalizeOrigin(origin)
			if err != nil {
				writeError(w, http.StatusForbidden, "origin_not_allowed", "Origin is not allowed", nil)
				return
			}
			if _, ok := s.allowedOrigins[norm]; !ok {
				writeError(w, http.StatusForbidden, "origin_not_allowed", "Origin is not allowed", nil)
				return
			}
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		defer func() {
			if panicValue := recover(); panicValue != nil {
				s.logger.Error("panic in handler", "err", panicValue)
				if !rec.wroteHeader {
					writeError(w, http.StatusInternalServerError, "internal_error", "internal server error", nil)
				}
			}
			elapsed := time.Since(start)
			if s.metrics != nil {
				s.metrics.ObserveHTTPRequest(r.Method, r.Pattern, rec.status, elapsed)
			}
			if r.URL.Path != "/metrics" {
				s.logger.Info("http request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration_ms", elapsed.Milliseconds())
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wroteHeader = true
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap allows http.ResponseController to access the underlying writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (s *Server) hostAllowed(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	} else {
		host = strings.Trim(hostport, "[]")
	}
	host = strings.ToLower(host)
	_, ok := s.allowedHosts[host]
	return ok
}

func normalizeOrigin(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", &url.Error{Op: "parse", URL: raw, Err: errNoOrigin}
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", &url.Error{Op: "parse", URL: raw, Err: errNoOrigin}
	}
	port := u.Port()
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port, nil
}

type originError string

func (e originError) Error() string { return string(e) }

const errNoOrigin = originError("invalid origin")
