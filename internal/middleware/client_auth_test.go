/******************************************************************************
 *  File: internal/middleware/client_auth_test.go
 *  Description: Unit tests for client_auth module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupClientAuthMiddlewareTest(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldCache := core.Cache
	core.Cache = nil

	require.NoError(t, kit.InitLogger("", "error", false))

	globalNonceCache.mu.Lock()
	oldNonces := globalNonceCache.nonces
	globalNonceCache.nonces = make(map[string]int64)
	globalNonceCache.mu.Unlock()

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.AppVersion{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
		globalNonceCache.mu.Lock()
		globalNonceCache.nonces = oldNonces
		globalNonceCache.mu.Unlock()
	})

	return db
}

func clientAuthTestRouter() *gin.Engine {
	router := gin.New()
	router.POST("/client", ClientAuth(), func(c *gin.Context) {
		app := GetAppFromContext(c)
		appDBID, _ := c.Get("app_db_id")
		c.JSON(http.StatusOK, gin.H{
			"app_id":    app.AppID,
			"app_db_id": appDBID,
		})
	})
	return router
}

func clientAuthHeartbeatTestRouter() *gin.Engine {
	router := gin.New()
	router.POST("/client/heartbeat", ClientAuth(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	return router
}

func signedPlainClientRequest(appID string, nonce string, timestamp int64) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/client", nil)
	req.Header.Set("X-App-ID", appID)
	req.Header.Set("X-Timestamp", strconv.FormatInt(timestamp, 10))
	req.Header.Set("X-Nonce", nonce)
	timestampValue := strconv.FormatInt(timestamp, 10)
	req.Header.Set("X-Sign", computeTestRequestSign("/client", "", timestampValue, nonce, plainTestSignKey))
	return req
}

const plainTestSignKey = "plain-test-sign-key"

func TestClientAuthAllowsActivePlainApp(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-active",
		UserID:         "owner-1",
		Name:           "Active App",
		Status:         "active",
		EncryptionMode: "plain",
		SignKey:        plainTestSignKey,
	}).Error)

	req := signedPlainClientRequest("app-active", "nonce-1", time.Now().Unix())
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "app-active", body["app_id"])
	require.Equal(t, "app-active", body["app_db_id"])
}

func TestClientAuthRejectsInvalidPlainSignature(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-plain-signature",
		UserID:         "owner-1",
		Name:           "Plain Signature",
		Status:         "active",
		EncryptionMode: "plain",
		SignKey:        plainTestSignKey,
	}).Error)

	req := signedPlainClientRequest("app-plain-signature", "nonce-invalid-signature", time.Now().Unix())
	req.Header.Set("X-Sign", "invalid")
	rec := httptest.NewRecorder()
	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "签名验证失败")
}

func TestClientAuthHeartbeatRecordsTimestampFailure(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-heartbeat-timestamp",
		UserID:         "owner-1",
		Name:           "Heartbeat Timestamp",
		Status:         "active",
		EncryptionMode: "plain",
	}).Error)

	before := kit.GetHeartbeatDiagnosticsSnapshot()
	req := httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	req.Header.Set("X-App-ID", "app-heartbeat-timestamp")
	req.Header.Set("X-Nonce", "heartbeat-missing-timestamp")
	rec := httptest.NewRecorder()

	clientAuthHeartbeatTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	after := kit.GetHeartbeatDiagnosticsSnapshot()
	require.Equal(t, before.Total+1, after.Total)
	require.Equal(t,
		before.ByReason[kit.HeartbeatDiagnosticReasonClientAuthTimestamp]+1,
		after.ByReason[kit.HeartbeatDiagnosticReasonClientAuthTimestamp],
	)
}

func TestClientAuthRejectsMissingSignWhenVersionKeyConfigured(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-sign-required",
		UserID:         "owner-1",
		Name:           "Sign Required App",
		Status:         "active",
		EncryptionMode: "dynamic",
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-sign-required",
		AppID:       "app-sign-required",
		UserID:      "owner-1",
		Version:     "v1.0.0",
		VersionCode: 10000,
		VersionKey:  "version-sign-required",
		Status:      "active",
	}).Error)

	req := httptest.NewRequest(http.MethodPost, "/client", strings.NewReader(""))
	req.Header.Set("X-App-ID", "app-sign-required")
	req.Header.Set("X-Version-ID", "v1.0.0")
	req.Header.Set("X-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set("X-Nonce", "nonce-sign-required")
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "缺少请求签名")
}

func TestClientAuthDoesNotConsumeNonceWhenEncryptedSignatureMissing(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldGlobalCache })
	globalNonceCache.mu.Lock()
	globalNonceCache.nonces = make(map[string]int64)
	globalNonceCache.mu.Unlock()

	require.NoError(t, db.Create(&models.App{
		AppID:          "app-sign-missing-nonce",
		UserID:         "owner-1",
		Name:           "Sign Missing Nonce",
		Status:         "active",
		EncryptionMode: "dynamic",
		X25519PrivateKey: func() string {
			privateKey, _ := testX25519KeyPair(t)
			return privateKey
		}(),
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-sign-missing-nonce",
		AppID:       "app-sign-missing-nonce",
		UserID:      "owner-1",
		Version:     "v1.0.0",
		VersionCode: 10000,
		VersionKey:  "version-sign-missing-nonce",
		Status:      "active",
	}).Error)

	req := httptest.NewRequest(http.MethodPost, "/client", strings.NewReader(""))
	req.Header.Set("X-App-ID", "app-sign-missing-nonce")
	req.Header.Set("X-Version-ID", "v1.0.0")
	req.Header.Set("X-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set("X-Nonce", "nonce-sign-missing")
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "缺少请求签名")

	globalNonceCache.mu.RLock()
	_, consumed := globalNonceCache.nonces["app-sign-missing-nonce:nonce-sign-missing"]
	globalNonceCache.mu.RUnlock()
	require.False(t, consumed, "签名未通过的加密请求不应消耗 nonce")
}

func TestClientAuthRejectsEncryptedRequestWithoutVersionID(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-missing-version-id",
		UserID:         "owner-1",
		Name:           "Missing Version ID",
		Status:         "active",
		EncryptionMode: "dynamic",
	}).Error)

	req := httptest.NewRequest(http.MethodPost, "/client", strings.NewReader(""))
	req.Header.Set("X-App-ID", "app-missing-version-id")
	req.Header.Set("X-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set("X-Nonce", "nonce-missing-sign-key")
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "缺少版本标识")
}

func TestClientAuthAuthenticatesDynamicRequestWithActiveVersionKey(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	serverPrivateKey, serverPublicKey := testX25519KeyPair(t)
	const (
		appID      = "app-version-sign"
		versionID  = "v1.0.0"
		versionKey = "version-sign-secret"
		plaintext  = `{"action":"run"}`
	)
	require.NoError(t, db.Create(&models.App{
		AppID:            appID,
		UserID:           "owner-1",
		Name:             "Version Signed App",
		Status:           "active",
		EncryptionMode:   "dynamic",
		X25519PrivateKey: serverPrivateKey,
		X25519PublicKey:  serverPublicKey,
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-sign-active",
		AppID:       appID,
		UserID:      "owner-1",
		Version:     versionID,
		VersionCode: 10000,
		VersionKey:  versionKey,
		Status:      "active",
	}).Error)

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "nonce-version-sign-active"
	payload, _ := testDynamicEncryptForServer(t, []byte(plaintext), serverPublicKey, appID, timestamp)
	req := httptest.NewRequest(http.MethodPost, "/client", strings.NewReader(base64.StdEncoding.EncodeToString(payload)))
	req.Header.Set("X-App-ID", appID)
	req.Header.Set("X-Version-ID", versionID)
	req.Header.Set("X-Timestamp", timestamp)
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("X-Sign", computeTestRequestSign("/client", plaintext, timestamp, nonce, versionKey))
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
}

func TestClientAuthVerifiesPreSignAgainstEncryptedBody(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	serverPrivateKey, serverPublicKey := testX25519KeyPair(t)
	edPublicKey, edPrivateKey, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	const (
		appID      = "app-pre-sign-body"
		versionID  = "v1.0.0"
		versionKey = "version-pre-sign-body"
		plaintext  = `{"action":"run"}`
	)
	require.NoError(t, db.Create(&models.App{
		AppID:            appID,
		UserID:           "owner-1",
		Name:             "Pre Sign Body App",
		Status:           "active",
		EncryptionMode:   "dynamic",
		X25519PrivateKey: serverPrivateKey,
		X25519PublicKey:  serverPublicKey,
		EdPublicKey:      hex.EncodeToString(edPublicKey),
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-pre-sign-body",
		AppID:       appID,
		UserID:      "owner-1",
		Version:     versionID,
		VersionCode: 10000,
		VersionKey:  versionKey,
		Status:      "active",
	}).Error)

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "nonce-pre-sign-body"
	payload, _ := testDynamicEncryptForServer(t, []byte(plaintext), serverPublicKey, appID, timestamp)
	body := []byte(base64.StdEncoding.EncodeToString(payload))
	preSignData := append([]byte(appID+timestamp+nonce), blake3Hash(body)...)
	preSign := hex.EncodeToString(ed25519.Sign(edPrivateKey, preSignData))
	req := httptest.NewRequest(http.MethodPost, "/client", strings.NewReader(string(body)))
	req.Header.Set("X-App-ID", appID)
	req.Header.Set("X-Version-ID", versionID)
	req.Header.Set("X-Timestamp", timestamp)
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("X-Pre-Sign", preSign)
	req.Header.Set("X-Sign", computeTestRequestSign("/client", plaintext, timestamp, nonce, versionKey))
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	otherBody := append([]byte(nil), body...)
	otherBody[0] ^= 1
	ok, reason := QuickRejectCheck(appID, timestamp, nonce, preSign, otherBody, &models.App{
		EdPublicKey: hex.EncodeToString(edPublicKey),
	})
	require.False(t, ok)
	require.Equal(t, "预签名验证失败", reason)
}

func TestClientAuthReplacesEncryptedBodyWithEmptyPlaintext(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	serverPrivateKey, serverPublicKey := testX25519KeyPair(t)
	const (
		appID      = "app-empty-plaintext"
		versionID  = "v1.0.0"
		versionKey = "version-empty-plaintext"
	)
	require.NoError(t, db.Create(&models.App{
		AppID:            appID,
		UserID:           "owner-1",
		Name:             "Empty Plaintext App",
		Status:           "active",
		EncryptionMode:   "dynamic",
		X25519PrivateKey: serverPrivateKey,
		X25519PublicKey:  serverPublicKey,
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-empty-plaintext",
		AppID:       appID,
		UserID:      "owner-1",
		Version:     versionID,
		VersionCode: 10000,
		VersionKey:  versionKey,
		Status:      "active",
	}).Error)

	router := gin.New()
	router.POST("/client", ClientAuth(), func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		c.JSON(http.StatusOK, gin.H{
			"body":           string(body),
			"content_length": c.Request.ContentLength,
		})
	})

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "nonce-empty-plaintext"
	payload, _ := testDynamicEncryptForServer(t, nil, serverPublicKey, appID, timestamp)
	req := httptest.NewRequest(http.MethodPost, "/client", strings.NewReader(base64.StdEncoding.EncodeToString(payload)))
	req.Header.Set("X-App-ID", appID)
	req.Header.Set("X-Version-ID", versionID)
	req.Header.Set("X-Timestamp", timestamp)
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("X-Sign", computeTestRequestSign("/client", "", timestamp, nonce, versionKey))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var response struct {
		Body          string `json:"body"`
		ContentLength int64  `json:"content_length"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Empty(t, response.Body)
	require.Zero(t, response.ContentLength)
}

func TestClientAuthRejectsDynamicRequestForInactiveVersion(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	serverPrivateKey, serverPublicKey := testX25519KeyPair(t)
	const (
		appID      = "app-version-disabled"
		versionID  = "v1.0.0"
		versionKey = "version-disabled-secret"
		plaintext  = `{"action":"run"}`
	)
	require.NoError(t, db.Create(&models.App{
		AppID:            appID,
		UserID:           "owner-1",
		Name:             "Disabled Version App",
		Status:           "active",
		EncryptionMode:   "dynamic",
		X25519PrivateKey: serverPrivateKey,
		X25519PublicKey:  serverPublicKey,
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-sign-inactive",
		AppID:       appID,
		UserID:      "owner-1",
		Version:     versionID,
		VersionCode: 10000,
		VersionKey:  versionKey,
		Status:      "inactive",
	}).Error)

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "nonce-version-sign-inactive"
	payload, _ := testDynamicEncryptForServer(t, []byte(plaintext), serverPublicKey, appID, timestamp)
	req := httptest.NewRequest(http.MethodPost, "/client", strings.NewReader(base64.StdEncoding.EncodeToString(payload)))
	req.Header.Set("X-App-ID", appID)
	req.Header.Set("X-Version-ID", versionID)
	req.Header.Set("X-Timestamp", timestamp)
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("X-Sign", computeTestRequestSign("/client", plaintext, timestamp, nonce, versionKey))
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "版本已禁用")
}

func TestClientAuthRejectsMissingAppID(t *testing.T) {
	_ = setupClientAuthMiddlewareTest(t)

	req := signedPlainClientRequest("", "nonce-1", time.Now().Unix())
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "缺少应用标识")
}

func TestClientAuthRejectsUnknownOrDisabledApp(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-disabled",
		UserID:         "owner-1",
		Name:           "Disabled App",
		Status:         "disabled",
		EncryptionMode: "plain",
	}).Error)

	for _, tc := range []struct {
		name  string
		appID string
	}{
		{name: "unknown", appID: "app-missing"},
		{name: "disabled", appID: "app-disabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := signedPlainClientRequest(tc.appID, "nonce-"+tc.name, time.Now().Unix())
			rec := httptest.NewRecorder()

			clientAuthTestRouter().ServeHTTP(rec, req)

			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Contains(t, rec.Body.String(), "应用不存在或已禁用")
		})
	}
}

func TestClientAuthRejectsExpiredTimestamp(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-active",
		UserID:         "owner-1",
		Name:           "Active App",
		Status:         "active",
		EncryptionMode: "plain",
		SignKey:        plainTestSignKey,
	}).Error)

	req := signedPlainClientRequest("app-active", "nonce-1", time.Now().Add(-(TimestampWindow+1)*time.Second).Unix())
	rec := httptest.NewRecorder()

	clientAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "请求已过期")
}

func TestClientAuthRejectsReusedNonce(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-active",
		UserID:         "owner-1",
		Name:           "Active App",
		Status:         "active",
		EncryptionMode: "plain",
		SignKey:        plainTestSignKey,
	}).Error)

	router := clientAuthTestRouter()
	now := time.Now().Unix()

	first := signedPlainClientRequest("app-active", "nonce-reused", now)
	firstRec := httptest.NewRecorder()
	router.ServeHTTP(firstRec, first)
	require.Equal(t, http.StatusOK, firstRec.Code)

	second := signedPlainClientRequest("app-active", "nonce-reused", now)
	secondRec := httptest.NewRecorder()
	router.ServeHTTP(secondRec, second)

	require.Equal(t, http.StatusUnauthorized, secondRec.Code)
	require.Contains(t, secondRec.Body.String(), "请求已处理过")
}

func TestClientAuthAcceptsSignedResponsePubKeyForEncryptedGET(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-get-response-key",
		UserID:         "owner-1",
		Name:           "Encrypted GET App",
		Status:         "active",
		EncryptionMode: "dynamic",
	}).Error)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-get-response-key",
		AppID:       "app-get-response-key",
		UserID:      "owner-1",
		Version:     "v1.0.0",
		VersionCode: 10000,
		VersionKey:  "version-get-response-key",
		Status:      "active",
	}).Error)
	_, clientPublicKey := testX25519KeyPair(t)

	router := gin.New()
	router.GET("/client/configs", ClientAuth(), func(c *gin.Context) {
		responseKey, _ := c.Get("client_ephemeral_pub_key")
		c.JSON(http.StatusOK, gin.H{"response_key": responseKey})
	})

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "nonce-get-response-key"
	req := httptest.NewRequest(http.MethodGet, "/client/configs", nil)
	req.Header.Set("X-App-ID", "app-get-response-key")
	req.Header.Set("X-Version-ID", "v1.0.0")
	req.Header.Set("X-Timestamp", timestamp)
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("X-Response-Pub-Key", clientPublicKey)
	req.Header.Set("X-Sign", computeTestRequestSign("/client/configs", clientPublicKey, timestamp, nonce, "version-get-response-key"))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), clientPublicKey)
}
