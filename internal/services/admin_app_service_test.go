/******************************************************************************
 *  File: internal/services/admin_app_service_test.go
 *  Description: Unit tests for admin_app_service module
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
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func stringPointer(value string) *string { return &value }

func setupAdminAppServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.ShopLink{},
		&models.LicenseUser{},
		&models.EndUser{}, &models.Credential{}, &models.Entitlement{}, &models.EnforcementRecord{}, &models.RedeemCode{}, &models.CoinSpend{},
		&models.Session{},
		&models.Card{},
		&models.Order{},
		&models.ShopOrderAccess{},
		&models.ShopOrderSession{},
		&models.ShopPaymentReceipt{},
		&models.OrderFulfillment{},
		&models.OrderFulfillmentReconciliationCase{},
		&models.OrderPaidTimeReconciliationCase{},
		&models.PaymentChannelReconciliationCase{},
		&models.RefundReconciliationCase{},
		&models.ShopNotificationDelivery{},
		&models.UserStorage{},
		&models.AppVersion{},
		&models.Product{},
		&models.CloudConfig{},
		&models.CloudConfigKeyReconciliationCase{},
		&models.Announcement{},
		&models.AnnouncementTask{},
		&models.AnnouncementReceipt{},
		&models.BillingOperation{},
		&models.IPBlacklist{},
		&models.UserBlacklist{},
		&models.DeviceBlacklist{},
		&models.ClientConfigNonce{},
		&models.Coupon{},
		&models.UserCoupon{},
		&models.InviteCode{},
		&models.InviteRecord{},
		&models.Device{},
		&models.UserSecurityQuestion{},
		&models.SecurityQuestionLog{},
		&models.Notification{},
		&models.EmailLog{},
		&models.SMSLog{},
		&models.CloudPushReceipt{},
		&models.CloudFunction{},
		&models.CloudFunctionTriggerReconciliationCase{},
		&models.CloudPush{},
		&models.CloudStorage{},
		&models.Promotion{},
		&models.PromotionUsage{},
		&models.ShopAnnouncement{},
		&models.SignupPolicy{},
		&models.StorePolicy{},
		&models.LevelPolicy{},
		&models.EditionBase{},
		&models.Edition{},
		&models.AppFileCleanupTask{},
		&models.ErrorCodeMapping{},
		&models.AgentAuditRecord{},
		&models.SupplyOrder{},
		&models.Refund{},
		&models.Statistics{},
		&models.LoginLog{},
		&models.ScriptErrorLog{},
		&models.RegisterLog{},
		&models.AuthQueryLog{},
		&models.TrialRecord{},
		&models.ChangePasswordLog{},
		&models.ForgetPasswordLog{},
		&models.RechargeLog{},
		&models.TransferLog{},
		&models.BalanceLog{},
		&models.ActivationLog{},
		&models.UnbindLog{},
		&models.CompensationRecord{},
		&models.SalesRecord{},
		&models.OrderAuditLog{},
		&models.VerificationCode{},
		&models.OperationLog{},
	))
	return db
}

func TestAdminAppServiceDeletePathsBlockUnsettledShopObligations(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "app-shop-delete-blocked", UserID: "owner-shop-delete-blocked", Name: "Blocked Shop", Status: "active", LifecycleState: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	order := models.Order{
		OrderID:             "order-shop-delete-blocked",
		OrderNo:             "ORDER-SHOP-DELETE-BLOCKED",
		AppID:               app.AppID,
		Status:              models.OrderStatusPending,
		Source:              "shop",
		ShopContractVersion: 1,
		PaymentInitStatus:   "ready",
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&models.ShopPaymentReceipt{
		ReceiptID:        "receipt-shop-delete-blocked",
		AppID:            app.AppID,
		OrderID:          order.OrderID,
		Provider:         "alipay",
		PaymentChannelID: "channel-shop-delete-blocked",
		ChannelScope:     "channel-shop-delete-blocked",
		TradeNo:          "trade-shop-delete-blocked",
		Currency:         "CNY",
		AmountMinor:      100,
		ReceiptKey:       "receipt-key-shop-delete-blocked",
		Status:           models.ShopPaymentReceiptStatusManualReview,
	}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{
		FulfillmentID: "fulfillment-shop-delete-blocked",
		AppID:         app.AppID,
		OrderID:       order.OrderID,
		OrderNo:       order.OrderNo,
		Status:        models.OrderFulfillmentStatusPending,
	}).Error)
	require.NoError(t, db.Create(&models.ShopNotificationDelivery{
		DeliveryID:     "notification-shop-delete-blocked",
		AppID:          app.AppID,
		OrderID:        order.OrderID,
		EventType:      "order.delivered",
		GenerationID:   "generation-shop-delete-blocked",
		MessageID:      "message-shop-delete-blocked",
		Status:         models.ShopNotificationDeliveryStatusSending,
		ClaimToken:     "claim-shop-delete-blocked",
		ClaimExpiresAt: func() *time.Time { value := now.Add(time.Minute); return &value }(),
	}).Error)

	err := service.DeleteAppCascade(app)
	require.ErrorIs(t, err, ErrAppShopObligationsUnsettled)
	var conflict *AppShopDeleteConflictError
	require.True(t, errors.As(err, &conflict))
	require.Equal(t, int64(1), conflict.Blockers.OrderCount)
	require.Equal(t, int64(1), conflict.Blockers.ReceiptCount)
	require.Equal(t, int64(1), conflict.Blockers.FulfillmentCount)
	require.Equal(t, int64(1), conflict.Blockers.ActiveClaimCount)

	var stored models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&stored).Error)
	require.Equal(t, "active", stored.LifecycleState)
}

func TestAdminAppServiceDeleteTerminalShopRecordsChildToParent(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "app-shop-delete-terminal", UserID: "owner-shop-delete-terminal", Name: "Terminal Shop", Status: "active", LifecycleState: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	order := models.Order{
		OrderID:             "order-shop-delete-terminal",
		OrderNo:             "ORDER-SHOP-DELETE-TERMINAL",
		AppID:               app.AppID,
		Status:              models.OrderStatusCancelled,
		Source:              "shop",
		ShopContractVersion: 1,
		PaymentInitStatus:   "closed",
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{
		AccessID:          "access-shop-delete-terminal",
		AppID:             app.AppID,
		OrderID:           order.OrderID,
		EmailCiphertext:   "shop-v1:not-a-real-envelope",
		EmailDigest:       strings.Repeat("a", 64),
		EmailPreview:      "bu***@example.com",
		QueryPasswordHash: "bcrypt-sha256-v1$hash",
	}).Error)
	require.NoError(t, db.Create(&models.ShopOrderSession{
		SessionID: "session-shop-delete-terminal",
		AppID:     app.AppID,
		OrderID:   order.OrderID,
		TokenHash: strings.Repeat("b", 64),
		ExpiresAt: now.Add(-time.Minute),
	}).Error)
	require.NoError(t, db.Create(&models.ShopPaymentReceipt{
		ReceiptID:        "receipt-shop-delete-terminal",
		AppID:            app.AppID,
		OrderID:          order.OrderID,
		Provider:         "alipay",
		PaymentChannelID: "channel-shop-delete-terminal",
		ChannelScope:     "channel-shop-delete-terminal",
		TradeNo:          "trade-shop-delete-terminal",
		Currency:         "CNY",
		AmountMinor:      100,
		ReceiptKey:       "receipt-key-shop-delete-terminal",
		Status:           models.ShopPaymentReceiptStatusVerified,
	}).Error)
	cardID := "card-shop-delete-terminal"
	fulfillmentID := "fulfillment-shop-delete-terminal"
	require.NoError(t, db.Create(&models.Card{CardID: cardID, AppID: app.AppID, Code: "CARD-SHOP-DELETE-TERMINAL", Type: models.ProductTypeTime, Status: models.CardStatusDisabled, Source: "shop", SourceFulfillmentID: &fulfillmentID}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{
		FulfillmentID: fulfillmentID,
		AppID:         app.AppID,
		OrderID:       order.OrderID,
		OrderNo:       order.OrderNo,
		CardID:        &cardID,
		Status:        models.OrderFulfillmentStatusCancelled,
	}).Error)
	require.NoError(t, db.Create(&models.ShopNotificationDelivery{
		DeliveryID:   "notification-shop-delete-terminal",
		AppID:        app.AppID,
		OrderID:      order.OrderID,
		EventType:    "order.refunded",
		GenerationID: "generation-shop-delete-terminal",
		MessageID:    "message-shop-delete-terminal",
		Status:       models.ShopNotificationDeliveryStatusSent,
	}).Error)
	require.NoError(t, db.Create(&models.Refund{
		RefundID:          "refund-shop-delete-terminal",
		RefundNo:          "REFUND-SHOP-DELETE-TERMINAL",
		OrderID:           order.OrderID,
		OrderNo:           order.OrderNo,
		AppID:             app.AppID,
		RefundAmount:      1,
		Currency:          "CNY",
		RefundAmountMinor: 100,
		ShopOrderKey:      stringPointer(order.OrderID),
		Status:            models.RefundStatusSuccess,
	}).Error)

	require.NoError(t, service.DeleteAppCascade(app))
	for name, model := range map[string]interface{}{
		"accesses":      &models.ShopOrderAccess{},
		"sessions":      &models.ShopOrderSession{},
		"receipts":      &models.ShopPaymentReceipt{},
		"fulfillments":  &models.OrderFulfillment{},
		"notifications": &models.ShopNotificationDelivery{},
		"refunds":       &models.Refund{},
		"orders":        &models.Order{},
		"cards":         &models.Card{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Where("app_id = ?", app.AppID).Count(&count).Error, name)
		require.Zero(t, count, name)
	}
}

func TestAdminAppServiceDeletePathsBlockActiveTerminalRefundClaim(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now().UTC()
	app := &models.App{
		AppID: "app-shop-refund-claim", UserID: "owner-shop-refund-claim",
		Name: "Refund Claim Shop", Status: "active", LifecycleState: "active",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	order := &models.Order{
		OrderID: "order-shop-refund-claim", OrderNo: "ORDER-SHOP-REFUND-CLAIM",
		AppID: app.AppID, Status: models.OrderStatusRefunded, Source: "shop",
		ShopContractVersion: 1, PaymentInitStatus: "closed",
	}
	require.NoError(t, db.Create(order).Error)
	claimExpiresAt := now.Add(time.Minute)
	require.NoError(t, db.Create(&models.Refund{
		RefundID: "refund-shop-active-claim", RefundNo: "REFUND-SHOP-ACTIVE-CLAIM",
		OrderID: order.OrderID, OrderNo: order.OrderNo, AppID: app.AppID,
		RefundAmount: 1, Currency: "CNY", RefundAmountMinor: 100,
		ShopOrderKey: stringPointer(order.OrderID), Status: models.RefundStatusSuccess,
		ClaimToken: "active-refund-claim", ClaimExpiresAt: &claimExpiresAt,
	}).Error)

	err := service.DeleteAppCascade(app)
	var conflict *AppShopDeleteConflictError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, int64(1), conflict.Blockers.ActiveClaimCount)
	var stored models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&stored).Error)
}

func TestAdminAppServiceCreateAndRead(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	app := &models.App{
		AppID:           "admin-app-create",
		UserID:          "admin-create",
		Name:            "Create App",
		Status:          "active",
		MarketEnabled:   true,
		EncryptionMode:  "plain",
		LoginMode:       "account",
		BillingMode:     "time",
		SecretKey:       "",
		ObfuscationKey:  "",
		MLKEMPrivateKey: "",
		EdPrivateKey:    "",
	}

	require.NoError(t, service.CreateApp(app))

	reloaded, err := service.GetAppByID("admin-app-create")
	require.NoError(t, err)
	require.Equal(t, "Create App", reloaded.Name)

	owned, err := service.GetAppForUser("admin-app-create", "admin-create")
	require.NoError(t, err)
	require.Equal(t, "admin-create", owned.UserID)

	exists, err := service.AppExists("admin-app-create")
	require.NoError(t, err)
	require.True(t, exists)
}

func TestAdminAppServiceCreateAppAppendsToEndOfList(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)

	first := &models.App{AppID: "append-app-1", UserID: "append-owner", Name: "First", Status: "active"}
	second := &models.App{AppID: "append-app-2", UserID: "append-owner", Name: "Second", Status: "active"}
	require.NoError(t, service.CreateApp(first))
	require.NoError(t, service.CreateApp(second))

	// 新应用分配递增 sort_order，追加到列表末尾而不是插入顶部。
	var firstReloaded models.App
	require.NoError(t, db.Where("app_id = ?", "append-app-1").First(&firstReloaded).Error)
	require.Equal(t, 1, firstReloaded.SortOrder)
	var secondReloaded models.App
	require.NoError(t, db.Where("app_id = ?", "append-app-2").First(&secondReloaded).Error)
	require.Equal(t, 2, secondReloaded.SortOrder)

	apps, err := service.ListAppsForUser("append-owner")
	require.NoError(t, err)
	require.Len(t, apps, 2)
	require.Equal(t, "append-app-1", apps[0].AppID)
	require.Equal(t, "append-app-2", apps[1].AppID)
}

func TestAdminAppServiceBackfillsMissingShopKeyOnRead(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	app := &models.App{
		AppID:  "admin-app-missing-shop-key",
		UserID: "admin-shop-key",
		Name:   "Missing Shop Key",
		Status: "active",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)

	owned, err := service.GetAppForUser("admin-app-missing-shop-key", "admin-shop-key")
	require.NoError(t, err)
	require.NotNil(t, owned.ShopKey)
	require.NotEmpty(t, *owned.ShopKey)

	var reloaded models.App
	require.NoError(t, db.Where("app_id = ?", "admin-app-missing-shop-key").First(&reloaded).Error)
	require.NotNil(t, reloaded.ShopKey)
	require.Equal(t, *owned.ShopKey, *reloaded.ShopKey)
	require.Regexp(t, `^[a-z0-9]{4}-[a-z0-9]{4}$`, *owned.ShopKey)
	require.Nil(t, owned.LegacyShopKey)
}

func TestAdminAppServiceMigratesLegacyLongShopKeyOnRead(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	legacyKey := "d35448d1835a416896187076a71bbeff"
	app := &models.App{
		AppID:     "admin-app-long-shop-key",
		UserID:    "admin-long-shop-key",
		Name:      "Long Shop Key",
		Status:    "active",
		ShopKey:   &legacyKey,
		CreatedAt: time.Now(),
	}
	require.NoError(t, db.Create(app).Error)

	owned, err := service.GetAppForUser("admin-app-long-shop-key", "admin-long-shop-key")
	require.NoError(t, err)
	require.NotNil(t, owned.ShopKey)
	require.Regexp(t, `^[a-z0-9]{4}-[a-z0-9]{4}$`, *owned.ShopKey)
	require.NotEqual(t, legacyKey, *owned.ShopKey)
	require.NotNil(t, owned.LegacyShopKey)
	require.Equal(t, legacyKey, *owned.LegacyShopKey)
}

func TestAdminAppServiceRegenerateShopKeyKeepsLegacyLongKey(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	legacyKey := "d35448d1835a416896187076a71bbeff"
	customAlias := "demo"
	require.NoError(t, db.Create(&models.App{
		AppID:         "alias-regenerate",
		UserID:        "alias-regenerate-owner",
		Name:          "Alias Regenerate",
		Status:        "active",
		ShopKey:       &customAlias,
		LegacyShopKey: &legacyKey,
	}).Error)

	updated, err := service.RegenerateShopKey("alias-regenerate", "alias-regenerate-owner")
	require.NoError(t, err)
	require.NotNil(t, updated.ShopKey)
	require.Regexp(t, `^[a-z0-9]{4}-[a-z0-9]{4}$`, *updated.ShopKey)
	require.NotEqual(t, customAlias, *updated.ShopKey)
	require.NotNil(t, updated.LegacyShopKey)
	require.Equal(t, legacyKey, *updated.LegacyShopKey)
}

func TestAdminAppServiceListAndStats(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "app-stats-1", UserID: "admin-stats", Name: "Stats 1", Status: "active", CreatedAt: now.Add(-time.Hour)},
		{AppID: "app-stats-2", UserID: "admin-stats", Name: "Stats 2", Status: "active", CreatedAt: now},
		{AppID: "app-other", UserID: "other-admin", Name: "Other", Status: "active", CreatedAt: now},
	}).Error)
	require.NoError(t, db.Create(&[]models.EndUser{
		{EndUserID: "end-user-1", AppID: "app-stats-1", Mode: models.EndUserModeOneCard, CreatedAt: now},
		{EndUserID: "end-user-2", AppID: "app-stats-1", Mode: models.EndUserModeOneCard, CreatedAt: now},
		{EndUserID: "end-user-other", AppID: "app-other", Mode: models.EndUserModeOneCard, CreatedAt: now},
	}).Error)
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "session-online", AppID: "app-stats-1", UserID: "end-user-1", SessionToken: "token-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-stale", AppID: "app-stats-1", UserID: "end-user-2", SessionToken: "token-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-time.Hour)},
	}).Error)

	apps, err := service.ListAppsForUser("admin-stats")
	require.NoError(t, err)
	require.Len(t, apps, 2)
	require.Equal(t, "app-stats-2", apps[0].AppID)

	stats, err := service.GetAppStats([]string{"app-stats-1", "app-stats-2"}, now.Add(-time.Minute))
	require.NoError(t, err)
	require.Equal(t, []AdminAppStats{
		{AppID: "app-stats-1", UserCount: 2, OnlineCount: 1},
		{AppID: "app-stats-2"},
	}, stats)
}

func TestAdminAppServiceSortAppsForUser(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	require.NoError(t, db.Create(&[]models.App{
		{AppID: "sort-app-1", UserID: "sort-owner", Name: "First", SortOrder: 0},
		{AppID: "sort-app-2", UserID: "sort-owner", Name: "Second", SortOrder: 1},
		{AppID: "sort-other", UserID: "other-owner", Name: "Other", SortOrder: 0},
	}).Error)

	err := service.SortApps("sort-owner", []AppSortOrder{
		{AppID: "sort-app-2", SortOrder: 0},
		{AppID: "sort-app-1", SortOrder: 1},
	})
	require.NoError(t, err)

	apps, err := service.ListAppsForUser("sort-owner")
	require.NoError(t, err)
	require.Equal(t, []string{"sort-app-2", "sort-app-1"}, []string{apps[0].AppID, apps[1].AppID})

	err = service.SortApps("sort-owner", []AppSortOrder{{AppID: "sort-other", SortOrder: 0}})
	require.Error(t, err)
}

func TestAdminAppServiceListAppsUsesLatestReleasedVersion(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now()
	require.NoError(t, db.Create(&models.App{
		AppID:     "app-latest-version",
		UserID:    "admin-latest-version",
		Name:      "Latest Version",
		Status:    "active",
		Version:   "1.0.0",
		CreatedAt: now,
	}).Error)
	require.NoError(t, db.Create(&[]models.AppVersion{
		{
			ID:          "version-old",
			AppID:       "app-latest-version",
			UserID:      "admin-latest-version",
			Version:     "1.0.0",
			VersionCode: 10000,
			VersionKey:  "version-key-old",
			Status:      models.AppVersionStatusActive,
			SortOrder:   1,
			CreatedAt:   now.Add(-time.Hour),
		},
		{
			ID:          "version-new",
			AppID:       "app-latest-version",
			UserID:      "admin-latest-version",
			Version:     "2.3.0",
			VersionCode: 20300,
			VersionKey:  "version-key-new",
			Status:      models.AppVersionStatusActive,
			SortOrder:   2,
			CreatedAt:   now,
		},
	}).Error)

	apps, err := service.ListAppsForUser("admin-latest-version")
	require.NoError(t, err)
	require.Len(t, apps, 1)
	require.Equal(t, "2.3.0", apps[0].Version)
}

func TestAdminAppServiceUpdateSaveAndStatus(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	require.NoError(t, db.Create(&models.App{
		AppID:  "app-update",
		UserID: "admin-update",
		Name:   "Before",
		Status: "active",
	}).Error)

	app, err := service.GetAppForUser("app-update", "admin-update")
	require.NoError(t, err)
	require.NoError(t, service.UpdateApp(app, map[string]interface{}{"name": "After"}))

	reloaded, err := service.GetAppForUser("app-update", "admin-update")
	require.NoError(t, err)
	require.Equal(t, "After", reloaded.Name)

	reloaded.SecretKey = "new-secret"
	require.NoError(t, service.SaveApp(reloaded))

	rows, err := service.UpdateAppStatus("app-update", "admin-update", "inactive")
	require.NoError(t, err)
	require.Equal(t, int64(1), rows)

	reloaded, err = service.GetAppForUser("app-update", "admin-update")
	require.NoError(t, err)
	require.Equal(t, "inactive", reloaded.Status)
}

func TestAdminAppServiceDeleteBlockersAndCascade(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	require.NoError(t, db.Create(&models.App{AppID: "app-delete", UserID: "admin-delete", Name: "Delete", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.UserStorage{ID: "storage-delete", AppID: "app-delete", LicenseUserID: "delete-user", Key: "file", Value: "content"}).Error)
	require.NoError(t, db.Create(&models.OperationLog{LogID: "operation-delete", AppID: "app-delete", UserID: "admin-delete", Module: "app", Action: "delete", Success: true}).Error)

	app, err := service.GetAppForUser("app-delete", "admin-delete")
	require.NoError(t, err)
	require.NoError(t, service.DeleteAppCascade(app))

	_, err = service.GetAppForUser("app-delete", "admin-delete")
	require.Error(t, err)

	var storageCount int64
	require.NoError(t, db.Model(&models.UserStorage{}).Where("app_id = ?", "app-delete").Count(&storageCount).Error)
	require.Equal(t, int64(0), storageCount)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("app_id = ?", "app-delete").Count(&logCount).Error)
	require.Equal(t, int64(0), logCount)
}

func TestAdminAppServiceDeleteAppCascadeRemovesCloudResourcesAndCreatesCleanupTasks(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-delete-cloud-resources", UserID: "admin-delete-cloud", Name: "Delete Cloud Resources", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function-delete-cloud", AppID: app.AppID, UserID: app.UserID, Name: "cleanup", Status: models.CloudFunctionStatusActive}).Error)
	require.NoError(t, db.Create(&models.CloudPush{ID: "push-delete-cloud", AppID: app.AppID, UserID: app.UserID, Title: "cleanup", TargetType: "all", Status: models.CloudPushStatusPending}).Error)
	require.NoError(t, db.Create(&models.CloudStorage{ID: "storage-delete-cloud", AppID: app.AppID, UserID: app.UserID, Name: "cleanup.txt", Path: "apps/" + app.AppID + "/cleanup.txt"}).Error)
	require.NoError(t, db.Create(&models.CloudConfigKeyReconciliationCase{AppID: app.AppID, Key: "cleanup_key", ConfigIDs: "cleanup-a,cleanup-b", Status: models.CloudConfigKeyReconciliationStatusPending}).Error)
	require.NoError(t, db.Create(&models.ShopLink{ID: "shop-delete-cloud", AppID: app.AppID, OwnerType: models.ShopLinkOwnerAdmin, OwnerID: app.UserID, Sequence: 1, RawKey: "shop-delete-cloud-raw", PublicCode: "shop-delete-cloud-public"}).Error)
	require.NoError(t, db.Create(&models.AnnouncementReceipt{ReceiptID: "receipt-delete-cloud", AppID: app.AppID, AnnouncementID: "announcement-delete-cloud", UserID: "user-delete-cloud"}).Error)
	require.NoError(t, db.Create(&models.BillingOperation{OperationID: "billing-delete-cloud", AppID: app.AppID, UserID: "user-delete-cloud", IdempotencyKey: "delete-cloud", Type: models.BillingOperationTypeDeductPoints, Status: models.BillingOperationStatusSuccess}).Error)
	require.NoError(t, db.Create(&models.ClientConfigNonce{ID: "nonce-delete-cloud", AppID: app.AppID, NonceHash: "delete-cloud-nonce"}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion-delete-cloud", AppID: app.AppID, Name: "Delete Cloud Promotion", Type: models.PromotionTypeDiscount, UserID: app.UserID}).Error)
	require.NoError(t, db.Create(&models.ActivationLog{LogID: "activation-delete-cloud", AppID: app.AppID, CardID: "card-delete-cloud", LicenseUserID: "user-delete-cloud", UserID: app.UserID}).Error)
	require.NoError(t, db.Create(&models.UnbindLog{UnbindLogID: "unbind-delete-cloud", AppID: app.AppID, LicenseUserID: "user-delete-cloud", UserID: app.UserID}).Error)
	require.NoError(t, db.Create(&models.CompensationRecord{RecordID: "compensation-delete-cloud", AppID: app.AppID, LicenseUserID: "user-delete-cloud", UserID: app.UserID}).Error)
	require.NoError(t, db.Create(&models.SalesRecord{RecordID: "sales-delete-cloud", AppID: app.AppID, UserID: app.UserID}).Error)

	require.NoError(t, service.DeleteAppCascade(app))

	for name, model := range map[string]any{
		"cloud_functions": &models.CloudFunction{},
		"cloud_function_trigger_reconciliation_cases": &models.CloudFunctionTriggerReconciliationCase{},
		"cloud_pushes":                          &models.CloudPush{},
		"cloud_storage":                         &models.CloudStorage{},
		"cloud_config_key_reconciliation_cases": &models.CloudConfigKeyReconciliationCase{},
		"shop_links":                            &models.ShopLink{},
		"announcement_receipts":                 &models.AnnouncementReceipt{},
		"billing_operations":                    &models.BillingOperation{},
		"client_config_nonces":                  &models.ClientConfigNonce{},
		"promotions":                            &models.Promotion{},
		"activation_logs":                       &models.ActivationLog{},
		"unbind_logs":                           &models.UnbindLog{},
		"compensation_records":                  &models.CompensationRecord{},
		"sales_records":                         &models.SalesRecord{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Where("app_id = ?", app.AppID).Count(&count).Error, name)
		require.Zero(t, count, name)
	}

	var tasks []models.AppFileCleanupTask
	require.NoError(t, db.Where("app_id = ?", app.AppID).Order("resource_type ASC").Find(&tasks).Error)
	require.Len(t, tasks, 2)
	require.Equal(t, []string{
		models.AppFileCleanupResourceCloudStorage,
		models.AppFileCleanupResourceVersionUpload,
	}, []string{tasks[0].ResourceType, tasks[1].ResourceType})
	for _, task := range tasks {
		require.Equal(t, models.AppFileCleanupStatusCompleted, task.Status)
	}
}

func TestAdminAppServiceDeleteAppCascadeRollsBackWhenCleanupTasksCannotPersist(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.CloudFunction{}))
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-delete-rollback", UserID: "admin-delete-rollback", Name: "Delete Rollback", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function-delete-rollback", AppID: app.AppID, UserID: app.UserID, Name: "cleanup", Status: models.CloudFunctionStatusActive}).Error)

	require.Error(t, service.DeleteAppCascade(app))

	var appCount int64
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Count(&appCount).Error)
	require.EqualValues(t, 1, appCount)
	var functionCount int64
	require.NoError(t, db.Model(&models.CloudFunction{}).Where("app_id = ?", app.AppID).Count(&functionCount).Error)
	require.EqualValues(t, 1, functionCount)
}

func TestAdminAppServiceDeleteAppCascadeRemovesLinkedRecords(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now()
	app := &models.App{AppID: "app-force-delete", UserID: "admin-force-delete", Name: "Force Delete", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "force-user", AppID: app.AppID, Username: "force", PasswordHash: "hash", Status: models.UserStatusActive}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "force-card", AppID: app.AppID, Code: "FORCE-CARD", Type: "month", Status: models.CardStatusUnused}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "force-order", AppID: app.AppID, OrderNo: "FORCE-ORDER", UserID: "force-user", Username: "force", Status: models.OrderStatusPaid}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "force-session", AppID: app.AppID, UserID: "force-user", SessionToken: "force-token", LastHeartbeatAt: now, Status: models.SessionStatusOnline}).Error)
	require.NoError(t, db.Create(&models.CloudConfig{ID: "force-cloud", AppID: app.AppID, UserID: app.UserID, Key: "feature", Value: "on", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.CloudConfigKeyReconciliationCase{AppID: app.AppID, Key: "feature", ConfigIDs: "force-cloud,force-cloud-history", Status: models.CloudConfigKeyReconciliationStatusPending}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "force-announcement", AppID: app.AppID, UserID: app.UserID, Title: "Notice", Type: models.AnnouncementTypePopup, Status: models.AnnouncementStatusDraft}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "force-product", AppID: app.AppID, Name: "Product", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.Refund{RefundID: "force-refund", AppID: app.AppID, OrderID: "force-order", OrderNo: "FORCE-ORDER", RefundNo: "FORCE-REFUND", RefundAmount: 10, Status: models.RefundStatusPending}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillmentReconciliationCase{CaseID: "force-fulfillment-case", OrderID: "force-order", OrderNo: "FORCE-ORDER", AppID: app.AppID, OriginalStatus: models.OrderFulfillmentStatusPending, Reason: "review"}).Error)
	require.NoError(t, db.Create(&models.OrderPaidTimeReconciliationCase{CaseID: "force-paid-time-case", OrderID: "force-order", OrderNo: "FORCE-ORDER", AppID: app.AppID, OriginalPaidAt: "legacy", Reason: "review"}).Error)
	require.NoError(t, db.Create(&models.PaymentChannelReconciliationCase{CaseID: "force-channel-case", OrderID: "force-order", OrderNo: "FORCE-ORDER", AppID: app.AppID, Reason: "review"}).Error)
	require.NoError(t, db.Create(&models.RefundReconciliationCase{CaseID: "force-refund-case", OrderID: "force-order", OrderNo: "FORCE-ORDER", AppID: app.AppID, OriginalStatus: models.OrderStatusRefunded, Reason: "review"}).Error)
	require.NoError(t, db.Create(&models.PromotionUsage{UsageID: "force-promotion-usage", PromotionID: "force-promotion", AppID: app.AppID, OrderID: "force-order", Status: models.PromotionUsageStatusConsumed}).Error)
	require.NoError(t, db.Create(&models.ShopAnnouncement{AppID: app.AppID, Content: "notice"}).Error)
	require.NoError(t, db.Create(&models.SignupPolicy{AppID: app.AppID, SignupMode: models.SignupModeScan}).Error)
	require.NoError(t, db.Create(&models.StorePolicy{AppID: app.AppID, RefundWindowHours: 24}).Error)
	require.NoError(t, db.Create(&models.LevelPolicy{AppID: app.AppID, LevelCount: 5, Strategy: models.LevelStrategyGentle}).Error)
	require.NoError(t, db.Create(&models.EditionBase{AppID: app.AppID, FeatCodes: "export"}).Error)
	require.NoError(t, db.Create(&models.Edition{EditionID: "force-edition", AppID: app.AppID, Rank: 1, Code: "pro", Name: "Pro", Kind: models.EditionKindSale}).Error)
	require.NoError(t, db.Create(&models.SupplyOrder{AppID: app.AppID, UserID: app.UserID, AgentID: "force-agent", AgentName: "Agent", ProductID: "force-product", ProductName: "Product", ProductType: models.ProductTypeTime, Quantity: 1, Status: models.SupplyOrderStatusPending}).Error)
	require.NoError(t, db.Create(&models.AuthQueryLog{LogID: "force-auth-log", AppID: app.AppID, QueryType: "account", Target: "force", Status: "success"}).Error)
	require.NoError(t, db.Create(&models.OperationLog{LogID: "force-operation-log", AppID: app.AppID, UserID: app.UserID, Module: "app", Action: "delete", Success: true}).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "force-function", AppID: app.AppID, UserID: app.UserID, Name: "cleanup", Status: models.CloudFunctionStatusActive}).Error)
	require.NoError(t, db.Create(&models.CloudPush{ID: "force-push", AppID: app.AppID, UserID: app.UserID, Title: "cleanup", TargetType: "all", Status: models.CloudPushStatusPending}).Error)
	require.NoError(t, db.Create(&models.CloudStorage{ID: "force-storage", AppID: app.AppID, UserID: app.UserID, Name: "cleanup.txt", Path: "apps/" + app.AppID + "/cleanup.txt"}).Error)
	require.NoError(t, db.Create(&models.ShopLink{ID: "force-shop", AppID: app.AppID, OwnerType: models.ShopLinkOwnerAdmin, OwnerID: app.UserID, Sequence: 1, RawKey: "force-shop-raw", PublicCode: "force-shop-public"}).Error)
	identity, err := NewIdentityService(db).CreateEndUser(CreateEndUserInput{AppID: app.AppID, Mode: models.EndUserModeOAuthID, Now: now})
	require.NoError(t, err)
	_, err = NewEnforcementService(db).Hold(app.AppID, identity.EndUser.EndUserID, now)
	require.NoError(t, err)
	_, err = mintRedeemCodesInTx(db, MintInput{AppID: app.AppID, PurchaseID: "force-order", Kind: models.RedeemCodeKindPaid, Count: 1, ExpiresAt: now.Add(time.Hour), Now: now})
	require.NoError(t, err)
	spender := identity.EndUser.EndUserID
	require.NoError(t, db.Create(&models.CoinSpend{SpendID: "force-spend", EndUserID: &spender, AppID: app.AppID, OpID: "op-1", Amount: 1, CreatedAt: now}).Error)

	require.NoError(t, service.DeleteAppCascade(app))

	for name, model := range map[string]any{
		"apps":                                   &models.App{},
		"end_users":                              &models.EndUser{},
		"credentials":                            &models.Credential{},
		"entitlements":                           &models.Entitlement{},
		"enforcement_records":                    &models.EnforcementRecord{},
		"redeem_codes":                           &models.RedeemCode{},
		"coin_spends":                            &models.CoinSpend{},
		"license_users":                          &models.LicenseUser{},
		"cards":                                  &models.Card{},
		"orders":                                 &models.Order{},
		"sessions":                               &models.Session{},
		"cloud_configs":                          &models.CloudConfig{},
		"cloud_config_key_reconciliation_cases":  &models.CloudConfigKeyReconciliationCase{},
		"cloud_functions":                        &models.CloudFunction{},
		"cloud_pushes":                           &models.CloudPush{},
		"cloud_storage":                          &models.CloudStorage{},
		"shop_links":                             &models.ShopLink{},
		"announcements":                          &models.Announcement{},
		"products":                               &models.Product{},
		"refunds":                                &models.Refund{},
		"order_fulfillment_reconciliation_cases": &models.OrderFulfillmentReconciliationCase{},
		"order_paid_time_reconciliation_cases":   &models.OrderPaidTimeReconciliationCase{},
		"payment_channel_reconciliation_cases":   &models.PaymentChannelReconciliationCase{},
		"refund_reconciliation_cases":            &models.RefundReconciliationCase{},
		"promotion_usages":                       &models.PromotionUsage{},
		"shop_announcements":                     &models.ShopAnnouncement{},
		"signup_policies":                        &models.SignupPolicy{},
		"store_policies":                         &models.StorePolicy{},
		"level_policies":                         &models.LevelPolicy{},
		"edition_bases":                          &models.EditionBase{},
		"editions":                               &models.Edition{},
		"supply_orders":                          &models.SupplyOrder{},
		"auth_query_logs":                        &models.AuthQueryLog{},
		"operation_logs":                         &models.OperationLog{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Where("app_id = ?", app.AppID).Count(&count).Error, name)
		require.Equal(t, int64(0), count, name)
	}

	var cleanupTaskCount int64
	require.NoError(t, db.Model(&models.AppFileCleanupTask{}).Where("app_id = ?", app.AppID).Count(&cleanupTaskCount).Error)
	require.EqualValues(t, 2, cleanupTaskCount)
	var completedCleanupTaskCount int64
	require.NoError(t, db.Model(&models.AppFileCleanupTask{}).Where("app_id = ? AND status = ?", app.AppID, models.AppFileCleanupStatusCompleted).Count(&completedCleanupTaskCount).Error)
	require.EqualValues(t, 2, completedCleanupTaskCount)
}

func TestAdminAppServiceDeleteAppCascadeSkipsMissingOptionalTables(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.AppFileCleanupTask{},
		&models.LicenseUser{},
		&models.Card{},
		&models.Order{},
	))
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-force-missing-tables", UserID: "admin-force", Name: "Missing Optional Tables", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "missing-user", AppID: app.AppID, Username: "missing", PasswordHash: "hash", Status: models.UserStatusActive}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "missing-card", AppID: app.AppID, Code: "MISSING-CARD", Type: "month", Status: models.CardStatusUnused}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "missing-order", AppID: app.AppID, OrderNo: "MISSING-ORDER", UserID: "missing-user", Username: "missing", Status: models.OrderStatusPaid}).Error)

	require.NoError(t, service.DeleteAppCascade(app))

	var appCount int64
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Count(&appCount).Error)
	require.Equal(t, int64(0), appCount)
}

func TestAdminAppServiceCreateOperationLog(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)

	require.NoError(t, service.CreateOperationLog(&models.OperationLog{
		LogID:   "operation-create",
		AppID:   "app-log",
		UserID:  "admin-log",
		Module:  "app",
		Action:  "get_secrets",
		Detail:  "获取应用密钥",
		Success: true,
	}))

	var log models.OperationLog
	require.NoError(t, db.Where("log_id = ?", "operation-create").First(&log).Error)
	require.Equal(t, "get_secrets", log.Action)
}

func TestAdminAppServiceResetAppSecretRotatesAndAudits(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-reset-secret", UserID: "owner-reset-secret", Name: "Reset Secret", Status: "active", LifecycleState: "active", EncryptionMode: "lightweight"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)

	result, err := service.ResetAppSecret(ResetAppSecretRequest{AppID: app.AppID, UserID: app.UserID, Type: "lightweight", Reason: "rotate compromised secret", IP: "127.0.0.1", UserAgent: "test"})
	require.NoError(t, err)
	require.Equal(t, app.AppID, result.AppID)
	require.Equal(t, "lightweight", result.Type)
	require.NotEmpty(t, result.SecretKey)

	var audit models.OperationLog
	require.NoError(t, db.Where("app_id = ? AND action = ?", app.AppID, "regenerate_secrets").First(&audit).Error)
	require.True(t, audit.Success)
	require.Contains(t, audit.Detail, "rotate compromised secret")
	require.Contains(t, audit.Detail, "lightweight")

	var stored models.App
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).First(&stored, "app_id = ?", app.AppID).Error)
	require.NotEmpty(t, stored.SecretKeyEncrypted)
	require.Empty(t, stored.SecretKey)
}

func TestAdminAppServiceResetAppSecretRollsBackWhenAuditWriteFails(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-reset-secret-audit-failure", UserID: "owner-reset-secret-audit-failure", Name: "Reset Secret Audit Failure", Status: "active", LifecycleState: "active", EncryptionMode: "lightweight"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	originalSecret := app.SecretKeyEncrypted
	callbackName := "test_fail_reset_secret_audit"
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Name == "OperationLog" {
			_ = tx.AddError(errors.New("forced audit write failure"))
		}
	}))
	t.Cleanup(func() { _ = db.Callback().Create().Remove(callbackName) })

	_, err := service.ResetAppSecret(ResetAppSecretRequest{AppID: app.AppID, UserID: app.UserID, Type: "lightweight", Reason: "audit failure"})
	require.ErrorContains(t, err, "forced audit write failure")

	var stored models.App
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).First(&stored, "app_id = ?", app.AppID).Error)
	require.Equal(t, originalSecret, stored.SecretKeyEncrypted)
	var auditCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("app_id = ? AND action = ?", app.AppID, "regenerate_secrets").Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestAdminAppServiceResetAppSecretRejectsUnsupportedType(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	_, err := service.ResetAppSecret(ResetAppSecretRequest{AppID: "app-reset-secret", UserID: "owner", Type: "appid"})
	require.ErrorIs(t, err, ErrInvalidAppSecretType)
}
