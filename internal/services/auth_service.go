/******************************************************************************
 *  File: internal/services/auth_service.go
 *  Description: Business service for authentication / service, providing LoginResult and related types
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
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"strings"
	"time"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const invalidCredentialsMessage = "账号或密码错误，请检查后重试" // #nosec G101 -- user-facing authentication error text, not a credential

// LoginResult 登录结果
type LoginResult struct {
	UserID              string
	Username            string
	Email               string
	Role                string
	IsAgent             bool
	ForcePasswordChange bool
	AgentInfo           *models.Agent // 如果是代理商登录，包含代理商信息
}

// LoginError 登录错误类型
type LoginError struct {
	Code    int
	Message string
}

func (e *LoginError) Error() string {
	return e.Message
}

// AuthService 认证服务
type AuthService struct {
	db *gorm.DB
}

// NewAuthService 创建认证服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAuthService(db ...*gorm.DB) *AuthService {
	selectedDB := selectServiceDB(db...)
	return &AuthService{db: selectedDB}
}

// ValidateLogin 验证登录凭证
// 返回登录结果或错误
func (s *AuthService) ValidateLogin(username, password string) (*LoginResult, *LoginError) {
	return s.ValidateLoginWithContext(username, password, "")
}

// ValidateLoginWithContext 验证登录凭证并记录管理员登录安全元数据。
func (s *AuthService) ValidateLoginWithContext(username, password, ip string) (*LoginResult, *LoginError) {
	if result, loginErr, handled := s.validateAdminLogin(username, password, ip); handled {
		return result, loginErr
	}
	return s.validateAgentLogin(username, password)
}

// validateAdminLogin handles the administrator branch and reports whether the
// username matched an administrator record.
func (s *AuthService) validateAdminLogin(username, password, ip string) (*LoginResult, *LoginError, bool) {
	var user models.User
	userErr := s.db.Where("username = ?", username).First(&user).Error

	if userErr != nil {
		if userErr == gorm.ErrRecordNotFound {
			return nil, nil, false
		}
		kit.Logger.Error("登录失败：查询管理员账号失败",
			zap.String("username", username),
			zap.Error(userErr))
		return nil, &LoginError{Code: 500, Message: "系统繁忙，请稍后再试"}, true
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		s.recordAdminLoginFailure(user.UserID, ip)
		kit.Logger.Warn("登录失败：密码错误（管理员）",
			zap.String("username", username),
			zap.String("user_id", user.UserID))
		alert.SendEvent("auth.admin_login_failed", alert.LevelWarning,
			"admin_login_failed:"+username,
			"管理员登录失败",
			"管理员密码错误，请检查登录凭证",
			alert.Field{Key: "username", Value: username},
			alert.Field{Key: "user_id", Value: user.UserID},
		)
		return nil, &LoginError{Code: 401, Message: invalidCredentialsMessage}, true
	}

	if loginErr := validateAdminAccountLoginState(user); loginErr != nil {
		return nil, loginErr, true
	}

	return &LoginResult{
		UserID:              user.UserID,
		Username:            user.Username,
		Email:               user.Email,
		Role:                user.Role,
		IsAgent:             false,
		ForcePasswordChange: user.ForcePasswordChange,
	}, nil, true
}

func (s *AuthService) validateAgentLogin(username, password string) (*LoginResult, *LoginError) {
	var agent models.Agent
	agentErr := s.db.Where("username = ?", username).First(&agent).Error

	if agentErr != nil {
		if agentErr != gorm.ErrRecordNotFound {
			kit.Logger.Error("登录失败：查询代理账号失败",
				zap.String("username", username),
				zap.Error(agentErr))
			return nil, &LoginError{Code: 500, Message: "系统繁忙，请稍后再试"}
		}
		kit.Logger.Warn("登录失败：用户不存在",
			zap.String("username", username))
		return nil, &LoginError{Code: 401, Message: invalidCredentialsMessage}
	}

	// 先验证密码，再暴露代理状态，避免停用账号被用户名枚举。
	if err := bcrypt.CompareHashAndPassword([]byte(agent.PasswordHash), []byte(password)); err != nil {
		kit.Logger.Warn("登录失败：密码错误（代理商）",
			zap.String("username", username),
			zap.String("agent_id", agent.AgentID))
		alert.SendEvent("auth.agent_login_failed", alert.LevelWarning,
			"agent_login_failed:"+username,
			"代理登录失败",
			"代理商密码错误，请检查登录凭证",
			alert.Field{Key: "username", Value: username},
			alert.Field{Key: "agent_id", Value: agent.AgentID},
		)
		return nil, &LoginError{Code: 401, Message: invalidCredentialsMessage}
	}

	if agent.Status != models.AgentStatusActive {
		kit.Logger.Warn("登录失败：代理商未激活",
			zap.String("username", username),
			zap.String("agent_id", agent.AgentID),
			zap.String("status", agent.Status))
		alert.SendEvent("auth.disabled_account_login", alert.LevelWarning,
			"disabled_agent_login:"+agent.AgentID,
			"停用账号尝试登录",
			"代理商账号未激活，仍尝试登录",
			alert.Field{Key: "agent_id", Value: agent.AgentID},
			alert.Field{Key: "username", Value: username},
			alert.Field{Key: "status", Value: agent.Status},
		)
		return nil, &LoginError{Code: 403, Message: "代理账号尚未启用，请联系管理员激活后再登录"}
	}

	return &LoginResult{
		UserID:    agent.AgentID,
		Username:  agent.Username,
		Email:     agent.Email,
		Role:      models.UserRoleAgent,
		IsAgent:   true,
		AgentInfo: &agent,
	}, nil
}

// UpdateLastLoginTime 更新最后登录时间
func (s *AuthService) UpdateLastLoginTime(userID string, isAgent bool, ips ...string) {
	now := time.Now()
	if isAgent {
		if err := s.db.Model(&models.Agent{}).Where("agent_id = ?", userID).Update("last_active", &now).Error; err != nil {
			kit.Logger.Error("登录成功但更新最后登录时间失败（代理商）",
				zap.String("agent_id", userID),
				zap.Error(err))
		}
	} else {
		updates := map[string]interface{}{
			"last_login_at":      &now,
			"failed_login_count": 0,
		}
		if len(ips) > 0 {
			updates["last_login_ip"] = ips[0]
		}
		if err := s.db.Model(&models.User{}).Where(serviceUserIDScope, userID).Updates(updates).Error; err != nil {
			kit.Logger.Error("登录成功但更新最后登录时间失败（管理员）",
				zap.String("user_id", userID),
				zap.Error(err))
		}
	}
}

// CreateAdminSession records a login session for the admin console.
func (s *AuthService) CreateAdminSession(userID, tokenID, ip, userAgent string) error {
	return s.CreateAdminSessionWithSupersede(userID, tokenID, "", ip, userAgent)
}

// CreateAdminSessionWithSupersede records a new admin console session while removing any
// superseded session from the same browser cookie or identical IP + User-Agent, and sweeps
// expired / excess offline history for this account. Sessions from other devices or browsers
// stay untouched so multi-device login continues to work.
func (s *AuthService) CreateAdminSessionWithSupersede(userID, tokenID, previousTokenID, ip, userAgent string) error {
	sessionID, err := kit.GenerateSessionID()
	if err != nil {
		return err
	}
	now := time.Now()
	cleanIP := strings.TrimSpace(ip)
	cleanUA := strings.TrimSpace(userAgent)
	cleanPrev := strings.TrimSpace(previousTokenID)

	session := models.Session{
		SessionID:       sessionID,
		AppID:           models.AdminConsoleAppID,
		UserID:          userID,
		SessionToken:    tokenID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		DeviceInfo:      summarizeBrowserDeviceInfo(cleanUA),
		IP:              cleanIP,
		UserAgent:       cleanUA,
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		if cleanPrev != "" {
			if err := tx.Where("app_id = ? AND session_token = ?", models.AdminConsoleAppID, cleanPrev).
				Delete(&models.Session{}).Error; err != nil {
				return err
			}
		}
		// Re-logging in from the same browser/IP replaces the previous online row instead of
		// leaving behind an unreachable duplicate after the browser cookie is overwritten.
		if cleanIP != "" && cleanUA != "" {
			if err := tx.Where("app_id = ? AND user_id = ? AND status = ? AND ip = ? AND user_agent = ?",
				models.AdminConsoleAppID, userID, models.SessionStatusOnline, cleanIP, cleanUA).
				Delete(&models.Session{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		_, err := cleanupAdminSessionsInTx(tx, userID, now)
		return err
	})
}

// RotateAdminSessionToken keeps the admin console session aligned with refresh token rotation.
func (s *AuthService) RotateAdminSessionToken(userID, oldTokenID, newTokenID, ip, userAgent string) (bool, error) {
	cleanUA := strings.TrimSpace(userAgent)
	updates := map[string]interface{}{
		"session_token":     newTokenID,
		"status":            models.SessionStatusOnline,
		"last_heartbeat_at": time.Now(),
		"ip":                strings.TrimSpace(ip),
		"user_agent":        cleanUA,
	}
	if deviceInfo := summarizeBrowserDeviceInfo(cleanUA); deviceInfo != "" {
		updates["device_info"] = deviceInfo
	}
	result := s.db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND session_token = ? AND status = ?", models.AdminConsoleAppID, userID, oldTokenID, models.SessionStatusOnline).
		Updates(updates)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected > 0 {
		return true, nil
	}

	return false, nil
}

// LogoutAdminSessionToken marks an admin console session offline.
func (s *AuthService) LogoutAdminSessionToken(tokenID string) error {
	return s.db.Model(&models.Session{}).
		Where("app_id = ? AND session_token = ?", models.AdminConsoleAppID, tokenID).
		Update("status", models.SessionStatusOffline).Error
}

// RevokeAdminSessions marks all active admin console sessions for userID offline.
func (s *AuthService) RevokeAdminSessions(userID string) error {
	return s.db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", models.AdminConsoleAppID, userID, models.SessionStatusOnline).
		Update("status", models.SessionStatusOffline).Error
}

func (s *AuthService) recordAdminLoginFailure(userID, ip string) {
	now := time.Now()
	if err := s.db.Model(&models.User{}).
		Where(serviceUserIDScope, userID).
		Updates(map[string]interface{}{
			"failed_login_count":   gorm.Expr("failed_login_count + ?", 1),
			"last_failed_login_at": &now,
			"last_failed_login_ip": ip,
		}).Error; err != nil {
		kit.Logger.Warn("登录失败但记录管理员失败次数失败",
			zap.String("user_id", userID),
			zap.Error(err))
	}
}

func validateAdminAccountLoginState(user models.User) *LoginError {
	// Enterprise admins sign in through the same page and land on their own portal.
	if !models.IsLoginCapableAdminRole(user.Role) && user.Role != models.UserRoleOrgAdmin {
		return &LoginError{Code: 403, Message: "账户角色暂不允许登录后台"}
	}
	switch user.Status {
	case "", models.AdminAccountStatusEnabled:
		return nil
	case models.AdminAccountStatusLocked:
		return &LoginError{Code: 403, Message: "账户已锁定，请联系管理员解锁"}
	case models.AdminAccountStatusDisabled:
		return &LoginError{Code: 403, Message: "账户已停用，请联系管理员"}
	case models.AdminAccountStatusPending:
		return &LoginError{Code: 403, Message: "账户待启用，请联系管理员"}
	default:
		return &LoginError{Code: 403, Message: "账户状态异常，请联系管理员"}
	}
}

// ValidatePassword 验证密码强度
func (s *AuthService) ValidatePassword(password string) (valid bool, message string) {
	if err := kit.ValidateAccountPassword(password); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// HashPassword 对密码进行哈希
func (s *AuthService) HashPassword(password string) (string, error) {
	return kit.HashPassword(password)
}

// CheckPassword 验证密码
func (s *AuthService) CheckPassword(hashedPassword, password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
	return err == nil
}

// GetAdminProfile 获取管理员个人资料。
func (s *AuthService) GetAdminProfile(userID string) (*models.User, error) {
	var user models.User
	if err := s.db.Where(serviceUserIDScope, userID).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// GetAgentProfile 获取代理商个人资料。
func (s *AuthService) GetAgentProfile(agentID string) (*models.Agent, error) {
	var agent models.Agent
	if err := s.db.Where("agent_id = ?", agentID).First(&agent).Error; err != nil {
		return nil, err
	}
	return &agent, nil
}

// IsConsoleUsernameTaken reports whether username is already used by any other admin or agent account,
// preventing same-table unique constraint errors and cross-table login shadowing.
func (s *AuthService) IsConsoleUsernameTaken(username, excludeUserID, excludeAgentID string) (bool, error) {
	var userCount int64
	userQuery := s.db.Model(&models.User{}).Where("username = ?", username)
	if excludeUserID != "" {
		userQuery = userQuery.Where("user_id != ?", excludeUserID)
	}
	if err := userQuery.Count(&userCount).Error; err != nil {
		return false, err
	}
	if userCount > 0 {
		return true, nil
	}

	var agentCount int64
	agentQuery := s.db.Model(&models.Agent{}).Where("username = ?", username)
	if excludeAgentID != "" {
		agentQuery = agentQuery.Where("agent_id != ?", excludeAgentID)
	}
	if err := agentQuery.Count(&agentCount).Error; err != nil {
		return false, err
	}
	return agentCount > 0, nil
}

// IsAdminEmailTaken 检查管理员邮箱是否被其他用户占用。
func (s *AuthService) IsAdminEmailTaken(email, excludeUserID string) (bool, error) {
	var count int64
	if err := s.db.Model(&models.User{}).
		Where("email = ? AND user_id != ?", email, excludeUserID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// IsAgentEmailTaken 检查代理商邮箱是否被其他代理商占用。
func (s *AuthService) IsAgentEmailTaken(email, excludeAgentID string) (bool, error) {
	var count int64
	if err := s.db.Model(&models.Agent{}).
		Where("email = ? AND agent_id != ?", email, excludeAgentID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// SaveAdminProfile 保存管理员个人资料。
func (s *AuthService) SaveAdminProfile(user *models.User) error {
	if err := s.db.Save(user).Error; err != nil {
		return err
	}
	core.RefreshAdminCache(user.UserID)
	return nil
}

// SaveAgentProfile 保存代理商个人资料。
func (s *AuthService) SaveAgentProfile(agent *models.Agent) error {
	return s.db.Save(agent).Error
}
