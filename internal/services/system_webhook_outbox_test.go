/******************************************************************************
 *  File: internal/services/system_webhook_outbox_test.go
 *  Description: Unit tests for system_webhook_outbox module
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
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

type stubWebhookDispatcher struct {
	results []stubWebhookDispatchResult
	events  []SystemWebhookEvent
}

type stubWebhookDispatchResult struct {
	result SystemWebhookDispatchResult
	err    error
}

func (s *stubWebhookDispatcher) Dispatch(channel models.WebhookChannel, event SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
	s.events = append(s.events, event)
	if len(s.results) == 0 {
		return SystemWebhookDispatchResult{Success: true, StatusCode: 200}, nil
	}
	next := s.results[0]
	s.results = s.results[1:]
	return next.result, next.err
}

func TestSystemWebhookDeliverySchedulerProcessesPendingDeliveries(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	stub := &stubWebhookDispatcher{}
	service.SetDispatcher(stub)

	channel := models.WebhookChannel{
		ChannelID:  "webhook-scheduler",
		Name:       "Scheduler",
		Provider:   models.WebhookProviderGeneric,
		Enabled:    true,
		Status:     models.WebhookChannelStatusActive,
		MinLevel:   models.WebhookLevelInfo,
		ConfigJSON: `{"url":"https://example.test"}`,
	}
	require.NoError(t, db.Create(&channel).Error)
	_, err := service.EnqueueEvent(SystemWebhookEvent{
		Type:    "system.scheduler_panic",
		Level:   models.WebhookLevelCritical,
		Title:   "Scheduler Panic",
		Message: "scheduler panicked",
	})
	require.NoError(t, err)

	scheduler := NewSystemWebhookDeliveryScheduler(service, time.Millisecond)
	scheduler.Start()
	t.Cleanup(scheduler.Stop)

	require.Eventually(t, func() bool {
		var delivery models.WebhookDelivery
		require.NoError(t, db.First(&delivery, "channel_id = ?", channel.ChannelID).Error)
		return delivery.Status == models.WebhookDeliveryStatusSuccess && delivery.Attempts == 1
	}, time.Second, 10*time.Millisecond)
}

func TestSystemWebhookServiceEnqueueEventFiltersChannels(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	channels := []models.WebhookChannel{
		{ChannelID: "webhook-match", Name: "Match", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelWarning, EventTypes: `["payment.failed"]`, ConfigJSON: `{}`},
		{ChannelID: "webhook-low-level", Name: "Low", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelCritical, EventTypes: `["payment.failed"]`, ConfigJSON: `{}`},
		{ChannelID: "webhook-disabled", Name: "Disabled", Provider: models.WebhookProviderGeneric, Enabled: false, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelWarning, EventTypes: `["payment.failed"]`, ConfigJSON: `{}`},
		{ChannelID: "webhook-inactive", Name: "Inactive", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusInactive, MinLevel: models.WebhookLevelWarning, EventTypes: `["payment.failed"]`, ConfigJSON: `{}`},
		{ChannelID: "webhook-event-mismatch", Name: "Mismatch", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelWarning, EventTypes: `["order.paid"]`, ConfigJSON: `{}`},
	}
	require.NoError(t, db.Create(&channels).Error)

	deliveries, err := service.EnqueueEvent(SystemWebhookEvent{
		Type:    "payment.failed",
		Level:   models.WebhookLevelWarning,
		Title:   "Payment Failed",
		Message: "payment callback failed",
		Fields:  map[string]string{"order_no": "ORD-1"},
		Source:  "test",
	})

	require.NoError(t, err)
	require.Len(t, deliveries, 1)
	require.Equal(t, "webhook-match", deliveries[0].ChannelID)
	require.Equal(t, models.WebhookDeliveryStatusPending, deliveries[0].Status)
	require.Contains(t, deliveries[0].PayloadJSON, "Payment Failed")

	var total int64
	require.NoError(t, db.Model(&models.WebhookDelivery{}).Count(&total).Error)
	require.Equal(t, int64(1), total)
}

func TestSystemWebhookServicePublishesVersionedBusinessEvent(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	channel := models.WebhookChannel{ChannelID: "webhook-business", Name: "Business", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelInfo, EventTypes: `["user.registered"]`, ConfigJSON: `{"url":"https://example.test"}`}
	require.NoError(t, db.Create(&channel).Error)

	err := service.PublishBusinessEvent(NewSystemWebhookBusinessEvent(SystemWebhookEventUserRegistered, "user-001", "用户注册成功", "新用户注册已完成", map[string]string{"app_id": "app-001", "user_id": "user-001", "username": "alice"}))
	require.NoError(t, err)

	var delivery models.WebhookDelivery
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&delivery).Error)
	var event SystemWebhookEvent
	require.NoError(t, json.Unmarshal([]byte(delivery.PayloadJSON), &event))
	require.Equal(t, SystemWebhookBusinessEventVersion, event.Version)
	require.Equal(t, SystemWebhookEventUserRegistered, event.Type)
	require.Equal(t, "user-001", event.Subject)
	require.Equal(t, "app-001", event.Data["app_id"])
	require.Empty(t, event.Data["email"])
}

func TestPublishShopOrderEventContainsOnlyOperationalIdentifiers(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	channel := models.WebhookChannel{ChannelID: "webhook-shop-order", Name: "Shop Order", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelInfo, EventTypes: `["order.delivered"]`, ConfigJSON: `{"url":"https://example.test"}`}
	require.NoError(t, db.Create(&channel).Error)

	order := &models.Order{OrderID: "shop-order-001", AppID: "shop-app-001", OrderNo: "ORD-SENSITIVE", UserID: "guest@example.test", Remark: "SHOP-CARD-SECRET"}
	require.NoError(t, PublishShopOrderEvent(db, SystemWebhookEventShopDelivered, order, models.OrderStatusDelivered))

	var delivery models.WebhookDelivery
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&delivery).Error)
	var event SystemWebhookEvent
	require.NoError(t, json.Unmarshal([]byte(delivery.PayloadJSON), &event))
	require.Equal(t, SystemWebhookEventShopDelivered, event.Type)
	require.Equal(t, "shop-order:shop-order-001", event.Subject)
	require.Equal(t, map[string]string{"app_id": "shop-app-001", "order_id": "shop-order-001", "order_status": models.OrderStatusDelivered}, event.Data)
	require.Equal(t, event.Data, event.Fields)
	require.NotContains(t, delivery.PayloadJSON, order.OrderNo)
	require.NotContains(t, delivery.PayloadJSON, order.UserID)
	require.NotContains(t, delivery.PayloadJSON, order.Remark)
}

func TestPublishShopOrderEventRejectsUnconstructableEvent(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)

	require.ErrorIs(t, PublishShopOrderEvent(nil, SystemWebhookEventShopDelivered, &models.Order{AppID: "app", OrderID: "order"}, models.OrderStatusDelivered), ErrInvalidShopOrderEvent)
	require.ErrorIs(t, PublishShopOrderEvent(db, SystemWebhookEventShopDelivered, nil, models.OrderStatusDelivered), ErrInvalidShopOrderEvent)
	require.ErrorIs(t, PublishShopOrderEvent(db, SystemWebhookEventShopDelivered, &models.Order{AppID: "app"}, models.OrderStatusDelivered), ErrInvalidShopOrderEvent)
}

func TestSystemWebhookServiceReplayFailedDeliveryCreatesPendingCopy(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)

	original := models.WebhookDelivery{
		DeliveryID:          "delivery-replay-original",
		ChannelID:           "webhook-replay",
		EventType:           "payment.callback_failed",
		Level:               models.WebhookLevelCritical,
		Status:              models.WebhookDeliveryStatusFailed,
		PayloadJSON:         `{"event_type":"payment.callback_failed","message":"retry me"}`,
		Attempts:            MaxWebhookDeliveryAttempts,
		RequestSummary:      "POST https://example.test/webhook",
		ResponseStatus:      500,
		ResponseBodyExcerpt: "upstream failure",
		ErrorMessage:        "delivery failed",
	}
	require.NoError(t, db.Create(&original).Error)

	replayed, err := service.ReplayDelivery(original.DeliveryID)
	require.NoError(t, err)
	require.NotEqual(t, original.DeliveryID, replayed.DeliveryID)
	require.Equal(t, original.ChannelID, replayed.ChannelID)
	require.Equal(t, original.EventType, replayed.EventType)
	require.Equal(t, original.Level, replayed.Level)
	require.Equal(t, original.PayloadJSON, replayed.PayloadJSON)
	require.Equal(t, models.WebhookDeliveryStatusPending, replayed.Status)
	require.Zero(t, replayed.Attempts)
	require.Empty(t, replayed.RequestSummary)
	require.Zero(t, replayed.ResponseStatus)
	require.Empty(t, replayed.ResponseBodyExcerpt)
	require.Empty(t, replayed.ErrorMessage)
	require.Nil(t, replayed.NextRetryAt)
	require.Nil(t, replayed.SentAt)

	var storedOriginal models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", original.DeliveryID).First(&storedOriginal).Error)
	require.Equal(t, models.WebhookDeliveryStatusFailed, storedOriginal.Status)
	require.Equal(t, MaxWebhookDeliveryAttempts, storedOriginal.Attempts)
}

func TestSystemWebhookServiceReplayDeliveryRejectsNonFailedDelivery(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	delivery := models.WebhookDelivery{
		DeliveryID:  "delivery-replay-pending",
		ChannelID:   "webhook-replay",
		EventType:   "payment.callback_failed",
		Level:       models.WebhookLevelCritical,
		Status:      models.WebhookDeliveryStatusPending,
		PayloadJSON: `{"event_type":"payment.callback_failed"}`,
	}
	require.NoError(t, db.Create(&delivery).Error)

	_, err := service.ReplayDelivery(delivery.DeliveryID)
	require.ErrorIs(t, err, ErrWebhookDeliveryNotReplayable)

	var total int64
	require.NoError(t, db.Model(&models.WebhookDelivery{}).Count(&total).Error)
	require.Equal(t, int64(1), total)
}

func TestSystemWebhookServiceProcessPendingDeliveriesUpdatesResults(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	stub := &stubWebhookDispatcher{
		results: []stubWebhookDispatchResult{
			{
				result: SystemWebhookDispatchResult{Success: true, StatusCode: 202, RequestSummary: "POST https://example.test/success", ResponseBodyExcerpt: "accepted"},
			},
			{
				result: SystemWebhookDispatchResult{Success: false, StatusCode: 500, RequestSummary: "POST https://example.test/fail", ResponseBodyExcerpt: "failed"},
				err:    ErrWebhookDispatchFailed,
			},
		},
	}
	service := NewSystemWebhookService(db)
	service.SetDispatcher(stub)

	channel := models.WebhookChannel{ChannelID: "webhook-process", Name: "Process", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelInfo, ConfigJSON: `{"url":"https://example.test"}`}
	require.NoError(t, db.Create(&channel).Error)

	success := models.WebhookDelivery{DeliveryID: "delivery-success", ChannelID: channel.ChannelID, EventType: "system.ok", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusPending, PayloadJSON: `{"event_type":"system.ok","level":"info","title":"OK","message":"done"}`, CreatedAt: now}
	failure := models.WebhookDelivery{DeliveryID: "delivery-failure", ChannelID: channel.ChannelID, EventType: "system.fail", Level: models.WebhookLevelCritical, Status: models.WebhookDeliveryStatusPending, PayloadJSON: `{"event_type":"system.fail","level":"critical","title":"Fail","message":"failed"}`, CreatedAt: now.Add(time.Second)}
	require.NoError(t, db.Create(&[]models.WebhookDelivery{success, failure}).Error)

	results, err := service.ProcessPendingDeliveries(10)
	require.NoError(t, err)
	require.Len(t, results, 2)
	require.Len(t, stub.events, 2)

	var storedSuccess models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", success.DeliveryID).First(&storedSuccess).Error)
	require.Equal(t, models.WebhookDeliveryStatusSuccess, storedSuccess.Status)
	require.Equal(t, 1, storedSuccess.Attempts)
	require.Equal(t, 202, storedSuccess.ResponseStatus)
	require.Equal(t, "accepted", storedSuccess.ResponseBodyExcerpt)
	require.NotNil(t, storedSuccess.SentAt)
	require.Nil(t, storedSuccess.NextRetryAt)

	var storedFailure models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", failure.DeliveryID).First(&storedFailure).Error)
	require.Equal(t, models.WebhookDeliveryStatusRetrying, storedFailure.Status)
	require.Equal(t, 1, storedFailure.Attempts)
	require.Equal(t, 500, storedFailure.ResponseStatus)
	require.Equal(t, "failed", storedFailure.ResponseBodyExcerpt)
	require.NotNil(t, storedFailure.NextRetryAt)
	require.Equal(t, "渠道服务暂时异常，请稍后重试。", storedFailure.ErrorMessage)
}

func TestSystemWebhookServiceClaimableDeliveriesPreservesGlobalCreatedOrder(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	expiredAt := now.Add(-time.Minute)
	retryAt := now.Add(-time.Minute)
	deliveries := []models.WebhookDelivery{
		{DeliveryID: "pending-latest", Status: models.WebhookDeliveryStatusPending, CreatedAt: now.Add(-time.Minute)},
		{DeliveryID: "retry-earliest", Status: models.WebhookDeliveryStatusRetrying, NextRetryAt: &retryAt, CreatedAt: now.Add(-3 * time.Minute)},
		{DeliveryID: "processing-middle", Status: models.WebhookDeliveryStatusProcessing, ClaimExpiresAt: &expiredAt, CreatedAt: now.Add(-2 * time.Minute)},
	}
	require.NoError(t, db.Create(&deliveries).Error)

	claimed, err := service.claimableDeliveries(now, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"retry-earliest", "processing-middle"}, []string{claimed[0].DeliveryID, claimed[1].DeliveryID})
}

func TestSystemWebhookServiceDeleteChannelFinalizesActiveDeliveries(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	now := time.Now()
	retryAt := now.Add(time.Minute)
	claimExpiresAt := now.Add(SystemWebhookDeliveryClaimTTL)
	channel := models.WebhookChannel{ChannelID: "webhook-delete", Name: "Delete", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelInfo, ConfigJSON: `{"url":"https://example.test"}`}
	require.NoError(t, db.Create(&channel).Error)

	deliveries := []models.WebhookDelivery{
		{DeliveryID: "delivery-delete-pending", ChannelID: channel.ChannelID, EventType: "system.pending", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusPending, PayloadJSON: `{"event_type":"system.pending"}`},
		{DeliveryID: "delivery-delete-retrying", ChannelID: channel.ChannelID, EventType: "system.retrying", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusRetrying, PayloadJSON: `{"event_type":"system.retrying"}`, NextRetryAt: &retryAt},
		{DeliveryID: "delivery-delete-processing", ChannelID: channel.ChannelID, EventType: "system.processing", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusProcessing, PayloadJSON: `{"event_type":"system.processing"}`, ClaimToken: "active-worker", ClaimedAt: &now, ClaimExpiresAt: &claimExpiresAt},
		{DeliveryID: "delivery-delete-success", ChannelID: channel.ChannelID, EventType: "system.success", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusSuccess, PayloadJSON: `{"event_type":"system.success"}`, SentAt: &now, ErrorMessage: "prior success"},
		{DeliveryID: "delivery-delete-failed", ChannelID: channel.ChannelID, EventType: "system.failed", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusFailed, PayloadJSON: `{"event_type":"system.failed"}`, ErrorMessage: "prior failure"},
	}
	require.NoError(t, db.Create(&deliveries).Error)

	require.NoError(t, service.DeleteChannel(channel.ChannelID))

	for _, deliveryID := range []string{"delivery-delete-pending", "delivery-delete-retrying", "delivery-delete-processing"} {
		var stored models.WebhookDelivery
		require.NoError(t, db.Where("delivery_id = ?", deliveryID).First(&stored).Error)
		require.Equal(t, models.WebhookDeliveryStatusFailed, stored.Status)
		require.Equal(t, "Webhook channel deleted", stored.ErrorMessage)
		require.Nil(t, stored.NextRetryAt)
		require.Empty(t, stored.ClaimToken)
		require.Nil(t, stored.ClaimedAt)
		require.Nil(t, stored.ClaimExpiresAt)
	}

	var success models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", "delivery-delete-success").First(&success).Error)
	require.Equal(t, models.WebhookDeliveryStatusSuccess, success.Status)
	require.Equal(t, "prior success", success.ErrorMessage)

	var failed models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", "delivery-delete-failed").First(&failed).Error)
	require.Equal(t, models.WebhookDeliveryStatusFailed, failed.Status)
	require.Equal(t, "prior failure", failed.ErrorMessage)
}

func TestSystemWebhookServiceProcessDeliveryFinalizesClaimWhenChannelDeleted(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	dispatcher := &stubWebhookDispatcher{}
	service.SetDispatcher(dispatcher)
	now := time.Now()
	claimExpiresAt := now.Add(SystemWebhookDeliveryClaimTTL)
	channel := models.WebhookChannel{ChannelID: "webhook-deleted-while-claimed", Name: "Deleted While Claimed", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelInfo, ConfigJSON: `{"url":"https://example.test"}`}
	delivery := models.WebhookDelivery{DeliveryID: "delivery-deleted-while-claimed", ChannelID: channel.ChannelID, EventType: "system.claimed", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusProcessing, PayloadJSON: `{"event_type":"system.claimed"}`, ClaimToken: "claimed-worker", ClaimedAt: &now, ClaimExpiresAt: &claimExpiresAt}
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, db.Create(&delivery).Error)
	require.NoError(t, db.Delete(&channel).Error)

	processed, err := service.processDelivery(context.Background(), delivery, now)
	require.NoError(t, err)
	require.Equal(t, models.WebhookDeliveryStatusFailed, processed.Status)
	require.Empty(t, dispatcher.events)

	var stored models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", delivery.DeliveryID).First(&stored).Error)
	require.Equal(t, models.WebhookDeliveryStatusFailed, stored.Status)
	require.Equal(t, "Webhook channel deleted", stored.ErrorMessage)
	require.Nil(t, stored.NextRetryAt)
	require.Empty(t, stored.ClaimToken)
	require.Nil(t, stored.ClaimedAt)
	require.Nil(t, stored.ClaimExpiresAt)
}

func TestSystemWebhookServiceProcessPendingDeliveriesMarksFailedAfterMaxAttempts(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	stub := &stubWebhookDispatcher{
		results: []stubWebhookDispatchResult{
			{
				result: SystemWebhookDispatchResult{Success: false, StatusCode: 500},
				err:    errors.New("still failing"),
			},
		},
	}
	service := NewSystemWebhookService(db)
	service.SetDispatcher(stub)

	channel := models.WebhookChannel{ChannelID: "webhook-max", Name: "Max", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelInfo, ConfigJSON: `{"url":"https://example.test"}`}
	require.NoError(t, db.Create(&channel).Error)
	delivery := models.WebhookDelivery{DeliveryID: "delivery-max", ChannelID: channel.ChannelID, EventType: "system.fail", Level: models.WebhookLevelCritical, Status: models.WebhookDeliveryStatusPending, Attempts: MaxWebhookDeliveryAttempts - 1, PayloadJSON: `{"event_type":"system.fail","level":"critical","title":"Fail","message":"failed"}`}
	require.NoError(t, db.Create(&delivery).Error)

	_, err := service.ProcessPendingDeliveries(10)
	require.NoError(t, err)

	var stored models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", delivery.DeliveryID).First(&stored).Error)
	require.Equal(t, models.WebhookDeliveryStatusFailed, stored.Status)
	require.Equal(t, MaxWebhookDeliveryAttempts, stored.Attempts)
	require.Nil(t, stored.NextRetryAt)
	require.Equal(t, "渠道服务暂时异常，请稍后重试。", stored.ErrorMessage)
}

func TestSystemWebhookServiceProcessPendingDeliveriesUsesChannelRetryLimit(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	service.SetDispatcher(&stubWebhookDispatcher{results: []stubWebhookDispatchResult{{
		result: SystemWebhookDispatchResult{Success: false, StatusCode: 500},
		err:    errors.New("still failing"),
	}}})

	channel := models.WebhookChannel{
		ChannelID:            "webhook-retry-limit",
		Name:                 "Retry Limit",
		Provider:             models.WebhookProviderGeneric,
		Enabled:              true,
		Status:               models.WebhookChannelStatusActive,
		MinLevel:             models.WebhookLevelInfo,
		ConfigJSON:           `{"url":"https://example.test"}`,
		MaxRetries:           2,
		RetryStrategy:        "fixed",
		RetryIntervalSeconds: 5,
	}
	require.NoError(t, db.Create(&channel).Error)
	delivery := models.WebhookDelivery{
		DeliveryID:  "delivery-retry-limit",
		ChannelID:   channel.ChannelID,
		EventType:   "system.fail",
		Level:       models.WebhookLevelCritical,
		Status:      models.WebhookDeliveryStatusPending,
		Attempts:    1,
		PayloadJSON: `{"event_type":"system.fail","level":"critical","title":"Fail","message":"failed"}`,
	}
	require.NoError(t, db.Create(&delivery).Error)

	_, err := service.ProcessPendingDeliveries(10)
	require.NoError(t, err)

	var stored models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", delivery.DeliveryID).First(&stored).Error)
	require.Equal(t, models.WebhookDeliveryStatusFailed, stored.Status)
	require.Equal(t, 2, stored.Attempts)
}

func TestSystemWebhookServiceClaimsDeliveryOnceAcrossInstances(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	channel := models.WebhookChannel{ChannelID: "webhook-claim", Name: "Claim", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelInfo, ConfigJSON: `{"url":"https://example.test"}`}
	require.NoError(t, db.Create(&channel).Error)
	delivery := models.WebhookDelivery{DeliveryID: "delivery-claim", ChannelID: channel.ChannelID, EventType: "system.claim", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusPending, PayloadJSON: `{"event_type":"system.claim","level":"info","title":"Claim","message":"claimed"}`}
	require.NoError(t, db.Create(&delivery).Error)

	firstDispatcher := &stubWebhookDispatcher{}
	secondDispatcher := &stubWebhookDispatcher{}
	firstService := NewSystemWebhookService(db)
	firstService.SetDispatcher(firstDispatcher)
	secondService := NewSystemWebhookService(db)
	secondService.SetDispatcher(secondDispatcher)

	start := make(chan struct{})
	errs := make(chan error, 2)
	go func() {
		<-start
		_, err := firstService.ProcessPendingDeliveries(1)
		errs <- err
	}()
	go func() {
		<-start
		_, err := secondService.ProcessPendingDeliveries(1)
		errs <- err
	}()
	close(start)
	require.NoError(t, <-errs)
	require.NoError(t, <-errs)

	require.Equal(t, 1, len(firstDispatcher.events)+len(secondDispatcher.events))
	var stored models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", delivery.DeliveryID).First(&stored).Error)
	require.Equal(t, models.WebhookDeliveryStatusSuccess, stored.Status)
	require.Empty(t, stored.ClaimToken)
	require.Nil(t, stored.ClaimedAt)
	require.Nil(t, stored.ClaimExpiresAt)
}

func TestSystemWebhookServiceReclaimsExpiredDeliveryLease(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	service := NewSystemWebhookService(db)
	dispatcher := &stubWebhookDispatcher{}
	service.SetDispatcher(dispatcher)

	channel := models.WebhookChannel{ChannelID: "webhook-reclaim", Name: "Reclaim", Provider: models.WebhookProviderGeneric, Enabled: true, Status: models.WebhookChannelStatusActive, MinLevel: models.WebhookLevelInfo, ConfigJSON: `{"url":"https://example.test"}`}
	require.NoError(t, db.Create(&channel).Error)
	expiredAt := time.Now().Add(-time.Minute)
	delivery := models.WebhookDelivery{DeliveryID: "delivery-reclaim", ChannelID: channel.ChannelID, EventType: "system.reclaim", Level: models.WebhookLevelInfo, Status: models.WebhookDeliveryStatusProcessing, PayloadJSON: `{"event_type":"system.reclaim","level":"info","title":"Reclaim","message":"reclaimed"}`, ClaimToken: "expired-worker", ClaimedAt: &expiredAt, ClaimExpiresAt: &expiredAt}
	require.NoError(t, db.Create(&delivery).Error)

	processed, err := service.ProcessPendingDeliveries(1)
	require.NoError(t, err)
	require.Len(t, processed, 1)
	require.Len(t, dispatcher.events, 1)

	var stored models.WebhookDelivery
	require.NoError(t, db.Where("delivery_id = ?", delivery.DeliveryID).First(&stored).Error)
	require.Equal(t, models.WebhookDeliveryStatusSuccess, stored.Status)
	require.Empty(t, stored.ClaimToken)
}

func TestWebhookRetryDelayUsesChannelPolicy(t *testing.T) {
	channel := models.WebhookChannel{}
	require.Equal(t, time.Minute, webhookRetryDelay(channel, 1))
	require.Equal(t, 4*time.Minute, webhookRetryDelay(channel, 2))

	channel.RetryIntervalSeconds = 5
	channel.RetryStrategy = "fixed"
	require.Equal(t, 5*time.Second, webhookRetryDelay(channel, 3))

	channel.RetryStrategy = "exponential"
	require.Equal(t, 20*time.Second, webhookRetryDelay(channel, 3))

	channel.MaxRetryDelaySeconds = 12
	require.Equal(t, 12*time.Second, webhookRetryDelay(channel, 3))
}

func TestWebhookRetryDelayCapsBeforeDurationOverflow(t *testing.T) {
	channel := models.WebhookChannel{
		RetryStrategy:        "exponential",
		RetryIntervalSeconds: 24 * 60 * 60,
		MaxRetryDelaySeconds: 7 * 24 * 60 * 60,
	}
	require.Equal(t, 7*24*time.Hour, webhookRetryDelay(channel, 20))

	channel.MaxRetryDelaySeconds = 0
	delay := webhookRetryDelay(channel, 20)
	require.Greater(t, delay, time.Duration(0))
}
