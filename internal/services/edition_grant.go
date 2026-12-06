package services

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// ErrEditionNotApplicable: permanent time takes only a permanent grant of the same or a higher
// edition, and a lower edition's permanent grant cannot replace a higher edition still running.
// A card that hits this is not consumed.
var ErrEditionNotApplicable = errors.New("grant does not fit the permanent time or edition held")

// lineEdition is an edition of a line as grants see it; the main line is the zero value.
type lineEdition struct {
	id   string
	rank int
}

// lineEditionInTx reads an edition of the line. The main line, an empty ID and an edition that no
// longer exists all count as the main line, the way TerminalRightsFor treats them.
func lineEditionInTx(tx *gorm.DB, appID, editionID string) (lineEdition, error) {
	if editionID == "" {
		return lineEdition{}, nil
	}
	var edition models.Edition
	err := tx.Select("edition_id", "edition_rank").Where("app_id = ? AND edition_id = ?", appID, editionID).Take(&edition).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return lineEdition{}, nil
	}
	if err != nil {
		return lineEdition{}, err
	}
	return lineEdition{id: edition.EditionID, rank: edition.Rank}, nil
}

// heldEditionInTx reads the edition an entitlement holds. On time, an edition counts only while
// the time runs: it falls back to the main line when the time ends.
func heldEditionInTx(tx *gorm.DB, appID string, entitlement *models.Entitlement, onTime bool, now time.Time) (lineEdition, error) {
	if entitlement.ActiveEditionID == nil {
		return lineEdition{}, nil
	}
	if onTime && entitlement.ActiveTier != models.TimeTierLife && (entitlement.ExpiresAt == nil || !entitlement.ExpiresAt.After(now)) {
		return lineEdition{}, nil
	}
	return lineEditionInTx(tx, appID, *entitlement.ActiveEditionID)
}

func editionPointer(edition lineEdition) *string {
	if edition.id == "" {
		return nil
	}
	id := edition.id
	return &id
}

// editionTimeRatio says what one unit of time on from is worth on to. Shared tiers prefer the
// canonical month card and then the longest shared non-permanent tier before falling back to
// itemCode, preventing short-tier ratio arbitrage. When the editions share no tier, the ratio is
// derived from each edition's per-second unit price on its longest priced non-permanent tier,
// falling back to 1:1 only when either edition has no priced non-permanent tier.
func editionTimeRatio(tx *gorm.DB, appID string, from, to lineEdition, itemCode string) (num, den int64, err error) {
	var rows []models.Pricing
	err = tx.Select("item_code", "edition_id", "amount_minor").
		Where("app_id = ? AND item_type = ? AND edition_id IN ? AND amount_minor > 0", appID, models.ItemTypeTime, []string{from.id, to.id}).
		Find(&rows).Error
	if err != nil {
		return 0, 0, err
	}
	type tierPrice struct {
		amount  int64
		seconds int64
	}
	prices := map[string]map[string]tierPrice{from.id: {}, to.id: {}}
	for _, row := range rows {
		if grant, err := ParseItemCode(row.ItemCode); err == nil && grant.Kind == GrantTime && !grant.Permanent && grant.Seconds > 0 {
			prices[row.EditionID][row.ItemCode] = tierPrice{amount: row.AmountMinor, seconds: grant.Seconds}
		}
	}
	both := func(code string) bool {
		return prices[from.id][code].amount > 0 && prices[to.id][code].amount > 0
	}
	pick := ""
	if both(models.TimeTierMonth) {
		pick = models.TimeTierMonth
	} else {
		longest := int64(0)
		for code, entry := range prices[from.id] {
			if !both(code) {
				continue
			}
			if entry.seconds > longest || (entry.seconds == longest && code < pick) {
				pick, longest = code, entry.seconds
			}
		}
		if pick == "" && both(itemCode) {
			pick = itemCode
		}
	}
	if pick != "" {
		return prices[from.id][pick].amount, prices[to.id][pick].amount, nil
	}
	longestOf := func(entries map[string]tierPrice) (tierPrice, bool) {
		var best tierPrice
		bestCode := ""
		for code, entry := range entries {
			if entry.amount <= 0 || entry.seconds <= 0 {
				continue
			}
			if entry.seconds > best.seconds || (entry.seconds == best.seconds && (bestCode == "" || code < bestCode)) {
				best, bestCode = entry, code
			}
		}
		return best, bestCode != ""
	}
	fromBest, okFrom := longestOf(prices[from.id])
	toBest, okTo := longestOf(prices[to.id])
	if !okFrom || !okTo {
		return 1, 1, nil
	}
	// Ratio of unit prices (fromAmount/fromSeconds) / (toAmount/toSeconds).
	numBig := new(big.Int).Mul(big.NewInt(fromBest.amount), big.NewInt(toBest.seconds))
	denBig := new(big.Int).Mul(big.NewInt(toBest.amount), big.NewInt(fromBest.seconds))
	gcd := new(big.Int).GCD(nil, nil, numBig, denBig)
	if gcd.Sign() > 0 {
		numBig.Quo(numBig, gcd)
		denBig.Quo(denBig, gcd)
	}
	if maxBits := max(numBig.BitLen(), denBig.BitLen()); maxBits > 62 {
		shift := uint(maxBits - 62)
		numBig.Rsh(numBig, shift)
		denBig.Rsh(denBig, shift)
	}
	return max(numBig.Int64(), 1), max(denBig.Int64(), 1), nil
}

// maxConvertedTime caps converted time, so a lopsided price ratio cannot overflow an end time.
const maxConvertedTime = 100 * 365 * 24 * time.Hour

