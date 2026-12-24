// Package userdbtest builds a database shaped like ccgateman's for tests.
package userdbtest

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// The table as ccgateman creates it (osuccgate/internal/db/db.go).
const schema = `
CREATE TABLE registered_users (
	card_id TEXT NOT NULL,
	fiscal_year INTEGER NOT NULL,
	name TEXT NOT NULL,
	furigana TEXT NOT NULL DEFAULT '',
	gender TEXT NOT NULL DEFAULT '',
	role_name TEXT NOT NULL,
	role_code INTEGER NOT NULL DEFAULT 1,
	student_no TEXT NOT NULL DEFAULT '',
	admin_no TEXT NOT NULL DEFAULT '',
	purpose TEXT NOT NULL DEFAULT '',
	contact TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	PRIMARY KEY (card_id, fiscal_year)
);`

// DB is a test database. It stays open for writing, as while ccgateman runs.
type DB struct {
	Path string
	t    testing.TB
	db   *sql.DB
}

// New creates an empty database in a temporary folder.
func New(t testing.TB) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "osuccgate.db")
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	d := &DB{Path: path, t: t, db: db}
	d.Exec(schema)
	t.Cleanup(d.Close)
	return d
}

// Exec changes the database the way ccgateman would.
func (d *DB) Exec(query string, args ...any) {
	d.t.Helper()
	if _, err := d.db.Exec(query, args...); err != nil {
		d.t.Fatal(err)
	}
}

// Add registers someone for a fiscal year. As in ccgateman, an empty card ID
// means the student number.
func (d *DB) Add(year int, cardID, studentNo, name string) {
	d.t.Helper()
	if cardID == "" {
		cardID = studentNo
	}
	d.Exec(`INSERT INTO registered_users
		(card_id, fiscal_year, name, role_name, student_no, created_at, updated_at)
		VALUES (?, ?, ?, '学生', ?, '2026-04-01 09:00:00', '2026-04-01 09:00:00')`,
		cardID, year, name, studentNo)
}

// Close stops writing, as when ccgateman is not running.
func (d *DB) Close() { d.db.Close() }
