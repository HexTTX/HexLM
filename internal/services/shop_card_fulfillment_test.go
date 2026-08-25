/******************************************************************************
 *  File: internal/services/shop_card_fulfillment_test.go
 *  Description: Unit tests for shop_card_fulfillment module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopCardFulfillmentDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.Order{}, &models.Card{}, &models.OrderFulfillment{},
		&models.ShopNotificationDelivery{}, &models.ShopNotificationDeliverySequence{}, &models.OrderAuditLog{},
		&models.WebhookChannel{}, &models.WebhookDelivery{},
	))
	require.NoError(t, db.Exec("ALTER TABLE cards ADD COLUMN bound_at datetime").Error)
	return db
}

func TestShopCardFulfillmentIssuesOneCardAndIsIdempotent(t *testing.T) {
	db := setupShopCardFulfillmentDB(t)
	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.App{AppID: "shop-fulfillment-app", UserID: "owner", LifecycleState: "active", MarketAutoDeliver: true}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "shop-fulfillment-order", OrderNo: "ORD-SHOP-FULFILLMENT", AppID: "shop-fulfillment-app", ProductType: models.ProductTypeTime,
		ProductName: "Month", CardUsageType: models.CardUsageLogin, TimeValue: 43200, Status: models.OrderStatusPaid, Source: "shop", ShopContractVersion: 1,
	}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{FulfillmentID: "fulfillment-1", AppID: "shop-fulfillment-app", OrderID: "shop-fulfillment-order", OrderNo: "ORD-SHOP-FULFILLMENT", Status: models.OrderFulfillmentStatusPending, LifecycleFence: 0}).Error)

	service := NewShopCardFulfillmentService(db)
	processed, err := service.ProcessDueTasks(context.Background(), now, 10)
	require.NoError(t, err)
	require.Equal(t, 1, processed)
	processed, err = service.ProcessDueTasks(context.Background(), now, 10)
	require.NoError(t, err)
	require.Zero(t, processed)

	var cards []models.Card
	require.NoError(t, db.Where("source_fulfillment_id = ?", "fulfillment-1").Find(&cards).Error)
	require.Len(t, cards, 1)
	var order models.Order
	require.NoError(t, db.First(&order, "order_id = ?", "shop-fulfillment-order").Error)
	require.Equal(t, models.OrderStatusDelivered, order.Status)
	var task models.OrderFulfillment
	require.NoError(t, db.First(&task, "fulfillment_id = ?", "fulfillment-1").Error)
	require.Equal(t, models.OrderFulfillmentStatusDelivered, task.Status)
	require.Equal(t, cards[0].CardID, *task.CardID)
	var notificationCount int64
	require.NoError(t, db.Model(&models.ShopNotificationDelivery{}).Where("order_id = ? AND event_type = ?", order.OrderID, "order.delivered").Count(&notificationCount).Error)
	require.EqualValues(t, 1, notificationCount)
}

func TestShopCardFulfillmentManualDeliveryWorksWhenAutomaticDeliveryDisabled(t *testing.T) {
	db := setupShopCardFulfillmentDB(t)
	require.NoError(t, db.Create(&models.App{AppID: "shop-manual-app", UserID: "owner", LifecycleState: "active", MarketAutoDeliver: false}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "shop-manual-order", OrderNo: "ORD-SHOP-MANUAL", AppID: "shop-manual-app", ProductType: models.ProductTypePoints, CardUsageType: models.CardUsageRecharge, PointsValue: 64, Status: models.OrderStatusPaid, Source: "shop", ShopContractVersion: 1}).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{FulfillmentID: "manual-fulfillment", AppID: "shop-manual-app", OrderID: "shop-manual-order", OrderNo: "ORD-SHOP-MANUAL", Status: models.OrderFulfillmentStatusPending}).Error)

	require.NoError(t, NewShopCardFulfillmentService(db).DeliverOrder(context.Background(), "shop-manual-order", "manual retry"))
	var order models.Order
	require.NoError(t, db.First(&order, "order_id = ?", "shop-manual-order").Error)
	require.Equal(t, models.OrderStatusDelivered, order.Status)
	var card models.Card
	require.NoError(t, db.Where("source_fulfillment_id = ?", "manual-fulfillment").First(&card).Error)
	require.Equal(t, models.CardUsageRecharge, card.UsageType)
	require.Equal(t, "manual retry", order.AdminRemark)
}

func TestShopCardConsumptionCompletesDeliveredOrder(t *testing.T) {
	db := setupShopCardFulfillmentDB(t)
	require.NoError(t, db.Create(&models.App{AppID: "shop-complete-app", UserID: "owner", LifecycleState: "active", MarketAutoDeliver: true}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "shop-complete-order", OrderNo: "ORD-SHOP-COMPLETE", AppID: "shop-complete-app", Status: models.OrderStatusDelivered, Source: "shop", ShopContractVersion: 1}).Error)
	fulfillmentID := "complete-fulfillment"
	require.NoError(t, db.Create(&models.OrderFulfillment{FulfillmentID: fulfillmentID, AppID: "shop-complete-app", OrderID: "shop-complete-order", OrderNo: "ORD-SHOP-COMPLETE", Status: models.OrderFulfillmentStatusDelivered, CardID: strPtr("complete-card")}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "complete-card", AppID: "shop-complete-app", Code: "COMPLETE-CARD", Type: models.ProductTypeTime, UsageType: models.CardUsageLogin, Status: models.CardStatusUnused, Source: "shop", SourceFulfillmentID: &fulfillmentID}).Error)

	card := &models.Card{CardID: "complete-card", AppID: "shop-complete-app", Code: "COMPLETE-CARD", Type: models.ProductTypeTime, UsageType: models.CardUsageLogin, Status: models.CardStatusUnused}
	require.NoError(t, NewCardService(db).MarkCardBound(card, "buyer"))
	var order models.Order
	require.NoError(t, db.First(&order, "order_id = ?", "shop-complete-order").Error)
	require.Equal(t, models.OrderStatusCompleted, order.Status)
}

func strPtr(value string) *string { return &value }
