package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/payment"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ShopPaymentContractVersion = 1
	shopPaymentSnapshotDomain  = "payment-channel-snapshot"
	shopPaymentPayloadDomain   = "payment-payload"
)

type shopPaymentChannelSnapshot struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Config string `json:"config"`
}

// PrepareShopPaymentOrder records immutable payment facts before the order is
// inserted. The channel config is encrypted and never exposed in API output.
func PrepareShopPaymentOrder(order *models.Order, channel *models.PaymentChannel, now time.Time) error {
	if order == nil || channel == nil || strings.TrimSpace(channel.ID) == "" {
		return ErrShopPaymentEvidenceInvalid
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, amountMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{Amount: order.TotalAmount})
	if err != nil || amountMinor <= 0 {
		return ErrShopPaymentEvidenceInvalid
	}
	snapshot, err := json.Marshal(shopPaymentChannelSnapshot{ID: channel.ID, Code: channel.Code, Name: channel.Name, Type: channel.Type, Config: channel.Config})
	if err != nil {
		return err
	}
	ciphertext, err := kit.EncryptShopSecret(string(snapshot), shopPaymentSnapshotDomain)
	if err != nil {
		return err
	}
	fingerprint := sha256.Sum256(snapshot)
	order.ShopContractVersion = ShopPaymentContractVersion
	order.Currency = "CNY"
	order.TotalAmountMinor = amountMinor
	order.PaymentProvider = normalizeShopPaymentProvider(channel.Code)
	order.PaymentChannelSnapshotEncrypted = ciphertext
	order.PaymentChannelSnapshotFingerprint = hex.EncodeToString(fingerprint[:])
	order.PaymentInitStatus = "initializing"
	expiresAt := now.Add(30 * time.Minute)
	order.ExpiresAt = &expiresAt
	return nil
}

// MarkShopPaymentInitialized persists the provider response as encrypted
// payload. It is safe to retry after a transient database failure.
func MarkShopPaymentInitialized(db *gorm.DB, orderID string, response *payment.CreatePaymentResponse, now time.Time) error {
	if db == nil || strings.TrimSpace(orderID) == "" || response == nil {
		return ErrShopPaymentEvidenceInvalid
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	payload, err := json.Marshal(map[string]interface{}{
		"trade_no": response.TradeNo, "qr_code": response.QRCode, "pay_url": response.PayURL,
		"prepay_id": response.PrepayID, "payment_type": response.PaymentType, "expire_at": response.ExpireAt,
	})
	if err != nil {
		return err
	}
	ciphertext, err := kit.EncryptShopSecret(string(payload), shopPaymentPayloadDomain)
	if err != nil {
		return err
	}
	updates := map[string]interface{}{"payment_init_status": "ready", "payment_payload_encrypted": ciphertext, "payment_init_error": "", "payment_init_attempts": gorm.Expr("payment_init_attempts + ?", 1), "payment_next_check_at": nil, "updated_at": now}
	if response.ExpireAt != nil && !response.ExpireAt.IsZero() {
		updates["expires_at"] = response.ExpireAt
	}
	result := db.Model(&models.Order{}).Where("order_id = ? AND source = ? AND shop_contract_version > 0 AND status = ?", orderID, "shop", models.OrderStatusPending).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrOrderStatusChanged
	}
	return nil
}

