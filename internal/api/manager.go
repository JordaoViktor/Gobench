package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"sync"
	"time"

	"gobench/internal/benchmark"
	"gobench/internal/target"
)

const (
	maxCachedRuns = 10
	runCacheTTL   = 30 * time.Minute
)

var ErrActiveRun = errors.New("a benchmark run is already active")

// RunHistory is the optional persistence backend for terminal runs.
type RunHistory interface {
	Save(snapshot benchmark.Snapshot) error
	Get(id string) (benchmark.Snapshot, bool, error)
	List(limit int) ([]benchmark.Snapshot, error)
}

// RunObserver receives run lifecycle events for optional self-monitoring.
type RunObserver interface {
	RunStarted()
	RunTerminal(snapshot benchmark.Snapshot)
}

type Manager struct {
	policy   *target.Policy
	history  RunHistory
	observer RunObserver
	logger   *slog.Logger
	mu       sync.Mutex
	active   *runState
	runs     map[string]*runState
	order    []string
	now      func() time.Time
}

type runState struct {
	mu         sync.Mutex
	id         string
	cfg        benchmark.Config
	status     benchmark.Status
	reason     string
	startedAt  time.Time
	finishedAt *time.Time
	elapsedMs  int64
	progress   benchmark.Progress
	result     *benchmark.Summary
	notify     chan struct{}
	cancel     context.CancelFunc
	done       bool
	expiresAt  time.Time
}

func NewManager(policy *target.Policy) *Manager {
	return &Manager{
		policy: policy,
		logger: slog.Default(),
		runs:   make(map[string]*runState),
		now:    time.Now,
	}
}

// WithHistory attaches optional local history persistence.
func (m *Manager) WithHistory(history RunHistory) *Manager {
	m.history = history
	return m
}

// WithLogger sets the structured logger used for background errors.
func (m *Manager) WithLogger(logger *slog.Logger) *Manager {
	if logger != nil {
		m.logger = logger
	}
	return m
}

// WithObserver attaches optional run lifecycle metrics/observability.
func (m *Manager) WithObserver(observer RunObserver) *Manager {
	m.observer = observer
	return m
}

func (m *Manager) Start(cfg benchmark.Config) (benchmark.Snapshot, error) {
	if err := benchmark.ValidateWithPolicy(cfg, m.policy); err != nil {
		return benchmark.Snapshot{}, err
	}

	m.mu.Lock()
	m.cleanupLocked()
	if m.active != nil {
		m.mu.Unlock()
		return benchmark.Snapshot{}, ErrActiveRun
	}
	id, err := newRunID()
	if err != nil {
		m.mu.Unlock()
		return benchmark.Snapshot{}, err
	}
	for m.runs[id] != nil {
		id, err = newRunID()
		if err != nil {
			m.mu.Unlock()
			return benchmark.Snapshot{}, err
		}
	}
	startedAt := m.now().UTC()
	runCtx, cancel := context.WithCancel(context.Background())
	run := &runState{
		id:        id,
		cfg:       cfg,
		status:    benchmark.StatusRunning,
		startedAt: startedAt,
		progress: benchmark.Progress{
			Requested: cfg.Requests,
			Unstarted: cfg.Requests,
		},
		notify: make(chan struct{}),
		cancel: cancel,
	}
	m.active = run
	m.runs[id] = run
	m.order = append(m.order, id)
	m.mu.Unlock()

	snap, _ := run.snapshotAndSubscribe()
	if m.observer != nil {
		m.observer.RunStarted()
	}
	go m.execute(run, cfg, runCtx)
	return snap, nil
}

func (m *Manager) execute(run *runState, cfg benchmark.Config, ctx context.Context) {
	defer run.cancel()
	final, err := benchmark.Run(ctx, cfg, m.policy, benchmark.Options{
		OnProgress: func(s benchmark.Snapshot) {
			m.applySnapshot(run, s)
		},
	})
	if err != nil {
		m.markFailed(run, err)
		return
	}
	m.applySnapshot(run, final)
}

func (m *Manager) applySnapshot(run *runState, s benchmark.Snapshot) {
	terminal := s.Status != benchmark.StatusRunning
	if terminal {
		run.mu.Lock()
		alreadyDone := run.done
		run.mu.Unlock()
		if !alreadyDone {
			stored := s
			stored.RunID = run.id
			if m.history != nil {
				if err := m.history.Save(stored); err != nil {
					m.logger.Error("failed to persist run history", "run_id", run.id, "err", err)
				}
			}
			if m.observer != nil {
				m.observer.RunTerminal(stored)
			}
		}
	}
	run.update(func() {
		run.status = s.Status
		run.reason = s.Reason
		run.elapsedMs = s.ElapsedMs
		run.progress = s.Progress
		if s.StartedAt != (time.Time{}) {
			run.startedAt = s.StartedAt
		}
		if s.FinishedAt != nil {
			ft := *s.FinishedAt
			run.finishedAt = &ft
		}
		if s.Result != nil {
			run.result = s.Result
		}
		if terminal {
			run.done = true
			run.expiresAt = m.now().Add(runCacheTTL)
		}
	})
	if terminal {
		m.clearActive(run)
	}
}

