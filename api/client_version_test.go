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
