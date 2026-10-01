package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const versionTestOwner = "version-owner"

// setupVersionHandlerTest creates one line of versionTestOwner and an empty session store.
func setupVersionHandlerTest(t *testing.T) (*gorm.DB, *termsession.MemoryStore, models.App) {
	t.Helper()
	oldDB := core.DB
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() {
		if sqlDB, err := core.DB.DB(); err == nil {
			require.NoError(t, sqlDB.Close())
		}
		core.DB = oldDB
		kit.SetGlobalRateLimiter(oldLimiter)
	})
	kit.InitRateLimiter(true, "token_bucket", 1000, 1000, time.Minute)
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Version{}, &models.OperationLog{}))
	core.DB = db
	app := models.App{AppID: "line-versions", UserID: versionTestOwner, Name: "Versions", Status: "active", BillingMode: "time"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)

	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))
	return db, store, app
}

func asVersionUser(userID, id string) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
		c.Params = gin.Params{{Key: "id", Value: id}}
	}
}

func publishVersionForTest(t *testing.T, appID string, body map[string]any) (int, map[string]any) {
	t.Helper()
	response := invokeJSONHandler(t, PublishVersion, http.MethodPost, "/apps/"+appID+"/versions", body, asVersionUser(versionTestOwner, appID))
	return response.Code, decodeJSONBody(t, response)
}

func TestPublishVersionReturnsThePublicKeyAndAudits(t *testing.T) {
	db, _, app := setupVersionHandlerTest(t)

	code, body := publishVersionForTest(t, app.AppID, map[string]any{
		"version_number": "1.0.0", "version_code": 100, "platform": "windows", "title": "First", "notes": "Hello",
	})
	require.Equal(t, http.StatusOK, code)
	versionID, _ := body["version_id"].(string)
	require.True(t, strings.HasPrefix(versionID, "vr-"))
	require.True(t, strings.HasPrefix(body["public_key"].(string), "hlmv1:"))
	require.Equal(t, "active", body["status"])
	require.NotContains(t, body, "private_key", "the seed never leaves the server")
	require.NotContains(t, body, "manifest")

	var audit models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ?", "app_version", "publish", versionID).First(&audit).Error)
	require.Equal(t, app.AppID, audit.AppID)

	list := invokeJSONHandler(t, GetVersions, http.MethodGet, "/apps/"+app.AppID+"/versions", nil, asVersionUser(versionTestOwner, app.AppID))
	require.Equal(t, http.StatusOK, list.Code)
	items := decodeJSONBody(t, list)["items"].([]any)
	require.Len(t, items, 1)
	require.Equal(t, versionID, items[0].(map[string]any)["version_id"])
}

func TestPublishVersionRejectsBadRequests(t *testing.T) {
	_, _, app := setupVersionHandlerTest(t)
	code, _ := publishVersionForTest(t, app.AppID, map[string]any{"version_number": "1.0.0", "version_code": 100})
	require.Equal(t, http.StatusOK, code)

	code, body := publishVersionForTest(t, app.AppID, map[string]any{"version_number": "1.0.0", "version_code": 200})
	require.Equal(t, http.StatusConflict, code)
	require.Equal(t, "这个平台已有这个版本号", body["error"])
	code, body = publishVersionForTest(t, app.AppID, map[string]any{"version_number": "1.1.0", "version_code": 100})
	require.Equal(t, http.StatusBadRequest, code)
	require.Contains(t, body["error"], "不会被识别为升级")
	code, body = publishVersionForTest(t, app.AppID, map[string]any{"version_number": "v1", "version_code": 300})
	require.Equal(t, http.StatusBadRequest, code)
	require.Contains(t, body["error"], "语义化版本")
	code, _ = publishVersionForTest(t, app.AppID, map[string]any{"version_number": "1.2.0", "version_code": "many"})
	require.Equal(t, http.StatusBadRequest, code)

	foreign := invokeJSONHandler(t, PublishVersion, http.MethodPost, "/apps/"+app.AppID+"/versions",
		map[string]any{"version_number": "9.0.0", "version_code": 900}, asVersionUser("someone-else", app.AppID))
	require.Equal(t, http.StatusForbidden, foreign.Code)
	foreignList := invokeJSONHandler(t, GetVersions, http.MethodGet, "/apps/"+app.AppID+"/versions", nil, asVersionUser("someone-else", app.AppID))
	require.Equal(t, http.StatusForbidden, foreignList.Code)
}

func TestRevokeThenDeleteVersion(t *testing.T) {
	db, store, app := setupVersionHandlerTest(t)
	_, body := publishVersionForTest(t, app.AppID, map[string]any{"version_number": "1.0.0", "version_code": 100})
	versionID := body["version_id"].(string)
	now := time.Now()
	_, err := store.Create(termsession.Session{SessionID: "on-version", AppID: app.AppID, EndUserID: "user-1", ChainID: "chain-1",
		VersionID: versionID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), HardExpiresAt: now.Add(time.Hour)}, 0, now)
	require.NoError(t, err)

	early := invokeJSONHandler(t, DeleteVersion, http.MethodDelete, "/apps/versions/"+versionID, nil, asVersionUser(versionTestOwner, versionID))
	require.Equal(t, http.StatusConflict, early.Code, "an active version cannot be deleted")

	foreign := invokeJSONHandler(t, RevokeVersion, http.MethodPost, "/apps/versions/"+versionID+"/revoke", nil, asVersionUser("someone-else", versionID))
	require.Equal(t, http.StatusNotFound, foreign.Code, "another owner's version reads as missing")

	revoke := invokeJSONHandler(t, RevokeVersion, http.MethodPost, "/apps/versions/"+versionID+"/revoke", nil, asVersionUser(versionTestOwner, versionID))
	require.Equal(t, http.StatusOK, revoke.Code)
	revoked := decodeJSONBody(t, revoke)
	require.EqualValues(t, 1, revoked["ended_sessions"])
	require.Equal(t, "revoked", revoked["version"].(map[string]any)["status"])
	_, err = store.Get("on-version", now)
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
	require.Equal(t, termsession.EndRevoked, ended.Reason)

	again := invokeJSONHandler(t, RevokeVersion, http.MethodPost, "/apps/versions/"+versionID+"/revoke", nil, asVersionUser(versionTestOwner, versionID))
	require.Equal(t, http.StatusConflict, again.Code)

	deleted := invokeJSONHandler(t, DeleteVersion, http.MethodDelete, "/apps/versions/"+versionID, nil, asVersionUser(versionTestOwner, versionID))
	require.Equal(t, http.StatusOK, deleted.Code)
	missing := invokeJSONHandler(t, DeleteVersion, http.MethodDelete, "/apps/versions/"+versionID, nil, asVersionUser(versionTestOwner, versionID))
	require.Equal(t, http.StatusNotFound, missing.Code)

	for _, action := range []string{"revoke", "delete"} {
		var count int64
		require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ?", "app_version", action, versionID).Count(&count).Error)
		require.EqualValues(t, 1, count, action)
	}
}
