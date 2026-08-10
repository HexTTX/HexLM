package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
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
	shopPaymentOrderScope      = "order_id = ? AND source = ? AND shop_contract_version > 0 AND status = ?"
	shopPaymentOrderIDScope    = "order_id = ?"
	shopPaymentInitStatusField = "payment_init_status"
	shopPaymentInitErrorField  = "payment_init_error"
	shopPaymentInitAttempts    = "payment_init_attempts"
	shopPaymentNextCheckAt     = "payment_next_check_at"
)

// ShopPaymentPresentation is the authorized, public subset of an encrypted
// payment initialization payload. Provider credentials never belong here.
type ShopPaymentPresentation struct {
	TradeNo     string              `json:"trade_no"`
	QRCode      string              `json:"qr_code"`
	PayURL      string              `json:"pay_url"`
	PrepayID    string              `json:"prepay_id"`
	PaymentType payment.PaymentType `json:"payment_type"`
	ExpireAt    *time.Time          `json:"expire_at"`
}

// ValidateShopPaymentPresentation applies the same public-entry constraints to
// both the request path and background idempotent payment retries.
func ValidateShopPaymentPresentation(response *payment.CreatePaymentResponse) error {
	if response == nil || (strings.TrimSpace(response.PayURL) == "" && strings.TrimSpace(response.QRCode) == "") {
		return ErrShopPaymentEvidenceInvalid
	}
	if len(response.PayURL) > 4096 || len(response.QRCode) > 4096 {
		return ErrShopPaymentEvidenceInvalid
	}
	if strings.TrimSpace(response.PayURL) == "" {
		return nil
	}
	parsed, err := url.Parse(response.PayURL)
	if err != nil || parsed.Host == "" {
		return ErrShopPaymentEvidenceInvalid
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return nil
	case "http":
		hostname := parsed.Hostname()
		if strings.EqualFold(hostname, "localhost") {
			return nil
		}
		if ip := net.ParseIP(hostname); ip != nil && ip.IsLoopback() {
			return nil
		}
	}
	return ErrShopPaymentEvidenceInvalid
}

// ReadShopPaymentPresentation decrypts an order's stored payment entry for an
// already authorized storefront request.
func ReadShopPaymentPresentation(order *models.Order) (*ShopPaymentPresentation, error) {
	if order == nil || strings.TrimSpace(order.PaymentPayloadEncrypted) == "" {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	plaintext, err := kit.DecryptShopSecret(order.PaymentPayloadEncrypted, shopPaymentPayloadDomain)
	if err != nil {
		return nil, err
	}
	var presentation ShopPaymentPresentation
	if err := json.Unmarshal([]byte(plaintext), &presentation); err != nil {
		return nil, err
	}
	return &presentation, nil
}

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
	currency, amountMinor, err := payment.CanonicalCreateAmount(&payment.CreatePaymentRequest{
		Amount:      order.TotalAmount,
		Currency:    order.Currency,
		AmountMinor: order.TotalAmountMinor,
	})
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
	order.Currency = currency
	order.TotalAmountMinor = amountMinor
	order.PaymentProvider = normalizeShopPaymentProvider(channel.Code)
	order.PaymentChannelSnapshotEncrypted = ciphertext
	order.PaymentChannelSnapshotFingerprint = hex.EncodeToString(fingerprint[:])
	order.PaymentInitStatus = "initializing"
	nextCheckAt := now.Add(time.Minute)
	order.PaymentNextCheckAt = &nextCheckAt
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
	ciphertext, err := encryptShopPaymentPresentation(response)
	if err != nil {
		return err
	}
	updates := shopPaymentInitializationUpdates(ciphertext, now)
	if err := applyProviderPaymentExpiry(db, orderID, response, now, updates); err != nil {
		return err
	}
	return persistShopPaymentInitialization(db, orderID, updates)
}

