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
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/termsession"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAdminAppServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.StoreLink{},
		&models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.Entitlement{}, &models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}, &models.CoinSpend{}, &models.TimeSpend{},
		&models.RiskSignal{}, &models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{}, &models.SeatLog{},
		&models.Session{},
		&models.Purchase{},
		&models.Version{},
		&models.FuncAccount{},
		&models.FuncCredential{},
		&models.PushMessage{},
		&models.PushSend{},
		&models.ReachSceneText{},
		&models.DataHostCfg{},
		&models.DataHostObject{},
		&models.StoreNotice{},
		&models.SignupPolicy{},
		&models.StorePolicy{},
		&models.LevelPolicy{},
		&models.EditionBase{},
		&models.Edition{},
		&models.AppFileCleanupTask{},
		&models.LoginLog{},
		&models.ScriptErrorLog{},
		&models.OperationLog{},
	))
	return db
}

func TestAdminAppServiceDeleteIsBlockedByAnotherDeletionsClaim(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now().UTC()
	claimExpiresAt := now.Add(time.Minute)
	app := &models.App{
		AppID: "app-delete-claimed", UserID: "owner-delete-claimed", Name: "Claimed", Status: "active", LifecycleState: "active",
		LifecycleClaimToken: "other-deletion", LifecycleClaimedAt: &now, LifecycleClaimExpiresAt: &claimExpiresAt,
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	createTestPurchase(t, db, models.Purchase{AppID: app.AppID})

	err := service.DeleteAppCascade(app)
	require.ErrorIs(t, err, ErrAppDeleteInProgress)
	var conflict *AppDeleteConflictError
	require.True(t, errors.As(err, &conflict))
	require.Equal(t, AdminAppDeleteBlockers{ActiveClaimCount: 1}, conflict.Blockers)

	var stored models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&stored).Error)
	require.Equal(t, "active", stored.LifecycleState)
	var purchases int64
	require.NoError(t, db.Model(&models.Purchase{}).Where("app_id = ?", app.AppID).Count(&purchases).Error)
	require.EqualValues(t, 1, purchases, "a refused deletion keeps the line's purchases")
}

func TestAdminAppServiceDeleteIgnoresAnExpiredClaim(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now().UTC()
	claimedAt, claimExpiresAt := now.Add(-2*time.Minute), now.Add(-time.Minute)
	app := &models.App{
		AppID: "app-delete-expired-claim", UserID: "owner-delete-expired-claim", Name: "Expired Claim", Status: "active", LifecycleState: "active",
		LifecycleClaimToken: "abandoned-deletion", LifecycleClaimedAt: &claimedAt, LifecycleClaimExpiresAt: &claimExpiresAt,
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)

	require.NoError(t, service.DeleteAppCascade(app))
	var count int64
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Count(&count).Error)
	require.Zero(t, count)
}

func TestAdminAppServiceDeleteTakesThePurchasesWithTheLine(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "app-delete-purchases", UserID: "owner-delete-purchases", Name: "Purchases", Status: "active", LifecycleState: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	// Purchases still waiting for money or for their grant do not hold the line back.
	for _, status := range []string{models.PurchaseStatusCreated, models.PurchaseStatusPaid, models.PurchaseStatusFulfilled, models.PurchaseStatusRefunded} {
		createTestPurchase(t, db, models.Purchase{AppID: app.AppID, Channel: models.PurchaseChannelStore, AmountMinor: 990, Status: status})
	}
	wholesale := createTestPurchase(t, db, models.Purchase{AppID: app.AppID, Channel: models.PurchaseChannelWholesale, Quantity: 2, AmountMinor: 1980})
	_, err := mintRedeemCodesInTx(db, MintInput{AppID: app.AppID, PurchaseID: wholesale.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: 2, ExpiresAt: now.Add(time.Hour), Now: now})
	require.NoError(t, err)
	other := createTestPurchase(t, db, models.Purchase{AppID: "app-keep-purchases"})

	require.NoError(t, service.DeleteAppCascade(app))

	for name, model := range map[string]any{"purchases": &models.Purchase{}, "redeem_codes": &models.RedeemCode{}} {
		var count int64
		require.NoError(t, db.Model(model).Where("app_id = ?", app.AppID).Count(&count).Error, name)
		require.Zero(t, count, name)
	}
	require.Equal(t, "app-keep-purchases", storedPurchase(t, db, other.PurchaseID).AppID, "another line's purchases stay")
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

func TestAdminAppServiceOpensTheOwnerLinkWithTheLineAndOnRead(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	created := &models.App{AppID: "link-app-new", UserID: "link-owner", Name: "New Line", Status: "active"}
	require.NoError(t, service.CreateApp(created))
	require.Regexp(t, `^st[1-9A-HJ-NP-Za-km-z]{16}$`, created.StoreID)
	var link models.StoreLink
	require.NoError(t, db.First(&link, "store_id = ?", created.StoreID).Error)
	require.Equal(t, models.StoreLinkActive, link.Status)
	require.Nil(t, link.AgentID, "the line's first link is the owner's")

	// A line made before store links existed gets its owner link when it is read.
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{AppID: "link-app-old", UserID: "link-owner", Name: "Old Line", Status: "active"}).Error)
	owned, err := service.GetAppForUser("link-app-old", "link-owner")
	require.NoError(t, err)
	require.NotEmpty(t, owned.StoreID)
	again, err := service.GetAppForUser("link-app-old", "link-owner")
	require.NoError(t, err)
	require.Equal(t, owned.StoreID, again.StoreID, "read twice, still one link")

	apps, err := service.ListAppsForUser("link-owner")
	require.NoError(t, err)
	require.Len(t, apps, 2)
	for _, app := range apps {
		require.NotEmpty(t, app.StoreID)
	}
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
	require.NoError(t, db.Create(&models.OperationLog{LogID: "operation-delete", AppID: "app-delete", UserID: "admin-delete", Module: "app", Action: "delete", Success: true}).Error)

	app, err := service.GetAppForUser("app-delete", "admin-delete")
	require.NoError(t, err)
	require.NoError(t, service.DeleteAppCascade(app))

	_, err = service.GetAppForUser("app-delete", "admin-delete")
	require.Error(t, err)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("app_id = ?", "app-delete").Count(&logCount).Error)
	require.Equal(t, int64(0), logCount)
}

