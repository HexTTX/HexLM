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
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

var (
	ErrSessionInsufficientBalance  = errors.New("insufficient balance")
	ErrSessionUnbindQuotaExhausted = errors.New("unbind quota exhausted")
)

const (
	sessionUserIDCondition = serviceUserIDScope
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
		Select("sessions.*, credentials.user_name AS username, ROW_NUMBER() OVER (PARTITION BY sessions.app_id, sessions.user_id ORDER BY sessions.last_heartbeat_at DESC, sessions.session_id DESC) AS session_rank")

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

// FindEndUser loads the identity whose sessions an administrator wants to end.
func (s *SessionService) FindEndUser(endUserID string) (*models.EndUser, error) {
	var endUser models.EndUser
	if err := s.db.Where("end_user_id = ?", endUserID).Take(&endUser).Error; err != nil {
		return nil, err
	}
	return &endUser, nil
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

// GetSessionByID 根据ID获取会话
func (s *SessionService) GetSessionByID(sessionID string) (*models.Session, error) {
	var session models.Session
	if err := s.db.Where(serviceSessionIDScope, sessionID).First(&session).Error; err != nil {
		return nil, err
	}
	return &session, nil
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
		Select("sessions.*, credentials.user_name AS username").
		Joins(adminSessionEndUserJoin).
		Joins(adminSessionCredentialJoin).
		Where("sessions.app_id IN ?", appIDs)
}

func (s *SessionService) adminSessionModelQuery(appIDs []string) *gorm.DB {
	return s.db.Model(&models.Session{}).
		Joins(adminSessionEndUserJoin).
		Where("sessions.app_id IN ?", appIDs)
}

// Terminal sessions belong to identities; only an account identity has a user name to show.
const (
	adminSessionEndUserJoin    = "INNER JOIN end_users ON sessions.user_id = end_users.end_user_id AND sessions.app_id = end_users.app_id"
	adminSessionCredentialJoin = "LEFT JOIN credentials ON credentials.end_user_id = end_users.end_user_id"
)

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
	return query.Where("credentials.user_name LIKE ? OR sessions.device_id LIKE ? OR sessions.ip LIKE ?", likeKeyword, likeKeyword, likeKeyword)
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
