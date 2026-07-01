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
