package services

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrRefundAskNotFound is returned for an ask that does not exist or is not the owner's.
	ErrRefundAskNotFound = errors.New("refund ask not found")
	// ErrRefundAskStateConflict is returned when an ask is not in the state a step starts from,
	// usually because someone else handled it first.
	ErrRefundAskStateConflict = errors.New("refund ask is not in a state this step starts from")
	// ErrRefundConfirmMismatch is returned when the typed confirmation is not the order number.
	ErrRefundConfirmMismatch = errors.New("confirmation is not the order number")
	// ErrRefundTextInvalid is returned for a reason or an answer that is required and missing, or
	// longer than allowed.
	ErrRefundTextInvalid = errors.New("refund reason or answer is missing or too long")
)

// RefundBlock says why a purchase cannot be refunded this way.
type RefundBlock string

// Why a purchase cannot be refunded. The first group stops everyone; the second only the buyer.
const (
	RefundBlockNotPaidOnline RefundBlock = "not_paid_online"
	RefundBlockNotFulfilled  RefundBlock = "not_fulfilled"
	RefundBlockRefunded      RefundBlock = "refunded"
	RefundBlockUnderWay      RefundBlock = "under_way"
	RefundBlockCaseKind      RefundBlock = "case_kind"

	RefundBlockDisabled      RefundBlock = "disabled"
	RefundBlockWindowPassed  RefundBlock = "window_passed"
	RefundBlockTooManyAsks   RefundBlock = "too_many_asks"
	RefundBlockNotStoreOrder RefundBlock = "not_store_order"
)

// RefundBlockedError carries why a refund cannot start.
type RefundBlockedError struct {
	Block RefundBlock
}

func (e *RefundBlockedError) Error() string {
	return "refund not allowed: " + string(e.Block)
}

func refundBlocked(block RefundBlock) error {
	return &RefundBlockedError{Block: block}
}

const (
	// refundTextMaxRunes caps a reason and an answer.
	refundTextMaxRunes = 200
	// buyerRejectedAsksMax is how many of the buyer's asks may be turned down before the order page
	// stops offering a new one.
	buyerRejectedAsksMax = 3
	// refundQueryMaxDelay caps the doubling wait between two questions about a refund in flight.
	refundQueryMaxDelay = time.Hour
	// refundQueryGiveUp is how long a refund may go without a clear answer before a person looks.
	refundQueryGiveUp = 72 * time.Hour
	// refundSweepBatch caps how many refunds one sweep asks about.
	refundSweepBatch = 100
)

// refundUnderWay are the states that hold a purchase: a new ask waits until the one before is done.
var refundUnderWay = []string{models.RefundAskPending, models.RefundAskRefunding, models.RefundAskFailed}

// RefundService runs refund asks from the request to the money being back and what the purchase
// granted taken back.
type RefundService struct {
	db *gorm.DB
}

// NewRefundService creates the service. A DB may be injected for tests.
func NewRefundService(db ...*gorm.DB) *RefundService {
	return &RefundService{db: selectServiceDB(db...)}
}

// BuyerRefundState is what the store order page shows about refunds: the latest ask, whether a
// new one may be made, and how long after payment asking stays open.
type BuyerRefundState struct {
	Latest      *models.RefundAsk
	CanAsk      bool
	Block       RefundBlock
	WindowHours int
}

