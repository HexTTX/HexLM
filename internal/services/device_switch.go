package services

import (
	"context"
	"errors"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Rebind settings of a line, as apps stores them.
const (
	RebindStrategyFree  = "free"
	RebindStrategyPaid  = "paid"
	RebindStrategyMixed = "mixed"
	RebindPaidDeduct    = "deduct"
	DeviceOverflowEvict = "evict"
)

// SwitchCharge is how a device switch was paid.
type SwitchCharge string

// Ways a device switch is paid.
const (
	SwitchFree     SwitchCharge = "free"
	SwitchCard     SwitchCharge = "card"
	SwitchExchange SwitchCharge = "exchange"
)

// SwitchRequest says how a new device may take the slot of the oldest one when the identity's
// device quota is full.
type SwitchRequest struct {
	// Confirmed is the user's consent given on the new device. Lines that evict need none.
	Confirmed bool
	// Card is a rebind card handed in with the sign-in, already found as one of the line.
	Card *models.RedeemCode
	// FreeBonus is what the edition in effect adds to the line's free switches per period.
	FreeBonus int
	// Restricted is set while a RestrictDevice enforcement runs on the identity: free switches are
	// closed, paid ones stay open.
	Restricted bool
}

// FreeSwitches is where an identity stands with its free switches at a moment.
type FreeSwitches struct {
	Quota       int
	Used        int
	PeriodStart time.Time
	// NextAt is when the switch interval allows the next free switch; zero when it already does.
	NextAt time.Time
}

// Left is how many free switches the period still has.
func (f FreeSwitches) Left() int {
	if f.Used >= f.Quota {
		return 0
	}
	return f.Quota - f.Used
}

func periodUnitStart(unit string, t time.Time) time.Time {
	t = biztime.ToBizTime(t)
	switch unit {
	case "quarter":
		return time.Date(t.Year(), (t.Month()-1)/3*3+1, 1, 0, 0, 0, 0, t.Location())
	case "year":
		return time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, t.Location())
	default:
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	}
}

func addPeriodUnits(unit string, t time.Time, n int) time.Time {
	switch unit {
	case "quarter":
		return t.AddDate(0, 3*n, 0)
	case "year":
		return t.AddDate(n, 0, 0)
	default:
		return t.AddDate(0, n, 0)
	}
}

func addSwitchInterval(unit string, t time.Time, n int) time.Time {
	switch unit {
	case "week":
		return t.AddDate(0, 0, 7*n)
	case "month":
		return t.AddDate(0, n, 0)
	default:
		return t.AddDate(0, 0, n)
	}
}

// FreeSwitchesAt works out the free switches of an identity at now. A period spans ResetCount
// natural months, quarters or years in business time, starting at the natural boundary on or
// before the first free switch in it; codes left at its end lapse and do not carry over.
func FreeSwitchesAt(app *models.App, entitlement *models.Entitlement, bonus int, now time.Time) FreeSwitches {
	// The package's own max works on floats, so the lower bound is spelled out.
	count := app.RebindResetCount
	if count < 1 {
		count = 1
	}
	free := FreeSwitches{Quota: app.FreeRebindQuota + bonus, PeriodStart: periodUnitStart(app.RebindResetUnit, now)}
	if start := entitlement.RebindPeriodStart; start != nil && !now.Before(*start) && now.Before(addPeriodUnits(app.RebindResetUnit, *start, count)) {
		free.PeriodStart, free.Used = *start, entitlement.RebindFreeUsed
	}
	if last := entitlement.RebindLastAt; last != nil && app.DeviceSwitchCount > 0 {
		if next := addSwitchInterval(app.DeviceSwitchUnit, *last, app.DeviceSwitchCount); now.Before(next) {
			free.NextAt = next
		}
	}
	return free
}

var errFreeSwitchUnavailable = errors.New("free switch unavailable")

