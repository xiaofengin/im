//go:build !ios && !android && !sqlite_cgo

package store

import _ "modernc.org/sqlite"

const driverName = "sqlite"
const driverQuery = "_pragma=journal_mode%3dWAL&_pragma=busy_timeout%3d5000&_pragma=foreign_keys%3dON&_pragma=synchronous%3dNORMAL"
