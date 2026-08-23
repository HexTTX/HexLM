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
	require.Equal(t, deliveredAt.Format("2006-01-02 15:04:05"), *responses[0].Fulfillment.DeliveredAt)
	require.NotNil(t, responses[0].Receipt)
	require.Equal(t, models.ShopPaymentReceiptStatusVerified, responses[0].Receipt.Status)
	require.Equal(t, models.ShopNotificationDeliveryStatusSent, responses[0].Notifications["delivery"])
	require.False(t, responses[1].IsShopOrder)
	require.Nil(t, responses[1].Fulfillment)
	require.Nil(t, responses[1].Receipt)
	require.Nil(t, responses[1].Notifications)
}
