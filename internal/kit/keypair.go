package kit

import (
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
	"sync"

	"hexlm/config"
)

var (
	cachedPublicKey  *rsa.PublicKey
	cachedPrivateKey *rsa.PrivateKey
	keyMutex         sync.RWMutex
)

// InitKeyPair 初始化密钥对
// 如果密钥对不存在，则自动生成
func InitKeyPair() error {
	keyMutex.Lock()
	defer keyMutex.Unlock()

	// 检查密钥对是否已存在
	if keyPairExists() {
		return loadKeyPair()
	}

	// 生成新的密钥对
	return generateKeyPair()
}

// keyPairExists 检查密钥对是否存在
func keyPairExists() bool {
	// 检查公钥文件是否存在
	if _, err := os.Stat(config.GetPublicKeyPath()); os.IsNotExist(err) {
		return false
	}
	// 检查私钥文件是否存在
	if _, err := os.Stat(config.GetPrivateKeyPath()); os.IsNotExist(err) {
		return false
	}
	return true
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

	// 保存公钥（明文）
	publicKeyPEM := publicKeyToPEM(&privateKey.PublicKey)
	if err := os.WriteFile(config.GetPublicKeyPath(), []byte(publicKeyPEM), 0600); err != nil {
		return fmt.Errorf("failed to save public key: %w", err)
	}

	// 保存私钥（明文）
	privateKeyPEM := privateKeyToPEM(privateKey)
	if err := os.WriteFile(config.GetPrivateKeyPath(), []byte(privateKeyPEM), 0600); err != nil {
		return fmt.Errorf("failed to save private key: %w", err)
	}

	// 缓存密钥对
	cachedPrivateKey = privateKey
	cachedPublicKey = &privateKey.PublicKey

	return nil
}

// loadKeyPair 加载密钥对
func loadKeyPair() error {
	// 加载公钥
	publicKeyPEM, err := os.ReadFile(config.GetPublicKeyPath())
	if err != nil {
		return fmt.Errorf("failed to read public key: %w", err)
	}

	block, _ := pem.Decode(publicKeyPEM)
	if block == nil {
		return fmt.Errorf("failed to decode public key PEM")
	}

	publicKey, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse public key: %w", err)
	}

	cachedPublicKey = publicKey.(*rsa.PublicKey)

	// 加载私钥（明文）
	privateKeyPEM, err := os.ReadFile(config.GetPrivateKeyPath())
	if err != nil {
		return fmt.Errorf("failed to read private key: %w", err)
	}

	block, _ = pem.Decode(privateKeyPEM)
	if block == nil {
		return fmt.Errorf("failed to decode private key PEM")
	}

	privateKey, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse private key: %w", err)
	}

	cachedPrivateKey = privateKey

	return nil
}

// publicKeyToPEM 将公钥转换为PEM格式
func publicKeyToPEM(publicKey *rsa.PublicKey) string {
	publicKeyBytes, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return ""
	}

	block := &pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicKeyBytes,
	}

	return string(pem.EncodeToMemory(block))
}

// privateKeyToPEM 将私钥转换为PEM格式
func privateKeyToPEM(privateKey *rsa.PrivateKey) string {
	privateKeyBytes := x509.MarshalPKCS1PrivateKey(privateKey)

	block := &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: privateKeyBytes,
	}

	return string(pem.EncodeToMemory(block))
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
	// 检查公钥文件是否存在
	if _, err := os.Stat("data/hexlm_public.pem"); os.IsNotExist(err) {
		return false
	}
	// 检查私钥文件是否存在
	if _, err := os.Stat("data/hexlm_private.pem"); os.IsNotExist(err) {
		return false
	}
	return true
}