// BuyerState reads the refund side of a store purchase for its order page.
func (s *RefundService) BuyerState(purchase *models.Purchase, now time.Time) (*BuyerRefundState, error) {
	state := &BuyerRefundState{}
	var latest models.RefundAsk
	err := s.db.Where("purchase_id = ?", purchase.PurchaseID).Order("submitted_at DESC").Take(&latest).Error
	if err == nil {
		state.Latest = &latest
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	block, hours, err := buyerBlock(s.db, purchase, now)
	if err != nil {
		return nil, err
	}
	state.CanAsk, state.Block, state.WindowHours = block == "", block, hours
	return state, nil
}

// buyerBlock says why the buyer may not ask for a refund of a store purchase now, empty when they
// may, with the line's refund window in hours.
func buyerBlock(db *gorm.DB, purchase *models.Purchase, now time.Time) (RefundBlock, int, error) {
	policy, err := NewLinePolicyService(db).GetStorePolicy(purchase.AppID)
	if err != nil {
		return "", 0, err
	}
	hours := policy.RefundWindowHours
	if block := refundableBlock(purchase); block != "" {
		return block, hours, nil
	}
	if purchase.Channel != models.PurchaseChannelStore {
		return RefundBlockNotStoreOrder, hours, nil
	}
	var app models.App
	if err := db.Select("app_id", "market_allow_refund").Where("app_id = ?", purchase.AppID).Take(&app).Error; err != nil {
		return "", 0, err
	}
	if !app.MarketAllowRefund {
		return RefundBlockDisabled, hours, nil
	}
	if purchase.PaidAt == nil || !now.Before(purchase.PaidAt.Add(time.Duration(hours)*time.Hour)) {
		return RefundBlockWindowPassed, hours, nil
	}
	var asks []models.RefundAsk
	if err := db.Select("status", "origin").Where("purchase_id = ?", purchase.PurchaseID).Find(&asks).Error; err != nil {
		return "", 0, err
	}
	rejected := 0
	for _, ask := range asks {
		if isUnderWay(ask.Status) {
			return RefundBlockUnderWay, hours, nil
		}
		if ask.Origin == models.RefundOriginBuyer && ask.Status == models.RefundAskRejected {
			rejected++
		}
	}
	if rejected >= buyerRejectedAsksMax {
		return RefundBlockTooManyAsks, hours, nil
	}
	return "", hours, nil
}

// refundableBlock says why a purchase cannot be refunded at all: only fulfilled store and in-app
// purchases paid through a channel can, and console orders paid offline, and only once.
func refundableBlock(purchase *models.Purchase) RefundBlock {
	if !paidOnline(purchase) && purchase.Channel != models.PurchaseChannelDirect {
		return RefundBlockNotPaidOnline
	}
	switch purchase.Status {
	case models.PurchaseStatusFulfilled:
		return ""
	case models.PurchaseStatusRefunded:
		return RefundBlockRefunded
	default:
		return RefundBlockNotFulfilled
	}
}

// paidOnline reports whether the purchase took its money through a channel, so the money can go
// back the same way.
func paidOnline(purchase *models.Purchase) bool {
	return (purchase.Channel == models.PurchaseChannelStore || purchase.Channel == models.PurchaseChannelInApp) &&
		purchase.MerchantConfigID != nil && purchase.OutTradeNo != nil && purchase.AmountMinor > 0
}

func isUnderWay(status string) bool {
	for _, s := range refundUnderWay {
		if s == status {
			return true
		}
	}
	return false
}

// refundText checks a reason or an answer: trimmed, required when asked for, at most 200 runes.
func refundText(text string, required bool) (string, error) {
	text = strings.TrimSpace(text)
	if (required && text == "") || utf8.RuneCountInString(text) > refundTextMaxRunes {
		return "", ErrRefundTextInvalid
	}
	return text, nil
}

// BuyerAsk records the buyer's ask from the store order page. It refunds nothing on the spot: the
// owner decides.
func (s *RefundService) BuyerAsk(purchaseID, reason string, now time.Time) (*models.RefundAsk, error) {
	reason, err := refundText(reason, true)
	if err != nil {
		return nil, err
	}
	var ask *models.RefundAsk
	var lineName string
	err = s.db.Transaction(func(tx *gorm.DB) error {
		purchase, err := lockPurchase(tx, purchaseID)
		if err != nil {
			return err
		}
		// Only store orders have an order page; any other purchase reads as one that does not exist.
		if purchase.Channel != models.PurchaseChannelStore {
			return ErrPurchaseNotFound
		}
		block, _, err := buyerBlock(tx, purchase, now)
		if err != nil {
			return err
		}
		if block != "" {
			return refundBlocked(block)
		}
		ask = newRefundAsk(purchase, models.RefundOriginBuyer, reason, now)
		ask.Status = models.RefundAskPending
		if err := tx.Create(ask).Error; err != nil {
			return err
		}
		lineName = lineNameOf(tx, purchase.AppID)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sendRefundEvent(s.db, "refund.requested", ask, "收到一条退款申请",
		fmt.Sprintf("%s 有买家申请退款，订单 %s。请到退款审批页处理。", lineName, ask.PurchaseID))
	return ask, nil
}

// lockPurchase reads a purchase under a row lock, so two asks for it cannot both start.
func lockPurchase(tx *gorm.DB, purchaseID string) (*models.Purchase, error) {
	var purchase models.Purchase
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("purchase_id = ?", purchaseID).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	return &purchase, nil
}

func newRefundAsk(purchase *models.Purchase, origin, reason string, now time.Time) *models.RefundAsk {
	id := kit.NewProtocolID(models.RefundAskIDPrefix)
	return &models.RefundAsk{
		AskID: id, DisplayCode: kit.DisplayCodeOf(id), PurchaseID: purchase.PurchaseID, AppID: purchase.AppID,
		Origin: origin, Reason: reason, SubmittedAt: now,
	}
}

// RefundOwnerInput is one owner step on an ask or a purchase: who takes it, the answer to the
// buyer where the step takes one, and the order number typed to confirm a step that moves money.
type RefundOwnerInput struct {
	OwnerID string
	Verdict string
	Confirm string
}

// ownedAsk loads an ask on one of the owner's lines.
func ownedAsk(tx *gorm.DB, ownerID, askID string) (*models.RefundAsk, *models.Purchase, error) {
	var ask models.RefundAsk
	err := tx.Where("ask_id = ? AND app_id IN (?)", askID, tx.Model(&models.App{}).Select("app_id").Where("user_id = ?", ownerID)).
		Take(&ask).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, ErrRefundAskNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	purchase, err := lockPurchase(tx, ask.PurchaseID)
	if err != nil {
		return nil, nil, err
	}
	return &ask, purchase, nil
}

// confirmed checks the order number typed to confirm a step that moves money.
func confirmed(purchase *models.Purchase, confirm string) error {
	if strings.TrimSpace(confirm) != purchase.DisplayCode {
		return ErrRefundConfirmMismatch
	}
	return nil
}

// moveAsk moves an ask from one state to another with the given columns, failing with a conflict
// when someone else moved it first.
func moveAsk(tx *gorm.DB, askID, from string, updates map[string]any) error {
	result := tx.Model(&models.RefundAsk{}).Where("ask_id = ? AND status = ?", askID, from).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrRefundAskStateConflict
	}
	return nil
}

// sendingUpdates are the columns an ask takes when it goes (again) to the channel: the refund
// number made once and kept, a reviewer, and the first question due a minute later in case the
// answer to the submission itself is lost.
func sendingUpdates(ask *models.RefundAsk, ownerID string, now time.Time) map[string]any {
	if ask.OutRefundNo == nil {
		number := kit.NewProtocolID(models.OutRefundNoPrefix)
		ask.OutRefundNo = &number
	}
	next := now.Add(time.Minute)
	return map[string]any{
		"status": models.RefundAskRefunding, "out_refund_no": *ask.OutRefundNo, "reviewed_by": ownerID, "reviewed_at": now,
		"fail_reason": "", "attempts": 0, "next_attempt_at": next,
	}
}

// Approve accepts a pending ask and sends the refund to the channel.
func (s *RefundService) Approve(askID string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	verdict, err := refundText(input.Verdict, false)
	if err != nil {
		return nil, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		ask, purchase, err := ownedAsk(tx, input.OwnerID, askID)
		if err != nil {
			return err
		}
		if err := confirmed(purchase, input.Confirm); err != nil {
			return err
		}
		updates := sendingUpdates(ask, input.OwnerID, now)
		updates["verdict"] = verdict
		return moveAsk(tx, askID, models.RefundAskPending, updates)
	})
	if err != nil {
		return nil, err
	}
	return s.submit(askID, now)
}

// Reject turns a pending ask down with an answer the buyer sees.
func (s *RefundService) Reject(askID string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	return s.turnDown(askID, models.RefundAskPending, input, now)
}

// Decline ends a failed ask without refunding: the owner decided not to, and says why.
func (s *RefundService) Decline(askID string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	return s.turnDown(askID, models.RefundAskFailed, input, now)
}

func (s *RefundService) turnDown(askID, from string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	verdict, err := refundText(input.Verdict, true)
	if err != nil {
		return nil, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if _, _, err := ownedAsk(tx, input.OwnerID, askID); err != nil {
			return err
		}
		return moveAsk(tx, askID, from, map[string]any{
			"status": models.RefundAskRejected, "verdict": verdict, "reviewed_by": input.OwnerID, "reviewed_at": now,
			"resolved_at": now, "next_attempt_at": nil,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.load(askID)
}

// Retry sends a failed refund to the channel again under the same refund number.
func (s *RefundService) Retry(askID string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		ask, purchase, err := ownedAsk(tx, input.OwnerID, askID)
		if err != nil {
			return err
		}
		if err := confirmed(purchase, input.Confirm); err != nil {
			return err
		}
		return moveAsk(tx, askID, models.RefundAskFailed, sendingUpdates(ask, input.OwnerID, now))
	})
	if err != nil {
		return nil, err
	}
	return s.submit(askID, now)
}

// MarkRefunded records that a failed refund was paid back outside HexLM: the purchase moves to
// Refunded and what it granted is taken back.
func (s *RefundService) MarkRefunded(askID string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		ask, purchase, err := ownedAsk(tx, input.OwnerID, askID)
		if err != nil {
			return err
		}
		if err := confirmed(purchase, input.Confirm); err != nil {
			return err
		}
		if ask.Status != models.RefundAskFailed {
			return ErrRefundAskStateConflict
		}
		return refundSucceededInTx(tx, ask, purchase, models.RefundAskFailed, input.OwnerID, "已线下退款", now)
	})
	if err != nil {
		return nil, err
	}
	return s.load(askID)
}

