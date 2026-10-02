package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Retrying a grant: one try when the money arrives, then the sweep tries
// fulfillRetries more times, the first a minute later and each wait twice the one before. After
// that a person takes over through a FulfillStuck case.
const (
	fulfillRetries   = 5
	fulfillRetryBase = time.Minute
)

// Retrying an order mail: the wait doubles from a minute up to a day, until
// the cards' redeem deadline. A claim holds a mail for orderMailClaim while it is being sent.
const (
	orderMailRetryBase = time.Minute
	orderMailRetryMax  = 24 * time.Hour
	orderMailClaim     = 10 * time.Minute
	orderMailBatch     = 50
)

// OrderMailSender sends one plain-text mail through an owner's email service, given in the
// key/value form SenderConfigService.EnabledSender returns.
type OrderMailSender func(configs map[string]string, to, subject, body string) error

var (
	orderMailSenderMu sync.RWMutex
	orderMailSender   OrderMailSender
)

// RegisterStoreFulfillment hands paid store purchases to the store fulfiller and sends their order
// mails through send. The mail sender sits above this package, so startup passes it in; without one
// no mail goes out and buyers read their cards on the order page.
func RegisterStoreFulfillment(send OrderMailSender) {
	RegisterPurchaseFulfiller(models.PurchaseChannelStore, fulfillStorePurchase)
	orderMailSenderMu.Lock()
	orderMailSender = send
	orderMailSenderMu.Unlock()
}

func currentOrderMailSender() OrderMailSender {
	orderMailSenderMu.RLock()
	defer orderMailSenderMu.RUnlock()
	return orderMailSender
}

// fulfillStorePurchase issues the cards of a paid store purchase and moves it to Fulfilled in one
// transaction: one card, or N for a ReBind:N order, each switching devices once.
// A buyer email makes the order mail due at once.
func fulfillStorePurchase(ctx context.Context, db *gorm.DB, purchase *models.Purchase, now time.Time) error {
	count := int64(1)
	if purchase.ItemType == models.ItemTypeRebind {
		rebinds, err := ParseRebindCount(purchase.ItemCode)
		if err != nil {
			return err
		}
		count = rebinds
	} else if _, err := PurchaseGrant(purchase); err != nil {
		return err
	}
	mailDue := false
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := mintRedeemCodesInTx(tx, MintInput{
			AppID: purchase.AppID, PurchaseID: purchase.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: int(count),
			ExpiresAt: RedeemDeadline(models.RedeemCodeKindPaid, now), Now: now,
		}); err != nil {
			return err
		}
		if err := advancePurchaseInTx(tx, purchase.PurchaseID, models.PurchaseStatusFulfilled, now); err != nil {
			return err
		}
		var current models.Purchase
		if err := tx.Select("buyer_email").Where("purchase_id = ?", purchase.PurchaseID).Take(&current).Error; err != nil {
			return err
		}
		mailDue = current.BuyerEmail != ""
		updates := map[string]any{"attempts": 0, "next_attempt_at": nil, "pay_entry": nil}
		if mailDue {
			updates["next_attempt_at"] = now
		}
		return tx.Model(&models.Purchase{}).Where("purchase_id = ?", purchase.PurchaseID).Updates(updates).Error
	})
	if err != nil {
		return err
	}
	if mailDue && currentOrderMailSender() != nil {
		go func(purchaseID string) {
			if _, err := NewStoreCheckoutService(db).deliverOrderMail(purchaseID, time.Now()); err != nil && kit.Logger != nil {
				kit.Logger.Warn("order mail not sent yet", zap.String("purchase_id", purchaseID), zap.Error(err))
			}
		}(purchase.PurchaseID)
	}
	return nil
}

