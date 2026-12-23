//go:build (ios || android || sqlite_cgo) && cgo

package store

import _ "github.com/mattn/go-sqlite3"

const driverName = "sqlite3"
const driverQuery = "_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=ON&_synchronous=NORMAL"
