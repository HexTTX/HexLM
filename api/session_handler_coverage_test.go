/******************************************************************************
 *  File: api/session_handler_coverage_test.go
 *  Description: Coverage tests for administrative session handlers
 ******************************************************************************/

package api

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func TestGetSessionsListsOwnedSessionsAndRejectsMalformedPagination(t *testing.T) {
	db, app, _, session := setupClientSessionTestEnv(t)
	now := time.Now()
	require.NoError(t, db.Model(&models.Session{}).Where("session_id = ?", session.SessionID).Update("last_heartbeat_at", now).Error)

	response := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?app_id="+app.AppID+"&status=online&keyword=client&page=-1&page_size=101", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", app.UserID)
	})
	body := decodeJSONBody(t, response)
	require.Equal(t, http.StatusOK, response.Code)
	require.EqualValues(t, 1, body["total"])
	items, ok := body["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 1)

	malformed := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?page=invalid", nil, nil)
	require.Equal(t, http.StatusBadRequest, malformed.Code)
	require.Equal(t, "page 参数错误", decodeJSONBody(t, malformed)["error"])

	malformedPageSize := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?page_size=invalid", nil, nil)
	require.Equal(t, http.StatusBadRequest, malformedPageSize.Code)
	require.Equal(t, "page_size 参数错误", decodeJSONBody(t, malformedPageSize)["error"])
}

func TestGetSessionsRejectsUnownedAppsAndReportsDatabaseFailures(t *testing.T) {
	t.Run("rejects unowned app", func(t *testing.T) {
		_, app, _, _ := setupClientSessionTestEnv(t)
		response := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "other-owner")
		})
		require.Equal(t, http.StatusForbidden, response.Code)
		require.Equal(t, "无权访问此应用", decodeJSONBody(t, response)["error"])
	})

	t.Run("reports database failures", func(t *testing.T) {
		db, app, _, _ := setupClientSessionTestEnv(t)
		callbackName := "test:session-handler-list-query-failure"
		require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement != nil && tx.Statement.Table == "sessions" {
				_ = tx.AddError(errors.New("forced session list failure"))
			}
		}))
		t.Cleanup(func() { require.NoError(t, db.Callback().Query().Remove(callbackName)) })

		response := invokeJSONHandler(t, GetSessions, http.MethodGet, "/sessions?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
		})
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "获取会话列表失败", decodeJSONBody(t, response)["error"])
	})
}

func TestGetSessionStatsReportsOwnedAppCountsAndServiceFailures(t *testing.T) {
	t.Run("counts sessions", func(t *testing.T) {
		db, app, user, session := setupClientSessionTestEnv(t)
		now := time.Now()
		require.NoError(t, db.Model(&models.Session{}).Where("session_id = ?", session.SessionID).Update("last_heartbeat_at", now).Error)
		require.NoError(t, db.Create(&models.Session{
			SessionID:       "session-handler-stats-offline",
			AppID:           app.AppID,
			UserID:          user.UserID,
			SessionToken:    "token-handler-stats-offline",
			Status:          models.SessionStatusOffline,
			LastHeartbeatAt: now.Add(-time.Hour),
		}).Error)

		response := invokeJSONHandler(t, GetSessionStats, http.MethodGet, "/sessions/stats?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
		})
		body := decodeJSONBody(t, response)
		require.Equal(t, http.StatusOK, response.Code)
		require.EqualValues(t, 2, body["total"])
		require.EqualValues(t, 1, body["online"])
		require.EqualValues(t, 1, body["offline"])
		require.EqualValues(t, 1, body["peak_today"])
	})

	t.Run("reports database failures", func(t *testing.T) {
		db, app, _, _ := setupClientSessionTestEnv(t)
		callbackName := "test:session-handler-stats-query-failure"
		require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement != nil && tx.Statement.Table == "sessions" {
				_ = tx.AddError(errors.New("forced session stats failure"))
			}
		}))
		t.Cleanup(func() { require.NoError(t, db.Callback().Query().Remove(callbackName)) })

		response := invokeJSONHandler(t, GetSessionStats, http.MethodGet, "/sessions/stats?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
		})
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "获取会话统计失败", decodeJSONBody(t, response)["error"])
	})

	t.Run("rejects unowned app", func(t *testing.T) {
		_, app, _, _ := setupClientSessionTestEnv(t)
		response := invokeJSONHandler(t, GetSessionStats, http.MethodGet, "/sessions/stats?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "other-owner")
		})
		require.Equal(t, http.StatusForbidden, response.Code)
		require.Equal(t, "无权访问此应用", decodeJSONBody(t, response)["error"])
	})
}

