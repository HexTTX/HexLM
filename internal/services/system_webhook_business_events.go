/******************************************************************************
 *  File: internal/services/system_webhook_business_events.go
 *  Description: Business service for system / webhook, exposing NewSystemWebhookBusinessEvent, PublishShopOrderEvent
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
	"errors"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

var ErrInvalidShopOrderEvent = errors.New("invalid shop order webhook event")

const SystemWebhookBusinessEventVersion = "v1"

const (
	SystemWebhookEventUserRegistered         = "user.registered"
	SystemWebhookEventUserDisabled           = "user.disabled"
	SystemWebhookEventPaymentSucceeded       = "payment.succeeded"
	SystemWebhookEventShopDelivered          = "order.delivered"
	SystemWebhookEventShopFulfillmentFailed  = "order.fulfillment_failed"
	SystemWebhookEventShopNotificationFailed = "order.notification_failed"
	SystemWebhookEventShopRefunded           = "order.refunded"
	SystemWebhookEventShopRefundFailed       = "order.refund_failed"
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

// PublishShopOrderEvent deliberately contains operational identifiers and
// state only. Guest contact data, access credentials, and card codes stay
// inside the dedicated SMTP/authorized-order boundaries.
func PublishShopOrderEvent(db *gorm.DB, eventType string, order *models.Order, state string) error {
	if db == nil || order == nil || order.AppID == "" || order.OrderID == "" {
		return ErrInvalidShopOrderEvent
	}
	event := NewSystemWebhookBusinessEvent(
		eventType,
		"shop-order:"+order.OrderID,
		"商城订单状态更新",
		"商城订单状态已更新，请在后台订单管理中查看。",
		map[string]string{"app_id": order.AppID, "order_id": order.OrderID, "order_status": state},
	)
	return NewSystemWebhookService(db).PublishBusinessEvent(event)
}
