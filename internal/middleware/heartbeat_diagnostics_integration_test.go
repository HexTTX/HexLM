package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestHeartbeatClientAuthTimestampFailureRecordsSanitizedWarning(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.App{
		AppID:          "heartbeat-client-auth",
		UserID:         "owner-heartbeat-client-auth",
		Name:           "Heartbeat Client Auth",
		Status:         "active",
		EncryptionMode: "plain",
	}).Error)

	logs := withObservedHeartbeatLogger(t)
	before := kit.GetHeartbeatDiagnosticsSnapshot()
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("request_id", "request-heartbeat-client-auth") })
	router.POST("/client/heartbeat", ClientAuth(), func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	req.Header.Set("X-App-ID", "heartbeat-client-auth")
	req.Header.Set("X-Nonce", "nonce-must-not-appear")
	req.Header.Set("X-Sign", "signature-must-not-appear")
	req.Header.Set("X-Version-ID", "version-must-not-appear")
	req.Header.Set("X-Session-Token", "token-must-not-appear")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	after := kit.GetHeartbeatDiagnosticsSnapshot()
	require.EqualValues(t, 1, after.Total-before.Total)
	require.EqualValues(t, 1, after.ByReason[kit.HeartbeatDiagnosticReasonClientAuthTimestamp]-before.ByReason[kit.HeartbeatDiagnosticReasonClientAuthTimestamp])

	entries := logs.All()
	require.Len(t, entries, 1)
	entry := entries[0]
	require.Equal(t, zapcore.WarnLevel, entry.Level)
	require.Equal(t, "heartbeat request failed", entry.Message)
	require.Equal(t, map[string]struct{}{
		"request_id":  {},
		"route":       {},
		"stage":       {},
		"reason":      {},
		"http_status": {},
	}, heartbeatLogFieldKeys(entry.Context))
	require.Equal(t, "request-heartbeat-client-auth", heartbeatLogFieldString(entry.Context, "request_id"))
	require.Equal(t, "/client/heartbeat", heartbeatLogFieldString(entry.Context, "route"))
	require.Equal(t, "client_auth", heartbeatLogFieldString(entry.Context, "stage"))
	require.Equal(t, "timestamp", heartbeatLogFieldString(entry.Context, "reason"))
	require.EqualValues(t, http.StatusUnauthorized, heartbeatLogFieldInt(entry.Context, "http_status"))
	for _, forbidden := range []string{"nonce-must-not-appear", "signature-must-not-appear", "version-must-not-appear", "token-must-not-appear"} {
		require.NotContains(t, entry.Message, forbidden)
		for _, field := range entry.Context {
			require.NotContains(t, field.String, forbidden)
		}
	}
}

func TestHeartbeatSessionAuthMissingTokenRecordsInvalidSession(t *testing.T) {
	db := setupClientAuthMiddlewareTest(t)
	require.NoError(t, db.AutoMigrate(&models.LicenseUser{}, &models.Session{}))
	require.NoError(t, db.Create(&models.App{
		AppID:          "heartbeat-session-auth",
		UserID:         "owner-heartbeat-session-auth",
		Name:           "Heartbeat Session Auth",
		Status:         "active",
		EncryptionMode: "plain",
	}).Error)

	before := kit.GetHeartbeatDiagnosticsSnapshot()
	router := gin.New()
	router.POST("/client/heartbeat", ClientAuth(), SessionAuth(), func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	req.Header.Set("X-App-ID", "heartbeat-session-auth")
	req.Header.Set("X-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set("X-Nonce", "nonce-heartbeat-session-auth")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	after := kit.GetHeartbeatDiagnosticsSnapshot()
	require.EqualValues(t, 1, after.Total-before.Total)
	require.EqualValues(t, 1, after.ByReason[kit.HeartbeatDiagnosticReasonSessionAuthInvalidSession]-before.ByReason[kit.HeartbeatDiagnosticReasonSessionAuthInvalidSession])
}

func withObservedHeartbeatLogger(t *testing.T) *observer.ObservedLogs {
	t.Helper()
	core, logs := observer.New(zapcore.WarnLevel)
	logger := zap.New(core)
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	kit.Logger = logger
	kit.SugaredLogger = logger.Sugar()
	t.Cleanup(func() {
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
	})
	return logs
}

func heartbeatLogFieldKeys(fields []zap.Field) map[string]struct{} {
	keys := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		keys[field.Key] = struct{}{}
	}
	return keys
}

func heartbeatLogFieldString(fields []zap.Field, key string) string {
	for _, field := range fields {
		if field.Key == key {
			return field.String
		}
	}
	return ""
}

func heartbeatLogFieldInt(fields []zap.Field, key string) int64 {
	for _, field := range fields {
		if field.Key == key {
			return field.Integer
		}
	}
	return 0
}

var _ = core.SessionCachePrefix
