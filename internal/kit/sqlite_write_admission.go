package kit

import (
	"strings"

	"hexlm/config"
)

var sqliteWriteAdmission = make(chan struct{}, 1)

// TryAcquireSQLiteWriteAdmission immediately acquires the single SQLite write
// permit. Non-SQLite deployments do not need admission control.
func TryAcquireSQLiteWriteAdmission() (release func(), acquired bool) {
	if !strings.EqualFold(config.GetDatabaseType(), "sqlite") {
		return func() {}, true
	}

	select {
	case sqliteWriteAdmission <- struct{}{}:
		return func() { <-sqliteWriteAdmission }, true
	default:
		return func() {}, false
	}
}