// Start refunds a fulfilled store or in-app purchase on the owner's own initiative, found by its
// order number on the refund page; it goes to the channel at once. A
// console order has no channel to go back through: the money was returned offline, and starting
// books it as refunded at once.
func (s *RefundService) Start(purchaseID, reason string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	reason, err := refundText(reason, true)
	if err != nil {
		return nil, err
	}
	var askID string
	offline := false
	err = s.db.Transaction(func(tx *gorm.DB) error {
		purchase, err := ownedPurchase(tx, input.OwnerID, purchaseID)
		if err != nil {
			return err
		}
		if err := confirmed(purchase, input.Confirm); err != nil {
			return err
		}
		if block := refundableBlock(purchase); block != "" {
			return refundBlocked(block)
		}
		if err := noAskUnderWay(tx, purchase.PurchaseID); err != nil {
			return err
		}
		if purchase.Channel == models.PurchaseChannelDirect {
			ask := newRefundAsk(purchase, models.RefundOriginOwner, reason, now)
			ask.Status, ask.CreatedBy, ask.ReviewedBy, ask.ReviewedAt = models.RefundAskRefunding, input.OwnerID, input.OwnerID, &now
			if err := tx.Create(ask).Error; err != nil {
				return err
			}
			askID, offline = ask.AskID, true
			return refundSucceededInTx(tx, ask, purchase, models.RefundAskRefunding, input.OwnerID, "", now)
		}
		ask, err := createSendingAsk(tx, purchase, models.RefundOriginOwner, reason, nil, input.OwnerID, now)
		askID = ask.AskID
		return err
	})
	if err != nil {
		return nil, err
	}
	if offline {
		return s.load(askID)
	}
	return s.submit(askID, now)
}

