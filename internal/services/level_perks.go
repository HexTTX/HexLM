package services

import (
	"errors"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// levelPerk is what an identity's level takes off one price row bought in the app: the level
// discount or the upgrade discount, whichever is cheaper. bps is the share of the price paid, in
// basis points; the zero value takes nothing off.
type levelPerk struct {
	kind string
	bps  int64
}

// levelPerks is what decides an identity's level perks on a line (decisions LevelPerksNow,
// LevelPerkGaps): the line's level settings, the identity's level, the rank of the edition it
// holds and whether its time runs.
type levelPerks struct {
	policy   models.LevelPolicy
	level    int
	editions map[string]models.Edition
	heldRank int
	running  bool
}

// loadLevelPerks reads what decides an identity's level perks on its line now. A line that keeps
// no user levels gives none, and neither does an enterprise identity.
func loadLevelPerks(db *gorm.DB, app *models.App, identity *Identity, now time.Time) (*levelPerks, error) {
	if identity.Credential.OrganizationID != nil || identity.EndUser.Level <= 0 {
		return nil, nil
	}
	var policy models.LevelPolicy
	err := db.Where("app_id = ?", app.AppID).Take(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rows []models.Edition
	if err := db.Where("app_id = ?", app.AppID).Find(&rows).Error; err != nil {
		return nil, err
	}
	perks := &levelPerks{policy: policy, level: identity.EndUser.Level, editions: make(map[string]models.Edition, len(rows))}
	for _, row := range rows {
		perks.editions[row.EditionID] = row
	}
	entitlement := &identity.Entitlement
	if id := entitlement.ActiveEditionID; id != nil {
		perks.heldRank = perks.editions[*id].Rank
	}
	perks.running = app.BillingMode == models.BillingModePoints || EntitlementTimeActive(entitlement, now)
	return perks, nil
}

// on is the perk the identity gets on one row. A main line row takes the line's level discount;
// an edition row takes the edition's level discount, or its upgrade discount when the identity's
// time runs on a lower edition, whichever is cheaper.
func (p *levelPerks) on(row *models.Pricing) levelPerk {
	best := levelPerk{}
	if p == nil {
		return best
	}
	take := func(kind string, from, rate int) {
		bps := int64(rate) * 100
		if from > 0 && p.level >= from && rate > 0 && rate < 100 && (best.kind == "" || bps < best.bps) {
			best = levelPerk{kind: kind, bps: bps}
		}
	}
	if row.EditionID == "" {
		take(models.PurchasePerkLevel, p.policy.MainDiscountLevel, p.policy.MainDiscountRate)
		return best
	}
	edition, ok := p.editions[row.EditionID]
	if !ok || edition.Kind != models.EditionKindSale {
		return best
	}
	take(models.PurchasePerkLevel, edition.DiscountLevel, edition.DiscountRate)
	if p.running && edition.Rank > p.heldRank {
		take(models.PurchasePerkUpgrade, edition.UpgradeLevel, edition.UpgradeRate)
	}
	return best
}
