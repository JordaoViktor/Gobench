package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gobench/internal/api"
	"gobench/internal/history"
	"gobench/internal/target"
)

const (
	defaultAddr           = "127.0.0.1:8080"
	defaultAllowedOrigins = "http://localhost:3000,http://127.0.0.1:3000,http://localhost:8080,http://127.0.0.1:8080"
	defaultAllowedHosts   = "localhost,127.0.0.1,::1"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	addr := envOr("API_ADDR", defaultAddr)
	allowLocal, _ := strconv.ParseBool(os.Getenv("GOBENCH_ALLOW_LOCAL"))
	policy, err := target.PolicyFromEnv(allowLocal, os.Getenv("GOBENCH_LOCAL_ORIGINS"))
	if err != nil {
		logger.Error("invalid target policy", "err", err)
		os.Exit(1)
	}
	manager := api.NewManager(policy).WithLogger(logger)
	var metrics *api.Metrics
	if enabled, _ := strconv.ParseBool(os.Getenv("GOBENCH_METRICS_ENABLED")); enabled {
		metrics = api.NewMetrics()
		manager.WithObserver(metrics)
	}
	dbPath := envOr("GOBENCH_DB_PATH", "gobench-history.db")
	var historyStore *history.Store
	if store, err := history.Open(dbPath); err != nil {
		logger.Warn("run history disabled", "path", dbPath, "err", err)
	} else {
		historyStore = store
		manager.WithHistory(store)
		logger.Info("run history enabled", "path", dbPath)
	}
	server, err := api.NewServer(api.Config{
		Manager:        manager,
		AllowedOrigins: splitList(envOr("GOBENCH_ALLOWED_ORIGINS", defaultAllowedOrigins)),
		AllowedHosts:   splitList(envOr("GOBENCH_ALLOWED_HOSTS", defaultAllowedHosts)),
		Metrics:        metrics,
		Logger:         logger,
	})
	if err != nil {
		logger.Error("invalid server configuration", "err", err)
		os.Exit(1)
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		// No WriteTimeout so SSE streams can stay open; SSE handlers set write deadlines.
		IdleTimeout: 60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Error("failed to listen", "addr", addr, "err", err)
		os.Exit(1)
	}
	logger.Info("gobench API listening", "addr", listener.Addr().String(), "local_dev_mode", allowLocal, "metrics_enabled", metrics != nil)

	var pprofServer *api.PprofServer
	if pprofAddr := strings.TrimSpace(os.Getenv("GOBENCH_PPROF_ADDR")); pprofAddr != "" {
		if p, err := api.StartPprof(pprofAddr, logger); err != nil {
			logger.Error("failed to start pprof server", "err", err)
			os.Exit(1)
		} else {
			pprofServer = p
		}
	}

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil {
			logger.Error("server error", "err", err)
			os.Exit(1)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	if pprofServer != nil {
		_ = pprofServer.Shutdown(shutdownCtx)
	}
	if historyStore != nil {
		_ = historyStore.Close()
	}
	logger.Info("gobench API stopped")
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
