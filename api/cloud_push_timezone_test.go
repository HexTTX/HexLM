/******************************************************************************
 *  File: api/cloud_push_timezone_test.go
 *  Description: Unit tests for cloud_push_timezone module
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
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestReviewAPI025CloudPushScheduleUsesBusinessTime(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

	response := invokeJSONHandler(t, CreateCloudPush, http.MethodPost, "/cloud/pushes", map[string]any{
		"app_id":       "app",
		"title":        "scheduled push",
		"target_type":  "all",
		"scheduled_at": "2026-07-30 10:00:00",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
	})

	require.Equal(t, http.StatusOK, response.Code)

	var payload struct {
		ScheduledAt *time.Time `json:"scheduled_at"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
	require.NotNil(t, payload.ScheduledAt)

	var stored models.CloudPush
	require.NoError(t, db.Where("app_id = ? AND title = ?", "app", "scheduled push").First(&stored).Error)
	require.NotNil(t, stored.ScheduledAt)

	want := time.Date(2026, time.July, 30, 2, 0, 0, 0, time.UTC)
	require.True(t, payload.ScheduledAt.Equal(want))
	require.True(t, stored.ScheduledAt.Equal(want))
	require.Equal(t, 10, stored.ScheduledAt.In(biztime.GetBizLocation()).Hour())
}
