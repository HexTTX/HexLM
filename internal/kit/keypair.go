/******************************************************************************
 *  File: internal/kit/keypair.go
 *  Description: Shared utilities for keypair, exposing InitKeyPair, EncryptedPrivateKeyPEM, ParsePrivateKeyPEM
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
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"hexlm/config"
)

var (
	cachedPublicKey  *rsa.PublicKey
	cachedPrivateKey *rsa.PrivateKey
	keyMutex         sync.RWMutex
)

const (
	plainRSAPrivateKeyPEMType     = "RSA PRIVATE KEY"
	encryptedRSAPrivateKeyPEMType = "HEXLM ENCRYPTED RSA PRIVATE KEY"
)

// InitKeyPair 初始化密钥对
// 如果密钥对不存在，则自动生成
func InitKeyPair() error {
	keyMutex.Lock()
	defer keyMutex.Unlock()

	publicExists, privateExists, err := keyPairFilesPresent()
	if err != nil {
		return err
	}
	if publicExists && privateExists {
		return loadKeyPair()
	}
	if publicExists || privateExists {
		return fmt.Errorf("incomplete RSA key pair")
	}

	// 生成新的密钥对
	return generateKeyPair()
}

func keyPairFilesPresent() (publicExists bool, privateExists bool, err error) {
	if _, statErr := os.Stat(config.GetPublicKeyPath()); statErr == nil {
		publicExists = true
	} else if !os.IsNotExist(statErr) {
		return false, false, fmt.Errorf("failed to inspect public key: %w", statErr)
	}
	if _, statErr := os.Stat(config.GetPrivateKeyPath()); statErr == nil {
		privateExists = true
	} else if !os.IsNotExist(statErr) {
		return false, false, fmt.Errorf("failed to inspect private key: %w", statErr)
	}
	return publicExists, privateExists, nil
}

// generateKeyPair 生成新的RSA密钥对
func generateKeyPair() error {
	// 确保data目录存在
	if err := os.MkdirAll(config.GetDataDir(), 0750); err != nil {
		return fmt.Errorf("failed to create data dir: %w", err)
	}

	// 生成RSA-2048密钥对
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("failed to generate RSA key pair: %w", err)
	}

	privateKeyPEM, err := EncryptedPrivateKeyPEM(privateKey)
	if err != nil {
		return fmt.Errorf("failed to encrypt private key: %w", err)
	}
	publicKeyPEM, err := publicKeyToPEM(&privateKey.PublicKey)
	if err != nil {
		return fmt.Errorf("failed to encode public key: %w", err)
	}
	if err := atomicallyPublishKeyPair(config.GetPrivateKeyPath(), privateKeyPEM, config.GetPublicKeyPath(), publicKeyPEM); err != nil {
		return fmt.Errorf("failed to save key pair: %w", err)
	}

	// 缓存密钥对
	cachedPrivateKey = privateKey
	cachedPublicKey = &privateKey.PublicKey

	return nil
}

// atomicallyPublishKeyPair stages both artifacts before replacing either
// configured path, and restores the previous pair if the second replacement
// fails.
func atomicallyPublishKeyPair(privatePath string, privateData []byte, publicPath string, publicData []byte) error {
	privateDir := filepath.Dir(privatePath)
	publicDir := filepath.Dir(publicPath)
	if privateDir != publicDir {
		return fmt.Errorf("key pair paths must share a directory")
	}
	if err := os.MkdirAll(privateDir, 0700); err != nil {
		return fmt.Errorf("create key directory: %w", err)
	}

	stageDir, err := os.MkdirTemp(privateDir, ".keypair-stage-")
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	stagedPrivate, stagedPublic, err := stageKeyPairFiles(stageDir, privatePath, publicPath, privateData, publicData)
	if err != nil {
		return err
	}

	backupDir := filepath.Join(stageDir, "backup")
	if err := os.Mkdir(backupDir, 0700); err != nil {
		return fmt.Errorf("create key backup directory: %w", err)
	}
	privateExisted, publicExisted, err := backupExistingKeyPair(privatePath, publicPath, backupDir)
	if err != nil {
		return err
	}

	backupPrivate := filepath.Join(backupDir, filepath.Base(privatePath))
	backupPublic := filepath.Join(backupDir, filepath.Base(publicPath))
	rollback := func() {
		_ = os.Remove(privatePath)
		_ = os.Remove(publicPath)
		restoreKeyPairFile(privatePath, backupPrivate, privateExisted)
		restoreKeyPairFile(publicPath, backupPublic, publicExisted)
	}
	if err := os.Rename(stagedPrivate, privatePath); err != nil {
		rollback()
		return fmt.Errorf("publish private key: %w", err)
	}
	if err := os.Rename(stagedPublic, publicPath); err != nil {
		rollback()
		return fmt.Errorf("publish public key: %w", err)
	}
	return nil
}

// stageKeyPairFiles 写入阶段文件，任何一个失败都不会触碰正式路径。
func stageKeyPairFiles(stageDir, privatePath, publicPath string, privateData, publicData []byte) (string, string, error) {
	stagedPrivate := filepath.Join(stageDir, filepath.Base(privatePath))
	stagedPublic := filepath.Join(stageDir, filepath.Base(publicPath))
	if err := os.WriteFile(stagedPrivate, privateData, 0600); err != nil {
		return "", "", fmt.Errorf("stage private key: %w", err)
	}
	if err := os.WriteFile(stagedPublic, publicData, 0600); err != nil {
		return "", "", fmt.Errorf("stage public key: %w", err)
	}
	return stagedPrivate, stagedPublic, nil
}

// backupExistingKeyPair 把已存在的旧密钥对移到备份目录，供失败时恢复。
func backupExistingKeyPair(privatePath, publicPath, backupDir string) (bool, bool, error) {
	backupPrivate := filepath.Join(backupDir, filepath.Base(privatePath))
	backupPublic := filepath.Join(backupDir, filepath.Base(publicPath))
	privateExisted := false
	publicExisted := false
	if _, err := os.Stat(privatePath); err == nil {
		privateExisted = true
		if err := os.Rename(privatePath, backupPrivate); err != nil {
			return false, false, fmt.Errorf("backup private key: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return false, false, fmt.Errorf("inspect private key: %w", err)
	}
	if _, err := os.Stat(publicPath); err == nil {
		publicExisted = true
		if err := os.Rename(publicPath, backupPublic); err != nil {
			restoreKeyPairFile(privatePath, backupPrivate, privateExisted)
			return false, false, fmt.Errorf("backup public key: %w", err)
		}
	} else if !os.IsNotExist(err) {
		restoreKeyPairFile(privatePath, backupPrivate, privateExisted)
		return false, false, fmt.Errorf("inspect public key: %w", err)
	}
	return privateExisted, publicExisted, nil
}

func restoreKeyPairFile(path, backupPath string, existed bool) {
	if existed {
		_ = os.Rename(backupPath, path)
	}
}

// loadKeyPair 加载密钥对
func loadKeyPair() error {
	privateKey, publicKey, legacyPrivateKey, err := loadKeyPairFiles(config.GetPrivateKeyPath(), config.GetPublicKeyPath())
	if err != nil {
		return err
	}
	if legacyPrivateKey {
		encryptedPrivateKeyPEM, err := EncryptedPrivateKeyPEM(privateKey)
		if err != nil {
			return fmt.Errorf("failed to encrypt legacy private key: %w", err)
		}
		if err := os.WriteFile(config.GetPrivateKeyPath(), encryptedPrivateKeyPEM, 0600); err != nil {
			return fmt.Errorf("failed to migrate legacy private key: %w", err)
		}
	}

	// Publish the pair only after every file has parsed, matched, and any migration completed.
	cachedPrivateKey = privateKey
	cachedPublicKey = publicKey

	return nil
}

func loadKeyPairFiles(privateKeyPath, publicKeyPath string) (*rsa.PrivateKey, *rsa.PublicKey, bool, error) {
	publicKeyPEM, err := readKeyPairFile(publicKeyPath)
	if err != nil {
		return nil, nil, false, fmt.Errorf("failed to read public key: %w", err)
	}
	publicKey, err := parseRSAPublicKeyPEM(publicKeyPEM)
	if err != nil {
		return nil, nil, false, err
	}

	privateKeyPEM, err := readKeyPairFile(privateKeyPath)
	if err != nil {
		return nil, nil, false, fmt.Errorf("failed to read private key: %w", err)
	}
	privateKey, legacyPrivateKey, err := ParsePrivateKeyPEM(privateKeyPEM)
	if err != nil {
		return nil, nil, false, err
	}
	if privateKey.N.Cmp(publicKey.N) != 0 || privateKey.E != publicKey.E {
		return nil, nil, false, fmt.Errorf("RSA public and private keys do not match")
	}
	return privateKey, publicKey, legacyPrivateKey, nil
}

func readKeyPairFile(path string) ([]byte, error) {
	cleanPath := filepath.Clean(path)
	root, err := os.OpenRoot(filepath.Dir(cleanPath))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(filepath.Base(cleanPath))
}

// publicKeyToPEM 将公钥转换为PEM格式
func publicKeyToPEM(publicKey *rsa.PublicKey) ([]byte, error) {
	if publicKey == nil {
		return nil, fmt.Errorf("public key is nil")
	}
	publicKeyBytes, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return nil, err
	}

	block := &pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicKeyBytes,
	}

	return pem.EncodeToMemory(block), nil
}

func parseRSAPublicKeyPEM(data []byte) (*rsa.PublicKey, error) {
	block, rest := pem.Decode(data)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, fmt.Errorf("failed to decode public key PEM")
	}
	if block.Type != "PUBLIC KEY" {
		return nil, fmt.Errorf("unexpected public key PEM type %q", block.Type)
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse public key: %w", err)
	}
	publicKey, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("public key is not RSA")
	}
	return publicKey, nil
}

// EncryptedPrivateKeyPEM encodes an RSA private key in a dedicated PEM block
// protected by the configured AES-GCM master key.
func EncryptedPrivateKeyPEM(privateKey *rsa.PrivateKey) ([]byte, error) {
	if privateKey == nil {
		return nil, fmt.Errorf("private key is nil")
	}
	if err := privateKey.Validate(); err != nil {
		return nil, fmt.Errorf("invalid RSA private key: %w", err)
	}
	der := x509.MarshalPKCS1PrivateKey(privateKey)
	ciphertext, err := EncryptKey(base64.StdEncoding.EncodeToString(der))
	if err != nil {
		return nil, fmt.Errorf("encrypt private key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: encryptedRSAPrivateKeyPEMType, Bytes: []byte(ciphertext)}), nil
}

// ParsePrivateKeyPEM accepts the encrypted key format and reports whether a
// legacy plaintext RSA PEM was loaded so callers can migrate it immediately.
func ParsePrivateKeyPEM(data []byte) (*rsa.PrivateKey, bool, error) {
	block, rest := pem.Decode(data)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, false, fmt.Errorf("failed to decode private key PEM")
	}

	var der []byte
	legacy := false
	switch block.Type {
	case encryptedRSAPrivateKeyPEMType:
		encodedDER, err := DecryptKey(string(block.Bytes))
		if err != nil {
			return nil, false, fmt.Errorf("failed to decrypt private key: %w", err)
		}
		der, err = base64.StdEncoding.DecodeString(encodedDER)
		if err != nil {
			return nil, false, fmt.Errorf("failed to decode encrypted private key: %w", err)
		}
	case plainRSAPrivateKeyPEMType:
		der = block.Bytes
		legacy = true
	default:
		return nil, false, fmt.Errorf("unexpected private key PEM type %q", block.Type)
	}

	privateKey, err := x509.ParsePKCS1PrivateKey(der)
	if err != nil {
		return nil, false, fmt.Errorf("failed to parse private key: %w", err)
	}
	if err := privateKey.Validate(); err != nil {
		return nil, false, fmt.Errorf("invalid RSA private key: %w", err)
	}
	return privateKey, legacy, nil
}

// EncryptAppKey 加密应用密钥（混合加密）
// 使用RSA加密会话密钥，使用AES-128-GCM加密应用密钥
func EncryptAppKey(appSecretKey string) (string, string, error) {
	keyMutex.RLock()
	defer keyMutex.RUnlock()

	if cachedPublicKey == nil {
		return "", "", fmt.Errorf("public key not initialized")
	}

	// 生成随机会话密钥（16字节 = 128位）
	sessionKey := make([]byte, 16)
	if _, err := rand.Read(sessionKey); err != nil {
		return "", "", fmt.Errorf("failed to generate session key: %w", err)
	}

	// 使用RSA公钥加密会话密钥
	encryptedSessionKey, err := rsa.EncryptOAEP(
		sha256.New(),
		rand.Reader,
		cachedPublicKey,
		sessionKey,
		nil,
	)
	if err != nil {
		return "", "", fmt.Errorf("failed to encrypt session key: %w", err)
	}

	// 使用AES-128-GCM加密应用密钥
	block, err := aes.NewCipher(sessionKey)
	if err != nil {
		return "", "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	encryptedAppKey := gcm.Seal(nonce, nonce, []byte(appSecretKey), nil)

	// 返回base64编码的密文
	return base64.StdEncoding.EncodeToString(encryptedSessionKey),
		base64.StdEncoding.EncodeToString(encryptedAppKey),
		nil
}

// DecryptAppKey 解密应用密钥（混合加密）
func DecryptAppKey(encryptedSessionKey, encryptedAppKey string) (string, error) {
	keyMutex.RLock()
	defer keyMutex.RUnlock()

	if cachedPrivateKey == nil {
		return "", fmt.Errorf("private key not initialized")
	}

	return decryptAppKeyWithPrivateKey(encryptedSessionKey, encryptedAppKey, cachedPrivateKey)
}

// DecryptAppKeyWithKey decrypts an application key with an explicitly supplied
// RSA private key. It is used while a new key pair is staged but not active.
func DecryptAppKeyWithKey(encryptedSessionKey, encryptedAppKey string, privateKey *rsa.PrivateKey) (string, error) {
	if privateKey == nil {
		return "", fmt.Errorf("private key not initialized")
	}
	return decryptAppKeyWithPrivateKey(encryptedSessionKey, encryptedAppKey, privateKey)
}

func decryptAppKeyWithPrivateKey(encryptedSessionKey, encryptedAppKey string, privateKey *rsa.PrivateKey) (string, error) {

	// 解码base64
	sessionKeyData, err := base64.StdEncoding.DecodeString(encryptedSessionKey)
	if err != nil {
		return "", fmt.Errorf("failed to decode session key: %w", err)
	}

	appKeyData, err := base64.StdEncoding.DecodeString(encryptedAppKey)
	if err != nil {
		return "", fmt.Errorf("failed to decode app key: %w", err)
	}

	// 使用RSA私钥解密会话密钥
	sessionKey, err := rsa.DecryptOAEP(
		sha256.New(),
		rand.Reader,
		privateKey,
		sessionKeyData,
		nil,
	)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt session key: %w", err)
	}

	// 使用AES-256-GCM解密应用密钥
	block, err := aes.NewCipher(sessionKey)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(appKeyData) < nonceSize {
		return "", fmt.Errorf("app key ciphertext too short")
	}

	nonce, ciphertext := appKeyData[:nonceSize], appKeyData[nonceSize:]

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt app key: %w", err)
	}

	return string(plaintext), nil
}

// EncryptAppKeyWithSessionKey 使用指定的会话密钥（已用RSA加密）加密应用密钥
func EncryptAppKeyWithSessionKey(appSecretKey, encryptedSessionKey string) (string, error) {
	keyMutex.RLock()
	defer keyMutex.RUnlock()

	if cachedPrivateKey == nil {
		return "", fmt.Errorf("private key not initialized")
	}

	return encryptAppKeyWithSessionKeyAndKey(appSecretKey, encryptedSessionKey, cachedPrivateKey)
}

// EncryptAppKeyWithSessionKeyAndKey encrypts an application key with an
// existing RSA-wrapped session key using an explicitly supplied RSA key.
func EncryptAppKeyWithSessionKeyAndKey(appSecretKey, encryptedSessionKey string, privateKey *rsa.PrivateKey) (string, error) {
	if privateKey == nil {
		return "", fmt.Errorf("private key not initialized")
	}
	return encryptAppKeyWithSessionKeyAndKey(appSecretKey, encryptedSessionKey, privateKey)
}

func encryptAppKeyWithSessionKeyAndKey(appSecretKey, encryptedSessionKey string, privateKey *rsa.PrivateKey) (string, error) {

	// 解码base64
	sessionKeyData, err := base64.StdEncoding.DecodeString(encryptedSessionKey)
	if err != nil {
		return "", fmt.Errorf("failed to decode session key: %w", err)
	}

	// 使用RSA私钥解密会话密钥
	sessionKey, err := rsa.DecryptOAEP(
		sha256.New(),
		rand.Reader,
		privateKey,
		sessionKeyData,
		nil,
	)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt session key: %w", err)
	}

	// 使用AES-256-GCM加密应用密钥
	block, err := aes.NewCipher(sessionKey)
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

	encryptedAppKey := gcm.Seal(nonce, nonce, []byte(appSecretKey), nil)

	// 返回base64编码的密文
	return base64.StdEncoding.EncodeToString(encryptedAppKey), nil
}

// ReloadKeyPair 重新加载密钥对（用于密钥轮换）
func ReloadKeyPair() error {
	keyMutex.Lock()
	defer keyMutex.Unlock()

	return loadKeyPair()
}

// EncryptAppKeyWithKey 使用指定的私钥加密应用密钥（用于密钥轮换）
func EncryptAppKeyWithKey(appSecretKey string, privateKey *rsa.PrivateKey) (string, string, error) {
	if privateKey == nil {
		return "", "", fmt.Errorf("private key not initialized")
	}

	// 生成随机会话密钥（16字节 = 128位）
	sessionKey := make([]byte, 16)
	if _, err := rand.Read(sessionKey); err != nil {
		return "", "", fmt.Errorf("failed to generate session key: %w", err)
	}

	// 使用RSA公钥加密会话密钥
	publicKey := &privateKey.PublicKey
	encryptedSessionKey, err := rsa.EncryptOAEP(
		sha256.New(),
		rand.Reader,
		publicKey,
		sessionKey,
		nil,
	)
	if err != nil {
		return "", "", fmt.Errorf("failed to encrypt session key: %w", err)
	}

	// 使用AES-128-GCM加密应用密钥
	block, err := aes.NewCipher(sessionKey)
	if err != nil {
		return "", "", fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	encryptedAppKey := gcm.Seal(nonce, nonce, []byte(appSecretKey), nil)

	// 返回base64编码的密文
	return base64.StdEncoding.EncodeToString(encryptedSessionKey),
		base64.StdEncoding.EncodeToString(encryptedAppKey),
		nil
}

// KeyPairExists 检查密钥对是否存在
func KeyPairExists() bool {
	publicExists, privateExists, err := keyPairFilesPresent()
	if err != nil || !publicExists || !privateExists {
		return false
	}
	_, _, _, err = loadKeyPairFiles(config.GetPrivateKeyPath(), config.GetPublicKeyPath())
	return err == nil
}