// recordFulfillFailure counts a failed grant and schedules the next try. Past the last retry it
// stops and opens a FulfillStuck case; the purchase stays Paid, with no automatic refund.
func (s *PaymentFlowService) recordFulfillFailure(purchase *models.Purchase, cause error, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var current models.Purchase
		err := tx.Where("purchase_id = ? AND status = ?", purchase.PurchaseID, models.PurchaseStatusPaid).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		attempts := current.Attempts + 1
		updates := map[string]any{"attempts": attempts, "next_attempt_at": nil}
		if attempts <= fulfillRetries {
			updates["next_attempt_at"] = now.Add(fulfillRetryBase << (attempts - 1))
		}
		result := tx.Model(&models.Purchase{}).Where("purchase_id = ? AND status = ? AND attempts = ?", current.PurchaseID, models.PurchaseStatusPaid, current.Attempts).
			Updates(updates)
		if result.Error != nil || result.RowsAffected != 1 || attempts <= fulfillRetries || current.MerchantConfigID == nil {
			return result.Error
		}
		var merchant models.MerchantConfig
		if err := tx.Where("merchant_config_id = ?", *current.MerchantConfigID).Take(&merchant).Error; err != nil {
			return err
		}
		outTradeNo, txnID := "", ""
		if current.OutTradeNo != nil {
			outTradeNo = *current.OutTradeNo
		}
		if current.PlatformTxnID != nil {
			txnID = *current.PlatformTxnID
		}
		detail := fmt.Sprintf("钱到了，发了 %d 次都没发出去：%v", attempts, cause)
		_, err = recordPayCase(tx, &merchant, &current, models.PayCaseFulfillStuck, models.PayCaseFoundByFulfill, outTradeNo, txnID, nil, detail, now)
		return err
	})
}

// RunOrderMailPass sends the order mails that are due; the payment sweep runs it each minute and
// failures are logged rather than returned.
func (s *StoreCheckoutService) RunOrderMailPass(now time.Time) {
	sent, err := s.DeliverOrderMails(now)
	if kit.Logger == nil {
		return
	}
	if err != nil {
		kit.Logger.Warn("order mail pass failed", zap.Error(err))
	} else if sent > 0 {
		kit.Logger.Info("order mails sent", zap.Int("sent", sent))
	}
}

// DeliverOrderMails sends the order mails that are due, and drops the emails no mail will go to
// any more: of orders closed or refunded, and of orders past the redeem window.
func (s *StoreCheckoutService) DeliverOrderMails(now time.Time) (int, error) {
	if err := s.db.Model(&models.Purchase{}).
		Where("channel = ? AND buyer_email <> '' AND (status IN ? OR purchased_at < ?)", models.PurchaseChannelStore,
			[]string{models.PurchaseStatusClosed, models.PurchaseStatusRefunded}, now.Add(-config.GetRedeemTTL(false))).
		Update("buyer_email", "").Error; err != nil {
		return 0, err
	}
	if currentOrderMailSender() == nil {
		return 0, nil
	}
	var due []models.Purchase
	if err := s.db.Select("purchase_id").
		Where("channel = ? AND status = ? AND buyer_email <> '' AND next_attempt_at IS NOT NULL AND next_attempt_at <= ?",
			models.PurchaseChannelStore, models.PurchaseStatusFulfilled, now).
		Order("next_attempt_at").Limit(orderMailBatch).Find(&due).Error; err != nil {
		return 0, err
	}
	sent := 0
	for _, purchase := range due {
		if ok, err := s.deliverOrderMail(purchase.PurchaseID, now); err == nil && ok {
			sent++
		}
	}
	return sent, nil
}