// StartFromPayCase refunds the purchase behind an open payment case: a paid purchase whose grant
// would not go out, or a closed one the channel took money for.
func (s *RefundService) StartFromPayCase(payCaseID, reason string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	reason, err := refundText(reason, true)
	if err != nil {
		return nil, err
	}
	var askID string
	err = s.db.Transaction(func(tx *gorm.DB) error {
		row, purchase, err := ownedCasePurchase(tx, input.OwnerID, payCaseID)
		if err != nil {
			return err
		}
		if err := confirmed(purchase, input.Confirm); err != nil {
			return err
		}
		wantStatus := map[string]string{models.PayCaseFulfillStuck: models.PurchaseStatusPaid, models.PayCaseClosedButPaid: models.PurchaseStatusClosed}[row.Kind]
		if wantStatus == "" {
			return refundBlocked(RefundBlockCaseKind)
		}
		if purchase.Status != wantStatus || purchase.MerchantConfigID == nil || purchase.OutTradeNo == nil {
			return refundBlocked(RefundBlockNotFulfilled)
		}
		if err := noAskUnderWay(tx, purchase.PurchaseID); err != nil {
			return err
		}
		ask, err := createSendingAsk(tx, purchase, models.RefundOriginPayCase, reason, &row.PayCaseID, input.OwnerID, now)
		askID = ask.AskID
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.submit(askID, now)
}

// RecordFromPayCase books a refund the owner already made at the channel, found by
// reconciliation: the ask lands as refunded, the purchase moves and its grant is taken back.
func (s *RefundService) RecordFromPayCase(payCaseID string, input RefundOwnerInput, now time.Time) (*models.RefundAsk, error) {
	var askID string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		row, purchase, err := ownedCasePurchase(tx, input.OwnerID, payCaseID)
		if err != nil {
			return err
		}
		if err := confirmed(purchase, input.Confirm); err != nil {
			return err
		}
		if row.Kind != models.PayCaseRefundMissing {
			return refundBlocked(RefundBlockCaseKind)
		}
		switch purchase.Status {
		case models.PurchaseStatusPaid, models.PurchaseStatusFulfilled, models.PurchaseStatusClosed:
		case models.PurchaseStatusRefunded:
			return refundBlocked(RefundBlockRefunded)
		default:
			return refundBlocked(RefundBlockNotFulfilled)
		}
		if err := noAskUnderWay(tx, purchase.PurchaseID); err != nil {
			return err
		}
		// The ask is written in flight and booked at once, so it goes through the same step as a
		// refund the channel confirms.
		ask := newRefundAsk(purchase, models.RefundOriginPayCase, "对账发现渠道已退款，补记已退", now)
		ask.Status, ask.CreatedBy, ask.PayCaseID = models.RefundAskRefunding, input.OwnerID, &row.PayCaseID
		ask.ReviewedBy, ask.ReviewedAt = input.OwnerID, &now
		if err := tx.Create(ask).Error; err != nil {
			return err
		}
		askID = ask.AskID
		return refundSucceededInTx(tx, ask, purchase, models.RefundAskRefunding, input.OwnerID, "已补记退款", now)
	})
	if err != nil {
		return nil, err
	}
	return s.load(askID)
}

// ownedPurchase loads a purchase on one of the owner's lines under a row lock.
func ownedPurchase(tx *gorm.DB, ownerID, purchaseID string) (*models.Purchase, error) {
	purchase, err := lockPurchase(tx, purchaseID)
	if err != nil {
		return nil, err
	}
	var owned int64
	if err := tx.Model(&models.App{}).Where("app_id = ? AND user_id = ?", purchase.AppID, ownerID).Count(&owned).Error; err != nil {
		return nil, err
	}
	if owned == 0 {
		return nil, ErrPurchaseNotFound
	}
	return purchase, nil
}

