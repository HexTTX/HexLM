package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const endUserTestOwner = "end-user-owner"

func setupEndUserAPITest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	oldDB, oldCache, oldConfig := core.DB, core.Cache, config.ConfigData
	cfg := config.DefaultConfig()
	cfg.Password.KdfMemory, cfg.Password.KdfTime = 8, 1
	config.ConfigData, core.Cache = cfg, nil
	require.NoError(t, kit.InitLogger("", "error", false))
	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.EndUser{}, &models.Credential{}, &models.Entitlement{}, &models.EnforcementRecord{},
		&models.RedeemCode{}, &models.CoinSpend{}, &models.Order{}, &models.Session{}, &models.LoginLog{}, &models.OperationLog{},
		&models.Device{}, &models.ReissueCredential{},
	))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB, core.Cache, config.ConfigData = oldDB, oldCache, oldConfig
	})
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "end-user-line", UserID: endUserTestOwner, Name: "Line"},
		{AppID: "end-user-other-line", UserID: "someone-else", Name: "Other"},
	}).Error)
	return db
}

func callEndUserAPI(t *testing.T, handler gin.HandlerFunc, method, path, id, owner string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", owner)
		if id != "" {
			c.Params = gin.Params{{Key: "id", Value: id}}
		}
	})
}

func createEndUserThroughAPI(t *testing.T, body map[string]any) string {
	t.Helper()
	response := callEndUserAPI(t, CreateEndUser, http.MethodPost, "/license/users", "", endUserTestOwner, body)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	return decodeJSONBody(t, response)["id"].(string)
}

func TestEndUserAPICreatesListsAndShowsAccounts(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "alice", "email": "alice@example.com", "password": "Correct-Horse-9"})

	for _, tc := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{"app_id": "end-user-line", "user_name": "alice", "password": "Correct-Horse-9"}, http.StatusConflict},
		{map[string]any{"app_id": "end-user-line", "email": "ALICE@example.com", "password": "Correct-Horse-9"}, http.StatusConflict},
		{map[string]any{"app_id": "end-user-line", "user_name": "bob", "password": "weak"}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "password": "Correct-Horse-9"}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "email": "not-an-email", "password": "Correct-Horse-9"}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-other-line", "user_name": "carol", "password": "Correct-Horse-9"}, http.StatusForbidden},
	} {
		response := callEndUserAPI(t, CreateEndUser, http.MethodPost, "/license/users", "", endUserTestOwner, tc.body)
		require.Equal(t, tc.code, response.Code, "%v: %s", tc.body, response.Body.String())
	}

	response := callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?app_id=end-user-line&field=email&keyword=ALICE@example.com", "", endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code)
	list := decodeJSONBody(t, response)
	require.EqualValues(t, 1, list["total"])
	item := list["items"].([]any)[0].(map[string]any)
	require.Equal(t, id, item["id"])
	require.NotContains(t, response.Body.String(), "alice@example.com", "lists only show masked contacts")

	require.Equal(t, http.StatusBadRequest, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?status=banned", "", endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?app_id=end-user-other-line", "", endUserTestOwner, nil).Code)
	all := decodeJSONBody(t, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users", "", endUserTestOwner, nil))
	require.EqualValues(t, 1, all["total"], "without a line, every owned line counts")

	response = callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "alice", decodeJSONBody(t, response)["user_name"])
	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, "someone-else", nil).Code)
	require.Equal(t, http.StatusNotFound, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/missing", "missing", endUserTestOwner, nil).Code)
	for _, handler := range []gin.HandlerFunc{GetEndUserRedemptions, GetEndUserEnforcements, GetEndUserSessions} {
		response := callEndUserAPI(t, handler, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil)
		require.Equal(t, http.StatusOK, response.Code)
		require.Empty(t, decodeJSONBody(t, response)["items"])
	}

	var audit models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ?", endUserAuditModule, "create", id).First(&audit).Error)
}

