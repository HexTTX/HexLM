/******************************************************************************
 *  File: internal/services/system_webhook_business_events.go
 *  Description: Business service for system / webhook, exposing NewSystemWebhookBusinessEvent
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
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
	"time"

	"hexlm/database/models"
)

const SystemWebhookBusinessEventVersion = "v1"

const (
	SystemWebhookEventUserRegistered = "user.registered"
	SystemWebhookEventUserDisabled   = "user.disabled"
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
