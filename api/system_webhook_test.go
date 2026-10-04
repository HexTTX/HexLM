/******************************************************************************
 *  File: api/system_webhook_test.go
 *  Description: Unit tests for system_webhook module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-01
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
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSystemWebhookAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.AlertChannel{}, &models.AlertDelivery{}, &models.OperationLog{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
	})

	return db
}

func TestCreateSystemWebhookChannelWritesOperationLog(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)

	resp := invokeJSONHandler(t, CreateSystemWebhookChannel, http.MethodPost, "/api/v1/me/alert-channels", map[string]any{
		"name":        "Audit Telegram",
		"provider":    models.WebhookProviderTelegram,
		"enabled":     true,
		"min_level":   models.WebhookLevelWarning,
		"event_types": []string{"payment.callback_failed"},
		"config": map[string]any{
			"bot_token": "telegram-token",
			"chat_id":   "123456",
		},
	}, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, resp.Code)

	var log models.OperationLog
	require.NoError(t, db.Where("user_id = ? AND module = ? AND action = ?", "admin-webhook", "alert", "create").First(&log).Error)
	require.Contains(t, log.Detail, "Audit Telegram")
	require.True(t, log.Success)
}

func TestSystemWebhookAPIPersistsRetryPolicy(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)

	resp := invokeJSONHandler(t, CreateSystemWebhookChannel, http.MethodPost, "/api/v1/me/alert-channels", map[string]any{
		"name":                    "Retry Policy",
		"provider":                models.WebhookProviderGeneric,
		"config":                  map[string]any{"url": "https://example.test/webhook"},
		"max_retries":             5,
		"retry_strategy":          "exponential",
		"retry_interval_seconds":  10,
		"max_retry_delay_seconds": 120,
	}, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, resp.Code)

	channelID := decodeJSONBody(t, resp)["channel_id"].(string)
	var stored models.AlertChannel
	require.NoError(t, db.Where("channel_id = ?", channelID).First(&stored).Error)
	require.Equal(t, 5, stored.MaxRetries)
	require.Equal(t, "exponential", stored.RetryStrategy)
	require.Equal(t, 10, stored.RetryIntervalSeconds)
	require.Equal(t, 120, stored.MaxRetryDelaySeconds)
}

func TestCreateSystemWebhookChannelRejectsUnsafeOutboundTarget(t *testing.T) {
	setupSystemWebhookAPITestEnv(t)

	resp := invokeJSONHandler(t, CreateSystemWebhookChannel, http.MethodPost, "/api/v1/me/alert-channels", map[string]any{
		"name":     "Unsafe target",
		"provider": models.WebhookProviderGeneric,
		"config": map[string]any{
			"url": "http://127.0.0.1:8080/internal",
		},
	}, withSystemWebhookAPIUser("admin-webhook"))

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Contains(t, resp.Body.String(), "不安全")
}

func withSystemWebhookAPIUser(userID string, params ...gin.Param) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
		c.Params = params
	}
}

func TestSystemWebhookAPICreateListUpdateAndDeleteChannel(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)

	createResp := invokeJSONHandler(t, CreateSystemWebhookChannel, http.MethodPost, "/api/v1/me/alert-channels", map[string]any{
		"name":        "Ops Telegram",
		"provider":    models.WebhookProviderTelegram,
		"enabled":     true,
		"min_level":   models.WebhookLevelWarning,
		"event_types": []string{"payment.callback_failed", "refund.exhausted"},
		"config": map[string]any{
			"bot_token": "telegram-token",
			"chat_id":   "123456",
		},
	}, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, createResp.Code)

	created := decodeJSONBody(t, createResp)
	channelID := created["channel_id"].(string)
	require.NotEmpty(t, channelID)
	require.Equal(t, "Ops Telegram", created["name"])
	require.Equal(t, models.WebhookProviderTelegram, created["provider"])
	require.NotContains(t, created["config"], "telegram-token")

	var raw models.AlertChannel
	require.NoError(t, db.Where("channel_id = ?", channelID).First(&raw).Error)
	require.Contains(t, raw.ConfigJSON, "telegram-token")
	require.Equal(t, "admin-webhook", raw.CreatedBy)

	listResp := invokeJSONHandler(t, GetSystemWebhookChannels, http.MethodGet, "/api/v1/me/alert-channels?provider=telegram", nil, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, listResp.Code)
	list := decodeJSONBody(t, listResp)
	require.Equal(t, float64(1), list["total"])
	items := list["items"].([]any)
	require.Len(t, items, 1)
	require.Equal(t, channelID, items[0].(map[string]any)["channel_id"])

	updateResp := invokeJSONHandler(t, UpdateSystemWebhookChannel, http.MethodPut, "/api/v1/me/alert-channels/"+channelID, map[string]any{
		"name":    "Ops Telegram Updated",
		"enabled": false,
		"config": map[string]any{
			"bot_token": "te****en",
			"chat_id":   "654321",
		},
	}, withSystemWebhookAPIUser("admin-webhook", gin.Param{Key: "id", Value: channelID}))
	require.Equal(t, http.StatusOK, updateResp.Code)
	updated := decodeJSONBody(t, updateResp)
	require.Equal(t, "Ops Telegram Updated", updated["name"])
	require.Equal(t, false, updated["enabled"])

	require.NoError(t, db.Where("channel_id = ?", channelID).First(&raw).Error)
	require.Contains(t, raw.ConfigJSON, "telegram-token")
	require.Contains(t, raw.ConfigJSON, "654321")

	deleteResp := invokeJSONHandler(t, DeleteSystemWebhookChannel, http.MethodDelete, "/api/v1/me/alert-channels/"+channelID, nil, withSystemWebhookAPIUser("admin-webhook", gin.Param{Key: "id", Value: channelID}))
	require.Equal(t, http.StatusOK, deleteResp.Code)

	getResp := invokeJSONHandler(t, GetSystemWebhookChannel, http.MethodGet, "/api/v1/me/alert-channels/"+channelID, nil, withSystemWebhookAPIUser("admin-webhook", gin.Param{Key: "id", Value: channelID}))
	require.Equal(t, http.StatusNotFound, getResp.Code)
}

func TestSystemWebhookAPIReportsLookupFailureAsInternalError(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	resp := invokeJSONHandler(t, GetSystemWebhookChannel, http.MethodGet, "/api/v1/me/alert-channels/unavailable", nil, withSystemWebhookAPIUser("admin-webhook", gin.Param{Key: "id", Value: "unavailable"}))
	require.Equal(t, http.StatusInternalServerError, resp.Code)
	require.Contains(t, resp.Body.String(), "读取告警渠道失败")
}

func TestSystemWebhookAPISortsChannels(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	require.NoError(t, db.Create(&[]models.AlertChannel{
		{ChannelID: "webhook-a", AccountID: "admin-webhook", Name: "A", Provider: models.WebhookProviderTelegram, SortOrder: 0},
		{ChannelID: "webhook-b", AccountID: "admin-webhook", Name: "B", Provider: models.WebhookProviderBark, SortOrder: 1},
	}).Error)

	resp := invokeJSONHandler(t, SortSystemWebhookChannels, http.MethodPost, "/api/v1/me/alert-channels/sort", map[string]any{
		"orders": []map[string]any{
			{"id": "webhook-b", "sort_order": 0},
			{"id": "webhook-a", "sort_order": 1},
		},
	}, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, resp.Code)

	listResp := invokeJSONHandler(t, GetSystemWebhookChannels, http.MethodGet, "/api/v1/me/alert-channels", nil, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, listResp.Code)
	list := decodeJSONBody(t, listResp)
	items := list["items"].([]any)
	require.Equal(t, "webhook-b", items[0].(map[string]any)["channel_id"])
	require.Equal(t, float64(0), items[0].(map[string]any)["sort_order"])
	require.Equal(t, "webhook-a", items[1].(map[string]any)["channel_id"])
	require.Equal(t, float64(1), items[1].(map[string]any)["sort_order"])
}

func TestSystemWebhookAPISortRejectsInvalidRequestsWithoutSuccessAudit(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	require.NoError(t, db.Create(&models.AlertChannel{
		ChannelID: "webhook-sort-api", AccountID: "admin-webhook", Name: "API", Provider: models.WebhookProviderBark, SortOrder: 4,
	}).Error)

	for _, test := range []struct {
		name string
		body any
		want int
	}{
		{name: "unknown id", body: map[string]any{"orders": []map[string]any{{"id": "webhook-missing", "sort_order": 0}}}, want: http.StatusNotFound},
		{name: "duplicate id", body: map[string]any{"orders": []map[string]any{
			{"id": "webhook-sort-api", "sort_order": 0},
			{"id": "webhook-sort-api", "sort_order": 1},
		}}, want: http.StatusBadRequest},
		{name: "negative sort order", body: map[string]any{"orders": []map[string]any{{"id": "webhook-sort-api", "sort_order": -1}}}, want: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			resp := invokeJSONHandler(t, SortSystemWebhookChannels, http.MethodPost, "/api/v1/me/alert-channels/sort", test.body, withSystemWebhookAPIUser("admin-webhook"))
			require.Equal(t, test.want, resp.Code)
		})
	}

	var successCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).
		Where("module = ? AND action = ? AND success = ?", "alert", "sort", true).
		Count(&successCount).Error)
	require.Zero(t, successCount)

	var channel models.AlertChannel
	require.NoError(t, db.Where("channel_id = ?", "webhook-sort-api").First(&channel).Error)
	require.Equal(t, 4, channel.SortOrder)
}

func TestSystemWebhookAPIListsDeliveryLogs(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	channel := models.AlertChannel{
		ChannelID:  "webhook-api-channel",
		AccountID:  "admin-webhook",
		Name:       "Generic",
		Provider:   models.WebhookProviderGeneric,
		MinLevel:   models.WebhookLevelInfo,
		ConfigJSON: `{"url":"https://example.test/webhook"}`,
	}
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, db.Create(&models.AlertDelivery{
		DeliveryID:          "webhook-api-delivery",
		ChannelID:           channel.ChannelID,
		EventType:           "payment.callback_failed",
		Level:               models.WebhookLevelCritical,
		Status:              models.AlertDeliveryStatusFailed,
		Attempts:            2,
		PayloadJSON:         `{"event_type":"payment.callback_failed","message":"large payload should stay server-side"}`,
		RequestSummary:      "POST https://api.day.app/device-key",
		ResponseBodyExcerpt: `Post "https://example.test/dingtalk?sign=sign-secret&timestamp=1784275414104": timeout`,
		ErrorMessage:        `webhook dispatch failed: Post "https://example.test/dingtalk?sign=sign-secret&timestamp=1784275414104": status 504`,
		ResponseStatus:      504,
	}).Error)

	resp := invokeJSONHandler(t, GetSystemWebhookDeliveries, http.MethodGet, "/api/v1/me/alert-deliveries?channel_id=webhook-api-channel&status=failed", nil, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(1), body["total"])
	items := body["items"].([]any)
	item := items[0].(map[string]any)
	require.Equal(t, "webhook-api-delivery", item["delivery_id"])
	require.Equal(t, "POST https://api.day.app/****", item["request_summary"])
	require.Equal(t, `Post "https://example.test/****": timeout`, item["response_body_excerpt"])
	require.Equal(t, "渠道服务暂时异常，请稍后重试。", item["error_message"])
	require.NotContains(t, resp.Body.String(), "sign-secret")
	require.NotContains(t, resp.Body.String(), "1784275414104")
	_, hasPayload := item["payload"]
	require.False(t, hasPayload)
}

func TestSystemWebhookAPIHidesHistoricChannelLastError(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	channel := models.AlertChannel{
		ChannelID:  "webhook-historic-last-error",
		AccountID:  "admin-webhook",
		Name:       "Historic Error",
		Provider:   models.WebhookProviderDingTalk,
		MinLevel:   models.WebhookLevelInfo,
		ConfigJSON: `{"url":"https://example.test/webhook"}`,
		LastError:  `webhook dispatch failed: Post "https://example.test/dingtalk?sign=historic-sign&timestamp=1784275414104": status 500`,
	}
	require.NoError(t, db.Create(&channel).Error)

	listResp := invokeJSONHandler(t, GetSystemWebhookChannels, http.MethodGet, "/api/v1/me/alert-channels", nil, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, listResp.Code)
	require.NotContains(t, listResp.Body.String(), "historic-sign")
	require.NotContains(t, listResp.Body.String(), "1784275414104")
	list := decodeJSONBody(t, listResp)
	items := list["items"].([]any)
	require.Equal(t, "渠道服务暂时异常，请稍后重试。", items[0].(map[string]any)["last_error"])

	getResp := invokeJSONHandler(t, GetSystemWebhookChannel, http.MethodGet, "/api/v1/me/alert-channels/"+channel.ChannelID, nil, withSystemWebhookAPIUser("admin-webhook", gin.Param{Key: "id", Value: channel.ChannelID}))
	require.Equal(t, http.StatusOK, getResp.Code)
	require.NotContains(t, getResp.Body.String(), "historic-sign")
	require.NotContains(t, getResp.Body.String(), "1784275414104")
	get := decodeJSONBody(t, getResp)
	require.Equal(t, "渠道服务暂时异常，请稍后重试。", get["last_error"])
}

func TestSystemWebhookAPIReplaysFailedDeliveryAndAudits(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	require.NoError(t, db.Create(&models.AlertChannel{ChannelID: "webhook-api-replay-channel", AccountID: "admin-webhook", Name: "Replay", Provider: models.WebhookProviderGeneric}).Error)
	original := models.AlertDelivery{
		DeliveryID:          "webhook-api-replay-original",
		ChannelID:           "webhook-api-replay-channel",
		EventType:           "payment.callback_failed",
		Level:               models.WebhookLevelCritical,
		Status:              models.AlertDeliveryStatusFailed,
		PayloadJSON:         `{"event_type":"payment.callback_failed","message":"retry me"}`,
		Attempts:            3,
		RequestSummary:      "POST https://example.test/webhook",
		ResponseStatus:      500,
		ResponseBodyExcerpt: "upstream failure",
		ErrorMessage:        "delivery failed",
	}
	require.NoError(t, db.Create(&original).Error)

	resp := invokeJSONHandler(t, ReplaySystemWebhookDelivery, http.MethodPost, "/api/v1/me/alert-deliveries/"+original.DeliveryID+"/replay", nil, withSystemWebhookAPIUser("admin-webhook", gin.Param{Key: "id", Value: original.DeliveryID}))
	require.Equal(t, http.StatusOK, resp.Code)

	body := decodeJSONBody(t, resp)
	replayedID := body["delivery_id"].(string)
	require.NotEqual(t, original.DeliveryID, replayedID)
	require.Equal(t, models.AlertDeliveryStatusPending, body["status"])
	require.Equal(t, float64(0), body["attempts"])

	var replayed models.AlertDelivery
	require.NoError(t, db.Where("delivery_id = ?", replayedID).First(&replayed).Error)
	require.Equal(t, original.PayloadJSON, replayed.PayloadJSON)
	require.Empty(t, replayed.ErrorMessage)

	var log models.OperationLog
	require.NoError(t, db.Where("user_id = ? AND module = ? AND action = ? AND target_id = ?", "admin-webhook", "alert", "replay_delivery", original.DeliveryID).First(&log).Error)
	require.True(t, log.Success)
}

func TestSystemWebhookAPIDeletesDeliveryLogsForChannel(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	require.NoError(t, db.Create(&models.AlertChannel{ChannelID: "webhook-delete-channel", AccountID: "admin-webhook", Name: "Delete", Provider: models.WebhookProviderGeneric}).Error)
	require.NoError(t, db.Create(&[]models.AlertDelivery{
		{
			DeliveryID: "webhook-delete-owned",
			ChannelID:  "webhook-delete-channel",
			EventType:  "system.webhook_test",
			Level:      models.WebhookLevelInfo,
			Status:     models.AlertDeliveryStatusFailed,
		},
		{
			DeliveryID: "webhook-delete-other",
			ChannelID:  "webhook-other-channel",
			EventType:  "system.webhook_test",
			Level:      models.WebhookLevelInfo,
			Status:     models.AlertDeliveryStatusFailed,
		},
	}).Error)

	resp := invokeJSONHandler(t, DeleteSystemWebhookDeliveries, http.MethodDelete, "/api/v1/me/alert-deliveries?channel_id=webhook-delete-channel", nil, withSystemWebhookAPIUser("admin-webhook"))
	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, float64(1), body["deleted"])

	var ownedCount int64
	require.NoError(t, db.Model(&models.AlertDelivery{}).Where("channel_id = ?", "webhook-delete-channel").Count(&ownedCount).Error)
	require.Equal(t, int64(0), ownedCount)

	var otherCount int64
	require.NoError(t, db.Model(&models.AlertDelivery{}).Where("channel_id = ?", "webhook-other-channel").Count(&otherCount).Error)
	require.Equal(t, int64(1), otherCount)
}

func TestSystemWebhookAPITestsChannel(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	var receivedPath string
	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		receivedBody = string(body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	channel := models.AlertChannel{
		ChannelID:  "webhook-test-channel",
		AccountID:  "admin-webhook",
		Name:       "test-key",
		Provider:   models.WebhookProviderBark,
		Enabled:    true,
		Status:     models.WebhookChannelStatusActive,
		MinLevel:   models.WebhookLevelWarning,
		ConfigJSON: `{"server_url":"` + server.URL + `","device_key":"test-key"}`,
	}
	require.NoError(t, db.Create(&channel).Error)

	resp := invokeJSONHandler(t, TestSystemWebhookChannel, http.MethodPost, "/api/v1/me/alert-channels/webhook-test-channel/test", nil, withSystemWebhookAPIUser("admin-webhook", gin.Param{Key: "id", Value: channel.ChannelID}))
	require.Equal(t, http.StatusBadGateway, resp.Code)
	require.Empty(t, receivedPath)
	require.Empty(t, receivedBody)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "API 地址不安全，疑似劫持，请检查后重试", body["error"])
	requestSummary := body["request"].(string)
	require.Contains(t, requestSummary, "/****")
	require.NotContains(t, requestSummary, "/push")

	var stored models.AlertChannel
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&stored).Error)
	require.NotNil(t, stored.LastTestAt)
	require.WithinDuration(t, time.Now(), *stored.LastTestAt, time.Second)
	require.Equal(t, "API 地址不安全，疑似劫持，请检查后重试", stored.LastError)
}

func TestAlertChannelsStayWithTheAccountThatMadeThem(t *testing.T) {
	db := setupSystemWebhookAPITestEnv(t)
	require.NoError(t, db.Create(&[]models.AlertChannel{
		{ChannelID: "alert-mine", AccountID: "owner-a", Name: "Mine", Provider: models.WebhookProviderBark},
		{ChannelID: "alert-theirs", AccountID: "owner-b", Name: "Theirs", Provider: models.WebhookProviderBark},
	}).Error)
	require.NoError(t, db.Create(&models.AlertDelivery{
		DeliveryID: "alert-theirs-delivery", ChannelID: "alert-theirs", EventType: "order.unpaid",
		Level: models.WebhookLevelWarning, Status: models.AlertDeliveryStatusFailed,
	}).Error)

	list := decodeJSONBody(t, invokeJSONHandler(t, GetSystemWebhookChannels, http.MethodGet, "/api/v1/me/alert-channels", nil, withSystemWebhookAPIUser("owner-a")))
	require.Equal(t, float64(1), list["total"])
	require.Equal(t, "alert-mine", list["items"].([]any)[0].(map[string]any)["channel_id"])

	theirs := gin.Param{Key: "id", Value: "alert-theirs"}
	for _, handler := range []gin.HandlerFunc{GetSystemWebhookChannel, DeleteSystemWebhookChannel, TestSystemWebhookChannel} {
		resp := invokeJSONHandler(t, handler, http.MethodGet, "/api/v1/me/alert-channels/alert-theirs", nil, withSystemWebhookAPIUser("owner-a", theirs))
		require.Equal(t, http.StatusNotFound, resp.Code)
	}
	update := invokeJSONHandler(t, UpdateSystemWebhookChannel, http.MethodPut, "/api/v1/me/alert-channels/alert-theirs", map[string]any{"name": "Taken"}, withSystemWebhookAPIUser("owner-a", theirs))
	require.Equal(t, http.StatusNotFound, update.Code)

	deliveries := decodeJSONBody(t, invokeJSONHandler(t, GetSystemWebhookDeliveries, http.MethodGet, "/api/v1/me/alert-deliveries", nil, withSystemWebhookAPIUser("owner-a")))
	require.Equal(t, float64(0), deliveries["total"])
	replay := invokeJSONHandler(t, ReplaySystemWebhookDelivery, http.MethodPost, "/api/v1/me/alert-deliveries/alert-theirs-delivery/replay", nil,
		withSystemWebhookAPIUser("owner-a", gin.Param{Key: "id", Value: "alert-theirs-delivery"}))
	require.Equal(t, http.StatusNotFound, replay.Code)

	var stored models.AlertChannel
	require.NoError(t, db.Where("channel_id = ?", "alert-theirs").First(&stored).Error)
	require.Equal(t, "Theirs", stored.Name)
}