func encryptShopPaymentPresentation(response *payment.CreatePaymentResponse) (string, error) {
	payload, err := json.Marshal(map[string]interface{}{
		"trade_no": response.TradeNo, "qr_code": response.QRCode, "pay_url": response.PayURL,
		"prepay_id": response.PrepayID, "payment_type": response.PaymentType, "expire_at": response.ExpireAt,
	})
	if err != nil {
		return "", err
	}
	return kit.EncryptShopSecret(string(payload), shopPaymentPayloadDomain)
}

func shopPaymentInitializationUpdates(ciphertext string, now time.Time) map[string]interface{} {
	return map[string]interface{}{
		shopPaymentInitStatusField: "ready", "payment_payload_encrypted": ciphertext, shopPaymentInitErrorField: "",
		shopPaymentInitAttempts: gorm.Expr(shopPaymentInitAttempts+" + ?", 1), shopPaymentNextCheckAt: nil, "updated_at": now,
	}
}

func applyProviderPaymentExpiry(db *gorm.DB, orderID string, response *payment.CreatePaymentResponse, now time.Time, updates map[string]interface{}) error {
	if response.ExpireAt == nil || response.ExpireAt.IsZero() {
		return nil
	}
	providerExpiry := response.ExpireAt.UTC()
	if !providerExpiry.After(now) {
		return ErrShopPaymentEvidenceInvalid
	}
	var order models.Order
	if err := db.Select("expires_at").Where(shopPaymentOrderScope, orderID, "shop", models.OrderStatusPending).First(&order).Error; err != nil {
		return err
	}
	// Provider expiry may shorten the server reservation window, but must
	// never be stale or extend the bounded order lifetime.
	if order.ExpiresAt == nil || providerExpiry.Before(order.ExpiresAt.UTC()) {
		updates["expires_at"] = providerExpiry
	}
	return nil
}

func persistShopPaymentInitialization(db *gorm.DB, orderID string, updates map[string]interface{}) error {
	result := db.Model(&models.Order{}).Where(shopPaymentOrderScope, orderID, "shop", models.OrderStatusPending).Updates(updates)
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
		message = paymentInitErrorSummary(cause)
	}
	next := now.Add(time.Minute)
	result := db.Model(&models.Order{}).Where(shopPaymentOrderScope, orderID, "shop", models.OrderStatusPending).Updates(map[string]interface{}{
		shopPaymentInitStatusField: "unknown", shopPaymentInitErrorField: message, shopPaymentInitAttempts: gorm.Expr(shopPaymentInitAttempts+" + ?", 1), shopPaymentNextCheckAt: next, "updated_at": now,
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
		message = paymentInitErrorSummary(cause)
	}
	result := db.Model(&models.Order{}).Where(shopPaymentOrderScope, orderID, "shop", models.OrderStatusPending).Updates(map[string]interface{}{
		shopPaymentInitStatusField: "failed", shopPaymentInitErrorField: message, shopPaymentInitAttempts: gorm.Expr(shopPaymentInitAttempts+" + ?", 1), shopPaymentNextCheckAt: nil, "updated_at": now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrOrderStatusChanged
	}
	return nil
}

func paymentInitErrorSummary(cause error) string {
	if cause == nil {
		return ""
	}
	return "payment initialization failed: " + string(payment.GetErrorCode(cause))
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
	OrderID                 string
	Provider                string
	PaymentChannelID        string
	ChannelScope            string
	TradeNo                 string
	Currency                string
	AmountMinor             int64
	PaidAt                  time.Time
	ReceivedAt              time.Time
	Disposition             payment.QueryDisposition
	AllowLatePayment        bool
	AllowReceivedAtFallback bool
	VerifiedBy              string
}

type shopPaymentReceiptPlan struct {
	ReceiptKey          string
	ExistingReceipt     *models.ShopPaymentReceipt
	PaidAt              time.Time
	PaymentTimeVerified bool
	ManualReviewReason  string
	LateTransition      bool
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
	normalizedInput, err := normalizeShopPaymentConfirmationInput(input)
	if err != nil {
		return nil, err
	}
	input = normalizedInput
	var confirmed *models.Order
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var confirmErr error
		confirmed, confirmErr = s.confirmPaidInTransaction(tx, input)
		return confirmErr
	})
	if err != nil {
		return nil, err
	}
	return confirmed, nil
}

