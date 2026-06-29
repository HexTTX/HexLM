package middleware

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/curve25519"
)

func testX25519KeyPair(t *testing.T) (string, string) {
	t.Helper()
	privateKey := make([]byte, 32)
	_, err := rand.Read(privateKey)
	require.NoError(t, err)
	publicKey, err := curve25519.X25519(privateKey, curve25519.Basepoint)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(privateKey), base64.StdEncoding.EncodeToString(publicKey)
}

func testDynamicEncryptForServer(t *testing.T, plaintext []byte, serverPublicKeyBase64, appID, timestamp string) ([]byte, []byte) {
	t.Helper()
	serverPublicKey, err := base64.StdEncoding.DecodeString(serverPublicKeyBase64)
	require.NoError(t, err)

	clientPrivateKey := make([]byte, 32)
	_, err = rand.Read(clientPrivateKey)
	require.NoError(t, err)
	clientPublicKey, err := curve25519.X25519(clientPrivateKey, curve25519.Basepoint)
	require.NoError(t, err)
	sharedSecret, err := curve25519.X25519(clientPrivateKey, serverPublicKey)
	require.NoError(t, err)

	key := deriveKeyFromBytes(sharedSecret, "HEXLM-DYNAMIC-AES-128-GCM", AESKeySize)
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)
	nonce := make([]byte, AESNonceSize)
	_, err = rand.Read(nonce)
	require.NoError(t, err)
	ciphertext := gcm.Seal(nil, nonce, plaintext, []byte(appID+timestamp))

	payload := make([]byte, 0, 32+AESNonceSize+len(ciphertext))
	payload = append(payload, clientPublicKey...)
	payload = append(payload, nonce...)
	payload = append(payload, ciphertext...)
	return payload, sharedSecret
}

func TestDynamicDecryptAcceptsSDKPayloadShape(t *testing.T) {
	const appID = "app-dynamic-001"
	const timestamp = "1776736900"
	serverPrivateKey, serverPublicKey := testX25519KeyPair(t)
	payload, expectedSharedSecret := testDynamicEncryptForServer(t, []byte(`{"action":"run"}`), serverPublicKey, appID, timestamp)

	result, err := DynamicDecrypt(payload, serverPrivateKey, appID, timestamp)

	require.NoError(t, err)
	require.JSONEq(t, `{"action":"run"}`, string(result.Plaintext))
	require.Len(t, result.ClientPubKey, 32)
	require.Equal(t, expectedSharedSecret, result.SharedSecret)
}

func TestDynamicResponseEncryptionRequestLifecycleShape(t *testing.T) {
	const appID = "app-dynamic-001"
	const timestamp = "1776736900"
	_, clientPublicKey := testX25519KeyPair(t)

	encrypted, err := DynamicEncrypt([]byte(`{"code":100}`), clientPublicKey, appID, timestamp)

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(encrypted), 32+AESNonceSize+16)
	require.Len(t, encrypted[:32], 32)
	require.Len(t, encrypted[32:44], AESNonceSize)
}

func TestDynamicResponseEncryptionSessionLifecycleShape(t *testing.T) {
	const appID = "app-dynamic-001"
	const timestamp = "1776736900"
	_, serverPublicKey := testX25519KeyPair(t)
	_, sharedSecret := testDynamicEncryptForServer(t, []byte(`{"action":"run"}`), serverPublicKey, appID, timestamp)

	encrypted, err := DynamicEncryptReuse([]byte(`{"code":100}`), sharedSecret, appID, timestamp)

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(encrypted), AESNonceSize+16)
	require.Len(t, encrypted[:12], AESNonceSize)
	require.Less(t, len(encrypted), 32+AESNonceSize+len(`{"code":100}`)+32)
}

// computeTestRequestSign 复刻 VerifyRequestSign 的签名算法，用于构造合法/非法签名用例。
func computeTestRequestSign(path, body, timestamp, nonce, signKey string) string {
	signData := []byte(path + body + timestamp + nonce + signKey)
	return hex.EncodeToString(blake3Hash(signData))
}

func TestVerifyRequestSignValidatesSignatures(t *testing.T) {
	const (
		path       = "/client/heartbeat"
		body       = `{"action":"beat"}`
		timestamp  = "1776736900"
		nonce      = "nonce-abc"
		signKey    = "sign-secret"
		mode       = "dynamic"
	)
	validSign := computeTestRequestSign(path, body, timestamp, nonce, signKey)

	// 合法签名应通过
	require.True(t, VerifyRequestSign(path, []byte(body), timestamp, nonce, signKey, validSign, mode, nil))

	// 篡改任意一个字段后，原签名应失败
	require.False(t, VerifyRequestSign(path, []byte(`{"action":"tampered"}`), timestamp, nonce, signKey, validSign, mode, nil))
	require.False(t, VerifyRequestSign(path, []byte(body), "1776736901", nonce, signKey, validSign, mode, nil))
	require.False(t, VerifyRequestSign(path, []byte(body), timestamp, "nonce-x", signKey, validSign, mode, nil))
	require.False(t, VerifyRequestSign(path, []byte(body), timestamp, nonce, "wrong-key", validSign, mode, nil))

	// 错误的签名应失败（长度相同与不同均需安全比较）
	require.False(t, VerifyRequestSign(path, []byte(body), timestamp, nonce, signKey, "deadbeef", mode, nil))
	require.False(t, VerifyRequestSign(path, []byte(body), timestamp, nonce, signKey, "", mode, nil))

	// 明文/石器模式不校验签名
	require.True(t, VerifyRequestSign(path, []byte(body), timestamp, nonce, signKey, validSign, "plain", nil))
	require.True(t, VerifyRequestSign(path, []byte(body), timestamp, nonce, signKey, validSign, "stone", nil))

	// 缺少 signKey 时拒绝
	require.False(t, VerifyRequestSign(path, []byte(body), timestamp, nonce, "", validSign, mode, nil))
}
