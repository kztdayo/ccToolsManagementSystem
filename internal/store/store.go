// Package store keeps all data in SQLite and holds the lending rules.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"cctools/internal/userdb"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS tools (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	name     TEXT NOT NULL UNIQUE,
	location TEXT NOT NULL DEFAULT '',
	photo    TEXT NOT NULL DEFAULT '', -- not used: pictures are files named by code
	has_code INTEGER NOT NULL DEFAULT 1
);
-- What the tool list shows besides the name; a tool without any has no row.
CREATE TABLE IF NOT EXISTS tool_details (
	tool_id     INTEGER PRIMARY KEY REFERENCES tools(id),
	code        TEXT NOT NULL DEFAULT '',
	reg_no      TEXT NOT NULL DEFAULT '',
	model       TEXT NOT NULL DEFAULT '',
	category    TEXT NOT NULL DEFAULT '',
	shelf       TEXT NOT NULL DEFAULT '',
	tier        INTEGER NOT NULL DEFAULT 0,
	tag         TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	aliases     TEXT NOT NULL DEFAULT '',
	note        TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS items (
	jan     TEXT PRIMARY KEY,
	tool_id INTEGER NOT NULL REFERENCES tools(id),
	unit_no INTEGER NOT NULL,
	status  TEXT NOT NULL CHECK (status IN ('stock','loaned','lost','repair')),
	UNIQUE (tool_id, unit_no)
);
-- A deleted unit keeps its row, so that the history can name it and its code
-- is not given out again. Everything that lists or lends units reads live_items.
CREATE TABLE IF NOT EXISTS deleted_items (
	jan        TEXT PRIMARY KEY REFERENCES items(jan),
	deleted_at TEXT NOT NULL
);
CREATE VIEW IF NOT EXISTS live_items AS
	SELECT * FROM items WHERE jan NOT IN (SELECT jan FROM deleted_items);
CREATE TABLE IF NOT EXISTS users (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	card_no    TEXT UNIQUE,
	student_no TEXT UNIQUE,
	name       TEXT NOT NULL,
	role       TEXT NOT NULL CHECK (role IN ('staff','user'))
);
CREATE TABLE IF NOT EXISTS loans (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	jan         TEXT NOT NULL REFERENCES items(jan),
	user_id     INTEGER NOT NULL REFERENCES users(id),
	borrowed_at TEXT NOT NULL,
	returned_at TEXT,
	method      TEXT NOT NULL CHECK (method IN ('card','manual'))
);
CREATE UNIQUE INDEX IF NOT EXISTS loans_open ON loans(jan) WHERE returned_at IS NULL;
-- One row for each loan that a reminder mail named.
CREATE TABLE IF NOT EXISTS reminders (
	loan_id INTEGER NOT NULL REFERENCES loans(id),
	sent_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS checks (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	kind         TEXT NOT NULL CHECK (kind IN ('auto','shelf')),
	checked_at   TEXT NOT NULL,
	scheduled_at TEXT NOT NULL DEFAULT '',
	late         INTEGER NOT NULL DEFAULT 0,
	result       TEXT NOT NULL,
	detail       TEXT NOT NULL DEFAULT '[]'
);
CREATE UNIQUE INDEX IF NOT EXISTS checks_slot ON checks(scheduled_at) WHERE kind = 'auto';
CREATE TABLE IF NOT EXISTS holidays (
	date TEXT PRIMARY KEY,
	type TEXT NOT NULL CHECK (type IN ('holiday','closed')),
	name TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS holiday_months (month TEXT PRIMARY KEY);
-- Days read from the university's calendar. Each reading replaces them all.
CREATE TABLE IF NOT EXISTS calendar_days (date TEXT PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`

// Store is the database. Now is replaced in tests.
type Store struct {
	db  *sql.DB
	Now func() time.Time
	// Directory is where borrowers are looked up.
	Directory Directory
}

// Open opens (and creates if needed) the database file.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// One connection serialises writers. Never query while rows are still open.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("データベースを開けません: %w", err)
	}
	return &Store{db: db, Now: time.Now, Directory: userdb.File("")}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Setting returns a stored setting, or "" if it was never set.
func (s *Store) Setting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSetting stores a setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// BackupTo writes a consistent copy of the database to path, replacing it.
func (s *Store) BackupTo(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := s.db.Exec(`VACUUM INTO ?`, tmp); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// inTx runs f in a transaction that is rolled back if f fails.
func (s *Store) inTx(f func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// queryAll reads every row before returning, so the connection is free again.
func queryAll[T any](s *Store, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func stamp(t time.Time) string { return t.Format(time.RFC3339) }

func parseStamp(v string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, v)
	return t.In(time.Local), err
}