func normalizeShopPaymentConfirmationInput(input ShopPaymentConfirmationInput) (ShopPaymentConfirmationInput, error) {
	if strings.TrimSpace(input.OrderID) == "" || strings.TrimSpace(input.Provider) == "" ||
		strings.TrimSpace(input.PaymentChannelID) == "" || strings.TrimSpace(input.ChannelScope) == "" ||
		strings.TrimSpace(input.TradeNo) == "" || input.AmountMinor <= 0 {
		return ShopPaymentConfirmationInput{}, ErrShopPaymentEvidenceInvalid
	}
	input.Provider = normalizeShopPaymentProvider(input.Provider)
	if input.Disposition == payment.QueryDispositionUnknown {
		return ShopPaymentConfirmationInput{}, ErrShopPaymentUnknown
	}
	if input.Disposition == payment.QueryDispositionDefinitivelyUnpaid {
		return ShopPaymentConfirmationInput{}, ErrShopPaymentUnpaid
	}
	if input.Disposition != "" && input.Disposition != payment.QueryDispositionPaid {
		return ShopPaymentConfirmationInput{}, ErrShopPaymentUnknown
	}
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(input.Currency) != 3 || input.Currency != "CNY" {
		return ShopPaymentConfirmationInput{}, ErrShopPaymentEvidenceInvalid
	}
	return input, nil
}

func (s *ShopPaymentConfirmationService) confirmPaidInTransaction(tx *gorm.DB, input ShopPaymentConfirmationInput) (*models.Order, error) {
	order, err := loadConfirmableShopPaymentOrder(tx, input)
	if err != nil {
		return nil, err
	}
	plan, idempotent, err := loadShopPaymentReceiptPlan(tx, order, input)
	if err != nil || idempotent {
		return order, err
	}
	if err := ensureShopPaymentTradeNoAvailable(tx, order, input.TradeNo); err != nil {
		return nil, err
	}
	plan = buildShopPaymentReceiptPlan(order, input, plan)
	if err := persistInitialShopPaymentReceipt(tx, order, input, plan); err != nil {
		return nil, err
	}
	if plan.ManualReviewReason != "" {
		return order, nil
	}
	if err := settleShopPaymentEffects(tx, order, plan); err != nil {
		return nil, err
	}
	beforeStatus, err := markConfirmedShopPaymentOrder(tx, order, input, plan)
	if err != nil {
		return nil, err
	}
	if err := verifyShopPaymentReceipt(tx, input, plan); err != nil {
		return nil, err
	}
	if err := ensureShopPaymentFulfillment(tx, order, beforeStatus, plan.LateTransition); err != nil {
		return nil, err
	}
	order.Status = models.OrderStatusPaid
	order.PaymentNo = input.TradeNo
	order.PaidAt = &plan.PaidAt
	if plan.LateTransition {
		order.PaymentInitStatus = "manual_review"
	}
	return order, nil
}

