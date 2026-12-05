package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrRedeemCodeNotFound is returned for a card number that is not a card of this line.
	ErrRedeemCodeNotFound = errors.New("redeem code not found")
	// ErrRedeemCodeRedeemed is returned when the card was already used, by anyone.
	ErrRedeemCodeRedeemed = errors.New("redeem code already redeemed")
	// ErrRedeemCodeRevoked is returned when the card was revoked by a refund or the owner.
	ErrRedeemCodeRevoked = errors.New("redeem code revoked")
	// ErrRedeemCodeExpired is returned after the redemption deadline.
	ErrRedeemCodeExpired = errors.New("redeem code expired")
	// ErrMintInvalid rejects a mint request without a line, purchase, known kind, count or deadline.
	ErrMintInvalid = errors.New("invalid mint request")
)

// maxMintCount bounds one mint call so a single request cannot insert without limit.
const maxMintCount = 1000

// GrantResolver says what the cards of one purchase grant. Purchases decide what a card is
// worth, so the resolver reads the purchase; the card row itself carries no amount.
type GrantResolver interface {
	GrantFor(ctx context.Context, purchaseID string) (Grant, error)
}

// MintInput asks for Count new cards of one purchase, which is also their batch.
type MintInput struct {
	AppID      string
	PurchaseID string
	Kind       string
	Count      int
	ExpiresAt  time.Time
	Now        time.Time
}

// MintedCard is a new card with its number. The number is shown once, in the response of the
// call that issued it; afterwards only an order page may derive it again.
type MintedCard struct {
	RedeemCodeID string
	Code         string
}

// RedeemInput redeems the card number a user typed onto one of their identities.
type RedeemInput struct {
	AppID     string
	Code      string
	EndUserID string
	Now       time.Time
}

// RedeemResult is the redeemed card, what it granted and the entitlement afterwards.
type RedeemResult struct {
	Card        models.RedeemCode
	Grant       Grant
	Entitlement models.Entitlement
}

// RedeemCodeService issues, redeems and revokes cards.
type RedeemCodeService struct {
	db       *gorm.DB
	ctx      context.Context
	resolver GrantResolver
}

// NewRedeemCodeService creates a card store that asks resolver what each purchase grants.
func NewRedeemCodeService(resolver GrantResolver, db ...*gorm.DB) *RedeemCodeService {
	return &RedeemCodeService{db: selectServiceDB(db...), ctx: context.Background(), resolver: resolver}
}

// WithContext returns a service whose database work and grant lookups honor ctx.
func (s *RedeemCodeService) WithContext(ctx context.Context) *RedeemCodeService {
	if ctx == nil {
		return s
	}
	return &RedeemCodeService{db: s.db.WithContext(ctx), ctx: ctx, resolver: s.resolver}
}

// RedeemDeadline is when a card of this kind issued at now stops being redeemable.
func RedeemDeadline(kind string, now time.Time) time.Time {
	return now.Add(config.GetRedeemTTL(kind == models.RedeemCodeKindTrial))
}

// Mint creates cards whose numbers are derived from their IDs; only the hash is stored.
func (s *RedeemCodeService) Mint(input MintInput) ([]MintedCard, error) {
	return mintRedeemCodesInTx(s.db, input)
}

