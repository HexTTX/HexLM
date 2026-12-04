package config

import "time"

// ReachConfig holds the send guards of in-client messages and the lead of the scene reminders.
type ReachConfig struct {
	// PromoPerDay is how many promotional messages one identity may get in 24 hours; mandatory
	// ones do not count.
	PromoPerDay int `yaml:"promo_per_day"`
	// QuietDays is how long a scene stays quiet for an identity after it reached it.
	QuietDays int `yaml:"quiet_days"`
	// ExpiryLeadHours is how long before an expiry its reminder is written.
	ExpiryLeadHours int `yaml:"expiry_lead_hours"`
	// FreezeLeadHours is how long before a freeze ends its reminder is written; a freeze shorter
	// than twice the lead gets none.
	FreezeLeadHours int `yaml:"freeze_lead_hours"`
}

// PushMessageConfig holds the size and the lifetime of in-client messages.
type PushMessageConfig struct {
	// MaxChars is the longest message body, in characters.
	MaxChars int `yaml:"max_chars"`
	// MaxPending is how many unacknowledged messages one identity may hold.
	MaxPending int `yaml:"max_pending"`
	// ManualTTLDays is how long a message an owner sent keeps riding along unacknowledged.
	ManualTTLDays int `yaml:"manual_ttl_days"`
	// RetentionDays is how long a message is kept after it was acknowledged, withdrawn or lapsed.
	RetentionDays int `yaml:"retention_days"`
}

// Reach defaults and bounds. A configured value outside its bounds uses the default.
const (
	DefaultReachPromoPerDay     = 1
	DefaultReachQuietDays       = 7
	DefaultReachExpiryLeadHours = 72
	DefaultReachFreezeLeadHours = 24
	DefaultPushMaxChars         = 500
	DefaultPushMaxPending       = 20
	DefaultPushManualTTLDays    = 30
	DefaultPushRetentionDays    = 30
	maxReachLeadHours           = 60 * 24
	maxPushDays                 = 365
)

func reach() ReachConfig {
	cfg := Current()
	if cfg == nil {
		return ReachConfig{}
	}
	return cfg.Reach
}

func pushMessage() PushMessageConfig {
	cfg := Current()
	if cfg == nil {
		return PushMessageConfig{}
	}
	return cfg.PushMessage
}

// GetReachPromoPerDay returns how many promotional messages an identity may get in 24 hours.
func GetReachPromoPerDay() int {
	return boundedInt(reach().PromoPerDay, DefaultReachPromoPerDay, 1, 100)
}

// GetReachQuietSpan returns how long a scene stays quiet after it reached an identity.
func GetReachQuietSpan() time.Duration {
	return time.Duration(boundedInt(reach().QuietDays, DefaultReachQuietDays, 1, maxPushDays)) * 24 * time.Hour
}

// GetReachExpiryLead returns how long before an expiry its reminder is written.
func GetReachExpiryLead() time.Duration {
	return time.Duration(boundedInt(reach().ExpiryLeadHours, DefaultReachExpiryLeadHours, 1, maxReachLeadHours)) * time.Hour
}

// GetReachFreezeLead returns how long before a freeze ends its reminder is written.
func GetReachFreezeLead() time.Duration {
	return time.Duration(boundedInt(reach().FreezeLeadHours, DefaultReachFreezeLeadHours, 1, maxReachLeadHours)) * time.Hour
}

// GetPushMaxChars returns the longest message body in characters.
func GetPushMaxChars() int {
	return boundedInt(pushMessage().MaxChars, DefaultPushMaxChars, 1, 4000)
}

// GetPushMaxPending returns how many unacknowledged messages one identity may hold.
func GetPushMaxPending() int {
	return boundedInt(pushMessage().MaxPending, DefaultPushMaxPending, 1, 1000)
}

// GetPushManualTTL returns how long an owner's message keeps riding along unacknowledged.
func GetPushManualTTL() time.Duration {
	return time.Duration(boundedInt(pushMessage().ManualTTLDays, DefaultPushManualTTLDays, 1, maxPushDays)) * 24 * time.Hour
}

// GetPushRetention returns how long a finished message is kept.
func GetPushRetention() time.Duration {
	return time.Duration(boundedInt(pushMessage().RetentionDays, DefaultPushRetentionDays, 1, maxPushDays)) * 24 * time.Hour
}
