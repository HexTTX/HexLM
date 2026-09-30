/******************************************************************************
 *  File: database/models/table_name_test.go
 *  Description: Unit tests for model table name resolution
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

import "testing"

func TestTableNames(t *testing.T) {
	tests := map[string]struct {
		got  func() string
		want string
	}{
		"Agent":                                  {func() string { return (Agent{}).TableName() }, "agents"},
		"Announcement":                           {func() string { return (Announcement{}).TableName() }, "announcements"},
		"AnnouncementReceipt":                    {func() string { return (AnnouncementReceipt{}).TableName() }, "announcement_receipts"},
		"AnnouncementTask":                       {func() string { return (AnnouncementTask{}).TableName() }, "announcement_tasks"},
		"App":                                    {func() string { return (App{}).TableName() }, "apps"},
		"AppFileCleanupTask":                     {func() string { return (AppFileCleanupTask{}).TableName() }, "app_file_cleanup_tasks"},
		"CardFetchRecord":                        {func() string { return (CardFetchRecord{}).TableName() }, "card_fetch_records"},
		"CloudConfig":                            {func() string { return (CloudConfig{}).TableName() }, "cloud_configs"},
		"CloudConfigKeyReconciliationCase":       {func() string { return (CloudConfigKeyReconciliationCase{}).TableName() }, "cloud_config_key_reconciliation_cases"},
		"CloudFunctionTriggerReconciliationCase": {func() string { return (CloudFunctionTriggerReconciliationCase{}).TableName() }, "cloud_function_trigger_reconciliation_cases"},
		"CloudFunction":                          {func() string { return (CloudFunction{}).TableName() }, "cloud_functions"},
		"CloudPush":                              {func() string { return (CloudPush{}).TableName() }, "cloud_pushes"},
		"CloudStorage":                           {func() string { return (CloudStorage{}).TableName() }, "cloud_storage"},
		"UserStorage":                            {func() string { return (UserStorage{}).TableName() }, "user_storage"},
		"Version":                                {func() string { return (Version{}).TableName() }, "versions"},
		"CloudPushReceipt":                       {func() string { return (CloudPushReceipt{}).TableName() }, "cloud_push_receipts"},
		"DeviceBlacklist":                        {func() string { return (DeviceBlacklist{}).TableName() }, "device_blacklist"},
		"LoginLog":                               {func() string { return (LoginLog{}).TableName() }, "login_logs"},
		"OperationLog":                           {func() string { return (OperationLog{}).TableName() }, "operation_logs"},
		"BalanceLog":                             {func() string { return (BalanceLog{}).TableName() }, "balance_logs"},
		"SalesRecord":                            {func() string { return (SalesRecord{}).TableName() }, "sales_records"},
		"MCPToken":                               {func() string { return (MCPToken{}).TableName() }, "mcp_tokens"},
		"Order":                                  {func() string { return (Order{}).TableName() }, "orders"},
		"EmailLog":                               {func() string { return (EmailLog{}).TableName() }, "email_logs"},
		"SMSLog":                                 {func() string { return (SMSLog{}).TableName() }, "sms_logs"},
		"Notification":                           {func() string { return (Notification{}).TableName() }, "notifications"},
		"OrderAuditLog":                          {func() string { return (OrderAuditLog{}).TableName() }, "order_audit_logs"},
		"OrderFulfillment":                       {func() string { return (OrderFulfillment{}).TableName() }, "order_fulfillments"},
		"OrderFulfillmentReconciliationCase":     {func() string { return (OrderFulfillmentReconciliationCase{}).TableName() }, "order_fulfillment_reconciliation_cases"},
		"OrderPaidTimeReconciliationCase":        {func() string { return (OrderPaidTimeReconciliationCase{}).TableName() }, "order_paid_time_reconciliation_cases"},
		"OutboxTask":                             {func() string { return (OutboxTask{}).TableName() }, "outbox_tasks"},
		"PaymentChannel":                         {func() string { return (PaymentChannel{}).TableName() }, "payment_channels"},
		"Promotion":                              {func() string { return (Promotion{}).TableName() }, "promotions"},
		"PaymentChannelReconciliationCase":       {func() string { return (PaymentChannelReconciliationCase{}).TableName() }, "payment_channel_reconciliation_cases"},
		"PaymentLimitBucket":                     {func() string { return (PaymentLimitBucket{}).TableName() }, "payment_limit_buckets"},
		"PaymentLimitReservation":                {func() string { return (PaymentLimitReservation{}).TableName() }, "payment_limit_reservations"},
		"Product":                                {func() string { return (Product{}).TableName() }, "products"},
		"PushMessage":                            {func() string { return (PushMessage{}).TableName() }, "push_messages"},
		"PushSend":                               {func() string { return (PushSend{}).TableName() }, "push_sends"},
		"ReachSceneText":                         {func() string { return (ReachSceneText{}).TableName() }, "reach_scene_texts"},
		"PromotionUsage":                         {func() string { return (PromotionUsage{}).TableName() }, "promotion_usages"},
		"QueueTask":                              {func() string { return (QueueTask{}).TableName() }, "queue_tasks"},
		"PaymentReconciliationState":             {func() string { return (PaymentReconciliationState{}).TableName() }, "payment_reconciliation_states"},
		"Refund":                                 {func() string { return (Refund{}).TableName() }, "refunds"},
		"RefundReconciliationCase":               {func() string { return (RefundReconciliationCase{}).TableName() }, "refund_reconciliation_cases"},
		"RegisterLog":                            {func() string { return (RegisterLog{}).TableName() }, "register_logs"},
		"SchedulerLease":                         {func() string { return (SchedulerLease{}).TableName() }, "scheduler_leases"},
		"ScriptErrorLog":                         {func() string { return (ScriptErrorLog{}).TableName() }, "script_error_logs"},
		"Session":                                {func() string { return (Session{}).TableName() }, "sessions"},
		"ShopAnnouncement":                       {func() string { return (ShopAnnouncement{}).TableName() }, "shop_announcements"},
		"SignupPolicy":                           {func() string { return (SignupPolicy{}).TableName() }, "signup_policies"},
		"StorePolicy":                            {func() string { return (StorePolicy{}).TableName() }, "store_policies"},
		"LevelPolicy":                            {func() string { return (LevelPolicy{}).TableName() }, "level_policies"},
		"EditionBase":                            {func() string { return (EditionBase{}).TableName() }, "edition_bases"},
		"Edition":                                {func() string { return (Edition{}).TableName() }, "editions"},
		"OAuthApp":                               {func() string { return (OAuthApp{}).TableName() }, "oauth_apps"},
		"SenderConfig":                           {func() string { return (SenderConfig{}).TableName() }, "sender_configs"},
		"ShopLink":                               {func() string { return (ShopLink{}).TableName() }, "shop_links"},
		"ShopNotificationDelivery":               {func() string { return (ShopNotificationDelivery{}).TableName() }, "shop_notification_deliveries"},
		"ShopNotificationDeliverySequence":       {func() string { return (ShopNotificationDeliverySequence{}).TableName() }, "shop_notification_delivery_sequences"},
		"ShopOrderAccess":                        {func() string { return (ShopOrderAccess{}).TableName() }, "shop_order_accesses"},
		"ShopOrderPasswordFailure":               {func() string { return (ShopOrderPasswordFailure{}).TableName() }, "shop_order_password_failures"},
		"ShopOrderSession":                       {func() string { return (ShopOrderSession{}).TableName() }, "shop_order_sessions"},
		"ShopPaymentReceipt":                     {func() string { return (ShopPaymentReceipt{}).TableName() }, "shop_payment_receipts"},
		"SupplyOrder":                            {func() string { return (SupplyOrder{}).TableName() }, "supply_orders"},
		"SystemConfig":                           {func() string { return (SystemConfig{}).TableName() }, "system_configs"},
		"User":                                   {func() string { return (User{}).TableName() }, "users"},
		"VerificationCodeDeliveryLock":           {func() string { return (VerificationCodeDeliveryLock{}).TableName() }, "verification_code_delivery_locks"},
		"VerificationCode":                       {func() string { return (VerificationCode{}).TableName() }, "verification_codes"},
		"WebhookChannel":                         {func() string { return (WebhookChannel{}).TableName() }, "webhook_channels"},
		"WebhookDelivery":                        {func() string { return (WebhookDelivery{}).TableName() }, "webhook_deliveries"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tc.got(); got != tc.want {
				t.Fatalf("TableName() = %q, want %q", got, tc.want)
			}
		})
	}
}
