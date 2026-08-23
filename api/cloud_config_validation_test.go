/******************************************************************************
 *  File: api/cloud_config_validation_test.go
 *  Description: Unit tests for cloud_config_validation module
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

func TestReviewCLD020CloudConfigCreateRejectsInvalidContracts(t *testing.T) {
	cases := []struct {
		name string
		body map[string]any
	}{
		{name: "unsupported type", body: map[string]any{"type": "lua", "value": "value"}},
		{name: "unsupported status", body: map[string]any{"type": "string", "status": "enabled", "value": "value"}},
		{name: "invalid number", body: map[string]any{"type": "number", "value": "abc"}},
		{name: "invalid boolean", body: map[string]any{"type": "boolean", "value": "maybe"}},
		{name: "invalid json", body: map[string]any{"type": "json", "value": `{"missing":`}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			db := setupAPI024CloudContextTest(t)
			require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)
			body := map[string]any{"app_id": "app", "key": "invalid"}
			for key, value := range test.body {
				body[key] = value
			}

			response := invokeJSONHandler(t, CreateCloudConfig, http.MethodPost, "/cloud/configs", body, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", "owner")
			})

			require.Equal(t, http.StatusBadRequest, response.Code)
			var count int64
			require.NoError(t, db.Model(&models.CloudConfig{}).Count(&count).Error)
			require.Zero(t, count)
		})
	}
}

func TestReviewCLD020CloudConfigUpdateRejectsInvalidContractsWithoutMutation(t *testing.T) {
	db := setupAPI024CloudContextTest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app", UserID: "owner", Name: "app"}).Error)
	require.NoError(t, db.Create(&models.CloudConfig{ID: "config", AppID: "app", UserID: "owner", Key: "flag", Value: "true", Type: "boolean", Status: models.CloudConfigStatusActive, Version: 1}).Error)

	cases := []map[string]any{
		{"type": "lua"},
		{"status": "enabled"},
		{"type": "number", "value": "abc"},
		{"type": "boolean", "value": "maybe"},
		{"type": "json", "value": `{"missing":`},
	}
	for index, body := range cases {
		response := invokeJSONHandler(t, UpdateCloudConfig, http.MethodPut, "/cloud/configs/config", body, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "owner")
			c.Params = gin.Params{{Key: "id", Value: "config"}}
		})
		require.Equal(t, http.StatusBadRequest, response.Code, index)
		var stored models.CloudConfig
		require.NoError(t, db.First(&stored, "id = ?", "config").Error)
		require.Equal(t, "true", stored.Value)
		require.Equal(t, "boolean", stored.Type)
		require.Equal(t, models.CloudConfigStatusActive, stored.Status)
	}
}
