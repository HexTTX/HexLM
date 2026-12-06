package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrEntitlementNotFound is returned when the identity has no entitlement row.
	ErrEntitlementNotFound = errors.New("entitlement not found")
	// ErrEntitlementConflict means the row changed under a locked read, which should not happen;
	// the caller may retry the whole operation.
	ErrEntitlementConflict = errors.New("entitlement changed concurrently")
	// ErrFreezeNotApplicable: freezing needs time that is still running and not permanent. A
	// freeze card that hits this is not consumed.
	ErrFreezeNotApplicable = errors.New("freeze needs running, non-permanent time")
	// ErrNotFrozen is returned when an early unfreeze finds nothing frozen.
	ErrNotFrozen = errors.New("entitlement is not frozen")
	// ErrFeatAlreadyOwned: the identity already bought this feature. A feature card that hits
	// this is not consumed, and a later refund of the first purchase cannot strip a second one.
	ErrFeatAlreadyOwned = errors.New("feature is already owned")
	// ErrFeatCodesFull: the bought features no longer fit the column.
	ErrFeatCodesFull = errors.New("too many bought features")
	// ErrInsufficientCoins is returned when a deduction would take the balance below zero.
	ErrInsufficientCoins = errors.New("insufficient coins")
	// ErrCoinAmountInvalid rejects zero and negative deductions; letting a negative one through
	// would turn the conditional write into a top-up.
	ErrCoinAmountInvalid = errors.New("coin amount must be positive")
	// ErrOpIDInvalid rejects an empty or overlong operation ID.
	ErrOpIDInvalid = errors.New("invalid operation id")
	// ErrCoinSpendOpIDConflict rejects a retried OpID that carries a different deduction amount
	// than the spend already recorded under it.
	ErrCoinSpendOpIDConflict = errors.New("coin spend op_id already used with a different amount")
)

// maxOpIDLength is the longest operation ID a client may choose: the terminal protocol caps it at
// 64 bytes, the size of the op_id columns, and the terminal dispatch rejects longer ones.
const maxOpIDLength = 64

// maxOwnedFeatCodesLength is the size of entitlements.feat_codes.
const maxOwnedFeatCodesLength = 700

// EntitlementTimeActive reports whether time-based rights hold at now. Frozen time counts as
// expired: during a freeze the identity can still sign in and redeem, but nothing that needs
// valid time works, or a freeze card would be a discounted time card.
func EntitlementTimeActive(entitlement *models.Entitlement, now time.Time) bool {
	if entitlementFrozen(entitlement, now) {
		return false
	}
	if entitlement.ActiveTier == models.TimeTierLife {
		return true
	}
	return entitlement.ExpiresAt != nil && entitlement.ExpiresAt.After(now)
}

func entitlementFrozen(entitlement *models.Entitlement, now time.Time) bool {
	return entitlement.FreezeUntil != nil && entitlement.FreezeUntil.After(now)
}

// EntitlementService changes what identities hold. Every write is conditional and atomic.
type EntitlementService struct {
	db *gorm.DB
}

// NewEntitlementService creates an entitlement store. A DB may be injected for tests.
func NewEntitlementService(db ...*gorm.DB) *EntitlementService {
	return &EntitlementService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *EntitlementService) WithContext(ctx context.Context) *EntitlementService {
	if ctx == nil {
		return s
	}
	return &EntitlementService{db: s.db.WithContext(ctx)}
}

// Get loads the entitlement of one identity.
func (s *EntitlementService) Get(appID, endUserID string) (*models.Entitlement, error) {
	var entitlement models.Entitlement
	err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&entitlement).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEntitlementNotFound
	}
	if err != nil {
		return nil, err
	}
	return &entitlement, nil
}

// ApplyGrant adds one purchase's worth of time, coins or freeze to an identity.
func (s *EntitlementService) ApplyGrant(appID, endUserID string, grant Grant, now time.Time) (*models.Entitlement, error) {
	var result *models.Entitlement
	err := s.db.Transaction(func(tx *gorm.DB) error {
		updated, err := applyGrantInTx(tx, appID, endUserID, grant, now)
		result = updated
		return err
	})
	return result, err
}

// Reclaim takes back what a refunded or revoked purchase granted, clamping at zero: time never
// ends before now, coins never go negative, and a running freeze ends on the spot.
func (s *EntitlementService) Reclaim(appID, endUserID string, grant Grant, now time.Time) (*models.Entitlement, error) {
	var result *models.Entitlement
	err := s.db.Transaction(func(tx *gorm.DB) error {
		updated, err := reclaimGrantInTx(tx, appID, endUserID, grant, now)
		result = updated
		return err
	})
	return result, err
}

