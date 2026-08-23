/******************************************************************************
 *  File: internal/services/system_webhook_service_test.go
 *  Description: Unit tests for system_webhook_service module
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

package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type webhookDispatchFunc func(models.WebhookChannel, SystemWebhookEvent) (SystemWebhookDispatchResult, error)

func (fn webhookDispatchFunc) Dispatch(channel models.WebhookChannel, event SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
	return fn(channel, event)
}

func setupSystemWebhookServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.WebhookChannel{}, &models.WebhookDelivery{}))
	return db
}

func TestSystemWebhookQueryConditions(t *testing.T) {
	require.Equal(t, "channel_id = ?", webhookChannelIDCondition)
	require.Equal(t, "delivery_id = ?", webhookDeliveryIDCondition)
}

func TestWebhookChannelUpdateValues(t *testing.T) {
	name := "Updated channel"
	enabled := false

	values, err := webhookChannelUpdateValues(models.WebhookChannel{}, WebhookChannelUpdates{
		Name:      &name,
		Enabled:   &enabled,
		UpdatedBy: "admin-1",
	})

	require.NoError(t, err)
	require.Equal(t, map[string]interface{}{
		"name":       name,
		"enabled":    enabled,
		"updated_by": "admin-1",
	}, values)
}

func TestMaskWebhookHeaderMap(t *testing.T) {
	masked := maskWebhookHeaderMap(map[string]interface{}{
		"Authorization":   "Bearer secret-token",
		"X-Webhook-Token": "header-secret",
		"X-Trace":         "trace-1",
	})

	require.Equal(t, "Be****en", masked["Authorization"])
	require.Equal(t, "he****et", masked["X-Webhook-Token"])
	require.Equal(t, "trace-1", masked["X-Trace"])
}

func TestSystemWebhookServiceTestChannelAcquiresSQLiteAdmissionAfterDispatch(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	t.Cleanup(func() { config.ConfigData = oldConfig })

	channel := models.WebhookChannel{ChannelID: "webhook-admission", Provider: models.WebhookProviderGeneric, Enabled: true}
	require.NoError(t, db.Create(&channel).Error)
	service := NewSystemWebhookService(db)
	dispatched := false
	service.dispatcher = webhookDispatchFunc(func(models.WebhookChannel, SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
		dispatched = true
		return SystemWebhookDispatchResult{Success: true, StatusCode: 200}, nil
	})

	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	_, err := service.TestChannel(channel.ChannelID, time.Now())
	require.ErrorIs(t, err, ErrSQLiteWriteAdmissionBusy)
	require.True(t, dispatched, "external dispatch must complete before SQLite persistence admission")

	var deliveryCount int64
	require.NoError(t, db.Model(&models.WebhookDelivery{}).Count(&deliveryCount).Error)
	require.Zero(t, deliveryCount)
	var stored models.WebhookChannel
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&stored).Error)
	require.Nil(t, stored.LastTestAt)
}

func TestSystemWebhookServiceChannelCRUDMasksSecrets(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	channel := &models.WebhookChannel{
		Name:        "Ops DingTalk",
		Provider:    models.WebhookProviderDingTalk,
		Enabled:     true,
		MinLevel:    models.WebhookLevelWarning,
		EventTypes:  `["payment.callback_failed"]`,
		ConfigJSON:  `{"webhook_url":"https://oapi.dingtalk.com/robot/send?access_token=secret-token","secret":"sign-secret"}`,
		Description: "ops group",
		CreatedBy:   "admin-1",
		UpdatedBy:   "admin-1",
	}

	require.NoError(t, service.CreateChannel(channel))
	require.NotEmpty(t, channel.ChannelID)

	list, err := service.ListChannels(SystemWebhookChannelFilters{Provider: models.WebhookProviderDingTalk}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), list.Total)
	require.Len(t, list.Items, 1)
	require.Equal(t, "Ops DingTalk", list.Items[0].Name)
	require.NotContains(t, list.Items[0].ConfigJSON, "secret-token")
	require.NotContains(t, list.Items[0].ConfigJSON, "sign-secret")
	require.Contains(t, list.Items[0].ConfigJSON, "****")

	stored, err := service.GetChannel(channel.ChannelID)
	require.NoError(t, err)
	require.NotContains(t, stored.ConfigJSON, "secret-token")
	require.NotContains(t, stored.ConfigJSON, "sign-secret")

	updated, err := service.UpdateChannel(channel.ChannelID, WebhookChannelUpdates{
		Name:       stringPtr("Ops DingTalk Updated"),
		ConfigJSON: `{"webhook_url":"https://****","secret":"si****et"}`,
		UpdatedBy:  "admin-2",
	})
	require.NoError(t, err)
	require.Equal(t, "Ops DingTalk Updated", updated.Name)
	require.NotContains(t, updated.ConfigJSON, "secret-token")

	var raw models.WebhookChannel
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&raw).Error)
	require.Contains(t, raw.ConfigJSON, "secret-token")
	require.Contains(t, raw.ConfigJSON, "sign-secret")
	require.Equal(t, "admin-2", raw.UpdatedBy)

	require.NoError(t, service.DeleteChannel(channel.ChannelID))
	_, err = service.GetChannel(channel.ChannelID)
	require.Error(t, err)
}

func TestSystemWebhookServiceMasksBarkURLWithVisibleOrigin(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	channel := &models.WebhookChannel{
		Name:       "Bark",
		Provider:   models.WebhookProviderBark,
		Enabled:    true,
		ConfigJSON: `{"bark_url":"https://api.day.app/uTLJsa0cT6vzhUUyGeEW"}`,
	}
	require.NoError(t, service.CreateChannel(channel))

	list, err := service.ListChannels(SystemWebhookChannelFilters{Provider: models.WebhookProviderBark}, 1, 20)
	require.NoError(t, err)
	require.Len(t, list.Items, 1)

	config := map[string]string{}
	require.NoError(t, json.Unmarshal([]byte(list.Items[0].ConfigJSON), &config))
	require.Equal(t, "https://api.day.app/********************", config["bark_url"])
	require.NotContains(t, list.Items[0].ConfigJSON, "uTLJsa0cT6vzhUUyGeEW")
}

func TestSystemWebhookServiceMasksGenericHeadersAndPreservesMaskedUpdates(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	channel := &models.WebhookChannel{
		Name:       "Generic",
		Provider:   models.WebhookProviderGeneric,
		Enabled:    true,
		ConfigJSON: `{"url":"https://example.test/webhook","headers_json":"{\"Authorization\":\"Bearer secret-token\",\"X-Api-Key\":\"api-secret\",\"X-Trace\":\"trace-1\"}","headers":{"X-Webhook-Token":"header-secret","X-Plain":"plain"}}`,
	}
	require.NoError(t, service.CreateChannel(channel))

	stored, err := service.GetChannel(channel.ChannelID)
	require.NoError(t, err)
	require.NotContains(t, stored.ConfigJSON, "secret-token")
	require.NotContains(t, stored.ConfigJSON, "api-secret")
	require.NotContains(t, stored.ConfigJSON, "header-secret")
	require.Contains(t, stored.ConfigJSON, "trace-1")
	require.Contains(t, stored.ConfigJSON, "plain")
	require.Contains(t, stored.ConfigJSON, "****")

	updated, err := service.UpdateChannel(channel.ChannelID, WebhookChannelUpdates{
		ConfigJSON: stored.ConfigJSON,
		UpdatedBy:  "admin-1",
	})
	require.NoError(t, err)
	require.NotContains(t, updated.ConfigJSON, "secret-token")

	maskedConfig := map[string]interface{}{}
	require.NoError(t, json.Unmarshal([]byte(stored.ConfigJSON), &maskedConfig))
	maskedConfig["headers_json"] = `{"Authorization":"Be****en","X-Api-Key":"ap****et","X-Trace":"trace-2"}`
	maskedConfig["headers"] = map[string]interface{}{"X-Webhook-Token": "he****et", "X-Plain": "plain-2"}
	incoming, err := json.Marshal(maskedConfig)
	require.NoError(t, err)
	_, err = service.UpdateChannel(channel.ChannelID, WebhookChannelUpdates{
		ConfigJSON: string(incoming),
		UpdatedBy:  "admin-2",
	})
	require.NoError(t, err)

	var raw models.WebhookChannel
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&raw).Error)
	require.Contains(t, raw.ConfigJSON, "secret-token")
	require.Contains(t, raw.ConfigJSON, "api-secret")
	require.Contains(t, raw.ConfigJSON, "header-secret")
	require.Contains(t, raw.ConfigJSON, "trace-2")
	require.Contains(t, raw.ConfigJSON, "plain-2")
}

func TestSystemWebhookServiceCreateChannelPreservesDisabledFlag(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	channel := &models.WebhookChannel{
		Name:       "Disabled",
		Provider:   models.WebhookProviderGeneric,
		Enabled:    false,
		ConfigJSON: `{"url":"https://example.test/webhook"}`,
	}
	require.NoError(t, service.CreateChannel(channel))

	var raw models.WebhookChannel
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&raw).Error)
	require.False(t, raw.Enabled)
}

func TestSystemWebhookServiceRejectsNonNotificationProviders(t *testing.T) {
	require.False(t, IsSupportedWebhookProvider("gogs"))
	require.False(t, IsSupportedWebhookProvider("packagist"))

	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	err := service.CreateChannel(&models.WebhookChannel{
		Name:       "Packagist",
		Provider:   "packagist",
		Enabled:    true,
		ConfigJSON: `{"url":"https://packagist.org/api/update-package"}`,
	})
	require.ErrorIs(t, err, ErrInvalidWebhookProvider)
}

func TestSystemWebhookServiceOrdersAndSortsChannels(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	now := time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.WebhookChannel{
		{ChannelID: "webhook-third", Name: "Third", Provider: models.WebhookProviderTelegram, SortOrder: 2, CreatedAt: now.Add(2 * time.Minute)},
		{ChannelID: "webhook-first", Name: "First", Provider: models.WebhookProviderBark, SortOrder: 0, CreatedAt: now},
		{ChannelID: "webhook-second", Name: "Second", Provider: models.WebhookProviderDiscord, SortOrder: 1, CreatedAt: now.Add(time.Minute)},
	}).Error)

	list, err := service.ListChannels(SystemWebhookChannelFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"webhook-first", "webhook-second", "webhook-third"}, []string{
		list.Items[0].ChannelID,
		list.Items[1].ChannelID,
		list.Items[2].ChannelID,
	})

	require.NoError(t, service.SortChannels([]WebhookChannelSortOrder{
		{ID: "webhook-third", SortOrder: 0},
		{ID: "webhook-first", SortOrder: 1},
		{ID: "webhook-second", SortOrder: 2},
	}))

	sorted, err := service.ListChannels(SystemWebhookChannelFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"webhook-third", "webhook-first", "webhook-second"}, []string{
		sorted.Items[0].ChannelID,
		sorted.Items[1].ChannelID,
		sorted.Items[2].ChannelID,
	})
}

func TestSystemWebhookServiceRejectsInvalidChannelSortRequestsAtomically(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	require.NoError(t, db.Create(&models.WebhookChannel{
		ChannelID: "webhook-sort-valid", SortOrder: 7,
	}).Error)

	tests := []struct {
		name   string
		orders []WebhookChannelSortOrder
	}{
		{name: "missing id", orders: []WebhookChannelSortOrder{{SortOrder: 0}}},
		{name: "negative sort order", orders: []WebhookChannelSortOrder{{ID: "webhook-sort-valid", SortOrder: -1}}},
		{name: "duplicate id", orders: []WebhookChannelSortOrder{
			{ID: "webhook-sort-valid", SortOrder: 0},
			{ID: "webhook-sort-valid", SortOrder: 1},
		}},
		{name: "unknown id", orders: []WebhookChannelSortOrder{
			{ID: "webhook-sort-valid", SortOrder: 0},
			{ID: "webhook-sort-missing", SortOrder: 1},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := service.SortChannels(tt.orders)
			if tt.name == "unknown id" {
				require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			} else {
				require.ErrorIs(t, err, ErrInvalidWebhookChannelSort)
			}

			var channel models.WebhookChannel
			require.NoError(t, db.Where("channel_id = ?", "webhook-sort-valid").First(&channel).Error)
			require.Equal(t, 7, channel.SortOrder)
		})
	}
}

func TestSystemWebhookServiceTestChannelRecordsDeliveryLog(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	channel := models.WebhookChannel{
		ChannelID:  "webhook-test-log",
		Name:       "Test Log",
		Provider:   models.WebhookProviderGeneric,
		Enabled:    true,
		Status:     models.WebhookChannelStatusActive,
		MinLevel:   models.WebhookLevelInfo,
		ConfigJSON: `{"url":"https://example.test/webhook"}`,
	}
	require.NoError(t, db.Create(&channel).Error)
	service.SetDispatcher(&stubWebhookDispatcher{
		results: []stubWebhookDispatchResult{
			{
				result: SystemWebhookDispatchResult{
					Success:             false,
					StatusCode:          404,
					RequestSummary:      "POST https://example.test/webhook",
					ResponseBodyExcerpt: `Post "https://example.test/dingtalk?sign=sign-secret&timestamp=1784275414104": invalid request`,
				},
				err: fmt.Errorf("%w: %w", ErrWebhookDispatchFailed, errors.New(`Post "https://example.test/dingtalk?sign=sign-secret&timestamp=1784275414104": resolve webhook target`)),
			},
		},
	})

	result, err := service.TestChannel(channel.ChannelID, time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC))
	require.ErrorIs(t, err, ErrWebhookDispatchFailed)
	require.Contains(t, result.ResponseBodyExcerpt, "https://example.test/****")
	require.NotContains(t, result.ResponseBodyExcerpt, "sign-secret")
	require.NotContains(t, result.ResponseBodyExcerpt, "1784275414104")

	var delivery models.WebhookDelivery
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&delivery).Error)
	require.Equal(t, "system.webhook_test", delivery.EventType)
	require.Equal(t, models.WebhookLevelInfo, delivery.Level)
	require.Equal(t, models.WebhookDeliveryStatusFailed, delivery.Status)
	require.Equal(t, 1, delivery.Attempts)
	require.Equal(t, 404, delivery.ResponseStatus)
	require.Equal(t, "POST https://example.test/webhook", delivery.RequestSummary)
	require.Contains(t, delivery.ResponseBodyExcerpt, "https://example.test/****")
	require.NotContains(t, delivery.ResponseBodyExcerpt, "sign-secret")
	require.NotContains(t, delivery.ResponseBodyExcerpt, "1784275414104")
	require.Equal(t, "渠道地址不存在，请检查 Webhook 地址或 API 路径。", delivery.ErrorMessage)
}

func TestSystemWebhookServiceTestChannelStoresErrorWhenDispatchReturnsFailedResult(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	channel := models.WebhookChannel{
		ChannelID:  "webhook-test-failed-result",
		Name:       "Failed Result",
		Provider:   models.WebhookProviderGeneric,
		Enabled:    true,
		Status:     models.WebhookChannelStatusActive,
		MinLevel:   models.WebhookLevelInfo,
		ConfigJSON: `{"url":"https://example.test/webhook"}`,
	}
	require.NoError(t, db.Create(&channel).Error)
	service.SetDispatcher(&stubWebhookDispatcher{results: []stubWebhookDispatchResult{{
		result: SystemWebhookDispatchResult{Success: false, StatusCode: 500},
	}}})

	_, err := service.TestChannel(channel.ChannelID, time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC))
	require.Error(t, err)

	var stored models.WebhookChannel
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&stored).Error)
	require.Equal(t, "渠道服务暂时异常，请稍后重试。", stored.LastError)
}

func TestSystemWebhookServiceDeliveryLogs(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	channel := &models.WebhookChannel{
		ChannelID:  "webhook-channel-logs",
		Name:       "Generic",
		Provider:   models.WebhookProviderGeneric,
		Enabled:    true,
		MinLevel:   models.WebhookLevelInfo,
		ConfigJSON: `{"url":"https://example.test/webhook"}`,
	}
	require.NoError(t, db.Create(channel).Error)

	now := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.WebhookDelivery{
		{DeliveryID: "delivery-new", ChannelID: channel.ChannelID, EventType: "payment.failed", Level: models.WebhookLevelCritical, Status: models.WebhookDeliveryStatusSuccess, Attempts: 1, SentAt: &now, CreatedAt: now.Add(time.Hour), RequestSummary: "POST https://api.day.app/device-key"},
		{DeliveryID: "delivery-old", ChannelID: channel.ChannelID, EventType: "system.slow_query", Level: models.WebhookLevelWarning, Status: models.WebhookDeliveryStatusFailed, Attempts: 3, ErrorMessage: "timeout", CreatedAt: now},
		{DeliveryID: "delivery-other", ChannelID: "other-channel", EventType: "payment.failed", Level: models.WebhookLevelCritical, Status: models.WebhookDeliveryStatusSuccess, Attempts: 1, CreatedAt: now.Add(2 * time.Hour)},
	}).Error)

	result, err := service.ListDeliveries(SystemWebhookDeliveryFilters{
		ChannelID: channel.ChannelID,
		Status:    models.WebhookDeliveryStatusFailed,
	}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "delivery-old", result.Items[0].DeliveryID)
	require.Equal(t, "连接渠道超时，请检查网络或代理配置。", result.Items[0].ErrorMessage)

	all, err := service.ListDeliveries(SystemWebhookDeliveryFilters{ChannelID: channel.ChannelID}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), all.Total)
	require.Len(t, all.Items, 2)
	require.Equal(t, "delivery-new", all.Items[0].DeliveryID)
	require.Equal(t, "POST https://api.day.app/****", all.Items[0].RequestSummary)
	require.NotContains(t, all.Items[0].RequestSummary, "device-key")
	require.Equal(t, "delivery-old", all.Items[1].DeliveryID)
}

func stringPtr(value string) *string {
	return &value
}
