package services

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"hexlm/database/models"
	"hexlm/payment"

	"gorm.io/gorm"
)

var (
	// ErrInAppClosed is a line whose store switch is off: the app sells nothing either.
	// The terminal answers 54.
	ErrInAppClosed = errors.New("the line sells nothing in the app now")
	// ErrInAppNotForIdentity is an identity the app does not sell to: an enterprise identity's time
	// is its organization's. The terminal answers 54.
	ErrInAppNotForIdentity = errors.New("the app does not sell to this identity")
	// errDryRun rolls back a grant tried only to see whether it would apply.
	errDryRun = errors.New("dry run")
)

// InAppPriceList is what the line sells in the app and the wallets it collects with.
type InAppPriceList struct {
	Items   []StoreItem
	Wallets []string
}

// InAppBuyInput is one order a signed-in identity places: an item, an edition code (empty for the
// main line), the wallet to pay with and a coupon code, empty for none.
type InAppBuyInput struct {
	App        *models.App
	Identity   *Identity
	ItemType   string
	ItemCode   string
	Edition    string
	Wallet     string
	CouponCode string
	ClientIP   string
}

// InAppOrder is an order placed and opened at the channel: PayParam is the code string the client
// draws as a QR code, valid until PayDeadline.
type InAppOrder struct {
	PurchaseID    string
	DisplayCode   string
	AmountMinor   int64
	DiscountMinor int64
	Currency      string
	PayParam      string
	PayDeadline   time.Time
}

// InAppOrderState is where an in-app order stands. A waiting order carries its payment again; a
// fulfilled rebind order carries the codes that can still be used.
type InAppOrderState struct {
	Status      string
	PayParam    string
	PayDeadline *time.Time
	RebindCodes []string
}

// InAppService sells to signed-in identities inside the client: the price list,
// placing and paying an order, and where an order stands.
type InAppService struct {
	db *gorm.DB
}

// NewInAppService creates the service. A DB may be injected for tests.
func NewInAppService(db ...*gorm.DB) *InAppService {
	return &InAppService{db: selectServiceDB(db...)}
}

// PriceList reads what the line sells in the app at a moment, priced for the identity: its level
// perks and the sales running then included. A closed store or an enterprise identity gets an
// empty list.
func (s *InAppService) PriceList(app *models.App, identity *Identity, now time.Time) (*InAppPriceList, error) {
	list := &InAppPriceList{Items: []StoreItem{}, Wallets: []string{}}
	if !app.MarketEnabled || identity.Credential.OrganizationID != nil {
		return list, nil
	}
	items, err := saleItems(s.db, app, models.PurchaseChannelInApp)
	if err != nil {
		return nil, err
	}
	wallets, err := NewStoreCheckoutService(s.db).storeWalletsOf(app)
	if err != nil {
		return nil, err
	}
	perks, err := loadLevelPerks(s.db, app, identity, now)
	if err != nil {
		return nil, err
	}
	if items, err = withOffers(s.db, app, items, perks, now); err != nil {
		return nil, err
	}
	list.Items, list.Wallets = items, wallets
	return list, nil
}