// deliverOrderMail sends one order's mail. It first claims the mail by moving its next try ahead,
// so the send right after fulfilment and the sweep never mail the same order twice. Cards already
// redeemed, revoked or expired, a refund, or the redeem deadline end the wait without a mail.
func (s *StoreCheckoutService) deliverOrderMail(purchaseID string, now time.Time) (bool, error) {
	send := currentOrderMailSender()
	if send == nil {
		return false, nil
	}
	claim := s.db.Model(&models.Purchase{}).
		Where("purchase_id = ? AND status = ? AND buyer_email <> '' AND next_attempt_at IS NOT NULL AND next_attempt_at <= ?",
			purchaseID, models.PurchaseStatusFulfilled, now).
		Update("next_attempt_at", now.Add(orderMailClaim))
	if claim.Error != nil || claim.RowsAffected != 1 {
		return false, claim.Error
	}
	var purchase models.Purchase
	if err := s.db.Where("purchase_id = ?", purchaseID).Take(&purchase).Error; err != nil {
		return false, err
	}
	done := func() error {
		return s.db.Model(&models.Purchase{}).Where("purchase_id = ?", purchaseID).
			Updates(map[string]any{"buyer_email": "", "attempts": 0, "next_attempt_at": nil}).Error
	}
	retry := func(cause error) (bool, error) {
		attempts := purchase.Attempts + 1
		wait := orderMailRetryMax
		if attempts <= 11 {
			wait = min(orderMailRetryBase<<(attempts-1), orderMailRetryMax)
		}
		if err := s.db.Model(&models.Purchase{}).Where("purchase_id = ?", purchaseID).
			Updates(map[string]any{"attempts": attempts, "next_attempt_at": now.Add(wait)}).Error; err != nil {
			return false, err
		}
		return false, cause
	}

	if purchase.FulfilledAt == nil {
		return false, done()
	}
	deadline := RedeemDeadline(models.RedeemCodeKindPaid, *purchase.FulfilledAt)
	if !now.Before(deadline) {
		return false, done()
	}
	var app models.App
	if err := s.db.Where("app_id = ?", purchase.AppID).Take(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, done()
		}
		return retry(err)
	}
	codes, err := NewPurchaseRedeemCodeService(s.db).LiveCodesByPurchase(purchase.AppID, []string{purchase.PurchaseID}, now)
	if err != nil {
		return retry(err)
	}
	if len(codes[purchase.PurchaseID]) == 0 {
		return false, done()
	}
	sender, configs, err := NewSenderConfigService(s.db).EnabledSender(app.UserID, models.SenderChannelEmail)
	if err != nil {
		return retry(err)
	}
	if sender == nil {
		return retry(errors.New("the owner has no email service enabled"))
	}
	email, err := openBuyerEmail(purchase.PurchaseID, purchase.BuyerEmail)
	if err != nil {
		// An email that cannot be opened will never be sent; keeping it serves nobody.
		return false, errors.Join(err, done())
	}
	words, err := PurchaseItemWords(s.db, &purchase)
	if err != nil {
		return retry(err)
	}
	subject, body := orderMailText(app.Name, words, &purchase, codes[purchase.PurchaseID], deadline)
	if err := send(configs, email, subject, body); err != nil {
		return retry(err)
	}
	return true, done()
}

// orderMailText writes the order mail: the order number, the order page, the cards and their
// deadline.
func orderMailText(lineName, itemWords string, purchase *models.Purchase, codes []string, deadline time.Time) (string, string) {
	subject := fmt.Sprintf("【%s】订单 %s 的卡号", lineName, purchase.DisplayCode)
	var body strings.Builder
	fmt.Fprintf(&body, "你在「%s」买的 %s 已发卡。\n\n", lineName, itemWords)
	fmt.Fprintf(&body, "订单号：%s\n", purchase.DisplayCode)
	fmt.Fprintf(&body, "订单页：%s/order/%s\n\n", config.GetAppPublicBaseURL(), purchase.PurchaseID)
	body.WriteString("卡号：\n")
	for _, code := range codes {
		body.WriteString(code + "\n")
	}
	fmt.Fprintf(&body, "\n请在软件里兑换，兑换期限到 %s，过期作废。\n", biztime.ToBizTime(deadline).Format("2006-01-02 15:04"))
	return subject, body.String()
}
