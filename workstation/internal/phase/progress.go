package phase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // Register the pure-Go SQLite driver for progress persistence.

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
)

const machineScopeKey = "ubuntu-workstation/phase-progress/v1"

const progressSchema = `
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
CREATE TABLE IF NOT EXISTS phase (
	phase_id TEXT PRIMARY KEY,
	name TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS step (
	step_id TEXT PRIMARY KEY,
	phase_id TEXT NOT NULL REFERENCES phase(phase_id),
	label TEXT NOT NULL,
	ordinal INTEGER NOT NULL,
	UNIQUE(phase_id, label)
);
CREATE TABLE IF NOT EXISTS phase_run (
	run_id TEXT PRIMARY KEY,
	phase_id TEXT NOT NULL REFERENCES phase(phase_id),
	started_at TEXT NOT NULL,
	ended_at TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL CHECK(status IN ('running', 'ok', 'failed'))
);
CREATE TABLE IF NOT EXISTS step_result (
	run_id TEXT NOT NULL REFERENCES phase_run(run_id),
	step_id TEXT NOT NULL REFERENCES step(step_id),
	status TEXT NOT NULL CHECK(status IN ('ok', 'failed', 'advisory_failed', 'skipped')),
	recorded_at TEXT NOT NULL,
	PRIMARY KEY (run_id, step_id)
);
`

type progressStore struct {
	db      *sql.DB
	errOut  io.Writer
	phaseID string
	runID   string
	stepIDs map[string]string
	resume  map[string]bool
	mu      sync.Mutex
}

func openProgressStore(ctx context.Context, phaseName string, c Config, steps []Step) *progressStore {
	s := &progressStore{
		errOut:  c.ErrOut,
		stepIDs: make(map[string]string, len(steps)),
		resume:  make(map[string]bool),
	}
	db, err := openProgressDB(ctx, c)
	if err != nil {
		s.warn("open progress db", err)
		return s
	}
	s.db = db

	if err := s.initRun(ctx, phaseName, steps); err != nil {
		s.warn("init phase run", err)
		_ = db.Close()
		s.db = nil
		return s
	}
	if os.Getenv("UW_RESET_STEPS") != "1" {
		if err := s.loadResume(ctx); err != nil {
			s.warn("load resume state", err)
		}
	}
	return s
}

func openProgressDB(ctx context.Context, c Config) (*sql.DB, error) {
	dir, err := resolveStateDir(c)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "state.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, progressSchema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func resolveStateDir(c Config) (string, error) {
	if c.StateDir != "" {
		return c.StateDir, nil
	}
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "uw", machineScope(c.MachineID)), nil
}

func machineScope(override string) string {
	id := strings.TrimSpace(override)
	if id == "" {
		raw, err := os.ReadFile("/etc/machine-id")
		if err == nil {
			id = strings.TrimSpace(string(raw))
		}
	}
	if id == "" {
		id = "unknown"
	}
	mac := hmac.New(sha256.New, []byte(machineScopeKey))
	_, _ = mac.Write([]byte(id))
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

func (s *progressStore) initRun(ctx context.Context, phaseName string, steps []Step) error {
	if _, err := s.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO phase (phase_id, name) VALUES (?, ?)`,
		observability.RandomHex(16), phaseName,
	); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(
		ctx,
		`SELECT phase_id FROM phase WHERE name = ?`,
		phaseName,
	).Scan(&s.phaseID); err != nil {
		return err
	}
	if err := s.syncSteps(ctx, steps); err != nil {
		return err
	}
	s.runID = observability.RandomHex(16)
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO phase_run (run_id, phase_id, started_at, status) VALUES (?, ?, ?, 'running')`,
		s.runID, s.phaseID, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (s *progressStore) syncSteps(ctx context.Context, steps []Step) error {
	for i, step := range steps {
		if _, err := s.db.ExecContext(
			ctx,
			`INSERT INTO step (step_id, phase_id, label, ordinal) VALUES (?, ?, ?, ?)
			 ON CONFLICT(phase_id, label) DO UPDATE SET ordinal = excluded.ordinal`,
			observability.RandomHex(16), s.phaseID, step.Label, i,
		); err != nil {
			return err
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT label, step_id FROM step WHERE phase_id = ?`, s.phaseID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var label, id string
		if err := rows.Scan(&label, &id); err != nil {
			return err
		}
		s.stepIDs[label] = id
	}
	return rows.Err()
}

func (s *progressStore) loadResume(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT st.label
		FROM step st
		JOIN step_result sr ON sr.step_id = st.step_id
		WHERE st.phase_id = ?
		  AND sr.rowid = (
			SELECT sr2.rowid
			FROM step_result sr2
			WHERE sr2.step_id = st.step_id
			  AND sr2.status != 'skipped'
			ORDER BY sr2.rowid DESC
			LIMIT 1
		  )
		  AND sr.status = 'ok'
	`, s.phaseID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			return err
		}
		s.resume[label] = true
	}
	return rows.Err()
}

func (s *progressStore) shouldSkip(label string) bool {
	if label == "report" || label == "register_flathub" {
		return false
	}
	return s.resume[label]
}

func (s *progressStore) recordStep(ctx context.Context, label, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return
	}
	stepID, ok := s.stepIDs[label]
	if !ok {
		return
	}
	if _, err := s.db.ExecContext(
		ctx,
		`INSERT INTO step_result (run_id, step_id, status, recorded_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(run_id, step_id) DO UPDATE SET status = excluded.status, recorded_at = excluded.recorded_at`,
		s.runID, stepID, status, time.Now().UTC().Format(time.RFC3339),
	); err != nil {
		s.warn("record step result", err)
	}
}

func (s *progressStore) finish(ctx context.Context, failed int) {
	if s.db == nil {
		return
	}
	defer func() { _ = s.db.Close() }()
	status := "ok"
	if failed > 0 {
		status = "failed"
	}
	if _, err := s.db.ExecContext(
		ctx,
		`UPDATE phase_run SET ended_at = ?, status = ? WHERE run_id = ?`,
		time.Now().UTC().Format(time.RFC3339), status, s.runID,
	); err != nil {
		s.warn("finish phase run", err)
	}
}

func (s *progressStore) warn(op string, err error) {
	if s.errOut != nil {
		_, _ = fmt.Fprintf(s.errOut, "warning: progress %s: %v\n", op, err)
	}
}

// StateDBPath returns the resolved SQLite progress database path for c.
func StateDBPath(c Config) (string, error) {
	dir, err := resolveStateDir(c)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "state.db"), nil
}

