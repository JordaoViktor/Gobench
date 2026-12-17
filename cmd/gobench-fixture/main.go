package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	"gobench/internal/fixtures"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "listen address")
	flag.Parse()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           fixtures.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("fixture server listening", "addr", *addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("fixture server failed", "err", err)
		os.Exit(1)
	}
}
