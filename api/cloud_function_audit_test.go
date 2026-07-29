package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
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
