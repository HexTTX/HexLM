/******************************************************************************
 *  File: api/cloud_push_target_validation_test.go
 *  Description: Unit tests for cloud_push_target_validation module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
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

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCloudPushCreateRejectsUnsupportedTargetsWithoutSuccessAudit(t *testing.T) {
	for _, targetType := range []string{"tag", "unknown"} {
		t.Run(targetType, func(t *testing.T) {
			db := setupAPI024CloudContextTest(t)
			require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

			response := invokeJSONHandler(t, CreateCloudPush, http.MethodPost, "/cloud/pushes", map[string]any{
				"app_id":       "app",
				"title":        "unsupported target",
				"target_type":  targetType,
				"target_value": "vip",
			}, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner")
			})

			require.Equal(t, http.StatusBadRequest, response.Code)
			var pushCount int64
			require.NoError(t, db.Model(&models.CloudPush{}).Count(&pushCount).Error)
			require.Zero(t, pushCount)
			var successfulAudits int64
			require.NoError(t, db.Model(&models.OperationLog{}).
				Where("module = ? AND action = ? AND success = ?", "cloud_push", "create", true).
				Count(&successfulAudits).Error)
			require.Zero(t, successfulAudits)
		})
	}
}

func TestCloudPushSendReturnsErrorWithoutSuccessAuditWhenTargetCountQueryFails(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.AutoMigrate(&models.LicenseUser{}))
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)
	require.NoError(t, db.Create(&models.CloudPush{
		ID:         "push",
		AppID:      "app",
		UserID:     "owner",
		Title:      "target count error",
		TargetType: "all",
		Status:     models.CloudPushStatusPending,
	}).Error)

	injectedErr := errors.New("target count query failed")
	callbackName := "test:cloud-push-send-target-count-failure"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == (&models.LicenseUser{}).TableName() {
			_ = tx.AddError(injectedErr)
		}
	}))

	response := invokeJSONHandler(t, SendCloudPush, http.MethodPost, "/cloud/pushes/push/send", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
		c.Params = gin.Params{{Key: "id", Value: "push"}}
	})

	require.NoError(t, db.Callback().Query().Remove(callbackName))
	require.Equal(t, http.StatusInternalServerError, response.Code)
	var stored models.CloudPush
	require.NoError(t, db.First(&stored, "id = ?", "push").Error)
	require.Equal(t, models.CloudPushStatusPending, stored.Status)
	assertNoSuccessfulAPI024Audit(t, db, "cloud_push", "send")
}
