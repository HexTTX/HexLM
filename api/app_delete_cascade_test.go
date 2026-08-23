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
	oldSecret := kit.SecretKey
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
		kit.SecretKey = oldSecret
		core.SetRuntimeInstalled(oldInstalled)
	})

	tempDir := t.TempDir()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	kit.SecretKey = []byte(config.ConfigData.JWT.Secret)
	core.SetRuntimeInstalled(true)
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.ShopLink{},
		&models.LicenseUser{},
		&models.UserStorage{},
		&models.AppVersion{},
		&models.Session{},
		&models.Card{},
		&models.Product{},
		&models.Order{},
		&models.ShopOrderAccess{},
		&models.ShopOrderSession{},
		&models.ShopPaymentReceipt{},
		&models.OrderFulfillment{},
		&models.ShopNotificationDelivery{},
		&models.CloudConfig{},
		&models.Announcement{},
		&models.AnnouncementTask{},
		&models.IPBlacklist{},
		&models.UserBlacklist{},
		&models.DeviceBlacklist{},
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
		&models.CloudPush{},
		&models.CloudStorage{},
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
		&models.OrderAuditLog{},
		&models.VerificationCode{},
		&models.OperationLog{},
	))
	core.DB = db
	storageRoot := filepath.Join(tempDir, "storage")
	t.Setenv("STORAGE_PATH", storageRoot)

	app := &models.App{
		AppID:          "app-force-delete",
		UserID:         "admin-force",
		Name:           "Force Delete App",
		Status:         "active",
		EncryptionMode: "stone",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "force-user", AppID: app.AppID, Username: "force", PasswordHash: "hash", Status: models.UserStatusActive}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "force-card", AppID: app.AppID, Code: "FORCE-CARD", Type: "month", Status: models.CardStatusUnused}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "force-order", AppID: app.AppID, OrderNo: "FORCE-ORDER", UserID: "force-user", Username: "force", Status: models.OrderStatusPaid}).Error)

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

func TestDeleteAppCascadesLinkedRecordsWhenBlockersExist(t *testing.T) {
	env := setupAppForceDeleteTestEnv(t)

	resp := invokeDeleteAppRequest(t, "app-force-delete", false, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.Equal(t, "已删除", body["message"])

	for name, model := range map[string]any{
		"apps":          &models.App{},
		"license_users": &models.LicenseUser{},
		"cards":         &models.Card{},
		"orders":        &models.Order{},
	} {
		var count int64
		require.NoError(t, env.db.Model(model).Where("app_id = ?", env.app.AppID).Count(&count).Error, name)
		require.Equal(t, int64(0), count, name)
	}
}

func TestDeleteAppReturnsConflictForUnsettledShopOrderWithForceFlag(t *testing.T) {
	for _, force := range []bool{false, true} {
		t.Run(fmt.Sprintf("force=%t", force), func(t *testing.T) {
			env := setupAppForceDeleteTestEnv(t)
			shopOrder := &models.Order{
				OrderID: "force-shop-order", OrderNo: "FORCE-SHOP-ORDER",
				AppID: env.app.AppID, Status: models.OrderStatusPending,
				Source: "shop", ShopContractVersion: 1, PaymentInitStatus: "ready",
			}
			require.NoError(t, env.db.Create(shopOrder).Error)

			response := invokeDeleteAppRequest(t, env.app.AppID, force, nil)
			require.Equal(t, http.StatusConflict, response.Code)
			var body struct {
				Error    string                              `json:"error"`
				Blockers services.AdminAppShopDeleteBlockers `json:"blockers"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			require.NotEmpty(t, body.Error)
			require.Equal(t, int64(1), body.Blockers.OrderCount)

			var appCount, orderCount int64
			require.NoError(t, env.db.Model(&models.App{}).Where("app_id = ?", env.app.AppID).Count(&appCount).Error)
			require.NoError(t, env.db.Model(&models.Order{}).Where("order_id = ?", shopOrder.OrderID).Count(&orderCount).Error)
			require.Equal(t, int64(1), appCount)
			require.Equal(t, int64(1), orderCount)
		})
	}
}

func TestDeleteAppCleansCloudResourcesAndApplicationDirectoriesAfterCommit(t *testing.T) {
	env := setupAppForceDeleteTestEnv(t)
	appID := env.app.AppID
	require.NoError(t, env.db.Create(&models.CloudFunction{ID: "api-delete-function", AppID: appID, UserID: env.app.UserID, Name: "cleanup", Status: models.CloudFunctionStatusActive}).Error)
	require.NoError(t, env.db.Create(&models.CloudPush{ID: "api-delete-push", AppID: appID, UserID: env.app.UserID, Title: "cleanup", TargetType: "all", Status: models.CloudPushStatusPending}).Error)
	require.NoError(t, env.db.Create(&models.CloudStorage{ID: "api-delete-storage", AppID: appID, UserID: env.app.UserID, Name: "cleanup.txt", Path: "apps/" + appID + "/cleanup.txt"}).Error)
	require.NoError(t, env.db.Create(&models.ShopLink{ID: "api-delete-shop", AppID: appID, OwnerType: models.ShopLinkOwnerAdmin, OwnerID: env.app.UserID, Sequence: 1, RawKey: "api-delete-shop-raw", PublicCode: "api-delete-shop-public"}).Error)
	require.NoError(t, env.db.Create(&models.AppVersion{ID: "api-delete-version", AppID: appID, UserID: env.app.UserID, Version: "1.0.0", VersionCode: 10000, VersionKey: "api-delete-version-key", Status: models.AppVersionStatusActive}).Error)

	versionDir := filepath.Join(getVersionUploadDir(), appID)
	storageDir := filepath.Join(env.storageRoot, "apps", appID)
	require.NoError(t, os.MkdirAll(versionDir, 0750))
	require.NoError(t, os.MkdirAll(storageDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(versionDir, "release.zip"), []byte("version"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(storageDir, "cleanup.txt"), []byte("storage"), 0600))

	response := invokeDeleteAppRequest(t, appID, false, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.NoDirExists(t, versionDir)
	require.NoDirExists(t, storageDir)

	for name, model := range map[string]any{
		"cloud_functions": &models.CloudFunction{},
		"cloud_pushes":    &models.CloudPush{},
		"cloud_storage":   &models.CloudStorage{},
		"shop_links":      &models.ShopLink{},
		"app_versions":    &models.AppVersion{},
	} {
		var count int64
		require.NoError(t, env.db.Model(model).Where("app_id = ?", appID).Count(&count).Error, name)
		require.Zero(t, count, name)
	}

	var cleanupTasks []models.AppFileCleanupTask
	require.NoError(t, env.db.Where("app_id = ?", appID).Find(&cleanupTasks).Error)
	require.Len(t, cleanupTasks, 2)
	for _, task := range cleanupTasks {
		require.Equal(t, models.AppFileCleanupStatusCompleted, task.Status)
	}
	_, _, err := services.NewShopLinkService(env.db).Resolve("api-delete-shop-public")
	require.Error(t, err)
}

func TestDeleteAppKeepsLogicalDeletionWhenPostCommitCleanupExecutionFails(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the real filesystem lock regression is specific to Windows delete sharing")
	}

	env := setupAppForceDeleteTestEnv(t)
	appID := env.app.AppID
	storageDirectory := filepath.Join(env.storageRoot, "apps", appID)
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
	require.NoError(t, env.db.Where("app_id = ? AND resource_type = ?", appID, models.AppFileCleanupResourceCloudStorage).First(&failed).Error)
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
