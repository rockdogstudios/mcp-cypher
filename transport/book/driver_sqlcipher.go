//go:build libsqlite3

package book

import (
	"database/sql"
	"net/url"

	sqlite "github.com/mattn/go-sqlite3"
	"golang.org/x/text/cases"
)

func openSQLCipherDB(path, keyHex string) (*sql.DB, error) {
	driver := "cypher-native-" + randomID(12)
	sql.Register(driver, &sqlite.SQLiteDriver{
		BeforePragmas: func(c *sqlite.SQLiteConn) error {
			// Key before the driver's first database-page operation.
			if _, e := c.Exec("PRAGMA key=\"x'"+keyHex+"'\"", nil); e != nil {
				return e
			}
			_, e := c.Exec("PRAGMA cipher_log_level=NONE", nil)
			return e
		},
		ConnectHook: func(c *sqlite.SQLiteConn) error {
			for _, s := range []string{"PRAGMA cipher_memory_security=ON", "PRAGMA temp_store=MEMORY", "PRAGMA mmap_size=0", "PRAGMA synchronous=FULL", "PRAGMA foreign_keys=ON"} {
				if _, e := c.Exec(s, nil); e != nil {
					return e
				}
			}
			return c.RegisterFunc("fold", func(s string) string { return cases.Fold().String(s) }, true)
		},
	})
	u := url.URL{Scheme: "file", Path: path}
	return sql.Open(driver, u.String()+"?mode=rw&_txlock=immediate&_busy_timeout=5000")
}