func loadConfirmableShopPaymentOrder(tx *gorm.DB, input ShopPaymentConfirmationInput) (*models.Order, error) {
	var order models.Order
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(shopPaymentOrderIDScope, input.OrderID).First(&order).Error; err != nil {
		return nil, err
	}
	if order.ShopContractVersion <= 0 && order.Source != "shop" {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	if err := validateShopPaymentOrderEvidence(tx, &order, input); err != nil {
		return nil, err
	}
	expectedMinor, err := expectedShopOrderMinor(&order)
	if err != nil || expectedMinor != input.AmountMinor {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	if order.ShopContractVersion > 0 && (order.Currency != input.Currency || order.TotalAmountMinor != input.AmountMinor) {
		return nil, ErrShopPaymentEvidenceInvalid
	}
	return &order, nil
}

func loadShopPaymentReceiptPlan(tx *gorm.DB, order *models.Order, input ShopPaymentConfirmationInput) (shopPaymentReceiptPlan, bool, error) {
	plan := shopPaymentReceiptPlan{ReceiptKey: ShopPaymentReceiptKey(input.Provider, input.ChannelScope, input.TradeNo)}
	var existing models.ShopPaymentReceipt
	err := tx.Where("receipt_key = ?", plan.ReceiptKey).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return plan, false, nil
	}
	if err != nil {
		return shopPaymentReceiptPlan{}, false, err
	}
	if existing.OrderID != order.OrderID || existing.Provider != input.Provider || existing.PaymentChannelID != input.PaymentChannelID || existing.Currency != input.Currency || existing.AmountMinor != input.AmountMinor {
		return shopPaymentReceiptPlan{}, false, ErrShopPaymentReceiptConflict
	}
	if existing.Status == models.ShopPaymentReceiptStatusVerified && isIdempotentConfirmedShopPaymentState(order, input.TradeNo) {
		return plan, true, nil
	}
	plan.ExistingReceipt = &existing
	return plan, false, nil
}

func ensureShopPaymentTradeNoAvailable(tx *gorm.DB, order *models.Order, tradeNo string) error {
	if order.PaymentNo != "" && order.PaymentNo != tradeNo {
		return ErrShopPaymentReceiptConflict
	}
	var paymentNoOwner models.Order
	err := tx.Where("payment_no = ? AND order_id <> ?", tradeNo, order.OrderID).First(&paymentNoOwner).Error
	if err == nil {
		return ErrShopPaymentReceiptConflict
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return nil
}

func buildShopPaymentReceiptPlan(order *models.Order, input ShopPaymentConfirmationInput, plan shopPaymentReceiptPlan) shopPaymentReceiptPlan {
	plan.PaidAt, plan.PaymentTimeVerified = resolveShopPaymentTime(order, input)
	if !plan.PaymentTimeVerified {
		plan.ManualReviewReason = "payment_time_unverified"
	} else if order.ShopContractVersion > 0 && order.Status == models.OrderStatusPending && order.ExpiresAt != nil && plan.PaidAt.After(*order.ExpiresAt) {
		plan.ManualReviewReason = "late_payment_requires_timeout_review"
	}
	plan.LateTransition = order.ShopContractVersion > 0 && order.Status == models.OrderStatusCancelled && input.AllowLatePayment && plan.PaymentTimeVerified && isLatePaymentCancelReason(order.CancelReason)
	if order.Status == models.OrderStatusCancelled && !plan.LateTransition && plan.ManualReviewReason == "" {
		plan.ManualReviewReason = "cancelled_payment_requires_review"
	}
	return plan
}

func persistInitialShopPaymentReceipt(tx *gorm.DB, order *models.Order, input ShopPaymentConfirmationInput, plan shopPaymentReceiptPlan) error {
	if plan.ExistingReceipt == nil {
		return tx.Create(newShopPaymentReceipt(order, input, plan)).Error
	}
	if plan.ManualReviewReason == "" {
		return nil
	}
	return tx.Model(&models.ShopPaymentReceipt{}).
		Where("receipt_id = ? AND status <> ?", plan.ExistingReceipt.ReceiptID, models.ShopPaymentReceiptStatusVerified).
		Updates(map[string]interface{}{
			"status": models.ShopPaymentReceiptStatusManualReview, "paid_at": shopPaymentReceiptPaidAt(plan),
			"failure_reason": plan.ManualReviewReason, "verified_by": input.VerifiedBy,
		}).Error
}

func newShopPaymentReceipt(order *models.Order, input ShopPaymentConfirmationInput, plan shopPaymentReceiptPlan) *models.ShopPaymentReceipt {
	status := models.ShopPaymentReceiptStatusPending
	if plan.ManualReviewReason != "" {
		status = models.ShopPaymentReceiptStatusManualReview
	}
	return &models.ShopPaymentReceipt{
		AppID: order.AppID, OrderID: order.OrderID, Provider: input.Provider,
		PaymentChannelID: input.PaymentChannelID, ChannelScope: input.ChannelScope,
		TradeNo: input.TradeNo, Currency: input.Currency, AmountMinor: input.AmountMinor,
		ReceiptKey: plan.ReceiptKey, Status: status, PaidAt: shopPaymentReceiptPaidAt(plan),
		FailureReason: plan.ManualReviewReason, LifecycleFence: order.LifecycleFence,
	}
}

func shopPaymentReceiptPaidAt(plan shopPaymentReceiptPlan) *time.Time {
	if !plan.PaymentTimeVerified {
		return nil
	}
	return &plan.PaidAt
}

func settleShopPaymentEffects(tx *gorm.DB, order *models.Order, plan shopPaymentReceiptPlan) error {
	if order.ShopContractVersion > 0 {
		if err := settleManagedShopPaymentEffects(tx, order, plan); err != nil {
			return err
		}
	} else if order.Source == "shop" {
		if err := settleLegacyShopPaymentReservationIfPresent(tx, order, plan.PaidAt); err != nil {
			return err
		}
	}
	return consumePromotionUsageReservation(tx, order, plan.PaidAt)
}

func settleManagedShopPaymentEffects(tx *gorm.DB, order *models.Order, plan shopPaymentReceiptPlan) error {
	if plan.LateTransition {
		if err := requireShopOrderAccess(tx, order); err != nil {
			return err
		}
		return requireReleasedShopPaymentReservation(tx, order)
	}
	if err := settleShopPaymentReservation(tx, order, plan.PaidAt); err != nil {
		return err
	}
	return requireShopOrderAccess(tx, order)
}

func markConfirmedShopPaymentOrder(tx *gorm.DB, order *models.Order, input ShopPaymentConfirmationInput, plan shopPaymentReceiptPlan) (string, error) {
	beforeStatus := order.Status
	if order.ShopContractVersion <= 0 && order.Source == "shop" && order.Status == models.OrderStatusPaid {
		return beforeStatus, nil
	}
	where := tx.Model(&models.Order{}).Where("order_id = ? AND status = ?", order.OrderID, models.OrderStatusPending)
	updates := map[string]interface{}{"status": models.OrderStatusPaid, "payment_no": input.TradeNo}
	for key, value := range models.PaymentTimeFields(plan.PaidAt) {
		updates[key] = value
	}
	if plan.LateTransition {
		where = tx.Model(&models.Order{}).
			Where("order_id = ? AND status = ? AND payment_no = '' AND cancel_reason = ?", order.OrderID, models.OrderStatusCancelled, order.CancelReason)
		updates[shopPaymentInitStatusField] = "manual_review"
		updates[shopPaymentNextCheckAt] = nil
	}
	result := where.Updates(updates)
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected != 1 {
		if plan.ExistingReceipt != nil {
			return "", ErrShopPaymentAlreadySettled
		}
		return "", ErrOrderStatusChanged
	}
	return beforeStatus, nil
}

func verifyShopPaymentReceipt(tx *gorm.DB, input ShopPaymentConfirmationInput, plan shopPaymentReceiptPlan) error {
	updates := map[string]interface{}{
		"status": models.ShopPaymentReceiptStatusVerified, "paid_at": plan.PaidAt, "verified_at": plan.PaidAt,
		"verified_by": input.VerifiedBy, "failure_reason": "",
	}
	query := tx.Model(&models.ShopPaymentReceipt{}).Where("receipt_key = ?", plan.ReceiptKey)
	if plan.ExistingReceipt != nil {
		query = tx.Model(&models.ShopPaymentReceipt{}).
			Where("receipt_id = ? AND status <> ?", plan.ExistingReceipt.ReceiptID, models.ShopPaymentReceiptStatusVerified)
	}
	result := query.Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrShopPaymentReceiptConflict
	}
	return nil
}

func ensureShopPaymentFulfillment(tx *gorm.DB, order *models.Order, beforeStatus string, lateTransition bool) error {
	fulfillmentStatus, reviewReason := shopPaymentFulfillmentState(order, beforeStatus, lateTransition)
	fulfillment := &models.OrderFulfillment{
		AppID: order.AppID, OrderID: order.OrderID, OrderNo: order.OrderNo,
		Status: fulfillmentStatus, ReviewReason: reviewReason, LifecycleFence: order.LifecycleFence,
	}
	err := tx.Where(shopPaymentOrderIDScope, order.OrderID).First(&models.OrderFulfillment{}).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(fulfillment).Error
	}
	return err
}