func TestKickSessionUpdatesStateAndRecordsSuccessfulAudit(t *testing.T) {
	db, app, _, session := setupClientSessionTestEnv(t)
	require.NoError(t, db.AutoMigrate(&models.OperationLog{}))

	response := invokeJSONHandler(t, KickSession, http.MethodPost, "/sessions/"+session.SessionID, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", app.UserID)
		c.Params = gin.Params{{Key: "id", Value: session.SessionID}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "已踢出", decodeJSONBody(t, response)["message"])

	var stored models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&stored).Error)
	require.Equal(t, models.SessionStatusOffline, stored.Status)

	var audit models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ? AND success = ?", "session", "kick", session.SessionID, true).First(&audit).Error)
	require.Equal(t, app.AppID, audit.AppID)
	require.Equal(t, app.UserID, audit.UserID)
}

func TestKickSessionRejectsUnownedRequestsAndReportsUpdateFailures(t *testing.T) {
	t.Run("rejects unowned session", func(t *testing.T) {
		_, _, _, session := setupClientSessionTestEnv(t)
		response := invokeJSONHandler(t, KickSession, http.MethodPost, "/sessions/"+session.SessionID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "other-owner")
			c.Params = gin.Params{{Key: "id", Value: session.SessionID}}
		})
		require.Equal(t, http.StatusForbidden, response.Code)
		require.Equal(t, "无权操作", decodeJSONBody(t, response)["error"])
	})

	t.Run("reports update failures", func(t *testing.T) {
		db, app, _, session := setupClientSessionTestEnv(t)
		callbackName := "test:session-handler-kick-update-failure"
		require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement != nil && tx.Statement.Table == "sessions" {
				_ = tx.AddError(errors.New("forced session update failure"))
			}
		}))
		t.Cleanup(func() { require.NoError(t, db.Callback().Update().Remove(callbackName)) })

		response := invokeJSONHandler(t, KickSession, http.MethodPost, "/sessions/"+session.SessionID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
			c.Params = gin.Params{{Key: "id", Value: session.SessionID}}
		})
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "踢出失败", decodeJSONBody(t, response)["error"])
	})
}

func TestKickUserSessionsValidatesRequestAndRecordsSuccessfulAudit(t *testing.T) {
	t.Run("rejects missing user id", func(t *testing.T) {
		setupClientSessionTestEnv(t)
		response := invokeJSONHandler(t, KickUserSessions, http.MethodPost, "/sessions/kick-user", map[string]any{}, nil)
		require.Equal(t, http.StatusBadRequest, response.Code)
		require.Equal(t, "参数错误", decodeJSONBody(t, response)["error"])
	})

	t.Run("kicks all online sessions", func(t *testing.T) {
		db, app, _, _ := setupClientSessionTestEnv(t)
		require.NoError(t, db.AutoMigrate(&models.OperationLog{}))
		user := models.EndUser{EndUserID: "end-user-kick", AppID: app.AppID, Mode: models.EndUserModeOneCard, CreatedAt: time.Now()}
		require.NoError(t, db.Create(&user).Error)
		sessions := []models.Session{
			{SessionID: "session-handler-kick-user-a", AppID: app.AppID, UserID: user.EndUserID, SessionToken: "token-handler-kick-user-a", Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now()},
			{SessionID: "session-handler-kick-user-b", AppID: app.AppID, UserID: user.EndUserID, SessionToken: "token-handler-kick-user-b", Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now()},
		}
		require.NoError(t, db.Create(&sessions).Error)

		response := invokeJSONHandler(t, KickUserSessions, http.MethodPost, "/sessions/kick-user", map[string]any{"user_id": user.EndUserID}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
		})
		body := decodeJSONBody(t, response)
		require.Equal(t, http.StatusOK, response.Code)
		require.Equal(t, "已踢出", body["message"])
		require.EqualValues(t, 2, body["count"])

		var online int64
		require.NoError(t, db.Model(&models.Session{}).Where("user_id = ? AND status = ?", user.EndUserID, models.SessionStatusOnline).Count(&online).Error)
		require.Zero(t, online)
		var audit models.OperationLog
		require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ? AND success = ?", "session", "kick_user", user.EndUserID, true).First(&audit).Error)
		require.Contains(t, audit.Detail, "共 2 个")
	})
}