func TestEndUserAPIHoldsReleasesAndResetsPasswords(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "dave", "password": "Correct-Horse-9"})
	require.NoError(t, db.Create(&models.Session{SessionID: "dave-session", AppID: "end-user-line", UserID: id, SessionToken: "dave-token", Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now()}).Error)

	require.Equal(t, http.StatusOK, callEndUserAPI(t, HoldEndUser, http.MethodPost, "/hold", id, endUserTestOwner, nil).Code)
	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "dave-session").Take(&session).Error)
	require.Equal(t, models.SessionStatusOffline, session.Status, "a hold ends the sessions on the spot")
	listed := decodeJSONBody(t, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?app_id=end-user-line&status=held", "", endUserTestOwner, nil))
	require.EqualValues(t, 1, listed["total"])

	require.Equal(t, http.StatusOK, callEndUserAPI(t, ReleaseEndUser, http.MethodPost, "/release", id, endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, ReleaseEndUser, http.MethodPost, "/release", id, endUserTestOwner, nil).Code)

	require.Equal(t, http.StatusOK, callEndUserAPI(t, ResetEndUserPassword, http.MethodPost, "/reset-password", id, endUserTestOwner, map[string]any{"new_password": "Fresh-Horse-7"}).Code)
	require.Equal(t, http.StatusBadRequest, callEndUserAPI(t, ResetEndUserPassword, http.MethodPost, "/reset-password", id, endUserTestOwner, map[string]any{"new_password": "weak"}).Code)
	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, HoldEndUser, http.MethodPost, "/hold", id, "someone-else", nil).Code)

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("target_id = ?", id).Order("created_at").Pluck("action", &actions).Error)
	require.Subset(t, actions, []string{"create", "hold", "release", "reset_password"})
}

func TestEndUserAPIReportsLostDogsOnlyForHardkeys(t *testing.T) {
	db := setupEndUserAPITest(t)
	now := time.Now()
	dog := "dog-api"
	require.NoError(t, db.Create(&models.EndUser{EndUserID: "hardkey-user", AppID: "end-user-line", Mode: models.EndUserModeHardKey, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Credential{CredentialID: "hardkey-credential", AppID: "end-user-line", EndUserID: "hardkey-user", DogID: &dog, CreatedAt: now, UpdatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Entitlement{EntitlementID: "hardkey-entitlement", AppID: "end-user-line", EndUserID: "hardkey-user", CreatedAt: now, UpdatedAt: now}).Error)
	account := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "erin", "password": "Correct-Horse-9"})

	require.Equal(t, http.StatusOK, callEndUserAPI(t, ReportEndUserLostDog, http.MethodPost, "/report-lost-dog", "hardkey-user", endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, ReportEndUserLostDog, http.MethodPost, "/report-lost-dog", "hardkey-user", endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, ReportEndUserLostDog, http.MethodPost, "/report-lost-dog", account, endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, ResetEndUserPassword, http.MethodPost, "/reset-password", "hardkey-user", endUserTestOwner, map[string]any{"new_password": "Fresh-Horse-7"}).Code)
}

func TestEndUserAPIExportsAndErases(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "email": "frank@example.com", "password": "Correct-Horse-9"})

	response := callEndUserAPI(t, ExportEndUser, http.MethodGet, "/export", id, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Header().Get("Content-Disposition"), "hexlm-user-"+id+".json")
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	export := decodeJSONBody(t, response)
	require.Equal(t, "frank@example.com", export["credential"].(map[string]any)["email"])
	require.NotContains(t, response.Body.String(), "argon2", "no password hash leaves the server")
	var exportAudit int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("action = ? AND target_id = ?", "data_export", id).Count(&exportAudit).Error)
	require.EqualValues(t, 1, exportAudit)

	require.Equal(t, http.StatusBadRequest, callEndUserAPI(t, EraseEndUser, http.MethodDelete, "/license/users/"+id, id, endUserTestOwner, map[string]any{"confirm": "wrong"}).Code)
	require.Equal(t, http.StatusOK, callEndUserAPI(t, HoldEndUser, http.MethodPost, "/hold", id, endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusConflict, callEndUserAPI(t, EraseEndUser, http.MethodDelete, "/license/users/"+id, id, endUserTestOwner, map[string]any{"confirm": id}).Code)
	require.Equal(t, http.StatusOK, callEndUserAPI(t, ReleaseEndUser, http.MethodPost, "/release", id, endUserTestOwner, nil).Code)
	require.Equal(t, http.StatusForbidden, callEndUserAPI(t, EraseEndUser, http.MethodDelete, "/license/users/"+id, id, "someone-else", map[string]any{"confirm": id}).Code)
	require.Equal(t, http.StatusOK, callEndUserAPI(t, EraseEndUser, http.MethodDelete, "/license/users/"+id, id, endUserTestOwner, map[string]any{"confirm": id}).Code)
	require.Equal(t, http.StatusNotFound, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil).Code)
	var eraseAudit int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("action = ? AND target_id = ?", "erase", id).Count(&eraseAudit).Error)
	require.EqualValues(t, 1, eraseAudit)
}
