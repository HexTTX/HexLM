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
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrSessionInsufficientBalance       = errors.New("insufficient balance")
	ErrSessionUnbindQuotaExhausted      = errors.New("unbind quota exhausted")
	ErrHeartbeatPersistenceBackpressure = errors.New("heartbeat persistence backpressure")
)

// sessionUserAppPredicate 是会话归属到用户与应用的公共 SQL 谓词。
const sessionUserAppPredicate = "user_id = ? AND app_id = ?"

const (
	maxHeartbeatPersistInterval = 5 * time.Minute
	heartbeatPersistCachePrefix = "session:heartbeat:persisted:"
	heartbeatFreshCachePrefix   = "session:heartbeat:fresh:"
	heartbeatPersistCacheTTL    = 2 * maxHeartbeatPersistInterval
	sessionUserIDCondition      = "user_id = ?"
)

type SessionAuthFailure string

const (
	SessionAuthFailureInvalidSession SessionAuthFailure = "invalid_session"
	SessionAuthFailureExpiredSession SessionAuthFailure = "expired_session"
	SessionAuthFailureMissingApp     SessionAuthFailure = "missing_app"
	SessionAuthFailureTimeout        SessionAuthFailure = "timeout"
	SessionAuthFailureMaxLifetime    SessionAuthFailure = "max_lifetime"
	SessionAuthFailureMissingUser    SessionAuthFailure = "missing_user"
	SessionAuthFailureBannedUser     SessionAuthFailure = "banned_user"
	SessionAuthFailureFrozenUser     SessionAuthFailure = "frozen_user"
	SessionAuthFailureExpiredUser    SessionAuthFailure = "expired_user"
	SessionAuthFailureHiddenUser     SessionAuthFailure = "hidden_user"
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

// HeartbeatResult 心跳处理结果
type HeartbeatResult struct {
	ServerTime         int64
	NextHeartbeat      int
	VerifyInterval     int
	AccessDecisionMode string
	SessionStatus      string
}

// DeductPointsResult 扣点结果
type DeductPointsResult struct {
	Deducted      int
	BalancePoints int
}

// DeviceSwitchState 设备换绑检查结果。
type DeviceSwitchState struct {
	CanSwitch       bool
	Method          string
	Message         string
	NeedUnbindCard  bool
	DailyLimited    bool
	FreeQuota       int
	CostTime        int
	CostPoints      int
	BalanceTime     int
	BalancePoints   int
	IncludeBalances bool
}

// DeviceSwitchResult 设备换绑结果。
type DeviceSwitchResult struct {
	Method          string
	DeviceID        string
	FreeQuota       any
	BalanceTime     any
	BalancePoints   any
	IncludeBalances bool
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

type SessionAuthContext struct {
	App     *models.App
	Session *models.Session
	User    *models.LicenseUser
	Failure SessionAuthFailure
}

// BuildSessionAuthContext 构建客户端会话认证上下文。
func (s *SessionService) BuildSessionAuthContext(token string, providedApp ...*models.App) (*SessionAuthContext, error) {
	session, err := core.GetSessionByToken(token)
	if err != nil {
		return &SessionAuthContext{Failure: SessionAuthFailureInvalidSession}, nil
	}

	if session.Status != models.SessionStatusOnline {
		return &SessionAuthContext{Session: session, Failure: SessionAuthFailureExpiredSession}, nil
	}

	app, err := appConfigForSession(session.AppID, providedApp...)
	if err != nil {
		return &SessionAuthContext{Session: session, Failure: SessionAuthFailureMissingApp}, nil
	}
	if freshAt, err := heartbeatFreshAt(session); err == nil && freshAt.After(session.LastHeartbeatAt) {
		session.LastHeartbeatAt = freshAt
	}

	if !session.IsOnline(app.HeartbeatInterval) {
		if err := s.db.Model(session).Update("status", models.SessionStatusOffline).Error; err != nil {
			return nil, err
		}
		session.Status = models.SessionStatusOffline
		deleteSessionTokenCache(token)
		return &SessionAuthContext{App: app, Session: session, Failure: SessionAuthFailureTimeout}, nil
	}

	// 绝对寿命上限：会话创建超过此时长后，即使心跳活跃也必须重新登录，
	// 防止泄露的会话令牌被无限期维持。
	if maxLifetime := config.GetSessionMaxLifetime(); maxLifetime > 0 && time.Since(session.CreatedAt) > maxLifetime {
		if err := s.db.Model(session).Update("status", models.SessionStatusOffline).Error; err != nil {
			return nil, err
		}
		session.Status = models.SessionStatusOffline
		deleteSessionTokenCache(token)
		kit.Logger.Info("会话超过绝对寿命上限，强制下线",
			zap.String("session_id", session.SessionID),
			zap.String("app_id", session.AppID),
			zap.Time("created_at", session.CreatedAt),
			zap.Duration("max_lifetime", maxLifetime))
		return &SessionAuthContext{App: app, Session: session, Failure: SessionAuthFailureMaxLifetime}, nil
	}

	user, err := core.GetSessionAuthUser(session.AppID, session.UserID)
	if err != nil {
		return &SessionAuthContext{App: app, Session: session, Failure: SessionAuthFailureMissingUser}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &SessionAuthContext{App: app, Session: session, User: user, Failure: SessionAuthFailureBannedUser}, nil
	}
	if user.Status == models.UserStatusFrozen {
		return &SessionAuthContext{App: app, Session: session, User: user, Failure: SessionAuthFailureFrozenUser}, nil
	}
	if user.Status == models.UserStatusHidden {
		return &SessionAuthContext{App: app, Session: session, User: user, Failure: SessionAuthFailureHiddenUser}, nil
	}
	if user.Status == models.UserStatusExpired && !app.AllowExpiredLogin {
		return &SessionAuthContext{App: app, Session: session, User: user, Failure: SessionAuthFailureExpiredUser}, nil
	}

	return &SessionAuthContext{App: app, Session: session, User: user}, nil
}

func appConfigForSession(sessionAppID string, providedApp ...*models.App) (*models.App, error) {
	if len(providedApp) > 0 && providedApp[0] != nil && providedApp[0].AppID == sessionAppID {
		return providedApp[0], nil
	}
	return core.GetAppConfig(sessionAppID)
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

// controlConcurrentSessions 控制并发会话
func (s *SessionService) controlConcurrentSessions(user *models.LicenseUser, app *models.App, deviceID string) error {
	return s.controlConcurrentSessionsWithDB(s.db, user, app, deviceID)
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
		Where("app_id = ? AND user_id = ? AND status = ? AND last_heartbeat_at > ?", app.AppID, user.UserID, models.SessionStatusOnline, onlineCutoff).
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

// kickOldestSessions 踢出最旧的会话
func (s *SessionService) kickOldestSessions(appID, userID string, count int, onlineCutoff time.Time) error {
	return s.kickOldestSessionsWithDB(s.db, appID, userID, count, onlineCutoff)
}

func (s *SessionService) kickOldestSessionsWithDB(db *gorm.DB, appID, userID string, count int, onlineCutoff time.Time) error {
	var oldSessionIDs []string
	if err := db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ? AND last_heartbeat_at > ?", appID, userID, models.SessionStatusOnline, onlineCutoff).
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

// kickOldestDevice 踢出最旧设备的会话
func (s *SessionService) kickOldestDevice(appID, userID, currentDeviceID string, onlineCutoff time.Time) error {
	return s.kickOldestDeviceWithDB(s.db, appID, userID, currentDeviceID, onlineCutoff)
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
	if err := s.db.Where("session_id = ?", sessionID).First(&session).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.Session{}).
		Where("session_id = ?", sessionID).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		return err
	}
	deleteSessionTokenCache(session.SessionToken)
	return nil
}

// LogoutSession 将当前客户端会话标记为离线。
func (s *SessionService) LogoutSession(session *models.Session) error {
	if session == nil {
		return nil
	}
	if err := s.db.Model(session).Update("status", models.SessionStatusOffline).Error; err != nil {
		return err
	}
	session.Status = models.SessionStatusOffline
	deleteSessionTokenCache(session.SessionToken)
	return nil
}

// LogoutSessionWithSettlement settles billable time through the logout instant,
// then marks the current client session offline.
func (s *SessionService) LogoutSessionWithSettlement(app *models.App, session *models.Session, user *models.LicenseUser, now time.Time) (*UsageSettlementResult, error) {
	result := &UsageSettlementResult{}
	if session == nil {
		return result, nil
	}
	if now.IsZero() {
		now = time.Now()
	}

	var settlementErr error
	if app != nil && user != nil {
		session.LastHeartbeatAt = now
		if err := s.db.Model(&models.Session{}).
			Where("session_id = ?", session.SessionID).
			Update("last_heartbeat_at", now).Error; err != nil {
			settlementErr = err
		} else if settlement, err := NewUsageSettlementService(s.db).SettleTimeUsageWithTrigger(app, session, user, now, "logout"); err != nil {
			settlementErr = err
		} else {
			result = settlement
		}
	}

	if err := s.LogoutSession(session); err != nil {
		return result, err
	}
	if settlementErr != nil {
		return result, settlementErr
	}
	return result, nil
}

func deleteSessionTokenCache(token string) {
	if token == "" {
		return
	}
	core.DeleteSessionCache(token)
	discardDeferredHeartbeatPersistence(token)
	if core.Cache != nil {
		_ = core.Cache.Delete(heartbeatFreshCachePrefix + token)
	}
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

func heartbeatPersistInterval(app *models.App) time.Duration {
	heartbeatInterval := 60
	if app != nil && app.HeartbeatInterval > 0 {
		heartbeatInterval = app.HeartbeatInterval
	}

	// SessionAuth checks the persisted heartbeat before ProcessHeartbeat runs.
	// Keep the database fallback fresh within one scheduled heartbeat so a cache
	// miss cannot reach the two-interval session timeout before this handler can run.
	interval := time.Duration(heartbeatInterval) * time.Second
	if interval > maxHeartbeatPersistInterval {
		interval = maxHeartbeatPersistInterval
	}
	return interval
}

// CountUserOnlineSessions 统计指定应用用户当前在线会话数。
func (s *SessionService) CountUserOnlineSessions(appID, userID string) (int64, error) {
	timeout := s.onlineSessionCutoff(appID, time.Now())
	var count int64
	err := s.db.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ? AND last_heartbeat_at > ?", appID, userID, models.SessionStatusOnline, timeout).
		Count(&count).Error
	return count, err
}

func (s *SessionService) onlineSessionCutoff(appID string, now time.Time) time.Time {
	heartbeatInterval := 60
	var app models.App
	if err := s.db.Select("heartbeat_interval").
		Where("app_id = ?", appID).
		First(&app).Error; err == nil && app.HeartbeatInterval > 0 {
		heartbeatInterval = app.HeartbeatInterval
	}
	return sessionOnlineCutoff(heartbeatInterval, now)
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
	if err := s.db.Where("session_id = ?", sessionID).First(&session).Error; err != nil {
		return nil, err
	}
	return &session, nil
}

// ProcessHeartbeat 刷新客户端会话活跃状态。
func (s *SessionService) ProcessHeartbeat(app *models.App, session *models.Session, user *models.LicenseUser, clientIP string, now time.Time) (result *HeartbeatResult, err error) {
	if app == nil || session == nil || user == nil {
		return nil, fmt.Errorf("缺少心跳上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}

	nextHeartbeat := core.GetHeartbeatManager().GetDynamicIntervalWithConfig(
		app.HeartbeatInterval,
		app.AdaptiveHeartbeat,
		app.MinHeartbeat,
		app.MaxHeartbeat,
	)
	result = &HeartbeatResult{
		ServerTime:         now.Unix(),
		SessionStatus:      string(session.Status),
		NextHeartbeat:      nextHeartbeat,
		VerifyInterval:     recommendedVerifyInterval(nextHeartbeat),
		AccessDecisionMode: "event_driven",
	}

	previousHeartbeat := session.LastHeartbeatAt
	updatedSession := *session
	updatedSession.LastHeartbeatAt = now
	updatedSession.IP = clientIP
	shouldPersistHeartbeat := s.shouldPersistHeartbeat(app, &updatedSession, previousHeartbeat, now)
	if shouldPersistHeartbeat {
		if persistErr := s.persistHeartbeatOrDefer(app, user, &updatedSession, now); persistErr != nil {
			return result, persistErr
		}
	}

	cacheRefreshErr := core.UpdateSessionCache(&updatedSession)
	if cacheRefreshErr != nil {
		kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerCacheRefreshError)
		if !shouldPersistHeartbeat {
			if persistErr := s.persistHeartbeatOrDefer(app, user, &updatedSession, now); persistErr != nil {
				return result, persistErr
			}
		}
	} else {
		recordHeartbeatFresh(&updatedSession, now, heartbeatFreshCacheTTL(app))
	}

	*session = updatedSession

	return result, nil
}

func (s *SessionService) persistHeartbeatOrDefer(app *models.App, user *models.LicenseUser, session *models.Session, now time.Time) error {
	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	if acquired {
		updateErr := s.db.Model(session).Updates(map[string]interface{}{
			"last_heartbeat_at": now,
			"ip":                session.IP,
		}).Error
		release()
		if updateErr == nil {
			s.recordHeartbeatPersisted(session, now)
			return nil
		}
		kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceError)
		kit.Logger.Error("心跳会话刷新失败",
			zap.String("session_id", session.SessionID),
			zap.String("user_id", user.UserID),
			zap.String("app_id", app.AppID),
			zap.Error(updateErr))
	}

	enqueued := deferHeartbeatPersistence(s.db, session, now)
	kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceDeferred)
	if enqueued {
		kit.Logger.Warn("心跳会话持久化进入延后回写",
			zap.String("session_id", session.SessionID),
			zap.String("user_id", user.UserID),
			zap.String("app_id", app.AppID))
		return nil
	}
	kit.Logger.Warn("心跳会话持久化队列不可用", zap.String("session_id", session.SessionID), zap.String("app_id", app.AppID))
	return ErrHeartbeatPersistenceBackpressure
}

func (s *SessionService) shouldPersistHeartbeat(app *models.App, session *models.Session, previousHeartbeat, now time.Time) bool {
	if core.Cache == nil || session == nil || previousHeartbeat.IsZero() {
		return true
	}

	lastPersistedAt, err := heartbeatPersistedAt(session)
	if err != nil || lastPersistedAt.IsZero() {
		return true
	}
	return now.Sub(lastPersistedAt) >= heartbeatPersistInterval(app)
}

func (s *SessionService) recordHeartbeatPersisted(session *models.Session, persistedAt time.Time) {
	recordHeartbeatPersistedForKey(heartbeatPersistKey(session), persistedAt)
}

func recordHeartbeatPersistedForSessionID(sessionID string, persistedAt time.Time) {
	if sessionID == "" {
		return
	}
	recordHeartbeatPersistedForKey(heartbeatPersistCachePrefix+sessionID, persistedAt)
}

func recordHeartbeatPersistedForKey(key string, persistedAt time.Time) {
	if core.Cache == nil || key == "" || persistedAt.IsZero() {
		return
	}

	encoded, err := json.Marshal(persistedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return
	}
	_ = core.Cache.Set(key, string(encoded), heartbeatPersistCacheTTL)
}

func heartbeatPersistKey(session *models.Session) string {
	if session == nil {
		return ""
	}
	if session.SessionID != "" {
		return heartbeatPersistCachePrefix + session.SessionID
	}
	if session.SessionToken == "" {
		return ""
	}
	return heartbeatPersistCachePrefix + session.SessionToken
}

func heartbeatPersistedAt(session *models.Session) (time.Time, error) {
	key := heartbeatPersistKey(session)
	if key == "" {
		return time.Time{}, errors.New("heartbeat persistence key is required")
	}

	raw, err := core.Cache.Get(key)
	if err != nil {
		return time.Time{}, err
	}

	var encoded string
	if err := json.Unmarshal([]byte(raw), &encoded); err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339Nano, encoded)
}

func recordHeartbeatFresh(session *models.Session, acceptedAt time.Time, ttl time.Duration) {
	if core.Cache == nil || session == nil || session.SessionToken == "" || acceptedAt.IsZero() || ttl <= 0 {
		return
	}
	encoded, err := json.Marshal(acceptedAt.UTC().Format(time.RFC3339Nano))
	if err == nil {
		_ = core.Cache.Set(heartbeatFreshCachePrefix+session.SessionToken, string(encoded), ttl)
	}
}

func heartbeatFreshAt(session *models.Session) (time.Time, error) {
	if core.Cache == nil || session == nil || session.SessionToken == "" {
		return time.Time{}, errors.New("heartbeat freshness unavailable")
	}
	raw, err := core.Cache.Get(heartbeatFreshCachePrefix + session.SessionToken)
	if err != nil || raw == "" {
		return time.Time{}, errors.New("heartbeat freshness unavailable")
	}
	var encoded string
	if err := json.Unmarshal([]byte(raw), &encoded); err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339Nano, encoded)
}

func heartbeatFreshCacheTTL(app *models.App) time.Duration {
	return 2 * heartbeatPersistInterval(app)
}

func recommendedVerifyInterval(nextHeartbeat int) int {
	if nextHeartbeat <= 0 {
		return 300
	}
	interval := nextHeartbeat * 5
	if interval < 300 {
		return 300
	}
	if interval > 900 {
		return 900
	}
	return interval
}

// DeductPoints 扣除用户点数。
func (s *SessionService) DeductPoints(user *models.LicenseUser, points int) (*DeductPointsResult, error) {
	return s.DeductPointsIdempotent(user, points, "")
}

// DeductPointsIdempotent 扣除用户点数；idempotencyKey 非空时同一键重复请求返回原结果。
func (s *SessionService) DeductPointsIdempotent(user *models.LicenseUser, points int, idempotencyKey string) (*DeductPointsResult, error) {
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
	if err := tx.Select("app_id", "user_id").Where("app_id = ?", user.AppID).First(&app).Error; err != nil {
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
func (s *SessionService) UnbindDevice(app *models.App, user *models.LicenseUser, now time.Time) error {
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
		Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).
		Pluck("session_token", &offlineTokens).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).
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

// FindDeviceSwitchUser 解析设备换绑用户，支持账号密码和已绑定登录卡入口。
func (s *SessionService) FindDeviceSwitchUser(app *models.App, authCode, password string) (*models.LicenseUser, error) {
	if app == nil {
		return nil, fmt.Errorf("缺少应用上下文")
	}

	if password != "" {
		var user models.LicenseUser
		if err := s.db.Where("app_id = ? AND username = ?", app.AppID, authCode).First(&user).Error; err != nil {
			return nil, fmt.Errorf("账号或密码错误")
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
			return nil, fmt.Errorf("账号或密码错误")
		}
		if user.Status == models.UserStatusBanned || user.Status == models.UserStatusFrozen {
			return nil, fmt.Errorf("账号不可用")
		}
		return &user, nil
	}

	card, user, err := s.validateLoginCard(app.AppID, authCode, time.Now())
	if err != nil {
		return nil, err
	}
	if card.Status != models.CardStatusBound || user == nil {
		return nil, fmt.Errorf("卡密尚未绑定账号")
	}
	if user.Status == models.UserStatusBanned || user.Status == models.UserStatusFrozen {
		return nil, fmt.Errorf("账号不可用")
	}
	return user, nil
}

// BuildDeviceSwitchState 计算设备换绑检查状态。
func (s *SessionService) BuildDeviceSwitchState(app *models.App, user *models.LicenseUser, deviceID, unbindCard string, now time.Time) (*DeviceSwitchState, error) {
	if app == nil || user == nil {
		return nil, fmt.Errorf("缺少设备换绑上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}

	if !app.BindDevice {
		return &DeviceSwitchState{CanSwitch: false, Method: "none", Message: "应用未启用设备绑定"}, nil
	}
	if user.DeviceID == "" {
		return &DeviceSwitchState{CanSwitch: true, Method: "bind", Message: "账号尚未绑定设备"}, nil
	}
	if user.DeviceID == deviceID {
		return &DeviceSwitchState{CanSwitch: true, Method: "none", Message: "当前设备已绑定"}, nil
	}

	s.resetDailyUnbindCount(user, now)
	dailyLimited := app.MaxUnbindsDaily > 0 && user.UnbindCountToday >= app.MaxUnbindsDaily
	method := "unbind_card"
	needUnbindCard := unbindCard == ""
	if user.UnbindQuota > 0 && !dailyLimited {
		method = "free_quota"
		needUnbindCard = false
	} else if s.deviceSwitchBalanceEnough(app, user) && !dailyLimited {
		method = "balance"
		needUnbindCard = false
	}

	return &DeviceSwitchState{
		CanSwitch:       !needUnbindCard,
		Method:          method,
		NeedUnbindCard:  needUnbindCard,
		DailyLimited:    dailyLimited,
		FreeQuota:       user.UnbindQuota,
		CostTime:        app.UnbindCostTime,
		CostPoints:      app.UnbindCost,
		BalanceTime:     user.BalanceTime,
		BalancePoints:   user.BalancePoints,
		IncludeBalances: true,
	}, nil
}

// SwitchUserDevice 执行客户端设备换绑。
func (s *SessionService) SwitchUserDevice(app *models.App, user *models.LicenseUser, newDeviceID, unbindCardCode, ip string, now time.Time) (*DeviceSwitchResult, error) {
	if app == nil || user == nil {
		return nil, fmt.Errorf("缺少设备换绑上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}

	request := deviceSwitchRequest{
		app:            app,
		user:           user,
		newDeviceID:    newDeviceID,
		unbindCardCode: unbindCardCode,
		ip:             ip,
		now:            now,
	}
	if result, handled, err := s.handleDeviceSwitchWithoutRebind(request); handled {
		return result, err
	}
	return s.switchBoundUserDevice(request)
}

type deviceSwitchRequest struct {
	app            *models.App
	user           *models.LicenseUser
	newDeviceID    string
	unbindCardCode string
	ip             string
	now            time.Time
}

func (s *SessionService) handleDeviceSwitchWithoutRebind(request deviceSwitchRequest) (*DeviceSwitchResult, bool, error) {
	if !request.app.BindDevice {
		return &DeviceSwitchResult{Method: "none"}, true, nil
	}
	if request.user.DeviceID != "" && request.user.DeviceID != request.newDeviceID {
		return nil, false, nil
	}
	if request.user.DeviceID == "" {
		result := s.db.Model(&models.LicenseUser{}).
			Where(sessionUserAppPredicate, request.user.UserID, request.app.AppID).
			Update("device_id", request.newDeviceID)
		if result.Error != nil {
			return nil, true, result.Error
		}
		if result.RowsAffected == 0 {
			return nil, true, fmt.Errorf("设备换绑用户不存在或应用归属不匹配")
		}
		request.user.DeviceID = request.newDeviceID
	}
	return &DeviceSwitchResult{Method: "none", DeviceID: request.newDeviceID}, true, nil
}

func (s *SessionService) switchBoundUserDevice(request deviceSwitchRequest) (*DeviceSwitchResult, error) {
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

	var lockedUser models.LicenseUser
	if err := tx.Where(sessionUserAppPredicate, request.user.UserID, request.app.AppID).First(&lockedUser).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	s.resetDailyUnbindCount(&lockedUser, request.now)
	oldDeviceID := lockedUser.DeviceID
	charge, err := s.prepareDeviceSwitchCharge(tx, request.app, &lockedUser, request.newDeviceID, request.unbindCardCode, request.now)
	if err != nil {
		return nil, err
	}

	persistence := deviceSwitchPersistence{
		app:         request.app,
		user:        &lockedUser,
		oldDeviceID: oldDeviceID,
		newDeviceID: request.newDeviceID,
		ip:          request.ip,
		now:         request.now,
		charge:      charge,
	}
	offlineTokens, err := s.persistDeviceSwitch(tx, persistence)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	deleteSessionTokenCaches(offlineTokens)

	s.applyDeviceSwitchToUser(request.user, &lockedUser, request.newDeviceID, request.now, charge)
	core.SetSessionAuthUserCache(request.user)

	return &DeviceSwitchResult{
		Method:          charge.method,
		DeviceID:        request.newDeviceID,
		FreeQuota:       charge.freeQuotaValue,
		BalanceTime:     charge.balanceTimeValue,
		BalancePoints:   charge.balancePointsValue,
		IncludeBalances: true,
	}, nil
}

func (s *SessionService) applyDeviceSwitchToUser(user, lockedUser *models.LicenseUser, newDeviceID string, now time.Time, charge *deviceSwitchCharge) {
	user.DeviceID = newDeviceID
	user.UnbindCountToday = lockedUser.UnbindCountToday + 1
	user.LastUnbindAt = &now
	if freeQuota, ok := charge.freeQuotaValue.(int); ok {
		user.UnbindQuota = freeQuota
	}
	if balanceTime, ok := charge.balanceTimeValue.(int); ok {
		user.BalanceTime = balanceTime
	}
	if balancePoints, ok := charge.balancePointsValue.(int); ok {
		user.BalancePoints = balancePoints
	}
}

type deviceSwitchPersistence struct {
	app         *models.App
	user        *models.LicenseUser
	oldDeviceID string
	newDeviceID string
	ip          string
	now         time.Time
	charge      *deviceSwitchCharge
}

func (s *SessionService) persistDeviceSwitch(tx *gorm.DB, persistence deviceSwitchPersistence) ([]string, error) {
	userUpdate := tx.Model(&models.LicenseUser{}).Where(sessionUserAppPredicate, persistence.user.UserID, persistence.app.AppID)
	if persistence.charge.method == "free_quota" {
		userUpdate = userUpdate.Where("unbind_quota > 0")
	}
	if persistence.charge.method == "balance" {
		if persistence.app.UnbindCostTime > 0 {
			userUpdate = userUpdate.Where("balance_time >= ?", persistence.app.UnbindCostTime)
		}
		if persistence.app.UnbindCost > 0 && !persistence.user.IsUnlimitedPoints {
			userUpdate = userUpdate.Where("balance_points >= ?", persistence.app.UnbindCost)
		}
	}
	result := userUpdate.Updates(persistence.charge.updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, fmt.Errorf("设备换绑条件已变化，请重试")
	}

	var offlineTokens []string
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", persistence.app.AppID, persistence.user.UserID).
		Pluck("session_token", &offlineTokens).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", persistence.app.AppID, persistence.user.UserID).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		return nil, err
	}
	unbindLogID, err := kit.GenerateSessionID()
	if err != nil {
		return nil, err
	}
	log := models.UnbindLog{
		UnbindLogID:   unbindLogID,
		AppID:         persistence.app.AppID,
		LicenseUserID: persistence.user.UserID,
		Username:      persistence.user.Username,
		OldDeviceID:   persistence.oldDeviceID,
		NewDeviceID:   persistence.newDeviceID,
		Method:        persistence.charge.method,
		Reason:        "client device switch",
		Status:        models.UnbindLogStatusApproved,
		ProcessedAt:   &persistence.now,
		Cost:          persistence.charge.cost,
		IP:            persistence.ip,
		UserID:        persistence.app.UserID,
	}
	if err := tx.Create(&log).Error; err != nil {
		return nil, err
	}
	return offlineTokens, nil
}

type deviceSwitchCharge struct {
	method             string
	cost               int
	freeQuotaValue     interface{}
	balanceTimeValue   interface{}
	balancePointsValue interface{}
	updates            map[string]interface{}
}

func (s *SessionService) prepareDeviceSwitchCharge(tx *gorm.DB, app *models.App, user *models.LicenseUser, newDeviceID, unbindCardCode string, now time.Time) (*deviceSwitchCharge, error) {
	dailyLimited := app.MaxUnbindsDaily > 0 && user.UnbindCountToday >= app.MaxUnbindsDaily
	if charge, available := s.prepareDeviceSwitchQuotaCharge(user, newDeviceID, now, dailyLimited); available {
		return charge, nil
	}
	if charge, available := s.prepareDeviceSwitchBalanceCharge(app, user, newDeviceID, now, dailyLimited); available {
		return charge, nil
	}
	return s.claimDeviceSwitchCard(tx, app, user, unbindCardCode, newDeviceID, now)
}

func (s *SessionService) prepareDeviceSwitchQuotaCharge(user *models.LicenseUser, newDeviceID string, now time.Time, dailyLimited bool) (*deviceSwitchCharge, bool) {
	if user.UnbindQuota <= 0 || dailyLimited {
		return nil, false
	}
	charge := newDeviceSwitchCharge(user, newDeviceID, now)
	charge.method = "free_quota"
	charge.updates["unbind_quota"] = gorm.Expr("unbind_quota - ?", 1)
	charge.freeQuotaValue = user.UnbindQuota - 1
	return charge, true
}

func (s *SessionService) prepareDeviceSwitchBalanceCharge(app *models.App, user *models.LicenseUser, newDeviceID string, now time.Time, dailyLimited bool) (*deviceSwitchCharge, bool) {
	if dailyLimited || !s.deviceSwitchBalanceEnough(app, user) {
		return nil, false
	}
	charge := newDeviceSwitchCharge(user, newDeviceID, now)
	charge.method = "balance"
	if app.UnbindCostTime > 0 {
		charge.updates["balance_time"] = gorm.Expr("balance_time - ?", app.UnbindCostTime)
		charge.balanceTimeValue = user.BalanceTime - app.UnbindCostTime
		charge.cost += app.UnbindCostTime
	}
	if app.UnbindCost > 0 && !user.IsUnlimitedPoints {
		charge.updates["balance_points"] = gorm.Expr("balance_points - ?", app.UnbindCost)
		charge.balancePointsValue = user.BalancePoints - app.UnbindCost
		charge.cost += app.UnbindCost
	}
	return charge, true
}

func newDeviceSwitchCharge(user *models.LicenseUser, newDeviceID string, now time.Time) *deviceSwitchCharge {
	return &deviceSwitchCharge{updates: map[string]interface{}{
		"device_id":          newDeviceID,
		"unbind_count_today": user.UnbindCountToday + 1,
		"last_unbind_at":     now,
	}}
}

func (s *SessionService) claimDeviceSwitchCard(tx *gorm.DB, app *models.App, user *models.LicenseUser, unbindCardCode, newDeviceID string, now time.Time) (*deviceSwitchCharge, error) {
	if unbindCardCode == "" {
		tx.Rollback()
		return nil, fmt.Errorf("余额不足，请提供解绑卡")
	}
	var card models.Card
	if err := tx.Where("app_id = ? AND code = ?", app.AppID, unbindCardCode).First(&card).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("解绑卡不存在")
	}
	if card.UsageType != models.CardUsageUnbind {
		tx.Rollback()
		return nil, fmt.Errorf("此卡密不支持设备换绑")
	}
	if card.Status != models.CardStatusUnused {
		tx.Rollback()
		return nil, fmt.Errorf("解绑卡已使用或不可用")
	}
	if card.ExpiresAt != nil && card.ExpiresAt.Before(now) {
		tx.Rollback()
		persisted, err := persistExpiredUnusedCard(s.db, &card, now)
		if err != nil {
			return nil, fmt.Errorf("更新解绑卡过期状态失败: %w", err)
		}
		if !persisted {
			return nil, fmt.Errorf("解绑卡已使用或不可用")
		}
		return nil, fmt.Errorf("解绑卡已过期")
	}
	claim := tx.Model(&models.Card{}).
		Where("card_id = ? AND status = ?", card.CardID, models.CardStatusUnused).
		Updates(map[string]interface{}{
			"status":  models.CardStatusRecharged,
			"used_by": user.UserID,
			"used_at": now,
		})
	if claim.Error != nil {
		tx.Rollback()
		return nil, claim.Error
	}
	if claim.RowsAffected == 0 {
		tx.Rollback()
		return nil, fmt.Errorf("解绑卡已使用或不可用")
	}
	if err := completeShopOrderForCardTx(tx, card.CardID, now); err != nil {
		tx.Rollback()
		return nil, err
	}
	charge := newDeviceSwitchCharge(user, newDeviceID, now)
	charge.method = "unbind_card"
	return charge, nil
}

func (s *SessionService) validateLoginCard(appID, code string, now time.Time) (*models.Card, *models.LicenseUser, error) {
	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ?", appID, code).First(&card).Error; err != nil {
		return nil, nil, fmt.Errorf("卡密不存在")
	}

	if card.UsageType != models.CardUsageLogin {
		return nil, nil, fmt.Errorf("此卡密不支持登录")
	}

	switch card.Status {
	case models.CardStatusUnused:
	case models.CardStatusBound:
		if card.UsedBy != nil {
			var user models.LicenseUser
			if err := s.db.Where(sessionUserIDCondition, *card.UsedBy).First(&user).Error; err == nil {
				return &card, &user, nil
			}
		}
		return &card, nil, nil
	case models.CardStatusRecharged:
		return nil, nil, fmt.Errorf("充值卡不可用于登录")
	case models.CardStatusExpired:
		return nil, nil, fmt.Errorf("卡密已过期")
	case models.CardStatusDisabled:
		return nil, nil, fmt.Errorf("卡密已被禁用")
	default:
		return nil, nil, fmt.Errorf("卡密状态异常")
	}

	if card.ExpiresAt != nil && card.ExpiresAt.Before(now) {
		return nil, nil, fmt.Errorf("卡密已过期")
	}

	return &card, nil, nil
}

func (s *SessionService) adminSessionAppIDs(userID, appID string) ([]string, error) {
	if appID != "" {
		var ownedAppID string
		if err := s.db.Model(&models.App{}).
			Where("app_id = ? AND user_id = ?", appID, userID).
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

func (s *SessionService) deviceSwitchBalanceEnough(app *models.App, user *models.LicenseUser) bool {
	if app.UnbindCostTime > 0 && user.BalanceTime < app.UnbindCostTime {
		return false
	}
	if app.UnbindCost > 0 && !user.IsUnlimitedPoints && user.BalancePoints < app.UnbindCost {
		return false
	}
	return true
}