func TestAdminAppServiceDeleteAppCascadeRemovesCloudResourcesAndCreatesCleanupTasks(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-delete-cloud-resources", UserID: "admin-delete-cloud", Name: "Delete Cloud Resources", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.FuncCredential{ID: "function-delete-cloud", AppID: app.AppID, FunctionID: "cleanup", Region: "cn-hangzhou", FunctionName: "cleanup", CreatedAt: time.Now(), UpdatedAt: time.Now()}).Error)
	require.NoError(t, db.Create(&models.PushSend{SendID: "send-delete-cloud", AppID: app.AppID, SenderAccountID: app.UserID, Priority: models.PushPriorityMandatory, Content: "cleanup"}).Error)
	require.NoError(t, db.Create(&models.DataHostCfg{AppID: app.AppID, PerUserBytes: 1 << 20, UpdatedAt: time.Now()}).Error)
	require.NoError(t, db.Create(&models.DataHostObject{ObjectID: "object-delete-cloud", AppID: app.AppID, EndUserID: "person", Key: "save.dat", SizeBytes: 1, UploadedAt: time.Now()}).Error)
	require.NoError(t, db.Create(&models.StoreLink{StoreID: "stDeleteCloud00001", AppID: app.AppID, Status: models.StoreLinkActive, CreatedAt: time.Now()}).Error)
	require.NoError(t, db.Create(&models.ReachSceneText{TextID: "text-delete-cloud", AppID: app.AppID, Scene: models.PushSceneExpiryAhead, Content: "cleanup"}).Error)

	require.NoError(t, service.DeleteAppCascade(app))

	for name, model := range map[string]any{
		"func_credentials":  &models.FuncCredential{},
		"push_sends":        &models.PushSend{},
		"data_host_cfgs":    &models.DataHostCfg{},
		"data_host_objects": &models.DataHostObject{},
		"store_links":       &models.StoreLink{},
		"reach_scene_texts": &models.ReachSceneText{},
	} {
		var count int64
		require.NoError(t, db.Model(model).Where("app_id = ?", app.AppID).Count(&count).Error, name)
		require.Zero(t, count, name)
	}

	var tasks []models.AppFileCleanupTask
	require.NoError(t, db.Where("app_id = ?", app.AppID).Order("resource_type ASC").Find(&tasks).Error)
	require.Len(t, tasks, 1)
	require.Equal(t, models.AppFileCleanupResourceDataHost, tasks[0].ResourceType)
	for _, task := range tasks {
		require.Equal(t, models.AppFileCleanupStatusCompleted, task.Status)
	}
}

func TestAdminAppServiceDeleteAppCascadeRollsBackWhenCleanupTasksCannotPersist(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.FuncCredential{}))
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-delete-rollback", UserID: "admin-delete-rollback", Name: "Delete Rollback", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.FuncCredential{ID: "function-delete-rollback", AppID: app.AppID, FunctionID: "cleanup", Region: "cn-hangzhou", FunctionName: "cleanup", CreatedAt: time.Now(), UpdatedAt: time.Now()}).Error)

	require.Error(t, service.DeleteAppCascade(app))

	var appCount int64
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Count(&appCount).Error)
	require.EqualValues(t, 1, appCount)
	var functionCount int64
	require.NoError(t, db.Model(&models.FuncCredential{}).Where("app_id = ?", app.AppID).Count(&functionCount).Error)
	require.EqualValues(t, 1, functionCount)
}

