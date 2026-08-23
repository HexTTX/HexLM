/******************************************************************************
 *  File: internal/middleware/logger_test.go
 *  Description: Unit tests for logger module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-31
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
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestLoggerMiddlewareIncludesRequestCorrelationFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logs := withObservedLogger(t, zapcore.InfoLevel)
	withLoggingLevel(t, "debug")

	router := gin.New()
	router.Use(RequestIDMiddleware(), LoggerMiddleware())
	router.GET("/ok", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/ok", nil)
	request.Header.Set("X-Request-ID", "req-log-1")
	router.ServeHTTP(recorder, request)

	entry := requireObservedLog(t, logs, "http request")
	require.Equal(t, "req-log-1", observedString(entry, "request_id"))
	require.Equal(t, http.MethodGet, observedString(entry, "method"))
	require.Equal(t, "/ok", observedString(entry, "path"))
	require.Equal(t, int64(http.StatusOK), observedInt(entry, "status"))
	require.NotNil(t, observedField(entry, "duration"))
	require.NotEmpty(t, observedString(entry, "ip"))
	require.Empty(t, observedString(entry, "authorization"))
	require.Empty(t, observedString(entry, "password"))
	require.Empty(t, observedString(entry, "token"))
}

func TestErrorLoggerMiddlewareIncludesRequestCorrelationFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logs := withObservedLogger(t, zapcore.WarnLevel)

	router := gin.New()
	router.Use(RequestIDMiddleware(), ErrorLoggerMiddleware())
	router.GET("/fail", func(c *gin.Context) {
		c.String(http.StatusBadRequest, "bad")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/fail", nil)
	request.Header.Set("X-Request-ID", "req-error-1")
	request.Header.Set("Authorization", "Bearer secret-token")
	router.ServeHTTP(recorder, request)

	entry := requireObservedLog(t, logs, "http error response")
	require.Equal(t, "req-error-1", observedString(entry, "request_id"))
	require.Equal(t, http.MethodGet, observedString(entry, "method"))
	require.Equal(t, "/fail", observedString(entry, "path"))
	require.Equal(t, int64(http.StatusBadRequest), observedInt(entry, "status"))
	require.NotEmpty(t, observedString(entry, "ip"))
	require.Empty(t, observedString(entry, "authorization"))
	require.Empty(t, observedString(entry, "password"))
	require.Empty(t, observedString(entry, "token"))
}

func TestLoggerMiddlewareDoesNotDuplicateErrorLoggerFailures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logs := withObservedLogger(t, zapcore.DebugLevel)
	withLoggingLevel(t, "debug")

	router := gin.New()
	router.Use(RequestIDMiddleware(), LoggerMiddleware(), ErrorLoggerMiddleware())
	router.GET("/fail", func(c *gin.Context) {
		c.String(http.StatusBadRequest, "bad")
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/fail", nil))

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	count := 0
	for _, entry := range logs.All() {
		if entry.Message == "http request" || entry.Message == "http error response" {
			count++
		}
	}
	require.Equal(t, 1, count)
}

func TestSlowRequestMiddlewareIncludesRequestCorrelationFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logs := withObservedLogger(t, zapcore.WarnLevel)

	router := gin.New()
	router.Use(RequestIDMiddleware(), SlowRequestMiddleware(time.Nanosecond))
	router.GET("/slow", func(c *gin.Context) {
		time.Sleep(time.Millisecond)
		c.String(http.StatusOK, "ok")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/slow", nil)
	request.Header.Set("X-Request-ID", "req-slow-1")
	router.ServeHTTP(recorder, request)

	entry := requireObservedLog(t, logs, "slow request")
	require.Equal(t, "req-slow-1", observedString(entry, "request_id"))
	require.Equal(t, http.MethodGet, observedString(entry, "method"))
	require.Equal(t, "/slow", observedString(entry, "path"))
	require.NotNil(t, observedField(entry, "duration"))
	require.NotEmpty(t, observedString(entry, "ip"))
}

func TestLoggerMiddlewareLogsGinErrorsWithRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logs := withObservedLogger(t, zapcore.InfoLevel)
	withLoggingLevel(t, "debug")

	router := gin.New()
	router.Use(RequestIDMiddleware(), LoggerMiddleware())
	router.GET("/gin-error", func(c *gin.Context) {
		_ = c.Error(errors.New("handler failed"))
		c.String(http.StatusInternalServerError, "failed")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/gin-error", nil)
	request.Header.Set("X-Request-ID", "req-gin-error")
	router.ServeHTTP(recorder, request)

	entry := requireObservedLog(t, logs, "http request error")
	require.Equal(t, "req-gin-error", observedString(entry, "request_id"))
	require.Equal(t, "/gin-error", observedString(entry, "path"))
}

func TestLoggingMiddlewaresDoNotRequireInitializedLogger(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	kit.Logger = zap.NewNop()
	kit.SugaredLogger = kit.Logger.Sugar()
	t.Cleanup(func() {
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
	})

	router := gin.New()
	router.Use(RequestIDMiddleware(), LoggerMiddleware(), ErrorLoggerMiddleware(), SlowRequestMiddleware(time.Nanosecond))
	router.GET("/ready", func(c *gin.Context) {
		time.Sleep(time.Millisecond)
		c.String(http.StatusInternalServerError, "not ready")
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ready", nil))

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func withObservedLogger(t *testing.T, level zapcore.Level) *observer.ObservedLogs {
	t.Helper()

	core, logs := observer.New(level)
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

func withLoggingLevel(t *testing.T, level string) {
	t.Helper()

	oldConfig := config.ConfigData
	cfg := config.DefaultConfig()
	if oldConfig != nil {
		copy := *oldConfig
		cfg = &copy
	}
	cfg.Logging.Level = level
	config.ConfigData = cfg
	t.Cleanup(func() {
		config.ConfigData = oldConfig
	})
}

func requireObservedLog(t *testing.T, logs *observer.ObservedLogs, message string) observer.LoggedEntry {
	t.Helper()

	for _, entry := range logs.All() {
		if entry.Message == message {
			return entry
		}
	}
	require.Failf(t, "missing observed log", "message %q not found in %v", message, logs.All())
	return observer.LoggedEntry{}
}

func observedString(entry observer.LoggedEntry, key string) string {
	field := observedField(entry, key)
	if field == nil {
		return ""
	}
	return field.String
}

func observedInt(entry observer.LoggedEntry, key string) int64 {
	field := observedField(entry, key)
	if field == nil {
		return 0
	}
	return field.Integer
}

func observedField(entry observer.LoggedEntry, key string) *zap.Field {
	for _, field := range entry.Context {
		if field.Key == key {
			return &field
		}
	}
	return nil
}