func shopPaymentFulfillmentState(order *models.Order, beforeStatus string, lateTransition bool) (string, string) {
	if order.ShopContractVersion <= 0 {
		if beforeStatus == models.OrderStatusPaid {
			return models.OrderFulfillmentStatusManualReview, "legacy_paid"
		}
		return models.OrderFulfillmentStatusManualReview, "legacy_order"
	}
	if lateTransition {
		return models.OrderFulfillmentStatusManualReview, "late_payment"
	}
	return models.OrderFulfillmentStatusPending, ""
}

func isIdempotentConfirmedShopPaymentState(order *models.Order, tradeNo string) bool {
	if order == nil || strings.TrimSpace(order.PaymentNo) != strings.TrimSpace(tradeNo) {
		return false
	}
	switch order.Status {
	case models.OrderStatusPaid,
		models.OrderStatusRecharging,
		models.OrderStatusDelivered,
		models.OrderStatusCompleted,
		models.OrderStatusRefunding,
		models.OrderStatusRefunded,
		models.OrderStatusRefundFailed:
		return true
	default:
		return false
	}
}

func resolveShopPaymentTime(order *models.Order, input ShopPaymentConfirmationInput) (time.Time, bool) {
	if !input.PaidAt.IsZero() {
		return input.PaidAt.UTC(), true
	}
	if order == nil || !input.AllowReceivedAtFallback || input.ReceivedAt.IsZero() ||
		order.Status != models.OrderStatusPending || order.ExpiresAt == nil {
		return time.Time{}, false
	}
	receivedAt := input.ReceivedAt.UTC()
	if receivedAt.After(order.ExpiresAt.UTC()) {
		return time.Time{}, false
	}
	return receivedAt, true
}