// mintRedeemCodesInTx mints inside the caller's transaction, so issuing the cards and moving the
// order they belong to happen together.
func mintRedeemCodesInTx(tx *gorm.DB, input MintInput) ([]MintedCard, error) {
	if strings.TrimSpace(input.AppID) == "" || strings.TrimSpace(input.PurchaseID) == "" ||
		(input.Kind != models.RedeemCodeKindPaid && input.Kind != models.RedeemCodeKindTrial) ||
		input.Count < 1 || input.Count > maxMintCount || input.ExpiresAt.IsZero() {
		return nil, fmt.Errorf("%w: need a line, a purchase, paid or trial, 1-%d cards and a deadline", ErrMintInvalid, maxMintCount)
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	if !input.ExpiresAt.After(now) {
		return nil, fmt.Errorf("%w: the deadline has passed", ErrMintInvalid)
	}
	cards := make([]models.RedeemCode, 0, input.Count)
	minted := make([]MintedCard, 0, input.Count)
	for range input.Count {
		id := uuid.NewString()
		code, err := kit.DeriveCardCode(id)
		if err != nil {
			return nil, err
		}
		normalized, err := kit.NormalizeCardCode(code)
		if err != nil {
			return nil, err
		}
		cards = append(cards, models.RedeemCode{
			RedeemCodeID: id, PurchaseID: input.PurchaseID, AppID: input.AppID, CodeHash: kit.CardCodeHash(normalized),
			Kind: input.Kind, CreatedAt: now, ExpiresAt: input.ExpiresAt,
		})
		minted = append(minted, MintedCard{RedeemCodeID: id, Code: code})
	}
	if err := tx.CreateInBatches(&cards, 200).Error; err != nil {
		return nil, err
	}
	return minted, nil
}

func redeemableState(card *models.RedeemCode, now time.Time) error {
	switch {
	case card.RevokedAt != nil:
		return ErrRedeemCodeRevoked
	case card.RedeemedAt != nil:
		return ErrRedeemCodeRedeemed
	case !card.ExpiresAt.After(now):
		return ErrRedeemCodeExpired
	}
	return nil
}

// Card states as order pages report them.
const (
	RedeemCodeStateUnused   = "unused"
	RedeemCodeStateRedeemed = "redeemed"
	RedeemCodeStateRevoked  = "revoked"
	RedeemCodeStateExpired  = "expired"
)

// RedeemCodeState names where a card stands at now.
func RedeemCodeState(card *models.RedeemCode, now time.Time) string {
	switch redeemableState(card, now) {
	case ErrRedeemCodeRevoked:
		return RedeemCodeStateRevoked
	case ErrRedeemCodeRedeemed:
		return RedeemCodeStateRedeemed
	case ErrRedeemCodeExpired:
		return RedeemCodeStateExpired
	}
	return RedeemCodeStateUnused
}

// Get loads one card by ID; callers check which line and order it belongs to.
func (s *RedeemCodeService) Get(redeemCodeID string) (*models.RedeemCode, error) {
	var card models.RedeemCode
	err := s.db.Where("redeem_code_id = ?", redeemCodeID).Take(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRedeemCodeNotFound
	}
	if err != nil {
		return nil, err
	}
	return &card, nil
}

// FindInPurchase loads one card of an order, so a caller holding a card ID from elsewhere cannot
// reach a card of another order or line.
func (s *RedeemCodeService) FindInPurchase(appID, purchaseID, redeemCodeID string) (*models.RedeemCode, error) {
	var card models.RedeemCode
	err := s.db.Where("app_id = ? AND purchase_id = ? AND redeem_code_id = ?", appID, purchaseID, redeemCodeID).Take(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRedeemCodeNotFound
	}
	if err != nil {
		return nil, err
	}
	return &card, nil
}

// LiveCodesByPurchase derives the numbers of the cards of each order that can still be redeemed.
// Redeemed, revoked and expired cards are left out: their numbers are never shown again.
func (s *RedeemCodeService) LiveCodesByPurchase(appID string, purchaseIDs []string, now time.Time) (map[string][]string, error) {
	codes := make(map[string][]string, len(purchaseIDs))
	if len(purchaseIDs) == 0 {
		return codes, nil
	}
	var cards []models.RedeemCode
	err := s.db.Where("app_id = ? AND purchase_id IN ? AND redeemed_at IS NULL AND revoked_at IS NULL AND expires_at > ?", appID, purchaseIDs, now).
		Order("created_at, redeem_code_id").Find(&cards).Error
	if err != nil {
		return nil, err
	}
	for _, card := range cards {
		code, err := kit.DeriveCardCode(card.RedeemCodeID)
		if err != nil {
			return nil, err
		}
		codes[card.PurchaseID] = append(codes[card.PurchaseID], code)
	}
	return codes, nil
}

// countLiveTrialCardsInTx counts the trial cards of a line that are still out there: not
// redeemed, not revoked and not past their deadline. This is what the trial cap bounds.
func countLiveTrialCardsInTx(tx *gorm.DB, appID string, now time.Time) (int64, error) {
	var count int64
	err := tx.Model(&models.RedeemCode{}).
		Where("app_id = ? AND kind = ? AND redeemed_at IS NULL AND revoked_at IS NULL AND expires_at > ?", appID, models.RedeemCodeKindTrial, now).
		Count(&count).Error
	return count, err
}

// Redeem spends a card on an identity. The card flips in one conditional update, so two
// concurrent redemptions of the same card cannot both succeed, and the grant lands in the same
// transaction. A freeze card that cannot apply is left unspent.
func (s *RedeemCodeService) Redeem(input RedeemInput) (*RedeemResult, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	found, err := s.FindCard(input.AppID, input.Code)
	if err != nil {
		return nil, err
	}
	card := *found
	if err := redeemableState(&card, now); err != nil {
		return nil, err
	}
	grant, err := s.resolver.GrantFor(s.ctx, card.PurchaseID)
	if err != nil {
		return nil, err
	}
	grant.Trial = card.Kind == models.RedeemCodeKindTrial

	result := &RedeemResult{Grant: grant}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		endUserID := input.EndUserID
		update := tx.Model(&models.RedeemCode{}).
			Where("redeem_code_id = ? AND redeemed_at IS NULL AND revoked_at IS NULL AND expires_at > ?", card.RedeemCodeID, now).
			Updates(map[string]any{"redeemed_by_end_user_id": endUserID, "redeemed_at": now})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			// Someone else redeemed, revoked or outlived it between the read and this write.
			if err := tx.Where("redeem_code_id = ?", card.RedeemCodeID).Take(&card).Error; err != nil {
				return err
			}
			if err := redeemableState(&card, now); err != nil {
				return err
			}
			return ErrRedeemCodeRedeemed
		}
		before, err := entitlementBeforeInTx(tx, input.AppID, input.EndUserID)
		if err != nil {
			return err
		}
		entitlement, err := applyGrantInTx(tx, input.AppID, input.EndUserID, grant, now)
		if err != nil {
			return err
		}
		if err := recordCardCreditInTx(tx, &card, input.EndUserID, grant, before, now); err != nil {
			return err
		}
		if err := rewardInviterForCardInTx(tx, &card, input.EndUserID, now); err != nil {
			return err
		}
		card.RedeemedByEndUserID, card.RedeemedAt = &endUserID, &now
		result.Card, result.Entitlement = card, *entitlement
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// FindCard looks a card of the line up by the number a user typed.
func (s *RedeemCodeService) FindCard(appID, code string) (*models.RedeemCode, error) {
	hash, err := kit.HashCardCode(code)
	if err != nil {
		return nil, ErrRedeemCodeNotFound
	}
	var card models.RedeemCode
	err = s.db.Where("app_id = ? AND code_hash = ?", appID, hash).Take(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRedeemCodeNotFound
	}
	if err != nil {
		return nil, err
	}
	return &card, nil
}

// OpenCardIdentity signs in with a card no identity holds yet: it creates a onecard identity
// whose credential is the card and spends the card on it, in one transaction. A trial card makes
// a trial identity. There is no sign-up gift, since the card is what the identity holds.
//
// The card must still be redeemable, or the error says why. Two first logins with one card
// cannot both succeed: the card flips in a conditional update and the credential is unique per
// line, so the loser gets ErrRedeemCodeRedeemed or ErrCardNumberTaken and nothing is written.
func (s *RedeemCodeService) OpenCardIdentity(card *models.RedeemCode, code string, now time.Time) (*Identity, error) {
	if err := redeemableState(card, now); err != nil {
		return nil, err
	}
	input := CreateEndUserInput{AppID: card.AppID, Mode: models.EndUserModeOneCard, CardCode: code, Now: now}
	credential, err := buildCredential(input)
	if err != nil {
		return nil, err
	}
	grant, err := s.resolver.GrantFor(s.ctx, card.PurchaseID)
	if err != nil {
		return nil, err
	}
	grant.Trial = card.Kind == models.RedeemCodeKindTrial

	var identity *Identity
	err = s.db.Transaction(func(tx *gorm.DB) error {
		created, err := createEndUserInTx(tx, input, credential)
		if err != nil {
			return err
		}
		endUserID := created.EndUser.EndUserID
		update := tx.Model(&models.RedeemCode{}).
			Where("redeem_code_id = ? AND redeemed_at IS NULL AND revoked_at IS NULL AND expires_at > ?", card.RedeemCodeID, now).
			Updates(map[string]any{"redeemed_by_end_user_id": endUserID, "redeemed_at": now})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrRedeemCodeRedeemed
		}
		entitlement, err := applyGrantInTx(tx, card.AppID, endUserID, grant, now)
		if err != nil {
			return err
		}
		if err := recordCardCreditInTx(tx, card, endUserID, grant, nil, now); err != nil {
			return err
		}
		created.Entitlement = *entitlement
		identity = created
		return nil
	})
	if err != nil {
		return nil, err
	}
	return identity, nil
}

