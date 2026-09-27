/******************************************************************************
 *  File: internal/services/system_webhook_persistence_edge_coverage_test.go
 *  Description: Supplementary coverage tests for system_webhook_persistence_edge
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestSystemWebhookServiceTestChannelReturnsPersistenceFailure(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	channel := models.WebhookChannel{
		ChannelID: "webhook-persistence-failure",
		Provider:  models.WebhookProviderGeneric,
		Enabled:   true,
		Status:    models.WebhookChannelStatusActive,
	}
	require.NoError(t, db.Create(&channel).Error)

	service := NewSystemWebhookService(db)
	service.SetDispatcher(webhookDispatchFunc(func(models.WebhookChannel, SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
		return SystemWebhookDispatchResult{Success: true, StatusCode: 200}, nil
	}))
	require.NoError(t, db.Migrator().DropTable(&models.WebhookDelivery{}))

	_, err := service.TestChannel(channel.ChannelID, time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC))
	require.Error(t, err)
	require.Contains(t, err.Error(), "webhook_deliveries")

	var stored models.WebhookChannel
	require.NoError(t, db.Where("channel_id = ?", channel.ChannelID).First(&stored).Error)
	require.Nil(t, stored.LastTestAt)
	require.Empty(t, stored.LastError)
}
