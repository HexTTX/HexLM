package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/payment"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrPayUnavailable is the umbrella for "this way to pay cannot be used now": no config for the
	// wallet, no room left today, or the channel refused the order. The terminal answers 55.
	ErrPayUnavailable = errors.New("payment is unavailable")
	// ErrPaymentStarted is returned for a purchase that already picked a way to pay; changing the
	// way to pay means a new purchase.
	ErrPaymentStarted = errors.New("payment already started")
	// ErrNotifyUnknownMerchant is returned for a callback addressed to a config that does not exist.
	ErrNotifyUnknownMerchant = errors.New("callback for an unknown merchant config")
	// ErrNotifyRejected is returned for a callback that fails verification.
	ErrNotifyRejected = errors.New("callback rejected")
)

// payableChannels are the entries whose purchases are paid through a channel and closed by the
// payment window. Direct and wholesale orders are booked by hand and only reminded.
var payableChannels = []string{models.PurchaseChannelStore, models.PurchaseChannelInApp}

// paySweepBatch caps how many purchases one sweep looks at per step.
const paySweepBatch = 100

// PurchaseFulfiller hands out what a paid purchase bought. The web store and in-app sales each
// register theirs for their entry; a purchase whose entry has none stays Paid.
type PurchaseFulfiller func(ctx context.Context, db *gorm.DB, purchase *models.Purchase, now time.Time) error

var (
	purchaseFulfillersMu sync.RWMutex
	purchaseFulfillers   = map[string]PurchaseFulfiller{}
)

// RegisterPurchaseFulfiller sets the fulfiller of one purchase entry; nil removes it.
func RegisterPurchaseFulfiller(channel string, fulfiller PurchaseFulfiller) {
	purchaseFulfillersMu.Lock()
	defer purchaseFulfillersMu.Unlock()
	if fulfiller == nil {
		delete(purchaseFulfillers, channel)
		return
	}
	purchaseFulfillers[channel] = fulfiller
}

func purchaseFulfillerFor(channel string) PurchaseFulfiller {
	purchaseFulfillersMu.RLock()
	defer purchaseFulfillersMu.RUnlock()
	return purchaseFulfillers[channel]
}

// StartPaymentInput is the buyer's pick: which wallet and which kind of payment entry.
type StartPaymentInput struct {
	PurchaseID  string
	Wallet      string
	PaymentType payment.PaymentType
	Subject     string
	ClientIP    string
	ReturnURL   string
}

// PayEntry is what the buyer pays through: a QR code or a page to open, until ExpireAt.
type PayEntry struct {
	OutTradeNo       string
	MerchantConfigID string
	PayChannel       string
	QRCode           string
	PayURL           string
	ExpireAt         time.Time
}

// PaymentFlowService moves money-taking purchases from the buyer's pick to Paid or Closed.
type PaymentFlowService struct {
	db *gorm.DB
}

// NewPaymentFlowService creates the service. A DB may be injected for tests.
func NewPaymentFlowService(db ...*gorm.DB) *PaymentFlowService {
	return &PaymentFlowService{db: selectServiceDB(db...)}
}

// NotifyURL is where a config's channel sends its callbacks; the path names the config, so the
// callback is checked with that config's keys.
func NotifyURL(merchantConfigID string) string {
	return config.GetAppPublicBaseURL() + "/pay/notify/" + merchantConfigID
}

