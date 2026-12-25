// The tests are in tests/store, outside this package. These let them reach what
// they need; the program itself does not call them.

package store

import (
	"database/sql"
	"time"
)

func DBForTest(s *Store) *sql.DB      { return s.db }
func StampForTest(t time.Time) string { return stamp(t) }
