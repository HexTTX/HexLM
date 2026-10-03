package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// AgentRateStep is one tier of an agent's rate ladder: the net sales of a period that reach it,
// the commission rate it pays and the line below which the tier is not held. Amounts are in fen,
// the rate in basis points; the first tier starts at zero and has no keep line.
type AgentRateStep struct {
	ThresholdMinor int64 `json:"threshold_minor"`
	RateBps        int64 `json:"rate_bps"`
	KeepMinor      int64 `json:"keep_minor"`
}

// AgentRateLadder is an agent's tiers from the lowest up, stored as JSON.
type AgentRateLadder []AgentRateStep

// Scan reads the ladder from its JSON column; an empty column is an empty ladder.
func (l *AgentRateLadder) Scan(value any) error {
	var raw []byte
	switch typed := value.(type) {
	case nil:
		*l = AgentRateLadder{}
		return nil
	case []byte:
		raw = typed
	case string:
		raw = []byte(typed)
	default:
		return errors.New("agent rate ladder: unsupported column type")
	}
	if len(raw) == 0 {
		*l = AgentRateLadder{}
		return nil
	}
	return json.Unmarshal(raw, l)
}

// Value writes the ladder as JSON.
func (l AgentRateLadder) Value() (driver.Value, error) {
	if l == nil {
		return "[]", nil
	}
	raw, err := json.Marshal(l)
	return string(raw), err
}

// AgentTermsMaxSteps caps a rate ladder.
const AgentTermsMaxSteps = 5

// AgentTerms are an agent's business terms: the rate ladder his commission follows and, for a
// wholesaler, the discount and the least cards a wholesale order takes. One row per agent; an
// agent without one has no ladder and earns nothing.
type AgentTerms struct {
	AgentID    string          `gorm:"primaryKey;size:36;column:agent_id" json:"agent_id"`
	RateLadder AgentRateLadder `gorm:"type:text;column:rate_ladder" json:"rate_ladder"`
	// What a wholesaler pays of the list price, in basis points: 8000 is 80%. Empty means no
	// wholesale order can be made for him.
	WholesaleDiscountBps *int64    `gorm:"column:wholesale_discount_bps" json:"wholesale_discount_bps"`
	WholesaleMinQty      *int64    `gorm:"column:wholesale_min_qty" json:"wholesale_min_qty"`
	UpdatedBy            string    `gorm:"size:36;not null;default:'';column:updated_by" json:"updated_by"`
	UpdatedAt            time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of agent terms.
func (AgentTerms) TableName() string {
	return "agent_terms"
}

// Defaults of an owner's agent program when he never saved one.
const (
	AgentProgramRenewWindowDaysDefault = 90
	AgentProgramZeroStreakLimitDefault = 3
)

// AgentProgram is how an owner runs his agents: the currency grades count in, how many periods
// without sales stop an agent's links and how long a brought customer's in-app orders still count
// for the agent who brought him. One row per owner.
type AgentProgram struct {
	UserID          string    `gorm:"primaryKey;size:36;column:user_id" json:"user_id"`
	Currency        string    `gorm:"size:3;not null;default:'CNY';column:currency" json:"currency"`
	ZeroStreakLimit int       `gorm:"not null;column:zero_streak_limit" json:"zero_streak_limit"`
	RenewWindowDays int       `gorm:"not null;column:renew_window_days" json:"renew_window_days"`
	UpdatedBy       string    `gorm:"size:36;not null;default:'';column:updated_by" json:"updated_by"`
	UpdatedAt       time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of agent programs.
func (AgentProgram) TableName() string {
	return "agent_programs"
}
