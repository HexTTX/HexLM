/******************************************************************************
 *  File: internal/services/shop_order_security.go
 *  Description: Business service for shop / order, providing shopOrderPasswordFailureState and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// orderPasswordFailureKeyPredicate 按指纹键加载失败记录。
const orderPasswordFailureKeyPredicate = "key = ?"

const (
	ShopQueryPasswordHashPrefix   = "bcrypt-sha256-v1$" // #nosec G101 -- version marker, never a credential.
	ShopQueryPasswordMinRunes     = 8
	ShopQueryPasswordMaxRunes     = 64
	ShopOrderSessionLimit         = 5
	ShopOrderSessionTTL           = 2 * time.Hour
	ShopOrderSessionTouchInterval = time.Minute
	ShopEmailOrderLookupLimit     = 5
	ShopRecoveryCodeTTL           = 10 * time.Minute
	ShopRecoveryMaxFailures       = 5
	ShopRecoveryMaxSends          = 5
	ShopRecoverySendWindow        = 24 * time.Hour
	ShopRecoverySendCooldown      = time.Minute
	shopOrderAccessByOrderID      = "order_id = ?"
	shopOrderBuyerEmailDomain     = "buyer-email"

	// ShopOrderPasswordMaxFailures bounds consecutive failed query-password
	// attempts for one source and order fingerprint.
	ShopOrderPasswordMaxFailures = 5
	// ShopOrderPasswordFailureWindow is the period in which failed attempts
	// contribute to one consecutive-attempt streak.
	ShopOrderPasswordFailureWindow = 15 * time.Minute
	// ShopOrderPasswordCooldown is applied after the failed-attempt limit.
	ShopOrderPasswordCooldown = 15 * time.Minute
)

var (
	ErrShopQueryPasswordInvalid     = errors.New("invalid shop query password")
	ErrShopQueryPasswordBusy        = errors.New("shop query password verifier is busy")
	ErrShopQueryPasswordRateLimited = errors.New("shop query password attempts are rate limited")
	ErrShopOrderSessionInvalid      = errors.New("invalid shop order session")
	ErrShopRecoveryInvalid          = errors.New("invalid shop order recovery request")
	ErrShopRecoveryRateLimited      = errors.New("shop order recovery is rate limited")
)

var shopBcryptSemaphore = make(chan struct{}, 16)

const shopOrderPasswordFailureMaxEntries = 4096

// shopOrderPasswordFailureState intentionally contains only counters and
// timestamps. Its map key is made from domain-separated HMAC digests, so raw
// order identifiers, source IPs, and passwords never enter process state.
type shopOrderPasswordFailureState struct {
	failedAttempts int
	windowStarted  time.Time
	cooldownUntil  time.Time
	lastSeen       time.Time
}

// shopOrderPasswordFailureStore is a small in-process fallback for failed
// guest order password checks. It is deliberately bounded because this public
// endpoint may receive arbitrary order IDs.
type shopOrderPasswordFailureStore struct {
	mu         sync.Mutex
	entries    map[string]shopOrderPasswordFailureState
	maxEntries int
}

func newShopOrderPasswordFailureStore(maxEntries int) *shopOrderPasswordFailureStore {
	if maxEntries <= 0 {
		maxEntries = shopOrderPasswordFailureMaxEntries
	}
	return &shopOrderPasswordFailureStore{
		entries:    make(map[string]shopOrderPasswordFailureState),
		maxEntries: maxEntries,
	}
}

var globalShopOrderPasswordFailureStore = newShopOrderPasswordFailureStore(shopOrderPasswordFailureMaxEntries)

var (
	shopDummyHashOnce    sync.Once
	shopDefaultDummyHash string
	shopDefaultDummyErr  error
)

// ValidateShopQueryPassword applies the guest password policy without trimming
// or normalizing the original Unicode scalar sequence.
func ValidateShopQueryPassword(password string) error {
	if !utf8.ValidString(password) {
		return ErrShopQueryPasswordInvalid
	}
	runeCount := utf8.RuneCountInString(password)
	if runeCount < ShopQueryPasswordMinRunes || runeCount > ShopQueryPasswordMaxRunes {
		return ErrShopQueryPasswordInvalid
	}
	return nil
}

// HashShopQueryPassword hashes the SHA-256 digest of the original UTF-8 bytes
// so bcrypt's 72-byte input limit can never truncate a buyer password.
func HashShopQueryPassword(password string) (string, error) {
	if err := ValidateShopQueryPassword(password); err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(password))
	if err := acquireShopBcryptSlot(); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword(digest[:], bcrypt.DefaultCost)
	releaseShopBcryptSlot()
	if err != nil {
		return "", err
	}
	return ShopQueryPasswordHashPrefix + string(hash), nil
}

// VerifyShopQueryPassword performs a same-cost bcrypt operation even for an
// unknown or malformed persisted hash. A mismatch returns (false, nil).
func VerifyShopQueryPassword(password, encoded string) (bool, error) {
	passwordValid := ValidateShopQueryPassword(password) == nil
	digest := sha256.Sum256([]byte(password))
	nativeHash := ""
	hashValid := false
	if strings.HasPrefix(encoded, ShopQueryPasswordHashPrefix) {
		candidate := strings.TrimPrefix(encoded, ShopQueryPasswordHashPrefix)
		if cost, err := bcrypt.Cost([]byte(candidate)); err == nil && cost == bcrypt.DefaultCost {
			nativeHash = candidate
			hashValid = true
		}
	}
	if err := acquireShopBcryptSlot(); err != nil {
		return false, err
	}
	defer releaseShopBcryptSlot()
	if !hashValid {
		dummyHash, err := getShopDefaultDummyHash()
		if err != nil {
			return false, err
		}
		nativeHash = dummyHash
	}
	if err := bcrypt.CompareHashAndPassword([]byte(nativeHash), digest[:]); err != nil {
		return false, nil
	}
	return passwordValid && hashValid, nil
}

// DummyShopQueryPasswordCheck performs the same bcrypt work used for an
// unknown order, preventing order enumeration through response timing.
func DummyShopQueryPasswordCheck(password string) error {
	if !utf8.ValidString(password) {
		password = "invalid-shop-password"
	}
	digest := sha256.Sum256([]byte(password))
	if err := acquireShopBcryptSlot(); err != nil {
		return err
	}
	defer releaseShopBcryptSlot()
	dummyHash, err := getShopDefaultDummyHash()
	if err != nil {
		return err
	}
	_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), digest[:])
	return nil
}

func acquireShopBcryptSlot() error {
	select {
	case shopBcryptSemaphore <- struct{}{}:
		return nil
	default:
		return ErrShopQueryPasswordBusy
	}
}

func releaseShopBcryptSlot() {
	<-shopBcryptSemaphore
}

func getShopDefaultDummyHash() (string, error) {
	shopDummyHashOnce.Do(func() {
		digest := sha256.Sum256([]byte("hexlm-shop-dummy-query-password-v1"))
		var hash []byte
		hash, shopDefaultDummyErr = bcrypt.GenerateFromPassword(digest[:], bcrypt.DefaultCost)
		if shopDefaultDummyErr == nil {
			shopDefaultDummyHash = string(hash)
		}
	})
	return shopDefaultDummyHash, shopDefaultDummyErr
}

func normalizeShopOrderPasswordSourceIP(sourceIP string) string {
	if address, err := netip.ParseAddr(strings.TrimSpace(sourceIP)); err == nil {
		return address.Unmap().String()
	}
	return "unknown"
}

func shopOrderPasswordFailureKey(sourceIP, orderID string) (string, error) {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		orderID = "missing-order"
	}
	sourceDigest, err := kit.ShopDomainDigest(normalizeShopOrderPasswordSourceIP(sourceIP), "shop-order-password-failure-source")
	if err != nil {
		return "", err
	}
	orderDigest, err := kit.ShopDomainDigest(orderID, "shop-order-password-failure-order")
	if err != nil {
		return "", err
	}
	return sourceDigest + ":" + orderDigest, nil
}

func (store *shopOrderPasswordFailureStore) isCoolingDown(key string, now time.Time) bool {
	if store == nil || key == "" {
		return false
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	state, ok := store.currentStateLocked(key, now)
	if !ok || state.cooldownUntil.IsZero() || !now.Before(state.cooldownUntil) {
		return false
	}
	state.lastSeen = now
	store.entries[key] = state
	return true
}

// recordFailure returns true when this failed attempt starts or observes a
// cooldown. It never stores the source IP, order ID, or password.
func (store *shopOrderPasswordFailureStore) recordFailure(key string, now time.Time) bool {
	if store == nil || key == "" {
		return false
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	state, exists := store.currentStateLocked(key, now)
	if !state.cooldownUntil.IsZero() && now.Before(state.cooldownUntil) {
		state.lastSeen = now
		store.entries[key] = state
		return true
	}
	if state.windowStarted.IsZero() || !now.Before(state.windowStarted.Add(ShopOrderPasswordFailureWindow)) {
		state = shopOrderPasswordFailureState{windowStarted: now}
	}
	state.failedAttempts++
	state.lastSeen = now
	if state.failedAttempts >= ShopOrderPasswordMaxFailures {
		state.cooldownUntil = now.Add(ShopOrderPasswordCooldown)
	}
	store.putLocked(key, state, exists, now)
	return !state.cooldownUntil.IsZero()
}

func (store *shopOrderPasswordFailureStore) clear(key string) {
	if store == nil || key == "" {
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	delete(store.entries, key)
}

func (store *shopOrderPasswordFailureStore) pruneExpiredLocked(now time.Time) {
	for key, state := range store.entries {
		if shopOrderPasswordFailureStateExpired(state, now) {
			delete(store.entries, key)
		}
	}
}

func (store *shopOrderPasswordFailureStore) currentStateLocked(key string, now time.Time) (shopOrderPasswordFailureState, bool) {
	state, exists := store.entries[key]
	if exists && shopOrderPasswordFailureStateExpired(state, now) {
		delete(store.entries, key)
		return shopOrderPasswordFailureState{}, false
	}
	return state, exists
}

func shopOrderPasswordFailureStateExpired(state shopOrderPasswordFailureState, now time.Time) bool {
	if !state.cooldownUntil.IsZero() {
		return !now.Before(state.cooldownUntil)
	}
	return state.windowStarted.IsZero() || !now.Before(state.windowStarted.Add(ShopOrderPasswordFailureWindow))
}

func (store *shopOrderPasswordFailureStore) putLocked(key string, state shopOrderPasswordFailureState, exists bool, now time.Time) {
	if store.entries == nil {
		store.entries = make(map[string]shopOrderPasswordFailureState)
	}
	if !exists && len(store.entries) >= store.maxEntries {
		store.pruneExpiredLocked(now)
	}
	if !exists && len(store.entries) >= store.maxEntries {
		var oldestKey string
		var oldestSeen time.Time
		for candidate, current := range store.entries {
			if oldestKey == "" || current.lastSeen.Before(oldestSeen) {
				oldestKey = candidate
				oldestSeen = current.lastSeen
			}
		}
		if oldestKey != "" {
			delete(store.entries, oldestKey)
		}
	}
	store.entries[key] = state
}

// ShopOrderSecurityService owns persistence for guest order credentials.
type ShopOrderSecurityService struct {
	db                   *gorm.DB
	passwordFailureStore *shopOrderPasswordFailureStore
}

func NewShopOrderSecurityService(db ...*gorm.DB) *ShopOrderSecurityService {
	return &ShopOrderSecurityService{
		db:                   selectServiceDB(db...),
		passwordFailureStore: globalShopOrderPasswordFailureStore,
	}
}

type ShopOrderAccessInput struct {
	OrderID       string
	AppID         string
	BuyerEmail    string
	QueryPassword string
}

// CreateOrderAccess stores only encrypted/digested email and a versioned
// password hash. It is intended to run in the checkout transaction.
func (s *ShopOrderSecurityService) CreateOrderAccess(input ShopOrderAccessInput) (*models.ShopOrderAccess, error) {
	return s.CreateOrderAccessContext(context.Background(), input)
}

func (s *ShopOrderSecurityService) CreateOrderAccessContext(ctx context.Context, input ShopOrderAccessInput) (*models.ShopOrderAccess, error) {
	if s == nil || s.db == nil || strings.TrimSpace(input.OrderID) == "" || strings.TrimSpace(input.AppID) == "" {
		return nil, errors.New("shop order access context is incomplete")
	}
	email, err := kit.NormalizeShopBuyerEmail(input.BuyerEmail)
	if err != nil {
		return nil, err
	}
	passwordHash, err := HashShopQueryPassword(input.QueryPassword)
	if err != nil {
		return nil, err
	}
	emailCiphertext, err := kit.EncryptShopSecret(email, shopOrderBuyerEmailDomain)
	if err != nil {
		return nil, err
	}
	emailDigest, err := kit.ShopDomainDigest(email, shopOrderBuyerEmailDomain)
	if err != nil {
		return nil, err
	}
	access := &models.ShopOrderAccess{
		OrderID:           input.OrderID,
		AppID:             input.AppID,
		EmailCiphertext:   emailCiphertext,
		EmailDigest:       emailDigest,
		EmailPreview:      kit.MaskShopBuyerEmail(email),
		QueryPasswordHash: passwordHash,
	}
	if err := s.db.WithContext(ctx).Create(access).Error; err != nil {
		return nil, err
	}
	return access, nil
}

// VerifyOrderPassword checks an order and returns the access row only on
// success. Unknown IDs use the same dummy bcrypt and failure limiter path.
func (s *ShopOrderSecurityService) VerifyOrderPassword(orderID, password string) (*models.ShopOrderAccess, error) {
	return s.VerifyOrderPasswordContext(context.Background(), orderID, password)
}

func (s *ShopOrderSecurityService) VerifyOrderPasswordContext(ctx context.Context, orderID, password string) (*models.ShopOrderAccess, error) {
	return s.VerifyOrderPasswordFromIPAtContext(ctx, orderID, password, "", time.Now().UTC())
}

// VerifyOrderPasswordFromIPAtContext is the deterministic-time form used by
// API callers that already carry a request context and by service tests.
func (s *ShopOrderSecurityService) VerifyOrderPasswordFromIPAtContext(ctx context.Context, orderID, password, sourceIP string, now time.Time) (*models.ShopOrderAccess, error) {
	now = normalizeShopOrderSecurityTime(now)
	key, err := shopOrderPasswordFailureKey(sourceIP, orderID)
	if err != nil {
		return nil, err
	}
	failureStore := s.orderPasswordFailureStore()
	coolingDown, err := s.isPasswordCoolingDown(ctx, key, now)
	if err != nil {
		return nil, err
	}
	if coolingDown {
		return nil, ErrShopQueryPasswordRateLimited
	}
	if s == nil || s.db == nil || strings.TrimSpace(orderID) == "" {
		return s.rejectUnknownOrderPassword(ctx, failureStore, key, password, now)
	}
	access, found, err := s.loadOrderAccessForPassword(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if !found {
		return s.rejectUnknownOrderPassword(ctx, failureStore, key, password, now)
	}
	valid, err := VerifyShopQueryPassword(password, access.QueryPasswordHash)
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, s.recordOrderPasswordFailure(ctx, failureStore, key, now)
	}
	if err := s.clearPasswordFailures(ctx, failureStore, key); err != nil {
		return nil, err
	}
	return access, nil
}

func shopOrderEmailPasswordScope(appID, email string) (string, string, error) {
	rawEmail := strings.TrimSpace(email)
	normalizedEmail, normalizeErr := kit.NormalizeShopBuyerEmail(rawEmail)
	digest := ""
	if normalizeErr == nil {
		digest, normalizeErr = kit.ShopDomainDigest(normalizedEmail, shopOrderBuyerEmailDomain)
	}
	if digest == "" {
		digest, _ = kit.ShopDomainDigest(rawEmail, shopOrderBuyerEmailDomain)
	}
	return "email:" + strings.TrimSpace(appID) + ":" + digest, digest, normalizeErr
}

func (s *ShopOrderSecurityService) loadEmailOrderCandidates(ctx context.Context, appID, digest string, normalized bool) ([]models.ShopOrderAccess, error) {
	if !normalized || s == nil || s.db == nil || appID == "" {
		return nil, nil
	}
	var candidates []models.ShopOrderAccess
	err := s.db.WithContext(ctx).
		Where("app_id = ? AND email_digest = ?", appID, digest).
		Order("created_at DESC, access_id DESC").
		Limit(ShopEmailOrderLookupLimit).
		Find(&candidates).Error
	return candidates, err
}

func verifyEmailOrderCandidates(password string, candidates []models.ShopOrderAccess) ([]*models.ShopOrderAccess, error) {
	matched := make([]*models.ShopOrderAccess, 0, len(candidates))
	for index := 0; index < ShopEmailOrderLookupLimit; index++ {
		hash := ""
		if index < len(candidates) {
			hash = candidates[index].QueryPasswordHash
		}
		valid, err := VerifyShopQueryPassword(password, hash)
		if err != nil {
			return nil, err
		}
		if valid {
			matched = append(matched, &candidates[index])
		}
	}
	return matched, nil
}

// VerifyOrdersByEmailFromIPAtContext authorizes the most recent orders in an
// application for a normalized buyer email. It always performs the bounded
// lookup limit worth of password checks, filling missing candidates with the
// dummy hash, so the public endpoint does not expose email/order cardinality
// through response timing.
func (s *ShopOrderSecurityService) VerifyOrdersByEmailFromIPAtContext(ctx context.Context, appID, email, password, sourceIP string, now time.Time) ([]*models.ShopOrderAccess, error) {
	now = normalizeShopOrderSecurityTime(now)
	appID = strings.TrimSpace(appID)
	scope, digest, normalizeErr := shopOrderEmailPasswordScope(appID, email)
	key, err := shopOrderPasswordFailureKey(sourceIP, scope)
	if err != nil {
		return nil, err
	}
	failureStore := s.orderPasswordFailureStore()
	coolingDown, err := s.isPasswordCoolingDown(ctx, key, now)
	if err != nil {
		return nil, err
	}
	if coolingDown {
		return nil, ErrShopQueryPasswordRateLimited
	}

	candidates, err := s.loadEmailOrderCandidates(ctx, appID, digest, normalizeErr == nil)
	if err != nil {
		return nil, err
	}
	matched, err := verifyEmailOrderCandidates(password, candidates)
	if err != nil {
		return nil, err
	}
	if normalizeErr != nil || len(matched) == 0 {
		return nil, s.recordOrderPasswordFailure(ctx, failureStore, key, now)
	}
	if err := s.clearPasswordFailures(ctx, failureStore, key); err != nil {
		return nil, err
	}
	return matched, nil
}

// IssueOrderSession creates a short-lived bearer token and revokes only the
// oldest excess session for this order. Existing sessions remain valid.
func (s *ShopOrderSecurityService) IssueOrderSession(orderID, appID string, now time.Time, ttl time.Duration) (*models.ShopOrderSession, string, error) {
	return s.IssueOrderSessionContext(context.Background(), orderID, appID, now, ttl)
}

func (s *ShopOrderSecurityService) IssueOrderSessionContext(ctx context.Context, orderID, appID string, now time.Time, ttl time.Duration) (*models.ShopOrderSession, string, error) {
	if s == nil || s.db == nil || strings.TrimSpace(orderID) == "" || strings.TrimSpace(appID) == "" {
		return nil, "", ErrShopOrderSessionInvalid
	}
	now = defaultShopOrderSecurityTime(now)
	if ttl <= 0 {
		ttl = ShopOrderSessionTTL
	}
	session, rawToken, err := newShopOrderSession(orderID, appID, now, ttl)
	if err != nil {
		return nil, "", err
	}
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.persistIssuedOrderSession(tx, session, now)
	}); err != nil {
		return nil, "", err
	}
	return session, rawToken, nil
}

// ValidateOrderSession verifies a token hash, expiry and revocation state,
// then updates last-used time without ever persisting the raw token.
func (s *ShopOrderSecurityService) ValidateOrderSession(orderID, token string, now time.Time) (*models.ShopOrderSession, error) {
	return s.ValidateOrderSessionContext(context.Background(), orderID, token, now)
}

func (s *ShopOrderSecurityService) ValidateOrderSessionContext(ctx context.Context, orderID, token string, now time.Time) (*models.ShopOrderSession, error) {
	if s == nil || s.db == nil || strings.TrimSpace(orderID) == "" || token == "" {
		return nil, ErrShopOrderSessionInvalid
	}
	now = defaultShopOrderSecurityTime(now)
	active, err := s.loadActiveOrderSessions(ctx, orderID, now)
	if err != nil {
		return nil, err
	}
	session := matchingOrderSession(active, kit.ShopTokenHash(token))
	if session == nil {
		return nil, ErrShopOrderSessionInvalid
	}
	if err := s.touchOrderSession(ctx, session, now); err != nil {
		return nil, err
	}
	return session, nil
}

// BeginRecovery atomically creates a new generation only for a matching email.
// A nil result means the public caller should still return the same acceptance
// response as for an unknown order or address.
func (s *ShopOrderSecurityService) BeginRecovery(orderID, email string, now time.Time) (*models.ShopOrderAccess, error) {
	return s.BeginRecoveryContext(context.Background(), orderID, email, now)
}

func (s *ShopOrderSecurityService) BeginRecoveryContext(ctx context.Context, orderID, email string, now time.Time) (*models.ShopOrderAccess, error) {
	if s == nil || s.db == nil || strings.TrimSpace(orderID) == "" {
		return nil, nil
	}
	now = defaultShopOrderSecurityTime(now)
	normalized, err := kit.NormalizeShopBuyerEmail(email)
	if err != nil {
		return nil, nil
	}
	digest, err := kit.ShopDomainDigest(normalized, shopOrderBuyerEmailDomain)
	if err != nil {
		return nil, err
	}
	var result *models.ShopOrderAccess
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		access, err := lockRecoverableOrderAccess(tx, orderID, digest)
		if err != nil || access == nil {
			return err
		}
		generation, expiresAt, sendCount, sendWindowStartedAt, err := prepareOrderRecoverySend(access, now)
		if err != nil {
			return err
		}
		if err := persistOrderRecoverySend(tx, access, generation, expiresAt, sendCount, sendWindowStartedAt, now); err != nil {
			return err
		}
		access.RecoveryGenerationID = generation
		access.RecoveryCodeExpiresAt = &expiresAt
		access.RecoveryCodeConsumedAt = nil
		access.RecoveryCodeSendCount = sendCount
		access.RecoveryCodeSendWindowStartedAt = sendWindowStartedAt
		access.RecoveryCodeLastSentAt = &now
		access.RecoveryCodeFailedAttempts = 0
		result = access
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ResetQueryPassword verifies the current generation and atomically consumes
// it together with the new password and all order sessions.
func (s *ShopOrderSecurityService) ResetQueryPassword(orderID, generationID, code, newPassword string, now time.Time) error {
	return s.ResetQueryPasswordContext(context.Background(), orderID, generationID, code, newPassword, now)
}

func (s *ShopOrderSecurityService) ResetQueryPasswordContext(ctx context.Context, orderID, generationID, code, newPassword string, now time.Time) error {
	if s == nil || s.db == nil || strings.TrimSpace(orderID) == "" || strings.TrimSpace(generationID) == "" {
		return ErrShopRecoveryInvalid
	}
	now = defaultShopOrderSecurityTime(now)
	if err := ValidateShopQueryPassword(newPassword); err != nil {
		return err
	}
	credentialInvalid := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		access, valid, err := lockResettableOrderAccess(tx, orderID, generationID, now)
		if err != nil {
			return err
		}
		if !valid {
			credentialInvalid = true
			return nil
		}
		passwordHash, err := HashShopQueryPassword(newPassword)
		if err != nil {
			return err
		}
		credentialInvalid, err = resetOrderPasswordAndRevokeSessions(tx, access, generationID, code, passwordHash, now)
		return err
	})
	if err != nil {
		return err
	}
	if credentialInvalid {
		return ErrShopRecoveryInvalid
	}
	return nil
}

func normalizeShopOrderSecurityTime(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now().UTC()
	}
	return now.UTC()
}

func defaultShopOrderSecurityTime(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now().UTC()
	}
	return now
}

func (s *ShopOrderSecurityService) orderPasswordFailureStore() *shopOrderPasswordFailureStore {
	if s != nil && s.passwordFailureStore != nil {
		return s.passwordFailureStore
	}
	return globalShopOrderPasswordFailureStore
}

func (s *ShopOrderSecurityService) loadOrderAccessForPassword(ctx context.Context, orderID string) (*models.ShopOrderAccess, bool, error) {
	var access models.ShopOrderAccess
	err := s.db.WithContext(ctx).
		Select("access_id", "order_id", "app_id", "email_ciphertext", "email_digest", "email_preview", "query_password_hash", "recovery_generation_id", "recovery_code_expires_at", "recovery_code_consumed_at", "recovery_code_send_count", "recovery_code_failed_attempts", "created_at", "updated_at").
		Where(shopOrderAccessByOrderID, orderID).
		First(&access).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &access, true, nil
}

func (s *ShopOrderSecurityService) rejectUnknownOrderPassword(ctx context.Context, failureStore *shopOrderPasswordFailureStore, key, password string, now time.Time) (*models.ShopOrderAccess, error) {
	if err := DummyShopQueryPasswordCheck(password); err != nil {
		return nil, err
	}
	return nil, s.recordOrderPasswordFailure(ctx, failureStore, key, now)
}

func (s *ShopOrderSecurityService) isPasswordCoolingDown(ctx context.Context, key string, now time.Time) (bool, error) {
	if s == nil || s.db == nil {
		return s.orderPasswordFailureStore().isCoolingDown(key, now), nil
	}
	var failure models.ShopOrderPasswordFailure
	err := s.db.WithContext(ctx).Where(orderPasswordFailureKeyPredicate, key).First(&failure).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if failure.CooldownUntil != nil && now.Before(failure.CooldownUntil.UTC()) {
		return true, nil
	}
	if passwordFailureRowExpired(&failure, now) {
		if err := s.db.WithContext(ctx).Where(orderPasswordFailureKeyPredicate, key).Delete(&models.ShopOrderPasswordFailure{}).Error; err != nil {
			return false, err
		}
	}
	return false, nil
}

func (s *ShopOrderSecurityService) recordOrderPasswordFailure(ctx context.Context, failureStore *shopOrderPasswordFailureStore, key string, now time.Time) error {
	if s == nil || s.db == nil {
		if failureStore.recordFailure(key, now) {
			return ErrShopQueryPasswordRateLimited
		}
		return ErrShopQueryPasswordInvalid
	}
	limited := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		limited, err = recordOrderPasswordFailureTx(tx, key, now)
		return err
	})
	if err != nil {
		return err
	}
	if limited {
		return ErrShopQueryPasswordRateLimited
	}
	return ErrShopQueryPasswordInvalid
}

// recordOrderPasswordFailureTx 在行锁事务内维护失败计数窗口与冷却期。
func recordOrderPasswordFailureTx(tx *gorm.DB, key string, now time.Time) (bool, error) {
	var failure models.ShopOrderPasswordFailure
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(orderPasswordFailureKeyPredicate, key).First(&failure).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		failure = models.ShopOrderPasswordFailure{Key: key}
	} else if err != nil {
		return false, err
	}
	if passwordFailureRowExpired(&failure, now) {
		failure = models.ShopOrderPasswordFailure{Key: key}
	}
	if failure.CooldownUntil != nil && now.Before(failure.CooldownUntil.UTC()) {
		return true, tx.Save(&failure).Error
	}
	if failure.WindowStartedAt == nil || !now.Before(failure.WindowStartedAt.UTC().Add(ShopOrderPasswordFailureWindow)) {
		failure.FailedAttempts = 0
		failure.WindowStartedAt = &now
	}
	failure.FailedAttempts++
	failure.UpdatedAt = now
	if failure.FailedAttempts >= ShopOrderPasswordMaxFailures {
		cooldownUntil := now.Add(ShopOrderPasswordCooldown)
		failure.CooldownUntil = &cooldownUntil
		return true, tx.Save(&failure).Error
	}
	return false, tx.Save(&failure).Error
}

func (s *ShopOrderSecurityService) clearPasswordFailures(ctx context.Context, failureStore *shopOrderPasswordFailureStore, key string) error {
	if s != nil && s.db != nil {
		if err := s.db.WithContext(ctx).Where(orderPasswordFailureKeyPredicate, key).Delete(&models.ShopOrderPasswordFailure{}).Error; err != nil {
			return err
		}
	}
	failureStore.clear(key)
	return nil
}

func passwordFailureRowExpired(failure *models.ShopOrderPasswordFailure, now time.Time) bool {
	if failure == nil {
		return true
	}
	if failure.CooldownUntil != nil {
		return !now.Before(failure.CooldownUntil.UTC())
	}
	return failure.WindowStartedAt == nil || !now.Before(failure.WindowStartedAt.UTC().Add(ShopOrderPasswordFailureWindow))
}

func (s *ShopOrderSecurityService) legacyRecordOrderPasswordFailure(failureStore *shopOrderPasswordFailureStore, key string, now time.Time) error {
	if failureStore.recordFailure(key, now) {
		return ErrShopQueryPasswordRateLimited
	}
	return ErrShopQueryPasswordInvalid
}

func newShopOrderSession(orderID, appID string, now time.Time, ttl time.Duration) (*models.ShopOrderSession, string, error) {
	rawTokenBytes := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, rawTokenBytes); err != nil {
		return nil, "", err
	}
	rawToken := base64.RawURLEncoding.EncodeToString(rawTokenBytes)
	for index := range rawTokenBytes {
		rawTokenBytes[index] = 0
	}
	return &models.ShopOrderSession{
		OrderID:   orderID,
		AppID:     appID,
		TokenHash: kit.ShopTokenHash(rawToken),
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
		UpdatedAt: now,
	}, rawToken, nil
}

func (s *ShopOrderSecurityService) persistIssuedOrderSession(tx *gorm.DB, session *models.ShopOrderSession, now time.Time) error {
	if err := lockOrderAccessForSession(tx, session.OrderID, session.AppID); err != nil {
		return err
	}
	active, err := loadLockedActiveOrderSessions(tx, session.OrderID, now)
	if err != nil {
		return err
	}
	if err := revokeExcessOrderSessions(tx, active, now); err != nil {
		return err
	}
	return tx.Create(session).Error
}

func lockOrderAccessForSession(tx *gorm.DB, orderID, appID string) error {
	var access models.ShopOrderAccess
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("access_id").
		Where("order_id = ? AND app_id = ?", orderID, appID).
		First(&access).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrShopOrderSessionInvalid
	}
	return err
}

func loadActiveOrderSessions(db *gorm.DB, orderID string, now time.Time) ([]models.ShopOrderSession, error) {
	var active []models.ShopOrderSession
	err := db.Where("order_id = ? AND revoked_at IS NULL AND expires_at > ?", orderID, now).
		Order("created_at ASC, session_id ASC").Find(&active).Error
	return active, err
}

func loadLockedActiveOrderSessions(tx *gorm.DB, orderID string, now time.Time) ([]models.ShopOrderSession, error) {
	var active []models.ShopOrderSession
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_id = ? AND revoked_at IS NULL AND expires_at > ?", orderID, now).
		Order("created_at ASC, session_id ASC").Find(&active).Error
	return active, err
}

func revokeExcessOrderSessions(tx *gorm.DB, active []models.ShopOrderSession, now time.Time) error {
	if len(active) < ShopOrderSessionLimit {
		return nil
	}
	for _, old := range active[:len(active)-ShopOrderSessionLimit+1] {
		if err := tx.Model(&models.ShopOrderSession{}).
			Where("session_id = ? AND revoked_at IS NULL", old.SessionID).
			Update("revoked_at", now).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *ShopOrderSecurityService) loadActiveOrderSessions(ctx context.Context, orderID string, now time.Time) ([]models.ShopOrderSession, error) {
	return loadActiveOrderSessions(s.db.WithContext(ctx), orderID, now)
}

func matchingOrderSession(active []models.ShopOrderSession, tokenHash string) *models.ShopOrderSession {
	var session *models.ShopOrderSession
	for index := range active {
		if kit.ConstantTimeStringEqual(active[index].TokenHash, tokenHash) {
			session = &active[index]
		}
	}
	return session
}

func (s *ShopOrderSecurityService) touchOrderSession(ctx context.Context, session *models.ShopOrderSession, now time.Time) error {
	touchCutoff := now.Add(-ShopOrderSessionTouchInterval)
	if session.LastUsedAt != nil && !session.LastUsedAt.Before(touchCutoff) {
		return s.ensureOrderSessionActive(ctx, session.SessionID, now)
	}
	result := s.db.WithContext(ctx).Model(&models.ShopOrderSession{}).
		Where("session_id = ? AND revoked_at IS NULL AND expires_at > ? AND (last_used_at IS NULL OR last_used_at < ?)", session.SessionID, now, touchCutoff).
		Update("last_used_at", now)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return s.ensureOrderSessionActive(ctx, session.SessionID, now)
	}
	session.LastUsedAt = &now
	return nil
}

func (s *ShopOrderSecurityService) ensureOrderSessionActive(ctx context.Context, sessionID string, now time.Time) error {
	var activeCount int64
	if err := s.db.WithContext(ctx).Model(&models.ShopOrderSession{}).
		Where("session_id = ? AND revoked_at IS NULL AND expires_at > ?", sessionID, now).
		Count(&activeCount).Error; err != nil {
		return err
	}
	if activeCount != 1 {
		return ErrShopOrderSessionInvalid
	}
	return nil
}

func lockRecoverableOrderAccess(tx *gorm.DB, orderID, digest string) (*models.ShopOrderAccess, error) {
	var access models.ShopOrderAccess
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(shopOrderAccessByOrderID, orderID).First(&access).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !kit.ConstantTimeStringEqual(access.EmailDigest, digest) {
		return nil, nil
	}
	return &access, nil
}

func prepareOrderRecoverySend(access *models.ShopOrderAccess, now time.Time) (string, time.Time, int, *time.Time, error) {
	if access.RecoveryCodeExpiresAt != nil && access.RecoveryCodeConsumedAt == nil && now.Before(*access.RecoveryCodeExpiresAt) {
		if access.RecoveryCodeLastSentAt != nil && access.RecoveryCodeLastSentAt.Add(ShopRecoverySendCooldown).After(now) {
			return "", time.Time{}, 0, nil, ErrShopRecoveryRateLimited
		}
	}
	sendCount := access.RecoveryCodeSendCount
	sendWindowStartedAt := access.RecoveryCodeSendWindowStartedAt
	if sendWindowStartedAt == nil || !now.Before(sendWindowStartedAt.Add(ShopRecoverySendWindow)) {
		sendCount = 0
		sendWindowStartedAt = &now
	}
	if sendCount >= ShopRecoveryMaxSends {
		return "", time.Time{}, 0, nil, ErrShopRecoveryRateLimited
	}
	generation, err := kit.GenerateShopGenerationID()
	if err != nil {
		return "", time.Time{}, 0, nil, err
	}
	return generation, now.Add(ShopRecoveryCodeTTL), sendCount + 1, sendWindowStartedAt, nil
}

func persistOrderRecoverySend(tx *gorm.DB, access *models.ShopOrderAccess, generation string, expiresAt time.Time, sendCount int, sendWindowStartedAt *time.Time, sentAt time.Time) error {
	return tx.Model(&models.ShopOrderAccess{}).Where("access_id = ?", access.AccessID).Updates(map[string]interface{}{
		"recovery_generation_id":               generation,
		"recovery_code_expires_at":             expiresAt,
		"recovery_code_consumed_at":            nil,
		"recovery_code_send_count":             sendCount,
		"recovery_code_send_window_started_at": sendWindowStartedAt,
		"recovery_code_last_sent_at":           sentAt,
		"recovery_code_failed_attempts":        0,
	}).Error
}

func lockResettableOrderAccess(tx *gorm.DB, orderID, generationID string, now time.Time) (*models.ShopOrderAccess, bool, error) {
	var access models.ShopOrderAccess
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(shopOrderAccessByOrderID, orderID).First(&access).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if access.RecoveryGenerationID != generationID || access.RecoveryCodeConsumedAt != nil || access.RecoveryCodeExpiresAt == nil || !now.Before(*access.RecoveryCodeExpiresAt) || access.RecoveryCodeFailedAttempts >= ShopRecoveryMaxFailures {
		return nil, false, nil
	}
	return &access, true, nil
}

func resetOrderPasswordAndRevokeSessions(tx *gorm.DB, access *models.ShopOrderAccess, generationID, code, passwordHash string, now time.Time) (bool, error) {
	derivedCode, err := kit.DeriveShopRecoveryCode(access.OrderID, generationID, *access.RecoveryCodeExpiresAt)
	if err != nil {
		return false, err
	}
	if !kit.ConstantTimeStringEqual(derivedCode, code) {
		return true, recordRecoveryCodeFailure(tx, access, now)
	}
	result := tx.Model(&models.ShopOrderAccess{}).Where("access_id = ? AND recovery_generation_id = ? AND recovery_code_consumed_at IS NULL", access.AccessID, generationID).Updates(map[string]interface{}{
		"query_password_hash":       passwordHash,
		"recovery_code_consumed_at": now,
	})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != 1 {
		return true, nil
	}
	if err := tx.Model(&models.ShopOrderSession{}).Where("order_id = ? AND revoked_at IS NULL", access.OrderID).Update("revoked_at", now).Error; err != nil {
		return false, err
	}
	return false, nil
}

func recordRecoveryCodeFailure(tx *gorm.DB, access *models.ShopOrderAccess, now time.Time) error {
	failed := access.RecoveryCodeFailedAttempts + 1
	updates := map[string]interface{}{"recovery_code_failed_attempts": failed}
	if failed >= ShopRecoveryMaxFailures {
		updates["recovery_code_consumed_at"] = now
	}
	return tx.Model(&models.ShopOrderAccess{}).Where("access_id = ?", access.AccessID).Updates(updates).Error
}

// DecryptOrderEmail is intentionally narrow so only the SMTP worker needs to
// handle the plaintext email value.
func (s *ShopOrderSecurityService) DecryptOrderEmail(access *models.ShopOrderAccess) (string, error) {
	if access == nil {
		return "", errors.New("shop order access is nil")
	}
	return kit.DecryptShopSecret(access.EmailCiphertext, shopOrderBuyerEmailDomain)
}

// RecoveryCode derives the code for a current access generation without
// persisting it. It is used by the notification worker immediately before SMTP.
func (s *ShopOrderSecurityService) RecoveryCode(access *models.ShopOrderAccess) (string, error) {
	if access == nil || access.RecoveryGenerationID == "" || access.RecoveryCodeExpiresAt == nil {
		return "", ErrShopRecoveryInvalid
	}
	return kit.DeriveShopRecoveryCode(access.OrderID, access.RecoveryGenerationID, *access.RecoveryCodeExpiresAt)
}
