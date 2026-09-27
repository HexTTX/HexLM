/******************************************************************************
 *  File: database/core/session_cache_edge_coverage_test.go
 *  Description: Supplementary coverage tests for session_cache_edge
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"errors"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type sessionCacheErrorBackend struct {
	values     map[string]string
	getErr     error
	setErr     error
	deleteErr  error
	setCalls   int
	deleteCall int
}

func (c *sessionCacheErrorBackend) Get(key string) (string, error) {
	if c.getErr != nil {
		return "", c.getErr
	}
	return c.values[key], nil
}

func (c *sessionCacheErrorBackend) Set(key, value string, _ time.Duration) error {
	c.setCalls++
	if c.setErr != nil {
		return c.setErr
	}
	c.values[key] = value
	return nil
}

func (c *sessionCacheErrorBackend) Delete(key string) error {
	c.deleteCall++
	if c.deleteErr != nil {
		return c.deleteErr
	}
	delete(c.values, key)
	return nil
}

func TestSessionCacheReturnsAuthoritativeOnlineCacheHit(t *testing.T) {
	cache := setupSessionCacheTest(t)
	now := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	session := models.Session{
		SessionID: "session-cache-hit", AppID: "app", UserID: "user", SessionToken: "token-cache-hit",
		DeviceID: "device", DeviceInfo: "browser", IP: "127.0.0.1", LastHeartbeatAt: now,
		LastSettledAt: now.Add(-time.Minute), Status: models.SessionStatusOnline,
	}
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&session).Error)
	payload := newSessionCachePayload(&session)
	payload.LastHeartbeatAt = now.Add(-time.Hour)
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	cache.values[SessionCachePrefix+session.SessionToken] = string(raw)
	require.NoError(t, DB.Model(&models.Session{}).Where("session_id = ?", session.SessionID).Update("last_heartbeat_at", now).Error)

	result, err := GetSessionByToken(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, session.SessionID, result.SessionID)
	require.Equal(t, now.Unix(), result.LastHeartbeatAt.Unix())
	require.Equal(t, models.SessionStatusOnline, result.Status)
	require.Equal(t, session.LastSettledAt.Unix(), result.LastSettledAt.Unix())
}

func TestSessionCacheRejectsMalformedOrMismatchedEntries(t *testing.T) {
	cache := setupSessionCacheTest(t)
	session := models.Session{SessionID: "session-cache-invalid", AppID: "app", UserID: "user", SessionToken: "token-cache-invalid", Status: models.SessionStatusOnline}
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&session).Error)
	key := SessionCachePrefix + session.SessionToken

	for _, value := range []string{"{", `{"session_token":"other","session_id":"id"}`, `{"session_token":"token-cache-invalid"}`} {
		cache.values[key] = value
		result, err := GetSessionByToken(session.SessionToken)
		require.NoError(t, err)
		require.Equal(t, session.SessionID, result.SessionID)
		var refreshed sessionCachePayload
		require.NoError(t, json.Unmarshal([]byte(cache.values[key]), &refreshed))
		require.Equal(t, session.SessionID, refreshed.SessionID)
		require.Equal(t, session.SessionToken, refreshed.SessionToken)
	}
}

func TestSessionCacheValidationAndBackendErrors(t *testing.T) {
	setupSessionCacheTest(t)
	testDB := DB
	oldDB, oldCache := DB, Cache
	t.Cleanup(func() { DB, Cache = oldDB, oldCache })

	DB = nil
	Cache = nil
	_, err := GetSessionByToken("token")
	require.EqualError(t, err, "session database is required")
	require.EqualError(t, UpdateSessionCache(nil), "session is required")

	Cache = &sessionCacheErrorBackend{values: map[string]string{}}
	DB = testDB
	require.Error(t, UpdateSessionCache(&models.Session{SessionID: "id", SessionToken: "token"}))
	DB = nil
	require.EqualError(t, UpdateSessionCache(&models.Session{SessionID: "id", SessionToken: "token"}), "session database is required")
	DB = oldDB
	require.EqualError(t, UpdateSessionCache(&models.Session{SessionID: "", SessionToken: "token"}), "session identity is required")
	require.EqualError(t, UpdateSessionCache(&models.Session{SessionID: "id", SessionToken: ""}), "session identity is required")
}

func TestSessionCacheHandlesAuthoritativeLookupAndWriteFailures(t *testing.T) {
	setupSessionCacheTest(t)
	session := models.Session{SessionID: "session-cache-errors", AppID: "app", UserID: "user", SessionToken: "token-cache-errors", Status: models.SessionStatusOnline}
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&session).Error)

	backend := &sessionCacheErrorBackend{values: map[string]string{}, getErr: errors.New("cache unavailable")}
	Cache = backend
	_, err := GetSessionByToken(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, 1, backend.setCalls)

	require.NoError(t, DB.Model(&models.Session{}).Where("session_id = ?", session.SessionID).Update("status", models.SessionStatusOffline).Error)
	backend.getErr = nil
	backend.values[SessionCachePrefix+session.SessionToken] = `{"session_id":"session-cache-errors","session_token":"token-cache-errors","status":"online"}`
	_, err = GetSessionByToken(session.SessionToken)
	require.NoError(t, err)
	require.Equal(t, 1, backend.deleteCall)

	backend.setErr = errors.New("cache write failed")
	require.NoError(t, DB.Model(&models.Session{}).Where("session_id = ?", session.SessionID).Update("status", models.SessionStatusOnline).Error)
	require.EqualError(t, UpdateSessionCache(&session), "cache write failed")
}

func TestDeleteSessionCacheIsSafeWithoutBackend(t *testing.T) {
	oldCache := Cache
	t.Cleanup(func() { Cache = oldCache })
	Cache = nil
	DeleteSessionCache("missing")
}

func TestSessionCachePayloadRoundTripPreservesRuntimeFields(t *testing.T) {
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	payload := sessionCachePayload{
		SessionID: "id", CreatedAt: now, AppID: "app", UserID: "user", SessionToken: "token",
		DeviceID: "device", DeviceInfo: "info", IP: "127.0.0.1", LastHeartbeatAt: now.Add(time.Minute),
		LastSettledAt: now.Add(2 * time.Minute), Status: models.SessionStatusOnline,
	}
	result := payload.session()
	require.Equal(t, payload.SessionID, result.SessionID)
	require.Equal(t, payload.CreatedAt, result.CreatedAt)
	require.Equal(t, payload.AppID, result.AppID)
	require.Equal(t, payload.UserID, result.UserID)
	require.Equal(t, payload.SessionToken, result.SessionToken)
	require.Equal(t, payload.DeviceID, result.DeviceID)
	require.Equal(t, payload.DeviceInfo, result.DeviceInfo)
	require.Equal(t, payload.IP, result.IP)
	require.Equal(t, payload.LastHeartbeatAt, result.LastHeartbeatAt)
	require.Equal(t, payload.LastSettledAt, result.LastSettledAt)
	require.Equal(t, payload.Status, result.Status)
}
