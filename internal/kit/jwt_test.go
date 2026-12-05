/******************************************************************************
 *  File: internal/kit/jwt_test.go
 *  Description: Unit tests for jwt module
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

package kit

import (
	"context"
	"hexlm/config"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// 测试 JWT 相关函数。这些函数依赖包级 SecretKey，且共享内存级
// 黑名单，所以每个会写入黑名单的用例都使用唯一 token，避免互相干扰。

const testJWTSecret = "test-jwt-secret-must-be-at-least-32-chars-long"

func setupJWTSecret(t *testing.T) {
	t.Helper()
	prev := GetSecretKey()
	SetSecretKey(testJWTSecret)
	t.Cleanup(func() { SetSecretKeyBytes(prev) })
}

func TestValidateSecretSessionTokenUsesConstantTimeComparator(t *testing.T) {
	source, err := os.ReadFile("jwt.go")
	if err != nil {
		t.Fatalf("read jwt source: %v", err)
	}
	assertConstantTimeComparator(t, string(source))
	assertConstantTimeValidation(t, string(source))
}

func TestValidateSecretSessionTokenPreservesStoragePathResults(t *testing.T) {
	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	t.Run("memory", func(t *testing.T) { testMemorySessionValidation(t) })
	t.Run("redis", func(t *testing.T) { testRedisSessionValidation(t) })
}

func assertConstantTimeComparator(t *testing.T, contents string) {
	t.Helper()
	start := strings.Index(contents, "func constantTimeSecretSessionTokenEqual")
	end := strings.Index(contents, "// ValidateSecretSessionToken")
	if start == -1 || end == -1 || start >= end {
		t.Fatal("secret-session validation must use a dedicated constant-time comparator")
	}
	body := contents[start:end]
	if !strings.Contains(body, "len(storedToken) != len(token)") || !strings.Contains(body, "subtle.ConstantTimeCompare") {
		t.Fatal("secret-session comparator must use subtle.ConstantTimeCompare")
	}
}

func assertConstantTimeValidation(t *testing.T, contents string) {
	t.Helper()
	start := strings.Index(contents, "func ValidateSecretSessionToken")
	end := strings.Index(contents, "// InvalidateSecretSession")
	if start == -1 || end == -1 || start >= end {
		t.Fatal("secret-session validation function is missing")
	}
	body := contents[start:end]
	if !strings.Contains(body, "return err == nil && constantTimeSecretSessionTokenEqual(storedToken, token)") {
		t.Fatal("redis validation path must call the constant-time comparator")
	}
	if !strings.Contains(body, "return constantTimeSecretSessionTokenEqual(session.token, token)") {
		t.Fatal("memory validation path must call the constant-time comparator")
	}
	if strings.Contains(body, "storedToken == token") || strings.Contains(body, "session.token == token") {
		t.Fatal("secret-session validation must not compare tokens with string equality")
	}
}

func testMemorySessionValidation(t *testing.T) {
	redisEnabled = false
	redisClient = nil
	userID := "secret-session-memory-user"
	appID := "secret-session-memory-app"
	InvalidateSecretSession(userID, appID)
	t.Cleanup(func() { InvalidateSecretSession(userID, appID) })
	token := GenerateSecretSessionToken(userID, appID, time.Minute)
	assertSessionTokenResults(t, userID, appID, token, "memory")
	expiredAppID := "secret-session-memory-expired-app"
	t.Cleanup(func() { InvalidateSecretSession(userID, expiredAppID) })
	expiredToken := GenerateSecretSessionToken(userID, expiredAppID, -time.Second)
	if ValidateSecretSessionToken(userID, expiredAppID, expiredToken) {
		t.Fatal("expired memory session must remain rejected")
	}
}

func testRedisSessionValidation(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	redisEnabled = true
	redisClient = client
	userID := "secret-session-redis-user"
	appID := "secret-session-redis-app"
	token := GenerateSecretSessionToken(userID, appID, time.Minute)
	assertSessionTokenResults(t, userID, appID, token, "redis")
	expiredAppID := "secret-session-redis-expired-app"
	expiredToken := GenerateSecretSessionToken(userID, expiredAppID, time.Minute)
	server.FastForward(2 * time.Minute)
	if ValidateSecretSessionToken(userID, expiredAppID, expiredToken) {
		t.Fatal("expired redis session must remain rejected")
	}
	if err := client.Close(); err != nil {
		t.Fatalf("close redis client: %v", err)
	}
	if ValidateSecretSessionToken(userID, appID, token) {
		t.Fatal("redis read failure must remain rejected")
	}
}

func assertSessionTokenResults(t *testing.T, userID, appID, token, storage string) {
	t.Helper()
	if !ValidateSecretSessionToken(userID, appID, token) {
		t.Fatalf("%s session must accept its generated token", storage)
	}
	if ValidateSecretSessionToken(userID, appID, strings.Repeat("x", len(token))) {
		t.Fatalf("%s session must reject an equal-length wrong token", storage)
	}
	if ValidateSecretSessionToken(userID, appID, "short") {
		t.Fatalf("%s session must reject a different-length token", storage)
	}
}

func TestValidateSecretKey(t *testing.T) {
	// ValidateSecretKey 内部读取 config.GetJWTSecret()，配置未加载时
	// 默认值为 "HexLm-Secret-Key-Change-Me"（22 字符），不达标。
	if err := ValidateSecretKey(); err == nil {
		t.Fatalf("expected ValidateSecretKey to fail with default short secret")
	}
}

func TestGenerateAndParseAccessToken(t *testing.T) {
	setupJWTSecret(t)

	tok, err := GenerateToken("user-1", "alice", "admin")
	if err != nil {
		t.Fatalf("GenerateToken err: %v", err)
	}
	if tok == "" {
		t.Fatalf("token should not be empty")
	}

	claims, err := ParseToken(tok)
	if err != nil {
		t.Fatalf("ParseToken err: %v", err)
	}
	if claims.UserID != "user-1" || claims.Username != "alice" || claims.Role != "admin" {
		t.Fatalf("claims mismatch: %+v", claims)
	}
	if claims.TokenType != "access" {
		t.Fatalf("expected access token, got %q", claims.TokenType)
	}
}

func TestGenerateAndParseRefreshToken(t *testing.T) {
	setupJWTSecret(t)

	tok, err := GenerateRefreshToken("user-2", "bob", "agent")
	if err != nil {
		t.Fatalf("GenerateRefreshToken err: %v", err)
	}
	claims, err := ParseToken(tok)
	if err != nil {
		t.Fatalf("ParseToken err: %v", err)
	}
	if claims.TokenType != "refresh" {
		t.Fatalf("expected refresh token type, got %q", claims.TokenType)
	}
}

func TestGenerateTokenPairBothValid(t *testing.T) {
	setupJWTSecret(t)

	access, refresh, err := GenerateTokenPair("user-3", "carol", "admin")
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}
	if access == refresh || access == "" || refresh == "" {
		t.Fatalf("invalid token pair: access=%q refresh=%q", access, refresh)
	}
	a, err := ParseToken(access)
	if err != nil {
		t.Fatalf("parse access err: %v", err)
	}
	r, err := ParseToken(refresh)
	if err != nil {
		t.Fatalf("parse refresh err: %v", err)
	}
	if a.TokenType != "access" || r.TokenType != "refresh" {
		t.Fatalf("token types wrong: access=%q refresh=%q", a.TokenType, r.TokenType)
	}
}

func TestGenerateTokenPairBindsAccessTokenToRefreshSession(t *testing.T) {
	setupJWTSecret(t)

	access, refresh, err := GenerateTokenPair("user-session", "session_user", "admin")
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}

	accessClaims, err := ParseToken(access)
	if err != nil {
		t.Fatalf("parse access err: %v", err)
	}
	refreshClaims, err := ParseToken(refresh)
	if err != nil {
		t.Fatalf("parse refresh err: %v", err)
	}

	if refreshClaims.ID == "" {
		t.Fatalf("refresh token id should not be empty")
	}
	if accessClaims.SessionID != refreshClaims.ID {
		t.Fatalf("access token should bind to refresh session id %q, got %q", refreshClaims.ID, accessClaims.SessionID)
	}
}

func TestParseTokenRejectsGarbage(t *testing.T) {
	setupJWTSecret(t)
	if _, err := ParseToken("not.a.token"); err == nil {
		t.Fatalf("expected error parsing garbage")
	}
	if _, err := ParseToken(""); err == nil {
		t.Fatalf("expected error parsing empty string")
	}
}

func TestParseTokenRejectsNonHS256SigningMethods(t *testing.T) {
	setupJWTSecret(t)
	token := jwt.NewWithClaims(jwt.SigningMethodHS384, Claims{
		UserID:    "algorithm-user",
		TokenType: "access",
		Version:   config.GetJWTVersion(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	})
	signed, err := token.SignedString(SecretKey)
	require.NoError(t, err)
	_, err = ParseToken(signed)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported JWT signing algorithm")
}

func TestRefreshTokenRequiresRefreshType(t *testing.T) {
	setupJWTSecret(t)

	access, err := GenerateToken("user-4", "dan", "admin")
	if err != nil {
		t.Fatalf("GenerateToken err: %v", err)
	}
	// 不能用 access token 当 refresh 用
	if _, err := RefreshToken(access); err == nil {
		t.Fatalf("RefreshToken should reject access tokens")
	}

	refresh, err := GenerateRefreshToken("user-4", "dan", "admin")
	if err != nil {
		t.Fatalf("GenerateRefreshToken err: %v", err)
	}
	newAccess, err := RefreshToken(refresh)
	if err != nil {
		t.Fatalf("RefreshToken err: %v", err)
	}
	if newAccess == "" {
		t.Fatalf("expected new access token")
	}
}

func TestTypedTokenParsersRejectWrongPurpose(t *testing.T) {
	setupJWTSecret(t)
	access, refresh, err := GenerateTokenPair("typed-parser-user", "typed", "admin")
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}
	if _, err := ParseAccessToken(refresh); err == nil {
		t.Fatal("ParseAccessToken should reject refresh tokens")
	}
	if _, err := ParseRefreshToken(access); err == nil {
		t.Fatal("ParseRefreshToken should reject access tokens")
	}
	if _, err := ParseAccessToken(access); err != nil {
		t.Fatalf("ParseAccessToken rejected access token: %v", err)
	}
	if _, err := ParseRefreshToken(refresh); err != nil {
		t.Fatalf("ParseRefreshToken rejected refresh token: %v", err)
	}
}

func TestLogoutBlacklistsAccessAndRefreshTokens(t *testing.T) {
	setupJWTSecret(t)

	access, refresh, err := GenerateTokenPair("user-5", "eve", "admin")
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}
	if IsTokenBlacklisted(access) {
		t.Fatalf("fresh token should not be blacklisted")
	}
	if err := Logout(access, refresh); err != nil {
		t.Fatalf("Logout err: %v", err)
	}
	if !IsTokenBlacklisted(access) {
		t.Fatalf("access token should be blacklisted after logout")
	}
	if !IsTokenBlacklisted(refresh) {
		t.Fatalf("refresh token should be blacklisted after logout")
	}

	// 黑名单令牌不应再能解析
	if _, err := ParseToken(access); err == nil {
		t.Fatalf("ParseToken should reject blacklisted token")
	}
}

func TestAddTokenToBlacklistEReportsRedisWriteFailure(t *testing.T) {
	setupJWTSecret(t)
	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	redisEnabled = true
	redisClient = client
	if err := client.Close(); err != nil {
		t.Fatalf("close redis client: %v", err)
	}

	err := AddTokenToBlacklistE("redis-write-failure", time.Now().Add(time.Minute))
	if err == nil {
		t.Fatal("expected Redis blacklist write failure")
	}
}

func TestGenerateSecretSessionTokenEReportsRedisWriteFailure(t *testing.T) {
	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	redisEnabled = true
	redisClient = client
	if err := client.Close(); err != nil {
		t.Fatalf("close redis client: %v", err)
	}

	token, err := GenerateSecretSessionTokenE("redis-write-failure-user", "redis-write-failure-app", time.Minute)
	if err == nil || token != "" {
		t.Fatalf("expected secret-session write failure, token=%q err=%v", token, err)
	}
}

func TestSEC015RedisBlacklistReadFailureFailsClosed(t *testing.T) {
	setupJWTSecret(t)

	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	redisEnabled = true
	redisClient = client
	t.Cleanup(func() { _ = client.Close() })

	token, err := GenerateToken("sec015-read-failure-user", "sec015-read-failure", "admin")
	if err != nil {
		t.Fatalf("GenerateToken err: %v", err)
	}
	if _, err := ParseToken(token); err != nil {
		t.Fatalf("ParseToken with missing Redis blacklist key err: %v", err)
	}

	if err := client.Set(context.Background(), jwtBlacklistKeyPrefix+token, "1", time.Hour).Err(); err != nil {
		t.Fatalf("write Redis blacklist key: %v", err)
	}
	if !IsTokenBlacklisted(token) {
		t.Fatal("Redis blacklist key must mark token as blacklisted")
	}

	if err := client.Close(); err != nil {
		t.Fatalf("close Redis client: %v", err)
	}
	if !IsTokenBlacklisted(token) {
		t.Fatal("token must remain blacklisted when Redis blacklist read fails")
	}
	if _, err := ParseToken(token); err == nil {
		t.Fatal("ParseToken must reject token when Redis blacklist read fails")
	}
}

func TestSEC015RedisBlacklistConnectionFailureFailsClosed(t *testing.T) {
	setupJWTSecret(t)

	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	server := miniredis.RunT(t)
	healthyClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	redisEnabled = true
	redisClient = healthyClient
	t.Cleanup(func() { _ = healthyClient.Close() })

	token, err := GenerateToken("sec015-connection-failure-user", "sec015-connection-failure", "admin")
	if err != nil {
		t.Fatalf("GenerateToken err: %v", err)
	}
	if err := healthyClient.Set(context.Background(), jwtBlacklistKeyPrefix+token, "1", time.Hour).Err(); err != nil {
		t.Fatalf("write Redis blacklist key: %v", err)
	}
	if !IsTokenBlacklisted(token) {
		t.Fatal("Redis blacklist key must mark token as blacklisted")
	}

	failedReadClient := redis.NewClient(&redis.Options{
		Addr:          server.Addr(),
		MaxRetries:    -1,
		DialerRetries: 1,
	})
	t.Cleanup(func() { _ = failedReadClient.Close() })
	server.Close()
	redisClient = failedReadClient

	if !IsTokenBlacklisted(token) {
		t.Fatal("token must remain blacklisted when Redis blacklist connection fails")
	}
	if _, err := ParseToken(token); err == nil {
		t.Fatal("ParseToken must reject token when Redis blacklist connection fails")
	}
}

func TestSEC015RedisMissingBlacklistKeyRemainsAllowed(t *testing.T) {
	setupJWTSecret(t)

	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	redisEnabled = true
	redisClient = client
	t.Cleanup(func() { _ = client.Close() })

	token, err := GenerateToken("sec015-missing-key-user", "sec015-missing-key", "admin")
	if err != nil {
		t.Fatalf("GenerateToken err: %v", err)
	}
	if IsTokenBlacklisted(token) {
		t.Fatal("missing Redis blacklist key must not mark token as blacklisted")
	}
	if _, err := ParseToken(token); err != nil {
		t.Fatalf("ParseToken with missing Redis blacklist key err: %v", err)
	}
}

func TestRotateRefreshTokenBlacklistsOldAndIssuesNew(t *testing.T) {
	setupJWTSecret(t)

	_, oldRefresh, err := GenerateTokenPair("user-6", "frank", "admin")
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}
	newAccess, newRefresh, err := RotateRefreshToken(oldRefresh)
	if err != nil {
		t.Fatalf("RotateRefreshToken err: %v", err)
	}
	if newAccess == "" || newRefresh == "" {
		t.Fatalf("expected non-empty new tokens")
	}
	if !IsTokenBlacklisted(oldRefresh) {
		t.Fatalf("old refresh token should be blacklisted after rotation")
	}
}

func TestRotateRefreshTokenRejectsRedisClaimWriteFailure(t *testing.T) {
	setupJWTSecret(t)

	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	redisEnabled = true
	redisClient = client
	t.Cleanup(func() { _ = client.Close() })

	_, oldRefresh, err := GenerateTokenPair("rotate-redis-write-failure", "frank", "admin")
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("close redis client: %v", err)
	}

	newAccess, newRefresh, err := RotateRefreshToken(oldRefresh)
	if err == nil {
		t.Fatal("RotateRefreshToken must fail when the Redis claim cannot be written")
	}
	if newAccess != "" || newRefresh != "" {
		t.Fatalf("failed rotation returned replacement tokens: access=%q refresh=%q", newAccess, newRefresh)
	}
}

func TestRotateRefreshTokenAllowsAtMostOneMemoryClaim(t *testing.T) {
	setupJWTSecret(t)

	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	redisEnabled = false
	redisClient = nil
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	_, oldRefresh, err := GenerateTokenPair("rotate-memory-race", "frank", "admin")
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}

	type rotationResult struct {
		access  string
		refresh string
		err     error
	}
	const attempts = 32
	start := make(chan struct{})
	results := make(chan rotationResult, attempts)
	var wg sync.WaitGroup
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			access, refresh, rotateErr := RotateRefreshToken(oldRefresh)
			results <- rotationResult{access: access, refresh: refresh, err: rotateErr}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	for result := range results {
		if result.err == nil {
			if result.access == "" || result.refresh == "" {
				t.Fatal("successful rotation must return a complete replacement token pair")
			}
			successes++
			continue
		}
		if result.access != "" || result.refresh != "" {
			t.Fatalf("rejected rotation returned replacement tokens: access=%q refresh=%q", result.access, result.refresh)
		}
	}
	if successes != 1 {
		t.Fatalf("successful memory rotations = %d, want exactly 1", successes)
	}
}

func TestClaimRefreshTokenAllowsAtMostOneRedisClaimAndSetsExpiration(t *testing.T) {
	setupJWTSecret(t)

	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	redisEnabled = true
	redisClient = client
	t.Cleanup(func() { _ = client.Close() })

	const attempts = 32
	const refreshToken = "redis-refresh-token-claim"
	expiresAt := time.Now().Add(time.Hour)
	start := make(chan struct{})
	results := make(chan error, attempts)
	var wg sync.WaitGroup
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- claimRefreshToken(refreshToken, expiresAt)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	for claimErr := range results {
		if claimErr == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful Redis claims = %d, want exactly 1", successes)
	}

	ttl, err := client.TTL(context.Background(), jwtBlacklistKeyPrefix+refreshToken).Result()
	if err != nil {
		t.Fatalf("read Redis claim TTL: %v", err)
	}
	if ttl <= 0 || ttl > time.Hour {
		t.Fatalf("Redis claim TTL = %s, want a positive duration no longer than %s", ttl, time.Hour)
	}
}

func TestRotateRefreshTokenAllowsAtMostOneRedisClaim(t *testing.T) {
	setupJWTSecret(t)

	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	redisEnabled = true
	redisClient = client
	t.Cleanup(func() { _ = client.Close() })

	_, oldRefresh, err := GenerateTokenPair("rotate-redis-race", "frank", "admin")
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}

	type rotationResult struct {
		access  string
		refresh string
		err     error
	}
	const attempts = 32
	start := make(chan struct{})
	results := make(chan rotationResult, attempts)
	var wg sync.WaitGroup
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			access, refresh, rotateErr := RotateRefreshToken(oldRefresh)
			results <- rotationResult{access: access, refresh: refresh, err: rotateErr}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	for result := range results {
		if result.err == nil {
			if result.access == "" || result.refresh == "" {
				t.Fatal("successful rotation must return a complete replacement token pair")
			}
			successes++
			continue
		}
		if result.access != "" || result.refresh != "" {
			t.Fatalf("rejected rotation returned replacement tokens: access=%q refresh=%q", result.access, result.refresh)
		}
	}
	if successes != 1 {
		t.Fatalf("successful Redis rotations = %d, want exactly 1", successes)
	}
}

func TestCleanupExpiredTokens(t *testing.T) {
	// 直接操作内部黑名单：放一个已过期 token 和一个未过期 token
	expired := "expired-token-x"
	live := "live-token-x"

	jwtBlacklist.Lock()
	jwtBlacklist.tokens[expired] = time.Now().Add(-time.Hour)
	jwtBlacklist.tokens[live] = time.Now().Add(time.Hour)
	jwtBlacklist.Unlock()

	t.Cleanup(func() {
		jwtBlacklist.Lock()
		delete(jwtBlacklist.tokens, expired)
		delete(jwtBlacklist.tokens, live)
		jwtBlacklist.Unlock()
	})

	CleanupExpiredTokens()

	jwtBlacklist.RLock()
	_, expiredStillThere := jwtBlacklist.tokens[expired]
	_, liveStillThere := jwtBlacklist.tokens[live]
	jwtBlacklist.RUnlock()

	if expiredStillThere {
		t.Fatalf("expected expired token to be removed")
	}
	if !liveStillThere {
		t.Fatalf("expected live token to remain")
	}
}

func TestJWTCleanupLifecycleIsRestartableAndIdempotent(t *testing.T) {
	StopJWTCleanupTask()
	require.NoError(t, WaitJWTCleanupTask(context.Background()))

	StartJWTCleanupTask()
	StartJWTCleanupTask()
	StopJWTCleanupTask()
	StopJWTCleanupTask()
	require.NoError(t, WaitJWTCleanupTask(context.Background()))

	StartJWTCleanupTask()
	StopJWTCleanupTask()
	require.NoError(t, WaitJWTCleanupTask(context.Background()))
}

func TestAddTokenToBlacklistIgnoresAlreadyExpired(t *testing.T) {
	tok := "already-expired-blacklist-attempt"
	t.Cleanup(func() {
		jwtBlacklist.Lock()
		delete(jwtBlacklist.tokens, tok)
		jwtBlacklist.Unlock()
	})

	AddTokenToBlacklist(tok, time.Now().Add(-time.Hour))

	jwtBlacklist.RLock()
	_, present := jwtBlacklist.tokens[tok]
	jwtBlacklist.RUnlock()
	if present {
		t.Fatalf("AddTokenToBlacklist should skip already-expired tokens")
	}
}

func TestSanitizeForLog(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"hello", "hello"},
		{"line1\nline2", "line1\\nline2"},
		{"col1\tcol2", "col1\\tcol2"},
		{"carriage\rreturn", "carriage\\rreturn"},
		{"with\x00null", "withnull"},
		{"with\x1Bescape", "withescape"},
	}
	for _, c := range cases {
		got := SanitizeForLog(c.in)
		if got != c.want {
			t.Fatalf("SanitizeForLog(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSanitizeSensitiveInfo(t *testing.T) {
	if got := SanitizeSensitiveInfo("password=hunter2"); got != "[REDACTED]" {
		t.Fatalf("expected redaction for password=...; got %q", got)
	}
	if got := SanitizeSensitiveInfo("api_key abc"); got != "[REDACTED]" {
		t.Fatalf("expected redaction for api_key; got %q", got)
	}
	if got := SanitizeSensitiveInfo("normal sentence"); got != "normal sentence" {
		t.Fatalf("expected pass-through for normal text; got %q", got)
	}
	if got := SanitizeSensitiveInfo(""); got != "" {
		t.Fatalf("empty input should pass through")
	}
}

func TestRedactString(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "****"},
		{"abc", "****"},
		{"abcdefgh", "****"},
		{"abcdefghij", "abcd****ghij"},
		{"thisisalongersecret", "this****cret"},
	}
	for _, c := range cases {
		got := RedactString(c.in)
		if got != c.want {
			t.Fatalf("RedactString(%q) = %q, want %q", c.in, got, c.want)
		}
		// 脱敏结果不应包含中间部分原文
		if len(c.in) > 8 && strings.Contains(got, c.in[4:len(c.in)-4]) {
			t.Fatalf("RedactString leaked middle portion of %q in %q", c.in, got)
		}
	}
}

func TestShouldLogSensitiveInfo(t *testing.T) {
	// 包含敏感关键词的字段不应记录
	notLogged := []string{"password", "user_password", "api_key", "access_token", "Authorization"}
	for _, f := range notLogged {
		if ShouldLogSensitiveInfo(f) {
			t.Fatalf("ShouldLogSensitiveInfo(%q) should be false", f)
		}
	}
	// 普通字段应该可以记录
	logged := []string{"username", "email", "user_id", "request_id"}
	for _, f := range logged {
		if !ShouldLogSensitiveInfo(f) {
			t.Fatalf("ShouldLogSensitiveInfo(%q) should be true", f)
		}
	}
}

func TestValidateSecretKeyValueIsReadOnlyAndSecretKeyRotationIsRaceFree(t *testing.T) {
	setupJWTSecret(t)

	original := GetSecretKey()
	require.NoError(t, ValidateSecretKeyValue("staged-secret-that-must-not-replace-active-key"))
	require.Equal(t, original, GetSecretKey(), "ValidateSecretKeyValue must not mutate the active secret key")

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					tok, err := GenerateToken("u-race", "race", "admin")
					if err == nil {
						_, _ = ParseToken(tok)
					}
					_ = GetSecretKey()
				}
			}
		}(i)
	}

	for i := 0; i < 64; i++ {
		SetSecretKey(testJWTSecret + "-" + string(rune('a'+i%26)))
	}
	close(stop)
	wg.Wait()
}

func TestLogoutRevokesRefreshTokenEvenWhenAccessTokenExpired(t *testing.T) {
	setupJWTSecret(t)

	expiredClaims := Claims{
		UserID:    "u-expired",
		Username:  "expired",
		Role:      "admin",
		Version:   config.GetJWTVersion(),
		TokenType: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        "expired-access-id",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
		},
	}
	expiredAccess, err := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims).SignedString(GetSecretKey())
	require.NoError(t, err)

	refresh, err := GenerateRefreshToken("u-expired", "expired", "admin")
	require.NoError(t, err)

	require.NoError(t, Logout(expiredAccess, refresh))
	require.True(t, IsTokenBlacklisted(refresh), "valid refresh token must be blacklisted even when access token is expired")
}

func TestValidateSecretSessionTokenDoesNotEvictConcurrentlyRenewedSession(t *testing.T) {
	oldRedisEnabled := redisEnabled
	oldRedisClient := redisClient
	redisEnabled = false
	redisClient = nil
	t.Cleanup(func() {
		redisEnabled = oldRedisEnabled
		redisClient = oldRedisClient
	})

	userID := "secret-session-toctou-user"
	appID := "secret-session-toctou-app"
	key := secretSessionKey(userID, appID)
	t.Cleanup(func() { InvalidateSecretSession(userID, appID) })

	// Repeatedly race expired-session checks against fresh session issuance under -race.
	for range 25 {
		secretSessions.Lock()
		secretSessions.sessions[key] = struct {
			token     string
			expiresAt time.Time
		}{token: "stale-token", expiresAt: time.Now().Add(-time.Millisecond)}
		secretSessions.Unlock()

		var freshToken string
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = ValidateSecretSessionToken(userID, appID, "stale-token")
		}()
		go func() {
			defer wg.Done()
			freshToken = GenerateSecretSessionToken(userID, appID, time.Minute)
		}()
		wg.Wait()

		require.True(t, ValidateSecretSessionToken(userID, appID, freshToken), "newly issued session must survive concurrent stale-session validation")
	}
}
