/******************************************************************************
 *  File: api/cloud_push_schedule_validation_test.go
 *  Description: Unit tests for cloud_push_schedule_validation module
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
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestReviewAPI029CloudPushRejectsInvalidSchedule(t *testing.T) {
	for _, scheduledAt := range []string{
		"2026-13-99 10:00:00",
		"2026-07-30T10:00:00Z",
		"2026-07-30 10:00",
	} {
		t.Run(scheduledAt, func(t *testing.T) {
			db := setupAPI024CloudContextTest(t)
			require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

			response := invokeJSONHandler(t, CreateCloudPush, http.MethodPost, "/cloud/pushes", map[string]any{
				"app_id":       "app",
				"title":        "invalid schedule",
				"target_type":  "all",
				"scheduled_at": scheduledAt,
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