// Unfreeze ends a running freeze early and gives back only the frozen days already used:
// the unused part comes off ExpiresAt again, or the freeze would be time sold at freeze price.
// It returns the unused part it took off.
func (s *EntitlementService) Unfreeze(appID, endUserID string, now time.Time) (*models.Entitlement, time.Duration, error) {
	var result *models.Entitlement
	var unused time.Duration
	err := s.db.Transaction(func(tx *gorm.DB) error {
		updated, err := mutateEntitlement(tx, appID, endUserID, now, func(entitlement *models.Entitlement) error {
			if !entitlementFrozen(entitlement, now) {
				return ErrNotFrozen
			}
			unused = entitlement.FreezeUntil.Sub(now)
			if entitlement.ExpiresAt != nil {
				earlier := entitlement.ExpiresAt.Add(-unused)
				entitlement.ExpiresAt = &earlier
			}
			entitlement.FreezeUntil = nil
			return nil
		})
		result = updated
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return result, unused, nil
}

func applyGrantInTx(tx *gorm.DB, appID, endUserID string, grant Grant, now time.Time) (*models.Entitlement, error) {
	if err := grant.validate(); err != nil {
		return nil, err
	}
	return mutateEntitlement(tx, appID, endUserID, now, func(entitlement *models.Entitlement) error {
		holdsNothing := !EntitlementTimeActive(entitlement, now) && entitlement.CoinBalance == 0 && !entitlementFrozen(entitlement, now)
		switch grant.Kind {
		case GrantTime:
			if err := applyTimeGrantInTx(tx, appID, entitlement, grant, now); err != nil {
				return err
			}
		case GrantCoin:
			entitlement.CoinBalance += grant.Coins
			if err := applyCoinEditionInTx(tx, appID, entitlement, grant, now); err != nil {
				return err
			}
		case GrantFreeze:
			running := entitlement.ExpiresAt != nil && entitlement.ExpiresAt.After(now)
			if entitlement.ActiveTier == models.TimeTierLife || !running {
				return ErrFreezeNotApplicable
			}
			span, ok := secondsToDuration(grant.Seconds)
			if !ok {
				return fmt.Errorf("%w: freeze grant duration overflows", ErrItemCodeInvalid)
			}
			start := now
			if entitlementFrozen(entitlement, now) {
				start = *entitlement.FreezeUntil
			}
			freezeUntil := start.Add(span)
			expiresAt := entitlement.ExpiresAt.Add(span)
			entitlement.FreezeUntil, entitlement.ExpiresAt = &freezeUntil, &expiresAt
		case GrantFeat:
			codes := splitFeatCodes(entitlement.FeatCodes)
			if slices.Contains(codes, grant.Feat) {
				return ErrFeatAlreadyOwned
			}
			joined := strings.Join(append(codes, grant.Feat), ",")
			if len(joined) > maxOwnedFeatCodesLength {
				return ErrFeatCodesFull
			}
			entitlement.FeatCodes = joined
		}
		// A paid grant makes the whole entitlement paid; a free one only marks an identity that
		// held nothing before.
		if !grant.Trial {
			entitlement.TrialGrant = false
		} else if holdsNothing {
			entitlement.TrialGrant = true
		}
		return nil
	})
}

func reclaimGrantInTx(tx *gorm.DB, appID, endUserID string, grant Grant, now time.Time) (*models.Entitlement, error) {
	if err := grant.validate(); err != nil {
		return nil, err
	}
	return mutateEntitlement(tx, appID, endUserID, now, func(entitlement *models.Entitlement) error {
		switch grant.Kind {
		case GrantTime:
			if grant.Permanent {
				// The tier held before Life is not recorded; the remaining ExpiresAt still counts.
				if entitlement.ActiveTier == models.TimeTierLife {
					entitlement.ActiveTier = ""
				}
				dropEdition(entitlement, grant.EditionID)
				break
			}
			seconds, err := reclaimedTimeSeconds(tx, appID, entitlement, grant, now)
			if err != nil {
				return err
			}
			entitlement.ExpiresAt = clampedEarlier(entitlement.ExpiresAt, seconds, now)
		case GrantCoin:
			entitlement.CoinBalance -= grant.Coins
			if entitlement.CoinBalance < 0 {
				entitlement.CoinBalance = 0
			}
			dropEdition(entitlement, grant.EditionID)
		case GrantFreeze:
			entitlement.ExpiresAt = clampedEarlier(entitlement.ExpiresAt, grant.Seconds, now)
			if entitlementFrozen(entitlement, now) {
				entitlement.FreezeUntil = nil
			}
		case GrantFeat:
			// Locking a bought feature back always works: there is no amount to fall short of.
			codes := splitFeatCodes(entitlement.FeatCodes)
			entitlement.FeatCodes = strings.Join(slices.DeleteFunc(codes, func(code string) bool { return code == grant.Feat }), ",")
		}
		return nil
	})
}

// clampedEarlier moves expiresAt back by seconds but never before now.
func clampedEarlier(expiresAt *time.Time, seconds int64, now time.Time) *time.Time {
	if expiresAt == nil {
		return nil
	}
	span, ok := secondsToDuration(seconds)
	if !ok {
		earlier := now
		return &earlier
	}
	earlier := expiresAt.Add(-span)
	if earlier.Before(now) {
		earlier = now
	}
	return &earlier
}

// mutateEntitlement reads the row under a row lock, lets change edit it, and writes the edited
// columns back only if the revision still matches. SQLite ignores the lock clause and serializes
// writers itself; MySQL and Postgres need the locked read, because a plain re-read inside a
// repeatable-read transaction would keep returning the same stale snapshot.
func mutateEntitlement(tx *gorm.DB, appID, endUserID string, now time.Time, change func(*models.Entitlement) error) (*models.Entitlement, error) {
	var current models.Entitlement
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEntitlementNotFound
	}
	if err != nil {
		return nil, err
	}
	next := current
	if err := change(&next); err != nil {
		return nil, err
	}
	next.Revision = current.Revision + 1
	next.UpdatedAt = now
	result := tx.Model(&models.Entitlement{}).
		Where("entitlement_id = ? AND revision = ?", current.EntitlementID, current.Revision).
		Updates(map[string]any{
			"expires_at":          next.ExpiresAt,
			"active_tier":         next.ActiveTier,
			"coin_balance":        next.CoinBalance,
			"feat_codes":          next.FeatCodes,
			"freeze_until":        next.FreezeUntil,
			"active_edition_id":   next.ActiveEditionID,
			"rebind_free_used":    next.RebindFreeUsed,
			"rebind_period_start": next.RebindPeriodStart,
			"rebind_last_at":      next.RebindLastAt,
			"trial_grant":         next.TrialGrant,
			"revision":            next.Revision,
			"updated_at":          next.UpdatedAt,
		})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrEntitlementConflict
	}
	return &next, nil
}

