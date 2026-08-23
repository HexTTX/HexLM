/******************************************************************************
 *  File: internal/services/balance_mutation_service.go
 *  Description: Business service for service, providing BalanceMutationService and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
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
	"fmt"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BalanceMutationService centralizes low-level balance mutations.
type BalanceMutationService struct {
	db *gorm.DB
}

// NewBalanceMutationService creates a balance mutation service.
func NewBalanceMutationService(db ...*gorm.DB) *BalanceMutationService {
	return &BalanceMutationService{db: selectServiceDB(db...)}
}

// BalanceMutationResult describes a balance mutation outcome.
type BalanceMutationResult struct {
	BeforeTime      int
	BeforePoints    int
	AfterTime       int
	AfterPoints     int
	UnlimitedPoints bool
}

// DeductPointsInTx deducts points with a database-side balance guard.
func (s *BalanceMutationService) DeductPointsInTx(tx *gorm.DB, userID, appID string, points int) (*BalanceMutationResult, error) {
	if tx == nil {
		tx = s.db
	}
	if points <= 0 {
		return nil, fmt.Errorf("扣点数量必须大于 0")
	}

	var lockedUser models.LicenseUser
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND app_id = ?", userID, appID).First(&lockedUser).Error; err != nil {
		return nil, err
	}
	if lockedUser.IsUnlimitedPoints {
		return &BalanceMutationResult{
			BeforeTime:      lockedUser.BalanceTime,
			BeforePoints:    lockedUser.BalancePoints,
			AfterTime:       lockedUser.BalanceTime,
			AfterPoints:     lockedUser.BalancePoints,
			UnlimitedPoints: true,
		}, nil
	}

	afterPoints := lockedUser.BalancePoints - points
	updates := map[string]interface{}{
		"balance_points": gorm.Expr("balance_points - ?", points),
	}
	if afterPoints <= 0 {
		updates["status"] = models.UserStatusExpired
	}

	update := tx.Model(&models.LicenseUser{}).
		Where("user_id = ? AND app_id = ? AND balance_points >= ?", userID, appID, points).
		Updates(updates)
	if update.Error != nil {
		return nil, update.Error
	}
	if update.RowsAffected == 0 {
		return nil, ErrSessionInsufficientBalance
	}

	return &BalanceMutationResult{
		BeforeTime:   lockedUser.BalanceTime,
		BeforePoints: lockedUser.BalancePoints,
		AfterTime:    lockedUser.BalanceTime,
		AfterPoints:  afterPoints,
	}, nil
}
