package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

var (
	// ErrPurchaseNotFound is returned for a purchase that does not exist.
	ErrPurchaseNotFound = errors.New("purchase not found")
	// ErrPurchaseStateConflict is returned when a purchase is not in a state the move starts from:
	// another path moved it first, or the move is not allowed at all.
	ErrPurchaseStateConflict = errors.New("purchase is not in a state this move starts from")
)

// purchaseMoves lists where each state may move. Created moves on when money arrives, when the
// grant goes out right after it, or when the payment window closes it; Paid and Fulfilled end
// only in a confirmed refund. Closed and Refunded are final.
var purchaseMoves = map[string][]string{
	models.PurchaseStatusCreated:   {models.PurchaseStatusPaid, models.PurchaseStatusFulfilled, models.PurchaseStatusClosed},
	models.PurchaseStatusPaid:      {models.PurchaseStatusFulfilled, models.PurchaseStatusRefunded},
	models.PurchaseStatusFulfilled: {models.PurchaseStatusRefunded},
}

// purchaseSources lists the states a purchase may move to target from.
func purchaseSources(target string) []string {
	sources := []string{}
	for from, targets := range purchaseMoves {
		if slices.Contains(targets, target) {
			sources = append(sources, from)
		}
	}
	slices.Sort(sources)
	return sources
}

// PreparePurchase fills in the identifier, its display code, the purchase time and the currency
// of a purchase about to be written.
func PreparePurchase(purchase *models.Purchase, now time.Time) {
	if purchase.PurchaseID == "" {
		purchase.PurchaseID = kit.NewProtocolID(models.PurchaseIDPrefix)
	}
	purchase.DisplayCode = kit.DisplayCodeOf(purchase.PurchaseID)
	if purchase.PurchasedAt.IsZero() {
		purchase.PurchasedAt = now
	}
	if purchase.Currency == "" {
		purchase.Currency = models.CurrencyCNY
	}
}

// PurchaseService reads purchases and moves them through their states.
type PurchaseService struct {
	db *gorm.DB
}

// NewPurchaseService creates the service. A DB may be injected for tests.
func NewPurchaseService(db ...*gorm.DB) *PurchaseService {
	return &PurchaseService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *PurchaseService) WithContext(ctx context.Context) *PurchaseService {
	if ctx == nil {
		return s
	}
	return &PurchaseService{db: s.db.WithContext(ctx)}
}

// Get loads one purchase.
func (s *PurchaseService) Get(purchaseID string) (*models.Purchase, error) {
	var purchase models.Purchase
	err := s.db.Where("purchase_id = ?", purchaseID).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	return &purchase, nil
}

// Advance moves a purchase to the target state and returns it afterwards.
//
// The move is one conditional update keyed on the states it may start from, so of two paths
// racing on the same purchase, such as a payment callback and an active query, only one moves
// it; the other gets ErrPurchaseStateConflict and must not act on the purchase again.
func (s *PurchaseService) Advance(purchaseID, target string, now time.Time) (*models.Purchase, error) {
	var moved *models.Purchase
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := advancePurchaseInTx(tx, purchaseID, target, now); err != nil {
			return err
		}
		var purchase models.Purchase
		if err := tx.Where("purchase_id = ?", purchaseID).Take(&purchase).Error; err != nil {
			return err
		}
		moved = &purchase
		return nil
	})
	if err != nil {
		return nil, err
	}
	return moved, nil
}

// advancePurchaseInTx makes the move inside the caller's transaction, so moving a purchase and
// acting on it, such as minting its cards, land together. Fulfilled records its time once and
// queues PurchaseFulfilled with the move, so only the path that wins the move queues it.
func advancePurchaseInTx(tx *gorm.DB, purchaseID, target string, now time.Time) error {
	sources := purchaseSources(target)
	if len(sources) == 0 {
		return fmt.Errorf("%w: nothing moves to %q", ErrPurchaseStateConflict, target)
	}
	updates := map[string]any{"status": target}
	if target == models.PurchaseStatusFulfilled {
		updates["fulfilled_at"] = now
	}
	result := tx.Model(&models.Purchase{}).Where("purchase_id = ? AND status IN ?", purchaseID, sources).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		// Commissions move with the order: accrued when it is fulfilled, revoked or clawed back when
		// it is refunded. A closed order gives its coupon's use back.
		switch target {
		case models.PurchaseStatusFulfilled:
			if err := accrueCommissionsInTx(tx, purchaseID, now); err != nil {
				return err
			}
			return queuePurchaseFulfilledInTx(tx, purchaseID, now)
		case models.PurchaseStatusRefunded:
			if err := revokeLevelCreditsInTx(tx, purchaseID, now); err != nil {
				return err
			}
			if err := recordPaymentRiskInTx(tx, purchaseID, now); err != nil {
				return err
			}
			return revokeCommissionsInTx(tx, purchaseID, now)
		case models.PurchaseStatusClosed:
			return releaseCouponOfInTx(tx, purchaseID)
		}
		return nil
	}
	var count int64
	if err := tx.Model(&models.Purchase{}).Where("purchase_id = ?", purchaseID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrPurchaseNotFound
	}
	return ErrPurchaseStateConflict
}

// PurchaseGrant reads what one card of a purchase grants from its item type and item code: time,
// coins, a freeze or a bought feature, with the edition it was bought for. Rebind cards are spent
// on a device switch instead of being redeemed onto an entitlement, and the remaining item types
// never mint cards, so all of those report ErrItemCodeNotRedeemable.
func PurchaseGrant(purchase *models.Purchase) (Grant, error) {
	var want GrantKind
	switch purchase.ItemType {
	case models.ItemTypeTime:
		want = GrantTime
	case models.ItemTypeCoin:
		want = GrantCoin
	case models.ItemTypeFreeze:
		want = GrantFreeze
	case models.ItemTypeFeatCode:
		want = GrantFeat
	default:
		return Grant{}, fmt.Errorf("%w: %s", ErrItemCodeNotRedeemable, purchase.ItemType)
	}
	grant, err := ParseItemCode(purchase.ItemCode)
	if err != nil {
		return Grant{}, err
	}
	if grant.Kind != want {
		return Grant{}, fmt.Errorf("%w: %q is not a %s item", ErrItemCodeInvalid, purchase.ItemCode, purchase.ItemType)
	}
	if purchase.EditionID != nil {
		grant.EditionID = *purchase.EditionID
	}
	return grant, nil
}

// PurchaseGrantResolver tells redemption what the cards of a purchase grant.
type PurchaseGrantResolver struct {
	db *gorm.DB
}

// NewPurchaseGrantResolver creates the resolver. A DB may be injected for tests.
func NewPurchaseGrantResolver(db ...*gorm.DB) *PurchaseGrantResolver {
	return &PurchaseGrantResolver{db: selectServiceDB(db...)}
}

// GrantFor loads the purchase and reads its grant.
func (r *PurchaseGrantResolver) GrantFor(ctx context.Context, purchaseID string) (Grant, error) {
	var purchase models.Purchase
	err := r.db.WithContext(ctx).Select("purchase_id", "item_type", "item_code", "edition_id").
		Where("purchase_id = ?", purchaseID).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Grant{}, ErrPurchaseNotFound
	}
	if err != nil {
		return Grant{}, err
	}
	return PurchaseGrant(&purchase)
}

// NewPurchaseRedeemCodeService creates a card store whose grants come from purchases.
func NewPurchaseRedeemCodeService(db ...*gorm.DB) *RedeemCodeService {
	return NewRedeemCodeService(NewPurchaseGrantResolver(db...), db...)
}
