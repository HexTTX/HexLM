/******************************************************************************
 *  File: api/app_delete_cascade_test.go
 *  Description: Unit tests for app_delete_cascade module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-29
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type appForceDeleteTestEnv struct {
	app         *models.App
	db          *gorm.DB
	storageRoot string
}

func setupAppForceDeleteTestEnv(t *testing.T) *appForceDeleteTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldConfig := config.ConfigData
	oldConfigPath := config.ConfigPath
	oldSecret := kit.GetSecretKey()
	oldInstalled := core.IsRuntimeInstalled()

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		config.ConfigPath = oldConfigPath
		kit.SetSecretKeyBytes(oldSecret)
		core.SetRuntimeInstalled(oldInstalled)
	})

	tempDir := t.TempDir()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	kit.SetSecretKeyBytes([]byte(config.ConfigData.JWT.Secret))
	core.SetRuntimeInstalled(true)
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.StoreLink{},
		&models.Version{},
		&models.Session{},
		&models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{},
		&models.RedeemCode{},
		&models.FuncAccount{}, &models.FuncCredential{},
		&models.PushMessage{},
		&models.PushSend{},
		&models.ReachSceneText{},
		&models.DataHostCfg{}, &models.DataHostObject{},
		&models.AppFileCleanupTask{},
		&models.LoginLog{},
		&models.ScriptErrorLog{},
		&models.OperationLog{},
	))
	core.DB = db
	// Hosted files live under the configuration directory.
	previousConfigPath := config.ConfigPath
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	t.Cleanup(func() { config.ConfigPath = previousConfigPath })
	storageRoot := config.GetDataHostRoot()

	app := &models.App{
		AppID:  "app-force-delete",
		UserID: "admin-force",
		Name:   "Force Delete App",
		Status: "active",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	purchase := seedPurchase(t, db, models.Purchase{AppID: app.AppID, Channel: models.PurchaseChannelStore, AmountMinor: 3000})
	now := time.Now()
	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "force-card", PurchaseID: purchase.PurchaseID, AppID: app.AppID, CodeHash: "force-card-hash",
		Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}).Error)

	return &appForceDeleteTestEnv{app: app, db: db, storageRoot: storageRoot}
}

func invokeDeleteAppRequest(t *testing.T, appID string, force bool, body any) *httptest.ResponseRecorder {
	t.Helper()

	path := "/api/v1/apps/" + appID
	if force {
		path += "?force=true"
	}

	var reqBody []byte
	if body != nil {
		reqBody, _ = json.Marshal(body)
	}

	req := httptest.NewRequest(http.MethodDelete, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: appID}}
	c.Set("user_id", "admin-force")

	DeleteApp(c)
	return w
}

func TestDeleteAppCascadesItsPurchasesAndCards(t *testing.T) {
	env := setupAppForceDeleteTestEnv(t)

	resp := invokeDeleteAppRequest(t, "app-force-delete", false, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.Equal(t, "已删除", body["message"])

	for name, model := range map[string]any{
		"apps":            &models.App{},
		"purchases":       &models.Purchase{},
		"webhook_configs": &models.WebhookConfig{},
		"redeem_codes":    &models.RedeemCode{},
	} {
		var count int64
		require.NoError(t, env.db.Model(model).Where("app_id = ?", env.app.AppID).Count(&count).Error, name)
		require.Equal(t, int64(0), count, name)
	}
}

func TestDeleteAppReturnsConflictWhileAnotherDeletionHoldsTheClaimWithForceFlag(t *testing.T) {
	for _, force := range []bool{false, true} {
		t.Run(fmt.Sprintf("force=%t", force), func(t *testing.T) {
			env := setupAppForceDeleteTestEnv(t)
			claimedAt := time.Now().UTC()
			expiresAt := claimedAt.Add(time.Hour)
			require.NoError(t, env.db.Model(&models.App{}).Where("app_id = ?", env.app.AppID).Updates(map[string]any{
				"lifecycle_claim_token": "claim-held", "lifecycle_claimed_at": claimedAt, "lifecycle_claim_expires_at": expiresAt,
			}).Error)

			response := invokeDeleteAppRequest(t, env.app.AppID, force, nil)
			require.Equal(t, http.StatusConflict, response.Code)
			body := decodeJSONBody(t, response)
			require.NotEmpty(t, body["error"])
			require.Equal(t, map[string]any{"active_claim_count": float64(1)}, body["blockers"])

			var appCount, purchaseCount int64
			require.NoError(t, env.db.Model(&models.App{}).Where("app_id = ?", env.app.AppID).Count(&appCount).Error)
			require.NoError(t, env.db.Model(&models.Purchase{}).Where("app_id = ?", env.app.AppID).Count(&purchaseCount).Error)
			require.Equal(t, int64(1), appCount)
			require.Equal(t, int64(1), purchaseCount)
		})
	}
}

func TestDeleteAppCleansCloudResourcesAndApplicationDirectoriesAfterCommit(t *testing.T) {
	env := setupAppForceDeleteTestEnv(t)
	appID := env.app.AppID
	require.NoError(t, env.db.Create(&models.FuncAccount{AppID: appID, Provider: models.FuncProviderAliyun, KeyID: "LTAI5tCleanup", VendorKey: "sealed", RoleArn: "acs:ram::1234567890:role/hexlm", UpdatedAt: time.Now()}).Error)
	require.NoError(t, env.db.Create(&models.FuncCredential{ID: "api-delete-function", AppID: appID, FunctionID: "cleanup", Region: "cn-hangzhou", FunctionName: "cleanup", CreatedAt: time.Now(), UpdatedAt: time.Now()}).Error)
	require.NoError(t, env.db.Create(&models.PushSend{SendID: "api-delete-send", AppID: appID, SenderAccountID: env.app.UserID, Priority: models.PushPriorityMandatory, Content: "cleanup"}).Error)
	require.NoError(t, env.db.Create(&models.ReachSceneText{TextID: "api-delete-text", AppID: appID, Scene: models.PushSceneExpiryAhead, Content: "cleanup"}).Error)
	require.NoError(t, env.db.Create(&models.DataHostCfg{AppID: appID, PerUserBytes: 1 << 20, UpdatedAt: time.Now()}).Error)
	require.NoError(t, env.db.Create(&models.DataHostObject{ObjectID: "api-delete-object", AppID: appID, EndUserID: "person", Key: "save.dat", SizeBytes: 7, UploadedAt: time.Now()}).Error)
	require.NoError(t, env.db.Create(&models.StoreLink{StoreID: "stApiDelete000001", AppID: appID, Status: models.StoreLinkRetired, CreatedAt: time.Now()}).Error)
	require.NoError(t, env.db.Create(&models.Version{VersionID: "vr-apid-elet", AppID: appID, VersionNumber: "1.0.0", VersionCode: 10000, PublicKey: "hlmv1:x", PrivateKey: "sealed", Status: models.VersionStatusActive}).Error)

	storageDir := filepath.Join(env.storageRoot, appID)
	require.NoError(t, os.MkdirAll(filepath.Join(storageDir, "person"), 0750))
	require.NoError(t, os.WriteFile(filepath.Join(storageDir, "person", "api-delete-object"), []byte("storage"), 0600))

	response := invokeDeleteAppRequest(t, appID, false, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.NoDirExists(t, storageDir)

	for name, model := range map[string]any{
		"func_accounts":     &models.FuncAccount{},
		"func_credentials":  &models.FuncCredential{},
		"push_sends":        &models.PushSend{},
		"reach_scene_texts": &models.ReachSceneText{},
		"data_host_cfgs":    &models.DataHostCfg{},
		"data_host_objects": &models.DataHostObject{},
		"store_links":       &models.StoreLink{},
		"versions":          &models.Version{},
	} {
		var count int64
		require.NoError(t, env.db.Model(model).Where("app_id = ?", appID).Count(&count).Error, name)
		require.Zero(t, count, name)
	}

	var cleanupTasks []models.AppFileCleanupTask
	require.NoError(t, env.db.Where("app_id = ?", appID).Find(&cleanupTasks).Error)
	require.Len(t, cleanupTasks, 1)
	for _, task := range cleanupTasks {
		require.Equal(t, models.AppFileCleanupStatusCompleted, task.Status)
	}
	_, err := services.NewStoreLinkService(env.db).Resolve("stApiDelete000001")
	require.Error(t, err)
}

func TestDeleteAppKeepsLogicalDeletionWhenPostCommitCleanupExecutionFails(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the real filesystem lock regression is specific to Windows delete sharing")
	}

	env := setupAppForceDeleteTestEnv(t)
	appID := env.app.AppID
	storageDirectory := filepath.Join(env.storageRoot, appID)
	require.NoError(t, os.MkdirAll(storageDirectory, 0750))
	lockedFilePath := filepath.Join(storageDirectory, "locked.txt")
	require.NoError(t, os.WriteFile(lockedFilePath, []byte("locked"), 0600))
	lockedFile, err := os.Open(lockedFilePath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = lockedFile.Close() })

	response := invokeDeleteAppRequest(t, appID, false, nil)
	require.Equal(t, http.StatusOK, response.Code)

	var appCount int64
	require.NoError(t, env.db.Model(&models.App{}).Where("app_id = ?", appID).Count(&appCount).Error)
	require.Zero(t, appCount)

	var failed models.AppFileCleanupTask
	require.NoError(t, env.db.Where("app_id = ? AND resource_type = ?", appID, models.AppFileCleanupResourceDataHost).First(&failed).Error)
	require.Equal(t, models.AppFileCleanupStatusFailed, failed.Status)
	require.Equal(t, 1, failed.AttemptCount)
	require.NotEmpty(t, failed.LastError)
	require.True(t, failed.NextAttemptAt.After(failed.CreatedAt))

	require.NoError(t, lockedFile.Close())
	require.NoError(t, env.db.Model(&models.AppFileCleanupTask{}).Where("id = ?", failed.ID).Update("next_attempt_at", time.Now().UTC()).Error)
	require.NoError(t, services.NewAppFileCleanupService(env.db).ProcessTasksForApp(appID))
	require.NoError(t, env.db.First(&failed, "id = ?", failed.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusCompleted, failed.Status)
}
