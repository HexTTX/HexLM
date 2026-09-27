/******************************************************************************
 *  File: api/cloud_push_handler_coverage_test.go
 *  Description: Supplementary coverage tests for cloud_push_handler
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"net/http/httptest"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCloudPushHandlersListStatsCreateCancelRetryAndDelete(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	ownerID := "cloud-push-handler-owner"
	appID := "cloud-push-handler-app"
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: ownerID, Name: "Cloud Push App"}).Error)
	require.NoError(t, db.Create([]models.CloudPush{
		{ID: "push-handler-sent", AppID: appID, UserID: ownerID, Title: "Sent", Content: "content", TargetType: "all", Status: models.CloudPushStatusSent},
		{ID: "push-handler-pending", AppID: appID, UserID: ownerID, Title: "Pending", Content: "content", TargetType: "all", Status: models.CloudPushStatusPending},
		{ID: "push-handler-failed", AppID: appID, UserID: ownerID, Title: "Failed", Content: "content", TargetType: "all", Status: models.CloudPushStatusFailed},
	}).Error)

	invoke := func(handler gin.HandlerFunc, method, path, id string, body any) *httptest.ResponseRecorder {
		return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", ownerID)
			if id != "" {
				c.Params = gin.Params{{Key: "id", Value: id}}
			}
		})
	}
	response := invoke(GetCloudPushes, http.MethodGet, "/cloud/pushes?app_id="+appID+"&status=sent&page=0&page_size=200", "", nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])
	response = invoke(GetCloudPushStats, http.MethodGet, "/cloud/pushes/stats?app_id="+appID, "", nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(3), decodeJSONBody(t, response)["total"])

	response = invoke(CreateCloudPush, http.MethodPost, "/cloud/pushes", "", map[string]any{
		"app_id": appID, "title": "Created", "content": "body", "target_type": "all", "scheduled_at": "2026-08-26 22:00:00",
	})
	require.Equal(t, http.StatusOK, response.Code)
	createdID := decodeJSONBody(t, response)["id"].(string)

	response = invoke(CancelCloudPush, http.MethodPost, "/cloud/pushes/"+createdID+"/cancel", createdID, nil)
	require.Equal(t, http.StatusOK, response.Code)
	response = invoke(RetryCloudPush, http.MethodPost, "/cloud/pushes/"+createdID+"/retry", createdID, nil)
	require.Equal(t, http.StatusOK, response.Code)
	response = invoke(CancelCloudPush, http.MethodPost, "/cloud/pushes/"+createdID+"/cancel", createdID, nil)
	require.Equal(t, http.StatusOK, response.Code)
	response = invoke(DeleteCloudPush, http.MethodDelete, "/cloud/pushes/"+createdID, createdID, nil)
	require.Equal(t, http.StatusOK, response.Code)
}

func TestCloudPushHandlersRejectInvalidTargetsAndOwnership(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "cloud-owner-app", UserID: "cloud-owner", Name: "App"}).Error)
	response := invokeJSONHandler(t, CreateCloudPush, http.MethodPost, "/cloud/pushes", map[string]any{
		"app_id": "cloud-owner-app", "title": "Unsupported", "target_type": "tag", "target_value": "vip",
	}, func(c *gin.Context, _ *http.Request) { c.Set("user_id", "cloud-owner") })
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeJSONHandler(t, CreateCloudPush, http.MethodPost, "/cloud/pushes", map[string]any{
		"app_id": "cloud-owner-app", "title": "Bad time", "target_type": "all", "scheduled_at": "invalid",
	}, func(c *gin.Context, _ *http.Request) { c.Set("user_id", "cloud-owner") })
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeJSONHandler(t, GetCloudPushes, http.MethodGet, "/cloud/pushes?app_id=foreign", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "cloud-owner")
	})
	require.Equal(t, http.StatusForbidden, response.Code)

	require.Equal(t, []string{"a", "b"}, splitTargetValue(" a, ,b "))
	require.Nil(t, splitTargetValue(""))
	require.True(t, isCloudPushTargetValidationError(services.ErrCloudPushTargetInvalid))
}