func TestKickUserSessionsRejectsMissingUnownedAndFailedRequests(t *testing.T) {
	t.Run("rejects missing users", func(t *testing.T) {
		setupClientSessionTestEnv(t)
		response := invokeJSONHandler(t, KickUserSessions, http.MethodPost, "/sessions/kick-user", map[string]any{"user_id": "missing"}, nil)
		require.Equal(t, http.StatusNotFound, response.Code)
		require.Equal(t, "用户不存在", decodeJSONBody(t, response)["error"])
	})

	t.Run("rejects unowned users", func(t *testing.T) {
		db, app, _, _ := setupClientSessionTestEnv(t)
		user := models.EndUser{EndUserID: "end-user-unowned", AppID: app.AppID, Mode: models.EndUserModeOneCard, CreatedAt: time.Now()}
		require.NoError(t, db.Create(&user).Error)

		response := invokeJSONHandler(t, KickUserSessions, http.MethodPost, "/sessions/kick-user", map[string]any{"user_id": user.EndUserID}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "other-owner")
		})
		require.Equal(t, http.StatusForbidden, response.Code)
		require.Equal(t, "无权操作", decodeJSONBody(t, response)["error"])
	})

	t.Run("reports session update failures", func(t *testing.T) {
		db, app, _, _ := setupClientSessionTestEnv(t)
		user := models.EndUser{EndUserID: "end-user-failing", AppID: app.AppID, Mode: models.EndUserModeOneCard, CreatedAt: time.Now()}
		require.NoError(t, db.Create(&user).Error)
		require.NoError(t, db.Create(&models.Session{
			SessionID:       "session-handler-kick-user-failure",
			AppID:           app.AppID,
			UserID:          user.EndUserID,
			SessionToken:    "token-handler-kick-user-failure",
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: time.Now(),
		}).Error)
		callbackName := "test:session-handler-kick-user-update-failure"
		require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement != nil && tx.Statement.Table == "sessions" {
				_ = tx.AddError(errors.New("forced user session update failure"))
			}
		}))
		t.Cleanup(func() { require.NoError(t, db.Callback().Update().Remove(callbackName)) })

		response := invokeJSONHandler(t, KickUserSessions, http.MethodPost, "/sessions/kick-user", map[string]any{"user_id": user.EndUserID}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
		})
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "踢出失败", decodeJSONBody(t, response)["error"])
	})
}

func TestCleanOfflineSessionsDeletesExpiredRecordsAndReportsNoData(t *testing.T) {
	t.Run("cleans owned app sessions", func(t *testing.T) {
		db, app, user, _ := setupClientSessionTestEnv(t)
		require.NoError(t, db.AutoMigrate(&models.OperationLog{}))
		expired := models.Session{
			SessionID:       "session-handler-clean-expired",
			AppID:           app.AppID,
			UserID:          user.UserID,
			SessionToken:    "token-handler-clean-expired",
			Status:          models.SessionStatusOffline,
			LastHeartbeatAt: time.Now().AddDate(0, 0, -8),
		}
		require.NoError(t, db.Create(&expired).Error)

		response := invokeJSONHandler(t, CleanOfflineSessions, http.MethodDelete, "/sessions/offline?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
		})
		body := decodeJSONBody(t, response)
		require.Equal(t, http.StatusOK, response.Code)
		require.Equal(t, "清理完成", body["message"])
		require.EqualValues(t, 1, body["deleted"])

		var remaining int64
		require.NoError(t, db.Model(&models.Session{}).Where("session_id = ?", expired.SessionID).Count(&remaining).Error)
		require.Zero(t, remaining)
		var audits int64
		require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND app_id = ? AND success = ?", "session", "clean", app.AppID, true).Count(&audits).Error)
		require.EqualValues(t, 1, audits)
	})

	t.Run("reports no data without owned apps", func(t *testing.T) {
		setupClientSessionTestEnv(t)
		response := invokeJSONHandler(t, CleanOfflineSessions, http.MethodDelete, "/sessions/offline", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "owner-without-apps")
		})
		body := decodeJSONBody(t, response)
		require.Equal(t, http.StatusOK, response.Code)
		require.Equal(t, "无数据", body["message"])
		require.EqualValues(t, 0, body["deleted"])
	})
}

