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

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const licenseUserStatusCondition = "user_id = ? AND status = ?"

var (
	ErrLicenseUserManagementUsernameExists = errors.New("license user management username exists")
	ErrLicenseUserManagementBatchEmpty     = errors.New("license user management batch is empty")
	ErrLicenseUserManagementBatchTooLarge  = errors.New("license user management batch is too large")
	ErrLicenseUserManagementTrialValues    = errors.New("trial time or points must be greater than zero")
	ErrLicenseUserManagementNotFrozen      = errors.New("license user is not frozen")
	ErrLicenseUserManagementNotSuspendable = errors.New("license user cannot be suspended from the current state")
	licenseUserEmailPattern                = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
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

	if err := s.db.Model(&models.LicenseUser{}).
		Where(serviceUserIDsScope, userIDs).
		Update("status", models.UserStatusExpired).Error; err != nil {
		return err
	}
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

// GetLicenseUser 获取单个终端用户。
func (s *LicenseUserManagementService) GetLicenseUser(id string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where(serviceUserIDScope, id).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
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
	return &updated, nil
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
	return newStatus, nil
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
