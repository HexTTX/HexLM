package services

import (
	"hexmlm/database/core"

	"gorm.io/gorm"
)

// selectServiceDB is the only services-package compatibility fallback to
// core.DB. New production code should prefer NewProvider(db), Provider factory
// methods, or pass an explicit *gorm.DB to service constructors.
func selectServiceDB(db ...*gorm.DB) *gorm.DB {
	selectedDB := core.DB
	if len(db) > 0 && db[0] != nil {
		selectedDB = db[0]
	}
	return selectedDB
}
