package services

import (
	"errors"
	"slices"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// lineFeatures is what a line's feature set is made of, read once: the main line's own codes,
// its editions from lowest to highest and the bundle of each TIME tier. Both the rights a terminal
// gets and the daily level settlement work out an identity's features from it.
type lineFeatures struct {
	base     []string
	editions []models.Edition
	tiers    map[string][]string
}

func loadLineFeatures(db *gorm.DB, appID string) (*lineFeatures, error) {
	line := &lineFeatures{tiers: map[string][]string{}}
	var base models.EditionBase
	err := db.Where("app_id = ?", appID).Take(&base).Error
	switch {
	case err == nil:
		line.base = splitFeatCodes(base.FeatCodes)
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, err
	}
	if err := db.Where("app_id = ?", appID).Order("edition_rank").Find(&line.editions).Error; err != nil {
		return nil, err
	}
	var tiers []models.TierFeatureMap
	if err := db.Where("app_id = ?", appID).Find(&tiers).Error; err != nil {
		return nil, err
	}
	for _, tier := range tiers {
		line.tiers[tier.Tier] = splitFeatCodes(tier.FeatCodes)
	}
	return line, nil
}

func (l *lineFeatures) edition(id string) *models.Edition {
	for i := range l.editions {
		if l.editions[i].EditionID == id {
			return &l.editions[i]
		}
	}
	return nil
}

// rankOf is the rank of the edition in effect; the main line, or an edition that is gone, is 0.
func (l *lineFeatures) rankOf(entitlement *models.Entitlement) int {
	if id := entitlement.ActiveEditionID; id != nil && *id != "" {
		if edition := l.edition(*id); edition != nil {
			return edition.Rank
		}
	}
	return 0
}

// upTo returns the codes of the editions at or below rank.
func (l *lineFeatures) upTo(rank int) []string {
	var codes []string
	for _, edition := range l.editions {
		if edition.Rank <= rank {
			codes = append(codes, splitFeatCodes(edition.FeatCodes)...)
		}
	}
	return codes
}

// featureInput is what an identity holds that its feature set depends on.
type featureInput struct {
	entitlement *models.Entitlement
	timeBilled  bool
	// level is the identity's settled level; trials are its level trials, ended ones included.
	level  int
	trials []models.LevelTrial
}

// effective works out an identity's feature set at now: the features bought outright and the main
// line's, those of the edition in effect and every edition below it, and on a time-billed line the
// bundle of its TIME tier. A level trial adds the trial edition and every edition below it until
// the trial ends; a level that reaches a beta edition's threshold adds that beta edition's own
// codes. On a time-billed line the editions, the bundle, trials and betas count
// only while the time runs and is not frozen.
func (l *lineFeatures) effective(in featureInput, now time.Time) []string {
	features := append(splitFeatCodes(in.entitlement.FeatCodes), l.base...)
	running := !in.timeBilled || EntitlementTimeActive(in.entitlement, now)
	if running {
		if rank := l.rankOf(in.entitlement); rank > 0 {
			features = append(features, l.upTo(rank)...)
		}
		if in.timeBilled {
			features = append(features, l.tiers[in.entitlement.ActiveTier]...)
		}
		for _, trial := range in.trials {
			if edition := l.edition(trial.EditionID); edition != nil && trial.EndsAt.After(now) {
				features = append(features, l.upTo(edition.Rank)...)
			}
		}
		for _, edition := range l.editions {
			if edition.Kind == models.EditionKindBeta && edition.BetaMinLevel > 0 && in.level >= edition.BetaMinLevel {
				features = append(features, splitFeatCodes(edition.FeatCodes)...)
			}
		}
	}
	slices.Sort(features)
	return slices.Compact(features)
}
