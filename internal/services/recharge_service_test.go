/******************************************************************************
 *  File: internal/services/recharge_service_test.go
 *  Description: Unit tests for recharge_service module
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
	"errors"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRechargeServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Card{}, &models.RechargeLog{}, &models.BalanceLog{}))
	return db
}

func TestRechargeServicePreviewRejectsMissingContextAndCard(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	app := &models.App{AppID: "app-recharge-preview-errors"}
	user := &models.LicenseUser{UserID: "user-recharge-preview-errors", AppID: app.AppID, Username: "preview_errors", Status: models.UserStatusActive}

	_, err := service.Preview(nil, user, "MISSING", time.Time{})
	require.EqualError(t, err, "缺少充值上下文")
	_, err = service.Preview(app, nil, "MISSING", time.Time{})
	require.EqualError(t, err, "缺少充值上下文")
	_, err = service.Preview(app, user, "MISSING", time.Time{})
	require.ErrorIs(t, err, ErrRechargeCardNotExist)
}

func TestRechargeServicePreviewAvailable(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	app := &models.App{AppID: "app-recharge-preview"}
	user := &models.LicenseUser{UserID: "user-recharge-preview", AppID: app.AppID, Username: "preview_user", Status: models.UserStatusActive, BalanceTime: 10, BalancePoints: 5}
	card := &models.Card{AppID: app.AppID, Code: "RECHARGE-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, TimeValue: 60, PointsValue: 7}
	require.NoError(t, db.Create(card).Error)

	result, err := service.Preview(app, user, card.Code, time.Now())
	require.NoError(t, err)
	require.True(t, result.CanRecharge)
	require.Empty(t, result.Reason)
	require.Equal(t, "充值卡可用", result.Message)
	require.Equal(t, 10, result.BeforeTime)
	require.Equal(t, 5, result.BeforePoints)
	require.Equal(t, 70, result.AfterTime)
	require.Equal(t, 12, result.AfterPoints)
}

func TestRechargeServicePreviewRejectsInvalidStates(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-recharge-preview-invalid"}
	user := &models.LicenseUser{UserID: "user-recharge-preview-invalid", AppID: app.AppID, Username: "preview_invalid_user", Status: models.UserStatusActive}
	expiredAt := now.Add(-time.Hour)

	loginCard := &models.Card{AppID: app.AppID, Code: "LOGIN-CARD", Type: "trial", UsageType: models.CardUsageLogin, Status: models.CardStatusUnused}
	usedCard := &models.Card{AppID: app.AppID, Code: "USED-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusRecharged}
	expiredCard := &models.Card{AppID: app.AppID, Code: "EXPIRED-CARD", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, ExpiresAt: &expiredAt}
	require.NoError(t, db.Create(loginCard).Error)
	require.NoError(t, db.Create(usedCard).Error)
	require.NoError(t, db.Create(expiredCard).Error)

	_, err := service.Preview(app, user, loginCard.Code, now)
	require.ErrorIs(t, err, ErrRechargeCardNotForRecharge)

	usedResult, err := service.Preview(app, user, usedCard.Code, now)
	require.NoError(t, err)
	require.False(t, usedResult.CanRecharge)
	require.Equal(t, "card_used", usedResult.Reason)

	expiredResult, err := service.Preview(app, user, expiredCard.Code, now)
	require.NoError(t, err)
	require.False(t, expiredResult.CanRecharge)
	require.Equal(t, "card_expired", expiredResult.Reason)

	user.Status = models.UserStatusFrozen
	accountResult, err := service.Preview(app, user, usedCard.Code, now)
	require.NoError(t, err)
	require.False(t, accountResult.CanRecharge)
	require.Equal(t, "account_unavailable", accountResult.Reason)
}

func TestRechargeServiceGrantsPermanentTimeEntitlement(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	app := &models.App{AppID: "app-recharge-permanent", BillingMode: "time"}
	user := &models.LicenseUser{UserID: "user-recharge-permanent", AppID: app.AppID, Username: "permanent_recharge", Status: models.UserStatusExpired}
	card := &models.Card{AppID: app.AppID, Code: "PERMANENT-RECHARGE", Type: models.ProductTypeTime, UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, IsPermanent: true}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(card).Error)

	result, err := service.Recharge(app, user, card.Code, RechargeRequestContext{}, time.Now())
	require.NoError(t, err)
	require.True(t, result.IsPermanent)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.True(t, storedUser.IsPermanent)
	require.Equal(t, models.UserStatusActive, storedUser.Status)
}

func TestRechargeServiceGrantsUnlimitedPointsEntitlement(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	app := &models.App{AppID: "app-recharge-unlimited", BillingMode: "points"}
	user := &models.LicenseUser{UserID: "user-recharge-unlimited", AppID: app.AppID, Username: "unlimited_recharge", Status: models.UserStatusExpired}
	card := &models.Card{AppID: app.AppID, Code: "UNLIMITED-RECHARGE", Type: models.ProductTypePoints, UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, IsUnlimitedPoints: true}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(card).Error)

	result, err := service.Recharge(app, user, card.Code, RechargeRequestContext{}, time.Now())
	require.NoError(t, err)
	require.True(t, result.IsUnlimitedPoints)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.True(t, storedUser.IsUnlimitedPoints)
	require.Zero(t, storedUser.BalancePoints)
	require.Equal(t, models.UserStatusActive, storedUser.Status)
}

func TestRechargeServiceRechargeSuccessUpdatesBalancesCardAndLog(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	useClientQueryMemoryCache(t)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-recharge-success", UserID: "owner-recharge-success"}
	user := &models.LicenseUser{UserID: "user-recharge-success", AppID: app.AppID, Username: "recharge_user", Status: models.UserStatusExpired, BalanceTime: 10, BalancePoints: 5}
	card := &models.Card{AppID: app.AppID, Code: "RECHARGE-SUCCESS", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, TimeValue: 60, PointsValue: 7}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(card).Error)
	seedClientQueryCache(t, "account:app-recharge-success:recharge_user", *user)
	seedClientQueryCache(t, "card:app-recharge-success:RECHARGE-SUCCESS", *card)

	result, err := service.Recharge(app, user, card.Code, RechargeRequestContext{DeviceID: "device", IP: "127.0.0.1", UserAgent: "agent", DeviceInfo: "Windows", ClientVersion: "1.0.0"}, now)
	require.NoError(t, err)
	requireClientQueryCacheMissing(t, "account:app-recharge-success:recharge_user")
	requireClientQueryCacheMissing(t, "card:app-recharge-success:RECHARGE-SUCCESS")
	require.Equal(t, 60, result.AddedTime)
	require.Equal(t, 7, result.AddedPoints)
	require.Equal(t, 70, result.BalanceTime)
	require.Equal(t, 12, result.BalancePoints)
	require.Equal(t, 70, user.BalanceTime)
	require.Equal(t, models.UserStatusActive, user.Status)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 70, storedUser.BalanceTime)
	require.Equal(t, 12, storedUser.BalancePoints)
	require.Equal(t, models.UserStatusActive, storedUser.Status)

	var storedCard models.Card
	require.NoError(t, db.Where("code = ?", card.Code).First(&storedCard).Error)
	require.Equal(t, models.CardStatusRecharged, storedCard.Status)
	require.NotNil(t, storedCard.UsedBy)
	require.Equal(t, user.UserID, *storedCard.UsedBy)
	require.NotNil(t, storedCard.UsedAt)

	var log models.RechargeLog
	require.NoError(t, db.Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).First(&log).Error)
	require.NotContains(t, log.CardCode, card.Code)
	require.Equal(t, "success", log.Status)
	require.Equal(t, user.UserID, log.UserID)
	require.Equal(t, 60, log.AddedTime)
	require.Equal(t, 10, log.BeforeTime)
	require.Equal(t, 70, log.AfterTime)

	var balanceLogs []models.BalanceLog
	require.NoError(t, db.Where("app_id = ? AND license_user_id = ?", app.AppID, user.UserID).Find(&balanceLogs).Error)
	require.Len(t, balanceLogs, 1)
	require.Equal(t, models.BalanceLogTypeRecharge, balanceLogs[0].Type)
	require.Equal(t, card.CardID, balanceLogs[0].RelatedID)
	require.Equal(t, "card", balanceLogs[0].RelatedType)
	require.Equal(t, 60, balanceLogs[0].TimeChange)
	require.Equal(t, 7, balanceLogs[0].PointsChange)
	require.Equal(t, 10, balanceLogs[0].BeforeTime)
	require.Equal(t, 5, balanceLogs[0].BeforePoints)
	require.Equal(t, 70, balanceLogs[0].AfterTime)
	require.Equal(t, 12, balanceLogs[0].AfterPoints)
	require.Equal(t, "owner-recharge-success", balanceLogs[0].UserID)
}

func TestRechargeServiceRechargeRollsBackWhenBalanceLedgerWriteFails(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-recharge-ledger-rollback"}
	user := &models.LicenseUser{UserID: "user-recharge-ledger-rollback", AppID: app.AppID, Username: "ledger_rollback", Status: models.UserStatusActive, BalanceTime: 10, BalancePoints: 5}
	card := &models.Card{CardID: "card-recharge-ledger-rollback", AppID: app.AppID, Code: "RECHARGE-LEDGER-ROLLBACK", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, TimeValue: 60, PointsValue: 7}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(card).Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER fail_recharge_balance_log BEFORE INSERT ON balance_logs WHEN NEW.related_id = 'card-recharge-ledger-rollback' BEGIN SELECT RAISE(ABORT, 'forced balance ledger failure'); END`).Error)

	_, err := service.Recharge(app, user, card.Code, RechargeRequestContext{}, now)
	require.Error(t, err)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 10, storedUser.BalanceTime)
	require.Equal(t, 5, storedUser.BalancePoints)

	var storedCard models.Card
	require.NoError(t, db.Where("card_id = ?", card.CardID).First(&storedCard).Error)
	require.Equal(t, models.CardStatusUnused, storedCard.Status)
	require.Nil(t, storedCard.UsedBy)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", card.CardID).Count(&balanceLogCount).Error)
	require.Zero(t, balanceLogCount)
}

func TestRechargeServiceConcurrentRechargeUsesCardOnce(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-recharge-concurrent"}
	user := &models.LicenseUser{UserID: "user-recharge-concurrent", AppID: app.AppID, Username: "concurrent_recharge_user", Status: models.UserStatusActive, BalanceTime: 10, BalancePoints: 5}
	card := &models.Card{AppID: app.AppID, Code: "RECHARGE-CONCURRENT", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, TimeValue: 60, PointsValue: 7}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(card).Error)

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := service.Recharge(app, user, card.Code, RechargeRequestContext{}, now)
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)

	successes := 0
	used := 0
	for err := range errs {
		if err == nil {
			successes++
			continue
		}
		if errors.Is(err, ErrRechargeCardAlreadyUsed) {
			used++
		}
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 7, used)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 70, storedUser.BalanceTime)
	require.Equal(t, 12, storedUser.BalancePoints)

	var storedCard models.Card
	require.NoError(t, db.Where("code = ?", card.Code).First(&storedCard).Error)
	require.Equal(t, models.CardStatusRecharged, storedCard.Status)
	require.NotNil(t, storedCard.UsedBy)
	require.Equal(t, user.UserID, *storedCard.UsedBy)

	var balanceLogCount int64
	require.NoError(t, db.Model(&models.BalanceLog{}).Where("related_id = ?", card.CardID).Count(&balanceLogCount).Error)
	require.EqualValues(t, 1, balanceLogCount)
}

func TestRechargeServiceRechargeRejectsMissingContextAndWrongCardType(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	app := &models.App{AppID: "app-recharge-context-errors"}
	user := &models.LicenseUser{UserID: "user-recharge-context-errors", AppID: app.AppID, Username: "context_errors", Status: models.UserStatusActive}
	loginCard := &models.Card{AppID: app.AppID, Code: "LOGIN-ONLY-RECHARGE", Type: "month", UsageType: models.CardUsageLogin, Status: models.CardStatusUnused}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(loginCard).Error)

	_, err := service.Recharge(nil, user, loginCard.Code, RechargeRequestContext{}, time.Time{})
	require.EqualError(t, err, "缺少充值上下文")
	_, err = service.Recharge(app, nil, loginCard.Code, RechargeRequestContext{}, time.Time{})
	require.EqualError(t, err, "缺少充值上下文")
	_, err = service.Recharge(app, user, loginCard.Code, RechargeRequestContext{}, time.Now())
	require.ErrorIs(t, err, ErrRechargeCardNotForRecharge)

	var log models.RechargeLog
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&log).Error)
	require.Equal(t, "failed", log.Status)
	require.Equal(t, "此卡密不支持充值", log.ErrorMsg)
}

func TestRechargeServiceRechargeErrorsWriteFailureLog(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	app := &models.App{AppID: "app-recharge-errors"}
	user := &models.LicenseUser{UserID: "user-recharge-errors", AppID: app.AppID, Username: "recharge_error_user", Status: models.UserStatusActive}
	expiredAt := now.Add(-time.Hour)
	expiredCard := &models.Card{AppID: app.AppID, Code: "EXPIRED-RECHARGE", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused, ExpiresAt: &expiredAt}
	bannedUser := &models.LicenseUser{UserID: "user-recharge-banned", AppID: app.AppID, Username: "banned_recharge_user", Status: models.UserStatusBanned}
	activeCard := &models.Card{AppID: app.AppID, Code: "ACTIVE-RECHARGE", Type: "month", UsageType: models.CardUsageRecharge, Status: models.CardStatusUnused}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, db.Create(expiredCard).Error)
	require.NoError(t, db.Create(activeCard).Error)

	_, err := service.Recharge(app, user, "MISSING", RechargeRequestContext{}, now)
	require.ErrorIs(t, err, ErrRechargeCardNotExist)

	_, err = service.Recharge(app, user, expiredCard.Code, RechargeRequestContext{}, now)
	require.ErrorIs(t, err, ErrRechargeCardExpired)

	_, err = service.Recharge(app, bannedUser, activeCard.Code, RechargeRequestContext{}, now)
	require.ErrorIs(t, err, ErrRechargeAccountDisabled)

	var logs []models.RechargeLog
	require.NoError(t, db.Order("created_at ASC").Find(&logs).Error)
	require.Len(t, logs, 3)
	require.Equal(t, "卡密不存在", logs[0].ErrorMsg)
	require.Equal(t, "卡密已过期", logs[1].ErrorMsg)
	require.Equal(t, "账号已被封禁，禁止充值", logs[2].ErrorMsg)
}

func TestRechargeServiceCreateRechargeLog(t *testing.T) {
	db := setupRechargeServiceTestDB(t)
	service := NewRechargeService(db)

	err := service.CreateRechargeLog(rechargeLogInput{
		AppID:        "app-create-recharge-log",
		RechargeType: "recharge",
		Target:       "target_user",
		CardCode:     "LOG-CARD",
		Ctx: RechargeRequestContext{
			DeviceID:      "device-log",
			IP:            "127.0.0.1",
			UserAgent:     "test-agent",
			DeviceInfo:    "Windows 11",
			ClientVersion: "1.0.0",
		},
		Status:       "failed",
		ErrorMsg:     "参数错误",
		UserID:       "user-log",
		Username:     "log_user",
		AddedTime:    30,
		AddedPoints:  3,
		BeforeTime:   10,
		BeforePoints: 1,
		AfterTime:    40,
		AfterPoints:  4,
	})
	require.NoError(t, err)

	var log models.RechargeLog
	require.NoError(t, db.Where("app_id = ?", "app-create-recharge-log").First(&log).Error)
	require.NotContains(t, log.CardCode, "LOG-CARD")
	require.Equal(t, "recharge", log.RechargeType)
	require.Equal(t, "target_user", log.Target)
	require.Equal(t, "device-log", log.DeviceID)
	require.Equal(t, "127.0.0.1", log.IP)
	require.Equal(t, "test-agent", log.UserAgent)
	require.Equal(t, "Windows 11", log.DeviceInfo)
	require.Equal(t, "1.0.0", log.ClientVersion)
	require.Equal(t, "failed", log.Status)
	require.Equal(t, "参数错误", log.ErrorMsg)
	require.Equal(t, "user-log", log.UserID)
	require.Equal(t, "log_user", log.Username)
	require.Equal(t, 30, log.AddedTime)
	require.Equal(t, 3, log.AddedPoints)
	require.Equal(t, 10, log.BeforeTime)
	require.Equal(t, 1, log.BeforePoints)
	require.Equal(t, 40, log.AfterTime)
	require.Equal(t, 4, log.AfterPoints)
}
