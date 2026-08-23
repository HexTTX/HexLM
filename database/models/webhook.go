/******************************************************************************
 *  File: database/models/webhook.go
 *  Description: Data models for webhook, providing WebhookChannel and related types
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

package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	WebhookProviderGeneric  = "generic"
	WebhookProviderTelegram = "telegram"
	WebhookProviderDingTalk = "dingtalk"
	WebhookProviderWeCom    = "wecom"
	WebhookProviderFeishu   = "feishu"
	WebhookProviderDiscord  = "discord"
	WebhookProviderBark     = "bark"
	WebhookProviderSlack    = "slack"
	WebhookProviderTeams    = "teams"
	WebhookProviderMatrix   = "matrix"
)

const (
	WebhookLevelInfo     = "info"
	WebhookLevelWarning  = "warning"
	WebhookLevelCritical = "critical"
)

const (
	WebhookChannelStatusActive   = "active"
	WebhookChannelStatusInactive = "inactive"
)

const (
	WebhookDeliveryStatusPending    = "pending"
	WebhookDeliveryStatusSuccess    = "success"
	WebhookDeliveryStatusFailed     = "failed"
	WebhookDeliveryStatusRetrying   = "retrying"
	WebhookDeliveryStatusProcessing = "processing"
)

// WebhookChannel stores a system-level outbound notification channel.
type WebhookChannel struct {
	ChannelID string         `gorm:"primaryKey;type:varchar(36);column:channel_id" json:"channel_id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	Name        string `gorm:"size:80;not null" json:"name"`
	Provider    string `gorm:"size:32;not null;index" json:"provider"`
	Enabled     bool   `gorm:"index" json:"enabled"`
	Status      string `gorm:"size:20;default:'active';index" json:"status"`
	MinLevel    string `gorm:"size:20;default:'warning';index" json:"min_level"`
	EventTypes  string `gorm:"type:text" json:"event_types"`
	ConfigJSON  string `gorm:"type:text;column:config_json" json:"config"`
	Description string `gorm:"size:255" json:"description"`
	SortOrder   int    `gorm:"default:0;column:sort_order" json:"sort_order"`

	MaxRetries           int    `gorm:"default:3;column:max_retries" json:"max_retries"`
	RetryStrategy        string `gorm:"size:20;default:'quadratic';column:retry_strategy" json:"retry_strategy"`
	RetryIntervalSeconds int    `gorm:"default:60;column:retry_interval_seconds" json:"retry_interval_seconds"`
	MaxRetryDelaySeconds int    `gorm:"default:0;column:max_retry_delay_seconds" json:"max_retry_delay_seconds"`

	CreatedBy string `gorm:"size:36;index" json:"created_by"`
	UpdatedBy string `gorm:"size:36;index" json:"updated_by"`

	LastTestAt *time.Time `json:"last_test_at"`
	LastError  string     `gorm:"type:text" json:"last_error"`
}

func (WebhookChannel) TableName() string {
	return "webhook_channels"
}

func (w *WebhookChannel) BeforeCreate(tx *gorm.DB) error {
	if w.ChannelID == "" {
		w.ChannelID = uuid.New().String()
	}
	if w.Status == "" {
		w.Status = WebhookChannelStatusActive
	}
	if w.MinLevel == "" {
		w.MinLevel = WebhookLevelWarning
	}
	if w.MaxRetries == 0 {
		w.MaxRetries = 3
	}
	if w.RetryStrategy == "" {
		w.RetryStrategy = "quadratic"
	}
	if w.RetryIntervalSeconds == 0 {
		w.RetryIntervalSeconds = 60
	}
	return nil
}

// WebhookDelivery records one outbound webhook delivery task/result.
type WebhookDelivery struct {
	DeliveryID string         `gorm:"primaryKey;type:varchar(36);column:delivery_id" json:"delivery_id"`
	CreatedAt  time.Time      `gorm:"index:idx_webhook_deliveries_status_created_at,priority:2" json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`

	ChannelID string `gorm:"size:36;index;not null" json:"channel_id"`
	EventType string `gorm:"size:80;index;not null" json:"event_type"`
	Level     string `gorm:"size:20;index;not null" json:"level"`
	Status    string `gorm:"size:20;index;index:idx_webhook_deliveries_status_created_at,priority:1;default:'pending'" json:"status"`

	PayloadJSON string `gorm:"type:text;column:payload_json" json:"payload"`

	Attempts    int        `gorm:"default:0" json:"attempts"`
	NextRetryAt *time.Time `json:"next_retry_at"`
	SentAt      *time.Time `json:"sent_at"`

	ClaimToken     string     `gorm:"size:36;column:claim_token;index" json:"-"`
	ClaimedAt      *time.Time `gorm:"column:claimed_at" json:"-"`
	ClaimExpiresAt *time.Time `gorm:"column:claim_expires_at;index" json:"-"`

	RequestSummary      string `gorm:"type:text" json:"request_summary"`
	ResponseStatus      int    `gorm:"default:0" json:"response_status"`
	ResponseBodyExcerpt string `gorm:"type:text" json:"response_body_excerpt"`
	ErrorMessage        string `gorm:"type:text" json:"error_message"`
}

func (WebhookDelivery) TableName() string {
	return "webhook_deliveries"
}

func (w *WebhookDelivery) BeforeCreate(tx *gorm.DB) error {
	if w.DeliveryID == "" {
		w.DeliveryID = uuid.New().String()
	}
	if w.Status == "" {
		w.Status = WebhookDeliveryStatusPending
	}
	return nil
}
