/******************************************************************************
 *  File: api/cloud_function_audit_test.go
 *  Description: Unit tests for cloud_function_audit module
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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestReviewAPI026CloudFunctionFailureCreatesAudit(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.CloudFunction{
		ID:      "function",
		AppID:   "app",
		UserID:  "owner",
		Name:    "broken function",
		Code:    `function main() { throw new Error("intentional failure"); }`,
		Runtime: "javascript",
		Timeout: 1,
		Status:  "active",
	}).Error)

	response := invokeJSONHandler(t, RunCloudFunction, http.MethodPost, "/cloud/functions/function/run", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
		c.Params = gin.Params{{Key: "id", Value: "function"}}
	})

	require.Equal(t, http.StatusOK, response.Code)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
	require.Equal(t, false, payload["success"])

	var failedAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ? AND success = ?", "cloud_function", "run", false).
		Count(&failedAudits).Error)
	require.Equal(t, int64(1), failedAudits)

	var successfulAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ? AND success = ?", "cloud_function", "run", true).
		Count(&successfulAudits).Error)
	require.Zero(t, successfulAudits)
}

func TestRunCloudFunctionRecordsSuccessfulExecution(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.CloudFunction{
		ID:      "successful-function",
		AppID:   "app",
		UserID:  "owner",
		Name:    "successful function",
		Code:    `function main(params) { return { ok: true, value: params.value }; }`,
		Runtime: "javascript",
		Timeout: 1,
		Status:  "active",
	}).Error)

	response := invokeJSONHandler(t, RunCloudFunction, http.MethodPost, "/cloud/functions/successful-function/run", map[string]any{
		"params": map[string]any{"value": "dragon"},
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
		c.Params = gin.Params{{Key: "id", Value: "successful-function"}}
	})

	require.Equal(t, http.StatusOK, response.Code)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
	require.Equal(t, true, payload["success"])
	require.Equal(t, map[string]any{"ok": true, "value": "dragon"}, payload["result"])

	var successfulAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ? AND success = ?", "cloud_function", "run", true).
		Count(&successfulAudits).Error)
	require.Equal(t, int64(1), successfulAudits)

	var failedAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ? AND success = ?", "cloud_function", "run", false).
		Count(&failedAudits).Error)
	require.Zero(t, failedAudits)
}

func TestRunCloudFunctionHonorsCanceledRequest(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.CloudFunction{
		ID:      "canceled-function",
		AppID:   "app",
		UserID:  "owner",
		Name:    "canceled function",
		Code:    `function main() { while (true) {} }`,
		Runtime: "javascript",
		Timeout: 1,
		Status:  "active",
	}).Error)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodPost, "/cloud/functions/canceled-function/run", nil).WithContext(ctx)
		ginContext.Set("user_id", "owner")
		ginContext.Params = gin.Params{{Key: "id", Value: "canceled-function"}}
		RunCloudFunction(ginContext)
		close(done)
	}()

	require.Eventually(t, func() bool {
		cloudFunctionRuns.mu.Lock()
		defer cloudFunctionRuns.mu.Unlock()
		return cloudFunctionRuns.byFunction["canceled-function"] == 1
	}, time.Second, 5*time.Millisecond, "cloud function run did not acquire execution capacity")

	startedAt := time.Now()
	cancel()
	select {
	case <-done:
	case <-time.After(250 * time.Millisecond):
		t.Fatal("handler did not exit after the request context was canceled")
	}
	require.Less(t, time.Since(startedAt), 250*time.Millisecond)
	cloudFunctionRuns.mu.Lock()
	activeRuns := cloudFunctionRuns.byFunction["canceled-function"]
	cloudFunctionRuns.mu.Unlock()
	require.Zero(t, activeRuns)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
	require.Equal(t, false, payload["success"])
	require.Contains(t, payload["error"], "执行错误")

	var failedAudits int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ? AND success = ?", "cloud_function", "run", false).
		Count(&failedAudits).Error)
	require.Equal(t, int64(1), failedAudits)
	assertNoSuccessfulAPI024Audit(t, db, "cloud_function", "run")
}

func TestRunCloudFunctionRejectsUnavailableAndInvalidRequests(t *testing.T) {
	t.Run("missing function", func(t *testing.T) {
		db := setupAPI024CloudContextTest(t)
		response := invokeJSONHandler(t, RunCloudFunction, http.MethodPost, "/cloud/functions/missing/run", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "owner")
			c.Params = gin.Params{{Key: "id", Value: "missing"}}
		})

		require.Equal(t, http.StatusNotFound, response.Code)
		assertRunCloudFunctionCreatesNoAudit(t, db)
	})

	t.Run("inactive function", func(t *testing.T) {
		db := setupAPI024CloudContextTest(t)
		require.NoError(t, db.Create(&models.CloudFunction{
			ID:     "inactive-function",
			AppID:  "app",
			UserID: "owner",
			Name:   "inactive function",
			Status: "inactive",
		}).Error)
		response := invokeJSONHandler(t, RunCloudFunction, http.MethodPost, "/cloud/functions/inactive-function/run", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "owner")
			c.Params = gin.Params{{Key: "id", Value: "inactive-function"}}
		})

		require.Equal(t, http.StatusBadRequest, response.Code)
		assertRunCloudFunctionCreatesNoAudit(t, db)
	})

	t.Run("malformed JSON", func(t *testing.T) {
		db := setupAPI024CloudContextTest(t)
		require.NoError(t, db.Create(&models.CloudFunction{
			ID:     "invalid-request-function",
			AppID:  "app",
			UserID: "owner",
			Name:   "invalid request function",
			Status: "active",
		}).Error)
		response := httptest.NewRecorder()
		ginContext, _ := gin.CreateTestContext(response)
		ginContext.Request = httptest.NewRequest(http.MethodPost, "/cloud/functions/invalid-request-function/run", strings.NewReader("{"))
		ginContext.Request.Header.Set("Content-Type", "application/json")
		ginContext.Set("user_id", "owner")
		ginContext.Params = gin.Params{{Key: "id", Value: "invalid-request-function"}}
		RunCloudFunction(ginContext)

		require.Equal(t, http.StatusOK, response.Code)
		assertRunCloudFunctionCreatesNoAudit(t, db)
	})

	t.Run("execution capacity exhausted", func(t *testing.T) {
		db := setupAPI024CloudContextTest(t)
		require.NoError(t, db.Create(&models.CloudFunction{
			ID:     "busy-function",
			AppID:  "busy-app",
			UserID: "owner",
			Name:   "busy function",
			Status: "active",
		}).Error)
		cloudFunctionRuns.mu.Lock()
		cloudFunctionRuns.byFunction["busy-function"] = maxCloudFunctionConcurrency
		cloudFunctionRuns.mu.Unlock()
		t.Cleanup(func() {
			cloudFunctionRuns.mu.Lock()
			delete(cloudFunctionRuns.byFunction, "busy-function")
			cloudFunctionRuns.mu.Unlock()
		})

		response := invokeJSONHandler(t, RunCloudFunction, http.MethodPost, "/cloud/functions/busy-function/run", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "owner")
			c.Params = gin.Params{{Key: "id", Value: "busy-function"}}
		})

		require.Equal(t, http.StatusOK, response.Code)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
		require.Equal(t, false, payload["success"])
		require.Equal(t, "CLOUD_FUNCTION_CONCURRENCY_EXCEEDED", payload["code"])
		require.Equal(t, "0ms", payload["duration"])

		var failedAudits int64
		require.NoError(t, db.Model(&models.OperationLog{}).
			Where("module = ? AND action = ? AND success = ?", "cloud_function", "run", false).
			Count(&failedAudits).Error)
		require.Equal(t, int64(1), failedAudits)
		assertNoSuccessfulAPI024Audit(t, db, "cloud_function", "run")
	})
}

func assertRunCloudFunctionCreatesNoAudit(t *testing.T, db *gorm.DB) {
	t.Helper()

	var audits int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ?", "cloud_function", "run").
		Count(&audits).Error)
	require.Zero(t, audits)
}
