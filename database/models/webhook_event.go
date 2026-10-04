package models

import "time"

// The closed list of outbound events. A line's endpoint takes only the events
// it subscribes to; an event nobody subscribes to is never queued.
const (
	EventSessionOpened      = "SessionOpened"
	EventTimeExpiringSoon   = "TimeExpiringSoon"
	EventTimeExpired        = "TimeExpired"
	EventDeviceRebound      = "DeviceRebound"
	EventEnforcementApplied = "EnforcementApplied"
	EventPurchaseFulfilled  = "PurchaseFulfilled"
	EventAppealResolved     = "AppealResolved"
)

// EventTypes lists the outbound events in the order the console shows them.
var EventTypes = []string{
	EventSessionOpened, EventTimeExpiringSoon, EventTimeExpired, EventDeviceRebound,
	EventEnforcementApplied, EventPurchaseFulfilled, EventAppealResolved,
}

// WebhookConfig status: a disabled endpoint queues no new events, while the queued ones still go.
const (
	WebhookConfigActive   = "Active"
	WebhookConfigDisabled = "Disabled"
)

// WebhookDelivery status: waiting to go (or to be tried again), delivered, or dead after the last
// try failed.
const (
	WebhookDeliveryPending = "Pending"
	WebhookDeliveryDone    = "Done"
	WebhookDeliveryDead    = "Dead"
)

// WebhookConfig is a line's outbound event endpoint: one per line, kept by the
// line's owner.
type WebhookConfig struct {
	ConfigID string `gorm:"primaryKey;type:varchar(36);column:config_id" json:"config_id"`
	AppID    string `gorm:"type:varchar(36);not null;uniqueIndex:idx_webhook_configs_app;column:app_id" json:"app_id"`
	// EndpointURL is an https address on the public internet.
	EndpointURL string `gorm:"size:512;not null;column:endpoint_url" json:"endpoint_url"`
	// SigningSecret is sealed with the storage key; it is shown to the owner once, when made.
	SigningSecret string `gorm:"type:text;not null;column:signing_secret" json:"-"`
	// Events lists the subscribed event types, comma joined.
	Events string `gorm:"type:text;not null;column:events" json:"-"`
	Status string `gorm:"size:16;not null;column:status" json:"status"`
	// FailStreak counts failed tries in a row; at the breaker threshold the endpoint is paused
	// until PausedUntil, when one event probes it. A delivered event clears both.
	FailStreak  int        `gorm:"not null;default:0;column:fail_streak" json:"fail_streak"`
	PausedUntil *time.Time `gorm:"column:paused_until" json:"paused_until,omitempty"`
	CreatedAt   time.Time  `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt   time.Time  `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of outbound event endpoints.
func (WebhookConfig) TableName() string {
	return "webhook_configs"
}

// WebhookDelivery is one outbound event on its way to a line's endpoint. The
// event ID is the receiver's idempotency key and stays the same on every try.
type WebhookDelivery struct {
	EventID   string `gorm:"primaryKey;type:varchar(64);column:event_id" json:"event_id"`
	AppID     string `gorm:"type:varchar(36);not null;index:idx_webhook_event_deliveries_app_created,priority:1;column:app_id" json:"app_id"`
	ConfigID  string `gorm:"type:varchar(36);not null;index:idx_webhook_event_deliveries_config;column:config_id" json:"config_id"`
	EventType string `gorm:"size:32;not null;column:event_type" json:"event_type"`
	// Payload is the event's payload object as sent, SchemaVer included.
	Payload  string `gorm:"type:text;not null;column:payload" json:"-"`
	Attempts int    `gorm:"not null;default:0;column:attempts" json:"attempts"`
	Status   string `gorm:"size:16;not null;index:idx_webhook_event_deliveries_due,priority:1;column:status" json:"status"`
	// NextRetryAt is when a waiting event may go; empty means at once.
	NextRetryAt *time.Time `gorm:"index:idx_webhook_event_deliveries_due,priority:2;column:next_retry_at" json:"next_retry_at,omitempty"`
	// LastAttemptAt and LastResult tell the last try: the status code the endpoint answered, or
	// why the try failed.
	LastAttemptAt *time.Time `gorm:"column:last_attempt_at" json:"last_attempt_at,omitempty"`
	LastResult    string     `gorm:"size:255;not null;default:'';column:last_result" json:"last_result"`
	CreatedAt     time.Time  `gorm:"not null;index:idx_webhook_event_deliveries_app_created,priority:2;column:created_at" json:"created_at"`
}

// TableName returns the table of outbound events; the webhook_deliveries name stayed with the old
// alert table until 000094, so the events take their own.
func (WebhookDelivery) TableName() string {
	return "webhook_event_deliveries"
}
