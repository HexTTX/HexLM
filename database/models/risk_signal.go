package models

import "time"

// Signal types a RiskSignal row can carry.
const (
	// SignalPinMismatch is a client reporting a server certificate pin that differs from the
	// line's; ReportedPin holds what it saw.
	SignalPinMismatch = "pin_mismatch"
	// SignalFailStreak is one judgment that a session sent too many undecryptable frames in a row.
	SignalFailStreak = "fail_streak"
	// The scored signals the server sees for itself.
	SignalConcurrentDevice = "concurrent_device"
	SignalReqPattern       = "req_pattern"
	SignalGeoJump          = "geo_jump"
	SignalLinkDensity      = "link_density"
	SignalPaymentRisk      = "payment_risk"
)

// Risk tags an enforcement is raised under: a protocol anomaly streak, or the trust score falling
// through a tier, as over-quota use or as machine traffic.
const (
	EnforceTagProtocolAnomaly = "protocol_anomaly"
	EnforceTagQuotaAbuse      = "quota_abuse"
	EnforceTagBotTraffic      = "bot_traffic"
)

// RiskSignal is one piece of risk evidence about an identity. Rows are written once and only
// ever get OverturnedAt set; the retention job deletes them after risk.signal_retention_days.
type RiskSignal struct {
	SignalID   string `gorm:"primaryKey;size:36;column:signal_id" json:"signal_id"`
	AppID      string `gorm:"size:36;not null;index:idx_risk_signals_app_user,priority:1;column:app_id" json:"app_id"`
	SignalType string `gorm:"size:32;not null;column:signal_type" json:"signal_type"`
	// EndUserID is cleared when the identity is erased; the evidence itself stays.
	EndUserID *string `gorm:"size:36;index:idx_risk_signals_app_user,priority:2;column:end_user_id" json:"end_user_id,omitempty"`
	// DeviceID is only set by device signals.
	DeviceID     *string    `gorm:"size:36;column:device_id" json:"device_id,omitempty"`
	OccurredAt   time.Time  `gorm:"not null;index:idx_risk_signals_app_user,priority:3;index:idx_risk_signals_occurred;column:occurred_at" json:"occurred_at"`
	OverturnedAt *time.Time `gorm:"column:overturned_at" json:"overturned_at,omitempty"`
	ReportedPin  *string    `gorm:"size:128;column:reported_pin" json:"reported_pin,omitempty"`
}

// TableName returns the table of risk signals.
func (RiskSignal) TableName() string {
	return "risk_signals"
}