func TestAdminAppServiceDeleteAppCascadeRemovesLinkedRecords(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	service := NewAdminAppService(db)
	now := time.Now()
	app := &models.App{AppID: "app-force-delete", UserID: "admin-force-delete", Name: "Force Delete", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	purchase := createTestPurchase(t, db, models.Purchase{AppID: app.AppID, Channel: models.PurchaseChannelStore, AmountMinor: 1000, Status: models.PurchaseStatusPaid})
	sessionStore := useSessionStore(t)
	seedTerminalSessions(t, sessionStore, models.Session{SessionID: "force-session", AppID: app.AppID, UserID: "force-user", LastHeartbeatAt: now, Status: models.SessionStatusOnline})
	require.NoError(t, db.Create(&models.PushMessage{MsgID: "force-message", AppID: app.AppID, EndUserID: "force-user", Priority: models.PushPriorityMandatory, Content: "Notice"}).Error)
	require.NoError(t, db.Create(&models.StoreNotice{AppID: app.AppID, Content: "notice"}).Error)
	require.NoError(t, db.Create(&models.SignupPolicy{AppID: app.AppID, SignupMode: models.SignupModeScan}).Error)
	require.NoError(t, db.Create(&models.StorePolicy{AppID: app.AppID, RefundWindowHours: 24}).Error)
	require.NoError(t, db.Create(&models.LevelPolicy{AppID: app.AppID, LevelCount: 5, Strategy: models.LevelStrategyGentle}).Error)
	require.NoError(t, db.Create(&models.EditionBase{AppID: app.AppID, FeatCodes: "export"}).Error)
	require.NoError(t, db.Create(&models.Edition{EditionID: "force-edition", AppID: app.AppID, Rank: 1, Code: "pro", Name: "Pro", Kind: models.EditionKindSale}).Error)
	require.NoError(t, db.Create(&models.OperationLog{LogID: "force-operation-log", AppID: app.AppID, UserID: app.UserID, Module: "app", Action: "delete", Success: true}).Error)
	require.NoError(t, db.Create(&models.FuncCredential{ID: "force-function", AppID: app.AppID, FunctionID: "cleanup", Region: "cn-hangzhou", FunctionName: "cleanup", CreatedAt: time.Now(), UpdatedAt: time.Now()}).Error)
	require.NoError(t, db.Create(&models.PushSend{SendID: "force-send", AppID: app.AppID, SenderAccountID: app.UserID, Priority: models.PushPriorityMandatory, Content: "cleanup"}).Error)
	require.NoError(t, db.Create(&models.DataHostObject{ObjectID: "force-object", AppID: app.AppID, EndUserID: "person", Key: "save.dat", SizeBytes: 1, UploadedAt: now}).Error)
	require.NoError(t, db.Create(&models.StoreLink{StoreID: "stForceDelete00001", AppID: app.AppID, Status: models.StoreLinkActive, CreatedAt: time.Now()}).Error)
	identity, err := NewIdentityService(db).CreateEndUser(CreateEndUserInput{AppID: app.AppID, Mode: models.EndUserModeOAuthID, Now: now})
	require.NoError(t, err)
	_, err = NewEnforcementService(db).Hold(app.AppID, identity.EndUser.EndUserID, now)
	require.NoError(t, err)
	_, err = mintRedeemCodesInTx(db, MintInput{AppID: app.AppID, PurchaseID: purchase.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: 1, ExpiresAt: now.Add(time.Hour), Now: now})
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
		"apps":                     &models.App{},
		"end_users":                &models.EndUser{},
		"credentials":              &models.Credential{},
		"entitlements":             &models.Entitlement{},
		"enforcement_records":      &models.EnforcementRecord{},
		"webhook_configs":          &models.WebhookConfig{},
		"webhook_event_deliveries": &models.WebhookDelivery{},
		"level_ledgers":            &models.LevelLedger{},
		"invite_rewards":           &models.InviteReward{},
		"appeals":                  &models.Appeal{},
		"risk_signals":             &models.RiskSignal{},
		"organizations":            &models.Organization{},
		"seat_grants":              &models.SeatGrant{},
		"org_providers":            &models.OrgProvider{},
		"seat_logs":                &models.SeatLog{},
		"redeem_codes":             &models.RedeemCode{},
		"coin_spends":              &models.CoinSpend{},
		"purchases":                &models.Purchase{},
		"func_credentials":         &models.FuncCredential{},
		"push_sends":               &models.PushSend{},
		"data_host_objects":        &models.DataHostObject{},
		"store_links":              &models.StoreLink{},
		"push_messages":            &models.PushMessage{},
		"store_notices":            &models.StoreNotice{},
		"signup_policies":          &models.SignupPolicy{},
		"store_policies":           &models.StorePolicy{},
		"level_policies":           &models.LevelPolicy{},
		"edition_bases":            &models.EditionBase{},
		"editions":                 &models.Edition{},
		"operation_logs":           &models.OperationLog{},
		"versions":                 &models.Version{},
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
		&models.Purchase{},
	))
	service := NewAdminAppService(db)
	app := &models.App{AppID: "app-force-missing-tables", UserID: "admin-force", Name: "Missing Optional Tables", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	createTestPurchase(t, db, models.Purchase{AppID: app.AppID, Channel: models.PurchaseChannelStore, AmountMinor: 1000, Status: models.PurchaseStatusPaid})

	require.NoError(t, service.DeleteAppCascade(app))

	var appCount int64
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", app.AppID).Count(&appCount).Error)
	require.Equal(t, int64(0), appCount)
	var purchaseCount int64
	require.NoError(t, db.Model(&models.Purchase{}).Where("app_id = ?", app.AppID).Count(&purchaseCount).Error)
	require.Zero(t, purchaseCount)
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

func TestAdminAppServiceDeleteAppCascadeRemovesCommerceAndPricingTables(t *testing.T) {
	db := setupAdminAppServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&models.RefundAsk{}, &models.PayCase{}, &models.Pricing{},
		&models.TierFeatureMap{}, &models.Coupon{}, &models.PriceSale{},
	))
	service := NewAdminAppService(db)
	now := time.Now().UTC()
	app := &models.App{AppID: "app-delete-commerce", UserID: "owner-commerce", Name: "Commerce", Status: "active"}
	otherAppID := "app-keep-commerce"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)

	seed := func(appID, suffix string) {
		aid := appID
		require.NoError(t, db.Create(&models.RefundAsk{
			AskID: "ra-" + suffix, PurchaseID: "pu-" + suffix, AppID: appID,
			DisplayCode: "D" + suffix, Origin: models.RefundOriginOwner, Status: models.RefundAskRefunding,
			Reason: "test", SubmittedAt: now,
		}).Error)
		require.NoError(t, db.Create(&models.PayCase{
			PayCaseID: "pc-" + suffix, MerchantConfigID: "mc-1", AppID: &aid,
			Kind: models.PayCaseRemoteMissing, FoundBy: models.PayCaseFoundByRecon,
			OutTradeNo: "OTN-" + suffix, Status: models.PayCaseStatusOpen, FoundAt: now,
		}).Error)
		require.NoError(t, db.Create(&models.Pricing{
			PriceID: "pr-" + suffix, AppID: appID, ItemType: models.ItemTypeTime,
			ItemCode: models.TimeTierMonth, AmountMinor: 1000, Currency: models.CurrencyCNY,
			CreatedAt: now, UpdatedAt: now,
		}).Error)
		require.NoError(t, db.Create(&models.TierFeatureMap{
			MapID: "tfm-" + suffix, AppID: appID, Tier: models.TimeTierMonth, FeatCodes: "export", UpdatedAt: now,
		}).Error)
		require.NoError(t, db.Create(&models.Coupon{
			CouponID: "cp-" + suffix, AppID: appID, Code: "CODE" + suffix, Name: "Coupon",
			Kind: models.CouponKindAmount, Status: models.CouponStatusActive,
			StartAt: now, EndAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now,
		}).Error)
		require.NoError(t, db.Create(&models.PriceSale{
			SaleID: "ps-" + suffix, AppID: appID, Name: "Sale", RateBps: 8000,
			StartAt: now, EndAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now,
		}).Error)
	}
	seed(app.AppID, "del")
	seed(otherAppID, "keep")

	require.NoError(t, service.DeleteAppCascade(app))

	for name, model := range map[string]any{
		"refund_asks":       &models.RefundAsk{},
		"pay_cases":         &models.PayCase{},
		"prices":            &models.Pricing{},
		"tier_feature_maps": &models.TierFeatureMap{},
		"coupons":           &models.Coupon{},
		"price_sales":       &models.PriceSale{},
	} {
		var deletedCount, keptCount int64
		require.NoError(t, db.Model(model).Where("app_id = ?", app.AppID).Count(&deletedCount).Error, name)
		require.Zero(t, deletedCount, name)
		require.NoError(t, db.Model(model).Where("app_id = ?", otherAppID).Count(&keptCount).Error, name)
		require.EqualValues(t, 1, keptCount, name+" of other line must remain")
	}
}
