package models

import "time"

// AgentPeriod is one agent's result for one month: the net sales of his team that
// month, the grade it left him in and the streaks that move grades and stop links. Written once
// when the month is over and never changed.
type AgentPeriod struct {
	PeriodID string `gorm:"primaryKey;size:36;column:period_id" json:"period_id"`
	AgentID  string `gorm:"size:36;not null;uniqueIndex:idx_agent_periods_agent_start,priority:1;column:agent_id" json:"agent_id"`
	Currency string `gorm:"size:3;not null;default:'CNY';column:currency" json:"currency"`
	// In fen: his own and his downlines' sales and wholesale buys, less their refunds.
	NetGMVMinor int64 `gorm:"not null;column:net_gmv_minor" json:"net_gmv_minor"`
	// The grade on his ladder counted from 1; 0 when he had no ladder. Commissions read the rate of
	// this grade on his ladder as it stands when they accrue.
	Grade int `gorm:"not null;column:grade" json:"grade"`
	// The rate of that grade when the row was written, kept for the record.
	NextRateBps int64 `gorm:"not null;column:next_rate_bps" json:"next_rate_bps"`
	LowStreak   int   `gorm:"not null;column:low_streak" json:"low_streak"`
	ZeroStreak  int   `gorm:"not null;column:zero_streak" json:"zero_streak"`
	// The first instant of the month in the business time zone.
	PeriodStart time.Time `gorm:"not null;uniqueIndex:idx_agent_periods_agent_start,priority:2;column:period_start" json:"period_start"`
	CreatedAt   time.Time `gorm:"not null;column:created_at" json:"created_at"`
}

// TableName returns the table of agent periods.
func (AgentPeriod) TableName() string {
	return "agent_periods"
}