// switchDevice frees the slot of the identity's oldest live chain for a new device, paying the
// way the line allows, inside the transaction that opens the new chain. It returns the charge and
// the revoked chain, or ErrDeviceQuotaFull when no way is open: the rules follow the line's
// strategy and overflow setting, an evicting line only ever uses free switches, and a restricted
// identity uses none.
func switchDevice(tx *gorm.DB, input OpenChainInput, newChainID string) (SwitchCharge, string, error) {
	app, request, now := input.App, input.Switch, input.Now
	evict := app.DeviceOverflow == DeviceOverflowEvict
	if !evict && !request.Confirmed && request.Card == nil {
		return "", "", ErrDeviceQuotaFull
	}
	var charge SwitchCharge
	usedFree := false
	if !request.Restricted && app.RebindStrategy != RebindStrategyPaid {
		// Re-evaluate free switch allowance and cooldown inside mutateEntitlement's locked
		// callback so concurrent switches cannot double-spend free quota or bypass cooldown.
		_, err := mutateEntitlement(tx, app.AppID, input.EndUserID, now, func(next *models.Entitlement) error {
			free := FreeSwitchesAt(app, next, request.FreeBonus, now)
			if free.Left() <= 0 || !free.NextAt.IsZero() {
				return errFreeSwitchUnavailable
			}
			start := free.PeriodStart
			next.RebindPeriodStart, next.RebindFreeUsed, next.RebindLastAt = &start, free.Used+1, &now
			return nil
		})
		switch {
		case err == nil:
			charge = SwitchFree
			usedFree = true
		case errors.Is(err, errFreeSwitchUnavailable):
		default:
			return "", "", err
		}
	}
	if !usedFree {
		switch {
		case evict || app.RebindStrategy == RebindStrategyFree:
			return "", "", ErrDeviceQuotaFull
		case request.Card != nil:
			charge = SwitchCard
			if err := spendRebindCard(tx, request.Card, input.EndUserID, now); err != nil {
				return "", "", err
			}
		case app.RebindOverflow == RebindPaidDeduct:
			charge = SwitchExchange
			if err := payRebindFromBalance(tx, app, input.EndUserID, "rebind:"+newChainID, now); err != nil {
				return "", "", err
			}
		default:
			return "", "", ErrDeviceQuotaFull
		}
	}

	for range 3 {
		var oldest models.ReissueCredential
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("end_user_id = ? AND revoked_at IS NULL AND expires_at > ?", input.EndUserID, now).
			Order("created_at ASC").Order("chain_id ASC").Take(&oldest).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", "", ErrDeviceQuotaFull
		}
		if err != nil {
			return "", "", err
		}
		res := tx.Model(&models.ReissueCredential{}).Where("chain_id = ? AND revoked_at IS NULL", oldest.ChainID).
			Update("revoked_at", now)
		if res.Error != nil {
			return "", "", res.Error
		}
		if res.RowsAffected == 1 {
			return charge, oldest.ChainID, nil
		}
	}
	return "", "", ErrDeviceQuotaFull
}

// spendRebindCard spends a rebind card on the switch in one conditional write, so a card handed
// in twice at once pays for one switch.
func spendRebindCard(tx *gorm.DB, card *models.RedeemCode, endUserID string, now time.Time) error {
	result := tx.Model(&models.RedeemCode{}).
		Where("redeem_code_id = ? AND redeemed_at IS NULL AND revoked_at IS NULL AND expires_at > ?", card.RedeemCodeID, now).
		Updates(map[string]any{"redeemed_by_end_user_id": endUserID, "redeemed_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrDeviceQuotaFull
	}
	return nil
}

// payRebindFromBalance exchanges balance for a switch: coins on a coin line, time off the expiry
// on a time line, with one ledger row under a server-made OpID. A balance that cannot cover it,
// or time that is permanent, frozen or would run out by it, pays nothing.
func payRebindFromBalance(tx *gorm.DB, app *models.App, endUserID, opID string, now time.Time) error {
	owner := endUserID
	if app.BillingMode == models.BillingModePoints {
		cost := int64(app.RebindCostPoints)
		if cost <= 0 {
			return ErrDeviceQuotaFull
		}
		result := tx.Model(&models.Entitlement{}).
			Where("app_id = ? AND end_user_id = ? AND coin_balance >= ?", app.AppID, endUserID, cost).
			Updates(map[string]any{"coin_balance": gorm.Expr("coin_balance - ?", cost), "revision": gorm.Expr("revision + 1"), "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrDeviceQuotaFull
		}
		return tx.Create(&models.CoinSpend{SpendID: uuid.NewString(), EndUserID: &owner, AppID: app.AppID, OpID: opID, Amount: cost, CreatedAt: now}).Error
	}
	seconds := int64(app.RebindCostSeconds)
	if seconds <= 0 {
		return ErrDeviceQuotaFull
	}
	if _, err := mutateEntitlement(tx, app.AppID, endUserID, now, func(next *models.Entitlement) error {
		if next.ActiveTier == models.TimeTierLife || entitlementFrozen(next, now) || next.ExpiresAt == nil {
			return ErrDeviceQuotaFull
		}
		expires := next.ExpiresAt.Add(-time.Duration(seconds) * time.Second)
		if !expires.After(now) {
			return ErrDeviceQuotaFull
		}
		next.ExpiresAt = &expires
		return nil
	}); err != nil {
		return err
	}
	return tx.Create(&models.TimeSpend{
		SpendID: uuid.NewString(), EndUserID: &owner, AppID: app.AppID, OpID: opID, Seconds: seconds,
		Reason: models.TimeSpendReasonRebind, CreatedAt: now,
	}).Error
}

// FindRebindCard looks up a rebind card of the line that can still be spent. Anything else, a
// card that grants time or coins included, is ErrRedeemCodeNotFound.
func FindRebindCard(ctx context.Context, db *gorm.DB, appID, code string, now time.Time) (*models.RedeemCode, error) {
	cards := NewPurchaseRedeemCodeService(db).WithContext(ctx)
	card, err := cards.FindCard(appID, code)
	if err != nil {
		return nil, err
	}
	if redeemableState(card, now) != nil {
		return nil, ErrRedeemCodeNotFound
	}
	var purchase models.Purchase
	if err := selectServiceDB(db).WithContext(ctx).Select("purchase_id", "item_type").
		Where("purchase_id = ?", card.PurchaseID).Take(&purchase).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRedeemCodeNotFound
		}
		return nil, err
	}
	if purchase.ItemType != models.ItemTypeRebind {
		return nil, ErrRedeemCodeNotFound
	}
	return card, nil
}
