package services

import (
	"errors"
	"slices"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrPayCapReached is returned when a merchant config or a buyer has no room left today.
var ErrPayCapReached = errors.New("daily payment cap reached")

// payCapHold is one scope a purchase holds room in, with that scope's cap; 0 means no cap, but
// the room is still counted so a cap set later sees the day as it is.
type payCapHold struct {
	scope, key string
	capMinor   int64
}

// payCapHoldsFor lists the scopes a purchase counts against: its merchant config, and the buyer
// on its line when the purchase has one. Anonymous store purchases have no buyer.
func payCapHoldsFor(purchase *models.Purchase, merchant *models.MerchantConfig, buyerCapMinor int64) []payCapHold {
	merchantCap := int64(0)
	if merchant.DailyCapMinor != nil {
		merchantCap = *merchant.DailyCapMinor
	}
	holds := []payCapHold{{scope: models.PayCapScopeMerchant, key: merchant.MerchantConfigID, capMinor: merchantCap}}
	if purchase.EndUserID != nil && *purchase.EndUserID != "" {
		holds = append(holds, payCapHold{scope: models.PayCapScopeBuyer, key: purchase.AppID + ":" + *purchase.EndUserID, capMinor: buyerCapMinor})
	}
	return holds
}

// holdPayCap takes room for the purchase on the day it starts paying, in the caller's
// transaction. Each scope is one conditional update that adds the amount only while held plus
// settled plus the amount stays within the cap, so two buyers racing for the last room cannot
// both get it.
func holdPayCap(tx *gorm.DB, holds []payCapHold, day string, amountMinor int64, now time.Time) error {
	for _, hold := range holds {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.PayCapBucket{
			BizDate: day, Scope: hold.scope, ScopeKey: hold.key, UpdatedAt: now,
		}).Error; err != nil {
			return err
		}
		query := tx.Model(&models.PayCapBucket{}).Where("biz_date = ? AND scope = ? AND scope_key = ?", day, hold.scope, hold.key)
		if hold.capMinor > 0 {
			query = query.Where("held_minor + settled_minor + ? <= ?", amountMinor, hold.capMinor)
		}
		result := query.Updates(map[string]any{"held_minor": gorm.Expr("held_minor + ?", amountMinor), "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrPayCapReached
		}
	}
	return nil
}

// movePayCap moves a purchase's room from one state to the next: Held to Settled when the money
// arrives, Held or Settled to Released when the purchase closes or is refunded. The purchase's
// CapState is the guard, so a move made twice changes nothing the second time. Room is moved on
// the day the purchase started paying; a bucket gone with age has nothing left to move.
func movePayCap(tx *gorm.DB, purchase *models.Purchase, holds []payCapHold, target string, now time.Time) error {
	from := []string{models.CapStateHeld}
	if target == models.CapStateReleased {
		from = append(from, models.CapStateSettled)
	}
	if purchase.PayStartedAt == nil || !slices.Contains(from, purchase.CapState) {
		return nil
	}
	result := tx.Model(&models.Purchase{}).Where("purchase_id = ? AND cap_state = ?", purchase.PurchaseID, purchase.CapState).
		Update("cap_state", target)
	if result.Error != nil || result.RowsAffected != 1 {
		return result.Error
	}
	day := biztime.ToBizDateStr(*purchase.PayStartedAt)
	for _, hold := range holds {
		updates := map[string]any{"updated_at": now}
		query := tx.Model(&models.PayCapBucket{}).Where("biz_date = ? AND scope = ? AND scope_key = ?", day, hold.scope, hold.key)
		switch {
		case purchase.CapState == models.CapStateHeld && target == models.CapStateSettled:
			updates["held_minor"] = gorm.Expr("held_minor - ?", purchase.AmountMinor)
			updates["settled_minor"] = gorm.Expr("settled_minor + ?", purchase.AmountMinor)
			query = query.Where("held_minor >= ?", purchase.AmountMinor)
		case purchase.CapState == models.CapStateHeld:
			updates["held_minor"] = gorm.Expr("held_minor - ?", purchase.AmountMinor)
			query = query.Where("held_minor >= ?", purchase.AmountMinor)
		default:
			updates["settled_minor"] = gorm.Expr("settled_minor - ?", purchase.AmountMinor)
			query = query.Where("settled_minor >= ?", purchase.AmountMinor)
		}
		if err := query.Updates(updates).Error; err != nil {
			return err
		}
	}
	purchase.CapState = target
	return nil
}