func TestCleanOfflineSessionsRejectsUnownedAppsAndReportsDeleteFailures(t *testing.T) {
	t.Run("rejects unowned app", func(t *testing.T) {
		_, app, _, _ := setupClientSessionTestEnv(t)
		response := invokeJSONHandler(t, CleanOfflineSessions, http.MethodDelete, "/sessions/offline?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", "other-owner")
		})
		require.Equal(t, http.StatusForbidden, response.Code)
		require.Equal(t, "无权访问此应用", decodeJSONBody(t, response)["error"])
	})

	t.Run("reports delete failures", func(t *testing.T) {
		db, app, _, _ := setupClientSessionTestEnv(t)
		callbackName := "test:session-handler-clean-delete-failure"
		require.NoError(t, db.Callback().Delete().Before("gorm:delete").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement != nil && tx.Statement.Table == "sessions" {
				_ = tx.AddError(errors.New("forced session clean failure"))
			}
		}))
		t.Cleanup(func() { require.NoError(t, db.Callback().Delete().Remove(callbackName)) })

		response := invokeJSONHandler(t, CleanOfflineSessions, http.MethodDelete, "/sessions/offline?app_id="+app.AppID, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", app.UserID)
		})
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "清理失败", decodeJSONBody(t, response)["error"])
	})
}

func setupClientSessionTestEnv(t *testing.T) (*gorm.DB, models.App, models.LicenseUser, models.Session) {
	t.Helper()

	oldDB := core.DB
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		kit.SetGlobalRateLimiter(oldLimiter)
	})
	kit.InitRateLimiter(true, "token_bucket", 1000, 1000, time.Minute)

	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.EndUser{}, &models.Credential{}, &models.Session{}, &models.Card{}, &models.UnbindLog{}, &models.DeviceBlacklist{}, &models.BalanceLog{}, &models.BillingOperation{}))
	core.DB = db

	app := models.App{
		AppID:             "app-client-heartbeat",
		UserID:            "owner",
		Name:              "Client Heartbeat App",
		Status:            "active",
		BillingMode:       "time",
		BindDevice:        true,
		HeartbeatInterval: 60,
		MaxUnbindsDaily:   3,
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	app.UnbindCost = 0

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	require.NoError(t, err)
	user := models.LicenseUser{
		UserID:        "user-client-heartbeat",
		AppID:         app.AppID,
		Username:      "client_user",
		PasswordHash:  string(passwordHash),
		Status:        models.UserStatusActive,
		DeviceID:      "device-client",
		BalanceTime:   10,
		BalancePoints: 10,
	}
	require.NoError(t, db.Create(&user).Error)
	// The admin session monitor lists sessions of identities, so the session owner exists there too.
	now := time.Now()
	require.NoError(t, db.Create(&models.EndUser{EndUserID: user.UserID, AppID: app.AppID, Mode: models.EndUserModeAccount, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Credential{CredentialID: "credential-client-heartbeat", AppID: app.AppID, EndUserID: user.UserID, UserName: &user.Username, CreatedAt: now, UpdatedAt: now}).Error)

	session := models.Session{
		SessionID:       "session-client-heartbeat",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-client-heartbeat",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now().Add(-2 * time.Minute),
	}
	require.NoError(t, db.Create(&session).Error)

	return db, app, user, session
}
