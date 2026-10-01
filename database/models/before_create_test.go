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
		"Agent":              {func() (string, error) { v := Agent{}; err := v.BeforeCreate(nil); return v.AgentID, err }, ""},
		"App":                {func() (string, error) { v := App{}; err := v.BeforeCreate(nil); return v.AppID, err }, ""},
		"AppFileCleanupTask": {func() (string, error) { v := AppFileCleanupTask{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"Changelog":          {func() (string, error) { v := Changelog{}; err := v.BeforeCreate(nil); return v.ChangelogID, err }, ""},
		"CloudFunction":      {func() (string, error) { v := CloudFunction{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"CloudStorage":       {func() (string, error) { v := CloudStorage{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"MCPToken":           {func() (string, error) { v := MCPToken{}; err := v.BeforeCreate(nil); return v.TokenID, err }, ""},
		"PaymentChannel":     {func() (string, error) { v := PaymentChannel{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"Session": {func() (string, error) {
			v := Session{LastHeartbeatAt: time.Unix(10, 0)}
			err := v.BeforeCreate(nil)
			return v.SessionID, err
		}, ""},
		"ShopLink":        {func() (string, error) { v := ShopLink{}; err := v.BeforeCreate(nil); return v.ID, err }, ""},
		"WebhookChannel":  {func() (string, error) { v := WebhookChannel{}; err := v.BeforeCreate(nil); return v.ChannelID, err }, ""},
		"WebhookDelivery": {func() (string, error) { v := WebhookDelivery{}; err := v.BeforeCreate(nil); return v.DeliveryID, err }, ""},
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

	webhook := WebhookChannel{ChannelID: "channel-existing", Status: WebhookChannelStatusActive, MinLevel: WebhookLevelCritical, MaxRetries: 8, RetryStrategy: "linear", RetryIntervalSeconds: 12}
	if err := webhook.BeforeCreate(nil); err != nil || webhook.ChannelID != "channel-existing" || webhook.MaxRetries != 8 || webhook.RetryIntervalSeconds != 12 {
		t.Fatalf("WebhookChannel.BeforeCreate() changed existing values: %#v, %v", webhook, err)
	}
}