func requireReleasedShopPaymentReservation(tx *gorm.DB, order *models.Order) error {
	if tx == nil || order == nil {
		return ErrPaymentLimitReservationUnavailable
	}
	var count int64
	if err := tx.Model(&models.PaymentLimitReservation{}).
		Where("order_id = ? AND status = ?", order.OrderID, models.PaymentLimitReservationStatusReleased).
		Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrPaymentLimitReservationUnavailable
	}
	return nil
}

func settleLegacyShopPaymentReservationIfPresent(tx *gorm.DB, order *models.Order, paidAt time.Time) error {
	if tx == nil || order == nil {
		return ErrShopPaymentEvidenceInvalid
	}
	var reservation models.PaymentLimitReservation
	err := tx.Where(shopPaymentOrderIDScope, order.OrderID).First(&reservation).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	switch reservation.Status {
	case models.PaymentLimitReservationStatusSettled:
		return nil
	case models.PaymentLimitReservationStatusReserved:
		return settleShopPaymentReservation(tx, order, paidAt)
	default:
		return ErrPaymentLimitReservationUnavailable
	}
}

func validateShopPaymentOrderEvidence(tx *gorm.DB, order *models.Order, input ShopPaymentConfirmationInput) error {
	_ = tx // the immutable snapshot is the source of truth; no live-channel read is allowed here
	if order == nil || strings.TrimSpace(input.Provider) == "" || strings.TrimSpace(input.PaymentChannelID) == "" {
		return ErrShopPaymentEvidenceInvalid
	}
	provider := normalizeShopPaymentProvider(input.Provider)
	if order.ShopContractVersion <= 0 {
		return validateLegacyShopPaymentOrderEvidence(order, input, provider)
	}
	if strings.TrimSpace(order.PaymentChannelSnapshotEncrypted) == "" {
		return ErrShopPaymentEvidenceInvalid
	}
	if strings.TrimSpace(order.PaymentChannelSnapshotFingerprint) == "" || order.PaymentChannelID == nil {
		return validateUnfingerprintedShopPaymentEvidence(order, input, provider)
	}
	return validateShopPaymentChannelSnapshot(order, input, provider)
}

