package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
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

const (
	ShopQueryPasswordHashPrefix = "bcrypt-sha256-v1$"
	ShopQueryPasswordMinRunes   = 8
	ShopQueryPasswordMaxRunes   = 64
	ShopOrderSessionLimit       = 5
	ShopOrderSessionTTL         = 2 * time.Hour
	ShopRecoveryCodeTTL         = 10 * time.Minute
	ShopRecoveryMaxFailures     = 5
	ShopRecoveryMaxSends        = 5
	ShopRecoverySendWindow      = 24 * time.Hour
	ShopRecoverySendCooldown    = time.Minute
)

var (
	ErrShopQueryPasswordInvalid = errors.New("invalid shop query password")
	ErrShopQueryPasswordBusy    = errors.New("shop query password verifier is busy")
	ErrShopOrderSessionInvalid  = errors.New("invalid shop order session")
	ErrShopRecoveryInvalid      = errors.New("invalid shop order recovery request")
	ErrShopRecoveryRateLimited  = errors.New("shop order recovery is rate limited")
)

var shopBcryptSemaphore = make(chan struct{}, 16)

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

// ShopOrderSecurityService owns persistence for guest order credentials.
type ShopOrderSecurityService struct {
	db *gorm.DB
}

func NewShopOrderSecurityService(db ...*gorm.DB) *ShopOrderSecurityService {
	return &ShopOrderSecurityService{db: selectServiceDB(db...)}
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
	emailCiphertext, err := kit.EncryptShopSecret(email, "buyer-email")
	if err != nil {
		return nil, err
	}
	emailDigest, err := kit.ShopDomainDigest(email, "buyer-email")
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

// VerifyOrderPassword checks a known order and returns the access row only on
// success. Callers should invoke DummyShopQueryPasswordCheck for unknown IDs.
func (s *ShopOrderSecurityService) VerifyOrderPassword(orderID, password string) (*models.ShopOrderAccess, error) {
	return s.VerifyOrderPasswordContext(context.Background(), orderID, password)
}

func (s *ShopOrderSecurityService) VerifyOrderPasswordContext(ctx context.Context, orderID, password string) (*models.ShopOrderAccess, error) {
	if s == nil || s.db == nil || strings.TrimSpace(orderID) == "" {
		if err := DummyShopQueryPasswordCheck(password); err != nil {
			return nil, err
		}
		return nil, ErrShopQueryPasswordInvalid
	}
	var access models.ShopOrderAccess
	err := s.db.WithContext(ctx).
		Select("access_id", "order_id", "app_id", "email_ciphertext", "email_digest", "email_preview", "query_password_hash", "recovery_generation_id", "recovery_code_expires_at", "recovery_code_consumed_at", "recovery_code_send_count", "recovery_code_failed_attempts", "created_at", "updated_at").
		Where("order_id = ?", orderID).
		First(&access).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if dummyErr := DummyShopQueryPasswordCheck(password); dummyErr != nil {
			return nil, dummyErr
		}
		return nil, ErrShopQueryPasswordInvalid
	}
	if err != nil {
		return nil, err
	}
	valid, verifyErr := VerifyShopQueryPassword(password, access.QueryPasswordHash)
	if verifyErr != nil {
		return nil, verifyErr
	}
	if !valid {
		return nil, ErrShopQueryPasswordInvalid
	}
	return &access, nil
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
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if ttl <= 0 {
		ttl = ShopOrderSessionTTL
	}
	rawTokenBytes := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, rawTokenBytes); err != nil {
		return nil, "", err
	}
	rawToken := base64.RawURLEncoding.EncodeToString(rawTokenBytes)
	for index := range rawTokenBytes {
		rawTokenBytes[index] = 0
	}
	session := &models.ShopOrderSession{
		OrderID:   orderID,
		AppID:     appID,
		TokenHash: kit.ShopTokenHash(rawToken),
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
		UpdatedAt: now,
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var access models.ShopOrderAccess
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("access_id").
			Where("order_id = ? AND app_id = ?", orderID, appID).
			First(&access).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrShopOrderSessionInvalid
			}
			return err
		}
		var active []models.ShopOrderSession
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_id = ? AND revoked_at IS NULL AND expires_at > ?", orderID, now).
			Order("created_at ASC, session_id ASC").Find(&active).Error; err != nil {
			return err
		}
		if len(active) >= ShopOrderSessionLimit {
			for _, old := range active[:len(active)-ShopOrderSessionLimit+1] {
				if err := tx.Model(&models.ShopOrderSession{}).
					Where("session_id = ? AND revoked_at IS NULL", old.SessionID).
					Update("revoked_at", now).Error; err != nil {
					return err
				}
			}
		}
		return tx.Create(session).Error
	})
	if err != nil {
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
	if now.IsZero() {
		now = time.Now().UTC()
	}
	hash := kit.ShopTokenHash(token)
	var active []models.ShopOrderSession
	if err := s.db.WithContext(ctx).
		Where("order_id = ? AND revoked_at IS NULL AND expires_at > ?", orderID, now).
		Order("created_at ASC, session_id ASC").
		Find(&active).Error; err != nil {
		return nil, err
	}
	var session *models.ShopOrderSession
	for index := range active {
		if kit.ConstantTimeStringEqual(active[index].TokenHash, hash) {
			session = &active[index]
		}
	}
	if session == nil {
		return nil, ErrShopOrderSessionInvalid
	}
	result := s.db.WithContext(ctx).Model(&models.ShopOrderSession{}).
		Where("session_id = ? AND revoked_at IS NULL AND expires_at > ?", session.SessionID, now).
		Update("last_used_at", now)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrShopOrderSessionInvalid
	}
	session.LastUsedAt = &now
	return session, nil
}

