/******************************************************************************
 *  File: api/cloud_push_transition_test.go
 *  Description: Unit tests for cloud_push_transition module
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
	"net/http"
	"sync"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCancelCloudPushReturnsConflictWhenDispatchCompletesFirst(t *testing.T) {
	db := setupAPI002AdministrativeWriteTest(t)
	require.NoError(t, db.Create(&models.CloudPush{
		ID:         "push",
		AppID:      "app",
		UserID:     "owner",
		Title:      "Push",
		TargetType: "all",
		Status:     models.CloudPushStatusPending,
	}).Error)

	callbackName := "test:cloud-push-complete-before-cancel"
	var completeOnce sync.Once
	require.NoError(t, db.Callback().Query().After("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "cloud_pushes" {
			return
		}
		completeOnce.Do(func() {
			require.NoError(t, db.Exec("UPDATE cloud_pushes SET status = ? WHERE id = ?", models.CloudPushStatusSent, "push").Error)
		})
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Query().Remove(callbackName))
	})

	response := invokeJSONHandler(t, CancelCloudPush, http.MethodPost, "/", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
		c.Params = gin.Params{{Key: "id", Value: "push"}}
	})

	require.Equal(t, http.StatusConflict, response.Code)

	var push models.CloudPush
	require.NoError(t, db.First(&push, "id = ?", "push").Error)
	require.Equal(t, models.CloudPushStatusSent, push.Status)

	var successfulAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", "cloud_push", "cancel", true).Count(&successfulAudits).Error)
	require.Zero(t, successfulAudits)

	var failedAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", "cloud_push", "cancel", false).Count(&failedAudits).Error)
	require.Equal(t, int64(1), failedAudits)
}
