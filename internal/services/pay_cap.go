package services

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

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
// arrives, Held or Settled to Released when the purchase closes or is refunded, or Released to
// Settled when a payment whose hold was released on a gateway timeout still settles at the
// channel. The purchase's CapState is the guard, so a move made twice changes nothing the second
// time. Room is moved on the day the purchase started paying; a bucket gone with age has nothing
// left to move.
func movePayCap(tx *gorm.DB, purchase *models.Purchase, holds []payCapHold, target string, now time.Time) error {
	from := []string{models.CapStateHeld}
	switch target {
	case models.CapStateReleased:
		from = append(from, models.CapStateSettled)
	case models.CapStateSettled:
		from = append(from, models.CapStateReleased)
	}
	if purchase.PayStartedAt == nil || !slices.Contains(from, purchase.CapState) {
		return nil
	}
	previous := purchase.CapState
	result := tx.Model(&models.Purchase{}).Where("purchase_id = ? AND cap_state = ?", purchase.PurchaseID, previous).
		Update("cap_state", target)
	if result.Error != nil || result.RowsAffected != 1 {
		return result.Error
	}
	day := biztime.ToBizDateStr(*purchase.PayStartedAt)
	for _, hold := range holds {
		updates := map[string]any{"updated_at": now}
		query := tx.Model(&models.PayCapBucket{}).Where("biz_date = ? AND scope = ? AND scope_key = ?", day, hold.scope, hold.key)
		switch {
		case previous == models.CapStateHeld && target == models.CapStateSettled:
			updates["held_minor"] = gorm.Expr("held_minor - ?", purchase.AmountMinor)
			updates["settled_minor"] = gorm.Expr("settled_minor + ?", purchase.AmountMinor)
			query = query.Where("held_minor >= ?", purchase.AmountMinor)
		case previous == models.CapStateReleased && target == models.CapStateSettled:
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.PayCapBucket{
				BizDate: day, Scope: hold.scope, ScopeKey: hold.key, UpdatedAt: now,
			}).Error; err != nil {
				return err
			}
			updates["settled_minor"] = gorm.Expr("settled_minor + ?", purchase.AmountMinor)
		case previous == models.CapStateHeld:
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

// sourceHoldShareDenom limits how much of a merchant's DailyCapMinor one network source may lock
// simultaneously with multiple unpaid payment starts (at most 1/4 of DailyCapMinor; a single
// legitimate high-value order is still allowed when the source has no other active unpaid hold).
const sourceHoldShareDenom = 4

type sourceHoldEntry struct {
	key         string
	amountMinor int64
	expiresAt   time.Time
	token       uint64
}

type sourceHoldStore struct {
	mu         sync.Mutex
	nextToken  uint64
	byPurchase map[string]sourceHoldEntry
}

var sourceHoldsByDB sync.Map // *sql.DB -> *sourceHoldStore

func sourceHoldStoreFor(db *gorm.DB) *sourceHoldStore {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil || sqlDB == nil {
		return nil
	}
	return sourceHoldStoreForSQL(sqlDB)
}

func sourceHoldStoreForSQL(sqlDB *sql.DB) *sourceHoldStore {
	if existing, ok := sourceHoldsByDB.Load(sqlDB); ok {
		return existing.(*sourceHoldStore)
	}
	created := &sourceHoldStore{byPurchase: map[string]sourceHoldEntry{}}
	actual, _ := sourceHoldsByDB.LoadOrStore(sqlDB, created)
	return actual.(*sourceHoldStore)
}

// reserveSourceHold bounds concurrent unpaid DailyCapMinor holds from a single client source so
// one IP cannot lock out an entire merchant's daily capacity with unpaid orders.
func reserveSourceHold(db *gorm.DB, merchant *models.MerchantConfig, purchaseID, clientIP string, amountMinor int64, now time.Time, window time.Duration) (allowed bool, token uint64) {
	if merchant == nil || merchant.DailyCapMinor == nil || *merchant.DailyCapMinor <= 0 {
		return true, 0
	}
	source := strings.TrimSpace(clientIP)
	if source == "" {
		return true, 0
	}
	store := sourceHoldStoreFor(db)
	if store == nil {
		return true, 0
	}
	key := merchant.MerchantConfigID + "\x00" + kit.NormalizeClientSource(source)
	sourceCap := max(*merchant.DailyCapMinor/sourceHoldShareDenom, 1)

	store.mu.Lock()
	defer store.mu.Unlock()
	for id, entry := range store.byPurchase {
		if !entry.expiresAt.After(now) {
			delete(store.byPurchase, id)
		}
	}
	if _, exists := store.byPurchase[purchaseID]; exists {
		return true, 0
	}
	var existingHeld int64
	existingCount := 0
	for _, entry := range store.byPurchase {
		if entry.key == key {
			existingHeld += entry.amountMinor
			existingCount++
		}
	}
	if existingCount > 0 && existingHeld+amountMinor > sourceCap {
		return false, 0
	}
	store.nextToken++
	token = store.nextToken
	store.byPurchase[purchaseID] = sourceHoldEntry{
		key: key, amountMinor: amountMinor, expiresAt: now.Add(window), token: token,
	}
	return true, token
}

func releaseSourceHoldToken(db *gorm.DB, purchaseID string, token uint64) {
	if token == 0 {
		return
	}
	store := sourceHoldStoreFor(db)
	if store == nil {
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if entry, ok := store.byPurchase[purchaseID]; ok && entry.token == token {
		delete(store.byPurchase, purchaseID)
	}
}

func releaseSourceHold(db *gorm.DB, purchaseID string) {
	store := sourceHoldStoreFor(db)
	if store == nil {
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	delete(store.byPurchase, purchaseID)
}
