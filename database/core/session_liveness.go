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
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"gorm.io/gorm"
)

const sessionLivenessBatchSize = 100

const sessionLivenessOnlineStatusCondition = "sessions.status = ?"
const sessionLivenessNonAdminAppCondition = "sessions.app_id <> ?"

type staleSessionSnapshot struct {
	SessionID       string
	LastHeartbeatAt time.Time
}

// SessionOnlineCutoff is the oldest heartbeat that still keeps a terminal session online: twice
// the platform heartbeat interval before now. Every online count and status reads this window.
func SessionOnlineCutoff(now time.Time) time.Time {
	if now.IsZero() {
		now = time.Now()
	}
	return now.Add(-2 * config.GetTerminalHeartbeatInterval())
}

// CountLiveOnlineSessions counts sessions whose latest heartbeat remains within
// twice the platform heartbeat interval.
func CountLiveOnlineSessions(db *gorm.DB, now time.Time) (int64, error) {
	if db == nil {
		return 0, errors.New("session liveness requires database")
	}
	var count int64
	err := db.Model(&models.Session{}).
		Where(sessionLivenessOnlineStatusCondition, models.SessionStatusOnline).
		Where(sessionLivenessNonAdminAppCondition, models.AdminConsoleAppID).
		Where("sessions.last_heartbeat_at > ?", SessionOnlineCutoff(now)).
		Count(&count).Error
	return count, err
}

// ExpireStaleOnlineSessions marks sessions outside the heartbeat window
// offline while retaining their historical records.
func ExpireStaleOnlineSessions(db *gorm.DB, now time.Time) (int64, error) {
	if db == nil {
		return 0, errors.New("session liveness requires database")
	}

	staleSessions := make([]staleSessionSnapshot, 0, sessionLivenessBatchSize)
	if err := db.Model(&models.Session{}).
		Where(sessionLivenessOnlineStatusCondition, models.SessionStatusOnline).
		Where(sessionLivenessNonAdminAppCondition, models.AdminConsoleAppID).
		Where("sessions.last_heartbeat_at <= ?", SessionOnlineCutoff(now)).
		Order("sessions.last_heartbeat_at ASC").
		Limit(sessionLivenessBatchSize).
		Select("sessions.session_id, sessions.last_heartbeat_at").
		Find(&staleSessions).Error; err != nil {
		return 0, err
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