// Start pins the purchase to the config its line uses for the wallet, takes room on today's caps
// and opens the order at the channel. Pinning and taking room commit before the channel is
// called; if opening the gateway or creating the channel order fails, the held cap room is
// released immediately so gateway failures do not leak capacity across the payment window. A
// purchase is pinned once; another way to pay is another purchase.
func (s *PaymentFlowService) Start(input StartPaymentInput, now time.Time) (*PayEntry, error) {
	if config.GetAppPublicBaseURL() == "" {
		return nil, fmt.Errorf("%w: app.public_base_url is not set, so the channel has nowhere to call back", ErrPayUnavailable)
	}
	window := config.GetPayWindow()
	var purchase models.Purchase
	var merchant *models.MerchantConfig
	var holdToken uint64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("purchase_id = ?", input.PurchaseID).Take(&purchase).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPurchaseNotFound
			}
			return err
		}
		if purchase.Status != models.PurchaseStatusCreated || !slices.Contains(payableChannels, purchase.Channel) || purchase.AmountMinor <= 0 {
			return ErrPurchaseStateConflict
		}
		if purchase.PayStartedAt != nil {
			return ErrPaymentStarted
		}
		var app models.App
		if err := tx.Where("app_id = ?", purchase.AppID).Take(&app).Error; err != nil {
			return err
		}
		found, err := NewMerchantConfigService(tx).EffectiveMerchant(&app, input.Wallet)
		if err != nil {
			return err
		}
		if found == nil {
			return fmt.Errorf("%w: line %s collects no %s", ErrPayUnavailable, app.AppID, input.Wallet)
		}
		merchant = found
		allowed, token := reserveSourceHold(s.db, merchant, purchase.PurchaseID, input.ClientIP, purchase.AmountMinor, now, window)
		if !allowed {
			return fmt.Errorf("%w: %w", ErrPayUnavailable, ErrPayCapReached)
		}
		holdToken = token
		holds := payCapHoldsFor(&purchase, merchant, config.GetBuyerDayCapMinor())
		if err := holdPayCap(tx, holds, biztime.ToBizDateStr(now), purchase.AmountMinor, now); err != nil {
			if errors.Is(err, ErrPayCapReached) {
				return fmt.Errorf("%w: %w", ErrPayUnavailable, err)
			}
			return err
		}
		outTradeNo := kit.NewProtocolID(models.OutTradeNoPrefix)
		result := tx.Model(&models.Purchase{}).
			Where("purchase_id = ? AND status = ? AND pay_started_at IS NULL", purchase.PurchaseID, models.PurchaseStatusCreated).
			Updates(map[string]any{
				"merchant_config_id": merchant.MerchantConfigID, "pay_channel": merchant.PayChannel, "out_trade_no": outTradeNo,
				"pay_started_at": now, "cap_state": models.CapStateHeld,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrPaymentStarted
		}
		merchantID := merchant.MerchantConfigID
		purchase.MerchantConfigID, purchase.PayChannel = &merchantID, merchant.PayChannel
		purchase.OutTradeNo, purchase.PayStartedAt, purchase.CapState = &outTradeNo, &now, models.CapStateHeld
		return nil
	})
	if err != nil {
		releaseSourceHoldToken(s.db, input.PurchaseID, holdToken)
		return nil, err
	}

	expireAt := now.Add(window)
	gateway, err := openMerchantGateway(merchant, NotifyURL(merchant.MerchantConfigID))
	if err != nil {
		s.releaseFailedStart(&purchase, merchant, holdToken, now)
		return nil, fmt.Errorf("%w: %w", ErrPayUnavailable, err)
	}
	created, err := gateway.Create(&payment.CreatePaymentRequest{
		OrderNo: *purchase.OutTradeNo, AmountMinor: purchase.AmountMinor, Currency: purchase.Currency,
		Subject: input.Subject, PaymentType: input.PaymentType, NotifyURL: NotifyURL(merchant.MerchantConfigID),
		ReturnURL: input.ReturnURL, ClientIP: input.ClientIP, ExpireAt: &expireAt,
	})
	if err != nil {
		s.releaseFailedStart(&purchase, merchant, holdToken, now)
		return nil, fmt.Errorf("%w: %w", ErrPayUnavailable, err)
	}
	return &PayEntry{
		OutTradeNo: *purchase.OutTradeNo, MerchantConfigID: merchant.MerchantConfigID, PayChannel: merchant.PayChannel,
		QRCode: created.QRCode, PayURL: created.PayURL, ExpireAt: expireAt,
	}, nil
}

// releaseFailedStart immediately returns daily cap room when gateway initialization or order
// creation fails after Start pinned the purchase.
func (s *PaymentFlowService) releaseFailedStart(purchase *models.Purchase, merchant *models.MerchantConfig, holdToken uint64, now time.Time) {
	releaseSourceHoldToken(s.db, purchase.PurchaseID, holdToken)
	if merchant == nil {
		return
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return movePayCap(tx, purchase, payCapHoldsFor(purchase, merchant, 0), models.CapStateReleased, now)
	}); err != nil && kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf("releasing held cap room for failed start %s failed: %v", purchase.PurchaseID, err)
	}
}