// maxDurationSeconds is the largest whole-second span representable as a positive time.Duration.
const maxDurationSeconds = math.MaxInt64 / int64(time.Second)

// secondsToDuration converts a positive whole-second count without int64 nanosecond overflow.
func secondsToDuration(seconds int64) (time.Duration, bool) {
	if seconds <= 0 || seconds > maxDurationSeconds {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

// scaleDuration returns d times num over den, whole milliseconds, the remainder dropped.
func scaleDuration(d time.Duration, num, den int64) time.Duration {
	if d <= 0 || num <= 0 || den <= 0 {
		return 0
	}
	ms := new(big.Int).Mul(big.NewInt(d.Milliseconds()), big.NewInt(num))
	ms.Quo(ms, big.NewInt(den))
	if !ms.IsInt64() || ms.Int64() > maxConvertedTime.Milliseconds() {
		return maxConvertedTime
	}
	return time.Duration(ms.Int64()) * time.Millisecond
}

// applyTimeGrantInTx lands time on an entitlement across editions. A
// higher edition takes over and the time left on the lower one is converted at the two editions'
// price ratio; time of a lower edition is converted to the edition held, which stays. Permanent
// time is not converted.
func applyTimeGrantInTx(tx *gorm.DB, appID string, entitlement *models.Entitlement, grant Grant, now time.Time) error {
	held, err := heldEditionInTx(tx, appID, entitlement, true, now)
	if err != nil {
		return err
	}
	target, err := lineEditionInTx(tx, appID, grant.EditionID)
	if err != nil {
		return err
	}
	if entitlement.ActiveTier == models.TimeTierLife {
		if !grant.Permanent || target.rank < held.rank {
			return ErrEditionNotApplicable
		}
		entitlement.ActiveEditionID = editionPointer(target)
		entitlement.FreezeUntil = nil
		return nil
	}
	// Time still to run starts after a running freeze, which the stored end already includes.
	base := now
	if entitlementFrozen(entitlement, now) {
		base = *entitlement.FreezeUntil
	}
	remaining := time.Duration(0)
	if entitlement.ExpiresAt != nil && entitlement.ExpiresAt.After(base) {
		remaining = entitlement.ExpiresAt.Sub(base)
	}
	if grant.Permanent {
		if target.rank < held.rank {
			return ErrEditionNotApplicable
		}
		entitlement.ActiveTier = models.TimeTierLife
		entitlement.ActiveEditionID = editionPointer(target)
		// Permanent time has no end to push, so a running freeze simply ends.
		entitlement.FreezeUntil = nil
		return nil
	}
	added, ok := secondsToDuration(grant.Seconds)
	if !ok {
		return fmt.Errorf("%w: time grant duration overflows", ErrItemCodeInvalid)
	}
	switch {
	case target.rank > held.rank:
		if remaining > 0 {
			num, den, err := editionTimeRatio(tx, appID, held, target, grant.timeItemCode())
			if err != nil {
				return err
			}
			remaining = scaleDuration(remaining, num, den)
		}
		entitlement.ActiveEditionID = editionPointer(target)
	case target.rank < held.rank:
		num, den, err := editionTimeRatio(tx, appID, target, held, grant.timeItemCode())
		if err != nil {
			return err
		}
		added = scaleDuration(added, num, den)
	default:
		entitlement.ActiveEditionID = editionPointer(target)
	}
	// Apply remaining and added separately so their sum cannot wrap int64 nanoseconds.
	end := base.Add(remaining).Add(added)
	entitlement.ExpiresAt = &end
	entitlement.ActiveTier = higherTimeTier(entitlement.ActiveTier, grant.Tier)
	return nil
}

// reclaimedTimeSeconds is how much time taking a grant back removes: the
// grant's own length, or, when the identity holds another edition now, that length converted from
// the grant's edition to the one held at the two editions' price ratio. The edition itself stays
// and runs out with the time.
func reclaimedTimeSeconds(tx *gorm.DB, appID string, entitlement *models.Entitlement, grant Grant, now time.Time) (int64, error) {
	held, err := heldEditionInTx(tx, appID, entitlement, true, now)
	if err != nil {
		return 0, err
	}
	bought, err := lineEditionInTx(tx, appID, grant.EditionID)
	if err != nil {
		return 0, err
	}
	if bought.id == held.id {
		return grant.Seconds, nil
	}
	num, den, err := editionTimeRatio(tx, appID, bought, held, grant.timeItemCode())
	if err != nil {
		return 0, err
	}
	span, ok := secondsToDuration(grant.Seconds)
	if !ok {
		span = maxConvertedTime
	}
	return int64(scaleDuration(span, num, den) / time.Second), nil
}

// dropEdition takes a permanent edition back: the identity falls back to the main line when the
// edition it holds is the one the grant gave. A higher edition bought
// since is left alone.
func dropEdition(entitlement *models.Entitlement, editionID string) {
	if editionID != "" && entitlement.ActiveEditionID != nil && *entitlement.ActiveEditionID == editionID {
		entitlement.ActiveEditionID = nil
	}
}

// applyCoinEditionInTx takes a bought coin line edition: it is permanent, so a higher one replaces
// the edition held and a lower one only adds its coins.
func applyCoinEditionInTx(tx *gorm.DB, appID string, entitlement *models.Entitlement, grant Grant, now time.Time) error {
	if grant.EditionID == "" {
		return nil
	}
	held, err := heldEditionInTx(tx, appID, entitlement, false, now)
	if err != nil {
		return err
	}
	target, err := lineEditionInTx(tx, appID, grant.EditionID)
	if err != nil {
		return err
	}
	if target.rank > held.rank {
		entitlement.ActiveEditionID = editionPointer(target)
	}
	return nil
}
