/******************************************************************************
 *  File: api/system_account_test.go
 *  Description: Unit tests for system_account module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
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
	"strings"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupSystemAccountAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Session{}, &models.OperationLog{}, &models.MCPToken{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
	})

	return db
}

func TestGetSystemAccountsReturnsAvatarMetadata(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	now := time.Date(2026, 7, 5, 1, 48, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-api-account",
		Username:     "admin",
		Email:        "admin@example.test",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		LastLoginAt:  &now,
	}).Error)

	resp := invokeJSONHandler(t, GetSystemAccounts, http.MethodGet, "/api/v1/system/accounts", nil, withSystemWebhookAPIUser("admin-api-account"))
	require.Equal(t, http.StatusOK, resp.Code)

	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(1), body["total"])
	items := body["items"].([]any)
	require.Len(t, items, 1)
	account := items[0].(map[string]any)
	require.Equal(t, "admin-api-account", account["id"])
	require.Equal(t, "系统管理员", account["display_name"])
	require.Equal(t, "super_admin", account["role"])
	avatar := account["avatar"].(map[string]any)
	require.Equal(t, "admin-api-account", avatar["seed"])
	require.Equal(t, "A", avatar["initials"])
	require.NotEmpty(t, avatar["color"])
}

func TestSystemAccountAPICreateGetUpdateAndDelete(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	createResp := invokeJSONHandler(t, CreateSystemAccount, http.MethodPost, "/api/v1/system/accounts", map[string]any{
		"username":     "operator",
		"password":     "Secret123",
		"display_name": "Operator",
		"email":        "operator@example.test",
		"role":         models.UserRoleAdmin,
		"status":       models.AdminAccountStatusEnabled,
		"note":         "created",
	}, withSystemWebhookAPIUser("admin-root"))
	require.Equal(t, http.StatusOK, createResp.Code)
	created := decodeJSONBody(t, createResp)
	accountID := created["id"].(string)
	require.NotEmpty(t, accountID)
	require.Equal(t, "operator", created["username"])
	require.Equal(t, "Operator", created["display_name"])

	getResp := invokeJSONHandler(t, GetSystemAccount, http.MethodGet, "/api/v1/system/accounts/"+accountID, nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: accountID}))
	require.Equal(t, http.StatusOK, getResp.Code)
	detail := decodeJSONBody(t, getResp)
	require.Equal(t, accountID, detail["id"])

	updateResp := invokeJSONHandler(t, UpdateSystemAccount, http.MethodPut, "/api/v1/system/accounts/"+accountID, map[string]any{
		"display_name": "Operator Updated",
		"status":       models.AdminAccountStatusLocked,
		"note":         "updated",
	}, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: accountID}))
	require.Equal(t, http.StatusOK, updateResp.Code)
	updated := decodeJSONBody(t, updateResp)
	require.Equal(t, "Operator Updated", updated["display_name"])
	require.Equal(t, models.AdminAccountStatusLocked, updated["status"])

	deleteResp := invokeJSONHandler(t, DeleteSystemAccount, http.MethodDelete, "/api/v1/system/accounts/"+accountID, nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: accountID}))
	require.Equal(t, http.StatusOK, deleteResp.Code)

	var userCount int64
	require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", accountID).Count(&userCount).Error)
	require.Zero(t, userCount)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", "account", accountID).Count(&logCount).Error)
	require.Equal(t, int64(3), logCount)
}

func TestSystemAccountMCPTokenAPIOnlyReturnsPlaintextOnCreation(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	require.NoError(t, db.Create(&[]models.User{
		{UserID: "admin-root", Username: "root", PasswordHash: "hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled},
		{UserID: "mcp-account", Username: "mcp", PasswordHash: "hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled},
	}).Error)

	createResp := invokeJSONHandler(t, CreateSystemAccountMCPToken, http.MethodPost, "/api/v1/system/accounts/mcp-account/mcp-tokens", map[string]any{
		"name":             "Production assistant",
		"permission_level": models.MCPTokenPermissionReadOnly,
		"expires_at":       time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
	}, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "mcp-account"}))
	require.Equal(t, http.StatusOK, createResp.Code)
	created := decodeJSONBody(t, createResp)
	plaintext := created["token"].(string)
	require.True(t, strings.HasPrefix(plaintext, "hlm_mcp_"))
	metadata := created["metadata"].(map[string]any)
	tokenID := metadata["id"].(string)
	require.Equal(t, "mcp-account", metadata["owner_user_id"])
	require.Equal(t, "Production assistant", metadata["name"])
	require.Equal(t, models.MCPTokenPermissionReadOnly, metadata["permission_level"])
	require.NotContains(t, createResp.Body.String(), "token_hash")

	var stored models.MCPToken
	require.NoError(t, db.Where("token_id = ?", tokenID).First(&stored).Error)
	require.NotEqual(t, plaintext, stored.TokenHash)

	listResp := invokeJSONHandler(t, GetSystemAccountMCPTokens, http.MethodGet, "/api/v1/system/accounts/mcp-account/mcp-tokens", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "mcp-account"}))
	require.Equal(t, http.StatusOK, listResp.Code)
	listed := decodeJSONBody(t, listResp)
	require.Equal(t, float64(1), listed["total"])
	items := listed["items"].([]any)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	require.Equal(t, tokenID, item["id"])
	require.Equal(t, metadata["prefix"], item["prefix"])
	require.NotContains(t, listResp.Body.String(), plaintext)
	require.NotContains(t, listResp.Body.String(), stored.TokenHash)
	require.NotContains(t, listResp.Body.String(), "token_hash")

	revokeResp := invokeJSONHandler(t, RevokeSystemAccountMCPToken, http.MethodDelete, "/api/v1/system/accounts/mcp-account/mcp-tokens/"+tokenID, nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "mcp-account"}, gin.Param{Key: "token_id", Value: tokenID}))
	require.Equal(t, http.StatusOK, revokeResp.Code)
	revoked := decodeJSONBody(t, revokeResp)
	require.Equal(t, tokenID, revoked["id"])
	require.NotNil(t, revoked["revoked_at"])
	require.NotContains(t, revokeResp.Body.String(), plaintext)
	require.NotContains(t, revokeResp.Body.String(), stored.TokenHash)

	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ? AND action IN ?", "account", []string{"mcp_token_create", "mcp_token_reveal", "mcp_token_view", "mcp_token_revoke"}).Order("created_at ASC").Find(&logs).Error)
	require.Len(t, logs, 4)
	logsByAction := make(map[string]models.OperationLog, len(logs))
	for _, log := range logs {
		logsByAction[log.Action] = log
		require.NotContains(t, log.Detail, plaintext)
		require.NotContains(t, log.Detail, stored.TokenHash)
	}
	require.Equal(t, tokenID, logsByAction["mcp_token_create"].TargetID)
	require.Equal(t, tokenID, logsByAction["mcp_token_reveal"].TargetID)
	require.Equal(t, "mcp-account", logsByAction["mcp_token_view"].TargetID)
	require.Equal(t, tokenID, logsByAction["mcp_token_revoke"].TargetID)
	for _, action := range []string{"mcp_token_create", "mcp_token_reveal", "mcp_token_revoke"} {
		require.Contains(t, logsByAction[action].Detail, "account_id=mcp-account")
		require.Contains(t, logsByAction[action].Detail, tokenID)
		require.Contains(t, logsByAction[action].Detail, metadata["prefix"])
	}
}

func TestSystemAccountAPIRejectsNonSuperAdminWriteOperations(t *testing.T) {
	cases := []struct {
		name    string
		handler gin.HandlerFunc
		method  string
		path    string
		body    any
		params  []gin.Param
		verify  func(t *testing.T, db *gorm.DB)
	}{
		{
			name:    "create",
			handler: CreateSystemAccount,
			method:  http.MethodPost,
			path:    "/api/v1/system/accounts",
			body: map[string]any{
				"username": "forbidden-created", "password": "Secret123", "role": models.UserRoleAdmin, "status": models.AdminAccountStatusEnabled,
			},
			verify: func(t *testing.T, db *gorm.DB) {
				var count int64
				require.NoError(t, db.Model(&models.User{}).Where("username = ?", "forbidden-created").Count(&count).Error)
				require.Zero(t, count)
			},
		},
		{
			name:    "update",
			handler: UpdateSystemAccount,
			method:  http.MethodPut,
			path:    "/api/v1/system/accounts/account-target",
			body:    map[string]any{"display_name": "Forbidden Update"},
			params:  []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "delete",
			handler: DeleteSystemAccount,
			method:  http.MethodDelete,
			path:    "/api/v1/system/accounts/account-target",
			params:  []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "reset password",
			handler: ResetSystemAccountPassword,
			method:  http.MethodPost,
			path:    "/api/v1/system/accounts/account-target/reset-password",
			body:    map[string]any{"new_password": "NewSecret123"},
			params:  []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "force password change",
			handler: SetSystemAccountForcePasswordChange,
			method:  http.MethodPost,
			path:    "/api/v1/system/accounts/account-target/force-password-change",
			body:    map[string]any{"force": false},
			params:  []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "unlock",
			handler: UnlockSystemAccount,
			method:  http.MethodPost,
			path:    "/api/v1/system/accounts/account-target/unlock",
			params:  []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "send verification email",
			handler: SendSystemAccountVerificationEmail,
			method:  http.MethodPost,
			path:    "/api/v1/system/accounts/account-target/send-verification-email",
			params:  []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "revoke all sessions",
			handler: RevokeSystemAccountSessions,
			method:  http.MethodPost,
			path:    "/api/v1/system/accounts/account-target/sessions/revoke",
			params:  []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "revoke one session",
			handler: RevokeSystemAccountSession,
			method:  http.MethodPost,
			path:    "/api/v1/system/accounts/account-target/sessions/session-target/revoke",
			params:  []gin.Param{{Key: "id", Value: "account-target"}, {Key: "session_id", Value: "session-target"}},
		},
		{
			name:    "list MCP tokens",
			handler: GetSystemAccountMCPTokens,
			method:  http.MethodGet,
			path:    "/api/v1/system/accounts/account-target/mcp-tokens",
			params:  []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "create MCP token",
			handler: CreateSystemAccountMCPToken,
			method:  http.MethodPost,
			path:    "/api/v1/system/accounts/account-target/mcp-tokens",
			body: map[string]any{
				"name": "Forbidden MCP token", "permission_level": models.MCPTokenPermissionReadOnly, "expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			},
			params: []gin.Param{{Key: "id", Value: "account-target"}},
		},
		{
			name:    "revoke MCP token",
			handler: RevokeSystemAccountMCPToken,
			method:  http.MethodDelete,
			path:    "/api/v1/system/accounts/account-target/mcp-tokens/token-target",
			params:  []gin.Param{{Key: "id", Value: "account-target"}, {Key: "token_id", Value: "token-target"}},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupSystemAccountAPITestEnv(t)
			seedSystemAccountAuthorizationTestData(t, db)

			resp := invokeJSONHandler(t, testCase.handler, testCase.method, testCase.path, testCase.body, withSystemWebhookAPIUser("admin-operator", testCase.params...))
			require.Equal(t, http.StatusForbidden, resp.Code)
			assertSystemAccountAuthorizationTargetUnchanged(t, db)
			if testCase.verify != nil {
				testCase.verify(t, db)
			}
		})
	}
}

func seedSystemAccountAuthorizationTestData(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Create(&[]models.User{
		{UserID: "admin-operator", Username: "operator", PasswordHash: "operator-hash", Role: models.UserRoleAdmin, Status: models.AdminAccountStatusEnabled},
		{UserID: "account-target", Username: "target", Email: "target@example.test", PasswordHash: "target-hash", Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusLocked, ForcePasswordChange: true, FailedLoginCount: 3, LockedReason: "manual"},
	}).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID: "session-target", AppID: models.AdminConsoleAppID, UserID: "account-target", SessionToken: "session-target-token", Status: models.SessionStatusOnline, LastHeartbeatAt: time.Now(),
	}).Error)
}

func assertSystemAccountAuthorizationTargetUnchanged(t *testing.T, db *gorm.DB) {
	t.Helper()
	var target models.User
	require.NoError(t, db.Where("user_id = ?", "account-target").First(&target).Error)
	require.Equal(t, "target-hash", target.PasswordHash)
	require.Equal(t, models.UserRoleSuperAdmin, target.Role)
	require.Equal(t, models.AdminAccountStatusLocked, target.Status)
	require.True(t, target.ForcePasswordChange)
	require.Equal(t, 3, target.FailedLoginCount)

	var session models.Session
	require.NoError(t, db.Where("session_id = ?", "session-target").First(&session).Error)
	require.Equal(t, models.SessionStatusOnline, session.Status)

	var logCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", "account").Count(&logCount).Error)
	require.Zero(t, logCount)

	var tokenCount int64
	require.NoError(t, db.Model(&models.MCPToken{}).Count(&tokenCount).Error)
	require.Zero(t, tokenCount)
}

func TestGetSystemAccountAuditLogsReturnsTargetAccountLogs(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	now := time.Date(2026, 7, 5, 1, 48, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.User{
		UserID: "admin-root", Username: "root", PasswordHash: "hash",
		Role: models.UserRoleSuperAdmin, Status: models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-action",
		Username:     "action",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&[]models.OperationLog{
		{
			LogID:     "account-audit-new",
			CreatedAt: now,
			UserID:    "admin-root",
			Module:    "account",
			Action:    "update",
			TargetID:  "admin-action",
			Detail:    "更新账户: action",
			IP:        "127.0.0.1",
			Success:   true,
		},
		{
			LogID:     "account-audit-other",
			CreatedAt: now.Add(-time.Hour),
			UserID:    "admin-root",
			Module:    "account",
			Action:    "update",
			TargetID:  "other-account",
			Detail:    "更新账户: other",
			Success:   true,
		},
	}).Error)

	resp := invokeJSONHandler(t, GetSystemAccountAuditLogs, http.MethodGet, "/api/v1/system/accounts/admin-action/audit", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-action"}))
	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(1), body["total"])
	items := body["items"].([]any)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	require.Equal(t, "account-audit-new", item["log_id"])
	require.Equal(t, "account", item["module"])
	require.Equal(t, "admin-action", item["target_id"])
	require.Equal(t, "更新账户: action", item["detail"])
}

func TestSystemAccountAPIDeleteSelfReturnsConflict(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	resp := invokeJSONHandler(t, DeleteSystemAccount, http.MethodDelete, "/api/v1/system/accounts/admin-root", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-root"}))
	require.Equal(t, http.StatusConflict, resp.Code)
}

func TestSystemAccountAPISecurityAndSessionActions(t *testing.T) {
	db := setupSystemAccountAPITestEnv(t)
	oldHash, err := bcrypt.GenerateFromPassword([]byte("OldSecret123"), bcrypt.DefaultCost)
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-root",
		Username:     "root",
		PasswordHash: "hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create(&models.User{
		UserID:              "admin-action",
		Username:            "action",
		Email:               "action@example.test",
		PasswordHash:        string(oldHash),
		Role:                models.UserRoleAdmin,
		Status:              models.AdminAccountStatusLocked,
		ForcePasswordChange: true,
		FailedLoginCount:    3,
		LockedReason:        "manual",
	}).Error)
	require.NoError(t, db.Create(&models.Session{
		SessionID:       "session-action",
		AppID:           "admin",
		UserID:          "admin-action",
		SessionToken:    "session-action-token",
		DeviceID:        "device-action",
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: time.Now(),
	}).Error)

	resetResp := invokeJSONHandler(t, ResetSystemAccountPassword, http.MethodPost, "/api/v1/system/accounts/admin-action/reset-password", map[string]any{
		"new_password": "NewSecret123",
	}, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-action"}))
	require.Equal(t, http.StatusOK, resetResp.Code)

	forceResp := invokeJSONHandler(t, SetSystemAccountForcePasswordChange, http.MethodPost, "/api/v1/system/accounts/admin-action/force-password-change", map[string]any{
		"force": true,
	}, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-action"}))
	require.Equal(t, http.StatusOK, forceResp.Code)

	unlockResp := invokeJSONHandler(t, UnlockSystemAccount, http.MethodPost, "/api/v1/system/accounts/admin-action/unlock", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-action"}))
	require.Equal(t, http.StatusOK, unlockResp.Code)

	require.NoError(t, db.Model(&models.Session{}).Where("session_id = ?", "session-action").Update("status", models.SessionStatusOnline).Error)

	sessionResp := invokeJSONHandler(t, GetSystemAccountSessions, http.MethodGet, "/api/v1/system/accounts/admin-action/sessions", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-action"}))
	require.Equal(t, http.StatusOK, sessionResp.Code)
	sessions := decodeJSONBody(t, sessionResp)
	require.Equal(t, float64(1), sessions["total"])

	revokeResp := invokeJSONHandler(t, RevokeSystemAccountSessions, http.MethodPost, "/api/v1/system/accounts/admin-action/sessions/revoke", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-action"}))
	require.Equal(t, http.StatusOK, revokeResp.Code)
	revoked := decodeJSONBody(t, revokeResp)
	require.Equal(t, float64(1), revoked["revoked"])

	revokeOneResp := invokeJSONHandler(t, RevokeSystemAccountSession, http.MethodPost, "/api/v1/system/accounts/admin-action/sessions/session-action/revoke", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-action"}, gin.Param{Key: "session_id", Value: "session-action"}))
	require.Equal(t, http.StatusOK, revokeOneResp.Code)
	revokeOne := decodeJSONBody(t, revokeOneResp)
	require.Equal(t, true, revokeOne["success"])

	verifyResp := invokeJSONHandler(t, SendSystemAccountVerificationEmail, http.MethodPost, "/api/v1/system/accounts/admin-action/send-verification-email", nil, withSystemWebhookAPIUser("admin-root", gin.Param{Key: "id", Value: "admin-action"}))
	require.Equal(t, http.StatusNotImplemented, verifyResp.Code)

	var user models.User
	require.NoError(t, db.Where("user_id = ?", "admin-action").First(&user).Error)
	require.Equal(t, models.AdminAccountStatusEnabled, user.Status)
	require.Zero(t, user.FailedLoginCount)
	require.True(t, user.ForcePasswordChange)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("NewSecret123")))
}
