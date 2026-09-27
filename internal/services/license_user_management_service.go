/******************************************************************************
 *  File: internal/services/license_user_management_service.go
 *  Description: Business service for license / user / service, providing LicenseUserFilters and related types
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
	"regexp"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const licenseUserStatusCondition = "user_id = ? AND status = ?"

var (
	ErrLicenseUserManagementUnknownAction   = errors.New("license user management unknown action")
	ErrLicenseUserManagementUsernameExists  = errors.New("license user management username exists")
	ErrLicenseUserManagementBatchEmpty      = errors.New("license user management batch is empty")
	ErrLicenseUserManagementBatchTooLarge   = errors.New("license user management batch is too large")
	ErrLicenseUserManagementBatchValue      = errors.New("license user management batch value must not be negative")
	ErrLicenseUserManagementNoEligibleUsers = errors.New("license user management no eligible users")
	ErrLicenseUserManagementTrialValues     = errors.New("trial time or points must be greater than zero")
	ErrLicenseUserManagementNotFrozen       = errors.New("license user is not frozen")
	ErrLicenseUserManagementNotSuspendable  = errors.New("license user cannot be suspended from the current state")
	ErrLicenseUserManagementDeviceNotBound  = errors.New("license user has no bound device")
	licenseUserEmailPattern                 = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

// MaxLicenseUserBatchCreateCount caps one atomic user-creation request.
const MaxLicenseUserBatchCreateCount = 100

// ValidateLicenseUserEmail keeps the optional email contract shared by the
// REST and MCP user-creation paths.
func ValidateLicenseUserEmail(email string) error {
	if email == "" {
		return nil
	}
	if !licenseUserEmailPattern.MatchString(email) {
		return errors.New("邮箱格式不正确")
	}
	if len(email) > 128 {
		return errors.New("邮箱长度不能超过128位")
	}
	if strings.Contains(email, "..") || email[0] == '.' || email[len(email)-1] == '.' {
		return errors.New("邮箱格式不正确")
	}
	return nil
}

// LicenseUserFilters 是管理后台终端用户列表过滤条件。
type LicenseUserFilters struct {
	Status  string
	Keyword string
}

// LicenseUserListResult 是管理后台终端用户列表查询结果。
type LicenseUserListResult struct {
	Total int64
	Items []models.LicenseUser
}

// LicenseUserSessionNetwork 是用户当前最新会话的网络信息。
// 它只用于管理后台展示，不改变用户的最后登录字段。
type LicenseUserSessionNetwork struct {
	IP string
}

// LicenseUserStats 是管理后台终端用户统计结果。
type LicenseUserStats struct {
	Total   int64
	Active  int64
	Expired int64
	Banned  int64
	Hidden  int64
	Online  int64
}

// LicenseUserManagementService 管理管理后台终端用户 DB 访问。
type LicenseUserManagementService struct {
	db *gorm.DB
}

// NewLicenseUserManagementService 创建管理后台终端用户服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewLicenseUserManagementService(db ...*gorm.DB) *LicenseUserManagementService {
	selectedDB := selectServiceDB(db...)
	return &LicenseUserManagementService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *LicenseUserManagementService) WithContext(ctx context.Context) *LicenseUserManagementService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// ListOwnerAppIDs 查询管理员名下应用 ID。
func (s *LicenseUserManagementService) ListOwnerAppIDs(userID string) ([]string, error) {
	var appIDs []string
	err := s.db.Model(&models.App{}).Where(serviceUserIDScope, userID).Pluck("app_id", &appIDs).Error
	return appIDs, err
}

// SyncExhaustedLicenseUsers 将余额耗尽的 active 用户同步为 expired。
func (s *LicenseUserManagementService) SyncExhaustedLicenseUsers(appIDs []string) error {
	if len(appIDs) == 0 {
		return nil
	}

	var userIDs []string
	if err := s.db.Model(&models.LicenseUser{}).
		Joins(serviceJoinLicenseUsersApps).
		Where("license_users.app_id IN ? AND license_users.status = ? AND ("+licenseUserManagementEffectiveExpiredCondition()+")", appIDs, models.UserStatusActive).
		Pluck("license_users.user_id", &userIDs).Error; err != nil {
		return err
	}
	if len(userIDs) == 0 {
		return nil
	}

	affectedUsers, err := s.sessionAuthCacheUsersByIDs(userIDs)
	if err != nil {
		return err
	}
	if err := s.db.Model(&models.LicenseUser{}).
		Where(serviceUserIDsScope, userIDs).
		Update("status", models.UserStatusExpired).Error; err != nil {
		return err
	}
	invalidateSessionAuthUserCaches(affectedUsers)
	return nil
}

// ApplyEffectiveStatuses 按应用计费模式把列表中的余额耗尽 active 用户映射为 expired。
func (s *LicenseUserManagementService) ApplyEffectiveStatuses(users []models.LicenseUser) error {
	if len(users) == 0 {
		return nil
	}

	appIDSet := make(map[string]struct{})
	for _, user := range users {
		if user.AppID != "" {
			appIDSet[user.AppID] = struct{}{}
		}
	}
	if len(appIDSet) == 0 {
		return nil
	}

	appIDs := make([]string, 0, len(appIDSet))
	for appID := range appIDSet {
		appIDs = append(appIDs, appID)
	}

	type appBillingMode struct {
		AppID       string
		BillingMode string
	}
	var billingRows []appBillingMode
	if err := s.db.Model(&models.App{}).
		Select("app_id, billing_mode").
		Where("app_id IN ?", appIDs).
		Scan(&billingRows).Error; err != nil {
		return err
	}

	billingModeMap := make(map[string]string, len(billingRows))
	for _, row := range billingRows {
		billingModeMap[row.AppID] = row.BillingMode
	}

	for i := range users {
		users[i].Status = licenseUserManagementEffectiveStatus(users[i], billingModeMap[users[i].AppID])
	}
	return nil
}

// EffectiveStatusForApp 按用户所属应用计费模式返回有效状态。
func (s *LicenseUserManagementService) EffectiveStatusForApp(user models.LicenseUser) (string, error) {
	var app models.App
	if err := s.db.Select("billing_mode").Where(serviceAppIDScope, user.AppID).First(&app).Error; err != nil {
		return user.Status, err
	}
	return licenseUserManagementEffectiveStatus(user, app.BillingMode), nil
}

// ListLicenseUsers 获取管理后台终端用户列表。
func (s *LicenseUserManagementService) ListLicenseUsers(appIDs []string, filters LicenseUserFilters, page, pageSize int) (*LicenseUserListResult, error) {
	if len(appIDs) == 0 {
		return &LicenseUserListResult{Items: []models.LicenseUser{}}, nil
	}
	page, pageSize = normalizeServicePagination(page, pageSize)

	query := s.db.Model(&models.LicenseUser{}).Where("license_users.app_id IN ?", appIDs)
	query = applyLicenseUserManagementStatusFilter(query, filters.Status)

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
	if err := query.Order("license_users.created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&users).Error; err != nil {
		return nil, err
	}

	if err := s.ApplyEffectiveStatuses(users); err != nil {
		return nil, err
	}

	return &LicenseUserListResult{Total: total, Items: users}, nil
}

type sessionNetworkRow struct {
	SessionID string
	UserID    string
	AppID     string
	IP        string
}

// LatestSessionNetworks 批量获取每个用户最新会话的网络信息。
// 排序与会话监控一致：最后心跳时间优先，session_id 作为稳定的并列排序键。
func (s *LicenseUserManagementService) LatestSessionNetworks(users []models.LicenseUser) (map[string]LicenseUserSessionNetwork, error) {
	result := make(map[string]LicenseUserSessionNetwork)
	if len(users) == 0 {
		return result, nil
	}
	userIDs, appIDs, requestedApps := collectSessionNetworkRequests(users)
	if len(userIDs) == 0 || len(appIDs) == 0 {
		return result, nil
	}
	rows, err := s.latestSessionNetworkRows(userIDs, appIDs)
	if err != nil {
		return nil, err
	}
	return selectLatestSessionNetworks(rows, requestedApps), nil
}

func collectSessionNetworkRequests(users []models.LicenseUser) ([]string, []string, map[string]map[string]struct{}) {
	userIDs := make([]string, 0, len(users))
	appIDs := make([]string, 0, len(users))
	requestedApps := make(map[string]map[string]struct{}, len(users))
	appKeySet := make(map[string]struct{}, len(users))
	for _, user := range users {
		if _, exists := requestedApps[user.UserID]; !exists {
			requestedApps[user.UserID] = make(map[string]struct{})
		}
		requestedApps[user.UserID][user.AppID] = struct{}{}
		if user.UserID != "" {
			userIDs = append(userIDs, user.UserID)
		}
		if user.AppID != "" {
			if _, exists := appKeySet[user.AppID]; !exists {
				appKeySet[user.AppID] = struct{}{}
				appIDs = append(appIDs, user.AppID)
			}
		}
	}
	return userIDs, appIDs, requestedApps
}

func (s *LicenseUserManagementService) latestSessionNetworkRows(userIDs, appIDs []string) ([]sessionNetworkRow, error) {
	var rows []sessionNetworkRow
	ranked := s.db.Model(&models.Session{}).
		Select("session_id, user_id, app_id, ip, ROW_NUMBER() OVER (PARTITION BY user_id, app_id ORDER BY last_heartbeat_at DESC, session_id DESC) AS session_rank").
		Where("user_id IN ? AND app_id IN ?", userIDs, appIDs)
	if err := s.db.Table("(?) AS ranked_sessions", ranked).
		Where("session_rank = ?", 1).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func selectLatestSessionNetworks(rows []sessionNetworkRow, requestedApps map[string]map[string]struct{}) map[string]LicenseUserSessionNetwork {
	result := make(map[string]LicenseUserSessionNetwork)
	for _, row := range rows {
		appsForUser, requested := requestedApps[row.UserID]
		if !requested {
			continue
		}
		if _, requestedApp := appsForUser[row.AppID]; !requestedApp {
			continue
		}
		if _, alreadySelected := result[row.UserID]; alreadySelected {
			continue
		}
		result[row.UserID] = LicenseUserSessionNetwork{IP: row.IP}
	}
	return result
}

// GetLicenseUserStats 获取管理后台终端用户统计。
func (s *LicenseUserManagementService) GetLicenseUserStats(appIDs []string, now time.Time) (*LicenseUserStats, error) {
	stats := &LicenseUserStats{}
	if len(appIDs) == 0 {
		return stats, nil
	}

	if err := s.db.Model(&models.LicenseUser{}).
		Select(`
			COALESCE(SUM(CASE WHEN status != ? THEN 1 ELSE 0 END), 0) AS total,
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS banned,
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS hidden`,
			models.UserStatusHidden, models.UserStatusBanned, models.UserStatusHidden).
		Where("app_id IN ?", appIDs).
		Scan(stats).Error; err != nil {
		return nil, err
	}

	type effectiveStatusStats struct {
		Active  int64
		Expired int64
	}
	var effective effectiveStatusStats
	if err := s.db.Model(&models.LicenseUser{}).
		Joins(serviceJoinLicenseUsersApps).
		Select(`
			COALESCE(SUM(CASE WHEN license_users.status = ? AND NOT (`+licenseUserManagementEffectiveExpiredCondition()+`) THEN 1 ELSE 0 END), 0) AS active,
			COALESCE(SUM(CASE WHEN license_users.status = ? OR (license_users.status = ? AND (`+licenseUserManagementEffectiveExpiredCondition()+`)) THEN 1 ELSE 0 END), 0) AS expired`,
			models.UserStatusActive, models.UserStatusExpired, models.UserStatusActive).
		Where("license_users.app_id IN ?", appIDs).
		Scan(&effective).Error; err != nil {
		return nil, err
	}
	stats.Active = effective.Active
	stats.Expired = effective.Expired

	cutoff := now.Add(-120 * time.Second)
	if err := s.db.Model(&models.Session{}).
		Where("app_id IN ? AND status = ? AND last_heartbeat_at > ?", appIDs, models.SessionStatusOnline, cutoff).
		Count(&stats.Online).Error; err != nil {
		return nil, err
	}

	return stats, nil
}

// GetLicenseUser 获取单个终端用户。
func (s *LicenseUserManagementService) GetLicenseUser(id string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where(serviceUserIDScope, id).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// UsernameExists 检查同应用用户名是否已存在。
func (s *LicenseUserManagementService) UsernameExists(appID, username string) (bool, error) {
	var count int64
	if err := s.db.Model(&models.LicenseUser{}).
		Where("app_id = ? AND username = ?", appID, username).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// CreateLicenseUser 创建终端用户。
func (s *LicenseUserManagementService) CreateLicenseUser(user *models.LicenseUser) error {
	if err := s.db.Create(user).Error; err != nil {
		if isLicenseUserManagementDuplicateError(err) {
			return ErrLicenseUserManagementUsernameExists
		}
		return err
	}
	return nil
}

// CreateLicenseUsers creates all users in one transaction. A conflict or
// storage failure rolls back the complete batch so callers never observe a
// partially-created request.
func (s *LicenseUserManagementService) CreateLicenseUsers(users []models.LicenseUser) ([]models.LicenseUser, error) {
	if len(users) == 0 {
		return nil, ErrLicenseUserManagementBatchEmpty
	}
	if len(users) > MaxLicenseUserBatchCreateCount {
		return nil, ErrLicenseUserManagementBatchTooLarge
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		for i := range users {
			if err := tx.Create(&users[i]).Error; err != nil {
				if isLicenseUserManagementDuplicateError(err) {
					return ErrLicenseUserManagementUsernameExists
				}
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return users, nil
}

// CreateLicenseUsersForOwner revalidates every application while holding the
// same transaction used for the inserts, preventing an ownership TOCTOU.
func (s *LicenseUserManagementService) CreateLicenseUsersForOwner(ownerID string, users []models.LicenseUser) ([]models.LicenseUser, error) {
	if len(users) == 0 {
		return nil, ErrLicenseUserManagementBatchEmpty
	}
	if len(users) > MaxLicenseUserBatchCreateCount {
		return nil, ErrLicenseUserManagementBatchTooLarge
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return createLicenseUsersForOwnerTx(tx, ownerID, users)
	}); err != nil {
		return nil, err
	}
	return users, nil
}

// createLicenseUsersForOwnerTx 在持有 app 行锁的事务内重验归属并批量创建用户，防止所有权 TOCTOU。
func createLicenseUsersForOwnerTx(tx *gorm.DB, ownerID string, users []models.LicenseUser) error {
	appIDs := uniqueLicenseUserAppIDs(users)
	var count int64
	if err := tx.Model(&models.App{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND app_id IN ?", ownerID, appIDs).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(appIDs)) {
		return ErrLicenseUserManagementForbidden
	}
	for i := range users {
		if err := tx.Create(&users[i]).Error; err != nil {
			if isLicenseUserManagementDuplicateError(err) {
				return ErrLicenseUserManagementUsernameExists
			}
			return err
		}
	}
	return nil
}

var ErrLicenseUserManagementForbidden = errors.New("license user application is not owned by current administrator")

func uniqueLicenseUserAppIDs(users []models.LicenseUser) []string {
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

func isLicenseUserManagementDuplicateError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "unique constraint failed") ||
		strings.Contains(errText, "duplicate") ||
		strings.Contains(errText, "duplicated")
}

// UpdateLicenseUser 更新终端用户并重新加载。
func (s *LicenseUserManagementService) UpdateLicenseUser(user *models.LicenseUser, updates map[string]interface{}) (*models.LicenseUser, error) {
	oldUsername := user.Username
	if len(updates) > 0 {
		if err := s.db.Model(user).Updates(updates).Error; err != nil {
			return nil, err
		}
	}
	updatedUser, err := s.GetLicenseUser(user.UserID)
	if err != nil {
		return nil, err
	}
	if licenseUserUpdatesAffectRuntimeAuth(updates) {
		invalidateSessionAuthUserCache(updatedUser.AppID, updatedUser.UserID)
	}
	invalidateClientQueryAccountCache(updatedUser.AppID, oldUsername)
	invalidateClientQueryAccountCache(updatedUser.AppID, updatedUser.Username)
	if status, ok := updates["status"].(string); ok && licenseUserStatusShouldRevokeSessions(status) {
		if err := s.revokeUserSessions([]string{updatedUser.UserID}); err != nil {
			return nil, err
		}
	}
	return updatedUser, nil
}

// GrantTrial adds administrator-issued trial entitlements and records the
// mutation in the balance ledger atomically.
func (s *LicenseUserManagementService) GrantTrial(user *models.LicenseUser, timeValue, pointsValue int, operatorID, reason string) (*models.LicenseUser, error) {
	if user == nil || timeValue < 0 || pointsValue < 0 || (timeValue == 0 && pointsValue == 0) {
		return nil, ErrLicenseUserManagementTrialValues
	}

	var updated models.LicenseUser
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var current models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(serviceUserIDScope, user.UserID).First(&current).Error; err != nil {
			return err
		}
		beforeTime, beforePoints := current.BalanceTime, current.BalancePoints
		afterTime, timeOverflow := addIntWithoutOverflow(beforeTime, timeValue)
		afterPoints, pointsOverflow := addIntWithoutOverflow(beforePoints, pointsValue)
		if timeOverflow || pointsOverflow {
			return ErrLicenseUserManagementTrialValues
		}
		updates := map[string]interface{}{
			"balance_time":   afterTime,
			"balance_points": afterPoints,
			"trial_used":     true,
		}
		if current.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
		}
		if err := tx.Model(&models.LicenseUser{}).Where(serviceUserIDScope, current.UserID).Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Where(serviceUserIDScope, current.UserID).First(&updated).Error; err != nil {
			return err
		}
		return tx.Create(&models.BalanceLog{
			AppID:         current.AppID,
			LicenseUserID: current.UserID,
			Username:      current.Username,
			Type:          models.BalanceLogTypeAdmin,
			TimeChange:    timeValue,
			PointsChange:  pointsValue,
			BeforeTime:    beforeTime,
			BeforePoints:  beforePoints,
			AfterTime:     updated.BalanceTime,
			AfterPoints:   updated.BalancePoints,
			RelatedType:   "trial",
			RelatedID:     current.UserID,
			Remark:        strings.TrimSpace(reason),
			UserID:        operatorID,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	invalidateSessionAuthUserCache(updated.AppID, updated.UserID)
	invalidateClientQueryAccountCache(updated.AppID, updated.Username)
	return &updated, nil
}

// DeleteLicenseUser 删除终端用户及关联会话 / 云存储。
func (s *LicenseUserManagementService) DeleteLicenseUser(user *models.LicenseUser) error {
	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockLicenseUsersBeforeSessionMutation(tx, serviceUserIDScope, user.UserID); err != nil {
			return err
		}
		if err := tx.Model(&models.Session{}).
			Where(serviceUserIDScope, user.UserID).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		if err := tx.Where(serviceUserIDScope, user.UserID).Delete(&models.Session{}).Error; err != nil {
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

// CountOwnedLicenseUsers 统计指定用户 ID 中属于指定应用集合的数量。
func (s *LicenseUserManagementService) CountOwnedLicenseUsers(userIDs, appIDs []string) (int64, error) {
	var count int64
	if len(userIDs) == 0 || len(appIDs) == 0 {
		return 0, nil
	}
	err := s.db.Model(&models.LicenseUser{}).
		Where("user_id IN ? AND app_id IN ?", userIDs, appIDs).
		Count(&count).Error
	return count, err
}

// BatchUpdateLicenseUsers 批量操作终端用户。
func (s *LicenseUserManagementService) BatchUpdateLicenseUsers(userIDs []string, action string, value int) error {
	_, err := s.BatchUpdateLicenseUsersWithCount(userIDs, action, value)
	return err
}

// BatchUpdateLicenseUsersWithCount 批量操作终端用户并返回实际受影响数量。
func (s *LicenseUserManagementService) BatchUpdateLicenseUsersWithCount(userIDs []string, action string, value int) (int, error) {
	affectedUsers, err := s.sessionAuthCacheUsersByIDs(userIDs)
	if err != nil {
		return 0, err
	}
	if isLicenseUserEntitlementAction(action) && value < 0 {
		return 0, ErrLicenseUserManagementBatchValue
	}
	updatedCount, sessionTokens, err := s.applyBatchLicenseUserAction(userIDs, action, value)
	if err != nil {
		return 0, err
	}
	invalidateSessionAuthUserCaches(affectedUsers)
	invalidateClientQueryAccountCaches(affectedUsers)
	if len(sessionTokens) > 0 {
		deleteSessionTokenCaches(sessionTokens)
	}
	return updatedCount, nil
}

func isLicenseUserEntitlementAction(action string) bool {
	switch action {
	case "add_time", "add_points", "deduct_time", "deduct_points":
		return true
	default:
		return false
	}
}

func (s *LicenseUserManagementService) applyBatchLicenseUserAction(userIDs []string, action string, value int) (int, []string, error) {
	switch action {
	case "ban":
		sessionTokens, err := s.batchUpdateStatusAndRevokeSessions(userIDs, models.UserStatusBanned)
		return len(userIDs), sessionTokens, err
	case "unban":
		return len(userIDs), nil, s.batchUpdateStatus(userIDs, models.UserStatusActive)
	case "set_expired":
		sessionTokens, err := s.batchUpdateStatusAndRevokeSessions(userIDs, models.UserStatusExpired)
		return len(userIDs), sessionTokens, err
	case "hide":
		sessionTokens, err := s.batchUpdateStatusAndRevokeSessions(userIDs, models.UserStatusHidden)
		return len(userIDs), sessionTokens, err
	case "unhide":
		return len(userIDs), nil, s.batchUpdateStatus(userIDs, models.UserStatusActive)
	case "delete":
		return len(userIDs), nil, s.batchDeleteUsers(userIDs)
	case "add_time", "add_points", "deduct_time", "deduct_points":
		updatedCount, err := s.updateBatchLicenseUserEntitlement(userIDs, action, value)
		return updatedCount, nil, err
	case "freeze":
		sessionTokens, err := s.batchUpdateStatusAndRevokeSessions(userIDs, models.UserStatusFrozen)
		return len(userIDs), sessionTokens, err
	case "unfreeze":
		return len(userIDs), nil, s.batchUpdateStatus(userIDs, models.UserStatusActive)
	default:
		return 0, nil, ErrLicenseUserManagementUnknownAction
	}
}

func (s *LicenseUserManagementService) updateBatchLicenseUserEntitlement(userIDs []string, action string, value int) (int, error) {
	query := s.db.Model(&models.LicenseUser{}).Where(serviceUserIDsScope, userIDs)
	var result *gorm.DB
	switch action {
	case "add_time":
		result = query.Where("is_unlimited_points = ?", false).
			Update("balance_time", gorm.Expr("balance_time + ?", value))
	case "add_points":
		result = query.Update("balance_points", gorm.Expr("balance_points + ?", value))
	case "deduct_time":
		result = query.Update("balance_time", gorm.Expr("CASE WHEN balance_time >= ? THEN balance_time - ? ELSE 0 END", value, value))
	case "deduct_points":
		result = query.Update("balance_points", gorm.Expr("CASE WHEN balance_points >= ? THEN balance_points - ? ELSE 0 END", value, value))
	default:
		return 0, ErrLicenseUserManagementUnknownAction
	}
	if result.Error != nil {
		return 0, result.Error
	}
	if action == "add_time" && result.RowsAffected == 0 {
		return 0, ErrLicenseUserManagementNoEligibleUsers
	}
	return int(result.RowsAffected), nil
}

// AdminUnbindDevice 管理员解绑终端用户设备。
func (s *LicenseUserManagementService) AdminUnbindDevice(user *models.LicenseUser, now time.Time) error {
	if user == nil || user.UserID == "" {
		return gorm.ErrInvalidData
	}
	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var current models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(serviceUserIDScope, user.UserID).First(&current).Error; err != nil {
			return err
		}
		if strings.TrimSpace(current.DeviceID) == "" {
			return ErrLicenseUserManagementDeviceNotBound
		}
		if err := tx.Model(&models.LicenseUser{}).Where(serviceUserIDScope, current.UserID).Updates(map[string]interface{}{
			"device_id":          "",
			"admin_unbind_count": gorm.Expr("admin_unbind_count + 1"),
			"last_unbind_at":     now,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND status = ?", current.AppID, current.UserID, models.SessionStatusOnline).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		return tx.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND status = ?", current.AppID, current.UserID, models.SessionStatusOnline).
			Update("status", models.SessionStatusOffline).Error
	}); err != nil {
		return err
	}
	user.DeviceID = ""
	user.AdminUnbindCount++
	user.LastUnbindAt = &now
	deleteSessionTokenCaches(sessionTokens)
	invalidateSessionAuthUserCache(user.AppID, user.UserID)
	return nil
}

// AdminResetPassword 管理员重置终端用户密码并下线会话。
func (s *LicenseUserManagementService) AdminResetPassword(user *models.LicenseUser, passwordHash string) error {
	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(user).Updates(map[string]interface{}{
			"password_hash":          passwordHash,
			"pending_verify_code":    "",
			"pending_verify_expires": nil,
			"reset_fail_count":       0,
			"reset_locked_until":     nil,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Session{}).
			Where(serviceAppUserScope, user.AppID, user.UserID).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		return tx.Model(&models.Session{}).
			Where(serviceAppUserScope, user.AppID, user.UserID).
			Update("status", models.SessionStatusOffline).Error
	}); err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	refreshSessionAuthUserCache(s.db, user.AppID, user.UserID)
	return nil
}

// SaveManualResetCode 保存人工重置码。
func (s *LicenseUserManagementService) SaveManualResetCode(user *models.LicenseUser, code string, expiresAt time.Time) error {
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

// FreezeLicenseUser 冻结终端用户并下线会话。
func (s *LicenseUserManagementService) FreezeLicenseUser(user *models.LicenseUser) error {
	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(user).Update("status", models.UserStatusFrozen).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Session{}).
			Where(serviceAppUserScope, user.AppID, user.UserID).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		return tx.Model(&models.Session{}).
			Where(serviceAppUserScope, user.AppID, user.UserID).
			Update("status", models.SessionStatusOffline).Error
	}); err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	invalidateSessionAuthUserCache(user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return nil
}

// SuspendLicenseUser globally suspends an active or expired license user.
// The row lock and status predicate prevent a stale MCP lookup from changing a
// user whose state changed concurrently.
func (s *LicenseUserManagementService) SuspendLicenseUser(user *models.LicenseUser) error {
	if user == nil || user.UserID == "" {
		return gorm.ErrRecordNotFound
	}
	var sessionTokens []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var current models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(serviceUserIDScope, user.UserID).First(&current).Error; err != nil {
			return err
		}
		if current.Status != models.UserStatusActive && current.Status != models.UserStatusExpired {
			return ErrLicenseUserManagementNotSuspendable
		}
		if err := tx.Model(&models.Session{}).
			Where(licenseUserStatusCondition, current.UserID, models.SessionStatusOnline).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		result := tx.Model(&models.LicenseUser{}).
			Where("user_id = ? AND status IN ?", current.UserID, []string{models.UserStatusActive, models.UserStatusExpired}).
			Update("status", models.UserStatusFrozen)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrLicenseUserManagementNotSuspendable
		}
		return tx.Model(&models.Session{}).
			Where(licenseUserStatusCondition, current.UserID, models.SessionStatusOnline).
			Update("status", models.SessionStatusOffline).Error
	})
	if err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	invalidateSessionAuthUserCache(user.AppID, user.UserID)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	return nil
}

// UnfreezeLicenseUser 解冻终端用户，并按余额决定 active / expired。
func (s *LicenseUserManagementService) UnfreezeLicenseUser(user *models.LicenseUser) (string, error) {
	if user == nil || user.UserID == "" {
		return "", gorm.ErrRecordNotFound
	}
	var updated models.LicenseUser
	var newStatus string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var current models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(serviceUserIDScope, user.UserID).First(&current).Error; err != nil {
			return err
		}
		if current.Status != models.UserStatusFrozen {
			return ErrLicenseUserManagementNotFrozen
		}
		var app models.App
		if err := tx.Select("billing_mode").Where(serviceAppIDScope, current.AppID).First(&app).Error; err != nil {
			return err
		}
		statusUser := current
		statusUser.Status = models.UserStatusActive
		newStatus = licenseUserManagementEffectiveStatus(statusUser, app.BillingMode)
		result := tx.Model(&models.LicenseUser{}).
			Where(licenseUserStatusCondition, current.UserID, models.UserStatusFrozen).
			Update("status", newStatus)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrLicenseUserManagementNotFrozen
		}
		return tx.Where(serviceUserIDScope, current.UserID).First(&updated).Error
	})
	if err != nil {
		return "", err
	}
	refreshSessionAuthUserCache(s.db, updated.AppID, updated.UserID)
	invalidateClientQueryAccountCache(updated.AppID, updated.Username)
	return newStatus, nil
}

// AddUnbindQuota 增加终端用户换绑配额。
func (s *LicenseUserManagementService) AddUnbindQuota(user *models.LicenseUser, quota int) (int, error) {
	newQuota := user.UnbindQuota + quota
	if err := s.db.Model(user).Update("unbind_quota", newQuota).Error; err != nil {
		return 0, err
	}
	return newQuota, nil
}

func (s *LicenseUserManagementService) batchUpdateStatus(userIDs []string, status string) error {
	return s.db.Model(&models.LicenseUser{}).Where(serviceUserIDsScope, userIDs).Update("status", status).Error
}

func (s *LicenseUserManagementService) batchUpdateStatusAndRevokeSessions(userIDs []string, status string) ([]string, error) {
	var sessionTokens []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockLicenseUsersBeforeSessionMutation(tx, serviceUserIDsScope, userIDs); err != nil {
			return err
		}
		if err := tx.Model(&models.LicenseUser{}).
			Where(serviceUserIDsScope, userIDs).
			Update("status", status).Error; err != nil {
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

func (s *LicenseUserManagementService) batchDeleteUsers(userIDs []string) error {
	var sessionTokens []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockLicenseUsersBeforeSessionMutation(tx, serviceUserIDsScope, userIDs); err != nil {
			return err
		}
		if err := tx.Model(&models.Session{}).
			Where(serviceUserIDsScope, userIDs).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		if err := tx.Where(serviceUserIDsScope, userIDs).Delete(&models.Session{}).Error; err != nil {
			return err
		}
		if err := tx.Where("license_user_id IN ?", userIDs).Delete(&models.UserStorage{}).Error; err != nil {
			return err
		}
		return tx.Where(serviceUserIDsScope, userIDs).Delete(&models.LicenseUser{}).Error
	})
	if err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	return nil
}

func (s *LicenseUserManagementService) sessionAuthCacheUsersByIDs(userIDs []string) ([]models.LicenseUser, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	var users []models.LicenseUser
	if err := s.db.Select("user_id", "app_id", "username").Where(serviceUserIDsScope, userIDs).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (s *LicenseUserManagementService) revokeUserSessions(userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Session{}).
			Where("user_id IN ? AND status = ?", userIDs, models.SessionStatusOnline).
			Pluck("session_token", &sessionTokens).Error; err != nil {
			return err
		}
		return tx.Model(&models.Session{}).
			Where("user_id IN ? AND status = ?", userIDs, models.SessionStatusOnline).
			Update("status", models.SessionStatusOffline).Error
	}); err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	return nil
}

func licenseUserUpdatesAffectRuntimeAuth(updates map[string]interface{}) bool {
	for _, key := range []string{"status", "balance_time", "balance_points", "is_permanent", "is_unlimited_points"} {
		if _, ok := updates[key]; ok {
			return true
		}
	}
	return false
}

func licenseUserStatusShouldRevokeSessions(status string) bool {
	switch status {
	case models.UserStatusBanned, models.UserStatusFrozen, models.UserStatusHidden, models.UserStatusExpired:
		return true
	default:
		return false
	}
}

func licenseUserManagementExpiredByBillingMode(user models.LicenseUser, billingMode string) bool {
	if user.Status == models.UserStatusExpired &&
		(billingMode != "points" || !user.IsUnlimitedPoints) &&
		(billingMode == "points" || !user.IsPermanent) {
		return true
	}
	if user.Status != models.UserStatusActive {
		return false
	}
	if billingMode == "points" {
		return !user.IsUnlimitedPoints && user.BalancePoints <= 0
	}
	return !user.IsPermanent && user.BalanceTime <= 0
}

func licenseUserManagementEffectiveStatus(user models.LicenseUser, billingMode string) string {
	if licenseUserManagementExpiredByBillingMode(user, billingMode) {
		return models.UserStatusExpired
	}
	return user.Status
}

func licenseUserManagementEffectiveExpiredCondition() string {
	return "(apps.billing_mode = 'points' AND license_users.is_unlimited_points = FALSE AND license_users.balance_points <= 0) OR (apps.billing_mode <> 'points' AND license_users.is_permanent = FALSE AND license_users.balance_time <= 0)"
}

func applyLicenseUserManagementStatusFilter(query *gorm.DB, status string) *gorm.DB {
	if status == "" || status == "all" {
		return query.Where("license_users.status != ?", models.UserStatusHidden)
	}

	switch status {
	case models.UserStatusActive:
		return query.
			Joins(serviceJoinLicenseUsersApps).
			Where("license_users.status = ? AND NOT ("+licenseUserManagementEffectiveExpiredCondition()+")", models.UserStatusActive)
	case models.UserStatusExpired:
		return query.
			Joins(serviceJoinLicenseUsersApps).
			Where("license_users.status = ? OR (license_users.status = ? AND ("+licenseUserManagementEffectiveExpiredCondition()+"))", models.UserStatusExpired, models.UserStatusActive)
	default:
		return query.Where("license_users.status = ?", status)
	}
}
