/******************************************************************************
 *  File: internal/services/shop_app_lifecycle_claim.go
 *  Description: Business service for shop / application / claim, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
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
	"errors"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrShopAppClaimBusy = errors.New("shop application already has active work")

// claimShopAppLifecycle records the task token on the App row. Application
// deletion uses the same row and therefore cannot commit while work is active.
func claimShopAppLifecycle(tx *gorm.DB, appID string, expectedFence int64, token string, now, expiresAt time.Time) error {
	if appID == "" {
		return ErrShopFulfillmentClaimLost
	}
	var app models.App
	result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("app_id = ?", appID).First(&app)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return ErrShopFulfillmentClaimLost
	}
	if result.Error != nil {
		return result.Error
	}
	if app.LifecycleState != "active" || (expectedFence != 0 && app.LifecycleFence != expectedFence) {
		return ErrShopFulfillmentClaimLost
	}
	if app.LifecycleClaimToken != "" {
		if app.LifecycleClaimExpiresAt == nil || app.LifecycleClaimExpiresAt.After(now) {
			return ErrShopAppClaimBusy
		}
	}
	return tx.Model(&models.App{}).Where("app_id = ? AND lifecycle_state = ? AND lifecycle_fence = ?", appID, "active", app.LifecycleFence).Updates(map[string]interface{}{
		"lifecycle_claim_token": token, "lifecycle_claimed_at": now, "lifecycle_claim_expires_at": expiresAt,
	}).Error
}

func releaseShopAppLifecycle(tx *gorm.DB, appID, token string) error {
	if appID == "" || token == "" {
		return nil
	}
	return tx.Model(&models.App{}).Where("app_id = ? AND lifecycle_claim_token = ?", appID, token).Updates(map[string]interface{}{
		"lifecycle_claim_token": "", "lifecycle_claimed_at": nil, "lifecycle_claim_expires_at": nil,
	}).Error
}
