/******************************************************************************
 *  File: api/client_access_decision_test.go
 *  Description: Unit tests for client_access_decision module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-24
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
	"github.com/stretchr/testify/require"
)

func TestClientAccessDecisionAllowsRunAndKeepsResponseShape(t *testing.T) {
	_, app, user, session := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientAccessDecision, http.MethodPost, "/client/access/decision", map[string]any{
		"action": "run",
	}, func(c *gin.Context, _ *http.Request) {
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
	require.Equal(t, true, data["allowed"])
	require.Equal(t, "allowed", data["reason"])
	require.Equal(t, "run", data["action"])
	require.Equal(t, app.BillingMode, data["billing_mode"])
	require.Equal(t, float64(user.BalanceTime), data["balance_time"])
	require.Equal(t, float64(user.BalancePoints), data["balance_points"])
	require.Equal(t, user.IsPermanent, data["is_permanent"])
	require.Equal(t, user.IsUnlimitedPoints, data["is_unlimited_points"])
	require.Equal(t, models.SessionStatusOnline, data["session_status"])
	require.NotZero(t, data["server_time"])
}

func TestClientAccessDecisionRejectsExpiredFeature(t *testing.T) {
	db, app, user, session := setupClientSessionTestEnv(t)
	require.NoError(t, db.Model(&app).Update("allow_expired_login", true).Error)
	app.AllowExpiredLogin = true
	require.NoError(t, db.Model(&user).Updates(map[string]any{
		"status":       models.UserStatusExpired,
		"balance_time": 0,
	}).Error)
	user.Status = models.UserStatusExpired
	user.BalanceTime = 0

	resp := invokeJSONHandler(t, ClientAccessDecision, http.MethodPost, "/client/access/decision", map[string]any{
		"action":       "feature",
		"feature_code": "export",
		"quantity":     2,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])

	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, false, data["allowed"])
	require.Equal(t, "user_expired", data["reason"])
	require.Equal(t, "feature", data["action"])
	require.Equal(t, "export", data["feature_code"])
	require.Equal(t, float64(2), data["quantity"])
}

func TestClientAccessDecisionRejectsMissingSessionContext(t *testing.T) {
	_, app, user, _ := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientAccessDecision, http.MethodPost, "/client/access/decision", map[string]any{
		"action": "run",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
	})

	assertBusinessError(t, resp, kit.CodeUserNotLogin, "用户未登录")
}

func TestClientAccessDecisionRejectsInvalidAction(t *testing.T) {
	_, app, user, session := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientAccessDecision, http.MethodPost, "/client/access/decision", map[string]any{
		"action": "delete_everything",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	assertBusinessError(t, resp, kit.CodeParamError, "参数错误")
}

func TestClientAccessDecisionDoesNotDirectlyUseCoreDB(t *testing.T) {
	assertHandlerUsesService(t, "ClientAccessDecision", "AccessDecision")
}