// MerchantForNotify loads the config a callback path names; callbacks carry no owner.
func (s *PaymentFlowService) MerchantForNotify(merchantConfigID string) (*models.MerchantConfig, error) {
	var merchant models.MerchantConfig
	err := s.db.Where("merchant_config_id = ?", merchantConfigID).Take(&merchant).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotifyUnknownMerchant
	}
	if err != nil {
		return nil, err
	}
	return &merchant, nil
}

// HandleNotification checks a callback with the named config's keys and books what it reports.
// It returns nil once the callback is dealt with, including callbacks that only open a payment
// case, so the channel stops sending it; any other error asks the channel to send it again.
func (s *PaymentFlowService) HandleNotification(merchant *models.MerchantConfig, body []byte, headers map[string]string, now time.Time) error {
	gateway, err := openMerchantGateway(merchant, NotifyURL(merchant.MerchantConfigID))
	if err != nil {
		return err
	}
	notification, err := gateway.VerifyNotification(body, headers)
	if err != nil {
		alert.SendEvent("payment.verify_failed", alert.LevelWarning, "payment_verify:"+merchant.MerchantConfigID,
			"收款回调验签不过", "一条自称来自渠道的回调没有通过验签，已拒收。",
			alert.Field{Key: "user_id", Value: merchant.UserID}, alert.Field{Key: "merchant_config_id", Value: merchant.MerchantConfigID},
			alert.Field{Key: "error", Value: err.Error()})
		return fmt.Errorf("%w: %w", ErrNotifyRejected, err)
	}
	if notification.Status != payment.PaymentStatusPaid {
		return nil
	}
	_, err = s.confirmPaid(merchant, notification.OrderNo, notification.TradeNo, notification.AmountMinor, notification.PaidAt, models.PayCaseFoundByCallback, now)
	return err
}

// confirmPaid books money a channel says arrived for one of the config's orders. The callback and
// the active query both come here; the move to Paid is one conditional update, so only one of
// them moves the purchase. What does not fit a waiting purchase becomes a payment case instead of
// an automatic action: no order, a different amount, or a purchase already closed.
func (s *PaymentFlowService) confirmPaid(merchant *models.MerchantConfig, outTradeNo, txnID string, amountMinor int64, paidAt *time.Time, foundBy string, now time.Time) (paidOutcome, error) {
	if paidAt == nil {
		paidAt = &now
	}
	var moved *models.Purchase
	var outcome paidOutcome
	openCase := func(tx *gorm.DB, purchase *models.Purchase, kind, detail string) error {
		opened, err := recordPayCase(tx, merchant, purchase, kind, foundBy, outTradeNo, txnID, &amountMinor, detail, now)
		outcome.caseOpened = opened
		return err
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var purchase models.Purchase
		err := tx.Where("out_trade_no = ? AND merchant_config_id = ?", outTradeNo, merchant.MerchantConfigID).Take(&purchase).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openCase(tx, nil, models.PayCaseLocalMissing, "渠道说收到了钱，本地没有这个单号")
		}
		if err != nil {
			return err
		}
		if purchase.PlatformTxnID != nil && *purchase.PlatformTxnID != "" {
			if *purchase.PlatformTxnID == txnID {
				return nil
			}
			return openCase(tx, &purchase, models.PayCaseLocalMissing, "同一个单号又收到一笔流水")
		}
		if amountMinor != purchase.AmountMinor {
			return openCase(tx, &purchase, models.PayCaseAmountMismatch, fmt.Sprintf("本地 %d 分，渠道 %d 分", purchase.AmountMinor, amountMinor))
		}
		if purchase.Status != models.PurchaseStatusCreated {
			return openCase(tx, &purchase, models.PayCaseClosedButPaid, "这一单已是"+purchaseStatusWords(purchase.Status)+"，渠道又收到了钱")
		}
		// Checked before the write: on PostgreSQL a failed write ends the transaction, and the case
		// must still be recorded.
		var taken int64
		if err := tx.Model(&models.Purchase{}).Where("platform_txn_id = ? AND purchase_id <> ?", txnID, purchase.PurchaseID).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return openCase(tx, &purchase, models.PayCaseLocalMissing, "这笔流水已记在另一单上")
		}
		result := tx.Model(&models.Purchase{}).Where("purchase_id = ? AND status = ?", purchase.PurchaseID, models.PurchaseStatusCreated).
			Updates(map[string]any{"status": models.PurchaseStatusPaid, "platform_txn_id": txnID, "paid_at": *paidAt, "pay_entry": nil})
		if result.Error != nil {
			// A race with another purchase taking the same transaction: the channel sends again and
			// the check above records the case then.
			return result.Error
		}
		if result.RowsAffected != 1 {
			// Another path moved the purchase first; it books the money.
			return nil
		}
		holds := payCapHoldsFor(&purchase, merchant, 0)
		if err := movePayCap(tx, &purchase, holds, models.CapStateSettled, now); err != nil {
			return err
		}
		purchase.Status, purchase.PlatformTxnID, purchase.PaidAt = models.PurchaseStatusPaid, &txnID, paidAt
		moved = &purchase
		return nil
	})
	if err != nil || moved == nil {
		return outcome, err
	}
	releaseSourceHold(s.db, moved.PurchaseID)
	outcome.booked = true
	s.fulfill(moved, now)
	return outcome, nil
}