// ownedCasePurchase loads an open payment case of the owner and the purchase behind it.
func ownedCasePurchase(tx *gorm.DB, ownerID, payCaseID string) (*models.PayCase, *models.Purchase, error) {
	var row models.PayCase
	err := tx.Where("pay_case_id = ? AND user_id = ?", payCaseID, ownerID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, ErrPayCaseNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if row.Status != models.PayCaseStatusOpen {
		return nil, nil, ErrPayCaseResolved
	}
	if row.PurchaseID == nil {
		return nil, nil, refundBlocked(RefundBlockCaseKind)
	}
	purchase, err := lockPurchase(tx, *row.PurchaseID)
	if err != nil {
		return nil, nil, err
	}
	return &row, purchase, nil
}

func noAskUnderWay(tx *gorm.DB, purchaseID string) error {
	var open int64
	if err := tx.Model(&models.RefundAsk{}).Where("purchase_id = ? AND status IN ?", purchaseID, refundUnderWay).Count(&open).Error; err != nil {
		return err
	}
	if open > 0 {
		return refundBlocked(RefundBlockUnderWay)
	}
	return nil
}

// createSendingAsk writes an owner's ask that skips review and goes to the channel at once.
func createSendingAsk(tx *gorm.DB, purchase *models.Purchase, origin, reason string, payCaseID *string, ownerID string, now time.Time) (*models.RefundAsk, error) {
	ask := newRefundAsk(purchase, origin, reason, now)
	number, next := kit.NewProtocolID(models.OutRefundNoPrefix), now.Add(time.Minute)
	ask.Status, ask.CreatedBy, ask.PayCaseID, ask.OutRefundNo = models.RefundAskRefunding, ownerID, payCaseID, &number
	ask.ReviewedBy, ask.ReviewedAt, ask.NextAttemptAt = ownerID, &now, &next
	return ask, tx.Create(ask).Error
}

func (s *RefundService) load(askID string) (*models.RefundAsk, error) {
	var ask models.RefundAsk
	if err := s.db.Where("ask_id = ?", askID).Take(&ask).Error; err != nil {
		return nil, err
	}
	return &ask, nil
}

// refundTarget is everything a refund at the channel needs.
type refundTarget struct {
	ask      *models.RefundAsk
	purchase *models.Purchase
	merchant *models.MerchantConfig
	gateway  merchantGateway
}

// target loads an ask in flight with its purchase, the config that took the money and that
// config's gateway. A config gone since leaves nothing to refund through, so the ask fails.
func (s *RefundService) target(askID string, now time.Time) (*refundTarget, error) {
	ask, err := s.load(askID)
	if err != nil {
		return nil, err
	}
	var purchase models.Purchase
	err = s.db.Where("purchase_id = ?", ask.PurchaseID).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, s.failSettled(ask, "原订单已不存在，没法原路退", now)
	}
	if err != nil {
		return nil, err
	}
	if purchase.MerchantConfigID == nil || purchase.OutTradeNo == nil {
		return nil, s.failSettled(ask, "这一单没有走在线支付，没法原路退", now)
	}
	var merchant models.MerchantConfig
	err = s.db.Where("merchant_config_id = ?", *purchase.MerchantConfigID).Take(&merchant).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, s.failSettled(ask, "收这笔钱的收款配置已经删掉，没法原路退", now)
	}
	if err != nil {
		return nil, err
	}
	gateway, err := openMerchantGateway(&merchant, NotifyURL(merchant.MerchantConfigID))
	if err != nil {
		return nil, s.failSettled(ask, "收款配置打不开："+err.Error(), now)
	}
	return &refundTarget{ask: ask, purchase: &purchase, merchant: &merchant, gateway: gateway}, nil
}

// errRefundSettled reports that target already moved the ask to Failed.
var errRefundSettled = errors.New("refund ask settled while loading")

// submit sends an ask in Refunding to the channel and follows the answer. Whatever happens, the
// ask comes back as it stands; channel trouble is recorded on the ask, not returned.
func (s *RefundService) submit(askID string, now time.Time) (*models.RefundAsk, error) {
	target, err := s.target(askID, now)
	if err != nil {
		if errors.Is(err, errRefundSettled) {
			return s.load(askID)
		}
		return nil, err
	}
	ask, purchase := target.ask, target.purchase
	tradeNo := ""
	if purchase.PlatformTxnID != nil {
		tradeNo = *purchase.PlatformTxnID
	}
	answer, err := target.gateway.Refund(&payment.RefundRequest{
		OrderNo: *purchase.OutTradeNo, TradeNo: tradeNo, RefundNo: *ask.OutRefundNo, Currency: purchase.Currency,
		AmountMinor: purchase.AmountMinor, TotalAmountMinor: purchase.AmountMinor, Reason: truncateRunes(ask.Reason, 80),
	})
	switch {
	case err == nil:
		s.follow(target, answer, now)
	case payment.GetErrorCode(err) == payment.ErrCodeRefundFailed:
		_ = s.fail(ask, channelWords(err), now)
	default:
		// The submission may or may not have landed; one question settles it when the channel
		// can be asked, and otherwise the sweep asks again.
		s.ask(target, channelWords(err), now)
	}
	return s.load(askID)
}

// ask asks the channel how a refund in flight went. lastError is what went wrong before, used as
// the reason when the channel turns out never to have had the refund.
func (s *RefundService) ask(target *refundTarget, lastError string, now time.Time) {
	ask := target.ask
	answer, err := target.gateway.QueryRefund(&payment.RefundQueryRequest{
		OrderNo: *target.purchase.OutTradeNo, RefundNo: *ask.OutRefundNo, ChannelRefundNo: ask.PlatformRefundID,
	})
	switch {
	case err == nil:
		s.follow(target, answer, now)
	case payment.GetErrorCode(err) == payment.ErrCodeOrderNotFound:
		reason := "渠道没有这笔退款，提交没有成功"
		if lastError != "" {
			reason = lastError
		}
		_ = s.fail(ask, reason, now)
	case payment.GetErrorCode(err) == payment.ErrCodeChannelNotSupport:
		reason := "渠道没有给回退款单号，查不了这笔退款，请到渠道商户后台核对"
		if lastError != "" {
			reason = lastError + "；" + reason
		}
		_ = s.fail(ask, reason, now)
	default:
		s.later(ask, channelWords(err), now)
	}
}

