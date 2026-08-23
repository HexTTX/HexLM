/******************************************************************************
 *  File: api/api002_administrative_write_test.go
 *  Description: Unit tests for api002_administrative_write module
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

package api

import (
	"errors"
	"net/http"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAPI002AdministrativeWriteTest(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.CloudConfig{}, &models.CloudFunction{}, &models.CloudPush{}, &models.OperationLog{}))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
	})
	return db
}

func TestAPI002AdministrativeWriteFailureReturns500WithoutSuccessAudit(t *testing.T) {
	tests := []struct {
		name       string
		table      string
		callback   string
		register   func(*gorm.DB, string, func(*gorm.DB)) error
		handler    gin.HandlerFunc
		method     string
		body       any
		seed       func(*testing.T, *gorm.DB)
		verifyItem func(*testing.T, *gorm.DB)
		module     string
		action     string
	}{
		{
			name:     "delete cloud config",
			table:    "cloud_configs",
			callback: "api002-cloud-config-delete-failure",
			register: func(db *gorm.DB, name string, callback func(*gorm.DB)) error {
				return db.Callback().Delete().Before("gorm:delete").Register(name, callback)
			},
			handler: DeleteCloudConfig,
			method:  http.MethodDelete,
			seed: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Create(&models.CloudConfig{ID: "config", AppID: "app", UserID: "owner", Key: "flag"}).Error)
			},
			verifyItem: func(t *testing.T, db *gorm.DB) {
				var count int64
				require.NoError(t, db.Unscoped().Model(&models.CloudConfig{}).Where("id = ?", "config").Count(&count).Error)
				require.Equal(t, int64(1), count)
			},
			module: "cloud_config",
			action: "delete",
		},
		{
			name:     "delete cloud function",
			table:    "cloud_functions",
			callback: "api002-cloud-function-delete-failure",
			register: func(db *gorm.DB, name string, callback func(*gorm.DB)) error {
				return db.Callback().Delete().Before("gorm:delete").Register(name, callback)
			},
			handler: DeleteCloudFunction,
			method:  http.MethodDelete,
			seed: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app", UserID: "owner", Name: "Function", Status: "active"}).Error)
			},
			verifyItem: func(t *testing.T, db *gorm.DB) {
				var count int64
				require.NoError(t, db.Unscoped().Model(&models.CloudFunction{}).Where("id = ?", "function").Count(&count).Error)
				require.Equal(t, int64(1), count)
			},
			module: "cloud_function",
			action: "delete",
		},
		{
			name:     "change cloud function status",
			table:    "cloud_functions",
			callback: "api002-cloud-function-status-failure",
			register: func(db *gorm.DB, name string, callback func(*gorm.DB)) error {
				return db.Callback().Update().Before("gorm:update").Register(name, callback)
			},
			handler: UpdateCloudFunctionStatus,
			method:  http.MethodPut,
			body:    map[string]any{"status": "inactive"},
			seed: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app", UserID: "owner", Name: "Function", Status: "active"}).Error)
			},
			verifyItem: func(t *testing.T, db *gorm.DB) {
				var item models.CloudFunction
				require.NoError(t, db.First(&item, "id = ?", "function").Error)
				require.Equal(t, "active", item.Status)
			},
			module: "cloud_function",
			action: "status_change",
		},
		{
			name:     "cancel cloud push",
			table:    "cloud_pushes",
			callback: "api002-cloud-push-cancel-failure",
			register: func(db *gorm.DB, name string, callback func(*gorm.DB)) error {
				return db.Callback().Update().Before("gorm:update").Register(name, callback)
			},
			handler: CancelCloudPush,
			method:  http.MethodPost,
			seed: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Create(&models.CloudPush{ID: "push", AppID: "app", UserID: "owner", Title: "Push", TargetType: "all", Status: models.CloudPushStatusPending}).Error)
			},
			verifyItem: func(t *testing.T, db *gorm.DB) {
				var item models.CloudPush
				require.NoError(t, db.First(&item, "id = ?", "push").Error)
				require.Equal(t, models.CloudPushStatusPending, item.Status)
			},
			module: "cloud_push",
			action: "cancel",
		},
		{
			name:     "delete cloud push",
			table:    "cloud_pushes",
			callback: "api002-cloud-push-delete-failure",
			register: func(db *gorm.DB, name string, callback func(*gorm.DB)) error {
				return db.Callback().Delete().Before("gorm:delete").Register(name, callback)
			},
			handler: DeleteCloudPush,
			method:  http.MethodDelete,
			seed: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Create(&models.CloudPush{ID: "push", AppID: "app", UserID: "owner", Title: "Push", TargetType: "all", Status: models.CloudPushStatusSent}).Error)
			},
			verifyItem: func(t *testing.T, db *gorm.DB) {
				var count int64
				require.NoError(t, db.Unscoped().Model(&models.CloudPush{}).Where("id = ?", "push").Count(&count).Error)
				require.Equal(t, int64(1), count)
			},
			module: "cloud_push",
			action: "delete",
		},
		{
			name:     "retry cloud push",
			table:    "cloud_pushes",
			callback: "api002-cloud-push-retry-failure",
			register: func(db *gorm.DB, name string, callback func(*gorm.DB)) error {
				return db.Callback().Update().Before("gorm:update").Register(name, callback)
			},
			handler: RetryCloudPush,
			method:  http.MethodPost,
			seed: func(t *testing.T, db *gorm.DB) {
				require.NoError(t, db.Create(&models.CloudPush{ID: "push", AppID: "app", UserID: "owner", Title: "Push", TargetType: "all", Status: models.CloudPushStatusFailed}).Error)
			},
			verifyItem: func(t *testing.T, db *gorm.DB) {
				var item models.CloudPush
				require.NoError(t, db.First(&item, "id = ?", "push").Error)
				require.Equal(t, models.CloudPushStatusFailed, item.Status)
			},
			module: "cloud_push",
			action: "retry",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := setupAPI002AdministrativeWriteTest(t)
			test.seed(t, db)
			require.NoError(t, test.register(db, test.callback, func(tx *gorm.DB) {
				if tx.Statement.Schema != nil && tx.Statement.Schema.Table == test.table {
					_ = tx.AddError(errors.New("forced administrative write failure"))
				}
			}))

			response := invokeJSONHandler(t, test.handler, test.method, "/", test.body, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner")
				c.Params = gin.Params{{Key: "id", Value: map[string]string{"cloud_configs": "config", "cloud_functions": "function", "cloud_pushes": "push"}[test.table]}}
			})

			require.Equal(t, http.StatusInternalServerError, response.Code)
			test.verifyItem(t, db)

			var successfulAudits int64
			require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", test.module, test.action, true).Count(&successfulAudits).Error)
			require.Zero(t, successfulAudits)

			var failedAudits int64
			require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", test.module, test.action, false).Count(&failedAudits).Error)
			require.Equal(t, int64(1), failedAudits)
		})
	}
}