// purchaseStatusWords names a purchase state the way the console shows it, for case details.
func purchaseStatusWords(status string) string {
	words := map[string]string{
		models.PurchaseStatusCreated: "待支付", models.PurchaseStatusPaid: "已收款", models.PurchaseStatusFulfilled: "已履约",
		models.PurchaseStatusClosed: "已关闭", models.PurchaseStatusRefunded: "已退款",
	}[status]
	if words == "" {
		return status
	}
	return words
}

// paidOutcome tells what confirmPaid did with money a channel reported: booked it on the
// purchase, or opened a payment case. Both false means it was already booked.
type paidOutcome struct {
	booked, caseOpened bool
}

// fulfill hands a paid purchase to its entry's fulfiller. A failure leaves it Paid and schedules
// the next try; a purchase whose entry has no fulfiller waits as it is.
func (s *PaymentFlowService) fulfill(purchase *models.Purchase, now time.Time) {
	fulfiller := purchaseFulfillerFor(purchase.Channel)
	if fulfiller == nil {
		return
	}
	err := fulfiller(context.Background(), s.db, purchase, now)
	if err == nil {
		return
	}
	if kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf("fulfilling purchase %s failed: %v", purchase.PurchaseID, err)
	}
	if recordErr := s.recordFulfillFailure(purchase, err, now); recordErr != nil && kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf("recording the failed grant of purchase %s failed: %v", purchase.PurchaseID, recordErr)
	}
}

// SweepResult counts what one sweep did.
type SweepResult struct {
	Paid, Closed, Asked, Retried int
}

// Sweep is the second line of defense after the callback. Started payments past the query
// threshold are asked about: paid ones are booked. Past the payment window they are closed at the
// channel first and only then locally, releasing their room; a channel that cannot be reached
// leaves them for the next sweep. Purchases that never picked a way to pay have no channel order
// and close locally once the window has passed since they were made.
func (s *PaymentFlowService) Sweep(now time.Time) (SweepResult, error) {
	var result SweepResult
	window, queryAfter := config.GetPayWindow(), config.GetQueryAfter()

	var started []models.Purchase
	if err := s.db.Where("status = ? AND channel IN ? AND pay_started_at IS NOT NULL AND pay_started_at <= ?",
		models.PurchaseStatusCreated, payableChannels, now.Add(-queryAfter)).
		Order("pay_started_at").Limit(paySweepBatch).Find(&started).Error; err != nil {
		return result, err
	}
	merchants := map[string]*models.MerchantConfig{}
	for i := range started {
		purchase := &started[i]
		if purchase.MerchantConfigID == nil || purchase.OutTradeNo == nil {
			continue
		}
		merchant, ok := merchants[*purchase.MerchantConfigID]
		if !ok {
			var row models.MerchantConfig
			if err := s.db.Where("merchant_config_id = ?", *purchase.MerchantConfigID).Take(&row).Error; err != nil {
				continue
			}
			merchant, merchants[*purchase.MerchantConfigID] = &row, &row
		}
		gateway, err := openMerchantGateway(merchant, NotifyURL(merchant.MerchantConfigID))
		if err != nil {
			continue
		}
		result.Asked++
		order, err := gateway.Query(*purchase.OutTradeNo)
		if err != nil && payment.GetErrorCode(err) != payment.ErrCodeOrderNotFound {
			continue
		}
		if err == nil && order.Status == payment.PaymentStatusPaid {
			if outcome, err := s.confirmPaid(merchant, *purchase.OutTradeNo, order.TradeNo, order.AmountMinor, order.PaidAt, models.PayCaseFoundByQuery, now); err == nil && outcome.booked {
				result.Paid++
			}
			continue
		}
		// An order the channel closed by itself cannot take money any more; closing it again can
		// be refused as a bad state, so it closes locally at once.
		closedAtChannel := err == nil && order.Status == payment.PaymentStatusCancelled
		if !closedAtChannel && purchase.PayStartedAt.After(now.Add(-window)) {
			continue
		}
		if !closedAtChannel {
			if err := gateway.Close(*purchase.OutTradeNo); err != nil && payment.GetErrorCode(err) != payment.ErrCodeOrderNotFound {
				continue
			}
		}
		if closed, err := s.closeLocally(purchase, merchant, now); err == nil && closed {
			result.Closed++
		}
	}

	var unstarted []models.Purchase
	if err := s.db.Where("status = ? AND channel IN ? AND pay_started_at IS NULL AND purchased_at <= ?",
		models.PurchaseStatusCreated, payableChannels, now.Add(-window)).
		Order("purchased_at").Limit(paySweepBatch).Find(&unstarted).Error; err != nil {
		return result, err
	}
	for i := range unstarted {
		if closed, err := s.closeLocally(&unstarted[i], nil, now); err == nil && closed {
			result.Closed++
		}
	}

	// Paid purchases whose grant failed get their next try once it is due.
	var due []models.Purchase
	if err := s.db.Where("status = ? AND channel IN ? AND next_attempt_at IS NOT NULL AND next_attempt_at <= ?",
		models.PurchaseStatusPaid, payableChannels, now).
		Order("next_attempt_at").Limit(paySweepBatch).Find(&due).Error; err != nil {
		return result, err
	}
	for i := range due {
		s.fulfill(&due[i], now)
		result.Retried++
	}
	return result, nil
}

