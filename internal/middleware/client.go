/******************************************************************************
 *  File: internal/middleware/client.go
 *  Description: HTTP middleware for client, providing nonceCache and related types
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

package middleware

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/zeebo/blake3"
	"go.uber.org/zap"
	"golang.org/x/crypto/curve25519"
)

// ========== 常量定义 ==========

const (
	// 时间戳有效窗口（秒）
	TimestampWindow = 300 // 5分钟

	// Nonce 缓存过期时间（秒）
	NonceCacheExpiry = 600 // 10分钟
	// DefaultNonceStoreMaxEntries 是单机内存 nonce store 的默认容量。
	DefaultNonceStoreMaxEntries = 100000

	// 请求体最大大小（10MB）
	MaxRequestBodySize = 10 * 1024 * 1024

	// AES-128-GCM 参数
	AESKeySize   = 16 // 128位
	AESNonceSize = 12

	// Ed25519 签名大小
	Ed25519SignatureSize = 64

	dynamicAESContext         = "HEXLM-DYNAMIC-AES-128-GCM"
	keyLifecycleHeaderName    = "X-Key-Lifecycle"
	keyLifecycleRequest       = "request"
	keyLifecycleSession       = "session"
	clientSessionInvalidError = "会话无效或已过期"
)

// ========== Nonce 缓存（防重放攻击）==========

type nonceCache struct {
	mu      sync.RWMutex
	nonces  map[string]int64 // nonce -> 过期时间戳
	maxSize int

	lifecycleMu sync.Mutex
	ticker      *time.Ticker
	stop        chan struct{}
	stopOnce    *sync.Once
	done        chan struct{}
}

type NonceStoreStats struct {
	TotalItems   int
	Active       int
	Expired      int
	MaxSize      int
	UsagePercent float64
}

var globalNonceCache = newNonceCache(DefaultNonceStoreMaxEntries)

func newNonceCache(maxSize int) *nonceCache {
	return &nonceCache{
		nonces:  make(map[string]int64),
		maxSize: maxSize,
	}
}

// startCleanupTask 启动定期清理任务
func (nc *nonceCache) startCleanupTask() {
	if nc == nil {
		return
	}

	nc.lifecycleMu.Lock()
	if nc.stop != nil {
		// A stopped worker keeps ownership until it has exited. This prevents a
		// concurrent restart from leaving two cleanup goroutines behind.
		nc.lifecycleMu.Unlock()
		return
	}
	ticker := time.NewTicker(5 * time.Minute)
	stop := make(chan struct{})
	stopOnce := &sync.Once{}
	done := make(chan struct{})
	nc.ticker = ticker
	nc.stop = stop
	nc.stopOnce = stopOnce
	nc.done = done
	nc.lifecycleMu.Unlock()

	go func() {
		defer ticker.Stop()
		defer func() {
			nc.lifecycleMu.Lock()
			close(done)
			if nc.done == done {
				nc.ticker = nil
				nc.stop = nil
				nc.stopOnce = nil
				nc.done = nil
			}
			nc.lifecycleMu.Unlock()
		}()

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				nc.cleanupExpired()
			}
		}
	}()
}

func (nc *nonceCache) stopCleanupTask() {
	if nc == nil {
		return
	}
	nc.lifecycleMu.Lock()
	stop := nc.stop
	stopOnce := nc.stopOnce
	if stop != nil && stopOnce != nil {
		stopOnce.Do(func() { close(stop) })
	}
	nc.lifecycleMu.Unlock()
}

func (nc *nonceCache) waitCleanupTask(ctx context.Context) error {
	if nc == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	nc.lifecycleMu.Lock()
	done := nc.done
	nc.lifecycleMu.Unlock()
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

// cleanupExpired 清理过期的 nonce（定时任务调用）
func (nc *nonceCache) cleanupExpired() {
	nc.mu.Lock()
	defer nc.mu.Unlock()

	now := time.Now().Unix()
	nc.cleanupExpiredLocked(now)
}

func (nc *nonceCache) cleanupExpiredLocked(now int64) {
	for k, v := range nc.nonces {
		if v < now {
			delete(nc.nonces, k)
		}
	}
}

func (nc *nonceCache) Stats() NonceStoreStats {
	nc.mu.RLock()
	defer nc.mu.RUnlock()

	now := time.Now().Unix()
	total := len(nc.nonces)
	expired := 0
	for _, expireAt := range nc.nonces {
		if expireAt < now {
			expired++
		}
	}

	usagePercent := 0.0
	if nc.maxSize > 0 {
		usagePercent = float64(total) / float64(nc.maxSize) * 100
	}

	return NonceStoreStats{
		TotalItems:   total,
		Active:       total - expired,
		Expired:      expired,
		MaxSize:      nc.maxSize,
		UsagePercent: usagePercent,
	}
}

func GetNonceStoreStats() NonceStoreStats {
	return globalNonceCache.Stats()
}

// CheckAndSet 检查并记录 nonce，返回 true 表示有效（未使用过）
func (nc *nonceCache) CheckAndSet(nonce string, expireAt int64) bool {
	nc.mu.Lock()
	defer nc.mu.Unlock()

	now := time.Now().Unix()

	// 检查是否已存在
	if existingExpireAt, exists := nc.nonces[nonce]; exists {
		if existingExpireAt >= now {
			return false // 重放攻击
		}
		delete(nc.nonces, nonce)
	}

	if nc.maxSize > 0 && len(nc.nonces) >= nc.maxSize {
		nc.cleanupExpiredLocked(now)
		if len(nc.nonces) >= nc.maxSize {
			// Never evict an active nonce: doing so would let a still-valid
			// request be replayed. The caller can retry after expiry cleanup.
			return false
		}
	}

	// 记录新 nonce
	nc.nonces[nonce] = expireAt
	return true
}

// StartNonceCleanupTask 启动 Nonce 缓存清理任务（在 main.go 中调用）
func StartNonceCleanupTask() {
	globalNonceCache.startCleanupTask()
}

// StopNonceCleanupTask requests the process-local nonce cleanup worker to stop.
func StopNonceCleanupTask() {
	globalNonceCache.stopCleanupTask()
}

// WaitNonceCleanupTask waits for the process-local nonce cleanup worker to exit.
func WaitNonceCleanupTask(ctx context.Context) error {
	return globalNonceCache.waitCleanupTask(ctx)
}

// nonceCacheKeyPrefix 共享缓存中 nonce 记录的 key 前缀，避免与其他业务缓存冲突。
const nonceCacheKeyPrefix = "nonce:"

// checkAndSetNonce 记录 nonce 用于防重放。
// Redis 可用时使用全局共享缓存 kit.GlobalCache（多实例部署接入 Redis 后可跨实例防重放），
// Redis 未启用或调用出错时回退到进程内专用 nonce store，避免挤占业务缓存容量。
// 返回 true 表示 nonce 未被使用过（新请求），false 表示重放。
func checkAndSetNonce(ctx context.Context, appID, nonce string) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	cacheKey := nonceCacheKeyPrefix + appID + ":" + nonce
	ttl := time.Duration(NonceCacheExpiry) * time.Second

	if core.RedisEnabled && kit.GlobalCache != nil {
		if ok, err := kit.GlobalCache.SetNX(ctx, cacheKey, "1", ttl); err == nil {
			return ok
		}
		// Redis 路径出错，回退到进程内专用 nonce store（降级，仍提供单实例防重放）
	}

	return globalNonceCache.CheckAndSet(appID+":"+nonce, time.Now().Unix()+NonceCacheExpiry)
}

// ========== 快速拒绝验证（预签名）==========

// VerifyPreSign 快速预签名验证（不解密）
// 预签名格式：Ed25519 签名(app_id + timestamp + nonce + body_hash)
// 使用客户端的 Ed25519 公钥验证，可在解密前快速拒绝
func VerifyPreSign(appID, timestamp, nonce string, bodyHash []byte, edPublicKey []byte, preSignHex string) bool {
	if len(edPublicKey) != ed25519.PublicKeySize {
		return false
	}

	preSign, err := hex.DecodeString(preSignHex)
	if err != nil || len(preSign) != Ed25519SignatureSize {
		return false
	}

	// 构造签名数据：app_id + timestamp + nonce + body_hash
	signData := []byte(appID + timestamp + nonce)
	signData = append(signData, bodyHash...)

	return ed25519.Verify(ed25519.PublicKey(edPublicKey), signData, preSign)
}

// QuickRejectCheck 快速拒绝检查（在解密前执行）
// 返回：是否通过，错误原因
func QuickRejectCheck(appID, timestamp, nonceHeader, preSign string, body []byte, app *models.App) (bool, string) {
	now := time.Now().Unix()

	// 1. 验证时间戳
	if timestamp == "" {
		return false, "缺少时间戳"
	}

	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false, "时间戳格式错误"
	}

	diff := now - ts
	if diff < 0 {
		diff = -diff
	}
	if diff > TimestampWindow {
		return false, "请求已过期"
	}

	// 2. 验证 Nonce（防重放）
	if nonceHeader == "" {
		return false, "缺少随机数"
	}

	// 3. 预签名验证（如果有客户端公钥且提供了预签名）
	if preSign != "" && app.EdPublicKey != "" {
		edPubKey, err := hex.DecodeString(app.EdPublicKey)
		if err == nil && len(edPubKey) == ed25519.PublicKeySize {
			// 预签名必须绑定原始请求体字节，防止同长度请求互换。
			bodyHash := blake3Hash(body)
			if !VerifyPreSign(appID, timestamp, nonceHeader, bodyHash, edPubKey, preSign) {
				return false, "预签名验证失败"
			}
		}
	}

	return true, ""
}

// ========== 密钥派生函数 ==========

// deriveKeyFromBytes 使用 Blake3 从原始字节派生指定长度的密钥
// 与 Python 客户端 blake3.blake3(data, derive_key_context=context).digest(length=keyLen) 一致
func deriveKeyFromBytes(secretKey []byte, context string, keyLen int) []byte {
	hasher := blake3.NewDeriveKey(context)
	// blake3 Hasher.Write is documented to never return an error.
	_, _ = hasher.Write(secretKey)
	key := make([]byte, keyLen)
	// blake3 Digest.Read always fills the provided buffer and never returns an error.
	_, _ = hasher.Digest().Read(key)
	return key
}

// blake3Hash 计算 Blake3 哈希
func blake3Hash(data []byte) []byte {
	hasher := blake3.New()
	// blake3 Hasher.Write is documented to never return an error.
	_, _ = hasher.Write(data)
	return hasher.Sum(nil)
}

// ========== 轻量模式 (Lightweight) - XOR 混淆 ==========

// LightweightEncrypt 轻量模式加密 - 使用 XOR 与版本密钥混淆
// 返回: nonce(16字节) + ciphertext
func LightweightEncrypt(plaintext []byte, versionKey string, appID, timestamp string) ([]byte, error) {
	// 1. 解码版本密钥
	keyBytes, err := base64.StdEncoding.DecodeString(versionKey)
	if err != nil {
		return nil, fmt.Errorf("解码版本密钥失败: %w", err)
	}
	if len(keyBytes) < 16 {
		return nil, fmt.Errorf("版本密钥长度不足")
	}

	// 2. 生成随机 nonce (16字节)
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	// 3. 派生加密密钥：使用 Blake3 从 version_key + nonce 派生
	encKey := deriveKeyFromBytes(append(keyBytes[:16], nonce...), "HEXLM-LIGHTWEIGHT-XOR", len(plaintext))

	// 4. XOR 加密
	ciphertext := make([]byte, len(plaintext))
	for i := range plaintext {
		ciphertext[i] = plaintext[i] ^ encKey[i]
	}

	// 5. 返回: nonce + ciphertext
	result := make([]byte, 16+len(ciphertext))
	copy(result[:16], nonce)
	copy(result[16:], ciphertext)

	return result, nil
}

// LightweightDecrypt 轻量模式解密 - 使用 XOR 与版本密钥还原
// 数据格式: nonce(16字节) + ciphertext
func LightweightDecrypt(data []byte, versionKey string, appID, timestamp string) ([]byte, error) {
	if len(data) < 16 {
		return nil, ErrDataTooShort
	}

	// 1. 解析数据
	nonce := data[:16]
	ciphertext := data[16:]

	// 2. 解码版本密钥
	keyBytes, err := base64.StdEncoding.DecodeString(versionKey)
	if err != nil {
		return nil, fmt.Errorf("解码版本密钥失败: %w", err)
	}
	if len(keyBytes) < 16 {
		return nil, fmt.Errorf("版本密钥长度不足")
	}

	// 3. 派生解密密钥
	decKey := deriveKeyFromBytes(append(keyBytes[:16], nonce...), "HEXLM-LIGHTWEIGHT-XOR", len(ciphertext))

	// 4. XOR 解密
	plaintext := make([]byte, len(ciphertext))
	for i := range ciphertext {
		plaintext[i] = ciphertext[i] ^ decKey[i]
	}

	return plaintext, nil
}

// ========== 静态模式 (Static) - 服务端公钥直接加密 ==========

// StaticEncrypt 静态模式加密（服务端响应用）
// 使用服务端 X25519 公钥直接加密，无需密钥协商
// 返回: ephemeralPubKey(32字节) + nonce(12字节) + ciphertext
func StaticEncrypt(plaintext []byte, serverX25519PublicKey, appID, timestamp string) ([]byte, error) {
	// 1. 解码服务端公钥
	serverPubBytes, err := base64.StdEncoding.DecodeString(serverX25519PublicKey)
	if err != nil {
		return nil, fmt.Errorf("解码服务端公钥失败: %w", err)
	}
	if len(serverPubBytes) != 32 {
		return nil, fmt.Errorf("服务端公钥长度错误")
	}

	// 2. 生成临时密钥对
	var ephemeralPriv, ephemeralPub [32]byte
	if _, err := rand.Read(ephemeralPriv[:]); err != nil {
		return nil, err
	}
	curve25519.ScalarBaseMult(&ephemeralPub, &ephemeralPriv)

	// 3. 执行 X25519 密钥协商（临时私钥 + 服务端公钥）
	var serverPub [32]byte
	copy(serverPub[:], serverPubBytes)
	sharedSecret, err := curve25519.X25519(ephemeralPriv[:], serverPub[:])
	if err != nil {
		return nil, fmt.Errorf("协商静态响应密钥失败: %w", err)
	}

	// 4. 派生 AES 密钥
	key := deriveKeyFromBytes(sharedSecret, "HEXLM-STATIC-AES-128-GCM", AESKeySize)

	// 5. 创建 AES-GCM
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// 6. 生成随机 nonce
	nonce := make([]byte, AESNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	// 7. AAD = appID + timestamp
	aad := []byte(appID + timestamp)

	// 8. 加密
	ciphertext := gcm.Seal(nil, nonce, plaintext, aad)

	// 9. 返回：临时公钥 + nonce + 密文
	result := make([]byte, 32+len(nonce)+len(ciphertext))
	copy(result[:32], ephemeralPub[:])
	copy(result[32:44], nonce)
	copy(result[44:], ciphertext)

	return result, nil
}

// StaticDecrypt 静态模式解密（服务端接收用）
// 数据格式: ephemeralPubKey(32字节) + nonce(12字节) + ciphertext
func StaticDecrypt(data []byte, serverX25519PrivateKey, appID, timestamp string) ([]byte, error) {
	minLen := 32 + AESNonceSize + 16 // 公钥 + nonce + tag
	if len(data) < minLen {
		return nil, ErrDataTooShort
	}

	// 1. 解析数据
	clientPubBytes := data[:32]
	nonce := data[32:44]
	ciphertext := data[44:]

	// 2. 解码服务端私钥
	serverPrivBytes, err := base64.StdEncoding.DecodeString(serverX25519PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("解码服务端私钥失败: %w", err)
	}
	if len(serverPrivBytes) != 32 {
		return nil, fmt.Errorf("服务端私钥长度错误")
	}

	// 3. 执行 X25519 密钥协商
	var serverPriv, clientPub [32]byte
	copy(serverPriv[:], serverPrivBytes)
	copy(clientPub[:], clientPubBytes)
	sharedSecret, err := curve25519.X25519(serverPriv[:], clientPub[:])
	if err != nil {
		return nil, fmt.Errorf("协商静态请求密钥失败: %w", err)
	}

	// 4. 派生 AES 密钥
	key := deriveKeyFromBytes(sharedSecret, "HEXLM-STATIC-AES-128-GCM", AESKeySize)

	// 5. 创建 AES-GCM
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// 6. AAD = appID + timestamp
	aad := []byte(appID + timestamp)

	// 7. 解密
	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("解密失败: %w", err)
	}

	return plaintext, nil
}

// ========== 动态模式 (Dynamic) - X25519 ECDH 临时密钥 ==========
// 新设计：非对称密钥协商 + 对称加密 + 非对称签名
// 请求格式：[64字节Ed25519签名][32字节临时X25519公钥][12字节nonce][加密数据]

// DynamicEncrypt 动态模式加密（服务端响应用）
// 每次响应生成新的临时密钥对，实现前向保密
// 返回: serverEphemeralPub(32字节) + nonce(12字节) + ciphertext
func DynamicEncrypt(plaintext []byte, clientEphemeralPubKey, appID, timestamp string) ([]byte, error) {
	// 1. 解码客户端临时公钥（Base64 格式）
	clientPubBytes, err := base64.StdEncoding.DecodeString(clientEphemeralPubKey)
	if err != nil {
		return nil, fmt.Errorf("解码客户端公钥失败: %w", err)
	}
	if len(clientPubBytes) != 32 {
		return nil, fmt.Errorf("客户端公钥长度错误")
	}

	// 2. 生成服务端临时密钥对（每次响应都生成新的，实现 PFS）
	var serverEphemeralPriv, serverEphemeralPub [32]byte
	if _, err := rand.Read(serverEphemeralPriv[:]); err != nil {
		return nil, fmt.Errorf("生成临时私钥失败: %w", err)
	}
	curve25519.ScalarBaseMult(&serverEphemeralPub, &serverEphemeralPriv)

	// 3. 执行 X25519 密钥协商（服务端临时私钥 + 客户端临时公钥）
	var clientPub [32]byte
	copy(clientPub[:], clientPubBytes)
	sharedSecret, err := curve25519.X25519(serverEphemeralPriv[:], clientPub[:])
	if err != nil {
		return nil, fmt.Errorf("协商动态响应密钥失败: %w", err)
	}

	// 4. 派生 AES 密钥
	key := deriveKeyFromBytes(sharedSecret, dynamicAESContext, AESKeySize)

	// 5. 创建 AES-GCM
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// 6. 生成随机 nonce
	nonce := make([]byte, AESNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	// 7. AAD = appID + timestamp
	aad := []byte(appID + timestamp)

	// 8. 加密
	ciphertext := gcm.Seal(nil, nonce, plaintext, aad)

	// 9. 返回：服务端临时公钥 + nonce + 密文
	// 注意：临时私钥在此函数结束后即销毁，实现真正的 PFS
	result := make([]byte, 32+len(nonce)+len(ciphertext))
	copy(result[:32], serverEphemeralPub[:])
	copy(result[32:44], nonce)
	copy(result[44:], ciphertext)

	return result, nil
}

// DynamicEncryptReuse 会话级加密（复用共享密钥，性能最高）
// 使用已计算好的 sharedSecret 加密，无需再次 ECDH
// 返回: nonce(12字节) + ciphertext（无公钥，因为复用 S1）
func DynamicEncryptReuse(plaintext []byte, sharedSecret []byte, appID, timestamp string) ([]byte, error) {
	// 1. 派生 AES 密钥
	key := deriveKeyFromBytes(sharedSecret, dynamicAESContext, AESKeySize)

	// 2. 创建 AES-GCM
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// 3. 生成随机 nonce
	nonce := make([]byte, AESNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	// 4. AAD = appID + timestamp
	aad := []byte(appID + timestamp)

	// 5. 加密
	ciphertext := gcm.Seal(nil, nonce, plaintext, aad)

	// 6. 返回：nonce + 密文（无公钥，客户端用已保存的 S1 解密）
	result := make([]byte, len(nonce)+len(ciphertext))
	copy(result[:12], nonce)
	copy(result[12:], ciphertext)

	return result, nil
}

// DynamicDecryptResult 动态模式解密结果
type DynamicDecryptResult struct {
	Plaintext    []byte
	SharedSecret []byte // 共享密钥，用于会话级响应加密
	ClientPubKey []byte // 客户端临时公钥
}

// DynamicDecrypt 动态模式解密（服务端接收用）
// 返回解密结果和共享密钥（用于会话级响应）
// 数据格式: ephemeralPubKey(32字节) + nonce(12字节) + ciphertext
func DynamicDecrypt(data []byte, x25519PrivateKey string, appID, timestamp string) (*DynamicDecryptResult, error) {
	minLen := 32 + AESNonceSize + 16 // 公钥 + nonce + tag
	if len(data) < minLen {
		return nil, ErrDataTooShort
	}

	// 1. 解析数据
	clientPubBytes := data[:32]
	nonce := data[32:44]
	ciphertext := data[44:]

	// 2. 解码服务端 X25519 私钥（Base64 格式）
	serverPrivBytes, err := base64.StdEncoding.DecodeString(x25519PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("解码服务端私钥失败: %w", err)
	}
	if len(serverPrivBytes) != 32 {
		return nil, fmt.Errorf("服务端私钥长度错误")
	}

	// 3. 执行 X25519 密钥协商
	var serverPriv, clientPub [32]byte
	copy(serverPriv[:], serverPrivBytes)
	copy(clientPub[:], clientPubBytes)
	sharedSecret, err := curve25519.X25519(serverPriv[:], clientPub[:])
	if err != nil {
		return nil, fmt.Errorf("协商动态请求密钥失败: %w", err)
	}

	// 4. 派生 AES 密钥（使用原始字节，与 Python 客户端一致）
	key := deriveKeyFromBytes(sharedSecret, dynamicAESContext, AESKeySize)

	// 5. 创建 AES-GCM
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// 6. AAD = appID + timestamp
	aad := []byte(appID + timestamp)

	// 7. 解密
	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, err
	}

	return &DynamicDecryptResult{
		Plaintext:    plaintext,
		SharedSecret: sharedSecret[:],
		ClientPubKey: clientPubBytes,
	}, nil
}

// ========== 错误定义 ==========

var (
	ErrInvalidSignature = errors.New("签名验证失败")
	ErrDecryptFailed    = errors.New("解密失败")
	ErrInvalidData      = errors.New("数据格式无效")
	ErrDataTooShort     = errors.New("数据长度不足")
)

// ========== 签名计算与验证 ==========

// VerifyRequestSign 验证请求签名
// 返回: 是否验证通过
func VerifyRequestSign(path string, body []byte, timestamp, nonce, signKey, providedSign string, encryptionMode string, edPublicKey []byte) bool { // NOSONAR: preserve the exported legacy signature while internal callers use a typed input.
	return verifyLegacyRequestSign(legacyRequestSignInput{
		path: path, body: body, timestamp: timestamp, nonce: nonce,
		signKey: signKey, providedSign: providedSign,
	})
}

type legacyRequestSignInput struct {
	path, timestamp, nonce, signKey, providedSign string
	body                                          []byte
}

func verifyLegacyRequestSign(input legacyRequestSignInput) bool {
	// 空签名无效
	if input.providedSign == "" {
		return false
	}

	// 轻量/静态/动态模式：使用 Blake3 验证
	if input.signKey == "" {
		return false
	}
	signData := []byte(input.path + string(input.body) + input.timestamp + input.nonce + input.signKey)
	expectedHash := blake3Hash(signData)
	expectedSign := hex.EncodeToString(expectedHash)
	// 常量时间比较，防止时序侧信道泄露签名正确前缀
	return subtle.ConstantTimeCompare([]byte(expectedSign), []byte(input.providedSign)) == 1
}

// ========== 客户端认证中间件 ==========

// ClientAuth 客户端认证中间件（验证 app_id 和加密数据）
func ClientAuth() gin.HandlerFunc {
	return func(c *gin.Context) { authenticateClient(c) }
}

type clientAuthHeaders struct {
	appID, timestamp, nonce, sign, preSign, versionID, responsePubKey, requestPath string
}

func authenticateClient(c *gin.Context) {
	h := clientAuthHeaders{
		appID: c.GetHeader("X-App-ID"), timestamp: c.GetHeader("X-Timestamp"),
		nonce: c.GetHeader("X-Nonce"), sign: c.GetHeader("X-Sign"),
		preSign: c.GetHeader("X-Pre-Sign"), versionID: c.GetHeader("X-Version-ID"),
		responsePubKey: c.GetHeader("X-Response-Pub-Key"), requestPath: c.Request.URL.Path,
	}
	if h.appID == "" {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthVersion, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "缺少应用标识")
		return
	}
	app, err := core.GetAppConfig(h.appID)
	if err != nil || app.Status != "active" {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthVersion, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "应用不存在或已禁用")
		return
	}
	protocolVersion, err := normalizeClientProtocol(c.GetHeader("X-Client-Protocol"))
	if err != nil {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthVersion, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, err.Error())
		return
	}
	c.Set("client_protocol_version", protocolVersion)
	if isPlainClientEncryptionMode(app.EncryptionMode) {
		handlePlainClientAuth(c, plainClientAuthInput{
			app: app, protocolVersion: protocolVersion, requestPath: h.requestPath,
			appID: h.appID, timestamp: h.timestamp, nonce: h.nonce, sign: h.sign,
		})
		return
	}
	authenticateEncryptedClient(c, app, protocolVersion, h)
}

func authenticateEncryptedClient(c *gin.Context, app *models.App, protocolVersion string, h clientAuthHeaders) {
	bodyBytes, ok := readClientAuthBody(c)
	if !ok {
		return
	}
	if ok, reason := QuickRejectCheck(h.appID, h.timestamp, h.nonce, h.preSign, bodyBytes, app); !ok {
		recordHeartbeatClientAuthQuickReject(c, reason)
		respondError(c, http.StatusUnauthorized, reason)
		return
	}
	versionKey, err := resolveClientVersionKey(h.appID, h.versionID)
	if err != nil {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthVersion, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, err.Error())
		return
	}
	if app.EncryptionMode == "lightweight" {
		c.Set("lightweight_key", versionKey)
	}
	if !prepareEncryptedClientAuth(c, app, h, bodyBytes) {
		return
	}
	decryptedBody, err := decryptClientBody(c, app, protocolVersion, h, bodyBytes, versionKey)
	if err != nil {
		if c.IsAborted() {
			return
		}
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthDecrypt, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "数据解密失败: "+err.Error())
		return
	}
	if h.sign == "" {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthRequestSign, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "缺少请求签名")
		return
	}
	if !VerifyRequestSignWithProtocol(clientProtocolSignInput{path: h.requestPath, body: requestSignBody(decryptedBody, h.responsePubKey), timestamp: h.timestamp, nonce: h.nonce, signKey: versionKey, providedSign: h.sign, encryptionMode: app.EncryptionMode, protocol: protocolVersion}) {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthRequestSign, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "签名验证失败")
		return
	}
	if !checkAndSetNonce(c.Request.Context(), h.appID, h.nonce) {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthNonce, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "请求已处理过")
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(decryptedBody))
	c.Request.ContentLength = int64(len(decryptedBody))
	appCopy := *app
	c.Set("app", &appCopy)
	c.Set("app_db_id", app.AppID)
	c.Next()
}

func prepareEncryptedClientAuth(c *gin.Context, app *models.App, h clientAuthHeaders, body []byte) bool {
	if len(body) == 0 && h.responsePubKey != "" && responsePubKeyMode(app.EncryptionMode) {
		if !isBase64X25519PublicKey(h.responsePubKey) {
			respondError(c, http.StatusBadRequest, "响应加密密钥格式错误")
			return false
		}
		c.Set("client_ephemeral_pub_key", h.responsePubKey)
	}
	if len(body) > 0 {
		if reason := clientAuthKeyError(app); reason != "" {
			respondError(c, http.StatusUnauthorized, reason)
			return false
		}
	}
	return true
}

func clientAuthKeyError(app *models.App) string {
	switch app.EncryptionMode {
	case "static":
		if app.X25519PrivateKey == "" {
			return "应用未配置静态模式密钥"
		}
	case "dynamic":
		if app.X25519PrivateKey == "" {
			return "应用未配置动态模式密钥"
		}
	default:
		if app.EncryptionMode != "lightweight" && app.X25519PrivateKey == "" {
			return "应用未配置密钥"
		}
	}
	return ""
}

func decryptClientBody(c *gin.Context, app *models.App, protocolVersion string, h clientAuthHeaders, body []byte, versionKey string) ([]byte, error) {
	if len(body) == 0 {
		return nil, nil
	}
	encryptedData, err := base64.StdEncoding.DecodeString(string(body))
	if err != nil {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthDecrypt, http.StatusBadRequest)
		respondError(c, http.StatusBadRequest, "数据格式错误: "+err.Error())
		return nil, err
	}
	switch app.EncryptionMode {
	case "lightweight":
		if isClientProtocolV2(protocolVersion) {
			return LightweightDecryptV2(encryptedData, versionKey, h.appID, h.timestamp)
		}
		return LightweightDecrypt(encryptedData, versionKey, h.appID, h.timestamp)
	case "static":
		var plain []byte
		if isClientProtocolV2(protocolVersion) {
			plain, err = StaticDecryptV2(encryptedData, app.X25519PrivateKey, h.appID, h.timestamp)
		} else {
			plain, err = StaticDecrypt(encryptedData, app.X25519PrivateKey, h.appID, h.timestamp)
		}
		if err == nil && len(encryptedData) >= 32 {
			c.Set("client_ephemeral_pub_key", base64.StdEncoding.EncodeToString(encryptedData[:32]))
		}
		return plain, err
	case "dynamic":
		return decryptAndStoreDynamicPayload(c, encryptedData, app.X25519PrivateKey, h, protocolVersion)
	default:
		return decryptAndStoreDynamicPayload(c, encryptedData, app.X25519PrivateKey, h, protocolVersion)
	}
}

func decryptAndStoreDynamicPayload(c *gin.Context, data []byte, privateKey string, h clientAuthHeaders, protocolVersion string) ([]byte, error) {
	result, err := decryptDynamicClientPayload(data, privateKey, h.appID, h.timestamp, protocolVersion)
	if err != nil {
		return nil, err
	}
	c.Set("shared_secret", result.SharedSecret)
	c.Set("client_ephemeral_pub_key", base64.StdEncoding.EncodeToString(result.ClientPubKey))
	return result.Plaintext, nil
}

func decryptDynamicClientPayload(data []byte, privateKey, appID, timestamp, protocolVersion string) (*DynamicDecryptResult, error) {
	if isClientProtocolV2(protocolVersion) {
		return DynamicDecryptV2(data, privateKey, appID, timestamp)
	}
	return DynamicDecrypt(data, privateKey, appID, timestamp)
}

func isPlainClientEncryptionMode(mode string) bool {
	return mode == "stone" || mode == "plain"
}

type plainClientAuthInput struct {
	app             *models.App
	protocolVersion string
	requestPath     string
	appID           string
	timestamp       string
	nonce           string
	sign            string
}

func handlePlainClientAuth(c *gin.Context, input plainClientAuthInput) {
	app := input.app
	protocolVersion := input.protocolVersion
	requestPath := input.requestPath
	appID := input.appID
	timestamp := input.timestamp
	nonce := input.nonce
	sign := input.sign
	if timestamp == "" {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthTimestamp, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "缺少时间戳")
		return
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthTimestamp, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "时间戳格式错误")
		return
	}
	if timestampExpired(ts) {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthTimestamp, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "请求已过期")
		return
	}
	if nonce == "" {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthNonce, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "缺少随机数")
		return
	}
	bodyBytes, ok := readClientAuthBody(c)
	if !ok {
		return
	}
	if !VerifyRequestSignWithProtocol(clientProtocolSignInput{
		path: requestPath, body: bodyBytes, timestamp: timestamp, nonce: nonce,
		signKey: app.SignKey, providedSign: sign, encryptionMode: app.EncryptionMode,
		protocol: protocolVersion,
	}) {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthRequestSign, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "签名验证失败")
		return
	}
	if !checkAndSetNonce(c.Request.Context(), appID, nonce) {
		recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, kit.HeartbeatDiagnosticReasonClientAuthNonce, http.StatusUnauthorized)
		respondError(c, http.StatusUnauthorized, "请求已处理过")
		return
	}
	c.Set("app", app)
	c.Set("app_db_id", app.AppID)
	c.Next()
}

func readClientAuthBody(c *gin.Context) ([]byte, bool) {
	bodyBytes, err := io.ReadAll(io.LimitReader(c.Request.Body, MaxRequestBodySize))
	if err != nil {
		kit.BusinessError(c, kit.CodeParamError, "读取请求体失败")
		c.Abort()
		return nil, false
	}
	if int64(len(bodyBytes)) >= MaxRequestBodySize {
		kit.BusinessError(c, kit.CodeRequestTooLarge, kit.GetErrorMessage(kit.CodeRequestTooLarge))
		c.Abort()
		return nil, false
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
	return bodyBytes, true
}

func timestampExpired(timestamp int64) bool {
	diff := time.Now().Unix() - timestamp
	if diff < 0 {
		diff = -diff
	}
	return diff > TimestampWindow
}

func resolveClientVersionKey(appID, versionID string) (string, error) {
	if versionID == "" {
		return "", errors.New("缺少版本标识")
	}

	versionInfo, err := core.GetVersionInfoByVersionID(appID, versionID)
	if err != nil {
		return "", errors.New("版本不存在或未配置版本密钥")
	}
	if versionInfo.Status != "active" {
		return "", errors.New("版本已禁用")
	}
	if versionInfo.ConfigSignKey == "" {
		return "", errors.New("版本未配置版本密钥")
	}
	return versionInfo.ConfigSignKey, nil
}

// ========== 响应加密中间件 ==========

// EncryptedResponseWriter 加密响应写入器
type EncryptedResponseWriter struct {
	gin.ResponseWriter
	body          *bytes.Buffer
	app           *models.App
	nonce         string
	status        int
	headerWritten bool
}

func (w *EncryptedResponseWriter) Write(b []byte) (int, error) {
	w.WriteHeaderNow()
	return w.body.Write(b)
}

func (w *EncryptedResponseWriter) WriteString(value string) (int, error) {
	w.WriteHeaderNow()
	return w.body.WriteString(value)
}

func (w *EncryptedResponseWriter) WriteHeader(code int) {
	if code > 0 && !w.Written() {
		w.status = code
	}
}

func (w *EncryptedResponseWriter) WriteHeaderNow() {
	if !w.Written() {
		w.headerWritten = true
	}
}

func (w *EncryptedResponseWriter) Status() int {
	return w.status
}

func (w *EncryptedResponseWriter) Size() int {
	if w.ResponseWriter.Written() {
		return w.ResponseWriter.Size()
	}
	return w.body.Len()
}

func (w *EncryptedResponseWriter) Written() bool {
	return w.headerWritten || w.ResponseWriter.Written()
}

func (w *EncryptedResponseWriter) Flush() {
	w.WriteHeaderNow()
}

// ResponseEncryption 响应加密中间件
func ResponseEncryption() gin.HandlerFunc {
	return func(c *gin.Context) { encryptClientResponse(c) }
}

func encryptClientResponse(c *gin.Context) {
	appInterface, exists := c.Get("app")
	if !exists {
		c.Next()
		return
	}
	app := appInterface.(*models.App)
	protocolValue, _ := c.Get("client_protocol_version")
	protocolVersion, _ := protocolValue.(string)
	if isPlainClientEncryptionMode(app.EncryptionMode) {
		c.Next()
		return
	}
	keyLifecycle := c.GetHeader(keyLifecycleHeaderName)
	if keyLifecycle == "" {
		keyLifecycle = keyLifecycleRequest
	}
	clientEphemeralPubKey, _ := c.Get("client_ephemeral_pub_key")
	clientPubKeyStr, _ := clientEphemeralPubKey.(string)
	sharedSecretInterface, _ := c.Get("shared_secret")
	sharedSecret, _ := sharedSecretInterface.([]byte)
	if reason := validateResponseEncryptionContext(app, keyLifecycle, clientPubKeyStr, sharedSecret); reason != "" {
		respondError(c, http.StatusBadRequest, reason)
		return
	}
	encWriter := &EncryptedResponseWriter{ResponseWriter: c.Writer, body: bytes.NewBuffer(nil), app: app, nonce: c.GetHeader("X-Nonce"), status: c.Writer.Status()}
	c.Writer = encWriter
	c.Next()
	writeEncryptedClientResponse(c, encWriter, app, protocolVersion, keyLifecycle, clientPubKeyStr, sharedSecret)
}

func writeEncryptedClientResponse(c *gin.Context, encWriter *EncryptedResponseWriter, app *models.App, protocolVersion, keyLifecycle, clientPubKey string, sharedSecret []byte) {
	plaintext := encWriter.body.Bytes()
	if len(plaintext) == 0 {
		encWriter.ResponseWriter.WriteHeader(encWriter.Status())
		return
	}
	plaintext = ApplyMappingWithContext(c.Request.Context(), app.AppID, plaintext)
	responseTimestamp := fmt.Sprintf("%d", time.Now().Unix())
	lightweightKey, _ := c.Get("lightweight_key")
	key, _ := lightweightKey.(string)
	result, err := encryptClientResponsePayload(plaintext, app, clientResponseEncryptionInput{
		appID: app.AppID, protocolVersion: protocolVersion, keyLifecycle: keyLifecycle,
		clientPubKey: clientPubKey, sharedSecret: sharedSecret, lightweightKey: key,
		timestamp: responseTimestamp,
	})
	if err != nil || result.encrypted == nil {
		kit.Logger.Error("响应加密失败", zap.String("app_id", app.AppID), zap.String("encryption_mode", app.EncryptionMode), zap.Error(err))
		encWriter.ResponseWriter.WriteHeader(encWriter.Status())
		return
	}
	if result.lifecycle != "" {
		encWriter.ResponseWriter.Header().Set(keyLifecycleHeaderName, result.lifecycle)
	}
	setEncryptedResponseHeaders(encWriter.ResponseWriter, app.EncryptionMode, protocolVersion, responseTimestamp)
	encodedResponse := base64.StdEncoding.EncodeToString(result.encrypted)
	encWriter.ResponseWriter.WriteHeader(encWriter.Status())
	if _, err := encWriter.ResponseWriter.Write([]byte(encodedResponse)); err != nil {
		kit.Logger.Warn("写入加密响应失败", zap.String("app_id", app.AppID), zap.Error(err))
	}
}

type clientResponseEncryptionResult struct {
	encrypted []byte
	lifecycle string
}

type clientResponseEncryptionInput struct {
	appID           string
	protocolVersion string
	keyLifecycle    string
	clientPubKey    string
	sharedSecret    []byte
	lightweightKey  string
	timestamp       string
}

func encryptClientResponsePayload(plaintext []byte, app *models.App, input clientResponseEncryptionInput) (clientResponseEncryptionResult, error) {
	switch app.EncryptionMode {
	case "lightweight":
		if isClientProtocolV2(input.protocolVersion) {
			encrypted, err := LightweightEncryptV2(plaintext, input.lightweightKey, input.appID, input.timestamp)
			return clientResponseEncryptionResult{encrypted: encrypted}, err
		}
		encrypted, err := LightweightEncrypt(plaintext, input.lightweightKey, input.appID, input.timestamp)
		return clientResponseEncryptionResult{encrypted: encrypted}, err
	case "static":
		if isClientProtocolV2(input.protocolVersion) {
			encrypted, err := StaticEncryptV2(plaintext, input.clientPubKey, input.appID, input.timestamp)
			return clientResponseEncryptionResult{encrypted: encrypted}, err
		}
		encrypted, err := StaticEncrypt(plaintext, input.clientPubKey, input.appID, input.timestamp)
		return clientResponseEncryptionResult{encrypted: encrypted}, err
	case "dynamic":
		return encryptDynamicClientResponse(plaintext, input, true)
	default:
		return encryptDynamicClientResponse(plaintext, input, false)
	}
}

func encryptDynamicClientResponse(plaintext []byte, input clientResponseEncryptionInput, setLifecycle bool) (clientResponseEncryptionResult, error) {
	if input.keyLifecycle == keyLifecycleSession && len(input.sharedSecret) == 32 {
		if isClientProtocolV2(input.protocolVersion) {
			encrypted, err := DynamicEncryptReuseV2(plaintext, input.sharedSecret, input.appID, input.timestamp)
			return clientResponseEncryptionResult{encrypted: encrypted, lifecycle: lifecycleHeaderValue(setLifecycle, keyLifecycleSession)}, err
		}
		encrypted, err := DynamicEncryptReuse(plaintext, input.sharedSecret, input.appID, input.timestamp)
		return clientResponseEncryptionResult{encrypted: encrypted, lifecycle: lifecycleHeaderValue(setLifecycle, keyLifecycleSession)}, err
	}
	if isClientProtocolV2(input.protocolVersion) {
		encrypted, err := DynamicEncryptV2(plaintext, input.clientPubKey, input.appID, input.timestamp)
		return clientResponseEncryptionResult{encrypted: encrypted, lifecycle: lifecycleHeaderValue(setLifecycle, keyLifecycleRequest)}, err
	}
	encrypted, err := DynamicEncrypt(plaintext, input.clientPubKey, input.appID, input.timestamp)
	return clientResponseEncryptionResult{encrypted: encrypted, lifecycle: lifecycleHeaderValue(setLifecycle, keyLifecycleRequest)}, err
}

func lifecycleHeaderValue(enabled bool, value string) string {
	if enabled {
		return value
	}
	return ""
}

func setEncryptedResponseHeaders(writer http.ResponseWriter, encryptionMode, protocolVersion, timestamp string) {
	header := writer.Header()
	header.Set("Content-Type", "application/octet-stream")
	header.Set("X-Encrypted", "true")
	header.Set("X-Encryption-Mode", encryptionMode)
	header.Set("X-Timestamp", timestamp)
	if isClientProtocolV2(protocolVersion) {
		header.Set("X-Client-Protocol", clientProtocolV2)
	}
	header.Del("Content-Length")
}

func requestSignBody(body []byte, responsePubKey string) []byte {
	if len(body) == 0 && responsePubKey != "" {
		return []byte(responsePubKey)
	}
	return body
}

func responsePubKeyMode(mode string) bool {
	switch mode {
	case "static", "dynamic":
		return true
	default:
		return mode != "" && mode != "plain" && mode != "stone" && mode != "lightweight"
	}
}

func validateResponseEncryptionContext(app *models.App, keyLifecycle, clientPubKeyStr string, sharedSecret []byte) string {
	if app.EncryptionMode == "lightweight" {
		return ""
	}
	if app.EncryptionMode != "static" && keyLifecycle == keyLifecycleSession && len(sharedSecret) == 32 {
		return ""
	}
	if !isBase64X25519PublicKey(clientPubKeyStr) {
		return "缺少响应加密密钥"
	}
	return ""
}

func isBase64X25519PublicKey(value string) bool {
	decoded, err := base64.StdEncoding.DecodeString(value)
	return err == nil && len(decoded) == 32
}

// ========== 会话认证中间件 ==========

// SessionAuth 会话认证中间件（验证 session token）
func SessionAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 会话令牌仅接受 X-Session-Token 头，不接受 URL query：
		// query 参数会泄漏到访问日志、Referer、浏览器历史与代理日志。
		token := c.GetHeader("X-Session-Token")

		if token == "" {
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthInvalidSession, http.StatusUnauthorized)
			respondError(c, http.StatusUnauthorized, "未登录")
			return
		}

		authContext, err := services.NewSessionService().BuildSessionAuthContext(token, GetAppFromContext(c))
		if err != nil {
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthInvalidSession, http.StatusUnauthorized)
			respondError(c, http.StatusUnauthorized, clientSessionInvalidError)
			return
		}
		if authContext == nil {
			respondError(c, http.StatusUnauthorized, clientSessionInvalidError)
			return
		}

		switch authContext.Failure {
		case services.SessionAuthFailureInvalidSession:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthInvalidSession, http.StatusUnauthorized)
			respondError(c, http.StatusUnauthorized, clientSessionInvalidError)
			return
		case services.SessionAuthFailureExpiredSession:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthExpiredSession, http.StatusUnauthorized)
			respondError(c, http.StatusUnauthorized, "会话已过期")
			return
		case services.SessionAuthFailureMissingApp:
			respondError(c, http.StatusUnauthorized, "应用不存在")
			return
		case services.SessionAuthFailureTimeout:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthTimeout, http.StatusUnauthorized)
			respondError(c, http.StatusUnauthorized, "会话已超时，请重新登录")
			return
		case services.SessionAuthFailureMaxLifetime:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthMaxLifetime, http.StatusUnauthorized)
			respondError(c, http.StatusUnauthorized, "会话已超过最大有效时长，请重新登录")
			return
		case services.SessionAuthFailureMissingUser:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthMissingUser, http.StatusUnauthorized)
			respondError(c, http.StatusUnauthorized, "用户不存在")
			return
		case services.SessionAuthFailureBannedUser:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthUserStatus, http.StatusForbidden)
			alert.SendEvent("auth.disabled_account_login", alert.LevelWarning,
				"session_banned_user:"+authContext.User.UserID,
				"停用账号尝试登录",
				"客户端会话检测到被禁用的用户",
				alert.Field{Key: "user_id", Value: authContext.User.UserID},
				alert.Field{Key: "app_id", Value: authContext.App.AppID},
				alert.Field{Key: "username", Value: authContext.User.Username},
			)
			respondError(c, http.StatusForbidden, "账号已被禁用")
			return
		case services.SessionAuthFailureFrozenUser:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthUserStatus, http.StatusForbidden)
			respondError(c, http.StatusForbidden, "账号已被冻结")
			return
		case services.SessionAuthFailureExpiredUser:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthUserStatus, http.StatusForbidden)
			respondError(c, http.StatusForbidden, "授权已过期")
			return
		case services.SessionAuthFailureHiddenUser:
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthUserStatus, http.StatusForbidden)
			respondError(c, http.StatusForbidden, "账号不可用")
			return
		}

		clientAppID, _ := c.Get("app_db_id")
		clientAppIDStr, _ := clientAppID.(string)
		if clientAppIDStr == "" || authContext.Session == nil || authContext.Session.AppID != clientAppIDStr {
			recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageSessionAuth, kit.HeartbeatDiagnosticReasonSessionAuthAppMismatch, http.StatusUnauthorized)
			respondError(c, http.StatusUnauthorized, "会话应用不匹配")
			return
		}

		// 存储到上下文
		c.Set("app", authContext.App)
		c.Set("app_db_id", authContext.App.AppID)
		c.Set("session", authContext.Session)
		c.Set("user", authContext.User)
		c.Set("user_id", authContext.User.UserID)

		c.Next()
	}
}

// ========== 上下文辅助函数 ==========

// GetAppFromContext 从上下文获取应用
func GetAppFromContext(c *gin.Context) *models.App {
	if app, exists := c.Get("app"); exists {
		return app.(*models.App)
	}
	return nil
}

// GetSessionFromContext 从上下文获取会话
func GetSessionFromContext(c *gin.Context) *models.Session {
	if session, exists := c.Get("session"); exists {
		return session.(*models.Session)
	}
	return nil
}

// GetUserFromContext 从上下文获取用户
func GetUserFromContext(c *gin.Context) *models.LicenseUser {
	if user, exists := c.Get("user"); exists {
		return user.(*models.LicenseUser)
	}
	return nil
}

// respondError 统一错误响应
func respondError(c *gin.Context, code int, message string) {
	kit.Error(c, code, message)
	c.Abort()
}

func recordHeartbeatDiagnosticFailure(c *gin.Context, stage kit.HeartbeatDiagnosticStage, reason kit.HeartbeatDiagnosticReason, status int) {
	if c == nil || c.FullPath() != "/client/heartbeat" {
		return
	}
	kit.RecordHeartbeatDiagnostic(stage, reason)
	if allowed, suppressed := allowHeartbeatDiagnosticWarning(stage, reason); allowed {
		kit.Logger.Warn("heartbeat request failed",
			zap.String("request_id", GetRequestID(c)),
			zap.String("route", c.FullPath()),
			zap.String("stage", string(stage)),
			zap.String("reason", string(reason)),
			zap.Int("http_status", status),
			zap.Int64("suppressed_count", suppressed),
		)
	}
}

func recordHeartbeatClientAuthQuickReject(c *gin.Context, message string) {
	reason := kit.HeartbeatDiagnosticReasonClientAuthPreSign
	if strings.Contains(message, "时间戳") {
		reason = kit.HeartbeatDiagnosticReasonClientAuthTimestamp
	} else if strings.Contains(message, "随机数") {
		reason = kit.HeartbeatDiagnosticReasonClientAuthNonce
	}
	recordHeartbeatDiagnosticFailure(c, kit.HeartbeatDiagnosticStageClientAuth, reason, http.StatusUnauthorized)
}

// ========== 客户端 SDK 文档 ==========

/*
HEXLM 客户端加密协议文档
========================

## 通用请求头

所有加密请求必须包含以下请求头：
- X-App-ID: 应用标识
- X-Timestamp: Unix 时间戳（秒）
- X-Nonce: 随机数（混淆/超前模式必需）

## 1. 高效模式 (Efficient) - Blake3 + AES-128-GCM

适用场景：普通商业软件，追求性能

### 密钥派生
```
key = Blake3.DeriveKey("HEXLM-AES-128-GCM", secretKey)[:16]
```

### 加密流程
```
1. nonce = random(12)  // 12字节随机数
2. aad = appID + timestamp
3. ciphertext = AES-128-GCM.Encrypt(key, nonce, plaintext, aad)
4. result = nonce + ciphertext  // 拼接后发送
```

### 请求示例
```
POST /client/login HTTP/1.1
X-App-ID: your_app_id
X-Timestamp: 1704067200
Content-Type: application/octet-stream

[12字节nonce][加密数据][16字节tag]
```

---

## 2. 混淆模式 (Obfuscation) - XChaCha20-Poly1305

适用场景：需要抗特征识别，防止协议被逆向

### 密钥派生
```
key = Blake3.DeriveKey("HEXLM-XCHACHA20-POLY1305", secretKey)[:32]
```

### 加密流程
```
1. nonce = random(24)  // 24字节随机数
2. aad = appID + timestamp
3. ciphertext = XChaCha20Poly1305.Seal(key, nonce, plaintext, aad)
4. result = nonce + ciphertext  // 拼接后发送
```

### 请求示例
```
POST /client/login HTTP/1.1
X-App-ID: your_app_id
X-Timestamp: 1704067200
X-Nonce: unique_request_id
Content-Type: application/octet-stream

[24字节nonce][加密数据][16字节tag]
```

---

## 3. 超前模式 (Advanced) - Kyber768 + Ed25519 + AES-128-GCM

适用场景：后量子安全，抗量子计算机攻击

### 密钥派生
```
keyMaterial = sharedSecret + secretKey  // sharedSecret 来自 Kyber768
key = Blake3.DeriveKey("HEXLM-ADVANCED-AES-128-GCM", keyMaterial)[:16]
```

### 加密流程
```
1. encapsulatedKey, sharedSecret = Kyber768.Encapsulate(serverPublicKey)
2. nonce = random(12)
3. aad = appID + timestamp + nonceHeader
4. ciphertext = AES-128-GCM.Encrypt(key, nonce, plaintext, aad)
5. signMessage = appID + timestamp + nonceHeader + hex(Blake3(ciphertext))
6. signature = Ed25519.Sign(clientPrivateKey, signMessage)
7. result = signature + encapsulatedKey + nonce + ciphertext
```

### 请求示例
```
POST /client/login HTTP/1.1
X-App-ID: your_app_id
X-Timestamp: 1704067200
X-Nonce: unique_request_id
Content-Type: application/octet-stream

[64字节Ed25519签名][768字节Kyber768封装密钥][12字节nonce][加密数据][16字节tag]
```

### 注意事项
- 客户端需要持有 Ed25519 私钥用于签名
- 服务端使用对应的公钥验证签名
- Kyber768 公钥需要提前注册到服务端
- 这是真正的后量子安全方案

---

## 响应格式

服务端响应同样会被加密，格式与请求相同。
响应头会包含：
- X-Encrypted: true
- X-Encryption-Mode: efficient|obfuscation|advanced

---

## 状态码

| 状态码 | 错误信息 | 说明 |
|--------|----------|------|
| 401 | 缺少应用标识 | 未提供 X-App-ID |
| 401 | 应用不存在或已禁用 | app_id 无效 |
| 401 | 缺少时间戳 | 未提供 X-Timestamp |
| 401 | 请求已过期 | 时间戳超过5分钟 |
| 401 | 缺少随机数 | 非高效模式未提供 X-Nonce |
| 401 | 请求已处理过 | Nonce 重复（重放攻击） |
| 401 | 数据解密失败 | 密钥错误或数据被篡改 |
| 401 | 签名验证失败 | Ed25519 签名无效 |

*/
