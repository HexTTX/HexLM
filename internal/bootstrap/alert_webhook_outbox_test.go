/******************************************************************************
 *  File: internal/bootstrap/alert_webhook_outbox_test.go
 *  Description: Unit tests for alert_webhook_outbox module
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

package bootstrap

import (
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit/alert"
	"hexlm/internal/services"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSystemWebhookAlertOutboxEnqueuesAlertEvent(t *testing.T) {
	db := setupBootstrapWebhookDB(t)
	service := services.NewSystemWebhookService(db)
	outbox := systemWebhookAlertOutbox{service: service}

	require.NoError(t, db.Create(&models.WebhookChannel{
		ChannelID:  "alert-channel",
		Name:       "Alerts",
		Provider:   models.WebhookProviderGeneric,
		Enabled:    true,
		Status:     models.WebhookChannelStatusActive,
		MinLevel:   models.WebhookLevelWarning,
		EventTypes: `["system.alert"]`,
		ConfigJSON: `{"url":"https://example.test/webhook"}`,
	}).Error)

	err := outbox.Enqueue(alert.OutboxEvent{
		Type:      "system.alert",
		Level:     string(alert.LevelCritical),
		Title:     "Payment failed",
		Message:   "callback failed",
		Fields:    map[string]string{"order_no": "ORD-1"},
		Timestamp: time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC),
		Source:    "hexlm-test",
	})

	require.NoError(t, err)
	var delivery models.WebhookDelivery
	require.NoError(t, db.Where("channel_id = ?", "alert-channel").First(&delivery).Error)
	require.Equal(t, "system.alert", delivery.EventType)
	require.Equal(t, models.WebhookLevelCritical, delivery.Level)
	require.Contains(t, delivery.PayloadJSON, "Payment failed")
	require.Contains(t, delivery.PayloadJSON, "ORD-1")
}

func setupBootstrapWebhookDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.WebhookChannel{}, &models.WebhookDelivery{}))
	return db
}
