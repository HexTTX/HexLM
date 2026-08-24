/******************************************************************************
 *  File: api/client_session_test.go
 *  Description: Unit tests for client_session module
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
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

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
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.Card{}, &models.UnbindLog{}, &models.DeviceBlacklist{}, &models.BalanceLog{}, &models.BillingOperation{}))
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

func TestClientHeartbeatReturnsLivenessOnlyResponse(t *testing.T) {
	db, app, user, session := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientHeartbeat, http.MethodPost, "/client/heartbeat", nil, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.1:12345"
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "ok", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.NotZero(t, data["server_time"])
	require.Equal(t, string(models.SessionStatusOnline), data["session_status"])
	require.Equal(t, float64(60), data["next_heartbeat"])
	require.Equal(t, float64(300), data["verify_interval"])
	require.Equal(t, "event_driven", data["access_decision_mode"])
	require.NotContains(t, data, "balance_time")
	require.NotContains(t, data, "balance_points")
	require.NotContains(t, data, "deducted_time")

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, "127.0.0.1", storedSession.IP)
}

func TestClientHeartbeatDoesNotDirectlyUseCoreDB(t *testing.T) {
	assertHandlerUsesService(t, "ClientHeartbeat", "ProcessHeartbeat")
}

func TestClientHeartbeatDoesNotUseDeductErrorCode(t *testing.T) {
	assertHandlerDoesNotCall(t, "ClientHeartbeat", "DeductFailed")
}

type heartbeatProcessorFunc func(*models.App, *models.Session, *models.LicenseUser, string, time.Time) (*services.HeartbeatResult, error)

func (f heartbeatProcessorFunc) ProcessHeartbeat(app *models.App, session *models.Session, user *models.LicenseUser, clientIP string, now time.Time) (*services.HeartbeatResult, error) {
	return f(app, session, user, clientIP, now)
}

func TestClientHeartbeatMapsPersistenceBackpressureToServiceUnavailable(t *testing.T) {
	_, app, user, session := setupClientSessionTestEnv(t)

	previousProcessor := clientHeartbeatProcessor
	clientHeartbeatProcessor = heartbeatProcessorFunc(func(*models.App, *models.Session, *models.LicenseUser, string, time.Time) (*services.HeartbeatResult, error) {
		return nil, services.ErrHeartbeatPersistenceBackpressure
	})
	t.Cleanup(func() {
		clientHeartbeatProcessor = previousProcessor
	})

	resp := invokeJSONHandler(t, ClientHeartbeat, http.MethodPost, "/client/heartbeat", nil, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.1:12345"
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusServiceUnavailable, resp.Code)
	require.Equal(t, float64(http.StatusServiceUnavailable), body["code"])
	require.Equal(t, "SQLite 写入繁忙，请稍后重试", body["message"])
	require.NotContains(t, body, "data")
}

func TestHighFrequencySessionHandlersCallRateLimit(t *testing.T) {
	assertHandlerCallsRateLimit(t, "ClientHeartbeat")
	assertHandlerCallsRateLimit(t, "ClientVerify")
	assertHandlerCallsRateLimit(t, "ClientAccessDecision")
}

func TestClientVerifyHonorsPermanentAndUnlimitedEntitlements(t *testing.T) {
	tests := []struct {
		name string
		app  models.App
		user models.LicenseUser
	}{
		{name: "permanent time", app: models.App{BillingMode: "time"}, user: models.LicenseUser{Status: models.UserStatusActive, IsPermanent: true}},
		{name: "unlimited points", app: models.App{BillingMode: "points"}, user: models.LicenseUser{Status: models.UserStatusActive, IsUnlimitedPoints: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.False(t, accountExpired(&tt.app, &tt.user))
		})
	}
}

func TestClientDeductPointsUsesSessionServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, session := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientDeductPoints, http.MethodPost, "/client/deduct", map[string]any{
		"points": 4,
		"reason": "unit-test",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.2:12345"
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "扣点成功", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(4), data["deducted"])
	require.Equal(t, float64(10), data["balance_time"])
	require.Equal(t, float64(6), data["balance_points"])
	require.Equal(t, float64(60), data["heartbeat_interval"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 6, storedUser.BalancePoints)
}

func TestClientUnbindDeviceUsesSessionServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, session := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientUnbindDevice, http.MethodPost, "/client/unbind", nil, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.3:12345"
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "解绑成功", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Empty(t, storedUser.DeviceID)
	require.Equal(t, 1, storedUser.UnbindCountToday)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
}

func TestResetDailyUnbindCountUsesBusinessMidnight(t *testing.T) {
	location := biztime.GetBizLocation()
	now := time.Date(2026, 8, 24, 0, 30, 0, 0, location)
	user := &models.LicenseUser{UnbindCountToday: 2}
	lastUnbind := time.Date(2026, 8, 23, 23, 30, 0, 0, location)
	user.LastUnbindAt = &lastUnbind

	resetDailyUnbindCountAt(user, now)

	require.Equal(t, 0, user.UnbindCountToday)
}

func TestDeviceSwitchBalanceEnoughUsesActiveBillingMode(t *testing.T) {
	user := &models.LicenseUser{BalanceTime: 100, BalancePoints: 1}

	require.True(t, deviceSwitchBalanceEnough(&models.App{BillingMode: "time", UnbindCostTime: 10, UnbindCost: 50}, user))
	require.False(t, deviceSwitchBalanceEnough(&models.App{BillingMode: "points", UnbindCostTime: 10, UnbindCost: 2}, user))
}

func TestClientStorageReadAndDeleteRejectOversizedKeys(t *testing.T) {
	_, app, user, _ := setupClientSessionTestEnv(t)
	key := strings.Repeat("k", 101)
	setup := func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
		c.Params = gin.Params{{Key: "key", Value: key}}
	}

	getResp := invokeJSONHandler(t, ClientStorageGet, http.MethodGet, "/client/storage/"+key, nil, setup)
	require.Equal(t, http.StatusOK, getResp.Code)
	require.Equal(t, float64(kit.CodeParamError), decodeJSONBody(t, getResp)["code"])

	deleteResp := invokeJSONHandler(t, ClientStorageDel, http.MethodDelete, "/client/storage/"+key, nil, setup)
	require.Equal(t, http.StatusOK, deleteResp.Code)
	require.Equal(t, float64(kit.CodeParamError), decodeJSONBody(t, deleteResp)["code"])
}

func TestKickSessionDistinguishesMissingAndDatabaseFailures(t *testing.T) {
	t.Run("missing session", func(t *testing.T) {
		setupClientSessionTestEnv(t)
		response := invokeJSONHandler(t, KickSession, http.MethodPost, "/sessions/missing", nil, func(c *gin.Context, _ *http.Request) {
			c.Params = gin.Params{{Key: "id", Value: "missing"}}
		})
		require.Equal(t, http.StatusNotFound, response.Code)
	})

	t.Run("database failure", func(t *testing.T) {
		db, _, _, _ := setupClientSessionTestEnv(t)
		injectedErr := errors.New("session lookup failed")
		callbackName := "test:kick-session-lookup-failure"
		require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
			if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "sessions" {
				_ = tx.AddError(injectedErr)
			}
		}))
		t.Cleanup(func() {
			require.NoError(t, db.Callback().Query().Remove(callbackName))
		})

		response := invokeJSONHandler(t, KickSession, http.MethodPost, "/sessions/failure", nil, func(c *gin.Context, _ *http.Request) {
			c.Params = gin.Params{{Key: "id", Value: "failure"}}
		})
		require.Equal(t, http.StatusInternalServerError, response.Code)
	})
}

func TestClientDeviceSwitchCheckUsesSessionServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, _ := setupClientSessionTestEnv(t)
	require.NoError(t, db.Model(&user).Updates(map[string]interface{}{
		"unbind_quota": 1,
		"device_id":    "device-old",
	}).Error)

	resp := invokeJSONHandler(t, ClientDeviceSwitchCheck, http.MethodPost, "/client/device/switch/check", map[string]any{
		"authCode":  user.Username,
		"password":  "secret",
		"device_id": "device-new",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.4:12345"
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, data["can_switch"])
	require.Equal(t, "free_quota", data["method"])
	require.Equal(t, false, data["need_unbind_card"])
	require.Equal(t, false, data["daily_limited"])
	require.Equal(t, float64(1), data["free_quota"])
	require.Equal(t, float64(60), data["cost_time"])
	require.Equal(t, float64(0), data["cost_points"])
	require.Equal(t, float64(10), data["balance_time"])
	require.Equal(t, float64(10), data["balance_points"])
}

func TestClientDeviceSwitchUsesSessionServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, session := setupClientSessionTestEnv(t)
	require.NoError(t, db.Model(&user).Updates(map[string]interface{}{
		"unbind_quota": 1,
		"device_id":    "device-old",
	}).Error)

	resp := invokeJSONHandler(t, ClientDeviceSwitch, http.MethodPost, "/client/device/switch", map[string]any{
		"authCode":  user.Username,
		"password":  "secret",
		"device_id": "device-new",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.5:12345"
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "设备换绑成功", body["message"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "free_quota", data["method"])
	require.Equal(t, "device-new", data["device_id"])
	require.Equal(t, float64(0), data["free_quota"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, "device-new", storedUser.DeviceID)
	require.Equal(t, 0, storedUser.UnbindQuota)

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)

	var log models.UnbindLog
	require.NoError(t, db.Where("license_user_id = ?", user.UserID).First(&log).Error)
	require.Equal(t, "free_quota", log.Method)
	require.Equal(t, "device-old", log.OldDeviceID)
	require.Equal(t, "device-new", log.NewDeviceID)
}

func TestClientLicenseStatusUsesSessionServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, session := setupClientSessionTestEnv(t)
	now := time.Now()
	require.NoError(t, db.Model(&models.Session{}).
		Where("session_id = ?", session.SessionID).
		Update("last_heartbeat_at", now).Error)
	session.LastHeartbeatAt = now
	otherOnlineSession := models.Session{
		SessionID:       "session-client-license-status-extra",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-client-license-status-extra",
		Status:          models.SessionStatusOnline,
		DeviceID:        "device-client-extra",
		LastHeartbeatAt: now,
	}
	offlineSession := models.Session{
		SessionID:       "session-client-license-status-offline",
		AppID:           app.AppID,
		UserID:          user.UserID,
		SessionToken:    "token-client-license-status-offline",
		Status:          models.SessionStatusOffline,
		DeviceID:        "device-client-offline",
		LastHeartbeatAt: now,
	}
	require.NoError(t, db.Create(&otherOnlineSession).Error)
	require.NoError(t, db.Create(&offlineSession).Error)

	resp := invokeJSONHandler(t, ClientLicenseStatus, http.MethodGet, "/client/license/status", nil, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, data["authorized"])
	require.Equal(t, false, data["expired"])

	sessionData, ok := data["session"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(2), sessionData["online_count"])
	require.Equal(t, float64(60), sessionData["heartbeat_interval"])

	currentSession, ok := sessionData["current"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, session.SessionID, currentSession["session_id"])
	require.Equal(t, session.DeviceID, currentSession["device_id"])
}

func TestClientLogoutUsesSessionServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, session := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientLogout, http.MethodPost, "/client/logout", nil, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "登出成功", body["message"])

	var storedSession models.Session
	require.NoError(t, db.Where("session_id = ?", session.SessionID).First(&storedSession).Error)
	require.Equal(t, models.SessionStatusOffline, storedSession.Status)
}

func TestClientLogoutWithoutSessionKeepsCompatibility(t *testing.T) {
	resp := invokeJSONHandler(t, ClientLogout, http.MethodPost, "/client/logout", nil, nil)

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "已登出", body["message"])
}

func TestClientLogoutSurfacesSettlementFailure(t *testing.T) {
	_, app, user, session := setupClientSessionTestEnv(t)
	previous := clientLogoutWithSettlement
	clientLogoutWithSettlement = func(*models.App, *models.Session, *models.LicenseUser, time.Time) (*services.UsageSettlementResult, error) {
		return nil, errors.New("settlement failed")
	}
	t.Cleanup(func() { clientLogoutWithSettlement = previous })

	resp := invokeJSONHandler(t, ClientLogout, http.MethodPost, "/client/logout", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusServiceUnavailable, resp.Code)
	require.Equal(t, float64(http.StatusServiceUnavailable), body["code"])
	require.Equal(t, "结算失败，请稍后重试", body["message"])
}

func TestMigratedClientSessionHandlersDoNotDirectlyUseCoreDB(t *testing.T) {
	assertHandlerUsesService(t, "ClientHeartbeat", "ProcessHeartbeat")
	assertHandlerUsesService(t, "ClientDeductPoints", "DeductPoints")
	assertHandlerUsesService(t, "ClientUnbindDevice", "UnbindDevice")
	assertHandlerUsesService(t, "ClientDeviceSwitchCheck", "BuildDeviceSwitchState")
	assertHandlerUsesService(t, "ClientDeviceSwitch", "SwitchUserDevice")
	assertHandlerUsesService(t, "ClientLicenseStatus", "CountUserOnlineSessions")
	assertHandlerUsesService(t, "ClientLogout", "clientLogoutWithSettlement")
}

func TestClientLogoutSettlementAdapterUsesSessionService(t *testing.T) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, "client_session.go", nil, 0)
	require.NoError(t, err)

	adapter := functionLiteralAssignment(file, "clientLogoutWithSettlement")
	require.NotNil(t, adapter, "client logout adapter must be defined")
	require.True(t, functionLiteralCallsSessionLogout(adapter), "client logout adapter must delegate to the session service")
}

func functionLiteralAssignment(file *ast.File, variableName string) *ast.FuncLit {
	var literal *ast.FuncLit
	ast.Inspect(file, func(node ast.Node) bool {
		valueSpec, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for index, name := range valueSpec.Names {
			if name.Name == variableName && index < len(valueSpec.Values) {
				literal, _ = valueSpec.Values[index].(*ast.FuncLit)
				return false
			}
		}
		return true
	})
	return literal
}

func functionLiteralCallsSessionLogout(literal *ast.FuncLit) bool {
	delegates := false
	ast.Inspect(literal.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if ok && isSessionLogoutCall(call) {
			delegates = true
			return false
		}
		return true
	})
	return delegates
}

func isSessionLogoutCall(call *ast.CallExpr) bool {
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || method.Sel.Name != "LogoutSessionWithSettlement" {
		return false
	}
	sessionCall, ok := method.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	sessionMethod, ok := sessionCall.Fun.(*ast.SelectorExpr)
	if !ok || sessionMethod.Sel.Name != "Session" {
		return false
	}
	providerCall, ok := sessionMethod.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	provider, ok := providerCall.Fun.(*ast.Ident)
	return ok && provider.Name == "serviceProvider"
}

func assertHandlerUsesService(t *testing.T, handlerName, serviceCall string) {
	t.Helper()

	for _, path := range []string{
		"client_access_decision.go",
		"client_session.go",
		"client_device.go",
		"client_deduct.go",
		"client_session_helpers.go",
	} {
		source, err := os.ReadFile(path)
		require.NoError(t, err)

		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, path, source, 0)
		require.NoError(t, err)

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != handlerName {
				continue
			}

			start := fileSet.Position(fn.Pos()).Offset
			end := fileSet.Position(fn.End()).Offset
			body := string(source[start:end])
			require.NotContains(t, body, "core.DB")
			require.Contains(t, body, serviceCall)
			return
		}
	}

	require.Failf(t, "handler function not found", "%s function not found", handlerName)
}

func assertHandlerDoesNotCall(t *testing.T, handlerName, forbiddenCall string) {
	t.Helper()

	for _, path := range []string{
		"client_access_decision.go",
		"client_session.go",
		"client_device.go",
	} {
		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, path, nil, 0)
		require.NoError(t, err)

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != handlerName {
				continue
			}

			found := false
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == forbiddenCall {
					found = true
					return false
				}
				if ident, ok := call.Fun.(*ast.Ident); ok && ident.Name == forbiddenCall {
					found = true
					return false
				}
				return true
			})
			require.False(t, found, "%s must not call %s", handlerName, forbiddenCall)
			return
		}
	}

	require.Failf(t, "handler not found", "%s was not found", handlerName)
}

func assertHandlerCallsRateLimit(t *testing.T, handlerName string) {
	t.Helper()

	for _, path := range []string{
		"client_access_decision.go",
		"client_session.go",
	} {
		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, path, nil, 0)
		require.NoError(t, err)

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != handlerName {
				continue
			}

			found := false
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				if ident, ok := call.Fun.(*ast.Ident); ok && (ident.Name == "checkRateLimit" || ident.Name == "checkSessionRateLimit") {
					found = true
					return false
				}
				return true
			})
			require.True(t, found, "%s must call rate limit helper", handlerName)
			return
		}
	}

	require.Failf(t, "handler not found", "%s was not found", handlerName)
}
