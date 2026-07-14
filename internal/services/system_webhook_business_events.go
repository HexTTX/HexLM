package services

import (
	"time"

	"hexlm/database/models"
)

const SystemWebhookBusinessEventVersion = "v1"

const (
	SystemWebhookEventUserRegistered   = "user.registered"
	SystemWebhookEventUserDisabled     = "user.disabled"
	SystemWebhookEventPaymentSucceeded = "payment.succeeded"
)

func NewSystemWebhookBusinessEvent(eventType, subject, title, message string, data map[string]string) SystemWebhookEvent {
	now := time.Now()
	return SystemWebhookEvent{
		Version:    SystemWebhookBusinessEventVersion,
		Type:       eventType,
		Subject:    subject,
		Level:      models.WebhookLevelInfo,
		Title:      title,
		Message:    message,
		Fields:     data,
		Data:       data,
		Timestamp:  now,
		OccurredAt: now,
		Source:     "HexLM",
	}
}

func (s *SystemWebhookService) PublishBusinessEvent(event SystemWebhookEvent) error {
	if event.Version == "" {
		event.Version = SystemWebhookBusinessEventVersion
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now()
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = event.OccurredAt
	}
	if event.Fields == nil {
		event.Fields = event.Data
	}
	if event.Data == nil {
		event.Data = event.Fields
	}
	_, err := s.EnqueueEvent(event)
	return err
}