func (m *Manager) markFailed(run *runState, err error) {
	_ = err
	now := m.now().UTC()
	becameDone := false
	run.update(func() {
		if run.done {
			return
		}
		run.status = benchmark.StatusFailed
		run.reason = "engine_error"
		run.finishedAt = &now
		run.elapsedMs = now.Sub(run.startedAt).Milliseconds()
		run.done = true
		run.expiresAt = now.Add(runCacheTTL)
		becameDone = true
	})
	m.clearActive(run)
	if becameDone {
		snap := run.Snapshot()
		if m.history != nil {
			if err := m.history.Save(snap); err != nil {
				m.logger.Error("failed to persist run history", "run_id", run.id, "err", err)
			}
		}
		if m.observer != nil {
			m.observer.RunTerminal(snap)
		}
	}
}

func (m *Manager) clearActive(run *runState) {
	m.mu.Lock()
	if m.active == run {
		m.active = nil
	}
	m.evictLocked()
	m.mu.Unlock()
}

func (m *Manager) Get(id string) (*runState, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	run, ok := m.runs[id]
	if !ok {
		return nil, false
	}
	return run, true
}

// Lookup returns a snapshot from in-memory cache or optional history.
func (m *Manager) Lookup(id string) (benchmark.Snapshot, bool) {
	if run, ok := m.Get(id); ok {
		return run.Snapshot(), true
	}
	if m.history == nil {
		return benchmark.Snapshot{}, false
	}
	snap, ok, err := m.history.Get(id)
	if err != nil {
		m.logger.Error("failed to read run history", "run_id", id, "err", err)
		return benchmark.Snapshot{}, false
	}
	return snap, ok
}

// History lists recent terminal runs from optional history persistence.
func (m *Manager) History(limit int) ([]benchmark.Snapshot, error) {
	if m.history == nil {
		return []benchmark.Snapshot{}, nil
	}
	return m.history.List(limit)
}

// Cancel requests cancellation of a run. It is idempotent.
func (m *Manager) Cancel(id string) (benchmark.Snapshot, bool) {
	run, ok := m.Get(id)
	if !ok {
		return benchmark.Snapshot{}, false
	}
	snap, _ := run.snapshotAndSubscribe()
	if snap.Status != benchmark.StatusRunning {
		return snap, true
	}
	run.cancel()
	snap, _ = run.snapshotAndSubscribe()
	return snap, true
}

func (m *Manager) cleanupLocked() {
	now := m.now()
	for id, run := range m.runs {
		if run == m.active {
			continue
		}
		run.mu.Lock()
		expired := run.done && !run.expiresAt.IsZero() && now.After(run.expiresAt)
		run.mu.Unlock()
		if expired {
			delete(m.runs, id)
			m.order = removeID(m.order, id)
		}
	}
}

func (m *Manager) evictLocked() {
	for len(m.runs) > maxCachedRuns {
		var oldestID string
		var oldestExpiry time.Time
		for _, id := range m.order {
			run := m.runs[id]
			if run == nil || run == m.active {
				continue
			}
			run.mu.Lock()
			done := run.done
			expiry := run.expiresAt
			run.mu.Unlock()
			if !done {
				continue
			}
			if oldestID == "" || expiry.Before(oldestExpiry) {
				oldestID = id
				oldestExpiry = expiry
			}
		}
		if oldestID == "" {
			return
		}
		delete(m.runs, oldestID)
		m.order = removeID(m.order, oldestID)
	}
}

func removeID(ids []string, id string) []string {
	out := ids[:0]
	for _, v := range ids {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

func newRunID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func (r *runState) update(fn func()) {
	r.mu.Lock()
	fn()
	if r.notify != nil {
		close(r.notify)
	}
	r.notify = make(chan struct{})
	r.mu.Unlock()
}

func (r *runState) snapshotAndSubscribe() (benchmark.Snapshot, <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshotLocked(), r.notify
}

func (r *runState) Snapshot() benchmark.Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshotLocked()
}

func (r *runState) snapshotLocked() benchmark.Snapshot {
	return benchmark.Snapshot{
		RunID:      r.id,
		Status:     r.status,
		Reason:     r.reason,
		Config:     r.cfg,
		StartedAt:  r.startedAt,
		FinishedAt: r.finishedAt,
		ElapsedMs:  r.elapsedMs,
		Progress:   r.progress,
		Result:     r.result,
	}
}
