package history

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gobench/internal/benchmark"
)

func sampleSnapshot(id string, started time.Time) benchmark.Snapshot {
	cfg := benchmark.DefaultConfig()
	cfg.URL = "http://127.0.0.1:8081/demo/ok?token=secret#frag"
	cfg.URL = strings.ReplaceAll(cfg.URL, "#frag", "")
	cfg.Authorized = true
	summary := &benchmark.Summary{
		Counts:       benchmark.Progress{Requested: 2, Started: 2, Finished: 2, Success: 2},
		LatencyMs:    benchmark.LatencyStats{Samples: 2},
		Throughput:   benchmark.Throughput{MeasuredSeconds: 1, Finished: 2},
		StatusCounts: map[string]int{"200": 2},
	}
	finished := started.Add(time.Second)
	return benchmark.Snapshot{
		RunID:      id,
		Status:     benchmark.StatusCompleted,
		Config:     cfg,
		StartedAt:  started,
		FinishedAt: &finished,
		ElapsedMs:  1000,
		Progress:   summary.Counts,
		Result:     summary,
	}
}

func TestStoreSaveGetListAndSanitize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := store.Save(sampleSnapshot("run-a", base)); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(sampleSnapshot("run-b", base.Add(time.Minute))); err != nil {
		t.Fatal(err)
	}

	got, ok, err := store.Get("run-a")
	if err != nil || !ok {
		t.Fatalf("Get failed: ok=%v err=%v", ok, err)
	}
	if got.Config.URL != "http://127.0.0.1:8081/demo/ok" {
		t.Fatalf("stored URL not sanitized: %q", got.Config.URL)
	}
	if strings.Contains(got.Config.URL, "secret") {
		t.Fatal("query string leaked into history")
	}

	list, err := store.List(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].RunID != "run-b" || list[1].RunID != "run-a" {
		t.Fatalf("unexpected list order: %+v", list)
	}

	if _, ok, err := store.Get("missing"); err != nil || ok {
		t.Fatalf("missing run: ok=%v err=%v", ok, err)
	}
}

func TestStorePrunesOldRuns(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < maxStoredRuns+5; i++ {
		if err := store.Save(sampleSnapshot(runID(i), base.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatal(err)
		}
	}
	list, err := store.List(200)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != maxStoredRuns {
		t.Fatalf("stored runs = %d, want %d", len(list), maxStoredRuns)
	}
	if _, ok, _ := store.Get(runID(0)); ok {
		t.Fatal("oldest run should have been pruned")
	}
}

func runID(i int) string {
	return "run-" + time.Duration(i).String()
}
