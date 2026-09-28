/******************************************************************************
 *  File: api/shop_order_admin_dto_test.go
 *  Description: Unit tests for shop_order_admin_dto module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-10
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestBuildAdminShopOrderResponsesPreservesShopFacts(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.ShopPaymentReceipt{}))

	deliveredAt := time.Date(2026, time.August, 10, 6, 30, 0, 0, time.UTC)
	shopOrder := models.Order{OrderID: "admin-shop-order", OrderNo: "ORD-ADMIN-SHOP", AppID: "admin-shop-app", Source: "shop", ShopContractVersion: 1}
	manualOrder := models.Order{OrderID: "admin-manual-order", OrderNo: "ORD-ADMIN-MANUAL", AppID: "admin-shop-app", Source: "manual"}
	require.NoError(t, db.Create(&shopOrder).Error)
	require.NoError(t, db.Create(&manualOrder).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{
		FulfillmentID: "admin-shop-fulfillment", OrderID: shopOrder.OrderID, AppID: shopOrder.AppID, OrderNo: shopOrder.OrderNo,
		Status: models.OrderFulfillmentStatusDelivered, DeliveredAt: &deliveredAt,
	}).Error)
	require.NoError(t, db.Create(&models.ShopPaymentReceipt{
		ReceiptID: "admin-shop-receipt", AppID: shopOrder.AppID, OrderID: shopOrder.OrderID,
		Provider: "alipay", PaymentChannelID: "admin-shop-channel", ChannelScope: "admin-shop-channel", TradeNo: "admin-shop-trade",
		Currency: "CNY", AmountMinor: 100, ReceiptKey: "admin-shop-receipt-key", Status: models.ShopPaymentReceiptStatusVerified,
	}).Error)
	require.NoError(t, db.Create(&models.ShopNotificationDelivery{
		DeliveryID: "admin-shop-notification", AppID: shopOrder.AppID, OrderID: shopOrder.OrderID,
		EventType: "order.delivered", GenerationID: "admin-shop-generation", MessageID: "admin-shop-message",
		Status: models.ShopNotificationDeliveryStatusSent,
	}).Error)

	responses, err := buildAdminShopOrderResponses(db, []models.Order{shopOrder, manualOrder})
	require.NoError(t, err)
	require.Len(t, responses, 2)
	require.True(t, responses[0].IsShopOrder)
	require.NotNil(t, responses[0].Fulfillment)
	require.Equal(t, deliveredAt.Format(time.RFC3339Nano), *responses[0].Fulfillment.DeliveredAt)
	require.NotNil(t, responses[0].Receipt)
	require.Equal(t, models.ShopPaymentReceiptStatusVerified, responses[0].Receipt.Status)
	require.Equal(t, models.ShopNotificationDeliveryStatusSent, responses[0].Notifications["delivery"])
	require.False(t, responses[1].IsShopOrder)
	require.Nil(t, responses[1].Fulfillment)
	require.Nil(t, responses[1].Receipt)
	require.Nil(t, responses[1].Notifications)
}

func TestBuildAdminShopOrderResponsesUsesGenerationSequenceAndPreservesTimestampPrecision(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.ShopPaymentReceipt{}))

	shopOrder := models.Order{OrderID: "admin-shop-order-sequence", OrderNo: "ORD-ADMIN-SHOP-SEQUENCE", AppID: "admin-shop-app-sequence", Source: "shop", ShopContractVersion: 1}
	require.NoError(t, db.Create(&shopOrder).Error)
	createdAt := time.Date(2026, time.August, 10, 6, 30, 0, 0, time.UTC)
	require.NoError(t, db.Create([]models.ShopNotificationDelivery{
		{DeliveryID: "z-delivery", AppID: shopOrder.AppID, OrderID: shopOrder.OrderID, EventType: "order.delivered", GenerationID: "generation-old", MessageID: "message-old", Status: models.ShopNotificationDeliveryStatusFailed, GenerationSequence: 1, CreatedAt: createdAt, UpdatedAt: createdAt},
		{DeliveryID: "a-delivery", AppID: shopOrder.AppID, OrderID: shopOrder.OrderID, EventType: "order.delivered", GenerationID: "generation-new", MessageID: "message-new", Status: models.ShopNotificationDeliveryStatusSent, GenerationSequence: 2, CreatedAt: createdAt, UpdatedAt: createdAt},
	}).Error)

	deliveredAt := time.Date(2026, time.August, 10, 6, 30, 0, 123456789, time.FixedZone("CST", 8*60*60))
	require.NoError(t, db.Create(&models.OrderFulfillment{
		FulfillmentID: "admin-shop-fulfillment-sequence", OrderID: shopOrder.OrderID, AppID: shopOrder.AppID, OrderNo: shopOrder.OrderNo,
		Status: models.OrderFulfillmentStatusDelivered, DeliveredAt: &deliveredAt,
	}).Error)

	responses, err := buildAdminShopOrderResponses(db, []models.Order{shopOrder})
	require.NoError(t, err)
	require.Len(t, responses, 1)
	require.Equal(t, models.ShopNotificationDeliveryStatusSent, responses[0].Notifications["delivery"])
	require.Equal(t, deliveredAt.UTC().Format(time.RFC3339Nano), *responses[0].Fulfillment.DeliveredAt)
}

func TestBuildAdminShopOrderResponsesReportTheCardStateWithoutItsNumber(t *testing.T) {
	db := setupShopCheckoutSecurityTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.ShopPaymentReceipt{}, &models.RedeemCode{}))

	now := time.Now().UTC()
	revokedAt := now.Add(-time.Minute)
	cardID := "admin-shop-card"
	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: cardID, PurchaseID: "admin-shop-order-card", AppID: "admin-shop-app-card", CodeHash: "admin-shop-card-hash",
		Kind: models.RedeemCodeKindPaid, CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour), RevokedAt: &revokedAt,
	}).Error)
	shopOrder := models.Order{OrderID: "admin-shop-order-card", OrderNo: "ORD-ADMIN-SHOP-CARD", AppID: "admin-shop-app-card", Source: "shop", ShopContractVersion: 1}
	require.NoError(t, db.Create(&shopOrder).Error)
	require.NoError(t, db.Create(&models.OrderFulfillment{
		FulfillmentID: "admin-shop-fulfillment-card", OrderID: shopOrder.OrderID, AppID: shopOrder.AppID, OrderNo: shopOrder.OrderNo,
		Status: models.OrderFulfillmentStatusDelivered, RedeemCodeID: &cardID,
	}).Error)

	responses, err := buildAdminShopOrderResponses(db, []models.Order{shopOrder})
	require.NoError(t, err)
	require.Equal(t, "revoked", responses[0].Fulfillment.CardState)
	require.Equal(t, cardID, *responses[0].Fulfillment.RedeemCodeID)
}
