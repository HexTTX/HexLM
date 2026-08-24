/******************************************************************************
 *  File: internal/services/agent_portal_user_service.go
 *  Description: Business service for agent / user / service, providing AgentPortalUserFilters and related types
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
	"context"
	"errors"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// userIDAndAgentIDPredicate / userIDInPredicate 是代理门户终端用户查询的公共 SQL 谓词。
const userIDAndAgentIDPredicate = "user_id = ? AND agent_id = ?"
const userIDInPredicate = "user_id IN ?"

var (
	ErrAgentPortalUserNotFound      = errors.New("agent portal user not found")
	ErrAgentPortalUserConflict      = errors.New("agent portal user conflict")
	ErrAgentPortalUserForbidden     = errors.New("agent portal user forbidden")
	ErrAgentPortalUserBatchEmpty    = errors.New("agent portal user batch is empty")
	ErrAgentPortalUserBatchTooLarge = errors.New("agent portal user batch is too large")
	ErrAgentPortalUserBatchValue    = errors.New("agent portal user batch value must not be negative")
	ErrAgentPortalUserUnknownAction = errors.New("agent portal user unknown action")
	ErrAgentPortalUserInvalidUpdate = errors.New("agent portal user update violates invariants")
)

// AgentPortalUserFilters 是代理门户终端用户列表过滤条件。
type AgentPortalUserFilters struct {
	Status  string
	Keyword string
}

// AgentPortalUserListResult 是代理门户终端用户列表查询结果。
type AgentPortalUserListResult struct {
	Total int64
	Items []models.LicenseUser
}

// AgentPortalBatchUserUpdateRequest 是代理门户终端用户批量操作请求。
type AgentPortalBatchUserUpdateRequest struct {
	Action  string
	UserIDs []string
	Value   int
}

// AgentPortalUserService 管理代理门户终端用户 DB 访问。
type AgentPortalUserService struct {
	db *gorm.DB
}

// NewAgentPortalUserService 创建代理门户终端用户服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAgentPortalUserService(db ...*gorm.DB) *AgentPortalUserService {
	selectedDB := selectServiceDB(db...)
	return &AgentPortalUserService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *AgentPortalUserService) WithContext(ctx context.Context) *AgentPortalUserService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// ListUsers 获取代理终端用户列表。
func (s *AgentPortalUserService) ListUsers(agentID string, appIDs []string, filters AgentPortalUserFilters, page, pageSize int) (*AgentPortalUserListResult, error) {
	if len(appIDs) == 0 {
		return &AgentPortalUserListResult{Items: []models.LicenseUser{}}, nil
	}
	page, pageSize = normalizeServicePagination(page, pageSize)

	query := s.db.Model(&models.LicenseUser{}).
		Where("license_users.agent_id = ? AND license_users.app_id IN ?", agentID, appIDs)
	query = applyAgentPortalUserStatusFilter(query, filters.Status)

	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("license_users.username LIKE ? OR license_users.email LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var users []models.LicenseUser
	if err := query.Order("license_users.created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&users).Error; err != nil {
		return nil, err
	}

	return &AgentPortalUserListResult{Total: total, Items: users}, nil
}

// CreateUser 创建代理终端用户。
func (s *AgentPortalUserService) CreateUser(user models.LicenseUser) (*models.LicenseUser, error) {
	var count int64
	if err := s.db.Model(&models.LicenseUser{}).
		Where("app_id = ? AND username = ?", user.AppID, user.Username).
		Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrAgentPortalUserConflict
	}

	if err := s.db.Create(&user).Error; err != nil {
		if isLicenseUserManagementDuplicateError(err) {
			return nil, ErrAgentPortalUserConflict
		}
		return nil, err
	}
	return &user, nil
}

// CreateUsersBatch creates all users atomically. The appUnbindQuotas map is
// resolved from the authenticated agent's current application scope; the
// service injects the agent identity and default quota instead of trusting
// caller-supplied model fields.
func (s *AgentPortalUserService) CreateUsersBatch(agentID string, appUnbindQuotas map[string]int, users []models.LicenseUser) ([]models.LicenseUser, error) {
	if err := validateAgentPortalUserBatch(agentID, users); err != nil {
		return nil, err
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return s.createAgentPortalUsersBatch(tx, agentID, appUnbindQuotas, users)
	}); err != nil {
		return nil, err
	}
	return users, nil
}

// CreateUsersBatchForAgent resolves authorization and quotas inside the same
// transaction as insertion. The caller's AgentScope is only an input hint.
func (s *AgentPortalUserService) CreateUsersBatchForAgent(agentID, ownerID string, users []models.LicenseUser) ([]models.LicenseUser, error) {
	if err := validateAgentPortalUserBatch(agentID, users); err != nil {
		return nil, err
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		quotas, err := resolveAgentPortalUserQuotas(tx, agentID, ownerID, uniqueAgentPortalUserAppIDs(users))
		if err != nil {
			return err
		}
		return s.createAgentPortalUsersBatch(tx, agentID, quotas, users)
	})
	if err != nil {
		return nil, err
	}
	return users, nil
}

// resolveAgentPortalUserQuotas 在校验 agent 归属与应用授权后，解出每个应用的默认解绑配额。
func resolveAgentPortalUserQuotas(tx *gorm.DB, agentID, ownerID string, appIDs []string) (map[string]int, error) {
	var agent models.Agent
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("agent_id = ? AND user_id = ?", agentID, ownerID).First(&agent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAgentPortalUserForbidden
		}
		return nil, err
	}
	var apps []models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND agent_enabled = ? AND app_id IN ?", ownerID, true, appIDs).Find(&apps).Error; err != nil {
		return nil, err
	}
	quotas := make(map[string]int, len(apps))
	for _, app := range apps {
		if !containsString(agent.AuthorizedApps, app.AppID) {
			continue
		}
		quotas[app.AppID] = app.DefaultUnbindQuota
	}
	if len(quotas) != len(appIDs) {
		return nil, ErrAgentPortalUserForbidden
	}
	return quotas, nil
}

func uniqueAgentPortalUserAppIDs(users []models.LicenseUser) []string {
	seen := make(map[string]struct{}, len(users))
	ids := make([]string, 0, len(users))
	for _, user := range users {
		if _, ok := seen[user.AppID]; ok {
			continue
		}
		seen[user.AppID] = struct{}{}
		ids = append(ids, user.AppID)
	}
	return ids
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func validateAgentPortalUserBatch(agentID string, users []models.LicenseUser) error {
	if agentID == "" || len(users) == 0 {
		return ErrAgentPortalUserBatchEmpty
	}
	if len(users) > MaxLicenseUserBatchCreateCount {
		return ErrAgentPortalUserBatchTooLarge
	}
	return nil
}

func (s *AgentPortalUserService) createAgentPortalUsersBatch(tx *gorm.DB, agentID string, appUnbindQuotas map[string]int, users []models.LicenseUser) error {
	for i := range users {
		quota, ok := appUnbindQuotas[users[i].AppID]
		if !ok {
			return ErrAgentPortalUserForbidden
		}
		users[i].AgentID = agentID
		users[i].UnbindQuota = quota
		if err := tx.Create(&users[i]).Error; err != nil {
			if isLicenseUserManagementDuplicateError(err) {
				return ErrAgentPortalUserConflict
			}
			return err
		}
	}
	return nil
}

// GetUser 获取代理名下单个终端用户。
func (s *AgentPortalUserService) GetUser(agentID, userID string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where(userIDAndAgentIDPredicate, userID, agentID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAgentPortalUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

// UpdateUser 更新代理终端用户。
func (s *AgentPortalUserService) UpdateUser(agentID, userID string, updates map[string]interface{}) (*models.LicenseUser, error) {
	normalizedUpdates, err := normalizeAgentPortalUserUpdates(updates)
	if err != nil {
		return nil, err
	}
	user, err := s.GetUser(agentID, userID)
	if err != nil {
		return nil, err
	}
	if len(normalizedUpdates) == 0 {
		return user, nil
	}
	oldUsername := user.Username
	var sessionTokens []string
	if status, ok := normalizedUpdates["status"].(string); ok && agentPortalStatusShouldRevokeSessions(status) {
		sessionTokens, err = s.updateUsersStatusAndRevokeSessions(agentID, []string{userID}, normalizedUpdates)
	} else {
		err = s.db.Model(user).Updates(normalizedUpdates).Error
	}
	if err != nil {
		return nil, err
	}
	updatedUser, err := s.GetUser(agentID, userID)
	if err != nil {
		return nil, err
	}
	if agentPortalUpdatesAffectRuntimeAuth(normalizedUpdates) {
		invalidateSessionAuthUserCache(updatedUser.AppID, updatedUser.UserID)
	}
	invalidateClientQueryAccountCache(updatedUser.AppID, oldUsername)
	invalidateClientQueryAccountCache(updatedUser.AppID, updatedUser.Username)
	deleteSessionTokenCaches(sessionTokens)
	return updatedUser, nil
}

func normalizeAgentPortalUserUpdates(updates map[string]interface{}) (map[string]interface{}, error) {
	normalized := make(map[string]interface{}, len(updates))
	for key, value := range updates {
		normalizedValue, err := normalizeAgentPortalUserUpdateValue(key, value)
		if err != nil {
			return nil, ErrAgentPortalUserInvalidUpdate
		}
		normalized[key] = normalizedValue
	}
	return normalized, nil
}

func normalizeAgentPortalUserUpdateValue(key string, value interface{}) (interface{}, error) {
	switch key {
	case "email":
		return normalizeAgentPortalUserString(value)
	case "vip_level", "unbind_quota":
		return normalizeAgentPortalUserNonNegativeInt(value)
	case "balance_time", "balance_points":
		return normalizeAgentPortalUserBalance(value)
	case "status":
		return normalizeAgentPortalUserStatus(value)
	default:
		return nil, ErrAgentPortalUserInvalidUpdate
	}
}

func normalizeAgentPortalUserString(value interface{}) (string, error) {
	v, ok := value.(string)
	if !ok {
		return "", ErrAgentPortalUserInvalidUpdate
	}
	return v, nil
}

func normalizeAgentPortalUserNonNegativeInt(value interface{}) (int, error) {
	v, ok := value.(int)
	if !ok || v < 0 {
		return 0, ErrAgentPortalUserInvalidUpdate
	}
	return v, nil
}

func normalizeAgentPortalUserBalance(value interface{}) (int64, error) {
	v, ok := agentPortalNonNegativeBalanceValue(value)
	if !ok {
		return 0, ErrAgentPortalUserInvalidUpdate
	}
	return v, nil
}

func normalizeAgentPortalUserStatus(value interface{}) (string, error) {
	status, err := normalizeAgentPortalUserString(value)
	if err != nil {
		return "", err
	}
	switch status {
	case models.UserStatusActive, models.UserStatusExpired, models.UserStatusBanned, models.UserStatusFrozen, models.UserStatusHidden:
		return status, nil
	default:
		return "", ErrAgentPortalUserInvalidUpdate
	}
}

func agentPortalNonNegativeBalanceValue(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int:
		if v < 0 {
			return 0, false
		}
		return int64(v), true
	case int64:
		if v < 0 {
			return 0, false
		}
		return v, true
	default:
		return 0, false
	}
}

// UpdateUserForAgent binds current agent authorization, target ownership and
// the update to one transaction for scoped integrations.
func (s *AgentPortalUserService) UpdateUserForAgent(agentID, ownerID, userID string, updates map[string]interface{}) (*models.LicenseUser, error) {
	normalizedUpdates, err := normalizeAgentPortalUserUpdates(updates)
	if err != nil {
		return nil, err
	}
	var updated models.LicenseUser
	var oldUsername string
	var sessionTokens []string
	err = s.db.Transaction(func(tx *gorm.DB) error {
		updated, oldUsername, sessionTokens, err = s.updateUserForAgentTx(tx, agentID, ownerID, userID, normalizedUpdates)
		return err
	})
	if err != nil {
		return nil, err
	}
	if agentPortalUpdatesAffectRuntimeAuth(normalizedUpdates) {
		invalidateSessionAuthUserCache(updated.AppID, updated.UserID)
	}
	invalidateClientQueryAccountCache(updated.AppID, oldUsername)
	invalidateClientQueryAccountCache(updated.AppID, updated.Username)
	deleteSessionTokenCaches(sessionTokens)
	return &updated, nil
}

// updateUserForAgentTx 在事务内完成代理用户更新的授权、落库与会话吊销。
func (s *AgentPortalUserService) updateUserForAgentTx(tx *gorm.DB, agentID, ownerID, userID string, updates map[string]interface{}) (models.LicenseUser, string, []string, error) {
	user, err := lockAgentPortalUserForUpdate(tx, agentID, ownerID, userID)
	if err != nil {
		return models.LicenseUser{}, "", nil, err
	}
	oldUsername := user.Username
	if len(updates) > 0 {
		if err := tx.Model(&user).Updates(updates).Error; err != nil {
			return models.LicenseUser{}, "", nil, err
		}
	}
	var sessionTokens []string
	if status, ok := updates["status"].(string); ok && agentPortalStatusShouldRevokeSessions(status) {
		var err error
		sessionTokens, err = revokeOnlineUserSessionsInTransaction(tx, []string{userID})
		if err != nil {
			return models.LicenseUser{}, "", nil, err
		}
	}
	var updated models.LicenseUser
	if err := tx.Where(userIDAndAgentIDPredicate, userID, agentID).First(&updated).Error; err != nil {
		return models.LicenseUser{}, "", nil, err
	}
	return updated, oldUsername, sessionTokens, nil
}

// lockAgentPortalUserForUpdate 行锁校验代理与用户归属关系后返回目标用户。
func lockAgentPortalUserForUpdate(tx *gorm.DB, agentID, ownerID, userID string) (models.LicenseUser, error) {
	var agent models.Agent
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("agent_id = ? AND user_id = ?", agentID, ownerID).First(&agent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.LicenseUser{}, ErrAgentPortalUserForbidden
		}
		return models.LicenseUser{}, err
	}
	var user models.LicenseUser
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(userIDAndAgentIDPredicate, userID, agentID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.LicenseUser{}, ErrAgentPortalUserNotFound
		}
		return models.LicenseUser{}, err
	}
	var app models.App
	if err := tx.Where("app_id = ? AND user_id = ? AND agent_enabled = ?", user.AppID, ownerID, true).First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.LicenseUser{}, ErrAgentPortalUserForbidden
		}
		return models.LicenseUser{}, err
	}
	if !containsString(agent.AuthorizedApps, user.AppID) {
		return models.LicenseUser{}, ErrAgentPortalUserForbidden
	}
	return user, nil
}

// DeleteUser 删除代理终端用户及其会话 / 云存储。
func (s *AgentPortalUserService) DeleteUser(agentID, userID string) error {
	user, err := s.GetUser(agentID, userID)
	if err != nil {
		return err
	}

	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockLicenseUsersBeforeSessionMutation(tx, userIDAndAgentIDPredicate, user.UserID, agentID); err != nil {
			return err
		}
		if err := tx.Model(&models.Session{}).
			Where("user_id = ?", user.UserID).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", user.UserID).Delete(&models.Session{}).Error; err != nil {
			return err
		}
		if err := tx.Where("license_user_id = ?", user.UserID).Delete(&models.UserStorage{}).Error; err != nil {
			return err
		}
		return tx.Delete(user).Error
	}); err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	invalidateSessionAuthUserCache(user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return nil
}

// BatchUpdateUsers 批量操作代理终端用户。
func (s *AgentPortalUserService) BatchUpdateUsers(agentID string, appIDs []string, req AgentPortalBatchUserUpdateRequest) error {
	req.UserIDs = uniqueAgentPortalUserIDs(req.UserIDs)
	if err := s.ensureUsersInScope(agentID, appIDs, req.UserIDs); err != nil {
		return err
	}

	affectedUsers, err := s.sessionAuthCacheUsersByIDs(agentID, req.UserIDs)
	if err != nil {
		return err
	}
	if (req.Action == "add_time" || req.Action == "add_points" || req.Action == "deduct_time" || req.Action == "deduct_points") && req.Value < 0 {
		return ErrAgentPortalUserBatchValue
	}
	switch req.Action {
	case "ban":
		sessionTokens, err := s.updateUsersStatusAndRevokeSessions(agentID, req.UserIDs, map[string]interface{}{"status": models.UserStatusBanned})
		if err != nil {
			return err
		}
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		deleteSessionTokenCaches(sessionTokens)
		return nil
	case "unban":
		err := s.updateUsersStatus(agentID, req.UserIDs, models.UserStatusActive)
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		return err
	case "freeze":
		sessionTokens, err := s.updateUsersStatusAndRevokeSessions(agentID, req.UserIDs, map[string]interface{}{"status": models.UserStatusFrozen})
		if err != nil {
			return err
		}
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		deleteSessionTokenCaches(sessionTokens)
		return nil
	case "unfreeze":
		err := s.updateUsersStatus(agentID, req.UserIDs, models.UserStatusActive)
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		return err
	case "delete":
		err := s.deleteUsers(agentID, req.UserIDs)
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		return err
	case "deduct_time":
		err := s.db.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", req.UserIDs, agentID).
			Update("balance_time", gorm.Expr("CASE WHEN balance_time - ? < 0 THEN 0 ELSE balance_time - ? END", req.Value, req.Value)).Error
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		return err
	case "add_time":
		err := s.db.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", req.UserIDs, agentID).
			Update("balance_time", gorm.Expr("balance_time + ?", req.Value)).Error
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		return err
	case "deduct_points":
		err := s.db.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", req.UserIDs, agentID).
			Update("balance_points", gorm.Expr("CASE WHEN balance_points - ? < 0 THEN 0 ELSE balance_points - ? END", req.Value, req.Value)).Error
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		return err
	case "add_points":
		err := s.db.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", req.UserIDs, agentID).
			Update("balance_points", gorm.Expr("balance_points + ?", req.Value)).Error
		invalidateSessionAuthUserCaches(affectedUsers)
		invalidateClientQueryAccountCaches(affectedUsers)
		return err
	default:
		return ErrAgentPortalUserUnknownAction
	}
}

// UpdatePasswordHash 更新代理终端用户密码 hash。
func (s *AgentPortalUserService) UpdatePasswordHash(agentID, userID, passwordHash string) error {
	user, err := s.GetUser(agentID, userID)
	if err != nil {
		return err
	}
	if err := s.db.Model(user).Update("password_hash", passwordHash).Error; err != nil {
		return err
	}
	invalidateSessionAuthUserCache(user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return s.revokeUserSessions([]string{user.UserID})
}

// SetManualResetCode 写入代理终端用户手动重置码。
func (s *AgentPortalUserService) SetManualResetCode(agentID, userID, code string, expiresAt time.Time) error {
	user, err := s.GetUser(agentID, userID)
	if err != nil {
		return err
	}
	encodedCode, err := kit.EncodeCredentialVerifier("MANUAL", code)
	if err != nil {
		return err
	}
	return s.db.Model(user).Updates(map[string]interface{}{
		"pending_verify_code":    encodedCode,
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       0,
		"reset_locked_until":     nil,
	}).Error
}

func (s *AgentPortalUserService) ensureUsersInScope(agentID string, appIDs []string, userIDs []string) error {
	if len(userIDs) == 0 || len(appIDs) == 0 {
		return ErrAgentPortalUserForbidden
	}

	var validCount int64
	if err := s.db.Model(&models.LicenseUser{}).
		Where("user_id IN ? AND agent_id = ? AND app_id IN ?", userIDs, agentID, appIDs).
		Count(&validCount).Error; err != nil {
		return err
	}
	if validCount != int64(len(userIDs)) {
		return ErrAgentPortalUserForbidden
	}
	return nil
}

func uniqueAgentPortalUserIDs(userIDs []string) []string {
	uniqueIDs := make([]string, 0, len(userIDs))
	seen := make(map[string]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if _, exists := seen[userID]; exists {
			continue
		}
		seen[userID] = struct{}{}
		uniqueIDs = append(uniqueIDs, userID)
	}
	return uniqueIDs
}

func (s *AgentPortalUserService) updateUsersStatus(agentID string, userIDs []string, status string) error {
	return s.db.Model(&models.LicenseUser{}).
		Where("user_id IN ? AND agent_id = ?", userIDs, agentID).
		Update("status", status).Error
}

func (s *AgentPortalUserService) updateUsersStatusAndRevokeSessions(agentID string, userIDs []string, updates map[string]interface{}) ([]string, error) {
	var sessionTokens []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockLicenseUsersBeforeSessionMutation(tx, "user_id IN ? AND agent_id = ?", userIDs, agentID); err != nil {
			return err
		}
		if err := tx.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", userIDs, agentID).
			Updates(updates).Error; err != nil {
			return err
		}
		var err error
		sessionTokens, err = revokeOnlineUserSessionsInTransaction(tx, userIDs)
		return err
	})
	if err != nil {
		return nil, err
	}
	return sessionTokens, nil
}

func (s *AgentPortalUserService) deleteUsers(agentID string, userIDs []string) error {
	var sessionTokens []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockLicenseUsersBeforeSessionMutation(tx, "user_id IN ? AND agent_id = ?", userIDs, agentID); err != nil {
			return err
		}
		if err := tx.Model(&models.Session{}).
			Where(userIDInPredicate, userIDs).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		if err := tx.Where(userIDInPredicate, userIDs).Delete(&models.Session{}).Error; err != nil {
			return err
		}
		if err := tx.Where("license_user_id IN ?", userIDs).Delete(&models.UserStorage{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id IN ? AND agent_id = ?", userIDs, agentID).Delete(&models.LicenseUser{}).Error
	})
	if err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	return nil
}

func (s *AgentPortalUserService) sessionAuthCacheUsersByIDs(agentID string, userIDs []string) ([]models.LicenseUser, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var users []models.LicenseUser
	if err := s.db.Select("user_id", "app_id", "username").
		Where("user_id IN ? AND agent_id = ?", userIDs, agentID).
		Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (s *AgentPortalUserService) revokeUserSessions(userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockLicenseUsersBeforeSessionMutation(tx, userIDInPredicate, userIDs); err != nil {
			return err
		}
		var err error
		sessionTokens, err = revokeOnlineUserSessionsInTransaction(tx, userIDs)
		return err
	}); err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	return nil
}

func revokeOnlineUserSessionsInTransaction(tx *gorm.DB, userIDs []string) ([]string, error) {
	var sessionTokens []string
	if err := tx.Model(&models.Session{}).
		Where("user_id IN ? AND status = ?", userIDs, models.SessionStatusOnline).
		Pluck("session_token", &sessionTokens).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&models.Session{}).
		Where("user_id IN ? AND status = ?", userIDs, models.SessionStatusOnline).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		return nil, err
	}
	return sessionTokens, nil
}

func agentPortalUpdatesAffectRuntimeAuth(updates map[string]interface{}) bool {
	for _, key := range []string{"status", "balance_time", "balance_points", "is_permanent", "is_unlimited_points"} {
		if _, ok := updates[key]; ok {
			return true
		}
	}
	return false
}

func agentPortalStatusShouldRevokeSessions(status string) bool {
	switch status {
	case models.UserStatusBanned, models.UserStatusFrozen, models.UserStatusHidden, models.UserStatusExpired:
		return true
	default:
		return false
	}
}

func agentPortalUserExpiredCondition() string {
	return "(apps.billing_mode = 'points' AND license_users.is_unlimited_points = FALSE AND license_users.balance_points <= 0) OR (apps.billing_mode <> 'points' AND license_users.is_permanent = FALSE AND license_users.balance_time <= 0)"
}

func applyAgentPortalUserStatusFilter(query *gorm.DB, status string) *gorm.DB {
	if status == "" || status == "all" {
		return query.Where("license_users.status != ?", models.UserStatusHidden)
	}

	switch status {
	case models.UserStatusActive:
		return query.
			Joins("JOIN apps ON apps.app_id = license_users.app_id").
			Where("license_users.status = ? AND NOT ("+agentPortalUserExpiredCondition()+")", models.UserStatusActive)
	case models.UserStatusExpired:
		return query.
			Joins("JOIN apps ON apps.app_id = license_users.app_id").
			Where("license_users.status = ? OR (license_users.status = ? AND ("+agentPortalUserExpiredCondition()+"))", models.UserStatusExpired, models.UserStatusActive)
	default:
		return query.Where("license_users.status = ?", status)
	}
}
