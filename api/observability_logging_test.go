/******************************************************************************
 *  File: api/observability_logging_test.go
 *  Description: Unit tests for observability_logging module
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

package api

import (
	"net/http"
	"testing"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestClientDeductPointsLogsCorrelationFieldsOnInsufficientBalance(t *testing.T) {
	_, app, user, session := setupClientSessionTestEnv(t)
	logs := withObservedAPILogger(t, zapcore.WarnLevel)

	resp := invokeJSONHandler(t, ClientDeductPoints, http.MethodPost, "/client/deduct", map[string]any{
		"points": 99,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("request_id", "req-deduct-insufficient")
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	assertBusinessError(t, resp, kit.CodeInsufficientBalance, "余额不足")
	entry := requireObservedAPILog(t, logs, "client deduct points failed")
	require.Equal(t, "req-deduct-insufficient", observedAPILogString(entry, "request_id"))
	require.Equal(t, session.SessionID, observedAPILogString(entry, "operation_id"))
	require.Equal(t, app.AppID, observedAPILogString(entry, "app_id"))
	require.Equal(t, user.UserID, observedAPILogString(entry, "user_id"))
	require.Equal(t, session.SessionID, observedAPILogString(entry, "session_id"))
	require.Equal(t, int64(kit.CodeInsufficientBalance), observedAPILogInt(entry, "error_code"))
	require.Empty(t, observedAPILogString(entry, "token"))
	require.Empty(t, observedAPILogString(entry, "password"))
}

func TestClientLogoutLogsCorrelationFieldsWhenSessionUpdateFails(t *testing.T) {
	db, _, _, session := setupClientSessionTestEnv(t)
	logs := withObservedAPILogger(t, zapcore.ErrorLevel)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	resp := invokeJSONHandler(t, ClientLogout, http.MethodPost, "/client/logout", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("request_id", "req-client-logout")
		c.Set("session", &session)
	})

	require.Equal(t, http.StatusServiceUnavailable, resp.Code)
	entry := requireObservedAPILog(t, logs, "client logout session update failed")
	require.Equal(t, "req-client-logout", observedAPILogString(entry, "request_id"))
	require.Equal(t, session.SessionID, observedAPILogString(entry, "operation_id"))
	require.Equal(t, session.AppID, observedAPILogString(entry, "app_id"))
	require.Equal(t, session.UserID, observedAPILogString(entry, "user_id"))
	require.Equal(t, session.SessionID, observedAPILogString(entry, "session_id"))
	require.Equal(t, int64(kit.CodeSystemError), observedAPILogInt(entry, "error_code"))
}

func TestCreateShopOrderLogsCorrelationFieldsWhenPaymentStartFails(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	config.ConfigData.App.PublicBaseURL = "http://localhost:5173"
	logs := withObservedAPILogger(t, zapcore.ErrorLevel)

	require.NoError(t, db.Create(&models.Product{
		ProductID:     "product-observable-failure",
		AppID:         "shop-limit-app",
		Name:          "Observable Product",
		Type:          models.ProductTypeTime,
		TimeValue:     43200,
		CardUsageType: models.CardUsageLogin,
		Price:         10,
		Status:        models.ProductStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:           "channel-observable-failure",
		UserID:       "admin-shop-limit",
		Name:         "Broken Alipay",
		Code:         "alipay",
		Type:         "online",
		Status:       models.PaymentChannelStatusActive,
		HealthStatus: "healthy",
		Config:       `{"app_id":""}`,
	}).Error)

	resp := invokeJSONHandler(t, CreateShopOrder, http.MethodPost, "/api/shop/orders", map[string]any{
		"app_id":               "shop-limit-app",
		"product_id":           "product-observable-failure",
		"payment_channel_id":   "channel-observable-failure",
		"buyer_email":          "buyer@example.com",
		"query_password":       "password123",
		"promotion_id":         "",
		"display_amount_minor": int64(1000),
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("request_id", "req-shop-payment-start")
	})

	require.Equal(t, http.StatusCreated, resp.Code)
	entry := requireObservedAPILog(t, logs, "shop order payment initiation failed")
	require.Equal(t, "req-shop-payment-start", observedAPILogString(entry, "request_id"))
	require.NotEmpty(t, observedAPILogString(entry, "operation_id"))
	require.Equal(t, "shop-limit-app", observedAPILogString(entry, "app_id"))
	require.Equal(t, "product-observable-failure", observedAPILogString(entry, "product_id"))
	require.NotEmpty(t, observedAPILogString(entry, "order_no"))
	require.Equal(t, "channel-observable-failure", observedAPILogString(entry, "payment_channel_id"))
	require.Equal(t, int64(kit.CodePaymentFailed), observedAPILogInt(entry, "error_code"))
}

func TestPaymentCallbackLogsCorrelationFieldsWhenChannelConfigMissing(t *testing.T) {
	_ = setupPaymentCallbackAPITestEnv(t)
	logs := withObservedAPILogger(t, zapcore.ErrorLevel)

	router := gin.New()
	router.Use(middleware.RequestIDMiddleware())
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/alipay/missing-channel", map[string]any{
		"out_trade_no": "ORDER-MISSING",
	}, map[string]string{"X-Request-ID": "req-payment-callback"})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	entry := requireObservedAPILog(t, logs, "payment callback channel config failed")
	require.Equal(t, "req-payment-callback", observedAPILogString(entry, "request_id"))
	require.Equal(t, "req-payment-callback", observedAPILogString(entry, "operation_id"))
	require.Equal(t, "missing-channel", observedAPILogString(entry, "payment_channel_id"))
	require.Equal(t, int64(kit.CodePaymentFailed), observedAPILogInt(entry, "error_code"))
	require.Empty(t, observedAPILogString(entry, "authorization"))
}

func withObservedAPILogger(t *testing.T, level zapcore.Level) *observer.ObservedLogs {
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

func requireObservedAPILog(t *testing.T, logs *observer.ObservedLogs, message string) observer.LoggedEntry {
	t.Helper()

	for _, entry := range logs.All() {
		if entry.Message == message {
			return entry
		}
	}
	require.Failf(t, "missing observed log", "message %q not found in %v", message, logs.All())
	return observer.LoggedEntry{}
}

func observedAPILogString(entry observer.LoggedEntry, key string) string {
	field := observedAPILogField(entry, key)
	if field == nil {
		return ""
	}
	return field.String
}

func observedAPILogInt(entry observer.LoggedEntry, key string) int64 {
	field := observedAPILogField(entry, key)
	if field == nil {
		return 0
	}
	return field.Integer
}

func observedAPILogField(entry observer.LoggedEntry, key string) *zap.Field {
	for _, field := range entry.Context {
		if field.Key == key {
			return &field
		}
	}
	return nil
}
