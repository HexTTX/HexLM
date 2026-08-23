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
	"fmt"
	"hexlm/database/core"
	"hexlm/database/models"
	"strconv"
	"strings"
	"sync"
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
}

type loginCaptchaFailCounter struct {
	Count int `json:"count"`
}

var loginCaptchaFailCounterMemoryMu sync.Mutex

func normalizeLoginCaptchaUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func getLoginCaptchaLockConfig() loginCaptchaLockConfig {
	return loginCaptchaLockConfig{
		Enabled:            getBoolConfigValue(models.ConfigLoginCaptchaLockEnabled, defaultLoginCaptchaLockEnabled),
		UserIPWindow:       time.Duration(getIntConfigValue(models.ConfigLoginCaptchaLockUserIPWindowSeconds, defaultLoginCaptchaLockUserIPWindow)) * time.Second,
		UserIPMaxFails:     getIntConfigValue(models.ConfigLoginCaptchaLockUserIPMaxFails, defaultLoginCaptchaLockUserIPMaxFails),
		UserIPLockDuration: time.Duration(getIntConfigValue(models.ConfigLoginCaptchaLockUserIPLockSeconds, defaultLoginCaptchaLockUserIPSeconds)) * time.Second,
		IPWindow:           time.Duration(getIntConfigValue(models.ConfigLoginCaptchaLockIPWindowSeconds, defaultLoginCaptchaLockIPWindow)) * time.Second,
		IPMaxFails:         getIntConfigValue(models.ConfigLoginCaptchaLockIPMaxFails, defaultLoginCaptchaLockIPMaxFails),
		IPLockDuration:     time.Duration(getIntConfigValue(models.ConfigLoginCaptchaLockIPLockSeconds, defaultLoginCaptchaLockIPSeconds)) * time.Second,
	}
}

func getBoolConfigValue(key string, defaultValue bool) bool {
	value := strings.TrimSpace(strings.ToLower(GetConfigValue(key)))
	if value == "" {
		return defaultValue
	}
	return value == "true"
}

func getIntConfigValue(key string, defaultValue int) int {
	value := strings.TrimSpace(GetConfigValue(key))
	if value == "" {
		return defaultValue
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return defaultValue
	}
	return parsed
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

func getLoginCaptchaLockTTL(key string) int {
	if core.RedisEnabled && core.RedisClient != nil {
		return getRedisTTLSeconds(key)
	}
	return getMemoryLockTTLSeconds(key)
}

func getRedisTTLSeconds(key string) int {
	ctx, cancel := getCacheContext()
	defer cancel()

	ttl, err := core.RedisClient.TTL(ctx, key).Result()
	if err != nil || ttl <= 0 {
		return 0
	}
	return int(ttl.Seconds())
}

func getMemoryLockTTLSeconds(key string) int {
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
	if exists, _ := core.CacheExists(userLockKey); exists {
		retryAfter := getLoginCaptchaLockTTL(userLockKey)
		if retryAfter <= 0 {
			retryAfter = 1
		}
		return loginCaptchaLockResult{Locked: true, RetryAfter: retryAfter}
	}
	if exists, _ := core.CacheExists(ipLockKey); exists {
		retryAfter := getLoginCaptchaLockTTL(ipLockKey)
		if retryAfter <= 0 {
			retryAfter = 1
		}
		return loginCaptchaLockResult{Locked: true, RetryAfter: retryAfter}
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
	_ = core.CacheDelete(userFailKey)
	_ = core.CacheDelete(userLockKey)
	_ = core.CacheDelete(ipFailKey)
	_ = core.CacheDelete(ipLockKey)
}

func incrementLoginCaptchaFailCounter(key string, expiration time.Duration) int {
	if core.RedisEnabled && core.RedisClient != nil {
		return incrementLoginCaptchaFailCounterRedis(key, expiration)
	}
	return incrementLoginCaptchaFailCounterMemory(key, expiration)
}

func incrementLoginCaptchaFailCounterRedis(key string, expiration time.Duration) int {
	ctx, cancel := getCacheContext()
	defer cancel()

	count, err := core.RedisClient.Incr(ctx, key).Result()
	if err != nil {
		return 0
	}
	if count == 1 {
		_ = core.RedisClient.Expire(ctx, key, expiration).Err()
	}
	return int(count)
}

func incrementLoginCaptchaFailCounterMemory(key string, expiration time.Duration) int {
	loginCaptchaFailCounterMemoryMu.Lock()
	defer loginCaptchaFailCounterMemoryMu.Unlock()

	counter := loginCaptchaFailCounter{}
	if err := core.CacheGet(key, &counter); err != nil {
		counter.Count = 0
	}
	counter.Count++
	_ = core.CacheSet(key, counter, expiration)
	return counter.Count
}

func setLoginCaptchaLock(key string, expiration time.Duration) {
	if core.RedisEnabled && core.RedisClient != nil {
		ctx, cancel := getCacheContext()
		defer cancel()
		_ = core.RedisClient.Set(ctx, key, "1", expiration).Err()
		return
	}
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