// closeLocally closes a purchase still waiting and releases its room and its coupon's use in one
// transaction.
func (s *PaymentFlowService) closeLocally(purchase *models.Purchase, merchant *models.MerchantConfig, now time.Time) (bool, error) {
	closed := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.Purchase{}).Where("purchase_id = ? AND status = ?", purchase.PurchaseID, models.PurchaseStatusCreated).
			Updates(map[string]any{"status": models.PurchaseStatusClosed, "pay_entry": nil, "buyer_email": ""})
		if result.Error != nil || result.RowsAffected != 1 {
			return result.Error
		}
		closed = true
		if err := releaseCouponOfInTx(tx, purchase.PurchaseID); err != nil {
			return err
		}
		if merchant == nil {
			return nil
		}
		return movePayCap(tx, purchase, payCapHoldsFor(purchase, merchant, 0), models.CapStateReleased, now)
	})
	if closed && err == nil {
		releaseSourceHold(s.db, purchase.PurchaseID)
	}
	return closed, err
}

// recordPayCase writes a payment case once and tells the owner; the same config, kind, order
// number and transaction number seen again is left as it is. It reports whether a case was new.
func recordPayCase(tx *gorm.DB, merchant *models.MerchantConfig, purchase *models.Purchase, kind, foundBy, outTradeNo, txnID string, remoteAmount *int64, detail string, now time.Time) (bool, error) {
	row := models.PayCase{
		PayCaseID: uuid.NewString(), UserID: merchant.UserID, MerchantConfigID: merchant.MerchantConfigID,
		Kind: kind, FoundBy: foundBy, Status: models.PayCaseStatusOpen, OutTradeNo: outTradeNo, PlatformTxnID: txnID,
		RemoteAmountMinor: remoteAmount, Detail: truncateRunes(detail, 200), FoundAt: now,
	}
	if purchase != nil {
		row.AppID, row.PurchaseID = &purchase.AppID, &purchase.PurchaseID
	}
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 1 {
		alert.SendEvent("payment.case_opened", alert.LevelWarning, "pay_case:"+row.PayCaseID,
			"有一笔收款要人工处理", detail+"。请到对账差异页核对。",
			alert.Field{Key: "user_id", Value: merchant.UserID}, alert.Field{Key: "kind", Value: kind},
			alert.Field{Key: "merchant_config_id", Value: merchant.MerchantConfigID}, alert.Field{Key: "out_trade_no", Value: outTradeNo})
	}
	return result.RowsAffected == 1, nil
}
