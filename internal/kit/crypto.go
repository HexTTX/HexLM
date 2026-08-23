/******************************************************************************
 *  File: internal/kit/crypto.go
 *  Description: Shared utilities for cryptography, exposing EncryptKeyWithSalt, DecryptKeyWithSalt, GetMasterKey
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
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// 主密钥缓存（避免重复计算）
var (
	cachedMasterKey []byte
	masterKeyMutex  sync.RWMutex
	lastSaltHash    string
)

const developmentMasterSalt = "HexLm-Dev-Salt-Change-In-Production-2026"

const minimumMasterSaltBytes = 16

// 计算盐值的哈希，用于检测盐值是否变化
func getSaltHash(salt string) string {
	h := sha256.New()
	h.Write([]byte(salt))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// deriveMasterKey 从盐值派生主密钥（使用 Argon2id）
// Argon2id 是目前最安全的密钥派生函数之一，专为密码哈希和密钥派生设计
func deriveMasterKey(salt string) []byte {
	// 使用 Argon2id 派生密钥
	// 参数说明：
	// - time=3: 迭代次数
	// - memory=64*1024: 内存使用64MB（防止GPU/ASIC攻击）
	// - threads=4: 并行线程数
	// - keyLen=32: 输出密钥长度32字节（AES-256）
	masterKey := argon2.IDKey(
		[]byte(salt),                  // stable deployment secret
		[]byte("HexLM-KDF-Salt-2026"), // 固定盐（增加混淆）
		3,                             // 时间参数
		64*1024,                       // 内存参数64MB
		4,                             // 线程数
		32,                            // 密钥长度
	)

	return masterKey
}

// EncryptKeyWithSalt 使用指定盐值派生的主密钥加密（用于密钥轮换）
func EncryptKeyWithSalt(plaintext, salt string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	masterKey := deriveMasterKey(salt)

	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	// 加密
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// 返回 base64(nonce + ciphertext)
	result := base64.StdEncoding.EncodeToString(ciphertext)
	return result, nil
}

// DecryptKeyWithSalt 使用指定盐值派生的主密钥解密（用于密钥轮换）
func DecryptKeyWithSalt(ciphertext, salt string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}

	masterKey := deriveMasterKey(salt)

	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64: %w", err)
	}

	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertextBytes := data[:nonceSize], data[nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, ciphertextBytes, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

// GetMasterKey 获取主密钥（使用 Argon2id 从盐值派生）
// 主密钥只在内存中存在，不会持久化存储，更加安全
func GetMasterKey() ([]byte, error) {
	// 从环境变量获取盐值（不是主密钥本身）
	salt := os.Getenv("HEXLM_MASTER_SALT")
	if salt == "" {
		// 开发环境使用默认盐值（仅用于开发）
		salt = developmentMasterSalt
	}

	// 计算当前盐值的哈希
	currentSaltHash := getSaltHash(salt)

	// 检查缓存
	masterKeyMutex.RLock()
	if cachedMasterKey != nil && lastSaltHash == currentSaltHash {
		result := make([]byte, len(cachedMasterKey))
		copy(result, cachedMasterKey)
		masterKeyMutex.RUnlock()
		return result, nil
	}
	masterKeyMutex.RUnlock()

	// 派生新的主密钥
	masterKey := deriveMasterKey(salt)

	// 更新缓存
	masterKeyMutex.Lock()
	cachedMasterKey = make([]byte, len(masterKey))
	copy(cachedMasterKey, masterKey)
	lastSaltHash = currentSaltHash
	masterKeyMutex.Unlock()

	return masterKey, nil
}

// ValidateConfiguredMasterSalt requires an explicit, non-development master salt.
// Callers that permit development defaults must make that decision before calling it.
func ValidateConfiguredMasterSalt() error {
	salt := os.Getenv("HEXLM_MASTER_SALT")
	if strings.TrimSpace(salt) == "" {
		return errors.New("HEXLM_MASTER_SALT is not configured")
	}
	if salt == developmentMasterSalt {
		return errors.New("HEXLM_MASTER_SALT uses the development default")
	}
	if err := ValidateMasterSalt(salt); err != nil {
		return fmt.Errorf("invalid HEXLM_MASTER_SALT: %w", err)
	}
	return nil
}

// EncryptKey 加密密钥
// 返回格式: base64(nonce + ciphertext)
func EncryptKey(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	masterKey, err := GetMasterKey()
	if err != nil {
		return "", fmt.Errorf("failed to get master key: %w", err)
	}

	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	// 加密
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// 返回 base64(nonce + ciphertext)
	result := base64.StdEncoding.EncodeToString(ciphertext)
	return result, nil
}

// DecryptKey 解密密钥
// 输入格式: base64(nonce + ciphertext)
func DecryptKey(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}

	masterKey, err := GetMasterKey()
	if err != nil {
		return "", fmt.Errorf("failed to get master key: %w", err)
	}

	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64: %w", err)
	}

	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertextBytes := data[:nonceSize], data[nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, ciphertextBytes, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

// GenerateRandomKey 生成随机密钥
func GenerateRandomKey(length int) (string, error) {
	if length < 0 {
		return "", errors.New("key length cannot be negative")
	}
	key := make([]byte, length)
	if _, err := rand.Read(key); err != nil {
		return "", fmt.Errorf("failed to generate random key: %w", err)
	}
	return base64.StdEncoding.EncodeToString(key), nil
}

// GenerateMasterSalt 生成新的主密钥盐值
// 盐值用于派生主密钥，不是主密钥本身
func GenerateMasterSalt() (string, error) {
	// 生成32字节的随机盐值
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("failed to generate master salt: %w", err)
	}
	return base64.StdEncoding.EncodeToString(salt), nil
}

// ValidateMasterSalt 验证盐值是否有效
func ValidateMasterSalt(salt string) error {
	// 解码验证
	decoded, err := base64.StdEncoding.DecodeString(salt)
	if err != nil {
		return fmt.Errorf("invalid salt format: %w", err)
	}
	if len(decoded) < minimumMasterSaltBytes {
		return fmt.Errorf("salt too short, must be at least %d decoded bytes", minimumMasterSaltBytes)
	}
	return nil
}

// RotateMasterKey 轮换主密钥（通过更换盐值实现）
// 使用旧盐值派生的主密钥解密，用新盐值派生的主密钥重新加密
func RotateMasterKey(oldSalt, newSalt string) error {
	// 验证旧盐值
	if err := ValidateMasterSalt(oldSalt); err != nil {
		return fmt.Errorf("invalid old salt: %w", err)
	}
	// 验证新盐值
	if err := ValidateMasterSalt(newSalt); err != nil {
		return fmt.Errorf("invalid new salt: %w", err)
	}

	return errors.New("master key rotation is not implemented; refusing to report a successful rotation")
}

// ClearMasterKeyCache 清除主密钥缓存（用于盐值变更时）
func ClearMasterKeyCache() {
	masterKeyMutex.Lock()
	cachedMasterKey = nil
	lastSaltHash = ""
	masterKeyMutex.Unlock()
}
