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
		"App":                                    {func() string { return (App{}).TableName() }, "apps"},
		"AppFileCleanupTask":                     {func() string { return (AppFileCleanupTask{}).TableName() }, "app_file_cleanup_tasks"},
		"CardFetchRecord":                        {func() string { return (CardFetchRecord{}).TableName() }, "card_fetch_records"},
		"CloudFunctionTriggerReconciliationCase": {func() string { return (CloudFunctionTriggerReconciliationCase{}).TableName() }, "cloud_function_trigger_reconciliation_cases"},
		"CloudFunction":                          {func() string { return (CloudFunction{}).TableName() }, "cloud_functions"},
		"CloudStorage":                           {func() string { return (CloudStorage{}).TableName() }, "cloud_storage"},
		"Version":                                {func() string { return (Version{}).TableName() }, "versions"},
		"LoginLog":                               {func() string { return (LoginLog{}).TableName() }, "login_logs"},
		"OperationLog":                           {func() string { return (OperationLog{}).TableName() }, "operation_logs"},
		"MCPToken":                               {func() string { return (MCPToken{}).TableName() }, "mcp_tokens"},
		"MerchantConfig":                         {func() string { return (MerchantConfig{}).TableName() }, "merchant_configs"},
		"Purchase":                               {func() string { return (Purchase{}).TableName() }, "purchases"},
		"PushMessage":                            {func() string { return (PushMessage{}).TableName() }, "push_messages"},
		"PushSend":                               {func() string { return (PushSend{}).TableName() }, "push_sends"},
		"ReachSceneText":                         {func() string { return (ReachSceneText{}).TableName() }, "reach_scene_texts"},
		"QueueTask":                              {func() string { return (QueueTask{}).TableName() }, "queue_tasks"},
		"SchedulerLease":                         {func() string { return (SchedulerLease{}).TableName() }, "scheduler_leases"},
		"ScriptErrorLog":                         {func() string { return (ScriptErrorLog{}).TableName() }, "script_error_logs"},
		"Session":                                {func() string { return (Session{}).TableName() }, "sessions"},
		"StoreNotice":                            {func() string { return (StoreNotice{}).TableName() }, "store_notices"},
		"SignupPolicy":                           {func() string { return (SignupPolicy{}).TableName() }, "signup_policies"},
		"StorePolicy":                            {func() string { return (StorePolicy{}).TableName() }, "store_policies"},
		"LevelPolicy":                            {func() string { return (LevelPolicy{}).TableName() }, "level_policies"},
		"EditionBase":                            {func() string { return (EditionBase{}).TableName() }, "edition_bases"},
		"Edition":                                {func() string { return (Edition{}).TableName() }, "editions"},
		"OAuthApp":                               {func() string { return (OAuthApp{}).TableName() }, "oauth_apps"},
		"SenderConfig":                           {func() string { return (SenderConfig{}).TableName() }, "sender_configs"},
		"StoreLink":                              {func() string { return (StoreLink{}).TableName() }, "store_links"},
		"SystemConfig":                           {func() string { return (SystemConfig{}).TableName() }, "system_configs"},
		"User":                                   {func() string { return (User{}).TableName() }, "users"},
		"AlertChannel":                           {func() string { return (AlertChannel{}).TableName() }, "alert_channels"},
		"AlertDelivery":                          {func() string { return (AlertDelivery{}).TableName() }, "alert_deliveries"},
		"WebhookConfig":                          {func() string { return (WebhookConfig{}).TableName() }, "webhook_configs"},
		"WebhookDelivery":                        {func() string { return (WebhookDelivery{}).TableName() }, "webhook_event_deliveries"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tc.got(); got != tc.want {
				t.Fatalf("TableName() = %q, want %q", got, tc.want)
			}
		})
	}
}
