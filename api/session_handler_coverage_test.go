package api

import (
	"errors"
	"net/http"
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

const monitoredSessionID = "session-monitored"

// setupSessionMonitorTest creates a line with one account identity and one live session of it in
// an empty session store.
func setupSessionMonitorTest(t *testing.T) (*gorm.DB, *termsession.MemoryStore, models.App) {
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
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.EndUser{}, &models.Credential{}, &models.OperationLog{}))
	core.DB = db

	app := models.App{AppID: "line-monitored", UserID: "owner", Name: "Monitored", Status: "active", BillingMode: "time"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	now := time.Now()
	userName := "client_user"
	require.NoError(t, db.Create(&models.EndUser{EndUserID: "user-monitored", AppID: app.AppID, Mode: models.EndUserModeAccount, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Credential{CredentialID: "credential-monitored", AppID: app.AppID, EndUserID: "user-monitored", UserName: &userName, CreatedAt: now, UpdatedAt: now}).Error)

	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))
	_, err = store.Create(termsession.Session{
		SessionID: monitoredSessionID, AppID: app.AppID, EndUserID: "user-monitored", ChainID: "chain-monitored",
		IP: "127.0.0.1", CreatedAt: now.Add(-time.Hour), LastSeenAt: now.Add(-time.Minute),
		ExpiresAt: now.Add(5 * time.Minute), HardExpiresAt: now.Add(24 * time.Hour),
	}, 0, now)
	require.NoError(t, err)
	return db, store, app
}

func TestGetSessionsListsOwnedSessionsAndRejectsMalformedPagination(t *testing.T) {
	_, _, app := setupSessionMonitorTest(t)

	response := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?app_id="+app.AppID+"&status=online&keyword=client&page=-1&page_size=101", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", app.UserID)
	})
	require.Equal(t, http.StatusOK, response.Code)
	body := decodeJSONBody(t, response)
	require.EqualValues(t, 1, body["total"])
	items, ok := body["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	require.Equal(t, monitoredSessionID, item["id"])
	require.Equal(t, "client_user", item["username"])
	require.Equal(t, "online", item["status"])
	require.NotContains(t, item, "session_key", "keys never leave the store")

	malformed := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?page=invalid", nil, nil)
	require.Equal(t, http.StatusBadRequest, malformed.Code)
	require.Equal(t, "page 参数错误", decodeJSONBody(t, malformed)["error"])

	malformedPageSize := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?page_size=invalid", nil, nil)
	require.Equal(t, http.StatusBadRequest, malformedPageSize.Code)
	require.Equal(t, "page_size 参数错误", decodeJSONBody(t, malformedPageSize)["error"])
}

func TestGetSessionsRejectsUnownedAppsAndReportsDatabaseFailures(t *testing.T) {
	t.Run("rejects unowned app", func(t *testing.T) {
		_, _, app := setupSessionMonitorTest(t)
		response := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "other-owner")
		})
		require.Equal(t, http.StatusForbidden, response.Code)
		require.Equal(t, "无权访问此应用", decodeJSONBody(t, response)["error"])
	})

	t.Run("reports database failures", func(t *testing.T) {
		db, _, app := setupSessionMonitorTest(t)
		callbackName := "test:session-handler-name-query-failure"
		require.NoError(t, db.Callback().Row().Before("gorm:row").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement != nil && tx.Statement.Table == "credentials" {
				_ = tx.AddError(errors.New("forced user name failure"))
			}
		}))
		t.Cleanup(func() { require.NoError(t, db.Callback().Row().Remove(callbackName)) })

		response := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
		})
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "获取会话列表失败", decodeJSONBody(t, response)["error"])
	})
}

func TestKickSessionEndsTheSessionAndRecordsSuccessfulAudit(t *testing.T) {
	db, store, app := setupSessionMonitorTest(t)

	response := invokeJSONHandler(t, KickSession, http.MethodPost, "/sessions/"+monitoredSessionID+"/kick", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", app.UserID)
		c.Params = gin.Params{{Key: "id", Value: monitoredSessionID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "已踢出", decodeJSONBody(t, response)["message"])

	_, err := store.Get(monitoredSessionID, time.Now())
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended, "the terminal learns it was kicked")
	require.Equal(t, termsession.EndKicked, ended.Reason)

	var audit models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ? AND success = ?", "session", "kick", monitoredSessionID, true).First(&audit).Error)
	require.Equal(t, app.AppID, audit.AppID)
	require.Equal(t, app.UserID, audit.UserID)
}

func TestKickSessionRejectsUnownedAndUnknownSessions(t *testing.T) {
	_, store, _ := setupSessionMonitorTest(t)

	response := invokeJSONHandler(t, KickSession, http.MethodPost, "/sessions/"+monitoredSessionID+"/kick", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "other-owner")
		c.Params = gin.Params{{Key: "id", Value: monitoredSessionID}}
	})
	require.Equal(t, http.StatusForbidden, response.Code)
	require.Equal(t, "无权操作", decodeJSONBody(t, response)["error"])
	_, err := store.Get(monitoredSessionID, time.Now())
	require.NoError(t, err, "a refused kick leaves the session alone")

	missing := invokeJSONHandler(t, KickSession, http.MethodPost, "/sessions/missing/kick", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
		c.Params = gin.Params{{Key: "id", Value: "missing"}}
	})
	require.Equal(t, http.StatusNotFound, missing.Code)
	require.Equal(t, "会话不存在", decodeJSONBody(t, missing)["error"])
}

// seedTerminalSessions puts sessions written in the shape of the admin sessions table into a fresh
// terminal session store, which becomes the default for the test, and returns the store.
func seedTerminalSessions(t *testing.T, sessions ...models.Session) *termsession.MemoryStore {
	t.Helper()
	store := termsession.NewMemoryStore()
	t.Cleanup(termsession.SetDefault(store))
	for _, s := range sessions {
		lastSeen := s.LastHeartbeatAt
		if lastSeen.IsZero() {
			lastSeen = time.Now()
		}
		_, err := store.Create(termsession.Session{
			SessionID: s.SessionID, AppID: s.AppID, EndUserID: s.UserID, ChainID: "chain-" + s.SessionID,
			CreatedAt: lastSeen, LastSeenAt: lastSeen, ExpiresAt: lastSeen.Add(24 * time.Hour), HardExpiresAt: lastSeen.Add(48 * time.Hour),
		}, 0, lastSeen)
		require.NoError(t, err)
	}
	return store
}

// requireSessionEnded asserts the store reports the session as ended early, so the terminal is
// told why on its next request.
func requireSessionEnded(t *testing.T, store *termsession.MemoryStore, sessionID string) {
	t.Helper()
	_, err := store.Get(sessionID, time.Now())
	var ended *termsession.EndedError
	require.ErrorAs(t, err, &ended)
}
