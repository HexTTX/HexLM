/******************************************************************************
 *  File: database/core/session_cache.go
 *  Description: Core database for session, exposing GetSessionByToken, UpdateSessionCache, DeleteSessionCache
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

package core

import (
	"encoding/json"
	"errors"
	"time"

	"hexlm/database/models"
)

const (
	SessionCachePrefix = "session:token:"
	SessionCacheTTL    = 2 * time.Minute // 心跳间隔的2倍
)

const sessionRuntimeSelectColumns = "session_id, created_at, app_id, user_id, session_token, device_id, device_info, ip, last_heartbeat_at, last_settled_at, status"

// sessionCachePayload keeps the token in the private cache representation even
// though models.Session intentionally omits it from public JSON responses.
type sessionCachePayload struct {
	SessionID       string    `json:"session_id"`
	CreatedAt       time.Time `json:"created_at"`
	AppID           string    `json:"app_id"`
	UserID          string    `json:"user_id"`
	SessionToken    string    `json:"session_token"`
	DeviceID        string    `json:"device_id"`
	DeviceInfo      string    `json:"device_info"`
	IP              string    `json:"ip"`
	LastHeartbeatAt time.Time `json:"last_heartbeat_at"`
	LastSettledAt   time.Time `json:"last_settled_at"`
	Status          string    `json:"status"`
}

func newSessionCachePayload(session *models.Session) sessionCachePayload {
	return sessionCachePayload{
		SessionID:       session.SessionID,
		CreatedAt:       session.CreatedAt,
		AppID:           session.AppID,
		UserID:          session.UserID,
		SessionToken:    session.SessionToken,
		DeviceID:        session.DeviceID,
		DeviceInfo:      session.DeviceInfo,
		IP:              session.IP,
		LastHeartbeatAt: session.LastHeartbeatAt,
		LastSettledAt:   session.LastSettledAt,
		Status:          session.Status,
	}
}

func (payload sessionCachePayload) session() models.Session {
	return models.Session{
		SessionID:       payload.SessionID,
		CreatedAt:       payload.CreatedAt,
		AppID:           payload.AppID,
		UserID:          payload.UserID,
		SessionToken:    payload.SessionToken,
		DeviceID:        payload.DeviceID,
		DeviceInfo:      payload.DeviceInfo,
		IP:              payload.IP,
		LastHeartbeatAt: payload.LastHeartbeatAt,
		LastSettledAt:   payload.LastSettledAt,
		Status:          payload.Status,
	}
}

// GetSessionByToken 通过令牌获取会话（带缓存）
func GetSessionByToken(token string) (*models.Session, error) {
	if DB == nil {
		return nil, errors.New("session database is required")
	}
	cacheKey := SessionCachePrefix + token

	if session, ok := getCachedSession(cacheKey, token); ok {
		return session, nil
	}

	var session models.Session
	if err := DB.
		Select(sessionRuntimeSelectColumns).
		Where("session_token = ?", token).
		First(&session).Error; err != nil {
		return nil, err
	}

	cacheSessionIfOnline(cacheKey, &session)

	return &session, nil
}

func getCachedSession(cacheKey, token string) (*models.Session, bool) {
	if Cache == nil {
		return nil, false
	}
	cached, err := Cache.Get(cacheKey)
	if err != nil || cached == "" {
		return nil, false
	}

	var payload sessionCachePayload
	if err := json.Unmarshal([]byte(cached), &payload); err != nil || payload.SessionToken != token || payload.SessionID == "" {
		cacheDeleteBestEffort(cacheKey, "session")
		return nil, false
	}

	var authoritative struct {
		SessionID       string
		SessionToken    string
		LastHeartbeatAt time.Time
		Status          string
	}
	if err := DB.Model(&models.Session{}).
		Select("session_id, session_token, last_heartbeat_at, status").
		Where("session_id = ? AND session_token = ?", payload.SessionID, token).
		First(&authoritative).Error; err != nil || authoritative.Status != models.SessionStatusOnline {
		cacheDeleteBestEffort(cacheKey, "session")
		return nil, false
	}

	session := payload.session()
	session.LastHeartbeatAt = authoritative.LastHeartbeatAt
	session.Status = authoritative.Status
	return &session, true
}

func cacheSessionIfOnline(cacheKey string, session *models.Session) {
	if session.Status != models.SessionStatusOnline {
		return
	}
	data, err := json.Marshal(newSessionCachePayload(session)) // #nosec G117 -- private cache payload requires the session token for identity validation
	if err == nil {
		cacheSetBestEffort(cacheKey, string(data), "session", SessionCacheTTL)
	}
}

// UpdateSessionCache 更新会话缓存（心跳时调用）。
func UpdateSessionCache(session *models.Session) error {
	if session == nil {
		return errors.New("session is required")
	}
	if Cache == nil {
		return nil
	}
	if session.SessionID == "" || session.SessionToken == "" {
		return errors.New("session identity is required")
	}
	if DB == nil {
		return errors.New("session database is required")
	}
	var authoritative struct {
		SessionID    string
		SessionToken string
		Status       string
	}
	if err := DB.Model(&models.Session{}).
		Select("session_id, session_token, status").
		Where("session_id = ? AND session_token = ?", session.SessionID, session.SessionToken).
		First(&authoritative).Error; err != nil {
		return err
	}
	if authoritative.Status != models.SessionStatusOnline {
		return nil
	}

	data, err := json.Marshal(newSessionCachePayload(session)) // #nosec G117 -- private cache payload requires the session token for identity validation
	if err != nil {
		return err
	}
	return Cache.Set(SessionCachePrefix+session.SessionToken, string(data), SessionCacheTTL)
}

// DeleteSessionCache 删除会话缓存（登出时调用）
func DeleteSessionCache(token string) {
	if Cache != nil {
		cacheDeleteBestEffort(SessionCachePrefix+token, "session")
	}
}
