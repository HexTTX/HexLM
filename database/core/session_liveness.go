package core

import (
	"errors"
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

const defaultSessionHeartbeatIntervalSeconds = 60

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

	liveQuery, err := liveOnlineSessionQuery(db, databaseType, now)
	if err != nil {
		return 0, err
	}

	var liveSessionIDs []string
	if err := liveQuery.Select("sessions.session_id").Pluck("sessions.session_id", &liveSessionIDs).Error; err != nil {
		return 0, err
	}

	staleQuery := db.Model(&models.Session{}).
		Where("status = ?", models.SessionStatusOnline).
		Where("app_id <> ?", models.AdminConsoleAppID)
	if len(liveSessionIDs) > 0 {
		staleQuery = staleQuery.Where("session_id NOT IN ?", liveSessionIDs)
	}
	result := staleQuery.Update("status", models.SessionStatusOffline)
	return result.RowsAffected, result.Error
}

func liveOnlineSessionQuery(db *gorm.DB, databaseType string, now time.Time) (*gorm.DB, error) {
	if db == nil {
		return nil, errors.New("session liveness requires database")
	}
	if now.IsZero() {
		now = time.Now()
	}

	query := db.Model(&models.Session{}).
		Joins("LEFT JOIN apps ON apps.app_id = sessions.app_id").
		Where("sessions.status = ?", models.SessionStatusOnline).
		Where("sessions.app_id <> ?", models.AdminConsoleAppID)

	databaseType = strings.ToLower(strings.TrimSpace(databaseType))
	adaptiveHeartbeat := "apps.adaptive_heartbeat = 1"
	if databaseType == "postgres" || databaseType == "postgresql" {
		adaptiveHeartbeat = "apps.adaptive_heartbeat = TRUE"
	}
	intervalSQL := "CASE WHEN " + adaptiveHeartbeat + " AND apps.max_heartbeat > 0 THEN apps.max_heartbeat WHEN apps.heartbeat_interval > 0 THEN apps.heartbeat_interval ELSE ? END"
	if databaseType == "mysql" {
		return query.Where("sessions.last_heartbeat_at > TIMESTAMPADD(SECOND, -2 * ("+intervalSQL+"), ?)", defaultSessionHeartbeatIntervalSeconds, now), nil
	}
	if databaseType == "postgres" || databaseType == "postgresql" {
		return query.Where("sessions.last_heartbeat_at > ? - (INTERVAL '1 second' * 2 * ("+intervalSQL+"))", now, defaultSessionHeartbeatIntervalSeconds), nil
	}
	return query.Where("julianday(sessions.last_heartbeat_at) > julianday(?) - (2.0 * ("+intervalSQL+") / 86400.0)", now, defaultSessionHeartbeatIntervalSeconds), nil
}
