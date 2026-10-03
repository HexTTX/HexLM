package services

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"hexlm/database/models"
)

// GrantKind says which balance a grant adds to.
type GrantKind string

const (
	GrantTime   GrantKind = "time"
	GrantCoin   GrantKind = "coin"
	GrantFreeze GrantKind = "freeze"
	GrantFeat   GrantKind = "feat"
)

// Grant is what one purchase gives an identity. Seconds is set for TIME and Freeze, Coins for
// COIN and Feat for a bought feature; a Life grant sets Permanent instead of Seconds. Trial marks
// a free grant. EditionID is the edition a TIME or COIN purchase was for, empty for the main line.
type Grant struct {
	Kind      GrantKind
	Tier      string
	Seconds   int64
	Permanent bool
	Coins     int64
	Feat      string
	Trial     bool
	EditionID string
}

// timeItemCode is the item code a time grant is sold under, which edition conversion prices by.
func (grant Grant) timeItemCode() string {
	if grant.Tier == models.TimeTierCustom {
		return fmt.Sprintf("%s:%d", models.TimeTierCustom, grant.Seconds/60)
	}
	return grant.Tier
}

// Item code prefixes of a freeze, a bought feature, rebind codes and an ad: "Freeze:<days>",
// "Feat:<code>", "ReBind:<count>" and "Ad:<days>".
const (
	freezeItemPrefix = "Freeze"
	featItemPrefix   = "Feat"
	rebindItemPrefix = "ReBind"
	adItemPrefix     = "Ad"
)

// featCodePattern is the shape of a feature code, the same everywhere a line names one.
var featCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// ValidFeatCode reports whether code has the shape of a feature code.
func ValidFeatCode(code string) bool {
	return featCodePattern.MatchString(code)
}

// ErrItemCodeInvalid rejects an item code that names no known tier or carries a bad amount.
var ErrItemCodeInvalid = errors.New("invalid item code")

// ErrItemCodeNotRedeemable marks item codes that are real but not redeemed onto an entitlement
// here, such as rebind codes, which are spent during first authentication.
var ErrItemCodeNotRedeemable = errors.New("item code is not redeemable onto an entitlement")

const day = int64(24 * 60 * 60)

// Fixed TIME tiers and their lengths; the ranks order ActiveTier, which only goes up.
var timeTiers = map[string]struct {
	seconds int64
	rank    int
}{
	models.TimeTierCustom: {0, 0},
	models.TimeTierDays:   {1 * day, 1},
	models.TimeTierWeek:   {7 * day, 2},
	models.TimeTierMonth:  {30 * day, 3},
	models.TimeTierSeason: {90 * day, 4},
	models.TimeTierYear:   {365 * day, 5},
	models.TimeTierLife:   {0, 6},
}

// coinTierCustom is the COIN tier for an arbitrary coin count.
const coinTierCustom = "Coin-Cstm"

// COIN tiers; every one of them carries its coin count in the item code.
var coinTiers = map[string]bool{
	coinTierCustom: true, "King": true, "Star": true, "Diam": true, "Plat": true, "Gold": true, "Silv": true,
}

const maxGrantAmount = int64(1) << 40

// ParseItemCode reads what an item code grants, following the billing gear grammar: fixed TIME
// tiers by name (Life is permanent), "Time-Cstm:<minutes>", COIN tiers with their coin count such
// as "King:1000", "Freeze:<days>" and "Feat:<code>". Rebind codes parse but are not redeemable
// onto an entitlement.
func ParseItemCode(itemCode string) (Grant, error) {
	name, amountText, hasAmount := strings.Cut(strings.TrimSpace(itemCode), ":")
	switch name {
	case rebindItemPrefix:
		return Grant{}, ErrItemCodeNotRedeemable
	case featItemPrefix:
		if !hasAmount || !ValidFeatCode(amountText) {
			return Grant{}, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
		}
		return Grant{Kind: GrantFeat, Feat: amountText}, nil
	}
	amount := int64(0)
	if hasAmount {
		parsed, err := strconv.ParseInt(amountText, 10, 64)
		if err != nil || parsed <= 0 || parsed > maxGrantAmount {
			return Grant{}, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
		}
		amount = parsed
	}
	if tier, ok := timeTiers[name]; ok {
		switch {
		case name == models.TimeTierCustom && hasAmount:
			return Grant{Kind: GrantTime, Tier: name, Seconds: amount * 60}, nil
		case name == models.TimeTierLife && !hasAmount:
			return Grant{Kind: GrantTime, Tier: name, Permanent: true}, nil
		case name != models.TimeTierCustom && !hasAmount:
			return Grant{Kind: GrantTime, Tier: name, Seconds: tier.seconds}, nil
		}
		return Grant{}, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
	}
	if coinTiers[name] && hasAmount {
		return Grant{Kind: GrantCoin, Tier: name, Coins: amount}, nil
	}
	if name == freezeItemPrefix && hasAmount && amount <= maxGrantAmount/day {
		return Grant{Kind: GrantFreeze, Seconds: amount * day}, nil
	}
	return Grant{}, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
}

// ParseRebindCount reads how many rebind codes a rebind item code sells: "ReBind" is one,
// "ReBind:<n>" is n.
func ParseRebindCount(itemCode string) (int64, error) {
	name, countText, hasCount := strings.Cut(strings.TrimSpace(itemCode), ":")
	if name != rebindItemPrefix {
		return 0, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
	}
	if !hasCount {
		return 1, nil
	}
	count, err := strconv.ParseInt(countText, 10, 64)
	if err != nil || count <= 0 || count > maxGrantAmount {
		return 0, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
	}
	return count, nil
}

// ParseAdDays reads how many days an ad item code runs: "Ad:<days>". An ad
// grants nothing; the days only say what was sold.
func ParseAdDays(itemCode string) (int64, error) {
	name, daysText, hasDays := strings.Cut(strings.TrimSpace(itemCode), ":")
	if name != adItemPrefix || !hasDays {
		return 0, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
	}
	days, err := strconv.ParseInt(daysText, 10, 64)
	if err != nil || days <= 0 || days > maxGrantAmount/day {
		return 0, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
	}
	return days, nil
}

func (grant Grant) validate() error {
	switch grant.Kind {
	case GrantTime:
		if grant.Permanent {
			return nil
		}
		if _, ok := timeTiers[grant.Tier]; !ok || grant.Seconds <= 0 || grant.Seconds > maxGrantAmount {
			return fmt.Errorf("%w: time grant needs a tier and a positive length", ErrItemCodeInvalid)
		}
	case GrantCoin:
		if grant.Coins <= 0 || grant.Coins > maxGrantAmount {
			return fmt.Errorf("%w: coin grant needs a positive amount", ErrItemCodeInvalid)
		}
	case GrantFreeze:
		if grant.Seconds <= 0 || grant.Seconds > maxGrantAmount {
			return fmt.Errorf("%w: freeze grant needs a positive length", ErrItemCodeInvalid)
		}
	case GrantFeat:
		if !ValidFeatCode(grant.Feat) {
			return fmt.Errorf("%w: feature grant needs a feature code", ErrItemCodeInvalid)
		}
	default:
		return fmt.Errorf("%w: unknown grant kind %q", ErrItemCodeInvalid, grant.Kind)
	}
	return nil
}

// higherTimeTier returns whichever tier ranks higher; an empty current tier always loses.
func higherTimeTier(current, candidate string) string {
	if current == "" {
		return candidate
	}
	if timeTiers[candidate].rank > timeTiers[current].rank {
		return candidate
	}
	return current
}
