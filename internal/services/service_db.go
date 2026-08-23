/******************************************************************************
 *  File: internal/services/service_db.go
 *  Description: Business service for service / database, with helper functions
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

package services

import (
	"hexlm/database/core"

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