// CoinDeductInput is one coin deduction. OpID is chosen by the client and makes retries safe.
type CoinDeductInput struct {
	AppID     string
	EndUserID string
	OpID      string
	Amount    int64
	Now       time.Time
}

// CoinDeductResult reports the balance after the deduction. Replayed is set when the OpID had
// already been charged, in which case nothing was deducted this time.
type CoinDeductResult struct {
	Balance  int64
	Replayed bool
}

// DeductCoins takes coins off in one conditional write that fails when the balance is short,
// and records the spend in the same transaction. A repeated OpID charges nothing a second time.
func (s *EntitlementService) DeductCoins(input CoinDeductInput) (*CoinDeductResult, error) {
	if input.Amount <= 0 {
		return nil, ErrCoinAmountInvalid
	}
	opID := strings.TrimSpace(input.OpID)
	if opID == "" || len(opID) > maxOpIDLength {
		return nil, fmt.Errorf("%w: 1-%d characters", ErrOpIDInvalid, maxOpIDLength)
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	if replayed, err := s.replayedSpend(input.AppID, input.EndUserID, opID, input.Amount); err != nil || replayed != nil {
		return replayed, err
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.Entitlement{}).
			Where("app_id = ? AND end_user_id = ? AND coin_balance >= ?", input.AppID, input.EndUserID, input.Amount).
			Updates(map[string]any{
				"coin_balance": gorm.Expr("coin_balance - ?", input.Amount),
				"revision":     gorm.Expr("revision + 1"),
				"updated_at":   now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			if _, err := s.getInTx(tx, input.AppID, input.EndUserID); err != nil {
				return err
			}
			return ErrInsufficientCoins
		}
		endUserID := input.EndUserID
		return tx.Create(&models.CoinSpend{
			SpendID: uuid.NewString(), EndUserID: &endUserID, AppID: input.AppID, OpID: opID, Amount: input.Amount, CreatedAt: now,
		}).Error
	})
	if isUniqueViolationOn(err, "coin_spends", "idx_coin_spends_op", "op_id") {
		// A concurrent request with the same OpID won; the rollback undid this deduction.
		return s.replayedSpend(input.AppID, input.EndUserID, opID, input.Amount)
	}
	if err != nil {
		return nil, err
	}
	entitlement, err := s.Get(input.AppID, input.EndUserID)
	if err != nil {
		return nil, err
	}
	return &CoinDeductResult{Balance: entitlement.CoinBalance}, nil
}

func (s *EntitlementService) replayedSpend(appID, endUserID, opID string, amount int64) (*CoinDeductResult, error) {
	var spend models.CoinSpend
	err := s.db.Where("end_user_id = ? AND app_id = ? AND op_id = ?", endUserID, appID, opID).Take(&spend).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if spend.Amount != amount {
		return nil, ErrCoinSpendOpIDConflict
	}
	entitlement, err := s.Get(appID, endUserID)
	if err != nil {
		return nil, err
	}
	return &CoinDeductResult{Balance: entitlement.CoinBalance, Replayed: true}, nil
}

func (s *EntitlementService) getInTx(tx *gorm.DB, appID, endUserID string) (*models.Entitlement, error) {
	var entitlement models.Entitlement
	err := tx.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&entitlement).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEntitlementNotFound
	}
	return &entitlement, err
}
