/******************************************************************************
 *  File: api/cloud_client_push_test.go
 *  Description: Unit tests for cloud_client_push module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientGetCloudPushesRejectsPageAboveServiceLimit(t *testing.T) {
	app := models.App{AppID: "app-cloud-push-page", UserID: "owner"}
	user := models.LicenseUser{UserID: "user-cloud-push-page", AppID: app.AppID}

	response := invokeJSONHandler(t, ClientGetCloudPushes, http.MethodGet, "/client/cloud-pushes?page=1000001", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
	})

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(kit.CodeParamError), decodeJSONBody(t, response)["code"])
}

func TestContainsTargetValue(t *testing.T) {
	t.Parallel()

	assert.True(t, containsTargetValue("user-1,user-2,user-3", "user-2"))
	assert.True(t, containsTargetValue(" user-1, user-2 ", "user-2"))
	assert.False(t, containsTargetValue("user-11,user-12", "user-1"))
	assert.False(t, containsTargetValue("", "user-1"))
}

func TestCloudPushTargetsCurrentClient(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		push     models.CloudPush
		userID   string
		deviceID string
		want     bool
	}{
		{
			name: "all target always matches",
			push: models.CloudPush{TargetType: "all"},
			want: true,
		},
		{
			name:   "user target matches current user",
			push:   models.CloudPush{TargetType: "user", TargetValue: "user-a,user-b"},
			userID: "user-b",
			want:   true,
		},
		{
			name:   "user target does not partial match",
			push:   models.CloudPush{TargetType: "user", TargetValue: "user-ab,user-bc"},
			userID: "user-a",
			want:   false,
		},
		{
			name:     "device target matches current device",
			push:     models.CloudPush{TargetType: "device", TargetValue: "dev-1,dev-2"},
			deviceID: "dev-2",
			want:     true,
		},
		{
			name:   "unknown target type does not match",
			push:   models.CloudPush{TargetType: "tag", TargetValue: "vip"},
			userID: "user-a",
			want:   false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, cloudPushTargetsCurrentClient(&tt.push, tt.userID, tt.deviceID))
		})
	}
}