// Buy places an in-app order for the identity at the current price and opens it at the channel of
// the wallet. Items that do not apply to the identity are refused before anything is written. A
// wallet that cannot be used leaves no order behind to pay: an order the channel never pinned is
// closed at once, and one the channel refused after pinning is closed by the sweep.
func (s *InAppService) Buy(input InAppBuyInput, now time.Time) (*InAppOrder, error) {
	app, identity := input.App, input.Identity
	if identity.Credential.OrganizationID != nil {
		return nil, ErrInAppNotForIdentity
	}
	if !app.MarketEnabled {
		return nil, ErrInAppClosed
	}
	if !slices.Contains(storeWallets, input.Wallet) {
		return nil, ErrStoreRequestInvalid
	}
	row, err := saleRow(s.db, app, models.PurchaseChannelInApp, input.ItemType, input.ItemCode, input.Edition)
	if err != nil {
		return nil, err
	}
	endUserID := identity.EndUser.EndUserID
	perks, err := loadLevelPerks(s.db, app, identity, now)
	if err != nil {
		return nil, err
	}
	offer, err := priceOffer(s.db, app, row, input.CouponCode, endUserID, perks.on(row), now)
	if err != nil {
		return nil, err
	}
	purchase := models.Purchase{
		AppID: app.AppID, Channel: models.PurchaseChannelInApp, EndUserID: &endUserID, ItemType: row.ItemType,
		ItemCode: row.ItemCode, Status: models.PurchaseStatusCreated,
	}
	offer.apply(&purchase)
	if row.EditionID != "" {
		purchase.EditionID = &row.EditionID
	}
	if err := s.checkFits(&purchase, now); err != nil {
		return nil, err
	}
	// The order is recorded for the agent of the window the identity is in, once and for good.
	agentID, err := InAppAgentFor(s.db, app.AppID, endUserID, now)
	if err != nil {
		return nil, err
	}
	purchase.SoldByAgentID = agentID
	PreparePurchase(&purchase, now)
	if err := placeWithOffer(s.db, &purchase, now); err != nil {
		return nil, err
	}
	subject, err := orderSubject(s.db, app.Name, &purchase)
	if err != nil {
		return nil, err
	}
	started, err := NewPaymentFlowService(s.db).Start(StartPaymentInput{
		PurchaseID: purchase.PurchaseID, Wallet: input.Wallet, PaymentType: payment.PaymentTypeNative,
		Subject: subject, ClientIP: input.ClientIP,
	}, now)
	if err != nil {
		if errors.Is(err, ErrPayUnavailable) {
			if dropErr := s.dropUnpinned(purchase.PurchaseID); dropErr != nil {
				return nil, errors.Join(err, dropErr)
			}
		}
		return nil, err
	}
	entry := StorePayEntry{Wallet: input.Wallet, Kind: StorePayEntryQR, Content: started.QRCode, ExpiresAt: started.ExpireAt}
	if entry.Content == "" {
		entry.Content = started.PayURL
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return nil, err
	}
	if err := s.db.Model(&models.Purchase{}).Where("purchase_id = ? AND status = ?", purchase.PurchaseID, models.PurchaseStatusCreated).
		Update("pay_entry", string(encoded)).Error; err != nil {
		return nil, err
	}
	return &InAppOrder{
		PurchaseID: purchase.PurchaseID, DisplayCode: purchase.DisplayCode, AmountMinor: purchase.AmountMinor, DiscountMinor: purchase.DiscountMinor,
		Currency: purchase.Currency, PayParam: entry.Content, PayDeadline: entry.ExpiresAt,
	}, nil
}

// checkFits tries the grant on the identity and rolls it back, so an item that would not apply
// once paid (a feature already bought, a freeze with no time running, time a permanent holder
// cannot take) is refused before the money is taken. Rebind codes always apply.
func (s *InAppService) checkFits(purchase *models.Purchase, now time.Time) error {
	if purchase.ItemType == models.ItemTypeRebind {
		return nil
	}
	grant, err := PurchaseGrant(purchase)
	if err != nil {
		return ErrStoreItemUnavailable
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := applyGrantInTx(tx, purchase.AppID, *purchase.EndUserID, grant, now); err != nil {
			return err
		}
		return errDryRun
	})
	if errors.Is(err, errDryRun) {
		return nil
	}
	return err
}

// dropUnpinned closes an order that never got as far as the channel, so it holds nothing, its
// coupon's use included.
func (s *InAppService) dropUnpinned(purchaseID string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.Purchase{}).
			Where("purchase_id = ? AND status = ? AND pay_started_at IS NULL", purchaseID, models.PurchaseStatusCreated).
			Update("status", models.PurchaseStatusClosed)
		if result.Error != nil || result.RowsAffected != 1 {
			return result.Error
		}
		return releaseCouponOfInTx(tx, purchaseID)
	})
}

