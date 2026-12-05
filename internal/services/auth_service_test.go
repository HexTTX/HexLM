/******************************************************************************
 *  File: internal/services/auth_service_test.go
 *  Description: Unit tests for auth_service module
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

package services

import (
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupAuthServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Agent{}, &models.Session{}))
	return db
}

func TestAuthServiceAdminProfileReadSaveAndEmailTaken(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	service := NewAuthService(db)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-profile-1",
		Username:     "admin_profile",
		Email:        "admin@example.com",
		PasswordHash: hashAuthTestPassword(t, "old-password"),
		Role:         models.UserRoleAdmin,
	}).Error)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-profile-2",
		Username:     "admin_other",
		Email:        "other@example.com",
		PasswordHash: hashAuthTestPassword(t, "password"),
		Role:         models.UserRoleAdmin,
	}).Error)

	user, err := service.GetAdminProfile("admin-profile-1")
	require.NoError(t, err)
	require.Equal(t, "admin_profile", user.Username)

	taken, err := service.IsAdminEmailTaken("other@example.com", "admin-profile-1")
	require.NoError(t, err)
	require.True(t, taken)

	taken, err = service.IsAdminEmailTaken("admin@example.com", "admin-profile-1")
	require.NoError(t, err)
	require.False(t, taken)

	user.Username = "admin_updated"
	user.Email = "updated@example.com"
	user.PasswordHash = hashAuthTestPassword(t, "new-password")
	require.NoError(t, service.SaveAdminProfile(user))

	stored, err := service.GetAdminProfile("admin-profile-1")
	require.NoError(t, err)
	require.Equal(t, "admin_updated", stored.Username)
	require.Equal(t, "updated@example.com", stored.Email)
	require.True(t, service.CheckPassword(stored.PasswordHash, "new-password"))
}

func TestAuthServiceAgentProfileReadSaveAndEmailTaken(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	service := NewAuthService(db)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:      "agent-profile-1",
		UserID:       "owner-agent-profile",
		Name:         "Agent One",
		Username:     "agent_profile",
		Email:        "agent@example.com",
		Status:       models.AgentStatusActive,
		PasswordHash: hashAuthTestPassword(t, "old-password"),
	}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:      "agent-profile-2",
		UserID:       "owner-agent-profile",
		Name:         "Agent Two",
		Username:     "agent_other",
		Email:        "agent-other@example.com",
		Status:       models.AgentStatusActive,
		PasswordHash: hashAuthTestPassword(t, "password"),
	}).Error)

	agent, err := service.GetAgentProfile("agent-profile-1")
	require.NoError(t, err)
	require.Equal(t, "agent_profile", agent.Username)

	taken, err := service.IsAgentEmailTaken("agent-other@example.com", "agent-profile-1")
	require.NoError(t, err)
	require.True(t, taken)

	taken, err = service.IsAgentEmailTaken("agent@example.com", "agent-profile-1")
	require.NoError(t, err)
	require.False(t, taken)

	agent.Username = "agent_updated"
	agent.Email = "agent-updated@example.com"
	agent.PasswordHash = hashAuthTestPassword(t, "new-password")
	require.NoError(t, service.SaveAgentProfile(agent))

	stored, err := service.GetAgentProfile("agent-profile-1")
	require.NoError(t, err)
	require.Equal(t, "agent_updated", stored.Username)
	require.Equal(t, "agent-updated@example.com", stored.Email)
	require.True(t, service.CheckPassword(stored.PasswordHash, "new-password"))
}

func TestAuthServiceValidateLoginUsesInjectedDB(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	service := NewAuthService(db)
	require.NoError(t, db.Create(&models.User{
		UserID:              "admin-login-injected",
		Username:            "admin_login",
		Email:               "admin-login@example.com",
		PasswordHash:        hashAuthTestPassword(t, "password"),
		Role:                models.UserRoleAdmin,
		ForcePasswordChange: true,
	}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:      "agent-login-injected",
		UserID:       "owner-agent-login",
		Name:         "Agent Login",
		Username:     "agent_login",
		Email:        "agent-login@example.com",
		Status:       models.AgentStatusActive,
		PasswordHash: hashAuthTestPassword(t, "password"),
	}).Error)

	adminResult, loginErr := service.ValidateLogin("admin_login", "password")
	require.Nil(t, loginErr)
	require.Equal(t, "admin-login-injected", adminResult.UserID)
	require.Equal(t, models.UserRoleAdmin, adminResult.Role)
	require.False(t, adminResult.IsAgent)
	require.True(t, adminResult.ForcePasswordChange)

	agentResult, loginErr := service.ValidateLogin("agent_login", "password")
	require.Nil(t, loginErr)
	require.Equal(t, "agent-login-injected", agentResult.UserID)
	require.Equal(t, models.UserRoleAgent, agentResult.Role)
	require.True(t, agentResult.IsAgent)
}

func TestAuthServiceRotateAdminSessionTokenScopesUser(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	service := NewAuthService(db)
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "session-rotate-a", AppID: models.AdminConsoleAppID, UserID: "admin-a", SessionToken: "old-token-a", Status: models.SessionStatusOnline},
		{SessionID: "session-rotate-b", AppID: models.AdminConsoleAppID, UserID: "admin-b", SessionToken: "old-token-b", Status: models.SessionStatusOnline},
	}).Error)

	rotated, err := service.RotateAdminSessionToken("admin-a", "old-token-b", "new-token-a", "127.0.0.1", "test-agent")
	require.NoError(t, err)
	require.False(t, rotated)

	var sessionA, sessionB models.Session
	require.NoError(t, db.Where("session_id = ?", "session-rotate-a").First(&sessionA).Error)
	require.NoError(t, db.Where("session_id = ?", "session-rotate-b").First(&sessionB).Error)
	require.Equal(t, "old-token-a", sessionA.SessionToken)
	require.Equal(t, "old-token-b", sessionB.SessionToken)
}

func TestAuthServiceValidateLoginChecksAgentPasswordBeforeStatus(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	service := NewAuthService(db)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:      "agent-inactive-login",
		UserID:       "owner-inactive-login",
		Name:         "Inactive Login",
		Username:     "agent_inactive_login",
		Status:       models.AgentStatusInactive,
		PasswordHash: hashAuthTestPassword(t, "correct-password"),
	}).Error)

	_, loginErr := service.ValidateLogin("agent_inactive_login", "wrong-password")
	require.NotNil(t, loginErr)
	require.Equal(t, 401, loginErr.Code)
	require.Contains(t, loginErr.Message, "账号或密码错误")

	_, loginErr = service.ValidateLogin("agent_inactive_login", "correct-password")
	require.NotNil(t, loginErr)
	require.Equal(t, 403, loginErr.Code)
	require.Contains(t, loginErr.Message, "代理账号尚未启用")
}

func TestAuthServiceValidateLoginTracksAdminFailuresAndStatus(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	service := NewAuthService(db)
	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-locked-login",
		Username:     "admin_locked",
		PasswordHash: hashAuthTestPassword(t, "correct-password"),
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusLocked,
	}).Error)

	_, loginErr := service.ValidateLoginWithContext("admin_locked", "wrong-password", "10.0.0.9")
	require.NotNil(t, loginErr)
	require.Equal(t, 401, loginErr.Code)

	var user models.User
	require.NoError(t, db.Where("user_id = ?", "admin-locked-login").First(&user).Error)
	require.Equal(t, 1, user.FailedLoginCount)
	require.NotNil(t, user.LastFailedLoginAt)
	require.Equal(t, "10.0.0.9", user.LastFailedLoginIP)

	_, loginErr = service.ValidateLoginWithContext("admin_locked", "correct-password", "10.0.0.9")
	require.NotNil(t, loginErr)
	require.Equal(t, 403, loginErr.Code)
	require.Contains(t, loginErr.Message, "账户已锁定")
}

func TestAuthServiceUpdateLastLoginTimeUsesInjectedDB(t *testing.T) {
	db := setupAuthServiceTestDB(t)
	service := NewAuthService(db)
	require.NoError(t, db.Create(&models.User{
		UserID:            "admin-login-time",
		Username:          "admin_time",
		PasswordHash:      hashAuthTestPassword(t, "password"),
		Role:              models.UserRoleAdmin,
		FailedLoginCount:  3,
		LastFailedLoginIP: "10.0.0.8",
	}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:      "agent-login-time",
		UserID:       "owner-agent-time",
		Name:         "Agent Time",
		Username:     "agent_time",
		Status:       models.AgentStatusActive,
		PasswordHash: hashAuthTestPassword(t, "password"),
	}).Error)

	service.UpdateLastLoginTime("admin-login-time", false, "127.0.0.1")
	service.UpdateLastLoginTime("agent-login-time", true)

	var user models.User
	require.NoError(t, db.Where("user_id = ?", "admin-login-time").First(&user).Error)
	require.NotNil(t, user.LastLoginAt)
	require.Equal(t, "127.0.0.1", user.LastLoginIP)
	require.Zero(t, user.FailedLoginCount)

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-login-time").First(&agent).Error)
	require.NotNil(t, agent.LastActive)
}

func hashAuthTestPassword(t *testing.T, password string) string {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	require.NoError(t, err)
	return string(hash)
}

func TestSummarizeBrowserDeviceInfoAndSessionDTOFallback(t *testing.T) {
	cases := []struct {
		ua   string
		want string
	}{
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36", "Chrome / Windows"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 Edg/130.0.0.0", "Edge / Windows"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15", "Safari / macOS"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1", "Safari / iPhone"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:128.0) Gecko/20100101 Firefox/128.0", "Firefox / Linux"},
		{"curl/8.21.0", "curl"},
		{"", ""},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, summarizeBrowserDeviceInfo(tc.ua), tc.ua)
	}

	dto := newAdminAccountSessionDTO(models.Session{
		SessionID: "SES-test",
		AppID:     models.AdminConsoleAppID,
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36",
	})
	require.Equal(t, "Chrome / Windows", dto.DeviceInfo)

	// Explicit device info stored on the session takes precedence over UA parsing.
	explicit := newAdminAccountSessionDTO(models.Session{
		SessionID:  "SES-explicit",
		AppID:      models.AdminConsoleAppID,
		DeviceInfo: "Custom Workstation",
		UserAgent:  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/158.0.0.0",
	})
	require.Equal(t, "Custom Workstation", explicit.DeviceInfo)
}
