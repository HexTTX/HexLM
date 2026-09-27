/******************************************************************************
 *  File: internal/services/session_service.go
 *  Description: Business service for session / service, providing SessionAuthFailure and related types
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
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrSessionInsufficientBalance  = errors.New("insufficient balance")
	ErrSessionUnbindQuotaExhausted = errors.New("unbind quota exhausted")
)

// sessionUserAppPredicate 是会话归属到用户与应用的公共 SQL 谓词。
const sessionUserAppPredicate = "user_id = ? AND app_id = ?"

const (
	sessionUserIDCondition      = serviceUserIDScope
)

// SessionService 会话服务
type SessionService struct {
	db *gorm.DB
}

// NewSessionService 创建会话服务实例。允许注入 DB，便于测试和后续迁移；无参时使用默认 DB。
func NewSessionService(db ...*gorm.DB) *SessionService {
	selectedDB := selectServiceDB(db...)
	return &SessionService{db: selectedDB}
}

// CreateSessionResult 创建会话结果
type CreateSessionResult struct {
	Session *models.Session
	Error   error
}

// DeductPointsResult 扣点结果
type DeductPointsResult struct {
	Deducted      int
	BalancePoints int
}

// AdminSessionFilters 管理后台会话列表筛选条件。
type AdminSessionFilters struct {
	AppID   string
	Status  string
	Keyword string
}

// AdminSessionWithUser 管理后台会话列表项。
type AdminSessionWithUser struct {
	models.Session
	Username string `json:"username"`
	Location string `json:"location"`
	Carrier  string `json:"carrier"`
}

// AdminSessionListResult 管理后台会话列表查询结果。
type AdminSessionListResult struct {
	Total int64
	Items []AdminSessionWithUser
}

// AdminSessionStats 管理后台会话统计。
type AdminSessionStats struct {
	Total     int64
	Online    int64
	Offline   int64
	PeakToday int64
}

const adminSessionOnlineWindow = 120 * time.Second

// CleanAdminOfflineSessionsResult 管理后台离线会话清理结果。
type CleanAdminOfflineSessionsResult struct {
	Deleted int64
	HasApps bool
}

// CreateSession 创建会话
func (s *SessionService) CreateSession(user *models.LicenseUser, app *models.App, c *gin.Context, deviceID, deviceInfo string) (*models.Session, error) {
	sessionID, err := kit.GenerateSessionID()
	if err != nil {
		return nil, err
	}
	sessionToken, err := s.generateSessionToken()
	if err != nil {
		return nil, err
	}

	var session *models.Session
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var lockedUser models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(sessionUserAppPredicate, user.UserID, app.AppID).
			First(&lockedUser).Error; err != nil {
			return err
		}
		if err := s.controlConcurrentSessionsWithDB(tx, &lockedUser, app, deviceID); err != nil {
			return err
		}

		// Create only after the old-session transitions are part of this transaction.
		session = &models.Session{
			SessionID:       sessionID,
			SessionToken:    sessionToken,
			UserID:          lockedUser.UserID,
			AppID:           lockedUser.AppID,
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: time.Now(),
			DeviceID:        deviceID,
			DeviceInfo:      deviceInfo,
			IP:              c.ClientIP(),
			UserAgent:       c.Request.UserAgent(),
		}
		return tx.Create(session).Error
	})
	if err != nil {
		kit.Logger.Error("创建会话失败",
			zap.String("user_id", user.UserID),
			zap.String("app_id", app.AppID),
			zap.Error(err))
		return nil, err
	}

	return session, nil
}

func (s *SessionService) controlConcurrentSessionsWithDB(db *gorm.DB, user *models.LicenseUser, app *models.App, deviceID string) error {
	onlineCutoff := sessionOnlineCutoff(app.HeartbeatInterval, time.Now())
	// 1. 如果不允许多开，踢掉该设备的旧会话
	if !app.AllowMultiInstance && deviceID != "" {
		if err := s.kickSameDeviceSessions(db, app, user, deviceID, onlineCutoff); err != nil {
			return err
		}
	}
	// 2. 检查并限制实例数（允许多开时）
	if app.AllowMultiInstance && app.MaxInstances > 0 {
		if err := s.enforceMaxInstances(db, app, user, onlineCutoff); err != nil {
			return err
		}
	}
	// 3. 检查并限制设备数（允许多机时）
	if app.AllowMultiDevice && app.MaxDevices > 0 && deviceID != "" {
		if err := s.enforceMaxDevices(db, app, user, deviceID, onlineCutoff); err != nil {
			return err
		}
	}
	// 4. 都不允许多开/多机时，踢掉所有其他会话（单点登录）
	if !app.AllowMultiInstance && !app.AllowMultiDevice {
		return s.enforceSingleSignOn(db, app, user, onlineCutoff)
	}
	return nil
}

// kickSameDeviceSessions 踢掉同一设备的旧会话（禁止多开）。
func (s *SessionService) kickSameDeviceSessions(db *gorm.DB, app *models.App, user *models.LicenseUser, deviceID string, onlineCutoff time.Time) error {
	if _, err := s.markSessionsOfflineWithDB(db, "app_id = ? AND user_id = ? AND device_id = ? AND status = ? AND last_heartbeat_at > ?",
		app.AppID, user.UserID, deviceID, models.SessionStatusOnline, onlineCutoff); err != nil {
		return fmt.Errorf("mark same-device sessions offline: %w", err)
	}
	return nil
}

// enforceMaxInstances 超出最大实例数时踢掉最旧会话。
func (s *SessionService) enforceMaxInstances(db *gorm.DB, app *models.App, user *models.LicenseUser, onlineCutoff time.Time) error {
	var currentOnlineCount int64
	if err := db.Model(&models.Session{}).
		Where(serviceSessionOnlineScope, app.AppID, user.UserID, models.SessionStatusOnline, onlineCutoff).
		Count(&currentOnlineCount).Error; err != nil {
		return fmt.Errorf("count online sessions: %w", err)
	}
	sessionsToKick := int(currentOnlineCount) - (app.MaxInstances - 1)
	if sessionsToKick > 0 {
		if err := s.kickOldestSessionsWithDB(db, app.AppID, user.UserID, sessionsToKick, onlineCutoff); err != nil {
			return fmt.Errorf("kick oldest sessions: %w", err)
		}
	}
	return nil
}

// enforceMaxDevices 超出最大设备数时踢掉最旧设备的会话。
func (s *SessionService) enforceMaxDevices(db *gorm.DB, app *models.App, user *models.LicenseUser, deviceID string, onlineCutoff time.Time) error {
	var currentDeviceCount int64
	if err := db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ? AND device_id != ? AND last_heartbeat_at > ?",
			app.AppID, user.UserID, models.SessionStatusOnline, deviceID, onlineCutoff).
		Distinct("device_id").
		Count(&currentDeviceCount).Error; err != nil {
		return fmt.Errorf("count online devices: %w", err)
	}
	if int(currentDeviceCount) >= app.MaxDevices {
		if err := s.kickOldestDeviceWithDB(db, app.AppID, user.UserID, deviceID, onlineCutoff); err != nil {
			return fmt.Errorf("kick oldest device: %w", err)
		}
	}
	return nil
}

// enforceSingleSignOn 单点登录：踢掉所有其他会话。
func (s *SessionService) enforceSingleSignOn(db *gorm.DB, app *models.App, user *models.LicenseUser, onlineCutoff time.Time) error {
	if _, err := s.markSessionsOfflineWithDB(db, "app_id = ? AND user_id = ? AND status = ? AND last_heartbeat_at > ?",
		app.AppID, user.UserID, models.SessionStatusOnline, onlineCutoff); err != nil {
		return fmt.Errorf("mark other sessions offline: %w", err)
	}
	return nil
}

func (s *SessionService) kickOldestSessionsWithDB(db *gorm.DB, appID, userID string, count int, onlineCutoff time.Time) error {
	var oldSessionIDs []string
	if err := db.Model(&models.Session{}).
		Where(serviceSessionOnlineScope, appID, userID, models.SessionStatusOnline, onlineCutoff).
		Order("last_heartbeat_at ASC").
		Limit(count).
		Pluck("session_id", &oldSessionIDs).Error; err != nil {
		return err
	}

	if len(oldSessionIDs) > 0 {
		_, err := s.markSessionsOfflineWithDB(db, "session_id IN ?", oldSessionIDs)
		return err
	}
	return nil
}

func (s *SessionService) kickOldestDeviceWithDB(db *gorm.DB, appID, userID, currentDeviceID string, onlineCutoff time.Time) error {
	var oldestDeviceID string
	if err := db.Model(&models.Session{}).
		Select("device_id").
		Where("app_id = ? AND user_id = ? AND status = ? AND device_id != ? AND last_heartbeat_at > ?",
			appID, userID, models.SessionStatusOnline, currentDeviceID, onlineCutoff).
		Order("last_heartbeat_at ASC").
		First(&oldestDeviceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}

	if oldestDeviceID != "" {
		_, err := s.markSessionsOfflineWithDB(db, "app_id = ? AND user_id = ? AND device_id = ? AND status = ? AND last_heartbeat_at > ?",
			appID, userID, oldestDeviceID, models.SessionStatusOnline, onlineCutoff)
		return err
	}
	return nil
}

// generateSessionToken 生成会话令牌
func (s *SessionService) generateSessionToken() (string, error) {
	return kit.GenerateSessionToken()
}

// KickSession 踢出会话
func (s *SessionService) KickSession(sessionID string) error {
	var session models.Session
	if err := s.db.Where(serviceSessionIDScope, sessionID).First(&session).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.Session{}).
		Where(serviceSessionIDScope, sessionID).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		return err
	}
	deleteSessionTokenCache(session.SessionToken)
	return nil
}

func deleteSessionTokenCache(token string) {
	if token == "" {
		return
	}
	core.DeleteSessionCache(token)
}

func deleteSessionTokenCaches(tokens []string) {
	for _, token := range tokens {
		deleteSessionTokenCache(token)
	}
}

func (s *SessionService) markSessionsOffline(where string, args ...interface{}) (int64, error) {
	return s.markSessionsOfflineWithDB(s.db, where, args...)
}

func (s *SessionService) markSessionsOfflineWithDB(db *gorm.DB, where string, args ...interface{}) (int64, error) {
	var tokens []string
	if err := db.Model(&models.Session{}).
		Where(where, args...).
		Pluck("session_token", &tokens).Error; err != nil {
		return 0, err
	}
	result := db.Model(&models.Session{}).
		Where(where, args...).
		Update("status", models.SessionStatusOffline)
	if result.Error != nil {
		return result.RowsAffected, result.Error
	}
	deleteSessionTokenCaches(tokens)
	return result.RowsAffected, nil
}

// KickUserSessions 踢出用户所有会话
func (s *SessionService) KickUserSessions(userID, appID string) (int64, error) {
	return s.markSessionsOffline("user_id = ? AND app_id = ? AND status = ?", userID, appID, models.SessionStatusOnline)
}

// ListAdminSessions 查询管理后台可见的会话列表。
func (s *SessionService) ListAdminSessions(userID string, filters AdminSessionFilters, page, pageSize int, now time.Time) (*AdminSessionListResult, error) {
	if now.IsZero() {
		now = time.Now()
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}

	appIDs, err := s.adminSessionAppIDs(userID, filters.AppID)
	if err != nil {
		return nil, err
	}
	if len(appIDs) == 0 {
		return &AdminSessionListResult{Items: []AdminSessionWithUser{}}, nil
	}
	return s.listAdminSessionsByUser(appIDs, filters, page, pageSize, now)
}

func (s *SessionService) listAdminSessionsByUser(appIDs []string, filters AdminSessionFilters, page, pageSize int, now time.Time) (*AdminSessionListResult, error) {
	filtered := s.adminSessionBaseQuery(appIDs)
	filtered = s.applyAdminSessionFilters(filtered, filters, now)

	distinctUsers := filtered.Session(&gorm.Session{}).
		Select("sessions.app_id, sessions.user_id").
		Group("sessions.app_id, sessions.user_id")

	var total int64
	if err := s.db.Table("(?) AS session_users", distinctUsers).Count(&total).Error; err != nil {
		return nil, err
	}

	ranked := filtered.Session(&gorm.Session{}).
		Select("sessions.*, license_users.username, ROW_NUMBER() OVER (PARTITION BY sessions.app_id, sessions.user_id ORDER BY sessions.last_heartbeat_at DESC, sessions.session_id DESC) AS session_rank")

	var items []AdminSessionWithUser
	if err := s.db.Table("(?) AS ranked_sessions", ranked).
		Where("session_rank = ?", 1).
		Order("last_heartbeat_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Scan(&items).Error; err != nil {
		return nil, err
	}
	normalizeAdminSessionStatuses(items, now)
	enrichAdminSessionLocations(items)

	return &AdminSessionListResult{Total: total, Items: items}, nil
}

// GetAdminSessionStats 统计管理后台可见的会话状态。
func (s *SessionService) GetAdminSessionStats(userID, appID string, now time.Time) (AdminSessionStats, error) {
	if now.IsZero() {
		now = time.Now()
	}

	appIDs, err := s.adminSessionAppIDs(userID, appID)
	if err != nil {
		return AdminSessionStats{}, err
	}
	if len(appIDs) == 0 {
		return AdminSessionStats{}, nil
	}

	timeout := adminSessionOnlineCutoff(now)
	baseQuery := s.adminSessionModelQuery(appIDs)

	var stats AdminSessionStats
	if err := baseQuery.Count(&stats.Total).Error; err != nil {
		return AdminSessionStats{}, err
	}
	if err := s.adminSessionModelQuery(appIDs).
		Where("sessions.status = ? AND sessions.last_heartbeat_at > ?", models.SessionStatusOnline, timeout).
		Count(&stats.Online).Error; err != nil {
		return AdminSessionStats{}, err
	}
	if err := s.adminSessionModelQuery(appIDs).
		Where("sessions.status = ? OR (sessions.status = ? AND sessions.last_heartbeat_at <= ?)", models.SessionStatusOffline, models.SessionStatusOnline, timeout).
		Count(&stats.Offline).Error; err != nil {
		return AdminSessionStats{}, err
	}
	stats.PeakToday = stats.Online

	return stats, nil
}

// FindLicenseUserByNumericID 按旧管理后台接口的数字 user_id 语义查询授权用户。
func (s *SessionService) FindLicenseUserByNumericID(id uint) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// CleanAdminOfflineSessions 清理管理后台可见应用下超过 7 天的离线会话。
func (s *SessionService) CleanAdminOfflineSessions(userID, appID string, now time.Time) (*CleanAdminOfflineSessionsResult, error) {
	if now.IsZero() {
		now = time.Now()
	}

	appIDs, err := s.adminSessionAppIDs(userID, appID)
	if err != nil {
		return nil, err
	}
	if len(appIDs) == 0 {
		return &CleanAdminOfflineSessionsResult{HasApps: false}, nil
	}

	expireTime := now.AddDate(0, 0, -7)
	result := s.db.Where("app_id IN ? AND status = ? AND last_heartbeat_at < ?",
		appIDs, models.SessionStatusOffline, expireTime).
		Delete(&models.Session{})
	if result.Error != nil {
		return nil, result.Error
	}

	return &CleanAdminOfflineSessionsResult{Deleted: result.RowsAffected, HasApps: true}, nil
}

func sessionOnlineCutoff(heartbeatInterval int, now time.Time) time.Time {
	if heartbeatInterval <= 0 {
		heartbeatInterval = 60
	}
	return now.Add(-time.Duration(heartbeatInterval*2) * time.Second)
}

// GetSessionByID 根据ID获取会话
func (s *SessionService) GetSessionByID(sessionID string) (*models.Session, error) {
	var session models.Session
	if err := s.db.Where(serviceSessionIDScope, sessionID).First(&session).Error; err != nil {
		return nil, err
	}
	return &session, nil
}

// DeductPoints 扣除用户点数。
func (s *SessionService) DeductPoints(user *models.LicenseUser, points int) (*DeductPointsResult, error) {
	return s.DeductPointsIdempotent(user, points, "")
}

// DeductPointsIdempotent 扣除用户点数；idempotencyKey 非空时同一键重复请求返回原结果。
func (s *SessionService) DeductPointsIdempotent(user *models.LicenseUser, points int, idempotencyKey string) (*DeductPointsResult, error) { // NOSONAR: idempotency and balance mutation remain in one explicit transaction.
	if user == nil {
		return nil, fmt.Errorf("缺少用户上下文")
	}
	if points <= 0 {
		return nil, fmt.Errorf("扣点数量必须大于 0")
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return s.deductPointsOnce(user, points)
	}

	existing, err := s.findBillingOperation(user, idempotencyKey, models.BillingOperationTypeDeductPoints)
	if err == nil {
		return billingOperationDeductPointsResult(existing)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	tx := s.db.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	operation := models.BillingOperation{
		AppID:          user.AppID,
		UserID:         user.UserID,
		IdempotencyKey: idempotencyKey,
		Type:           models.BillingOperationTypeDeductPoints,
		Amount:         points,
		Status:         models.BillingOperationStatusFailed,
	}
	if err := tx.Create(&operation).Error; err != nil {
		tx.Rollback()
		if existing, findErr := s.findBillingOperation(user, idempotencyKey, models.BillingOperationTypeDeductPoints); findErr == nil {
			return billingOperationDeductPointsResult(existing)
		}
		return nil, err
	}

	mutation, err := NewBalanceMutationService(s.db).DeductPointsInTx(tx, user.UserID, user.AppID, points)
	if err != nil {
		if errors.Is(err, ErrSessionInsufficientBalance) {
			operation.ErrorMessage = ErrSessionInsufficientBalance.Error()
			if saveErr := tx.Save(&operation).Error; saveErr != nil {
				tx.Rollback()
				return nil, saveErr
			}
			if commitErr := tx.Commit().Error; commitErr != nil {
				return nil, commitErr
			}
			return nil, ErrSessionInsufficientBalance
		}
		operation.ErrorMessage = billingOperationErrorMessage(err)
		tx.Rollback()
		return nil, err
	}
	if !mutation.UnlimitedPoints {
		if err := s.createDeductPointsBalanceLog(tx, user, mutation, points, operation.OperationID); err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	operation.Status = models.BillingOperationStatusSuccess
	if mutation.UnlimitedPoints {
		operation.Amount = 0
	}
	operation.BalanceTime = mutation.AfterTime
	operation.BalancePoints = mutation.AfterPoints
	if err := tx.Save(&operation).Error; err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	user.BalancePoints = mutation.AfterPoints
	if cachedUser := refreshSessionAuthUserCache(s.db, user.AppID, user.UserID); cachedUser != nil {
		user.BalanceTime = cachedUser.BalanceTime
		user.BalancePoints = cachedUser.BalancePoints
		user.IsUnlimitedPoints = cachedUser.IsUnlimitedPoints
		user.Status = cachedUser.Status
	}
	return &DeductPointsResult{
		Deducted:      operation.Amount,
		BalancePoints: mutation.AfterPoints,
	}, nil
}

func (s *SessionService) deductPointsOnce(user *models.LicenseUser, points int) (*DeductPointsResult, error) {
	tx := s.db.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	mutation, err := NewBalanceMutationService(s.db).DeductPointsInTx(tx, user.UserID, user.AppID, points)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if !mutation.UnlimitedPoints {
		if err := s.createDeductPointsBalanceLog(tx, user, mutation, points, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
	}
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	user.BalancePoints = mutation.AfterPoints
	if cachedUser := refreshSessionAuthUserCache(s.db, user.AppID, user.UserID); cachedUser != nil {
		user.BalanceTime = cachedUser.BalanceTime
		user.BalancePoints = cachedUser.BalancePoints
		user.IsUnlimitedPoints = cachedUser.IsUnlimitedPoints
		user.Status = cachedUser.Status
	}

	deducted := points
	if mutation.UnlimitedPoints {
		deducted = 0
	}

	return &DeductPointsResult{
		Deducted:      deducted,
		BalancePoints: mutation.AfterPoints,
	}, nil
}

func (s *SessionService) findBillingOperation(user *models.LicenseUser, idempotencyKey, operationType string) (*models.BillingOperation, error) {
	var operation models.BillingOperation
	if err := s.db.Where("app_id = ? AND user_id = ? AND idempotency_key = ? AND type = ?",
		user.AppID, user.UserID, idempotencyKey, operationType).First(&operation).Error; err != nil {
		return nil, err
	}
	return &operation, nil
}

func (s *SessionService) createDeductPointsBalanceLog(tx *gorm.DB, user *models.LicenseUser, mutation *BalanceMutationResult, points int, relatedID string) error {
	if tx == nil {
		tx = s.db
	}
	var app models.App
	if err := tx.Select("app_id", "user_id").Where(serviceAppIDScope, user.AppID).First(&app).Error; err != nil {
		return err
	}
	balanceLog := models.BalanceLog{
		UserID:        app.UserID,
		AppID:         user.AppID,
		LicenseUserID: user.UserID,
		Username:      user.Username,
		Type:          models.BalanceLogTypeDeduct,
		PointsChange:  -points,
		BeforeTime:    mutation.BeforeTime,
		BeforePoints:  mutation.BeforePoints,
		AfterTime:     mutation.AfterTime,
		AfterPoints:   mutation.AfterPoints,
		RelatedType:   "client_deduct",
		RelatedID:     relatedID,
	}
	return tx.Create(&balanceLog).Error
}

func billingOperationErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrSessionInsufficientBalance) {
		return ErrSessionInsufficientBalance.Error()
	}
	return err.Error()
}

func billingOperationDeductPointsResult(operation *models.BillingOperation) (*DeductPointsResult, error) {
	if operation.Status != models.BillingOperationStatusSuccess {
		return nil, ErrSessionInsufficientBalance
	}
	return &DeductPointsResult{
		Deducted:      operation.Amount,
		BalancePoints: operation.BalancePoints,
	}, nil
}

// UnbindDevice 解绑当前用户设备，并将该用户所有会话置为离线。
func (s *SessionService) UnbindDevice(app *models.App, user *models.LicenseUser, now time.Time) error { // NOSONAR: quota, balance, and session revocation share one atomic boundary.
	if app == nil || user == nil {
		return fmt.Errorf("缺少解绑上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}

	tx := s.db.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	var lockedUser models.LicenseUser
	if err := tx.Where(sessionUserAppPredicate, user.UserID, app.AppID).First(&lockedUser).Error; err != nil {
		tx.Rollback()
		return err
	}

	today := now.Truncate(24 * time.Hour)
	if lockedUser.LastUnbindAt == nil || !lockedUser.LastUnbindAt.After(today) {
		lockedUser.UnbindCountToday = 0
	}

	if app.MaxUnbindsDaily > 0 && lockedUser.UnbindCountToday >= app.MaxUnbindsDaily {
		tx.Rollback()
		return ErrSessionUnbindQuotaExhausted
	}

	updates := map[string]interface{}{
		"device_id":          "",
		"unbind_count_today": gorm.Expr("CASE WHEN last_unbind_at IS NULL OR last_unbind_at <= ? THEN ? ELSE unbind_count_today + ? END", today, 1, 1),
		"last_unbind_at":     now,
	}
	userUpdate := tx.Model(&models.LicenseUser{}).
		Where(sessionUserAppPredicate, user.UserID, app.AppID)
	if app.MaxUnbindsDaily > 0 {
		userUpdate = userUpdate.Where("last_unbind_at IS NULL OR last_unbind_at <= ? OR unbind_count_today < ?", today, app.MaxUnbindsDaily)
	}

	if app.UnbindCost > 0 {
		if app.BillingMode == "points" && !lockedUser.IsUnlimitedPoints {
			updates["balance_points"] = gorm.Expr("balance_points - ?", app.UnbindCost)
			userUpdate = userUpdate.Where("balance_points >= ?", app.UnbindCost)
		} else {
			updates["balance_time"] = gorm.Expr("balance_time - ?", app.UnbindCost)
			userUpdate = userUpdate.Where("balance_time >= ?", app.UnbindCost)
		}
	}

	result := userUpdate.Updates(updates)
	if result.Error != nil {
		tx.Rollback()
		return result.Error
	}
	if result.RowsAffected == 0 {
		if app.MaxUnbindsDaily > 0 {
			var currentUser models.LicenseUser
			if err := tx.Select("unbind_count_today", "last_unbind_at").
				Where(sessionUserAppPredicate, user.UserID, app.AppID).
				First(&currentUser).Error; err == nil &&
				currentUser.LastUnbindAt != nil &&
				currentUser.LastUnbindAt.After(today) &&
				currentUser.UnbindCountToday >= app.MaxUnbindsDaily {
				tx.Rollback()
				return ErrSessionUnbindQuotaExhausted
			}
		}
		tx.Rollback()
		return ErrSessionInsufficientBalance
	}

	var updatedUser models.LicenseUser
	if err := tx.Select("unbind_count_today", "balance_points", "balance_time").
		Where(sessionUserAppPredicate, user.UserID, app.AppID).
		First(&updatedUser).Error; err != nil {
		tx.Rollback()
		return err
	}
	unbindCount := updatedUser.UnbindCountToday

	var offlineTokens []string
	if err := tx.Model(&models.Session{}).
		Where(serviceAppUserScope, app.AppID, user.UserID).
		Pluck("session_token", &offlineTokens).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Model(&models.Session{}).
		Where(serviceAppUserScope, app.AppID, user.UserID).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}
	deleteSessionTokenCaches(offlineTokens)

	user.DeviceID = ""
	user.UnbindCountToday = unbindCount
	user.LastUnbindAt = &now
	user.BalancePoints = updatedUser.BalancePoints
	user.BalanceTime = updatedUser.BalanceTime
	core.SetSessionAuthUserCache(user)

	return nil
}

func (s *SessionService) adminSessionAppIDs(userID, appID string) ([]string, error) {
	if appID != "" {
		var ownedAppID string
		if err := s.db.Model(&models.App{}).
			Where(serviceAppUserScope, appID, userID).
			Pluck("app_id", &ownedAppID).Error; err != nil {
			return nil, err
		}
		if ownedAppID == "" {
			return []string{}, nil
		}
		return []string{ownedAppID}, nil
	}

	var appIDs []string
	err := s.db.Model(&models.App{}).Where(sessionUserIDCondition, userID).Pluck("app_id", &appIDs).Error
	return appIDs, err
}

func (s *SessionService) adminSessionBaseQuery(appIDs []string) *gorm.DB {
	return s.db.Table("sessions").
		Select("sessions.*, license_users.username").
		Joins("INNER JOIN license_users ON sessions.user_id = license_users.user_id AND sessions.app_id = license_users.app_id AND license_users.deleted_at IS NULL").
		Where("sessions.app_id IN ?", appIDs)
}

func (s *SessionService) adminSessionModelQuery(appIDs []string) *gorm.DB {
	return s.db.Model(&models.Session{}).
		Joins("INNER JOIN license_users ON sessions.user_id = license_users.user_id AND sessions.app_id = license_users.app_id AND license_users.deleted_at IS NULL").
		Where("sessions.app_id IN ?", appIDs)
}

func (s *SessionService) applyAdminSessionFilters(query *gorm.DB, filters AdminSessionFilters, now time.Time) *gorm.DB {
	timeout := adminSessionOnlineCutoff(now)
	switch filters.Status {
	case "online":
		query = query.Where("sessions.status = ? AND sessions.last_heartbeat_at > ?", models.SessionStatusOnline, timeout)
	case "offline":
		query = query.Where("sessions.status = ? OR (sessions.status = ? AND sessions.last_heartbeat_at <= ?)", models.SessionStatusOffline, models.SessionStatusOnline, timeout)
	}

	if filters.Keyword == "" {
		return query
	}
	keyword := kit.SanitizeSearchKeyword(filters.Keyword)
	if keyword == "" {
		return query
	}
	likeKeyword := "%" + keyword + "%"
	return query.Where("license_users.username LIKE ? OR sessions.device_id LIKE ? OR sessions.ip LIKE ?", likeKeyword, likeKeyword, likeKeyword)
}

func adminSessionOnlineCutoff(now time.Time) time.Time {
	return now.Add(-adminSessionOnlineWindow)
}

func normalizeAdminSessionStatuses(items []AdminSessionWithUser, now time.Time) {
	timeout := adminSessionOnlineCutoff(now)
	for i := range items {
		if items[i].Status == models.SessionStatusOnline && !items[i].LastHeartbeatAt.After(timeout) {
			items[i].Status = models.SessionStatusOffline
		}
	}
}

func enrichAdminSessionLocations(items []AdminSessionWithUser) {
	for i := range items {
		metadata := ResolveIPDisplayMetadata(items[i].IP)
		items[i].Location = metadata.Location
		items[i].Carrier = metadata.Carrier
	}
}

func (s *SessionService) resetDailyUnbindCount(user *models.LicenseUser, now time.Time) {
	today := now.Truncate(24 * time.Hour)
	if user.LastUnbindAt == nil || !user.LastUnbindAt.After(today) {
		user.UnbindCountToday = 0
	}
}
