/******************************************************************************
 *  File: internal/services/shop_notification_operations_test.go
 *  Description: Unit tests for shop_notification_operations module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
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
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopNotificationOperationsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Order{}, &models.ShopNotificationDelivery{}, &models.ShopNotificationDeliverySequence{}))
	return db
}

func TestShopNotificationResendCreatesFreshGenerationAndRejectsRecovery(t *testing.T) {
	db := setupShopNotificationOperationsDB(t)
	now := time.Now().UTC()
	order := &models.Order{OrderID: "notification-order", OrderNo: "ORD-NOTIFICATION", AppID: "notification-app", Status: models.OrderStatusDelivered, Source: "shop", ShopContractVersion: 1}
	require.NoError(t, db.Create(&models.App{AppID: order.AppID, UserID: "owner", LifecycleState: "active"}).Error)
	require.NoError(t, db.Create(order).Error)
	service := NewShopNotificationDeliveryService(db)
	original, err := service.Ensure(context.Background(), ShopNotificationDeliveryInput{
		AppID: order.AppID, OrderID: order.OrderID, EventType: ShopDeliveryNotificationEvent,
		GenerationID: "fulfillment:" + order.OrderID, TemplateID: ShopDeliveryNotificationTemplate,
	})
	require.NoError(t, err)

	resent, err := service.Resend(context.Background(), order.AppID, order.OrderID, ShopDeliveryNotificationEvent, now)
	require.NoError(t, err)
	require.NotEqual(t, original.GenerationID, resent.GenerationID)
	require.NotEqual(t, original.MessageID, resent.MessageID)
	require.Equal(t, int64(1), original.GenerationSequence)
	require.Equal(t, int64(2), resent.GenerationSequence)
	require.Equal(t, models.ShopNotificationDeliveryStatusPending, resent.Status)

	_, err = service.Resend(context.Background(), order.AppID, order.OrderID, ShopRecoveryNotificationEvent, now)
	require.ErrorIs(t, err, ErrShopNotificationResendForbidden)
}

func TestShopNotificationRetryKeepsGenerationAndMessageID(t *testing.T) {
	db := setupShopNotificationOperationsDB(t)
	service := NewShopNotificationDeliveryService(db)
	require.NoError(t, db.Create(&models.App{AppID: "notification-app", UserID: "owner", LifecycleState: "active"}).Error)
	delivery, err := service.Ensure(context.Background(), ShopNotificationDeliveryInput{
		AppID: "notification-app", OrderID: "notification-order", EventType: ShopDeliveryNotificationEvent,
		GenerationID: "fulfillment:notification-order", TemplateID: ShopDeliveryNotificationTemplate,
	})
	require.NoError(t, err)
	originalMessageID := delivery.MessageID
	now := time.Now().UTC().Truncate(time.Second)
	processed, err := service.ProcessNextByEvent(context.Background(), now, ShopDeliveryNotificationEvent, func(context.Context, *models.ShopNotificationDelivery) error {
		return errors.New("smtp unavailable")
	})
	require.NoError(t, err)
	require.True(t, processed)
	var failed models.ShopNotificationDelivery
	require.NoError(t, db.Where("delivery_id = ?", delivery.DeliveryID).First(&failed).Error)
	require.Equal(t, models.ShopNotificationDeliveryStatusFailed, failed.Status)
	require.Equal(t, originalMessageID, failed.MessageID)
	require.NotNil(t, failed.NextAttemptAt)

	processed, err = service.ProcessNextByEvent(context.Background(), failed.NextAttemptAt.UTC(), ShopDeliveryNotificationEvent, func(_ context.Context, retry *models.ShopNotificationDelivery) error {
		require.Equal(t, delivery.GenerationID, retry.GenerationID)
		require.Equal(t, originalMessageID, retry.MessageID)
		return nil
	})
	require.NoError(t, err)
	require.True(t, processed)
	var sent models.ShopNotificationDelivery
	require.NoError(t, db.Where("delivery_id = ?", delivery.DeliveryID).First(&sent).Error)
	require.Equal(t, models.ShopNotificationDeliveryStatusSent, sent.Status)
	require.Equal(t, originalMessageID, sent.MessageID)
}

func TestShopOrderNotificationTemplateContainsNoCredentialsOrCardCode(t *testing.T) {
	shopKey := "store-entry"
	order := &models.Order{OrderID: "template-order", OrderNo: "ORD-TEMPLATE", ProductName: "月卡", Status: models.OrderStatusDelivered}
	subject, body, ok := shopOrderNotificationMessage(ShopDeliveryNotificationEvent, order, &models.App{AppID: "template-app", Name: "Template App", ShopKey: &shopKey})
	require.True(t, ok)
	require.Contains(t, subject, "发货")
	require.Contains(t, body, "ORD-TEMPLATE")
	require.Contains(t, body, "/shop/store-entry")
	for _, secret := range []string{"CARD-SECRET", "QueryPass123", "123456", "buyer@example.test"} {
		require.False(t, strings.Contains(body, secret))
	}
}
