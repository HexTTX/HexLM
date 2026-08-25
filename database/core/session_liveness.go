/******************************************************************************
 *  File: database/core/session_liveness.go
 *  Description: Core database for session, exposing CountLiveOnlineSessions, ExpireStaleOnlineSessions
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-14
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"errors"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

const defaultSessionHeartbeatIntervalSeconds = 60
const sessionLivenessBatchSize = 100

const sessionLivenessOnlineStatusCondition = "sessions.status = ?"
const sessionLivenessNonAdminAppCondition = "sessions.app_id <> ?"

type staleSessionSnapshot struct {
	SessionID       string
	LastHeartbeatAt time.Time
}

// CountLiveOnlineSessions counts sessions whose latest heartbeat remains within
// twice their app's effective heartbeat interval.
func CountLiveOnlineSessions(db *gorm.DB, databaseType string, now time.Time) (int64, error) {
	query, err := liveOnlineSessionQuery(db, databaseType, now)
	if err != nil {
		return 0, err
	}

	var count int64
	err = query.Count(&count).Error
	return count, err
}

// ExpireStaleOnlineSessions marks sessions outside their heartbeat window
// offline while retaining their historical records.
func ExpireStaleOnlineSessions(db *gorm.DB, databaseType string, now time.Time) (int64, error) {
	if db == nil {
		return 0, errors.New("session liveness requires database")
	}
	if now.IsZero() {
		now = time.Now()
	}

	coarseCutoff, err := sessionLivenessCoarseCutoff(db, now)
	if err != nil {
		return 0, err
	}

	staleSessions, err := staleOnlineSessions(db, databaseType, now, coarseCutoff)
	if err != nil {
		return 0, err
	}
	if len(staleSessions) == 0 {
		return 0, nil
	}

	var expired int64
	for _, stale := range staleSessions {
		result := db.Model(&models.Session{}).
			Where("session_id = ? AND status = ? AND last_heartbeat_at <= ?",
				stale.SessionID, models.SessionStatusOnline, stale.LastHeartbeatAt).
			Update("status", models.SessionStatusOffline)
		if result.Error != nil {
			return expired, result.Error
		}
		expired += result.RowsAffected
	}
	return expired, nil
}

func liveOnlineSessionQuery(db *gorm.DB, databaseType string, now time.Time) (*gorm.DB, error) {
	if db == nil {
		return nil, errors.New("session liveness requires database")
	}
	if now.IsZero() {
		now = time.Now()
	}
	coarseCutoff, err := sessionLivenessCoarseCutoff(db, now)
	if err != nil {
		return nil, err
	}

	query := db.Model(&models.Session{}).
		Joins("LEFT JOIN apps ON apps.app_id = sessions.app_id").
		Where(sessionLivenessOnlineStatusCondition, models.SessionStatusOnline).
		Where(sessionLivenessNonAdminAppCondition, models.AdminConsoleAppID).
		Where("sessions.last_heartbeat_at > ?", coarseCutoff)

	condition, args := sessionLiveOnlineCondition(databaseType, now)
	return query.Where(condition, args...), nil
}

func staleOnlineSessions(db *gorm.DB, databaseType string, now, coarseCutoff time.Time) ([]staleSessionSnapshot, error) {
	baseQuery := db.Model(&models.Session{}).
		Where(sessionLivenessOnlineStatusCondition, models.SessionStatusOnline).
		Where(sessionLivenessNonAdminAppCondition, models.AdminConsoleAppID)

	staleSessions := make([]staleSessionSnapshot, 0, sessionLivenessBatchSize)
	if err := baseQuery.
		Where("sessions.last_heartbeat_at <= ?", coarseCutoff).
		Order("sessions.last_heartbeat_at ASC").
		Limit(sessionLivenessBatchSize).
		Select("sessions.session_id, sessions.last_heartbeat_at").
		Find(&staleSessions).Error; err != nil {
		return nil, err
	}
	if len(staleSessions) == sessionLivenessBatchSize {
		return staleSessions, nil
	}

	condition, args := sessionLiveOnlineCondition(databaseType, now)
	remaining := sessionLivenessBatchSize - len(staleSessions)
	var boundaryStaleSessions []staleSessionSnapshot
	if err := db.Model(&models.Session{}).
		Joins("LEFT JOIN apps ON apps.app_id = sessions.app_id").
		Where(sessionLivenessOnlineStatusCondition, models.SessionStatusOnline).
		Where(sessionLivenessNonAdminAppCondition, models.AdminConsoleAppID).
		Where("sessions.last_heartbeat_at > ?", coarseCutoff).
		Where("NOT ("+condition+")", args...).
		Order("sessions.last_heartbeat_at ASC").
		Limit(remaining).
		Select("sessions.session_id, sessions.last_heartbeat_at").
		Find(&boundaryStaleSessions).Error; err != nil {
		return nil, err
	}
	return append(staleSessions, boundaryStaleSessions...), nil
}

func sessionLivenessCoarseCutoff(db *gorm.DB, now time.Time) (time.Time, error) {
	var apps []models.App
	if err := db.Table((models.App{}).TableName()).
		Select("heartbeat_interval", "adaptive_heartbeat", "max_heartbeat").
		Where("app_id <> ?", models.AdminConsoleAppID).
		Find(&apps).Error; err != nil {
		return time.Time{}, err
	}

	maximumInterval := defaultSessionHeartbeatIntervalSeconds
	for _, app := range apps {
		interval := effectiveSessionHeartbeatInterval(app)
		if interval > maximumInterval {
			maximumInterval = interval
		}
	}
	return now.Add(-2 * time.Duration(maximumInterval) * time.Second), nil
}

func effectiveSessionHeartbeatInterval(app models.App) int {
	if app.AdaptiveHeartbeat && app.MaxHeartbeat > 0 {
		return app.MaxHeartbeat
	}
	if app.HeartbeatInterval > 0 {
		return app.HeartbeatInterval
	}
	return defaultSessionHeartbeatIntervalSeconds
}

func sessionLiveOnlineCondition(databaseType string, now time.Time) (string, []interface{}) {

	databaseType = strings.ToLower(strings.TrimSpace(databaseType))
	adaptiveHeartbeat := "apps.adaptive_heartbeat = 1"
	if databaseType == "postgres" || databaseType == "postgresql" {
		adaptiveHeartbeat = "apps.adaptive_heartbeat = TRUE"
	}
	intervalSQL := "CASE WHEN " + adaptiveHeartbeat + " AND apps.max_heartbeat > 0 THEN apps.max_heartbeat WHEN apps.heartbeat_interval > 0 THEN apps.heartbeat_interval ELSE ? END"
	if databaseType == "mysql" {
		return "sessions.last_heartbeat_at > TIMESTAMPADD(SECOND, -2 * (" + intervalSQL + "), ?)", []interface{}{defaultSessionHeartbeatIntervalSeconds, now}
	}
	if databaseType == "postgres" || databaseType == "postgresql" {
		return "sessions.last_heartbeat_at > ? - (INTERVAL '1 second' * 2 * (" + intervalSQL + "))", []interface{}{now, defaultSessionHeartbeatIntervalSeconds}
	}
	return "julianday(sessions.last_heartbeat_at) > julianday(?) - (2.0 * (" + intervalSQL + ") / 86400.0)", []interface{}{now, defaultSessionHeartbeatIntervalSeconds}
}
