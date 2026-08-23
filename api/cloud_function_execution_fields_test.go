/******************************************************************************
 *  File: api/cloud_function_execution_fields_test.go
 *  Description: Unit tests for cloud_function_execution_fields module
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
	"context"
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestReviewAPI027CloudFunctionRejectsUnsupportedRuntime(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

	response := invokeJSONHandler(t, CreateCloudFunction, http.MethodPost, "/cloud/functions", map[string]any{
		"app_id":       "app",
		"name":         "unsupported runtime",
		"runtime":      "lua",
		"trigger_type": "manual",
		"status":       "active",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
	})

	require.Equal(t, http.StatusBadRequest, response.Code)
	var functions int64
	require.NoError(t, db.Model(&models.CloudFunction{}).Count(&functions).Error)
	require.Zero(t, functions)
	var successfulAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ? AND success = ?", "cloud_function", "create", true).
		Count(&successfulAudits).Error)
	require.Zero(t, successfulAudits)
}

func TestReviewAPI027CloudFunctionRejectsInvalidExecutionFieldUpdates(t *testing.T) {
	cases := []struct {
		name string
		body map[string]any
	}{
		{name: "unsupported runtime", body: map[string]any{"runtime": "lua"}},
		{name: "empty runtime", body: map[string]any{"runtime": ""}},
		{name: "unsupported trigger", body: map[string]any{"trigger_type": "cron"}},
		{name: "empty trigger", body: map[string]any{"trigger_type": ""}},
		{name: "unsupported status", body: map[string]any{"status": "archived"}},
		{name: "empty status", body: map[string]any{"status": ""}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			db := setupAPI024CloudContextTest(t)
			require.NoError(t, db.Create(&models.CloudFunction{
				ID:          "function",
				AppID:       "app",
				UserID:      "owner",
				Name:        "function",
				Runtime:     "javascript",
				TriggerType: "manual",
				Status:      "active",
			}).Error)

			response := invokeJSONHandler(t, UpdateCloudFunction, http.MethodPut, "/cloud/functions/function", test.body, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner")
				c.Params = gin.Params{{Key: "id", Value: "function"}}
			})

			require.Equal(t, http.StatusBadRequest, response.Code)
			var stored models.CloudFunction
			require.NoError(t, db.First(&stored, "id = ?", "function").Error)
			require.Equal(t, "javascript", stored.Runtime)
			require.Equal(t, "manual", stored.TriggerType)
			require.Equal(t, "active", stored.Status)
		})
	}
}

func TestReviewAPI027CloudFunctionDefaultsOmittedExecutionFields(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

	response := invokeJSONHandler(t, CreateCloudFunction, http.MethodPost, "/cloud/functions", map[string]any{
		"app_id": "app",
		"name":   "default execution fields",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
	})

	require.Equal(t, http.StatusOK, response.Code)
	var stored models.CloudFunction
	require.NoError(t, db.Where("app_id = ? AND name = ?", "app", "default execution fields").First(&stored).Error)
	require.Equal(t, "javascript", stored.Runtime)
	require.Equal(t, "manual", stored.TriggerType)
}

func TestReviewCLD018CloudFunctionRejectsUnimplementedTriggerContracts(t *testing.T) {
	tests := []struct {
		name string
		body map[string]any
	}{
		{name: "http trigger", body: map[string]any{"trigger_type": "http"}},
		{name: "schedule trigger", body: map[string]any{"trigger_type": "schedule"}},
		{name: "event trigger", body: map[string]any{"trigger_type": "event"}},
		{name: "unknown trigger", body: map[string]any{"trigger_type": "queue"}},
		{name: "manual trigger config", body: map[string]any{"trigger_type": "manual", "trigger_config": `{"path":"/run"}`}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := setupAPI024CloudContextTest(t)
			require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

			body := map[string]any{"app_id": "app", "name": "manual only"}
			for key, value := range test.body {
				body[key] = value
			}
			response := invokeJSONHandler(t, CreateCloudFunction, http.MethodPost, "/cloud/functions", body, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner")
			})

			require.Equal(t, http.StatusBadRequest, response.Code)
			var count int64
			require.NoError(t, db.Model(&models.CloudFunction{}).Count(&count).Error)
			require.Zero(t, count)
		})
	}
}

func TestReviewCLD018CloudFunctionReconciliationCasesAreScopedAndVisible(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)
	require.NoError(t, db.Create(&models.CloudFunctionTriggerReconciliationCase{
		CloudFunctionID:       "function",
		AppID:                 "app",
		UserID:                "owner",
		OriginalTriggerType:   "schedule",
		OriginalTriggerConfig: `{"cron":"0 * * * *"}`,
		Reason:                "unsupported_trigger_type",
		Status:                models.CloudFunctionTriggerReconciliationStatusPending,
	}).Error)
	require.NoError(t, db.Create(&models.CloudFunctionTriggerReconciliationCase{
		CloudFunctionID:       "other-function",
		AppID:                 "other-app",
		UserID:                "other-owner",
		OriginalTriggerType:   "event",
		OriginalTriggerConfig: `{}`,
		Reason:                "unsupported_trigger_type",
		Status:                models.CloudFunctionTriggerReconciliationStatusPending,
	}).Error)

	response := invokeJSONHandler(t, GetCloudFunctionTriggerReconciliationCases, http.MethodGet, "/cloud/functions/reconciliation-cases?app_id=app", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), "function")
	require.Contains(t, response.Body.String(), "schedule")
	require.NotContains(t, response.Body.String(), "other-function")

	forbidden := invokeJSONHandler(t, GetCloudFunctionTriggerReconciliationCases, http.MethodGet, "/cloud/functions/reconciliation-cases?app_id=other-app", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
	})
	require.Equal(t, http.StatusForbidden, forbidden.Code)
}

func TestReviewAPI027CloudFunctionDoesNotRunUnknownRuntime(t *testing.T) {
	result, err := executeCloudFunction(context.Background(), `function main() { return "executed"; }`, "python", nil, 1)

	require.Nil(t, result)
	require.Error(t, err)
}
