/******************************************************************************
 *  File: internal/kit/jwt.go
 *  Description: Shared utilities for JWT, providing Claims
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
	"crypto/subtle"
	"errors"
	"fmt"
	"hexlm/config"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var (
	// SecretKey holds the active HS256 JWT signing key. Production callers must access it via
	// GetSecretKey / SetSecretKey / SetSecretKeyBytes so key rotation cannot race token signing.
	SecretKey = []byte("")

	secretKeyMu sync.RWMutex
)

// SetSecretKey atomically replaces the active JWT signing secret with a fresh immutable copy.
func SetSecretKey(secret string) {
	SetSecretKeyBytes([]byte(secret))
}

// SetSecretKeyBytes atomically replaces the active JWT signing secret bytes with a fresh immutable copy.
func SetSecretKeyBytes(key []byte) {
	var copied []byte
	if len(key) > 0 {
		copied = append([]byte(nil), key...)
	}
	secretKeyMu.Lock()
	SecretKey = copied
	secretKeyMu.Unlock()
}

// GetSecretKey returns a copy of the active JWT signing secret.
func GetSecretKey() []byte {
	secretKeyMu.RLock()
	key := SecretKey
	secretKeyMu.RUnlock()
	if len(key) == 0 {
		return nil
	}
	return append([]byte(nil), key...)
}

func getSecretKey() []byte {
	secretKeyMu.RLock()
	key := SecretKey
	secretKeyMu.RUnlock()
	return key
}

// JWT 黑名单键前缀
const jwtBlacklistKeyPrefix = SharedKeyPrefix + "jwt:blacklist:"

var errRefreshTokenAlreadyUsed = errors.New("refresh token has already been used")

// JWT 黑名单（内存存储，用于 Redis 不可用时）
var jwtBlacklist = struct {
	sync.RWMutex
	tokens map[string]time.Time // token -> 过期时间
}{
	tokens: make(map[string]time.Time),
}

var jwtCleanupLifecycle struct {
	sync.Mutex
	stop     chan struct{}
	stopOnce *sync.Once
	done     chan struct{}
}

// 密钥访问会话（内存存储，用于 Redis 不可用时）
var secretSessions = struct {
	sync.RWMutex
	sessions map[string]struct {
		token     string
		expiresAt time.Time
	}
}{
	sessions: make(map[string]struct {
		token     string
		expiresAt time.Time
	}),
}

// redisClient and redisEnabled pin a Redis for the JWT state, for tests; otherwise the state goes
// wherever the shared backend says.
var redisClient *redis.Client
var redisEnabled bool

// jwtRedis returns the Redis to keep JWT state in; useRedis false means memory. While the shared
// backend's breaker is open it fails, and callers refuse rather than decide alone.
func jwtRedis() (client *redis.Client, useRedis bool, err error) {
	if redisEnabled {
		return redisClient, true, nil
	}
	client, err = Shared().Client()
	if err != nil {
		return nil, true, err
	}
	return client, client != nil, nil
}

// jwtReport tells the shared backend how a call went; pinned clients are not its business.
func jwtReport(err error) error {
	if redisEnabled {
		return err
	}
	return Shared().Report(err)
}

// InitJWTBlacklist 初始化 JWT 黑名单
// 尝试连接 Redis，如果失败则使用内存存储
func InitJWTBlacklist() error {
	if !config.IsRedisEnabled() {
		// Redis 未启用，使用内存存储
		redisEnabled = false
		return nil
	}

	// 从配置文件读取 Redis 配置
	redisAddr := config.GetRedisAddr()
	redisPassword := config.GetRedisPassword()
	redisDB := config.GetRedisDB()

	// 创建 Redis 客户端
	redisClient = redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPassword,
		DB:       redisDB,
	})

	// 测试连接
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := redisClient.Ping(ctx).Err(); err != nil {
		// Redis 连接失败，使用内存存储
		redisEnabled = false
		return fmt.Errorf("redis 连接失败，使用内存存储: %w", err)
	}

	// Redis 连接成功
	redisEnabled = true
	return nil
}

type Claims struct {
	UserID    string `json:"user_id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	Version   int    `json:"version"`
	TokenType string `json:"token_type"` // "access" or "refresh"
	SessionID string `json:"session_id,omitempty"`
	jwt.RegisteredClaims
}

// ValidateSecretKey 验证配置中的 JWT 密钥并在通过后更新运行期密钥
func ValidateSecretKey() error {
	secret := config.GetJWTSecret()
	if err := ValidateSecretKeyValue(secret); err != nil {
		return err
	}
	SetSecretKey(secret)
	return nil
}

// ValidateSecretKeyValue validates a staged secret without changing SecretKey.
func ValidateSecretKeyValue(secret string) error {
	if secret == "" {
		return fmt.Errorf("JWT secret 未配置，请在配置文件中设置 jwt.secret")
	}

	if len(secret) < 32 {
		return fmt.Errorf("JWT secret 长度不足，至少需要 32 个字符，当前长度: %d", len(secret))
	}

	return nil
}

// AddTokenToBlacklist 将 token 加入黑名单
// 优先使用 Redis 存储，Redis 不可用时使用内存存储
// 解决问题：
// 1. 服务器重启后黑名单丢失 -> 使用 Redis 持久化存储
// 2. 多实例部署黑名单不共享 -> 使用 Redis 共享存储
// 3. 没有持久化机制 -> Redis 提供持久化
func AddTokenToBlacklist(token string, expireAt time.Time) {
	_ = AddTokenToBlacklistE(token, expireAt)
}

// AddTokenToBlacklistE reports durable blacklist failures to security-sensitive callers.
func AddTokenToBlacklistE(token string, expireAt time.Time) error {
	// 计算过期时间
	expiration := time.Until(expireAt)
	if expiration <= 0 {
		return nil // 已过期，无需加入黑名单
	}

	client, useRedis, err := jwtRedis()
	if err != nil {
		return fmt.Errorf("写入 JWT 黑名单失败: %w", err)
	}
	if useRedis {
		if client == nil {
			return errors.New("JWT 黑名单存储不可用")
		}
		// 使用 Redis 存储
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		key := jwtBlacklistKeyPrefix + token
		if err := jwtReport(client.Set(ctx, key, "1", expiration).Err()); err != nil {
			return fmt.Errorf("写入 JWT 黑名单失败: %w", err)
		}
	} else {
		// 使用内存存储
		jwtBlacklist.Lock()
		defer jwtBlacklist.Unlock()
		jwtBlacklist.tokens[token] = expireAt
	}
	return nil
}

// IsTokenBlacklisted 检查 token 是否在黑名单中
// 优先从 Redis 检查；Redis 未启用或 client 不存在时从内存检查。
// Redis 已启用但读取失败时按 fail-closed 视为已拉黑。
func IsTokenBlacklisted(token string) bool {
	client, useRedis, err := jwtRedis()
	if err != nil {
		return true
	}
	if useRedis && client != nil {
		// 从 Redis 检查
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		key := jwtBlacklistKeyPrefix + token
		_, err := client.Get(ctx, key).Result()
		_ = jwtReport(err)
		if err == nil {
			return true
		}
		return !errors.Is(err, redis.Nil)
	}

	// 从内存检查
	jwtBlacklist.RLock()
	defer jwtBlacklist.RUnlock()

	if expireAt, exists := jwtBlacklist.tokens[token]; exists {
		// 检查是否已过期
		if time.Now().After(expireAt) {
			// 已过期，重新在写锁下确认未被新条目覆盖后再移除
			jwtBlacklist.RUnlock()
			jwtBlacklist.Lock()
			if currentExpireAt, stillExists := jwtBlacklist.tokens[token]; stillExists {
				if !time.Now().After(currentExpireAt) {
					jwtBlacklist.Unlock()
					jwtBlacklist.RLock()
					return true
				}
				delete(jwtBlacklist.tokens, token)
			}
			jwtBlacklist.Unlock()
			jwtBlacklist.RLock()
			return false
		}
		return true
	}
	return false
}

// CleanupExpiredTokens 清理过期的黑名单 token
// Redis 会自动清理过期键，只需清理内存中的过期 token
func CleanupExpiredTokens() {
	jwtBlacklist.Lock()
	defer jwtBlacklist.Unlock()

	now := time.Now()
	for token, expireAt := range jwtBlacklist.tokens {
		if now.After(expireAt) {
			delete(jwtBlacklist.tokens, token)
		}
	}
}

// StartJWTCleanupTask starts the process-local blacklist cleanup worker.
func StartJWTCleanupTask() {
	jwtCleanupLifecycle.Lock()
	if jwtCleanupLifecycle.stop != nil {
		jwtCleanupLifecycle.Unlock()
		return
	}
	stop := make(chan struct{})
	stopOnce := &sync.Once{}
	done := make(chan struct{})
	jwtCleanupLifecycle.stop = stop
	jwtCleanupLifecycle.stopOnce = stopOnce
	jwtCleanupLifecycle.done = done
	jwtCleanupLifecycle.Unlock()

	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		defer func() {
			jwtCleanupLifecycle.Lock()
			if jwtCleanupLifecycle.done == done {
				jwtCleanupLifecycle.stop = nil
				jwtCleanupLifecycle.stopOnce = nil
				jwtCleanupLifecycle.done = nil
			}
			close(done)
			jwtCleanupLifecycle.Unlock()
		}()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				CleanupExpiredTokens()
			}
		}
	}()
}

// StopJWTCleanupTask requests the JWT blacklist cleanup worker to stop.
func StopJWTCleanupTask() {
	jwtCleanupLifecycle.Lock()
	if jwtCleanupLifecycle.stop != nil && jwtCleanupLifecycle.stopOnce != nil {
		jwtCleanupLifecycle.stopOnce.Do(func() { close(jwtCleanupLifecycle.stop) })
	}
	jwtCleanupLifecycle.Unlock()
}

// WaitJWTCleanupTask waits for the JWT blacklist cleanup worker to exit.
func WaitJWTCleanupTask(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	jwtCleanupLifecycle.Lock()
	done := jwtCleanupLifecycle.done
	jwtCleanupLifecycle.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SanitizeForLog 清理用户输入，防止日志注入
// 移除或替换可能导致日志注入的特殊字符
func SanitizeForLog(input string) string {
	if input == "" {
		return ""
	}

	// 替换换行符、回车符、制表符等特殊字符
	sanitized := strings.NewReplacer(
		"\n", "\\n", // 换行符
		"\r", "\\r", // 回车符
		"\t", "\\t", // 制表符
		"\x00", "", // 空字符
		"\x1B", "", // ESC 字符
	).Replace(input)

	// 移除控制字符（除了换行符、回车符、制表符）
	var result strings.Builder
	for _, r := range sanitized {
		if r >= 32 || r == '\n' || r == '\r' || r == '\t' {
			result.WriteRune(r)
		}
	}

	return result.String()
}

// SanitizeSensitiveInfo 清理敏感信息，防止日志泄露
// 移除或脱敏敏感信息，如密码、密钥、Token等
func SanitizeSensitiveInfo(input string) string {
	if input == "" {
		return ""
	}

	// 检查是否包含敏感信息模式
	sensitivePatterns := []string{
		"password", "passwd", "pwd", "secret", "key", "token", "api_key", "apikey",
		"private_key", "public_key", "access_token", "refresh_token",
		"authorization", "auth_token", "bearer",
		"smtp_password", "db_password", "database_password",
	}

	inputLower := strings.ToLower(input)
	for _, pattern := range sensitivePatterns {
		if strings.Contains(inputLower, pattern) {
			// 如果包含敏感信息模式，返回脱敏后的字符串
			return "[REDACTED]"
		}
	}

	// 如果输入看起来像密码（只包含字母数字，长度>8），脱敏处理
	if len(input) > 8 && isPasswordLike(input) {
		return "[REDACTED]"
	}

	return input
}

// isPasswordLike 检查字符串是否像密码
func isPasswordLike(s string) bool {
	if len(s) < 8 {
		return false
	}

	// 检查是否只包含字母和数字
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// RedactString 脱敏字符串
// 只显示前4个字符和后4个字符，中间用*代替
func RedactString(s string) string {
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "****" + s[len(s)-4:]
}

// ShouldLogSensitiveInfo 检查是否应该记录敏感信息
// 返回 true 表示应该记录，false 表示应该脱敏
func ShouldLogSensitiveInfo(field string) bool {
	// 敏感字段列表
	sensitiveFields := []string{
		"password", "passwd", "pwd", "secret", "key", "token", "api_key", "apikey",
		"private_key", "public_key", "access_token", "refresh_token",
		"authorization", "auth_token", "bearer",
		"smtp_password", "db_password", "database_password",
		"email_password", "mail_password",
	}

	fieldLower := strings.ToLower(field)
	for _, sensitive := range sensitiveFields {
		if strings.Contains(fieldLower, sensitive) {
			return false
		}
	}
	return true
}

// GenerateToken 生成访问令牌（24小时过期）
func GenerateToken(userID string, username, role string) (string, error) {
	return GenerateTokenWithSession(userID, username, role, "")
}

// GenerateTokenWithSession 生成绑定后台会话的访问令牌。
func GenerateTokenWithSession(userID string, username, role string, sessionID string) (string, error) {
	claims := Claims{
		UserID:    userID,
		Username:  username,
		Role:      role,
		Version:   config.GetJWTVersion(),
		TokenType: "access",
		SessionID: strings.TrimSpace(sessionID),
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(config.GetJWTAccessTokenExpire())), // 从配置读取
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(getSecretKey())
}

// GenerateRefreshToken 生成刷新令牌（7天过期）
func GenerateRefreshToken(userID string, username, role string) (string, error) {
	claims := Claims{
		UserID:    userID,
		Username:  username,
		Role:      role,
		Version:   config.GetJWTVersion(),
		TokenType: "refresh",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(config.GetJWTRefreshTokenExpire())), // 从配置读取
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(getSecretKey())
}

// GenerateTokenPair 生成访问令牌和刷新令牌
func GenerateTokenPair(userID string, username, role string) (accessToken, refreshToken string, err error) {
	refreshToken, err = GenerateRefreshToken(userID, username, role)
	if err != nil {
		return "", "", err
	}

	refreshClaims, err := ParseRefreshToken(refreshToken)
	if err != nil {
		return "", "", err
	}

	accessToken, err = GenerateTokenWithSession(userID, username, role, refreshClaims.ID)
	if err != nil {
		return "", "", err
	}

	return accessToken, refreshToken, nil
}

// ParseToken 解析令牌
func ParseToken(tokenString string) (*Claims, error) {
	// 检查 token 是否在黑名单中
	if IsTokenBlacklisted(tokenString) {
		return nil, fmt.Errorf("token 已失效（已登出）")
	}

	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unsupported JWT signing algorithm: %s", token.Method.Alg())
		}
		return getSecretKey(), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		currentVersion := config.GetJWTVersion()
		if currentVersion > 1 && claims.Version != currentVersion {
			return nil, fmt.Errorf("token 已失效（版本不匹配）")
		}
		return claims, nil
	}

	return nil, err
}

// Logout 登出，将 access/refresh token 加入黑名单。
// 即使 access token 已过期，仍会继续拉黑有效的 refresh token，避免长效刷新令牌残留。
func Logout(accessTokenString string, refreshTokenString string) error {
	accessTokenString = strings.TrimSpace(accessTokenString)
	refreshTokenString = strings.TrimSpace(refreshTokenString)

	var accessErr error
	if accessTokenString != "" {
		claims, err := ParseAccessToken(accessTokenString)
		if err != nil {
			accessErr = err
		} else if err := AddTokenToBlacklistE(accessTokenString, claims.ExpiresAt.Time); err != nil {
			return err
		}
	}

	if refreshTokenString != "" {
		refreshClaims, err := ParseRefreshToken(refreshTokenString)
		if err != nil {
			if accessErr != nil {
				return accessErr
			}
			return err
		}
		if err := AddTokenToBlacklistE(refreshTokenString, refreshClaims.ExpiresAt.Time); err != nil {
			return err
		}
		return nil
	}

	return accessErr
}

// RefreshToken 使用刷新令牌获取新的访问令牌
func RefreshToken(refreshTokenString string) (string, error) {
	claims, err := ParseRefreshToken(refreshTokenString)
	if err != nil {
		return "", err
	}
	if claims.TokenType != "refresh" {
		return "", jwt.ErrTokenInvalidClaims
	}
	return GenerateTokenWithSession(claims.UserID, claims.Username, claims.Role, claims.ID)
}

func ParseAccessToken(tokenString string) (*Claims, error) {
	claims, err := ParseToken(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.TokenType != "access" {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return claims, nil
}

func ParseRefreshToken(tokenString string) (*Claims, error) {
	claims, err := ParseToken(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.TokenType != "refresh" {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return claims, nil
}

// claimRefreshToken atomically revokes a refresh token before it is rotated.
// Redis failures are deliberately not downgraded to process-local storage because
// a distributed refresh token must not be replaced without durable revocation.
func claimRefreshToken(token string, expireAt time.Time) error {
	expiration := time.Until(expireAt)
	if expiration <= 0 {
		return errors.New("refresh token has expired")
	}

	client, useRedis, err := jwtRedis()
	if err != nil {
		return fmt.Errorf("claim refresh token: %w", err)
	}
	if useRedis {
		if client == nil {
			return errors.New("refresh token claim store is unavailable")
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		claimed, err := client.SetNX(ctx, jwtBlacklistKeyPrefix+token, "1", expiration).Result()
		if err := jwtReport(err); err != nil {
			return fmt.Errorf("claim refresh token in redis: %w", err)
		}
		if !claimed {
			return errRefreshTokenAlreadyUsed
		}
		return nil
	}

	jwtBlacklist.Lock()
	defer jwtBlacklist.Unlock()
	if existingExpiration, exists := jwtBlacklist.tokens[token]; exists {
		if time.Now().Before(existingExpiration) {
			return errRefreshTokenAlreadyUsed
		}
		delete(jwtBlacklist.tokens, token)
	}
	jwtBlacklist.tokens[token] = expireAt
	return nil
}

// RotateRefreshToken 使用刷新令牌轮换新的 token 对
func RotateRefreshToken(refreshTokenString string) (string, string, error) {
	claims, err := ParseRefreshToken(refreshTokenString)
	if err != nil {
		return "", "", err
	}
	if claims.TokenType != "refresh" {
		return "", "", jwt.ErrTokenInvalidClaims
	}

	accessToken, replacementRefreshToken, err := GenerateTokenPair(claims.UserID, claims.Username, claims.Role)
	if err != nil {
		return "", "", err
	}
	if err := claimRefreshToken(refreshTokenString, claims.ExpiresAt.Time); err != nil {
		return "", "", err
	}
	return accessToken, replacementRefreshToken, nil
}

// generateRandomToken 生成随机token
func generateRandomToken() string {
	return uuid.New().String()
}

// GenerateSecretSessionToken 生成密钥访问会话token
func GenerateSecretSessionToken(userID, appID string, expiresIn time.Duration) string {
	token, _ := GenerateSecretSessionTokenE(userID, appID, expiresIn)
	return token
}

func GenerateSecretSessionTokenE(userID, appID string, expiresIn time.Duration) (string, error) {
	token := generateRandomToken()
	key := secretSessionKey(userID, appID)

	client, useRedis, err := jwtRedis()
	if err != nil {
		return "", fmt.Errorf("写入密钥会话失败: %w", err)
	}
	if useRedis {
		if client == nil {
			return "", errors.New("密钥会话存储不可用")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := jwtReport(client.Set(ctx, key, token, expiresIn).Err()); err != nil {
			return "", fmt.Errorf("写入密钥会话失败: %w", err)
		}
	} else {
		// 使用内存存储
		secretSessions.Lock()
		defer secretSessions.Unlock()
		secretSessions.sessions[key] = struct {
			token     string
			expiresAt time.Time
		}{
			token:     token,
			expiresAt: time.Now().Add(expiresIn),
		}
	}

	return token, nil
}

func constantTimeSecretSessionTokenEqual(storedToken, token string) bool {
	if len(storedToken) != len(token) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(storedToken), []byte(token)) == 1
}

// ValidateSecretSessionToken 验证密钥访问会话token
func ValidateSecretSessionToken(userID, appID, token string) bool {
	key := secretSessionKey(userID, appID)

	client, useRedis, err := jwtRedis()
	if err != nil {
		return false
	}
	if useRedis && client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		storedToken, err := client.Get(ctx, key).Result()
		_ = jwtReport(err)
		return err == nil && constantTimeSecretSessionTokenEqual(storedToken, token)
	}

	secretSessions.RLock()
	defer secretSessions.RUnlock()

	if session, exists := secretSessions.sessions[key]; exists {
		if time.Now().After(session.expiresAt) {
			// Re-check expiry under the write lock so a concurrently issued session is never evicted.
			secretSessions.RUnlock()
			secretSessions.Lock()
			if current, stillExists := secretSessions.sessions[key]; stillExists {
				if !time.Now().After(current.expiresAt) {
					matched := constantTimeSecretSessionTokenEqual(current.token, token)
					secretSessions.Unlock()
					secretSessions.RLock()
					return matched
				}
				delete(secretSessions.sessions, key)
			}
			secretSessions.Unlock()
			secretSessions.RLock()
			return false
		}
		return constantTimeSecretSessionTokenEqual(session.token, token)
	}
	return false
}

// InvalidateSecretSession 使密钥访问会话失效
func InvalidateSecretSession(userID, appID string) {
	key := secretSessionKey(userID, appID)

	client, useRedis, err := jwtRedis()
	if err != nil {
		return
	}
	if useRedis && client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = jwtReport(client.Del(ctx, key).Err())
	} else {
		secretSessions.Lock()
		defer secretSessions.Unlock()
		delete(secretSessions.sessions, key)
	}
}

func secretSessionKey(userID, appID string) string {
	return SharedKeyPrefix + "secret_session:" + userID + ":" + appID
}