// follow acts on what the channel said about a refund.
func (s *RefundService) follow(target *refundTarget, answer *payment.RefundResponse, now time.Time) {
	ask := target.ask
	if answer.RefundTradeNo != "" && answer.RefundTradeNo != ask.PlatformRefundID {
		if err := s.db.Model(&models.RefundAsk{}).Where("ask_id = ?", ask.AskID).Update("platform_refund_id", answer.RefundTradeNo).Error; err == nil {
			ask.PlatformRefundID = answer.RefundTradeNo
		}
	}
	switch answer.Status {
	case payment.RefundStatusSuccess:
		err := s.db.Transaction(func(tx *gorm.DB) error {
			purchase, err := lockPurchase(tx, ask.PurchaseID)
			if err != nil {
				return err
			}
			return refundSucceededInTx(tx, ask, purchase, models.RefundAskRefunding, ask.ReviewedBy, "已原路退款", now)
		})
		if err != nil && !errors.Is(err, ErrRefundAskStateConflict) && kit.Logger != nil {
			kit.SugaredLogger.Warnf("refund %s confirmed by the channel but not booked: %v", ask.AskID, err)
		}
	case payment.RefundStatusFailed:
		reason := answer.FailReason
		if reason == "" {
			reason = "渠道说这笔退款没有成功"
		}
		_ = s.fail(ask, reason, now)
	default:
		s.later(ask, "", now)
	}
}

// later schedules the next question about a refund in flight, waiting twice as long each time up
// to an hour. A refund the channel has given no clear answer about for three days goes to a person.
func (s *RefundService) later(ask *models.RefundAsk, lastError string, now time.Time) {
	since := ask.SubmittedAt
	if ask.ReviewedAt != nil {
		since = *ask.ReviewedAt
	}
	if now.Sub(since) >= refundQueryGiveUp {
		if lastError != "" {
			_ = s.fail(ask, "三天还查不出这笔退款的结果，请到渠道商户后台核对："+lastError, now)
		} else {
			_ = s.fail(ask, "渠道三天来一直说这笔退款还在处理，请到渠道商户后台核对", now)
		}
		return
	}
	delay := time.Minute << min(ask.Attempts, 6)
	if delay > refundQueryMaxDelay {
		delay = refundQueryMaxDelay
	}
	next := now.Add(delay)
	updates := map[string]any{"attempts": ask.Attempts + 1, "next_attempt_at": next}
	if lastError != "" {
		updates["fail_reason"] = truncateRunes(lastError, refundTextMaxRunes)
	}
	s.db.Model(&models.RefundAsk{}).Where("ask_id = ? AND status = ?", ask.AskID, models.RefundAskRefunding).Updates(updates)
}

// fail moves a refund in flight to Failed with the channel's words and tells the owner.
func (s *RefundService) fail(ask *models.RefundAsk, reason string, now time.Time) error {
	result := s.db.Model(&models.RefundAsk{}).Where("ask_id = ? AND status = ?", ask.AskID, models.RefundAskRefunding).
		Updates(map[string]any{"status": models.RefundAskFailed, "fail_reason": truncateRunes(reason, refundTextMaxRunes), "next_attempt_at": nil})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		sendRefundEvent(s.db, "refund.failed", ask, "一笔退款没有成功",
			fmt.Sprintf("%s 订单 %s 的退款没有成功：%s。请到退款审批页处理。", lineNameOf(s.db, ask.AppID), ask.PurchaseID, reason))
	}
	return nil
}

// failSettled fails an ask that cannot be followed up at all and reports it as settled.
func (s *RefundService) failSettled(ask *models.RefundAsk, reason string, now time.Time) error {
	if err := s.fail(ask, reason, now); err != nil {
		return err
	}
	return errRefundSettled
}

// refundSucceededInTx books a refund the channel confirmed, or a person recorded, in the caller's
// transaction: the ask ends refunded, the purchase moves to Refunded (a closed purchase stays
// closed), what it granted is taken back, its room on the daily cap is released, a buyer email
// still waiting is dropped and the payment case it came from is resolved with resolution.
func refundSucceededInTx(tx *gorm.DB, ask *models.RefundAsk, purchase *models.Purchase, from, by, resolution string, now time.Time) error {
	if err := moveAsk(tx, ask.AskID, from, map[string]any{
		"status": models.RefundAskRefunded, "resolved_at": now, "reclaimed_at": now, "next_attempt_at": nil,
	}); err != nil {
		return err
	}
	granted := purchase.Status == models.PurchaseStatusFulfilled
	switch purchase.Status {
	case models.PurchaseStatusFulfilled, models.PurchaseStatusPaid:
		if err := advancePurchaseInTx(tx, purchase.PurchaseID, models.PurchaseStatusRefunded, now); err != nil {
			return err
		}
	case models.PurchaseStatusClosed:
		// The state machine has no move out of Closed: the money went back, the order never was.
	default:
		return ErrPurchaseStateConflict
	}
	if err := tx.Model(&models.Purchase{}).Where("purchase_id = ?", purchase.PurchaseID).
		Updates(map[string]any{"buyer_email": "", "next_attempt_at": nil}).Error; err != nil {
		return err
	}
	if granted {
		if err := reclaimPurchaseInTx(tx, purchase, now); err != nil {
			return err
		}
	}
	if purchase.MerchantConfigID != nil {
		var merchant models.MerchantConfig
		if err := tx.Where("merchant_config_id = ?", *purchase.MerchantConfigID).Take(&merchant).Error; err == nil {
			if err := movePayCap(tx, purchase, payCapHoldsFor(purchase, &merchant, 0), models.CapStateReleased, now); err != nil {
				return err
			}
		}
	}
	if ask.PayCaseID != nil {
		resolver := by
		if err := tx.Model(&models.PayCase{}).Where("pay_case_id = ? AND status = ?", *ask.PayCaseID, models.PayCaseStatusOpen).
			Updates(map[string]any{"status": models.PayCaseStatusResolved, "resolution": resolution, "resolved_by": &resolver, "resolved_at": now}).Error; err != nil {
			return err
		}
	}
	return nil
}

