/******************************************************************************
 *  File: api/cloud_function_timeout_test.go
 *  Description: Unit tests for cloud_function_timeout module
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

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestReviewAPI028CloudFunctionNormalizesNonpositiveTimeout(t *testing.T) {
	for _, timeout := range []int{0, -1} {
		t.Run("create", func(t *testing.T) {
			db := setupAPI024CloudContextTest(t)
			require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)

			response := invokeJSONHandler(t, CreateCloudFunction, http.MethodPost, "/cloud/functions", map[string]any{
				"app_id":  "app",
				"name":    "nonpositive timeout",
				"timeout": timeout,
			}, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner")
			})

			require.Equal(t, http.StatusOK, response.Code)
			var payload struct {
				Timeout int `json:"timeout"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
			require.Equal(t, 30, payload.Timeout)

			var stored models.CloudFunction
			require.NoError(t, db.Where("app_id = ? AND name = ?", "app", "nonpositive timeout").First(&stored).Error)
			require.Equal(t, 30, stored.Timeout)
		})
	}
}

func TestReviewAPI028CloudFunctionUpdateNormalizesNonpositiveTimeout(t *testing.T) {
	for _, timeout := range []int{0, -1} {
		t.Run("update", func(t *testing.T) {
			db := setupAPI024CloudContextTest(t)
			require.NoError(t, db.Create(&models.CloudFunction{
				ID:          "function",
				AppID:       "app",
				UserID:      "owner",
				Name:        "function",
				Runtime:     "javascript",
				TriggerType: "manual",
				Status:      "active",
				Timeout:     5,
			}).Error)

			response := invokeJSONHandler(t, UpdateCloudFunction, http.MethodPut, "/cloud/functions/function", map[string]any{
				"timeout": timeout,
			}, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner")
				c.Params = gin.Params{{Key: "id", Value: "function"}}
			})

			require.Equal(t, http.StatusOK, response.Code)
			var payload struct {
				Timeout int `json:"timeout"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
			require.Equal(t, 30, payload.Timeout)

			var stored models.CloudFunction
			require.NoError(t, db.First(&stored, "id = ?", "function").Error)
			require.Equal(t, 30, stored.Timeout)
		})
	}
}
