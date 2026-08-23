/******************************************************************************
 *  File: internal/services/transfer_service_test.go
 *  Description: Unit tests for transfer_service module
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupTransferServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Card{}, &models.TransferLog{}))
	return db
}

func TestTransferServiceTransferAccountSuccess(t *testing.T) {
	db := setupTransferServiceTestDB(t)
	service := NewTransferService(db)
	app := &models.App{AppID: "app-transfer-account", BillingMode: "time"}
	fromUser := &models.LicenseUser{UserID: "user-transfer-from", AppID: app.AppID, Username: "from_user", Status: models.UserStatusActive, BalanceTime: 10, BalancePoints: 5}
	toUser := &models.LicenseUser{UserID: "user-transfer-to", AppID: app.AppID, Username: "to_user", Status: models.UserStatusActive, BalanceTime: 20, BalancePoints: 7}
	require.NoError(t, db.Create(fromUser).Error)
	require.NoError(t, db.Create(toUser).Error)

	result, err := service.TransferAccount(app, fromUser, toUser.Username, TransferRequestContext{DeviceID: "device", IP: "127.0.0.1", UserAgent: "agent"})
	require.NoError(t, err)
	require.Equal(t, "from_user", result.FromUsername)
	require.Equal(t, "to_user", result.ToUsername)
	require.Equal(t, 10, result.TransferredTime)
	require.Equal(t, 5, result.TransferredPoints)
	require.Equal(t, 0, result.FromBalanceTime)
	require.Equal(t, 0, result.FromBalancePoints)
	require.Equal(t, 30, result.ToBalanceTime)
	require.Equal(t, 12, result.ToBalancePoints)

	var storedFrom models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", fromUser.UserID).First(&storedFrom).Error)
	require.Equal(t, 0, storedFrom.BalanceTime)
	require.Equal(t, 0, storedFrom.BalancePoints)

	var storedTo models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", toUser.UserID).First(&storedTo).Error)
	require.Equal(t, 30, storedTo.BalanceTime)
	require.Equal(t, 12, storedTo.BalancePoints)

	var log models.TransferLog
	require.NoError(t, db.Where("transfer_type = ?", "account").First(&log).Error)
	require.Equal(t, "success", log.Status)
	require.Equal(t, "device", log.DeviceID)
	require.Equal(t, 10, log.TransferredTime)
}

func TestTransferServiceTransferAccountErrors(t *testing.T) {
	db := setupTransferServiceTestDB(t)
	service := NewTransferService(db)
	app := &models.App{AppID: "app-transfer-account-errors", BillingMode: "time"}
	fromUser := &models.LicenseUser{UserID: "user-transfer-error-from", AppID: app.AppID, Username: "from_user", Status: models.UserStatusActive, BalanceTime: 0}
	bannedUser := &models.LicenseUser{UserID: "user-transfer-error-banned", AppID: app.AppID, Username: "banned_user", Status: models.UserStatusBanned}
	require.NoError(t, db.Create(fromUser).Error)
	require.NoError(t, db.Create(bannedUser).Error)

	_, err := service.TransferAccount(app, fromUser, "missing_user", TransferRequestContext{})
	require.ErrorIs(t, err, ErrTransferTargetNotExist)

	_, err = service.TransferAccount(app, fromUser, bannedUser.Username, TransferRequestContext{})
	require.ErrorIs(t, err, ErrTransferTargetBanned)

	activeTarget := &models.LicenseUser{UserID: "user-transfer-error-target", AppID: app.AppID, Username: "target_user", Status: models.UserStatusActive}
	require.NoError(t, db.Create(activeTarget).Error)
	_, err = service.TransferAccount(app, fromUser, activeTarget.Username, TransferRequestContext{})
	require.ErrorIs(t, err, ErrTransferInsufficient)

	var logs []models.TransferLog
	require.NoError(t, db.Order("created_at ASC").Find(&logs).Error)
	require.Len(t, logs, 3)
	require.Equal(t, "转赠对象不存在", logs[0].ErrorMsg)
	require.Equal(t, "对象已被封禁，禁止转赠", logs[1].ErrorMsg)
	require.Equal(t, "余额不足，无法转赠", logs[2].ErrorMsg)
}

func TestTransferServiceTransferCardSuccess(t *testing.T) {
	db := setupTransferServiceTestDB(t)
	service := NewTransferService(db)
	app := &models.App{AppID: "app-transfer-card"}
	ownerID := "user-transfer-card-owner"
	owner := &models.LicenseUser{UserID: ownerID, AppID: app.AppID, Username: "card_owner", Status: models.UserStatusActive}
	fromCard := &models.Card{AppID: app.AppID, Code: "FROM-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, UsedBy: &ownerID, TimeValue: 10, PointsValue: 5}
	toCard := &models.Card{AppID: app.AppID, Code: "TO-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, TimeValue: 20, PointsValue: 7}
	require.NoError(t, db.Create(owner).Error)
	require.NoError(t, db.Create(fromCard).Error)
	require.NoError(t, db.Create(toCard).Error)

	result, err := service.TransferCard(app, owner, fromCard.Code, toCard.Code, TransferRequestContext{DeviceID: "device-card"}, time.Now())
	require.NoError(t, err)
	require.Equal(t, "FROM-CARD", result.FromCardCode)
	require.Equal(t, "TO-CARD", result.ToCardCode)
	require.Equal(t, 10, result.TransferredTime)
	require.Equal(t, 5, result.TransferredPoints)
	require.Equal(t, 0, result.FromBalanceTime)
	require.Equal(t, 0, result.FromBalancePoints)
	require.Equal(t, 30, result.ToBalanceTime)
	require.Equal(t, 12, result.ToBalancePoints)

	var storedFrom models.Card
	require.NoError(t, db.Where("code = ?", fromCard.Code).First(&storedFrom).Error)
	require.Equal(t, 0, storedFrom.TimeValue)
	require.Equal(t, 0, storedFrom.PointsValue)

	var storedTo models.Card
	require.NoError(t, db.Where("code = ?", toCard.Code).First(&storedTo).Error)
	require.Equal(t, 30, storedTo.TimeValue)
	require.Equal(t, 12, storedTo.PointsValue)

	var transferLog models.TransferLog
	require.NoError(t, db.Where("transfer_type = ?", "card").First(&transferLog).Error)
	require.NotContains(t, transferLog.Source, fromCard.Code)
	require.NotContains(t, transferLog.Target, toCard.Code)
	require.NotContains(t, transferLog.CardCode, fromCard.Code)
}

func TestTransferServiceTransferCardErrors(t *testing.T) {
	db := setupTransferServiceTestDB(t)
	service := NewTransferService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-transfer-card-errors"}
	ownerID := "user-transfer-card-errors"
	owner := &models.LicenseUser{UserID: ownerID, AppID: app.AppID, Username: "card_error_owner"}
	usedCard := &models.Card{AppID: app.AppID, Code: "USED-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusRecharged}
	expiredAt := now.Add(-time.Hour)
	expiredCard := &models.Card{AppID: app.AppID, Code: "EXPIRED-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, UsedBy: &ownerID, ExpiresAt: &expiredAt}
	targetCard := &models.Card{AppID: app.AppID, Code: "TARGET-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused}
	require.NoError(t, db.Create(owner).Error)
	require.NoError(t, db.Create(usedCard).Error)
	require.NoError(t, db.Create(expiredCard).Error)
	require.NoError(t, db.Create(targetCard).Error)

	_, err := service.TransferCard(app, owner, "MISSING-CARD", targetCard.Code, TransferRequestContext{}, now)
	require.ErrorIs(t, err, ErrTransferCardNotExist)

	_, err = service.TransferCard(app, owner, usedCard.Code, targetCard.Code, TransferRequestContext{}, now)
	require.ErrorIs(t, err, ErrTransferCardAlreadyUsed)

	_, err = service.TransferCard(app, owner, expiredCard.Code, targetCard.Code, TransferRequestContext{}, now)
	require.ErrorIs(t, err, ErrTransferCardExpired)

	var logs []models.TransferLog
	require.NoError(t, db.Order("created_at ASC").Find(&logs).Error)
	require.Len(t, logs, 3)
	require.Equal(t, "源卡密不存在", logs[0].ErrorMsg)
	require.Equal(t, "源卡密已使用或已过期", logs[1].ErrorMsg)
	require.Equal(t, "源卡密已过期", logs[2].ErrorMsg)
}

func TestTransferServiceTransferCardRejectsUnownedSourceCard(t *testing.T) {
	db := setupTransferServiceTestDB(t)
	service := NewTransferService(db)
	app := &models.App{AppID: "app-transfer-card-owner"}
	ownerID := "owner-user"
	otherID := "other-user"
	fromCard := &models.Card{AppID: app.AppID, Code: "OWNER-FROM-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, UsedBy: &otherID, TimeValue: 10}
	toCard := &models.Card{AppID: app.AppID, Code: "OWNER-TO-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, UsedBy: &ownerID}
	require.NoError(t, db.Create(fromCard).Error)
	require.NoError(t, db.Create(toCard).Error)

	_, err := service.TransferCard(app, &models.LicenseUser{UserID: ownerID}, fromCard.Code, toCard.Code, TransferRequestContext{}, time.Now())
	require.ErrorIs(t, err, ErrTransferCardForbidden)
}
