/******************************************************************************
 *  File: api/client_version_test.go
 *  Description: Unit tests for client_version
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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

func setupClientVersionTest(t *testing.T, forceUpdate bool, minVersion string) models.App {
	t.Helper()
	db, app, _, _ := setupClientAuthTestEnv(t)
	require.NoError(t, db.AutoMigrate(&models.AppVersion{}))
	app.AppID = "app-client-version-check"
	app.ForceUpdate = forceUpdate
	require.NoError(t, db.Create(&models.AppVersion{
		AppID:       app.AppID,
		UserID:      app.UserID,
		Version:     "2.0.0",
		VersionCode: 200,
		VersionKey:  "version-key-client-check",
		Status:      models.AppVersionStatusActive,
		Platform:    "all",
		ForceUpdate: forceUpdate,
		MinVersion:  minVersion,
	}).Error)
	return app
}

func TestClientCheckVersionRejectsInvalidVersionCode(t *testing.T) {
	for _, versionCode := range []string{"invalid", "0", "-1"} {
		t.Run(versionCode, func(t *testing.T) {
			app := setupClientVersionTest(t, false, "")
			response := invokeJSONHandler(t, ClientCheckVersion, http.MethodGet, "/client/version?version_code="+versionCode, nil, func(c *gin.Context, _ *http.Request) {
				c.Set("app", &app)
			})

			require.Equal(t, http.StatusBadRequest, response.Code)
			require.Contains(t, response.Body.String(), "version_code")
		})
	}
}

func TestClientCheckVersionDoesNotForceCodeOnlyClientAgainstStringMinimum(t *testing.T) {
	app := setupClientVersionTest(t, true, "1.5.0")
	response := invokeJSONHandler(t, ClientCheckVersion, http.MethodGet, "/client/version?version_code=100", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), `"has_update":true`)
	require.Contains(t, response.Body.String(), `"force_update":false`)
}

func TestValidateForcedTrialClientVersionRequiresVersionWhenForced(t *testing.T) {
	tests := []struct {
		name        string
		app         *models.App
		client      string
		wantMessage string
	}{
		{name: "missing version", app: &models.App{ForceUpdate: true, MinVersion: "2.0.0"}, wantMessage: "客户端版本不能为空"},
		{name: "below minimum", app: &models.App{ForceUpdate: true, MinVersion: "2.0.0"}, client: "1.9.0", wantMessage: "客户端版本过低"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateForcedTrialClientVersion(tt.app, tt.client)
			require.EqualError(t, err, tt.wantMessage+func() string {
				if tt.name == "below minimum" {
					return "，最低要求：2.0.0"
				}
				return ""
			}())
		})
	}
}

func TestValidateForcedTrialClientVersionAllowsConfiguredValidCases(t *testing.T) {
	require.NoError(t, validateForcedTrialClientVersion(&models.App{ForceUpdate: true, MinVersion: "2.0.0"}, "2.0.0"))
	require.NoError(t, validateForcedTrialClientVersion(&models.App{ForceUpdate: false, MinVersion: "2.0.0"}, ""))
	require.NoError(t, validateForcedTrialClientVersion(&models.App{ForceUpdate: true}, ""))
}
