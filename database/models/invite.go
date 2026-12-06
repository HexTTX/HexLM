package models

import "time"

// Bounds of a line's monthly invite rewards per inviter: the default and the most a line may set.
const (
	InviteMonthlyCapDefault = 5
	InviteMonthlyCapMax     = 100
)

// What became of the invite reward of one invited identity. Only an issued reward
// has a card; the others record why none went out.
const (
	InviteRewardIssued     = "Issued"
	InviteRewardCapFull    = "CapFull"
	InviteRewardMonthFull  = "MonthFull"
	InviteRewardSameDevice = "SameDevice"
)

// InviteReward is the reward an inviter got, or did not get, for one invited identity's first
// payment. InviteeID is unique, so a later payment never rewards again.
type InviteReward struct {
	RewardID  string `gorm:"primaryKey;size:36;column:reward_id" json:"reward_id"`
	AppID     string `gorm:"size:36;not null;column:app_id" json:"app_id"`
	InviterID string `gorm:"size:36;not null;index:idx_invite_rewards_inviter_created,priority:1;column:inviter_id" json:"inviter_id"`
	InviteeID string `gorm:"size:36;not null;uniqueIndex:idx_invite_rewards_invitee;column:invitee_id" json:"invitee_id"`
	Status    string `gorm:"size:16;not null;column:status" json:"status"`
	// PurchaseID is the zero-amount purchase that batches the reward card; issued rewards only.
	PurchaseID *string `gorm:"size:18;column:purchase_id" json:"purchase_id,omitempty"`
	// TriggerPurchaseID is the invitee's paid purchase that triggered this reward, allowing a
	// refund of that purchase to claw back the reward card.
	TriggerPurchaseID *string   `gorm:"size:36;index:idx_invite_rewards_trigger_purchase_id;column:trigger_purchase_id" json:"trigger_purchase_id,omitempty"`
	CreatedAt         time.Time `gorm:"not null;index:idx_invite_rewards_inviter_created,priority:2;column:created_at" json:"created_at"`
}

// TableName returns the table of invite rewards.
func (InviteReward) TableName() string {
	return "invite_rewards"
}