func (s *ShopOrderSecurityService) RevokeOrderSessions(orderID string) error {
	return s.RevokeOrderSessionsContext(context.Background(), orderID, time.Now().UTC())
}

func (s *ShopOrderSecurityService) RevokeOrderSessionsContext(ctx context.Context, orderID string, now time.Time) error {
	if s == nil || s.db == nil || strings.TrimSpace(orderID) == "" {
		return ErrShopOrderSessionInvalid
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return s.db.WithContext(ctx).Model(&models.ShopOrderSession{}).
		Where("order_id = ? AND revoked_at IS NULL", orderID).Update("revoked_at", now).Error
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
	if now.IsZero() {
		now = time.Now().UTC()
	}
	normalized, err := kit.NormalizeShopBuyerEmail(email)
	if err != nil {
		return nil, nil
	}
	digest, err := kit.ShopDomainDigest(normalized, "buyer-email")
	if err != nil {
		return nil, err
	}
	var result *models.ShopOrderAccess
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var access models.ShopOrderAccess
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", orderID).First(&access).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if !kit.ConstantTimeStringEqual(access.EmailDigest, digest) {
			return nil
		}
		if access.RecoveryCodeExpiresAt != nil && access.RecoveryCodeConsumedAt == nil && now.Before(*access.RecoveryCodeExpiresAt) {
			if access.UpdatedAt.Add(ShopRecoverySendCooldown).After(now) {
				return ErrShopRecoveryRateLimited
			}
		}
		sendCount := access.RecoveryCodeSendCount
		sendWindowStartedAt := access.RecoveryCodeSendWindowStartedAt
		if sendWindowStartedAt == nil || !now.Before(sendWindowStartedAt.Add(ShopRecoverySendWindow)) {
			sendCount = 0
			sendWindowStartedAt = &now
		}
		if sendCount >= ShopRecoveryMaxSends {
			return ErrShopRecoveryRateLimited
		}
		generation, err := kit.GenerateShopGenerationID()
		if err != nil {
			return err
		}
		expiresAt := now.Add(ShopRecoveryCodeTTL)
		updates := map[string]interface{}{
			"recovery_generation_id":               generation,
			"recovery_code_expires_at":             expiresAt,
			"recovery_code_consumed_at":            nil,
			"recovery_code_send_count":             sendCount + 1,
			"recovery_code_send_window_started_at": sendWindowStartedAt,
			"recovery_code_failed_attempts":        0,
		}
		if err := tx.Model(&models.ShopOrderAccess{}).Where("access_id = ?", access.AccessID).Updates(updates).Error; err != nil {
			return err
		}
		access.RecoveryGenerationID = generation
		access.RecoveryCodeExpiresAt = &expiresAt
		access.RecoveryCodeConsumedAt = nil
		access.RecoveryCodeSendCount = sendCount + 1
		access.RecoveryCodeSendWindowStartedAt = sendWindowStartedAt
		access.RecoveryCodeFailedAttempts = 0
		result = &access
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
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if err := ValidateShopQueryPassword(newPassword); err != nil {
		return err
	}
	passwordHash, err := HashShopQueryPassword(newPassword)
	if err != nil {
		return err
	}
	credentialInvalid := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var access models.ShopOrderAccess
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", orderID).First(&access).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				credentialInvalid = true
				return nil
			}
			return err
		}
		if access.RecoveryGenerationID != generationID || access.RecoveryCodeConsumedAt != nil || access.RecoveryCodeExpiresAt == nil || !now.Before(*access.RecoveryCodeExpiresAt) || access.RecoveryCodeFailedAttempts >= ShopRecoveryMaxFailures {
			credentialInvalid = true
			return nil
		}
		derivedCode, err := kit.DeriveShopRecoveryCode(orderID, generationID, *access.RecoveryCodeExpiresAt)
		if err != nil {
			return err
		}
		if !kit.ConstantTimeStringEqual(derivedCode, code) {
			failed := access.RecoveryCodeFailedAttempts + 1
			updates := map[string]interface{}{"recovery_code_failed_attempts": failed}
			if failed >= ShopRecoveryMaxFailures {
				updates["recovery_code_consumed_at"] = now
			}
			if err := tx.Model(&models.ShopOrderAccess{}).Where("access_id = ?", access.AccessID).Updates(updates).Error; err != nil {
				return err
			}
			credentialInvalid = true
			return nil
		}
		result := tx.Model(&models.ShopOrderAccess{}).Where("access_id = ? AND recovery_generation_id = ? AND recovery_code_consumed_at IS NULL", access.AccessID, generationID).Updates(map[string]interface{}{
			"query_password_hash":       passwordHash,
			"recovery_code_consumed_at": now,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			credentialInvalid = true
			return nil
		}
		if err := tx.Model(&models.ShopOrderSession{}).Where("order_id = ? AND revoked_at IS NULL", orderID).Update("revoked_at", now).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	if credentialInvalid {
		return ErrShopRecoveryInvalid
	}
	return nil
}

// DecryptOrderEmail is intentionally narrow so only the SMTP worker needs to
// handle the plaintext email value.
func (s *ShopOrderSecurityService) DecryptOrderEmail(access *models.ShopOrderAccess) (string, error) {
	if access == nil {
		return "", errors.New("shop order access is nil")
	}
	return kit.DecryptShopSecret(access.EmailCiphertext, "buyer-email")
}

// RecoveryCode derives the code for a current access generation without
// persisting it. It is used by the notification worker immediately before SMTP.
func (s *ShopOrderSecurityService) RecoveryCode(access *models.ShopOrderAccess) (string, error) {
	if access == nil || access.RecoveryGenerationID == "" || access.RecoveryCodeExpiresAt == nil {
		return "", ErrShopRecoveryInvalid
	}
	return kit.DeriveShopRecoveryCode(access.OrderID, access.RecoveryGenerationID, *access.RecoveryCodeExpiresAt)
}
