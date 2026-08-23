/******************************************************************************
 *  File: internal/services/card_expiration_test.go
 *  Description: Unit tests for card_expiration module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestFUL013RechargeExpiredCardStatusPersists(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	now := time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "ful013-recharge-app"}
	user := &models.LicenseUser{UserID: "ful013-recharge-user", AppID: app.AppID, Username: "ful013_recharge_user", Status: models.UserStatusActive}
	expiresAt := now.Add(-time.Hour)
	card := &models.Card{AppID: app.AppID, Code: "FUL013-RECHARGE", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, ExpiresAt: &expiresAt}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(card).Error)

	_, err := service.Recharge(app, user, card.Code, RechargeRequestContext{}, now)
	require.ErrorIs(t, err, ErrRechargeCardExpired)

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusExpired, storedCard.Status)
}

func TestFUL013TransferExpiredCardStatusPersists(t *testing.T) {
	db := setupTransferServiceTestDB(t)
	service := NewTransferService(db)
	now := time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "ful013-transfer-app"}
	userID := "ful013-transfer-user"
	user := &models.LicenseUser{UserID: userID, AppID: app.AppID, Username: "ful013_transfer_user", Status: models.UserStatusActive}
	expiresAt := now.Add(-time.Hour)
	fromCard := &models.Card{AppID: app.AppID, Code: "FUL013-FROM", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, UsedBy: &userID, ExpiresAt: &expiresAt}
	toCard := &models.Card{AppID: app.AppID, Code: "FUL013-TO", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(fromCard).Error)
	require.NoError(t, db.Create(toCard).Error)

	_, err := service.TransferCard(app, user, fromCard.Code, toCard.Code, TransferRequestContext{}, now)
	require.ErrorIs(t, err, ErrTransferCardExpired)

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", fromCard.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusExpired, storedCard.Status)
}

func TestFUL013TransferExpiredTargetCardStatusPersists(t *testing.T) {
	db := setupTransferServiceTestDB(t)
	service := NewTransferService(db)
	now := time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "ful013-transfer-target-app"}
	userID := "ful013-transfer-target-user"
	user := &models.LicenseUser{UserID: userID, AppID: app.AppID, Username: "ful013_transfer_target_user", Status: models.UserStatusActive}
	expiresAt := now.Add(-time.Hour)
	fromCard := &models.Card{AppID: app.AppID, Code: "FUL013-TARGET-FROM", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, UsedBy: &userID, TimeValue: 7, PointsValue: 5}
	toCard := &models.Card{AppID: app.AppID, Code: "FUL013-TARGET-TO", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, ExpiresAt: &expiresAt}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(fromCard).Error)
	require.NoError(t, db.Create(toCard).Error)

	_, err := service.TransferCard(app, user, fromCard.Code, toCard.Code, TransferRequestContext{}, now)
	require.ErrorIs(t, err, ErrTransferCardExpired)

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", toCard.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusExpired, storedCard.Status)
}

func TestFUL013ExpiredUnbindCardStatusPersists(t *testing.T) {
	db := setupSessionServiceTestDB(t)
	service := NewSessionService(db)
	now := time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	app := &models.App{
		AppID:           "ful013-unbind-app",
		UserID:          "ful013-owner",
		BindDevice:      true,
		MaxUnbindsDaily: 3,
		UnbindCostTime:  60,
		UnbindCost:      30,
	}
	user := &models.LicenseUser{
		UserID:        "ful013-unbind-user",
		AppID:         app.AppID,
		Username:      "ful013_unbind_user",
		Status:        models.UserStatusActive,
		DeviceID:      "device-old",
		BalanceTime:   10,
		BalancePoints: 10,
	}
	expiresAt := now.Add(-time.Hour)
	card := &models.Card{AppID: app.AppID, Code: "FUL013-UNBIND", Type: "unbind", UsageType: models.CardUsageUnbind, Status: models.CardStatusUnused, ExpiresAt: &expiresAt}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(card).Error)

	_, err := service.SwitchUserDevice(app, user, "device-new", card.Code, "127.0.0.1", now)
	require.EqualError(t, err, "解绑卡已过期")

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusExpired, storedCard.Status)
}
