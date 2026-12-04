/******************************************************************************
 *  File: api/login_captcha_lock.go
 *  Description: HTTP API handlers for login / captcha, providing loginCaptchaLockConfig and related types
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

package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"strconv"
	"strings"
	"time"
)

const (
	defaultLoginCaptchaLockEnabled        = true
	defaultLoginCaptchaLockUserIPWindow   = 300
	defaultLoginCaptchaLockUserIPMaxFails = 5
	defaultLoginCaptchaLockUserIPSeconds  = 900
	defaultLoginCaptchaLockIPWindow       = 300
	defaultLoginCaptchaLockIPMaxFails     = 20
	defaultLoginCaptchaLockIPSeconds      = 900
)

type loginCaptchaLockConfig struct {
	Enabled            bool
	UserIPWindow       time.Duration
	UserIPMaxFails     int
	UserIPLockDuration time.Duration
	IPWindow           time.Duration
	IPMaxFails         int
	IPLockDuration     time.Duration
}

type loginCaptchaLockResult struct {
	Locked     bool
	RetryAfter int
	// Unavailable is a lock that could not be read because shared state is down; the login is
	// refused rather than let through unchecked.
	Unavailable bool
}

func normalizeLoginCaptchaUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func getLoginCaptchaLockConfig() loginCaptchaLockConfig {
	values := GetConfigValues(
		models.ConfigLoginCaptchaLockEnabled,
		models.ConfigLoginCaptchaLockUserIPWindowSeconds,
		models.ConfigLoginCaptchaLockUserIPMaxFails,
		models.ConfigLoginCaptchaLockUserIPLockSeconds,
		models.ConfigLoginCaptchaLockIPWindowSeconds,
		models.ConfigLoginCaptchaLockIPMaxFails,
		models.ConfigLoginCaptchaLockIPLockSeconds,
	)
	return loginCaptchaLockConfig{
		Enabled:            parseBoolConfigValue(values[models.ConfigLoginCaptchaLockEnabled], defaultLoginCaptchaLockEnabled),
		UserIPWindow:       time.Duration(parseIntConfigValue(values[models.ConfigLoginCaptchaLockUserIPWindowSeconds], defaultLoginCaptchaLockUserIPWindow)) * time.Second,
		UserIPMaxFails:     parseIntConfigValue(values[models.ConfigLoginCaptchaLockUserIPMaxFails], defaultLoginCaptchaLockUserIPMaxFails),
		UserIPLockDuration: time.Duration(parseIntConfigValue(values[models.ConfigLoginCaptchaLockUserIPLockSeconds], defaultLoginCaptchaLockUserIPSeconds)) * time.Second,
		IPWindow:           time.Duration(parseIntConfigValue(values[models.ConfigLoginCaptchaLockIPWindowSeconds], defaultLoginCaptchaLockIPWindow)) * time.Second,
		IPMaxFails:         parseIntConfigValue(values[models.ConfigLoginCaptchaLockIPMaxFails], defaultLoginCaptchaLockIPMaxFails),
		IPLockDuration:     time.Duration(parseIntConfigValue(values[models.ConfigLoginCaptchaLockIPLockSeconds], defaultLoginCaptchaLockIPSeconds)) * time.Second,
	}
}

func parseBoolConfigValue(raw string, defaultValue bool) bool {
	value := strings.TrimSpace(strings.ToLower(raw))
	if value == "" {
		return defaultValue
	}
	return value == "true"
}

func parseIntConfigValue(raw string, defaultValue int) int {
	value := strings.TrimSpace(raw)
	if value == "" {
		return defaultValue
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return defaultValue
	}
	return parsed
}

func getBoolConfigValue(key string, defaultValue bool) bool {
	return parseBoolConfigValue(GetConfigValue(key), defaultValue)
}

func getIntConfigValue(key string, defaultValue int) int {
	return parseIntConfigValue(GetConfigValue(key), defaultValue)
}

func buildLoginCaptchaUserIPHash(username, ip string) string {
	sum := sha256.Sum256([]byte(normalizeLoginCaptchaUsername(username) + "|" + strings.TrimSpace(ip)))
	return hex.EncodeToString(sum[:])
}

func buildLoginCaptchaLockKeys(username, ip string) (string, string, string, string) {
	userIPHash := buildLoginCaptchaUserIPHash(username, ip)
	trimmedIP := strings.TrimSpace(ip)
	return fmt.Sprintf("auth:login:captcha:failcnt:userip:%s", userIPHash),
		fmt.Sprintf("auth:login:captcha:lock:userip:%s", userIPHash),
		fmt.Sprintf("auth:login:captcha:failcnt:ip:%s", trimmedIP),
		fmt.Sprintf("auth:login:captcha:lock:ip:%s", trimmedIP)
}

// getLoginCaptchaLockTTL returns how long a lock has left; a lock keeps its end time as its value.
func getLoginCaptchaLockTTL(key string) int {
	var expiresAt time.Time
	if err := core.CacheGet(key, &expiresAt); err != nil {
		return 0
	}
	remaining := time.Until(expiresAt)
	if remaining <= 0 {
		return 0
	}
	seconds := int(remaining.Seconds())
	if seconds <= 0 {
		return 1
	}
	return seconds
}

func checkLoginCaptchaLock(username, ip string) loginCaptchaLockResult {
	config := getLoginCaptchaLockConfig()
	if !isLoginCaptchaEnabled() || !config.Enabled {
		return loginCaptchaLockResult{}
	}

	_, userLockKey, _, ipLockKey := buildLoginCaptchaLockKeys(username, ip)
	for _, key := range []string{userLockKey, ipLockKey} {
		exists, err := core.CacheExists(key)
		if errors.Is(err, kit.ErrSharedUnavailable) {
			return loginCaptchaLockResult{Unavailable: true}
		}
		if exists {
			retryAfter := getLoginCaptchaLockTTL(key)
			if retryAfter <= 0 {
				retryAfter = 1
			}
			return loginCaptchaLockResult{Locked: true, RetryAfter: retryAfter}
		}
	}
	return loginCaptchaLockResult{}
}

func recordLoginCaptchaFailure(username, ip string) loginCaptchaLockResult {
	config := getLoginCaptchaLockConfig()
	if !isLoginCaptchaEnabled() || !config.Enabled {
		return loginCaptchaLockResult{}
	}

	userFailKey, userLockKey, ipFailKey, ipLockKey := buildLoginCaptchaLockKeys(username, ip)
	userCount := incrementLoginCaptchaFailCounter(userFailKey, config.UserIPWindow)
	ipCount := incrementLoginCaptchaFailCounter(ipFailKey, config.IPWindow)

	if userCount >= config.UserIPMaxFails {
		setLoginCaptchaLock(userLockKey, config.UserIPLockDuration)
		return loginCaptchaLockResult{Locked: true, RetryAfter: secondsFromDuration(config.UserIPLockDuration)}
	}
	if ipCount >= config.IPMaxFails {
		setLoginCaptchaLock(ipLockKey, config.IPLockDuration)
		return loginCaptchaLockResult{Locked: true, RetryAfter: secondsFromDuration(config.IPLockDuration)}
	}
	return loginCaptchaLockResult{}
}

func clearLoginCaptchaFailureState(username, ip string) {
	userFailKey, userLockKey, ipFailKey, ipLockKey := buildLoginCaptchaLockKeys(username, ip)
	ctx, cancel := getCacheContext()
	defer cancel()
	_ = kit.Shared().Forget(ctx, userFailKey)
	_ = kit.Shared().Forget(ctx, ipFailKey)
	_ = core.CacheDelete(userLockKey)
	_ = core.CacheDelete(ipLockKey)
}

// incrementLoginCaptchaFailCounter counts one failure in the window, across instances with Redis;
// a count that cannot be kept is zero, and the lock check that follows refuses on its own.
func incrementLoginCaptchaFailCounter(key string, expiration time.Duration) int {
	ctx, cancel := getCacheContext()
	defer cancel()
	count, err := kit.Shared().Incr(ctx, key, expiration)
	if err != nil {
		return 0
	}
	return int(count)
}

func setLoginCaptchaLock(key string, expiration time.Duration) {
	_ = core.CacheSet(key, time.Now().Add(expiration), expiration)
}

func secondsFromDuration(duration time.Duration) int {
	seconds := int(duration.Seconds())
	if seconds <= 0 {
		return 1
	}
	return seconds
}

func getCacheContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 2*time.Second)
}
