// The tests are in tests/userdb, outside this package. This lets them reach what
// they need; the program itself does not call it.

package userdb

import "database/sql"

// OpenForTest is the connection the lookups read through.
func OpenForTest(f File) (*sql.DB, error) { return f.open() }
