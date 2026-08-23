/******************************************************************************
 *  File: internal/services/session_lock_order.go
 *  Description: Business service for session / order, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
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
	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func lockLicenseUsersBeforeSessionMutation(tx *gorm.DB, condition string, args ...interface{}) error {
	if tx == nil {
		return gorm.ErrInvalidData
	}

	var users []models.LicenseUser
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Model(&models.LicenseUser{}).
		Select("user_id").
		Where(condition, args...).
		Order("user_id ASC").
		Find(&users).Error
}
