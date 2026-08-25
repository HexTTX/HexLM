/******************************************************************************
 *  File: database/core/session_cache_test.go
 *  Description: Unit tests for session_cache module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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
	"encoding/json"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSessionCacheTest(t *testing.T) *testCache {
	t.Helper()

	oldDB := DB
	oldCache := Cache

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Session{}))
	DB = db
	cache := &testCache{values: map[string]string{}}
	Cache = cache

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		DB = oldDB
		Cache = oldCache
	})

	return cache
}

func TestGetSessionByTokenLoadsOnlyRuntimeFields(t *testing.T) {
	cache := setupSessionCacheTest(t)
	now := time.Date(2026, 5, 6, 10, 30, 0, 0, time.UTC)
	session := models.Session{
		SessionID:       "session-runtime-fields",
		AppID:           "app-runtime-fields",
		UserID:          "user-runtime-fields",
		SessionToken:    "token-runtime-fields",
		DeviceID:        "device-runtime-fields",
		DeviceInfo:      "Windows 11",
		IP:              "127.0.0.1",
		UserAgent:       "cold-user-agent",
		LastHeartbeatAt: now,
		LastSettledAt:   now.Add(-time.Minute),
		Status:          models.SessionStatusOnline,
	}
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&session).Error)

	result, err := GetSessionByToken(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, session.SessionID, result.SessionID)
	require.Equal(t, session.AppID, result.AppID)
	require.Equal(t, session.UserID, result.UserID)
	require.Equal(t, session.SessionToken, result.SessionToken)
	require.Equal(t, session.DeviceID, result.DeviceID)
	require.Equal(t, session.DeviceInfo, result.DeviceInfo)
	require.Equal(t, session.IP, result.IP)
	require.Equal(t, session.LastHeartbeatAt.Unix(), result.LastHeartbeatAt.Unix())
	require.Equal(t, session.LastSettledAt.Unix(), result.LastSettledAt.Unix())
	require.Equal(t, session.Status, result.Status)
	require.Empty(t, result.UserAgent)
	require.True(t, result.UpdatedAt.IsZero())

	var cached models.Session
	require.NoError(t, json.Unmarshal([]byte(cache.values[SessionCachePrefix+session.SessionToken]), &cached))
	// SessionToken is intentionally omitted from public model JSON, but must be
	// retained by the private cache payload for cache-hit identity validation.
	var cachedPayload sessionCachePayload
	require.NoError(t, json.Unmarshal([]byte(cache.values[SessionCachePrefix+session.SessionToken]), &cachedPayload))
	require.Equal(t, session.SessionToken, cachedPayload.SessionToken)
	require.Empty(t, cached.UserAgent)
	require.True(t, cached.UpdatedAt.IsZero())
}

func TestGetSessionByTokenRejectsCachedRevokedSession(t *testing.T) {
	cache := setupSessionCacheTest(t)
	now := time.Date(2026, 5, 6, 10, 30, 0, 0, time.UTC)
	session := models.Session{
		SessionID:       "session-revoked-cache",
		AppID:           "app-revoked-cache",
		UserID:          "user-revoked-cache",
		SessionToken:    "token-revoked-cache",
		LastHeartbeatAt: now,
		Status:          models.SessionStatusOffline,
	}
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&session).Error)
	payload := newSessionCachePayload(&session)
	payload.Status = models.SessionStatusOnline
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	cache.values[SessionCachePrefix+session.SessionToken] = string(raw)

	result, err := GetSessionByToken(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, models.SessionStatusOffline, result.Status)
	require.NotContains(t, cache.values, SessionCachePrefix+session.SessionToken)
}

func TestUpdateSessionCacheSkipsRevokedSessionAndPreservesToken(t *testing.T) {
	cache := setupSessionCacheTest(t)
	session := models.Session{
		SessionID:    "session-update-cache",
		AppID:        "app-update-cache",
		UserID:       "user-update-cache",
		SessionToken: "token-update-cache",
		Status:       models.SessionStatusOffline,
	}
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&session).Error)
	require.NoError(t, UpdateSessionCache(&session))
	require.Empty(t, cache.values)

	require.NoError(t, DB.Model(&models.Session{}).Where("session_id = ?", session.SessionID).Update("status", models.SessionStatusOnline).Error)
	require.NoError(t, UpdateSessionCache(&session))
	var payload sessionCachePayload
	require.NoError(t, json.Unmarshal([]byte(cache.values[SessionCachePrefix+session.SessionToken]), &payload))
	require.Equal(t, session.SessionToken, payload.SessionToken)
}
