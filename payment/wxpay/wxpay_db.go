/******************************************************************************
 *  File: payment/wxpay/wxpay_db.go
 *  Description: wxpay module for WeChat Pay / database, with helper functions
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package wxpay

import (
	"hexlm/database/core"

	"gorm.io/gorm"
)

// selectWxpayDB is the only wxpay-package compatibility fallback to the
// process database runtime.
// New production code should pass an explicit *gorm.DB when constructing
// certificate services or schedulers.
func selectWxpayDB(db ...*gorm.DB) *gorm.DB {
	selectedDB := core.ActiveDB()
	if len(db) > 0 && db[0] != nil {
		selectedDB = db[0]
	}
	return selectedDB
}
