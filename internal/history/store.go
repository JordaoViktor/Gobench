package history

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"gobench/internal/benchmark"
)

const maxStoredRuns = 100

// Store persists sanitized terminal run metadata in a local SQLite database.
// Response bodies, headers, credentials and URL query strings are never stored.
type Store struct {
	db *sql.DB
}

// Open opens or creates the SQLite history database at path.
// Use ":memory:" for an ephemeral store (tests).
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("history database path is required")
	}
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, fmt.Errorf("create history directory: %w", err)
			}
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open history database: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("configure history database: %w", err)
	}
	if path != ":memory:" {
		if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("configure history database: %w", err)
		}
	}
	if _, err := db.Exec(`
CREATE TABLE IF NOT EXISTS runs (
  run_id TEXT PRIMARY KEY,
  started_at TEXT NOT NULL,
  status TEXT NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  target TEXT NOT NULL,
  snapshot_json TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_runs_started_at ON runs(started_at DESC);
`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize history database: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Save persists a terminal run snapshot with a sanitized target URL.
func (s *Store) Save(snapshot benchmark.Snapshot) error {
	sanitized := Sanitize(snapshot)
	if sanitized.RunID == "" {
		return fmt.Errorf("run id is required")
	}
	if sanitized.StartedAt.IsZero() {
		sanitized.StartedAt = time.Now().UTC()
	}
	payload, err := json.Marshal(sanitized)
	if err != nil {
		return fmt.Errorf("encode snapshot: %w", err)
	}
	started := sanitized.StartedAt.UTC().Format(time.RFC3339Nano)
	status := string(sanitized.Status)
	if _, err := s.db.Exec(`
INSERT INTO runs (run_id, started_at, status, reason, target, snapshot_json)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(run_id) DO UPDATE SET
  started_at = excluded.started_at,
  status = excluded.status,
  reason = excluded.reason,
  target = excluded.target,
  snapshot_json = excluded.snapshot_json
`, sanitized.RunID, started, status, sanitized.Reason, sanitized.Config.URL, string(payload)); err != nil {
		return fmt.Errorf("save run history: %w", err)
	}
	if _, err := s.db.Exec(`
DELETE FROM runs WHERE run_id NOT IN (
  SELECT run_id FROM runs ORDER BY started_at DESC LIMIT ?
)
`, maxStoredRuns); err != nil {
		return fmt.Errorf("prune run history: %w", err)
	}
	return nil
}

// Get returns one stored snapshot.
func (s *Store) Get(id string) (benchmark.Snapshot, bool, error) {
	var payload string
	err := s.db.QueryRow(`SELECT snapshot_json FROM runs WHERE run_id = ?`, id).Scan(&payload)
	if err == sql.ErrNoRows {
		return benchmark.Snapshot{}, false, nil
	}
	if err != nil {
		return benchmark.Snapshot{}, false, fmt.Errorf("load run history: %w", err)
	}
	var snapshot benchmark.Snapshot
	if err := json.Unmarshal([]byte(payload), &snapshot); err != nil {
		return benchmark.Snapshot{}, false, fmt.Errorf("decode run history: %w", err)
	}
	return snapshot, true, nil
}

// List returns the most recent terminal snapshots, newest first.
func (s *Store) List(limit int) ([]benchmark.Snapshot, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > maxStoredRuns {
		limit = maxStoredRuns
	}
	rows, err := s.db.Query(`SELECT snapshot_json FROM runs ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list run history: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]benchmark.Snapshot, 0, limit)
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, fmt.Errorf("scan run history: %w", err)
		}
		var snapshot benchmark.Snapshot
		if err := json.Unmarshal([]byte(payload), &snapshot); err != nil {
			return nil, fmt.Errorf("decode run history: %w", err)
		}
		out = append(out, snapshot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate run history: %w", err)
	}
	return out, nil
}

// Sanitize strips query strings, fragments and userinfo from the target URL
// before metadata is persisted or compared.
func Sanitize(snapshot benchmark.Snapshot) benchmark.Snapshot {
	clone := snapshot
	clone.Config = snapshot.Config
	clone.Config.URL = sanitizeURL(snapshot.Config.URL)
	return clone
}

func sanitizeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}

// SanitizedURL exposes the URL sanitizer for comparison logic and tests.
func SanitizedURL(raw string) string {
	return sanitizeURL(raw)
}
