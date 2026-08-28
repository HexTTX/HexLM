/******************************************************************************
 *  File: internal/middleware/client_test.go
 *  Description: Unit tests for client module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-25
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
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/curve25519"
	"gorm.io/gorm"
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

func testDynamicDecryptFromServer(t *testing.T, encrypted []byte, clientPrivateKeyBase64, appID, timestamp string) []byte {
	t.Helper()
	require.GreaterOrEqual(t, len(encrypted), 32+AESNonceSize+16)

	clientPrivateKey, err := base64.StdEncoding.DecodeString(clientPrivateKeyBase64)
	require.NoError(t, err)
	require.Len(t, clientPrivateKey, 32)

	serverPub := encrypted[:32]
	nonce := encrypted[32:44]
	ciphertext := encrypted[44:]

	sharedSecret, err := curve25519.X25519(clientPrivateKey, serverPub)
	require.NoError(t, err)
	key := deriveKeyFromBytes(sharedSecret, "HEXLM-DYNAMIC-AES-128-GCM", AESKeySize)
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)

	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(appID+timestamp))
	require.NoError(t, err)
	return plaintext
}

func setupResponseEncryptionTestDB(t *testing.T) {
	t.Helper()
	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.ErrorCodeMapping{}))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
	})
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

func TestRequestDecryptionRejectsInvalidServerPrivateKeyLength(t *testing.T) {
	data := make([]byte, 32+AESNonceSize+16)
	for _, keyLength := range []int{31, 33} {
		t.Run(fmt.Sprintf("%d-bytes", keyLength), func(t *testing.T) {
			privateKey := base64.StdEncoding.EncodeToString(make([]byte, keyLength))

			_, err := StaticDecrypt(data, privateKey, "app-invalid-key", "1776736900")
			require.ErrorContains(t, err, "服务端私钥长度错误")

			_, err = DynamicDecrypt(data, privateKey, "app-invalid-key", "1776736900")
			require.ErrorContains(t, err, "服务端私钥长度错误")
		})
	}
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

func TestResponseEncryptionRejectsLowOrderPublicKeys(t *testing.T) {
	lowOrderPublicKey := base64.StdEncoding.EncodeToString(make([]byte, 32))

	_, err := StaticEncrypt([]byte(`{"code":100}`), lowOrderPublicKey, "app-low-order", "1776736900")
	require.Error(t, err)

	_, err = DynamicEncrypt([]byte(`{"code":100}`), lowOrderPublicKey, "app-low-order", "1776736900")
	require.Error(t, err)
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

func TestResponseEncryptionUsesResponseTimestampForAAD(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupResponseEncryptionTestDB(t)
	clientPrivateKey, clientPublicKey := testX25519KeyPair(t)
	app := &models.App{AppID: "app-response-ts", EncryptionMode: "dynamic"}

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("app", app)
		c.Set("client_ephemeral_pub_key", clientPublicKey)
		c.Next()
	})
	router.Use(ResponseEncryption())
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 100})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("X-Timestamp", "1111111111")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "true", rec.Header().Get("X-Encrypted"))
	responseTimestamp := rec.Header().Get("X-Timestamp")
	require.NotEmpty(t, responseTimestamp)

	encrypted, err := base64.StdEncoding.DecodeString(rec.Body.String())
	require.NoError(t, err)
	plaintext := testDynamicDecryptFromServer(t, encrypted, clientPrivateKey, app.AppID, responseTimestamp)
	require.JSONEq(t, `{"code":100}`, string(plaintext))
}

func TestResponseEncryptionBuffersCommittedStatusUntilHeadersAreReady(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupResponseEncryptionTestDB(t)
	clientPrivateKey, clientPublicKey := testX25519KeyPair(t)
	app := &models.App{AppID: "app-response-status", EncryptionMode: "dynamic"}

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("app", app)
		c.Set("client_ephemeral_pub_key", clientPublicKey)
		c.Next()
	})
	router.Use(ResponseEncryption())
	router.GET("/protected", func(c *gin.Context) {
		c.Status(http.StatusCreated)
		c.Writer.WriteHeaderNow()
		c.String(http.StatusCreated, "created")
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil))

	response := rec.Result()
	require.Equal(t, http.StatusCreated, response.StatusCode)
	require.Equal(t, "true", response.Header.Get("X-Encrypted"))
	require.Equal(t, "application/octet-stream", response.Header.Get("Content-Type"))
	responseTimestamp := response.Header.Get("X-Timestamp")
	require.NotEmpty(t, responseTimestamp)

	encrypted, err := base64.StdEncoding.DecodeString(rec.Body.String())
	require.NoError(t, err)
	plaintext := testDynamicDecryptFromServer(t, encrypted, clientPrivateKey, app.AppID, responseTimestamp)
	require.Equal(t, "created", string(plaintext))
}

func TestResponseEncryptionRejectsMissingDynamicResponseKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupResponseEncryptionTestDB(t)
	app := &models.App{AppID: "app-response-key", EncryptionMode: "dynamic"}
	called := false

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("app", app)
		c.Next()
	})
	router.Use(ResponseEncryption())
	router.GET("/protected", func(c *gin.Context) {
		called = true
		c.String(http.StatusOK, "secret")
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil))

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.False(t, called, "缺少响应加密密钥时不应执行后续 handler")
	require.NotContains(t, rec.Body.String(), "secret")
}

// computeTestRequestSign 复刻 VerifyRequestSign 的签名算法，用于构造合法/非法签名用例。
func computeTestRequestSign(path, body, timestamp, nonce, signKey string) string {
	signData := []byte(path + body + timestamp + nonce + signKey)
	return hex.EncodeToString(blake3Hash(signData))
}

func TestVerifyRequestSignValidatesSignatures(t *testing.T) {
	const (
		path      = "/client/heartbeat"
		body      = `{"action":"beat"}`
		timestamp = "1776736900"
		nonce     = "nonce-abc"
		signKey   = "sign-secret"
		mode      = "dynamic"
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

func TestVerifyRequestSignV2BindsStructuredFields(t *testing.T) {
	const signKey = "v2-sign-secret"
	provided := calculateTestRequestSignV2("/client/a", []byte("bc"), "1", "2", signKey)
	requiresV2 := VerifyRequestSignWithProtocol(clientProtocolSignInput{path: "/client/a", body: []byte("bc"), timestamp: "1", nonce: "2", signKey: signKey, providedSign: provided, encryptionMode: "dynamic", protocol: clientProtocolV2})
	reinterpreted := VerifyRequestSignWithProtocol(clientProtocolSignInput{path: "/client/ab", body: []byte("c"), timestamp: "1", nonce: "2", signKey: signKey, providedSign: provided, encryptionMode: "dynamic", protocol: clientProtocolV2})
	legacy := VerifyRequestSignWithProtocol(clientProtocolSignInput{path: "/client/a", body: []byte("bc"), timestamp: "1", nonce: "2", signKey: signKey, providedSign: provided, encryptionMode: "dynamic", protocol: clientProtocolV1})

	require.True(t, requiresV2)
	require.False(t, reinterpreted, "v2 signing must reject concatenation collisions")
	require.False(t, legacy, "v2 signature must not be accepted on a legacy request")
}

func calculateTestRequestSignV2(path string, body []byte, timestamp, nonce, signKey string) string {
	mac := hmac.New(sha256.New, []byte(signKey))
	_, _ = mac.Write(protocolV2Fields(
		[]byte("hexlm-client-protocol-v2"),
		[]byte("request-sign"),
		[]byte(path),
		body,
		[]byte(timestamp),
		[]byte(nonce),
	))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestLightweightEncryptDecryptRoundTrip(t *testing.T) {
	versionKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	plaintext := []byte(`{"code":200,"data":{"order_no":"ORD-1"}}`)

	ciphertext, err := LightweightEncrypt(plaintext, versionKey, "app-1", "1799999999")
	require.NoError(t, err)
	require.True(t, len(ciphertext) > 16)

	decrypted, err := LightweightDecrypt(ciphertext, versionKey, "app-1", "1799999999")
	require.NoError(t, err)
	require.Equal(t, plaintext, decrypted)
}

func TestLightweightV2RejectsTamperingAndAADCollisions(t *testing.T) {
	versionKey := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	ciphertext, err := LightweightEncryptV2([]byte(`{"code":200}`), versionKey, "ab", "c")
	require.NoError(t, err)

	plaintext, err := LightweightDecryptV2(ciphertext, versionKey, "ab", "c")
	require.NoError(t, err)
	require.Equal(t, []byte(`{"code":200}`), plaintext)

	_, err = LightweightDecryptV2(ciphertext, versionKey, "a", "bc")
	require.Error(t, err, "v2 AAD must preserve field boundaries")

	ciphertext[len(ciphertext)-1] ^= 1
	_, err = LightweightDecryptV2(ciphertext, versionKey, "ab", "c")
	require.Error(t, err, "v2 payload tampering must fail authentication")
}

func TestStaticV2RejectsAADCollisions(t *testing.T) {
	privateKey, publicKey := testX25519KeyPair(t)
	ciphertext, err := StaticEncryptV2([]byte(`{"code":200}`), publicKey, "ab", "c")
	require.NoError(t, err)

	plaintext, err := StaticDecryptV2(ciphertext, privateKey, "ab", "c")
	require.NoError(t, err)
	require.Equal(t, []byte(`{"code":200}`), plaintext)

	_, err = StaticDecryptV2(ciphertext, privateKey, "a", "bc")
	require.Error(t, err, "v2 AAD must preserve field boundaries")
}

func TestLightweightEncryptRejectsInvalidOrShortKey(t *testing.T) {
	_, err := LightweightEncrypt([]byte("x"), "not-base64!!", "app-1", "1")
	require.Error(t, err)

	shortKey := base64.StdEncoding.EncodeToString([]byte("abc"))
	_, err = LightweightEncrypt([]byte("x"), shortKey, "app-1", "1")
	require.Error(t, err)
}

func TestLightweightDecryptRejectsShortDataAndBadKey(t *testing.T) {
	_, err := LightweightDecrypt([]byte("short"), base64.StdEncoding.EncodeToString(make([]byte, 32)), "app-1", "1")
	require.ErrorIs(t, err, ErrDataTooShort)

	versionKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	ct, err := LightweightEncrypt([]byte("payload"), versionKey, "app-1", "1")
	require.NoError(t, err)
	_, err = LightweightDecrypt(ct, "not-base64!!", "app-1", "1")
	require.Error(t, err)
	_, err = LightweightDecrypt(ct, base64.StdEncoding.EncodeToString([]byte("abc")), "app-1", "1")
	require.Error(t, err)
}

func TestStaticEncryptDecryptRoundTrip(t *testing.T) {
	privateKey, publicKey := testX25519KeyPair(t)
	plaintext := []byte(`{"code":200,"data":{"session_key":"sk"}}`)

	encrypted, err := StaticEncrypt(plaintext, publicKey, "app-1", "1799999999")
	require.NoError(t, err)
	require.True(t, len(encrypted) > 44)

	decrypted, err := StaticDecrypt(encrypted, privateKey, "app-1", "1799999999")
	require.NoError(t, err)
	require.Equal(t, plaintext, decrypted)
}

func TestStaticDecryptRejectsShortData(t *testing.T) {
	_, err := StaticDecrypt(make([]byte, 10), "key", "app-1", "1")
	require.ErrorIs(t, err, ErrDataTooShort)
}
