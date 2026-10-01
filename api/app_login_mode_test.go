package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func invokeAppInfoHandler(t *testing.T, handler gin.HandlerFunc, method string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, "/api/v1/apps/"+lineTestAppID, body, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", lineTestOwnerID)
		c.Params = gin.Params{{Key: "id", Value: lineTestAppID}}
	})
}

func putAppInfo(t *testing.T, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeAppInfoHandler(t, UpdateAppInfo, http.MethodPut, body)
}

func storeLineGraceWindow(t *testing.T, db *gorm.DB, seconds int) {
	t.Helper()
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Model(&models.App{}).
		Where("app_id = ?", lineTestAppID).Update("grace_window_seconds", seconds).Error)
}

func TestUpdateAppInfoPersistsAndReturnsEnterpriseEnabled(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account,card")
	require.NoError(t, db.AutoMigrate(&models.Organization{}))

	for _, enabled := range []bool{true, false} {
		recorder := putAppInfo(t, map[string]any{"enterprise_enabled": enabled})
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		require.Equal(t, enabled, reloadLineApp(t, db).EnterpriseEnabled)

		recorder = invokeAppInfoHandler(t, GetAppInfo, http.MethodGet, nil)
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		require.Equal(t, enabled, decodeJSONBody(t, recorder)["enterprise_enabled"])
	}
}

func TestEnterpriseAuthorizationStaysOnWhileAnOrganizationIsActive(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")
	require.NoError(t, db.AutoMigrate(&models.Organization{}))
	require.Equal(t, http.StatusOK, putAppInfo(t, map[string]any{"enterprise_enabled": true}).Code)
	org, err := services.NewOrganizationService(db).Create(lineTestAppID, services.OrganizationInput{Name: "Lab", SeatCap: 2}, time.Now())
	require.NoError(t, err)

	recorder := putAppInfo(t, map[string]any{"enterprise_enabled": false})
	require.Equal(t, http.StatusConflict, recorder.Code, recorder.Body.String())
	require.True(t, reloadLineApp(t, db).EnterpriseEnabled)

	_, _, err = services.NewOrganizationService(db).SetStatus(lineTestAppID, org.OrganizationID, models.OrgStatusDisabled, time.Now())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, putAppInfo(t, map[string]any{"enterprise_enabled": false}).Code)
	require.False(t, reloadLineApp(t, db).EnterpriseEnabled)
}

func TestUpdateAppInfoAcceptsAndNormalizesHardkeyLoginMode(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	recorder := putAppInfo(t, map[string]any{"login_mode": " account , card,hardkey "})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "account,card,hardkey", reloadLineApp(t, db).LoginMode)

	// The terminal protocol signs hardware keys in, so a line may serve dogs only.
	recorder = putAppInfo(t, map[string]any{"login_mode": "hardkey"})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "hardkey", reloadLineApp(t, db).LoginMode)
}

func TestUpdateAppInfoRejectsInvalidLoginMode(t *testing.T) {
	cases := []struct {
		name      string
		loginMode string
		message   string
	}{
		{name: "unknown token", loginMode: "account,sms", message: appLoginModeUnknownMessage},
		{name: "duplicate token", loginMode: "account,card,account", message: appLoginModeDuplicateMsg},
		{name: "empty", loginMode: " , ", message: appLoginModeEmptyMessage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupLineDeviceSessionTest(t, "account,card")

			recorder := putAppInfo(t, map[string]any{"login_mode": tc.loginMode})
			require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
			require.Equal(t, tc.message, decodeJSONBody(t, recorder)["error"])
			require.Equal(t, "account,card", reloadLineApp(t, db).LoginMode)
		})
	}
}

func TestUpdateAppInfoClearsGraceWindowWhenHardkeyRemoved(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account,hardkey")
	storeLineGraceWindow(t, db, 3600)

	recorder := putAppInfo(t, map[string]any{"login_mode": "account"})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	stored := reloadLineApp(t, db)
	require.Equal(t, "account", stored.LoginMode)
	require.Zero(t, stored.GraceWindowSeconds)
}

func TestUpdateAppInfoKeepsGraceWindowWithoutLoginMode(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account,hardkey")
	storeLineGraceWindow(t, db, 3600)

	recorder := putAppInfo(t, map[string]any{"enterprise_enabled": true})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	stored := reloadLineApp(t, db)
	require.Equal(t, "account,hardkey", stored.LoginMode)
	require.Equal(t, 3600, stored.GraceWindowSeconds)

	recorder = putAppInfo(t, map[string]any{"login_mode": "hardkey,account"})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, 3600, reloadLineApp(t, db).GraceWindowSeconds)
}

func TestUpdateAppInfoDefaultsGraceWindowWhenHardkeyTurnedOn(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	recorder := putAppInfo(t, map[string]any{"login_mode": "account,hardkey"})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, 3*24*3600, reloadLineApp(t, db).GraceWindowSeconds)

	// A hardkey line that was deliberately set to zero stays at zero on later saves.
	storeLineGraceWindow(t, db, 0)
	recorder = putAppInfo(t, map[string]any{"login_mode": "hardkey,account"})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Zero(t, reloadLineApp(t, db).GraceWindowSeconds)
}

func TestUpdateLineDeviceSessionAcceptsGraceAfterHardkeyEnabledViaAppInfo(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	recorder := patchLine(t, `{"grace_window_seconds": 3600}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())

	recorder = putAppInfo(t, map[string]any{"login_mode": "account,hardkey"})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	recorder = patchLine(t, `{"grace_window_seconds": 3600}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, 3600, reloadLineApp(t, db).GraceWindowSeconds)
}