// Order reads where an in-app order of the identity stands. Another identity's order reads as one
// that does not exist.
func (s *InAppService) Order(appID, endUserID, purchaseID string, now time.Time) (*InAppOrderState, error) {
	var purchase models.Purchase
	err := s.db.Where("purchase_id = ? AND app_id = ? AND channel = ? AND end_user_id = ?", purchaseID, appID, models.PurchaseChannelInApp, endUserID).
		Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	state := &InAppOrderState{Status: purchase.Status}
	switch purchase.Status {
	case models.PurchaseStatusCreated:
		if entry := storedPayEntry(&purchase); entry != nil && entry.ExpiresAt.After(now) {
			state.PayParam, state.PayDeadline = entry.Content, &entry.ExpiresAt
		}
	case models.PurchaseStatusFulfilled:
		if purchase.ItemType == models.ItemTypeRebind {
			codes, err := NewRedeemCodeService(nil, s.db).LiveCodesByPurchase(appID, []string{purchase.PurchaseID}, now)
			if err != nil {
				return nil, err
			}
			state.RebindCodes = codes[purchase.PurchaseID]
		}
	}
	return state, nil
}

// RegisterInAppFulfillment hands paid in-app purchases to the in-app fulfiller.
func RegisterInAppFulfillment() {
	RegisterPurchaseFulfiller(models.PurchaseChannelInApp, fulfillInAppPurchase)
}

// fulfillInAppPurchase adds what a paid in-app purchase bought to the identity that bought it and
// moves it to Fulfilled in one transaction. Rebind codes are minted instead, since they are spent
// on a device that cannot sign in yet.
func fulfillInAppPurchase(ctx context.Context, db *gorm.DB, purchase *models.Purchase, now time.Time) error {
	if purchase.EndUserID == nil || *purchase.EndUserID == "" {
		return errors.New("in-app purchase has no buyer")
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := entitlementBeforeInTx(tx, purchase.AppID, *purchase.EndUserID)
		if err != nil {
			return err
		}
		// What the buyer paid earns level points.
		credit := levelCreditInput{
			appID: purchase.AppID, endUserID: *purchase.EndUserID, purchaseID: purchase.PurchaseID,
			paidMinor: purchase.AmountMinor, timeGrant: purchase.ItemType == models.ItemTypeTime, before: before,
		}
		if err := recordLevelCreditInTx(tx, credit, now); err != nil {
			return err
		}
		// A first payment rewards whoever invited the buyer.
		if purchase.AmountMinor > 0 {
			if err := rewardInviterInTx(tx, purchase.AppID, *purchase.EndUserID, now); err != nil {
				return err
			}
		}
		if purchase.ItemType == models.ItemTypeRebind {
			count, err := ParseRebindCount(purchase.ItemCode)
			if err != nil {
				return err
			}
			if _, err := mintRedeemCodesInTx(tx, MintInput{
				AppID: purchase.AppID, PurchaseID: purchase.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: int(count),
				ExpiresAt: RedeemDeadline(models.RedeemCodeKindPaid, now), Now: now,
			}); err != nil {
				return err
			}
		} else {
			grant, err := PurchaseGrant(purchase)
			if err != nil {
				return err
			}
			if _, err := applyGrantInTx(tx, purchase.AppID, *purchase.EndUserID, grant, now); err != nil {
				return err
			}
		}
		if err := advancePurchaseInTx(tx, purchase.PurchaseID, models.PurchaseStatusFulfilled, now); err != nil {
			return err
		}
		return tx.Model(&models.Purchase{}).Where("purchase_id = ?", purchase.PurchaseID).
			Updates(map[string]any{"attempts": 0, "next_attempt_at": nil, "pay_entry": nil}).Error
	})
}
