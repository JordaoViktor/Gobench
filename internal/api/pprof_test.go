package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestIsLoopbackListenAddr(t *testing.T) {
	valid := []string{"127.0.0.1:6060", "localhost:6060", "[::1]:6060", "127.0.0.1:0"}
	for _, addr := range valid {
		if !IsLoopbackListenAddr(addr) {
			t.Errorf("IsLoopbackListenAddr(%q) = false, want true", addr)
		}
	}
	invalid := []string{"0.0.0.0:6060", ":6060", "192.168.1.10:6060", "[::]:6060", "example.com:6060", "bad"}
	for _, addr := range invalid {
		if IsLoopbackListenAddr(addr) {
			t.Errorf("IsLoopbackListenAddr(%q) = true, want false", addr)
		}
	}
}

func TestStartPprofLoopbackOnly(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := StartPprof("0.0.0.0:6060", logger); err == nil {
		t.Fatal("wildcard pprof listener must be rejected")
	}
	srv, err := StartPprof("127.0.0.1:0", logger)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get("http://" + srv.Addr() + "/debug/pprof/goroutine?debug=1")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "goroutine") {
		t.Fatal("expected goroutine profile output")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}
