/******************************************************************************
 *  File: database/models/before_create_test.go
 *  Description: Unit tests for GORM BeforeCreate hook behavior in models
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"testing"
	"time"
)

func TestBeforeCreateHooksInitializeIdentifiers(t *testing.T) {
	tests := map[string]struct {
		run  func() (string, error)
		want string
	}{
		"Agent":            {func() (string, error) { v := Agent{}; err := v.BeforeCreate(nil); return v.AgentID, err }, ""},
		"Announcement":     {func() (string, error) { v := Announcement{}; err := v.BeforeCreate(nil); return v.AnnouncementID, err }, ""},
		"AnnouncementTask": {func() (string, error) { v := AnnouncementTask{}; err := v.BeforeCreate(nil); return v.TaskID, err }, ""},
		"AnnouncementReceipt": {func() (string, error) {
			v := AnnouncementReceipt{}
			err := v.BeforeCreate(nil)
			return v.ReceiptID, err
		}, ""},
		"App":                {func() (string, error) { v := App{}; err := v.BeforeCreate(nil); return v.AppID, err }, ""},
		"AppFileCleanupTask": {func() (string, error) { v := AppFileCleanupTask{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"AuthQueryLog":       {func() (string, error) { v := AuthQueryLog{}; err := v.BeforeCreate(nil); return v.LogID, err }, ""},
		"BillingOperation":   {func() (string, error) { v := BillingOperation{}; err := v.BeforeCreate(nil); return v.OperationID, err }, ""},
		"IPBlacklist":        {func() (string, error) { v := IPBlacklist{}; err := v.BeforeCreate(nil); return v.BlacklistID, err }, ""},
		"UserBlacklist":      {func() (string, error) { v := UserBlacklist{}; err := v.BeforeCreate(nil); return v.BlacklistID, err }, ""},
		"Card":               {func() (string, error) { v := Card{}; err := v.BeforeCreate(nil); return v.CardID, err }, ""},
		"Changelog":          {func() (string, error) { v := Changelog{}; err := v.BeforeCreate(nil); return v.ChangelogID, err }, ""},
		"ClientConfigNonce":  {func() (string, error) { v := ClientConfigNonce{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"CloudConfig":        {func() (string, error) { v := CloudConfig{Key: "feature"}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"CloudFunction":      {func() (string, error) { v := CloudFunction{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"CloudPush":          {func() (string, error) { v := CloudPush{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"CloudStorage":       {func() (string, error) { v := CloudStorage{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"UserStorage":        {func() (string, error) { v := UserStorage{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"AppVersion":         {func() (string, error) { v := AppVersion{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"CloudPushReceipt":   {func() (string, error) { v := CloudPushReceipt{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"Coupon":             {func() (string, error) { v := Coupon{}; err := v.BeforeCreate(nil); return v.CouponID, err }, ""},
		"UserCoupon":         {func() (string, error) { v := UserCoupon{}; err := v.BeforeCreate(nil); return v.UserCouponID, err }, ""},
		"InviteCode":         {func() (string, error) { v := InviteCode{}; err := v.BeforeCreate(nil); return v.CodeID, err }, ""},
		"InviteRecord":       {func() (string, error) { v := InviteRecord{}; err := v.BeforeCreate(nil); return v.RecordID, err }, ""},
		"LicenseUser":        {func() (string, error) { v := LicenseUser{}; err := v.BeforeCreate(nil); return v.UserID, err }, ""},
		"BalanceLog":         {func() (string, error) { v := BalanceLog{}; err := v.BeforeCreate(nil); return v.LogID, err }, ""},
		"MCPToken":           {func() (string, error) { v := MCPToken{}; err := v.BeforeCreate(nil); return v.TokenID, err }, ""},
		"Order":              {func() (string, error) { v := Order{}; err := v.BeforeCreate(nil); return v.OrderID, err }, ""},
		"EmailLog":           {func() (string, error) { v := EmailLog{}; err := v.BeforeCreate(nil); return v.LogID, err }, ""},
		"SMSLog":             {func() (string, error) { v := SMSLog{}; err := v.BeforeCreate(nil); return v.LogID, err }, ""},
		"Notification":       {func() (string, error) { v := Notification{}; err := v.BeforeCreate(nil); return v.NotificationID, err }, ""},
		"OrderAuditLog":      {func() (string, error) { v := OrderAuditLog{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"OrderFulfillment": {func() (string, error) {
			v := OrderFulfillment{}
			err := v.BeforeCreate(nil)
			return v.FulfillmentID, err
		}, ""},
		"OrderFulfillmentReconciliationCase": {func() (string, error) {
			v := OrderFulfillmentReconciliationCase{}
			err := v.BeforeCreate(nil)
			return v.CaseID, err
		}, ""},
		"OrderPaidTimeReconciliationCase": {func() (string, error) {
			v := OrderPaidTimeReconciliationCase{}
			err := v.BeforeCreate(nil)
			return v.CaseID, err
		}, ""},
		"OutboxTask":     {func() (string, error) { v := OutboxTask{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"PaymentChannel": {func() (string, error) { v := PaymentChannel{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"Promotion":      {func() (string, error) { v := Promotion{}; err := v.BeforeCreate(nil); return v.ChannelID, err }, ""},
		"PaymentChannelReconciliationCase": {func() (string, error) {
			v := PaymentChannelReconciliationCase{}
			err := v.BeforeCreate(nil)
			return v.CaseID, err
		}, ""},
		"Product":        {func() (string, error) { v := Product{}; err := v.BeforeCreate(nil); return v.ProductID, err }, ""},
		"PromotionUsage": {func() (string, error) { v := PromotionUsage{}; err := v.BeforeCreate(nil); return v.UsageID, err }, ""},
		"RechargeLog":    {func() (string, error) { v := RechargeLog{}; err := v.BeforeCreate(nil); return v.LogID, err }, ""},
		"PaymentReconciliationState": {func() (string, error) {
			v := PaymentReconciliationState{}
			err := v.BeforeCreate(nil)
			return v.ID, err
		}, ""},
		"Refund": {func() (string, error) {
			v := Refund{Status: RefundStatusPending, OrderID: "order-1"}
			err := v.BeforeCreate(nil)
			return v.RefundID, err
		}, ""},
		"RefundReconciliationCase": {func() (string, error) {
			v := RefundReconciliationCase{}
			err := v.BeforeCreate(nil)
			return v.CaseID, err
		}, ""},
		"UserSecurityQuestion": {func() (string, error) { v := UserSecurityQuestion{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"SecurityQuestionLog":  {func() (string, error) { v := SecurityQuestionLog{}; err := v.BeforeCreate(nil); return v.LogID, err }, ""},
		"Session": {func() (string, error) {
			v := Session{LastHeartbeatAt: time.Unix(10, 0)}
			err := v.BeforeCreate(nil)
			return v.SessionID, err
		}, ""},
		"ShopLink": {func() (string, error) { v := ShopLink{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"ShopNotificationDelivery": {func() (string, error) {
			v := ShopNotificationDelivery{}
			err := v.BeforeCreate(nil)
			return v.DeliveryID, err
		}, ""},
		"ShopOrderAccess":    {func() (string, error) { v := ShopOrderAccess{}; err := v.BeforeCreate(nil); return v.AccessID, err }, ""},
		"ShopOrderSession":   {func() (string, error) { v := ShopOrderSession{}; err := v.BeforeCreate(nil); return v.SessionID, err }, ""},
		"ShopPaymentReceipt": {func() (string, error) { v := ShopPaymentReceipt{}; err := v.BeforeCreate(nil); return v.ReceiptID, err }, ""},
		"Statistics":         {func() (string, error) { v := Statistics{}; err := v.BeforeCreate(nil); return v.StatID, err }, ""},
		"SupplyOrder":        {func() (string, error) { v := SupplyOrder{}; err := v.BeforeCreate(nil); return v.OrderNo, err }, ""},
		"TransferLog":        {func() (string, error) { v := TransferLog{}; err := v.BeforeCreate(nil); return v.LogID, err }, ""},
		"WebhookChannel":     {func() (string, error) { v := WebhookChannel{}; err := v.BeforeCreate(nil); return v.ChannelID, err }, ""},
		"WebhookDelivery":    {func() (string, error) { v := WebhookDelivery{}; err := v.BeforeCreate(nil); return v.DeliveryID, err }, ""},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := tc.run()
			if err != nil {
				t.Fatalf("BeforeCreate() error = %v", err)
			}
			if tc.want == "" && got == "" {
				t.Fatal("BeforeCreate() did not initialize identifier")
			}
		})
	}
}

func TestBeforeCreateHooksPreserveExistingValuesAndApplyDefaults(t *testing.T) {
	app := App{AppID: "app-existing", ShopKey: func() *string { v := "shop-existing"; return &v }()}
	if err := app.BeforeCreate(nil); err != nil || app.AppID != "app-existing" || *app.ShopKey != "shop-existing" {
		t.Fatalf("App.BeforeCreate() changed existing values: %#v, %v", app, err)
	}

	cloud := CloudConfig{ID: "cloud-existing", Key: "api-key", Status: CloudConfigStatusActive}
	if err := cloud.BeforeCreate(nil); err != nil || cloud.ID != "cloud-existing" || cloud.ClientVisibleKey == nil || *cloud.ClientVisibleKey != "api-key" {
		t.Fatalf("CloudConfig.BeforeCreate() = %#v, %v", cloud, err)
	}
	inactive := CloudConfig{Status: CloudConfigStatusInactive, Key: "hidden"}
	if err := inactive.BeforeCreate(nil); err != nil || inactive.ClientVisibleKey != nil {
		t.Fatalf("inactive CloudConfig exposed client key: %#v, %v", inactive, err)
	}

	order := Order{OrderID: "order-existing", OrderNo: "order-no", ShopContractVersion: 2, PaymentInitStatus: "ready"}
	if err := order.BeforeCreate(nil); err != nil || order.OrderID != "order-existing" || order.OrderNo != "order-no" || order.PaymentInitStatus != "ready" {
		t.Fatalf("Order.BeforeCreate() changed existing values: %#v, %v", order, err)
	}

	refund := Refund{RefundID: "refund-existing", MaxRetry: 9, Status: RefundStatusCancelled, OrderID: "order-2"}
	if err := refund.BeforeCreate(nil); err != nil || refund.RefundID != "refund-existing" || refund.MaxRetry != 9 || refund.RefundOrderKey != nil {
		t.Fatalf("Refund.BeforeCreate() changed existing values: %#v, %v", refund, err)
	}

	webhook := WebhookChannel{ChannelID: "channel-existing", Status: WebhookChannelStatusActive, MinLevel: WebhookLevelCritical, MaxRetries: 8, RetryStrategy: "linear", RetryIntervalSeconds: 12}
	if err := webhook.BeforeCreate(nil); err != nil || webhook.ChannelID != "channel-existing" || webhook.MaxRetries != 8 || webhook.RetryIntervalSeconds != 12 {
		t.Fatalf("WebhookChannel.BeforeCreate() changed existing values: %#v, %v", webhook, err)
	}
}
