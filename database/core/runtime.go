/******************************************************************************
 *  File: database/core/runtime.go
 *  Description: Runtime database access boundary
 ******************************************************************************/

package core

import "gorm.io/gorm"

// ActiveDB returns the currently initialized database handle.
//
// DB remains exported for compatibility with existing integrations and tests;
// production callers should use this accessor so the global can be replaced by
// a future runtime provider without changing every caller.
func ActiveDB() *gorm.DB {
	return DB
}

// SetActiveDB publishes a database handle for the process runtime.
//
// The setter is intentionally small and does not close either the previous or
// the new handle. Lifecycle ownership remains with InitDatabase and
// CloseDatabase.
func SetActiveDB(db *gorm.DB) {
	DB = db
}