func MarkShopPaymentInitializationUnknown(db *gorm.DB, orderID string, cause error, now time.Time) error {
	if db == nil || strings.TrimSpace(orderID) == "" {
		return ErrShopPaymentEvidenceInvalid
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	message := "payment initialization outcome is unknown"
	if cause != nil {
		message = cause.Error()
	}
	next := now.Add(time.Minute)
	result := db.Model(&models.Order{}).Where("order_id = ? AND source = ? AND shop_contract_version > 0 AND status = ?", orderID, "shop", models.OrderStatusPending).Updates(map[string]interface{}{
		"payment_init_status": "unknown", "payment_init_error": message, "payment_init_attempts": gorm.Expr("payment_init_attempts + ?", 1), "payment_next_check_at": next, "updated_at": now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrOrderStatusChanged
	}
	return nil
}

func MarkShopPaymentInitializationFailed(db *gorm.DB, orderID string, cause error, now time.Time) error {
	if db == nil || strings.TrimSpace(orderID) == "" {
		return ErrShopPaymentEvidenceInvalid
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	message := "payment initialization failed"
	if cause != nil {
		message = cause.Error()
	}
	result := db.Model(&models.Order{}).Where("order_id = ? AND source = ? AND shop_contract_version > 0 AND status = ?", orderID, "shop", models.OrderStatusPending).Updates(map[string]interface{}{
		"payment_init_status": "failed", "payment_init_error": message, "payment_init_attempts": gorm.Expr("payment_init_attempts + ?", 1), "payment_next_check_at": nil, "updated_at": now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrOrderStatusChanged
	}
	return nil
}

var (
	ErrShopPaymentEvidenceInvalid = errors.New("shop payment evidence is invalid")
	ErrShopPaymentUnknown         = errors.New("shop payment outcome is unknown")
	ErrShopPaymentUnpaid          = errors.New("shop payment was definitively unpaid")
	ErrShopPaymentReceiptConflict = errors.New("shop payment receipt conflicts with an existing payment")
	ErrShopPaymentAlreadySettled  = errors.New("shop order payment is already settled")
)

// ShopPaymentConfirmationInput is the provider-verified, canonical payment
// fact passed by callbacks, Query workers, or an audited reconciliation.
type ShopPaymentConfirmationInput struct {
	OrderID          string
	Provider         string
	PaymentChannelID string
	ChannelScope     string
	TradeNo          string
	Currency         string
	AmountMinor      int64
	PaidAt           time.Time
	Disposition      payment.QueryDisposition
	AllowLatePayment bool
	VerifiedBy       string
}

// ShopPaymentConfirmationService is the only service allowed to confirm a
// shop payment. It writes the receipt before the Order CAS in one transaction.
type ShopPaymentConfirmationService struct {
	db *gorm.DB
}

func NewShopPaymentConfirmationService(db ...*gorm.DB) *ShopPaymentConfirmationService {
	return &ShopPaymentConfirmationService{db: selectServiceDB(db...)}
}

func (s *ShopPaymentConfirmationService) ConfirmPaid(ctx context.Context, input ShopPaymentConfirmationInput) (*models.Order, error) {
	if s == nil || s.db == nil {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	if strings.TrimSpace(input.OrderID) == "" || strings.TrimSpace(input.Provider) == "" ||
		strings.TrimSpace(input.PaymentChannelID) == "" || strings.TrimSpace(input.ChannelScope) == "" ||
		strings.TrimSpace(input.TradeNo) == "" || input.AmountMinor <= 0 {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	input.Provider = normalizeShopPaymentProvider(input.Provider)
	if input.Disposition == payment.QueryDispositionUnknown {
		return nil, ErrShopPaymentUnknown
	}
	if input.Disposition == payment.QueryDispositionDefinitivelyUnpaid {
		return nil, ErrShopPaymentUnpaid
	}
	if input.Disposition != "" && input.Disposition != payment.QueryDispositionPaid {
		return nil, ErrShopPaymentUnknown
	}
	if input.PaidAt.IsZero() {
		input.PaidAt = time.Now().UTC()
	}
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(input.Currency) != 3 || input.Currency != "CNY" {
		return nil, ErrShopPaymentEvidenceInvalid
	}

	var confirmed *models.Order
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", input.OrderID).First(&order).Error; err != nil {
			return err
		}
		if order.ShopContractVersion <= 0 && order.Source != "shop" {
			return ErrShopPaymentEvidenceInvalid
		}
		if err := validateShopPaymentOrderEvidence(tx, &order, input); err != nil {
			return err
		}

		expectedMinor, err := expectedShopOrderMinor(&order)
		if err != nil || expectedMinor != input.AmountMinor {
			return ErrShopPaymentEvidenceInvalid
		}
		if order.ShopContractVersion > 0 && (order.Currency != input.Currency || order.TotalAmountMinor != input.AmountMinor) {
			return ErrShopPaymentEvidenceInvalid
		}

		receiptKey := ShopPaymentReceiptKey(input.Provider, input.ChannelScope, input.TradeNo)
		var existing models.ShopPaymentReceipt
		existingErr := tx.Where("receipt_key = ?", receiptKey).First(&existing).Error
		if existingErr == nil {
			if existing.OrderID != order.OrderID || existing.Provider != input.Provider || existing.PaymentChannelID != input.PaymentChannelID || existing.Currency != input.Currency || existing.AmountMinor != input.AmountMinor {
				return ErrShopPaymentReceiptConflict
			}
			if existing.Status == models.ShopPaymentReceiptStatusVerified && order.Status != models.OrderStatusPending {
				confirmed = &order
				return nil
			}
		} else if !errors.Is(existingErr, gorm.ErrRecordNotFound) {
			return existingErr
		}

		if order.PaymentNo != "" && order.PaymentNo != input.TradeNo {
			return ErrShopPaymentReceiptConflict
		}
		var paymentNoOwner models.Order
		if err := tx.Where("payment_no = ? AND order_id <> ?", input.TradeNo, order.OrderID).First(&paymentNoOwner).Error; err == nil {
			return ErrShopPaymentReceiptConflict
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		receipt := &models.ShopPaymentReceipt{
			AppID: order.AppID, OrderID: order.OrderID, Provider: input.Provider,
			PaymentChannelID: input.PaymentChannelID, ChannelScope: input.ChannelScope,
			TradeNo: input.TradeNo, Currency: input.Currency, AmountMinor: input.AmountMinor,
			ReceiptKey: receiptKey, Status: models.ShopPaymentReceiptStatusPending,
			PaidAt: &input.PaidAt, LifecycleFence: order.LifecycleFence,
		}
		if existingErr != nil {
			if err := tx.Create(receipt).Error; err != nil {
				return err
			}
		}

		if order.ShopContractVersion > 0 {
			if err := settleShopPaymentReservation(tx, &order, input.PaidAt); err != nil {
				return err
			}
			if err := requireShopOrderAccess(tx, &order); err != nil {
				return err
			}
		}
		if err := consumePromotionUsageReservation(tx, &order, input.PaidAt); err != nil {
			return err
		}

		beforeStatus := order.Status
		where := tx.Model(&models.Order{}).Where("order_id = ? AND status = ?", order.OrderID, models.OrderStatusPending)
		updates := map[string]interface{}{
			"status": models.OrderStatusPaid, "payment_no": input.TradeNo,
		}
		for key, value := range models.PaymentTimeFields(input.PaidAt) {
			updates[key] = value
		}
		if order.Status == models.OrderStatusCancelled && input.AllowLatePayment && isLatePaymentCancelReason(order.CancelReason) {
			where = tx.Model(&models.Order{}).Where("order_id = ? AND status = ? AND payment_no = ''", order.OrderID, models.OrderStatusCancelled)
			updates["status"] = models.OrderStatusPaid
		}
		result := where.Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			if existingErr == nil {
				return ErrShopPaymentAlreadySettled
			}
			return ErrOrderStatusChanged
		}

		verifiedAt := input.PaidAt
		receiptUpdates := map[string]interface{}{
			"status": models.ShopPaymentReceiptStatusVerified, "verified_at": verifiedAt,
			"verified_by": input.VerifiedBy, "failure_reason": "",
		}
		if existingErr == nil {
			result = tx.Model(&models.ShopPaymentReceipt{}).Where("receipt_id = ? AND status <> ?", existing.ReceiptID, models.ShopPaymentReceiptStatusVerified).Updates(receiptUpdates)
		} else {
			result = tx.Model(&models.ShopPaymentReceipt{}).Where("receipt_key = ?", receiptKey).Updates(receiptUpdates)
		}
		if result.Error != nil || result.RowsAffected != 1 {
			if result.Error != nil {
				return result.Error
			}
			return ErrShopPaymentReceiptConflict
		}

		if order.ShopContractVersion > 0 {
			fulfillmentStatus := models.OrderFulfillmentStatusPending
			reviewReason := ""
			if input.AllowLatePayment {
				fulfillmentStatus = models.OrderFulfillmentStatusManualReview
				reviewReason = "late_payment"
			}
			fulfillment := &models.OrderFulfillment{AppID: order.AppID, OrderID: order.OrderID, OrderNo: order.OrderNo, Status: fulfillmentStatus, ReviewReason: reviewReason, LifecycleFence: order.LifecycleFence}
			if err := tx.Where("order_id = ?", order.OrderID).First(&models.OrderFulfillment{}).Error; errors.Is(err, gorm.ErrRecordNotFound) {
				if err := tx.Create(fulfillment).Error; err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
		}

		order.Status = models.OrderStatusPaid
		order.PaymentNo = input.TradeNo
		order.PaidAt = &input.PaidAt
		confirmed = &order
		_ = beforeStatus
		return nil
	})
	if err != nil {
		return nil, err
	}
	return confirmed, nil
}

func validateShopPaymentOrderEvidence(tx *gorm.DB, order *models.Order, input ShopPaymentConfirmationInput) error {
	if order.PaymentProvider != "" && !strings.EqualFold(order.PaymentProvider, input.Provider) {
		return ErrShopPaymentEvidenceInvalid
	}
	if order.PaymentChannelID == nil || strings.TrimSpace(*order.PaymentChannelID) != input.PaymentChannelID {
		return ErrShopPaymentEvidenceInvalid
	}
	if order.ShopContractVersion > 0 && strings.TrimSpace(order.PaymentChannelSnapshotEncrypted) == "" {
		return ErrShopPaymentEvidenceInvalid
	}
	return nil
}

func expectedShopOrderMinor(order *models.Order) (int64, error) {
	if order.TotalAmountMinor > 0 {
		return order.TotalAmountMinor, nil
	}
	return payment.ParseMinorAmount(fmt.Sprintf("%.2f", order.TotalAmount))
}

func settleShopPaymentReservation(tx *gorm.DB, order *models.Order, paidAt time.Time) error {
	settled, err := NewPaymentLimitService(DefaultPaymentLimitConfig, tx).SettleReservation(tx, order, paidAt)
	if err != nil {
		return err
	}
	if !settled {
		return ErrPaymentLimitReservationUnavailable
	}
	return nil
}

func requireShopOrderAccess(tx *gorm.DB, order *models.Order) error {
	var access models.ShopOrderAccess
	if err := tx.Select("access_id").Where("order_id = ? AND app_id = ?", order.OrderID, order.AppID).First(&access).Error; err != nil {
		return ErrShopPaymentEvidenceInvalid
	}
	return nil
}

func isLatePaymentCancelReason(reason string) bool {
	switch reason {
	case "payment_timeout_unknown", "payment_timeout_unpaid", "payment_init_failed":
		return true
	default:
		return false
	}
}

func ShopPaymentReceiptKey(provider, channelScope, tradeNo string) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{provider, channelScope, tradeNo}, "|")))
	return hex.EncodeToString(digest[:])
}
