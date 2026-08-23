/******************************************************************************
 *  File: internal/services/balance_mutation_service_test.go
 *  Description: Unit tests for balance_mutation_service module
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
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupBalanceMutationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.LicenseUser{}))
	return db
}

func TestBalanceMutationServiceDeductPoints(t *testing.T) {
	db := setupBalanceMutationTestDB(t)
	service := NewBalanceMutationService(db)
	user := models.LicenseUser{UserID: "user-balance-deduct", AppID: "app-balance-deduct", Username: "balance_deduct", BalancePoints: 10}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.DeductPointsInTx(db, user.UserID, user.AppID, 4)
	require.NoError(t, err)
	require.Equal(t, 10, result.BeforePoints)
	require.Equal(t, 6, result.AfterPoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).First(&storedUser).Error)
	require.Equal(t, 6, storedUser.BalancePoints)
}

func TestBalanceMutationServiceDeductPointsRejectsInsufficientBalance(t *testing.T) {
	db := setupBalanceMutationTestDB(t)
	service := NewBalanceMutationService(db)
	user := models.LicenseUser{UserID: "user-balance-insufficient", AppID: "app-balance-insufficient", Username: "balance_insufficient", BalancePoints: 3}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.DeductPointsInTx(db, user.UserID, user.AppID, 4)
	require.ErrorIs(t, err, ErrSessionInsufficientBalance)
	require.Nil(t, result)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).First(&storedUser).Error)
	require.Equal(t, 3, storedUser.BalancePoints)
}

func TestBalanceMutationServiceDeductPointsExpiresUserWhenDrained(t *testing.T) {
	db := setupBalanceMutationTestDB(t)
	service := NewBalanceMutationService(db)
	user := models.LicenseUser{UserID: "user-balance-expire", AppID: "app-balance-expire", Username: "balance_expire", Status: models.UserStatusActive, BalancePoints: 4}
	require.NoError(t, db.Create(&user).Error)

	result, err := service.DeductPointsInTx(db, user.UserID, user.AppID, 4)
	require.NoError(t, err)
	require.Equal(t, 0, result.AfterPoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).First(&storedUser).Error)
	require.Equal(t, 0, storedUser.BalancePoints)
	require.Equal(t, models.UserStatusExpired, storedUser.Status)
}
