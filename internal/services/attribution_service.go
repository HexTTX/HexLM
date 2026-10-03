package services

import (
	"errors"
	"slices"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// RenewWindow is the renewal window an identity is in on a line: the agent of
// the latest source that opened it, from that moment for the days the owner's program sets now.
type RenewWindow struct {
	AgentID   string `json:"agent_id"`
	AgentName string `json:"agent_name"`
	// The agent is in the active state; a window of an agent who is not records nothing.
	AgentActive bool      `json:"agent_active"`
	Since       time.Time `json:"since"`
	Until       time.Time `json:"until"`
}

// What a source does to the window.
const (
	attributionPaidAgent  = iota // a paid card of an agent: opens the window, latest wins
	attributionTrialAgent        // an agent's trial card: opens it only for someone who never paid
	attributionPaidOnly          // the owner's paid card or a paid order: marks the identity as paying
)

type attributionEvent struct {
	At      time.Time
	Kind    int
	AgentID string
}

type attributionRedemption struct {
	RedeemedAt    time.Time
	Channel       string
	SoldByAgentID *string
	BuyerAgentID  *string
}

// renewWindowDays is the window length of a line: its owner's program now, the default when he
// never saved one.
func renewWindowDays(db *gorm.DB, appID string) (int, error) {
	var app models.App
	if err := db.Unscoped().Select("user_id").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return 0, err
	}
	var program models.AgentProgram
	err := db.Where("user_id = ?", app.UserID).Take(&program).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && program.RenewWindowDays < 1) {
		return models.AgentProgramRenewWindowDaysDefault, nil
	}
	return program.RenewWindowDays, err
}

// attributionEvents lists what bears on an identity's window on a line, oldest first: the cards he
// redeemed that were not revoked, and his fulfilled paid orders (decisions PaidBefore,
// AttributionGaps).
func attributionEvents(db *gorm.DB, appID, endUserID string, now time.Time) ([]attributionEvent, error) {
	var redemptions []attributionRedemption
	if err := db.Table("redeem_codes").
		Select("redeem_codes.redeemed_at, purchases.channel, purchases.sold_by_agent_id, purchases.buyer_agent_id").
		Joins("JOIN purchases ON purchases.purchase_id = redeem_codes.purchase_id").
		Where("redeem_codes.app_id = ? AND redeem_codes.redeemed_by_end_user_id = ? AND redeem_codes.redeemed_at IS NOT NULL", appID, endUserID).
		Where("redeem_codes.revoked_at IS NULL AND redeem_codes.redeemed_at <= ? AND purchases.status <> ?", now, models.PurchaseStatusRefunded).
		Order("redeem_codes.redeemed_at, redeem_codes.redeem_code_id").Scan(&redemptions).Error; err != nil {
		return nil, err
	}
	events := make([]attributionEvent, 0, len(redemptions))
	for _, redemption := range redemptions {
		switch redemption.Channel {
		case models.PurchaseChannelStore:
			if redemption.SoldByAgentID != nil && *redemption.SoldByAgentID != "" {
				events = append(events, attributionEvent{At: redemption.RedeemedAt, Kind: attributionPaidAgent, AgentID: *redemption.SoldByAgentID})
			} else {
				events = append(events, attributionEvent{At: redemption.RedeemedAt, Kind: attributionPaidOnly})
			}
		case models.PurchaseChannelWholesale:
			if redemption.BuyerAgentID != nil && *redemption.BuyerAgentID != "" {
				events = append(events, attributionEvent{At: redemption.RedeemedAt, Kind: attributionPaidAgent, AgentID: *redemption.BuyerAgentID})
			}
		case models.PurchaseChannelIssue:
			if redemption.SoldByAgentID != nil && *redemption.SoldByAgentID != "" {
				events = append(events, attributionEvent{At: redemption.RedeemedAt, Kind: attributionTrialAgent, AgentID: *redemption.SoldByAgentID})
			}
		}
		// Cards of in-app and console orders count through their orders below.
	}
	var orders []models.Purchase
	if err := db.Select("fulfilled_at").
		Where("app_id = ? AND end_user_id = ? AND channel IN ? AND status = ? AND amount_minor > 0 AND fulfilled_at IS NOT NULL AND fulfilled_at <= ?",
			appID, endUserID, []string{models.PurchaseChannelInApp, models.PurchaseChannelDirect}, models.PurchaseStatusFulfilled, now).
		Find(&orders).Error; err != nil {
		return nil, err
	}
	for _, order := range orders {
		events = append(events, attributionEvent{At: *order.FulfilledAt, Kind: attributionPaidOnly})
	}
	slices.SortStableFunc(events, func(a, b attributionEvent) int { return a.At.Compare(b.At) })
	return events, nil
}

// renewWindowOf works out the window an identity is in at now: a paid agent card
// opens it for that agent, the latest one winning; an agent's trial card opens it only for someone
// who never paid and only when no window is open; the owner's cards and paid orders neither open
// nor close it. Nil when there is no window or it has run out.
func renewWindowOf(db *gorm.DB, appID, endUserID string, now time.Time) (*RenewWindow, error) {
	if endUserID == "" {
		return nil, nil
	}
	events, err := attributionEvents(db, appID, endUserID, now)
	if err != nil {
		return nil, err
	}
	// Most identities never came through an agent: no need to read the program.
	if !slices.ContainsFunc(events, func(event attributionEvent) bool { return event.AgentID != "" }) {
		return nil, nil
	}
	days, err := renewWindowDays(db, appID)
	if err != nil {
		return nil, err
	}
	length := time.Duration(days) * 24 * time.Hour
	paid := false
	owner, since := "", time.Time{}
	for _, event := range events {
		switch event.Kind {
		case attributionPaidAgent:
			owner, since, paid = event.AgentID, event.At, true
		case attributionPaidOnly:
			paid = true
		case attributionTrialAgent:
			open := owner != "" && event.At.Before(since.Add(length))
			if !paid && !open {
				owner, since = event.AgentID, event.At
			}
		}
	}
	if owner == "" || !now.Before(since.Add(length)) {
		return nil, nil
	}
	window := &RenewWindow{AgentID: owner, Since: since, Until: since.Add(length)}
	var agent models.Agent
	err = db.Unscoped().Select("agent_id", "name", "status", "deleted_at").Where("agent_id = ?", owner).Take(&agent).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err == nil {
		window.AgentName = agent.Name
		window.AgentActive = agent.Status == models.AgentStatusActive && !agent.DeletedAt.Valid
	}
	return window, nil
}

// InAppAgentFor names the agent an in-app order is recorded for at now: the agent of the window the
// identity is in, when he is active; nobody otherwise, and no earlier window is looked for.
func InAppAgentFor(db *gorm.DB, appID, endUserID string, now time.Time) (*string, error) {
	window, err := renewWindowOf(selectServiceDB(db), appID, endUserID, now)
	if err != nil || window == nil || !window.AgentActive {
		return nil, err
	}
	agentID := window.AgentID
	return &agentID, nil
}

// RenewWindowOf reads the window an identity is in now, for the owner's user page.
func (s *EndUserAdminService) RenewWindowOf(appID, endUserID string, now time.Time) (*RenewWindow, error) {
	return renewWindowOf(s.db, appID, endUserID, now)
}
