/******************************************************************************
 *  File: internal/services/shop_payment_confirmation_m133_test.go
 *  Description: Unit tests for shop_payment_confirmation_m133 module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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

	"github.com/stretchr/testify/require"
)

func TestPrepareShopPaymentOrderCanonicalizesChannelSnapshot(t *testing.T) {
	order := &models.Order{
		OrderID: "m133-snapshot-order", OrderNo: "M133-SNAPSHOT",
		AppID: "m133-app", Source: "shop", Status: models.OrderStatusPending,
		TotalAmount: 10,
	}
	channel := &models.PaymentChannel{ID: " channel-1 ", Code: " alipay ", Name: "Alipay", Type: "online", Config: "{}"}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, time.Now().UTC()))
	order.PaymentChannelID = stringPtr("channel-1")

	require.NoError(t, validateShopPaymentOrderEvidence(nil, order, ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: "alipay", PaymentChannelID: " channel-1 ",
		ChannelScope: "channel-1", TradeNo: "m133-trade", Currency: "CNY", AmountMinor: 1000,
	}))
}

func TestShopPaymentConfirmationUsesVerificationTimeForVerifiedAt(t *testing.T) {
	db := setupShopPaymentFoundationsDB(t)
	now := time.Now().UTC()
	paidAt := now.Add(-time.Hour)
	channel := &models.PaymentChannel{ID: "m133-channel", Code: "alipay", Name: "M133", Type: "online", Config: "{}"}
	order := &models.Order{
		OrderID: "m133-confirm-order", OrderNo: "M133-CONFIRM",
		AppID: "m133-app", Source: "shop", Status: models.OrderStatusPending,
		TotalAmount: 10, PaymentChannelID: &channel.ID,
	}
	require.NoError(t, PrepareShopPaymentOrder(order, channel, now))
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.ShopOrderAccess{OrderID: order.OrderID, AppID: order.AppID}).Error)
	seedReviewFUL020Reservation(t, db, now.Format("2006-01-02"), "m133-buyer", channel.ID, order, 1000)

	_, err := NewShopPaymentConfirmationService(db).ConfirmPaid(context.Background(), ShopPaymentConfirmationInput{
		OrderID: order.OrderID, Provider: "alipay", PaymentChannelID: channel.ID,
		ChannelScope: channel.ID, TradeNo: "m133-paid", Currency: "CNY",
		AmountMinor: 1000, PaidAt: paidAt, Disposition: "paid", VerifiedBy: "m133-test",
	})
	require.NoError(t, err)

	var receipt models.ShopPaymentReceipt
	require.NoError(t, db.Where("order_id = ?", order.OrderID).First(&receipt).Error)
	require.NotNil(t, receipt.PaidAt)
	require.NotNil(t, receipt.VerifiedAt)
	require.WithinDuration(t, paidAt, *receipt.PaidAt, time.Second)
	require.True(t, receipt.VerifiedAt.After(now))
}
