package middleware

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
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
