/******************************************************************************
 *  File: internal/bootstrap/alert_webhook_outbox.go
 *  Description: Startup bootstrap for alert / webhook, providing systemWebhookAlertOutbox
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
	"hexlm/internal/kit/alert"
	"hexlm/internal/services"
)

type systemWebhookAlertOutbox struct {
	service *services.SystemWebhookService
}

func (o systemWebhookAlertOutbox) Enqueue(event alert.OutboxEvent) error {
	_, err := o.service.EnqueueEvent(services.SystemWebhookEvent{
		Type:      event.Type,
		Level:     event.Level,
		Title:     event.Title,
		Message:   event.Message,
		Fields:    event.Fields,
		Timestamp: event.Timestamp,
		Source:    event.Source,
	})
	return err
}