// PrintProgress writes recorded phase runs and step outcomes from the SQLite
// progress store to w. When runID is non-empty, only that run's details are shown.
func PrintProgress(ctx context.Context, c Config, runID string, w io.Writer) error {
	dbPath, err := StateDBPath(c)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		_, err = fmt.Fprintln(w, "no progress recorded yet")
		return err
	} else if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if runID != "" {
		return printRunDetail(ctx, db, runID, w)
	}
	return printProgressSummary(ctx, db, w)
}

func printProgressSummary(ctx context.Context, db *sql.DB, w io.Writer) error {
	if err := printRecentRuns(ctx, db, w); err != nil {
		return err
	}
	return printLatestSteps(ctx, db, w)
}

func printRecentRuns(ctx context.Context, db *sql.DB, w io.Writer) error {
	runs, err := db.QueryContext(ctx, `
		SELECT pr.run_id, p.name, pr.status, pr.started_at, pr.ended_at
		FROM phase_run pr
		JOIN phase p ON p.phase_id = pr.phase_id
		ORDER BY pr.rowid DESC
		LIMIT 10
	`)
	if err != nil {
		return err
	}
	defer func() { _ = runs.Close() }()

	_, _ = fmt.Fprintln(w, "| Run ID | Phase | Status | Started | Ended |")
	_, _ = fmt.Fprintln(w, "|---|---|---|---|---|")
	for runs.Next() {
		var id, name, status, started, ended string
		if err := runs.Scan(&id, &name, &status, &started, &ended); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(w, "| %s | %s | %s | %s | %s |\n", id, name, status, started, ended)
	}
	return runs.Err()
}

func printLatestSteps(ctx context.Context, db *sql.DB, w io.Writer) error {
	steps, err := db.QueryContext(ctx, `
		SELECT p.name, st.ordinal, st.label, sr.status, sr.recorded_at
		FROM step st
		JOIN phase p ON p.phase_id = st.phase_id
		JOIN step_result sr ON sr.step_id = st.step_id
		WHERE sr.rowid = (
			SELECT sr2.rowid
			FROM step_result sr2
			WHERE sr2.step_id = st.step_id
			  AND sr2.status != 'skipped'
			ORDER BY sr2.rowid DESC
			LIMIT 1
		)
		ORDER BY p.name, st.ordinal
	`)
	if err != nil {
		return err
	}
	defer func() { _ = steps.Close() }()

	_, _ = fmt.Fprintln(w, "\n| Phase | Step | Status | Recorded |")
	_, _ = fmt.Fprintln(w, "|---|---|---|---|")
	for steps.Next() {
		var phaseName, label, status, recorded string
		var ordinal int
		if err := steps.Scan(&phaseName, &ordinal, &label, &status, &recorded); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(w, "| %s | %s | %s | %s |\n", phaseName, label, status, recorded)
	}
	return steps.Err()
}

func printRunDetail(ctx context.Context, db *sql.DB, runID string, w io.Writer) error {
	var phaseName, status, started, ended string
	err := db.QueryRowContext(ctx, `
		SELECT p.name, pr.status, pr.started_at, pr.ended_at
		FROM phase_run pr
		JOIN phase p ON p.phase_id = pr.phase_id
		WHERE pr.run_id = ?
	`, runID).Scan(&phaseName, &status, &started, &ended)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(w, "Run: %s (%s) status=%s started=%s ended=%s\n", runID, phaseName, status, started, ended)

	rows, err := db.QueryContext(ctx, `
		SELECT st.label, sr.status, sr.recorded_at
		FROM step_result sr
		JOIN step st ON st.step_id = sr.step_id
		WHERE sr.run_id = ?
		ORDER BY st.ordinal
	`, runID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	_, _ = fmt.Fprintln(w, "| Step | Status | Recorded |")
	_, _ = fmt.Fprintln(w, "|---|---|---|")
	for rows.Next() {
		var label, stepStatus, recorded string
		if err := rows.Scan(&label, &stepStatus, &recorded); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(w, "| %s | %s | %s |\n", label, stepStatus, recorded)
	}
	return rows.Err()
}
