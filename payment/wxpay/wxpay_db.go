package wxpay

import (
	"hexmlm/database/core"

	"gorm.io/gorm"
)

// selectWxpayDB is the only wxpay-package compatibility fallback to core.DB.
// New production code should pass an explicit *gorm.DB when constructing
// certificate services or schedulers.
func selectWxpayDB(db ...*gorm.DB) *gorm.DB {
	selectedDB := core.DB
	if len(db) > 0 && db[0] != nil {
		selectedDB = db[0]
	}
	return selectedDB
}