// reclaimPurchaseInTx takes back what a fulfilled purchase granted: its cards are
// revoked, redeemed ones taken back from whoever redeemed them and used rebind cards stop their
// users' free switches; an in-app or personal console purchase granted straight onto its buyer is
// taken back there. Any invite reward card triggered by the purchase is also revoked. An ad order
// granted nothing.
func reclaimPurchaseInTx(tx *gorm.DB, purchase *models.Purchase, now time.Time) error {
	if purchase.ItemType == models.ItemTypeSeatPack {
		return reclaimSeatOrderInTx(tx, purchase, now)
	}
	var ids []string
	if err := tx.Model(&models.RedeemCode{}).Where("app_id = ? AND purchase_id = ?", purchase.AppID, purchase.PurchaseID).
		Pluck("redeem_code_id", &ids).Error; err != nil {
		return err
	}
	if len(ids) > 0 {
		if _, err := revokeCardsInTx(tx, purchase.AppID, ids, func() (Grant, error) { return PurchaseGrant(purchase) },
			models.EnforceTagRefundReclaim, now); err != nil {
			return err
		}
		return clawbackInviteRewardsInTx(tx, purchase, now)
	}
	grantedOnto := purchase.Channel == models.PurchaseChannelInApp || purchase.Channel == models.PurchaseChannelDirect
	if !grantedOnto || purchase.EndUserID == nil || purchase.ItemType == models.ItemTypeRebind || purchase.ItemType == models.ItemTypeBizAd {
		return clawbackInviteRewardsInTx(tx, purchase, now)
	}
	grant, err := PurchaseGrant(purchase)
	if err != nil {
		return err
	}
	if _, err := reclaimGrantInTx(tx, purchase.AppID, *purchase.EndUserID, grant, now); err != nil && !errors.Is(err, ErrEntitlementNotFound) {
		return err
	}
	return clawbackInviteRewardsInTx(tx, purchase, now)
}

// clawbackInviteRewardsInTx revokes any issued invite reward cards triggered by the refunded
// purchase so refunding an invitee's payment does not leave the inviter with a free minted card.
func clawbackInviteRewardsInTx(tx *gorm.DB, purchase *models.Purchase, now time.Time) error {
	var rewards []models.InviteReward
	if err := tx.Where("app_id = ? AND status = ? AND purchase_id IS NOT NULL AND trigger_purchase_id = ?",
		purchase.AppID, models.InviteRewardIssued, purchase.PurchaseID).Find(&rewards).Error; err != nil {
		return err
	}
	seen := make(map[string]bool, len(rewards))
	for _, reward := range rewards {
		seen[reward.RewardID] = true
	}

	// Legacy rewards created before trigger_purchase_id existed carry a NULL trigger column; claw
	// them back if the refunded purchase was the invitee's only paid purchase.
	inviteeIDs := []string{}
	if purchase.EndUserID != nil && *purchase.EndUserID != "" {
		inviteeIDs = append(inviteeIDs, *purchase.EndUserID)
	}
	var redeemers []string
	if err := tx.Model(&models.RedeemCode{}).
		Where("app_id = ? AND purchase_id = ? AND redeemed_by_end_user_id IS NOT NULL", purchase.AppID, purchase.PurchaseID).
		Distinct("redeemed_by_end_user_id").Pluck("redeemed_by_end_user_id", &redeemers).Error; err != nil {
		return err
	}
	for _, id := range redeemers {
		if id != "" && !slices.Contains(inviteeIDs, id) {
			inviteeIDs = append(inviteeIDs, id)
		}
	}
	if len(inviteeIDs) > 0 {
		var legacy []models.InviteReward
		if err := tx.Where("app_id = ? AND status = ? AND purchase_id IS NOT NULL AND trigger_purchase_id IS NULL AND invitee_id IN ?",
			purchase.AppID, models.InviteRewardIssued, inviteeIDs).Find(&legacy).Error; err != nil {
			return err
		}
		for _, reward := range legacy {
			if seen[reward.RewardID] {
				continue
			}
			otherPaid, err := inviteeHasOtherPaidPurchaseInTx(tx, purchase.AppID, reward.InviteeID, purchase.PurchaseID)
			if err != nil {
				return err
			}
			if !otherPaid {
				rewards = append(rewards, reward)
				seen[reward.RewardID] = true
			}
		}
	}

	for _, reward := range rewards {
		if reward.PurchaseID == nil || *reward.PurchaseID == "" {
			continue
		}
		var cardIDs []string
		if err := tx.Model(&models.RedeemCode{}).
			Where("app_id = ? AND purchase_id = ? AND revoked_at IS NULL", purchase.AppID, *reward.PurchaseID).
			Pluck("redeem_code_id", &cardIDs).Error; err != nil {
			return err
		}
		if len(cardIDs) == 0 {
			continue
		}
		var rewardPurchase models.Purchase
		if err := tx.Where("app_id = ? AND purchase_id = ?", purchase.AppID, *reward.PurchaseID).Take(&rewardPurchase).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return err
		}
		if _, err := revokeCardsInTx(tx, purchase.AppID, cardIDs, func() (Grant, error) { return PurchaseGrant(&rewardPurchase) },
			models.EnforceTagRefundReclaim, now); err != nil {
			return err
		}
	}
	return nil
}

