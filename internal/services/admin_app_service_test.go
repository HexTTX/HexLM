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
	"fmt"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/termsession"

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
		&models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.Entitlement{}, &models.EnforcementRecord{}, &models.RedeemCode{}, &models.CoinSpend{}, &models.TimeSpend{},
		&models.RiskSignal{}, &models.Organization{}, &models.SeatGrant{}, &models.SeatLog{},
		&models.Session{},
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
		&models.Version{},
		&models.Product{},
		&models.CloudConfig{},
		&models.CloudConfigKeyReconciliationCase{},
		&models.CloudFunction{},
		&models.CloudFunctionTriggerReconciliationCase{},
		&models.PushMessage{},
		&models.PushSend{},
		&models.ReachSceneText{},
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
		&models.SupplyOrder{},
		&models.Refund{},
		&models.LoginLog{},
		&models.ScriptErrorLog{},
		&models.BalanceLog{},
		&models.SalesRecord{},
		&models.OrderAuditLog{},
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
	require.NoError(t, db.Create(&models.OrderFulfillment{
		FulfillmentID: fulfillmentID,
		AppID:         app.AppID,
		OrderID:       order.OrderID,
		OrderNo:       order.OrderNo,
		RedeemCodeID:  &cardID,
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
		AppID:         "admin-app-create",
		UserID:        "admin-create",
		Name:          "Create App",
		Status:        "active",
		MarketEnabled: true,
		LoginMode:     "account",
		BillingMode:   "time",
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
	seedTerminalSessions(t, useSessionStore(t), []models.Session{
		{SessionID: "session-online", AppID: "app-stats-1", UserID: "end-user-1", SessionToken: "token-online", Status: models.SessionStatusOnline, LastHeartbeatAt: now},
		{SessionID: "session-stale", AppID: "app-stats-1", UserID: "end-user-2", SessionToken: "token-stale", Status: models.SessionStatusOnline, LastHeartbeatAt: now.Add(-time.Hour)},
	}...)

	apps, err := service.ListAppsForUser("admin-stats")
	require.NoError(t, err)
	require.Len(t, apps, 2)
	require.Equal(t, "app-stats-2", apps[0].AppID)

	stats, err := service.GetAppStats([]string{"app-stats-1", "app-stats-2"}, now)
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
		CreatedAt: now,
	}).Error)
	require.NoError(t, db.Create(&[]models.Version{
		{VersionID: "vr-old1-old1", AppID: "app-latest-version", VersionNumber: "1.0.0", VersionCode: 10000,
			PublicKey: "hlmv1:old", PrivateKey: "sealed", Status: models.VersionStatusActive, CreatedAt: now.Add(-time.Hour)},
		{VersionID: "vr-new1-new1", AppID: "app-latest-version", VersionNumber: "2.3.0", VersionCode: 20300,
			PublicKey: "hlmv1:new", PrivateKey: "sealed", Status: models.VersionStatusActive, CreatedAt: now},
		{VersionID: "vr-rev1-rev1", AppID: "app-latest-version", VersionNumber: "3.0.0", VersionCode: 30000,
			PublicKey: "hlmv1:rev", PrivateKey: "sealed", Status: models.VersionStatusRevoked, CreatedAt: now},
	}).Error)

	apps, err := service.ListAppsForUser("admin-latest-version")
	require.NoError(t, err)
	require.Len(t, apps, 1)
	require.Equal(t, "2.3.0", apps[0].LatestVersion, "a revoked version is never the latest")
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

	reloaded.Description = "saved"
	require.NoError(t, service.SaveApp(reloaded))

	store := useSessionStore(t)
	now := time.Now()
	addTestSession(t, store, "s1", "app-update", "alice", now, now)
	addTestSession(t, store, "s2", "app-other", "bob", now, now)
	require.NoError(t, db.AutoMigrate(&models.ReissueCredential{}))
	for i, appID := range []string{"app-update", "app-update", "app-other"} {
		require.NoError(t, db.Create(&models.ReissueCredential{
			ChainID: fmt.Sprintf("chain-%d", i), EndUserID: "alice", AppID: appID, DeviceID: fmt.Sprintf("device-%d", i),
			ReissueKeyID: fmt.Sprintf("key-%d", i), ReissueKey: "sealed", Generation: 1, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
		}).Error)
	}
	liveChains := func(appID string) int64 {
		var count int64
		require.NoError(t, db.Model(&models.ReissueCredential{}).Where("app_id = ? AND revoked_at IS NULL", appID).Count(&count).Error)
		return count
	}

	rows, err := service.UpdateAppStatus("app-update", "admin-update", models.AppStatusActive)
	require.NoError(t, err)
	require.Equal(t, int64(1), rows)
	_, err = store.Get("s1", now)
	require.NoError(t, err, "an active line keeps its sessions")

	rows, err = service.UpdateAppStatus("app-update", "admin-update", "inactive")
	require.NoError(t, err)
	require.Equal(t, int64(1), rows)

	reloaded, err = service.GetAppForUser("app-update", "admin-update")
	require.NoError(t, err)
	require.Equal(t, "inactive", reloaded.Status)

	// Closing the line ends its sessions, so a terminal that only sends heartbeats learns at once.
	_, err = store.Get("s1", now)
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
	require.Equal(t, termsession.EndGateClosed, ended.Reason)
	_, err = store.Get("s2", now)
	require.NoError(t, err, "other lines keep theirs")
	// Its chains go too, or a terminal could rebuild its session once the line opens again.
	require.Zero(t, liveChains("app-update"))
	require.EqualValues(t, 1, liveChains("app-other"))

	rows, err = service.UpdateAppStatus("app-update", "someone-else", "inactive")
	require.NoError(t, err)
	require.Zero(t, rows)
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
	require.NoError(t, db.Create(&models.PushSend{SendID: "send-delete-cloud", AppID: app.AppID, SenderAccountID: app.UserID, Priority: models.PushPriorityMandatory, Content: "cleanup"}).Error)
	require.NoError(t, db.Create(&models.CloudStorage{ID: "storage-delete-cloud", AppID: app.AppID, UserID: app.UserID, Name: "cleanup.txt", Path: "apps/" + app.AppID + "/cleanup.txt"}).Error)
	require.NoError(t, db.Create(&models.CloudConfigKeyReconciliationCase{AppID: app.AppID, Key: "cleanup_key", ConfigIDs: "cleanup-a,cleanup-b", Status: models.CloudConfigKeyReconciliationStatusPending}).Error)
	require.NoError(t, db.Create(&models.ShopLink{ID: "shop-delete-cloud", AppID: app.AppID, OwnerType: models.ShopLinkOwnerAdmin, OwnerID: app.UserID, Sequence: 1, RawKey: "shop-delete-cloud-raw", PublicCode: "shop-delete-cloud-public"}).Error)
	require.NoError(t, db.Create(&models.ReachSceneText{TextID: "text-delete-cloud", AppID: app.AppID, Scene: models.PushSceneExpiryAhead, Content: "cleanup"}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion-delete-cloud", AppID: app.AppID, Name: "Delete Cloud Promotion", Type: models.PromotionTypeDiscount, UserID: app.UserID}).Error)
	require.NoError(t, db.Create(&models.SalesRecord{RecordID: "sales-delete-cloud", AppID: app.AppID, UserID: app.UserID}).Error)

	require.NoError(t, service.DeleteAppCascade(app))

	for name, model := range map[string]any{
		"cloud_functions": &models.CloudFunction{},
		"cloud_function_trigger_reconciliation_cases": &models.CloudFunctionTriggerReconciliationCase{},
		"push_sends":                            &models.PushSend{},
		"cloud_storage":                         &models.CloudStorage{},
		"cloud_config_key_reconciliation_cases": &models.CloudConfigKeyReconciliationCase{},
		"shop_links":                            &models.ShopLink{},
		"reach_scene_texts":                     &models.ReachSceneText{},
		"promotions":                            &models.Promotion{},
		"sales_records":                         &models.SalesRecord{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Where("app_id = ?", app.AppID).Count(&count).Error, name)
		require.Zero(t, count, name)
	}

	var tasks []models.AppFileCleanupTask
	require.NoError(t, db.Where("app_id = ?", app.AppID).Order("resource_type ASC").Find(&tasks).Error)
	require.Len(t, tasks, 1)
	require.Equal(t, models.AppFileCleanupResourceCloudStorage, tasks[0].ResourceType)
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
	require.NoError(t, db.Create(&models.Order{OrderID: "force-order", AppID: app.AppID, OrderNo: "FORCE-ORDER", UserID: "force-user", Username: "force", Status: models.OrderStatusPaid}).Error)
	sessionStore := useSessionStore(t)
	seedTerminalSessions(t, sessionStore, models.Session{SessionID: "force-session", AppID: app.AppID, UserID: "force-user", LastHeartbeatAt: now, Status: models.SessionStatusOnline})
	require.NoError(t, db.Create(&models.CloudConfig{ID: "force-cloud", AppID: app.AppID, UserID: app.UserID, Key: "feature", Value: "on", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.CloudConfigKeyReconciliationCase{AppID: app.AppID, Key: "feature", ConfigIDs: "force-cloud,force-cloud-history", Status: models.CloudConfigKeyReconciliationStatusPending}).Error)
	require.NoError(t, db.Create(&models.PushMessage{MsgID: "force-message", AppID: app.AppID, EndUserID: "force-user", Priority: models.PushPriorityMandatory, Content: "Notice"}).Error)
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
	require.NoError(t, db.Create(&models.OperationLog{LogID: "force-operation-log", AppID: app.AppID, UserID: app.UserID, Module: "app", Action: "delete", Success: true}).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "force-function", AppID: app.AppID, UserID: app.UserID, Name: "cleanup", Status: models.CloudFunctionStatusActive}).Error)
	require.NoError(t, db.Create(&models.PushSend{SendID: "force-send", AppID: app.AppID, SenderAccountID: app.UserID, Priority: models.PushPriorityMandatory, Content: "cleanup"}).Error)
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
	require.NoError(t, db.Create(&models.RiskSignal{SignalID: "force-signal", AppID: app.AppID, SignalType: models.SignalFailStreak, EndUserID: &spender, OccurredAt: now}).Error)
	require.NoError(t, db.Create(&models.Organization{OrganizationID: "force-org", AppID: app.AppID, Name: "Lab", SeatCap: 1, MemberMode: models.OrgMemberShared, Status: models.OrgStatusActive, CreatedAt: now, UpdatedAt: now}).Error)
	require.NoError(t, db.Create(&models.SeatGrant{GrantID: "force-grant", OrganizationID: "force-org", AppID: app.AppID, GrantedBy: app.UserID, GrantedAt: now}).Error)
	require.NoError(t, db.Create(&models.SeatLog{SeatLogID: "force-seat-log", OrganizationID: "force-org", AppID: app.AppID, Outcome: models.SeatGranted, Repeat: 1, OccurredAt: now}).Error)
	require.NoError(t, db.Create(&models.Version{VersionID: "vr-forc-edel", AppID: app.AppID, VersionNumber: "1.0.0", VersionCode: 1, PublicKey: "hlmv1:x", PrivateKey: "sealed", CreatedAt: now}).Error)

	require.NoError(t, service.DeleteAppCascade(app))
	require.Empty(t, sessionStore.List(termsession.Match{AppIDs: []string{app.AppID}}, now), "the line's sessions go with it")

	for name, model := range map[string]any{
		"apps":                                   &models.App{},
		"end_users":                              &models.EndUser{},
		"credentials":                            &models.Credential{},
		"entitlements":                           &models.Entitlement{},
		"enforcement_records":                    &models.EnforcementRecord{},
		"risk_signals":                           &models.RiskSignal{},
		"organizations":                          &models.Organization{},
		"seat_grants":                            &models.SeatGrant{},
		"seat_logs":                              &models.SeatLog{},
		"redeem_codes":                           &models.RedeemCode{},
		"coin_spends":                            &models.CoinSpend{},
		"orders":                                 &models.Order{},
		"cloud_configs":                          &models.CloudConfig{},
		"cloud_config_key_reconciliation_cases":  &models.CloudConfigKeyReconciliationCase{},
		"cloud_functions":                        &models.CloudFunction{},
		"push_sends":                             &models.PushSend{},
		"cloud_storage":                          &models.CloudStorage{},
		"shop_links":                             &models.ShopLink{},
		"push_messages":                          &models.PushMessage{},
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
		"operation_logs":                         &models.OperationLog{},
		"versions":                               &models.Version{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Where("app_id = ?", app.AppID).Count(&count).Error, name)
		require.Equal(t, int64(0), count, name)
	}

	var cleanupTaskCount int64
	require.NoError(t, db.Model(&models.AppFileCleanupTask{}).Where("app_id = ?", app.AppID).Count(&cleanupTaskCount).Error)
	require.EqualValues(t, 1, cleanupTaskCount)
	var completedCleanupTaskCount int64
	require.NoError(t, db.Model(&models.AppFileCleanupTask{}).Where("app_id = ? AND status = ?", app.AppID, models.AppFileCleanupStatusCompleted).Count(&completedCleanupTaskCount).Error)
	require.EqualValues(t, 1, completedCleanupTaskCount)
}

func TestAdminAppServiceDeleteAppCascadeSkipsMissingOptionalTables(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.AppFileCleanupTask{},
		&models.Order{},
	))
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-force-missing-tables", UserID: "admin-force", Name: "Missing Optional Tables", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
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