func validateLegacyShopPaymentOrderEvidence(order *models.Order, input ShopPaymentConfirmationInput, provider string) error {
	if !shopPaymentChannelMatches(order, input.PaymentChannelID) {
		return ErrShopPaymentEvidenceInvalid
	}
	if normalizeShopPaymentProvider(order.PaymentMethod) != provider {
		return ErrShopPaymentEvidenceInvalid
	}
	if strings.TrimSpace(order.PaymentProvider) != "" && normalizeShopPaymentProvider(order.PaymentProvider) != provider {
		return ErrShopPaymentEvidenceInvalid
	}
	return nil
}

func validateUnfingerprintedShopPaymentEvidence(order *models.Order, input ShopPaymentConfirmationInput, provider string) error {
	if !shopPaymentChannelMatches(order, input.PaymentChannelID) {
		return ErrShopPaymentEvidenceInvalid
	}
	if strings.TrimSpace(order.PaymentProvider) != "" && normalizeShopPaymentProvider(order.PaymentProvider) != provider {
		return ErrShopPaymentEvidenceInvalid
	}
	return nil
}

func validateShopPaymentChannelSnapshot(order *models.Order, input ShopPaymentConfirmationInput, provider string) error {
	plaintext, err := kit.DecryptShopSecret(order.PaymentChannelSnapshotEncrypted, shopPaymentSnapshotDomain)
	if err != nil {
		return ErrShopPaymentEvidenceInvalid
	}
	var snapshot shopPaymentChannelSnapshot
	if err := json.Unmarshal([]byte(plaintext), &snapshot); err != nil {
		return ErrShopPaymentEvidenceInvalid
	}
	snapshot.ID = strings.TrimSpace(snapshot.ID)
	snapshot.Code = strings.TrimSpace(snapshot.Code)
	if !shopPaymentSnapshotMatches(order, input, provider, snapshot) {
		return ErrShopPaymentEvidenceInvalid
	}
	canonicalSnapshot, err := json.Marshal(snapshot)
	if err != nil {
		return ErrShopPaymentEvidenceInvalid
	}
	fingerprint := sha256.Sum256(canonicalSnapshot)
	if !kit.ConstantTimeStringEqual(strings.ToLower(strings.TrimSpace(order.PaymentChannelSnapshotFingerprint)), hex.EncodeToString(fingerprint[:])) {
		return ErrShopPaymentEvidenceInvalid
	}
	return nil
}

func shopPaymentChannelMatches(order *models.Order, channelID string) bool {
	return order.PaymentChannelID != nil && strings.TrimSpace(*order.PaymentChannelID) == strings.TrimSpace(channelID)
}

func shopPaymentSnapshotMatches(order *models.Order, input ShopPaymentConfirmationInput, provider string, snapshot shopPaymentChannelSnapshot) bool {
	return snapshot.ID != "" && snapshot.Code != "" &&
		shopPaymentChannelMatches(order, snapshot.ID) && snapshot.ID == strings.TrimSpace(input.PaymentChannelID) &&
		strings.TrimSpace(input.ChannelScope) == snapshot.ID && normalizeShopPaymentProvider(snapshot.Code) == provider &&
		strings.TrimSpace(order.PaymentProvider) != "" && normalizeShopPaymentProvider(order.PaymentProvider) == provider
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
