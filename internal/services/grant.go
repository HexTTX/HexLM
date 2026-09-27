package services

import (
	"errors"
	"fmt"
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
)

// Grant is what one purchase gives an identity. Seconds is set for TIME and Freeze, Coins for
// COIN; a Life grant sets Permanent instead of Seconds. Trial marks a free grant.
type Grant struct {
	Kind      GrantKind
	Tier      string
	Seconds   int64
	Permanent bool
	Coins     int64
	Trial     bool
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
// tiers by name (Life is permanent), "Time-Cstm:<minutes>", and COIN tiers with their coin
// count such as "King:1000". Rebind codes parse but are not redeemable onto an entitlement.
func ParseItemCode(itemCode string) (Grant, error) {
	name, amountText, hasAmount := strings.Cut(strings.TrimSpace(itemCode), ":")
	if name == "ReBind" {
		return Grant{}, ErrItemCodeNotRedeemable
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
	return Grant{}, fmt.Errorf("%w: %q", ErrItemCodeInvalid, itemCode)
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