func inviteeHasOtherPaidPurchaseInTx(tx *gorm.DB, appID, inviteeID, excludePurchaseID string) (bool, error) {
	liveStatuses := []string{models.PurchaseStatusPaid, models.PurchaseStatusFulfilled}
	var directCount int64
	if err := tx.Model(&models.Purchase{}).
		Where("app_id = ? AND end_user_id = ? AND channel = ? AND purchase_id <> ? AND amount_minor > 0 AND status IN ?",
			appID, inviteeID, models.PurchaseChannelInApp, excludePurchaseID, liveStatuses).
		Count(&directCount).Error; err != nil {
		return false, err
	}
	if directCount > 0 {
		return true, nil
	}
	otherStorePurchases := tx.Model(&models.Purchase{}).Select("purchase_id").
		Where("app_id = ? AND channel = ? AND purchase_id <> ? AND amount_minor > 0 AND status IN ?",
			appID, models.PurchaseChannelStore, excludePurchaseID, liveStatuses)
	var cardCount int64
	if err := tx.Model(&models.RedeemCode{}).
		Where("app_id = ? AND kind = ? AND redeemed_by_end_user_id = ? AND purchase_id IN (?)",
			appID, models.RedeemCodeKindPaid, inviteeID, otherStorePurchases).
		Count(&cardCount).Error; err != nil {
		return false, err
	}
	return cardCount > 0, nil
}

// RefundSweepResult counts what one sweep did.
type RefundSweepResult struct {
	Asked, Refunded, Failed int
}

// Sweep asks the channels about refunds in flight whose next question is due.
func (s *RefundService) Sweep(now time.Time) (RefundSweepResult, error) {
	var result RefundSweepResult
	var due []models.RefundAsk
	dueCond, dueAt := instantCondition(s.db, "next_attempt_at", "<=", now)
	if err := s.db.Where("status = ? AND next_attempt_at IS NOT NULL", models.RefundAskRefunding).Where(dueCond, dueAt).
		Order("next_attempt_at").Limit(refundSweepBatch).Find(&due).Error; err != nil {
		return result, err
	}
	for i := range due {
		target, err := s.target(due[i].AskID, now)
		if err != nil {
			if errors.Is(err, errRefundSettled) {
				result.Failed++
			}
			continue
		}
		result.Asked++
		s.ask(target, target.ask.FailReason, now)
		if after, err := s.load(due[i].AskID); err == nil {
			switch after.Status {
			case models.RefundAskRefunded:
				result.Refunded++
			case models.RefundAskFailed:
				result.Failed++
			}
		}
	}
	return result, nil
}

// RunRefundPass runs one sweep; the scheduler calls it, and failures are logged rather than returned.
func (s *RefundService) RunRefundPass(now time.Time) {
	result, err := s.Sweep(now)
	if kit.Logger == nil {
		return
	}
	if err != nil {
		kit.SugaredLogger.Warnf("refund sweep failed: %v", err)
	} else if result.Refunded+result.Failed > 0 {
		kit.SugaredLogger.Infof("refund sweep settled refunds: asked %d, refunded %d, failed %d", result.Asked, result.Refunded, result.Failed)
	}
}

// channelWords is what a channel said, without the error code wrapping it.
func channelWords(err error) string {
	var paymentErr *payment.PaymentError
	if errors.As(err, &paymentErr) && paymentErr.Message != "" {
		return paymentErr.Message
	}
	return err.Error()
}

func lineNameOf(db *gorm.DB, appID string) string {
	var app models.App
	if err := db.Select("name").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return appID
	}
	return app.Name
}

// sendRefundEvent tells the line's owner about a refund through the alert channels.
func sendRefundEvent(db *gorm.DB, event string, ask *models.RefundAsk, title, message string) {
	var app models.App
	owner := ""
	if err := db.Select("user_id").Where("app_id = ?", ask.AppID).Take(&app).Error; err == nil {
		owner = app.UserID
	}
	alert.SendEvent(event, alert.LevelWarning, event+":"+ask.AskID, title, message,
		alert.Field{Key: "user_id", Value: owner}, alert.Field{Key: "app_id", Value: ask.AppID},
		alert.Field{Key: "purchase_id", Value: ask.PurchaseID}, alert.Field{Key: "ask_id", Value: ask.AskID})
}