// RevokeResult counts what a revocation touched. Restricted counts the identities whose free
// device switches were stopped because a rebind card they had used was revoked.
type RevokeResult struct {
	Revoked    int `json:"revoked"`
	Reclaimed  int `json:"reclaimed"`
	Restricted int `json:"restricted"`
}

// RevokeByCode revokes one card by its number.
func (s *RedeemCodeService) RevokeByCode(appID, code string, now time.Time) (*RevokeResult, error) {
	hash, err := kit.HashCardCode(code)
	if err != nil {
		return nil, ErrRedeemCodeNotFound
	}
	var card models.RedeemCode
	err = s.db.Where("app_id = ? AND code_hash = ?", appID, hash).Take(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRedeemCodeNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.revoke(appID, card.PurchaseID, []string{card.RedeemCodeID}, now)
}

// RevokeCard revokes one card of a purchase, picked by its ID from the batch page.
func (s *RedeemCodeService) RevokeCard(appID, purchaseID, redeemCodeID string, now time.Time) (*RevokeResult, error) {
	if _, err := s.FindInPurchase(appID, purchaseID, redeemCodeID); err != nil {
		return nil, err
	}
	return s.revoke(appID, purchaseID, []string{redeemCodeID}, now)
}

// RevokeBatch revokes every card of one purchase that is not revoked yet.
func (s *RedeemCodeService) RevokeBatch(appID, purchaseID string, now time.Time) (*RevokeResult, error) {
	var ids []string
	err := s.db.Model(&models.RedeemCode{}).
		Where("app_id = ? AND purchase_id = ? AND revoked_at IS NULL", appID, purchaseID).
		Pluck("redeem_code_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return s.revoke(appID, purchaseID, ids, now)
}

// revoke marks the cards revoked and takes back what the redeemed ones granted, all or nothing.
// The grant is only looked up when a redeemed card needs it, so unredeemed cards of a purchase
// whose grant cannot be resolved can still be revoked. A used rebind card has nothing to take
// back, since the switch already happened; its user loses free switches instead.
func (s *RedeemCodeService) revoke(appID, purchaseID string, ids []string, now time.Time) (*RevokeResult, error) {
	var result *RevokeResult
	err := s.db.Transaction(func(tx *gorm.DB) error {
		revoked, err := revokeCardsInTx(tx, appID, ids, func() (Grant, error) { return s.resolver.GrantFor(s.ctx, purchaseID) },
			models.EnforceTagCardRevoke, now)
		result = revoked
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// revokeCardsInTx revokes cards in the caller's transaction and takes back what the redeemed ones
// granted; a refund revokes its purchase's cards the same way. grantFor is asked once, and only
// when a redeemed card needs it. A used rebind card stops its user's free switches instead, with
// the restriction recorded under tag: CardRevoke for a revocation, RefundReclaim for a refund.
func revokeCardsInTx(tx *gorm.DB, appID string, ids []string, grantFor func() (Grant, error), tag string, now time.Time) (*RevokeResult, error) {
	result := &RevokeResult{}
	var grant *Grant
	rebind := false
	for _, id := range ids {
		var card models.RedeemCode
		// Lock the card row before revoking so a concurrent Redeem or OpenCardIdentity
		// cannot commit a grant that this loop misses on a stale snapshot.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("app_id = ? AND redeem_code_id = ?", appID, id).Take(&card).Error; err != nil {
			return nil, err
		}
		update := tx.Model(&models.RedeemCode{}).
			Where("app_id = ? AND redeem_code_id = ? AND revoked_at IS NULL", appID, id).Update("revoked_at", now)
		if update.Error != nil {
			return nil, update.Error
		}
		if update.RowsAffected == 0 {
			continue
		}
		// Re-read after taking the write lock so dialects that ignore FOR UPDATE still
		// observe a redemption committed right before the revoke update.
		if err := tx.Where("app_id = ? AND redeem_code_id = ?", appID, id).Take(&card).Error; err != nil {
			return nil, err
		}
		result.Revoked++
		if card.RedeemedByEndUserID == nil {
			continue
		}
		if grant == nil && !rebind {
			resolved, err := grantFor()
			switch {
			case errors.Is(err, ErrItemCodeNotRedeemable):
				rebind = true
			case err != nil:
				return nil, err
			default:
				grant = &resolved
			}
		}
		if rebind {
			restricted, err := restrictForRebindTx(tx, appID, *card.RedeemedByEndUserID, tag, now)
			if err != nil {
				return nil, err
			}
			if restricted {
				result.Restricted++
			}
			continue
		}
		if _, err := reclaimGrantInTx(tx, appID, *card.RedeemedByEndUserID, *grant, now); err != nil {
			if errors.Is(err, ErrEntitlementNotFound) {
				// The identity was deleted since; there is nothing left to take back.
				continue
			}
			return nil, err
		}
		result.Reclaimed++
	}
	return result, nil
}
