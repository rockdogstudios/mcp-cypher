//go:build !libsqlite3

package book

import (
	"database/sql"
	"errors"
)

// Fail closed when built without the pinned SQLCipher amalgamation and driver patch.
// Never fall back to unencrypted SQLite.
func openSQLCipherDB(_, _ string) (*sql.DB, error) {
	return nil, errors.New("SQLCipher native build required: compile with -tags \"libsqlite3 sqlite_omit_load_extension sqlite_serialize\" and scripts/sqlcipher-driver.patch (see scripts/README.md)")
}
