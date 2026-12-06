package services

import (
	"errors"
	"strings"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// liveCoinGiftWindow bounds how long an unspent coin sign-up gift counts against the line's
// trial cap so dormant accounts cannot permanently saturate DefaultTrialCap.
const liveCoinGiftWindow = 30 * 24 * time.Hour

// signupGiftAliasScanLimit bounds the fallback DB scan for email alias deduplication after a
// restart so signup latency stays bounded.
const signupGiftAliasScanLimit = 500

type signupGiftDedupStore struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

var signupGiftDedupByDB sync.Map // *sql.DB -> *signupGiftDedupStore

func signupGiftDedupFor(db *gorm.DB) *signupGiftDedupStore {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil || sqlDB == nil {
		return nil
	}
	if existing, ok := signupGiftDedupByDB.Load(sqlDB); ok {
		return existing.(*signupGiftDedupStore)
	}
	created := &signupGiftDedupStore{seen: map[string]struct{}{}}
	actual, _ := signupGiftDedupByDB.LoadOrStore(sqlDB, created)
	return actual.(*signupGiftDedupStore)
}

func (d *signupGiftDedupStore) has(key string) bool {
	if d == nil || key == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.seen[key]
	return ok
}

func (d *signupGiftDedupStore) mark(keys ...string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, key := range keys {
		if key != "" {
			d.seen[key] = struct{}{}
		}
	}
}

// SignUpInput is an account someone opens for themselves with a contact they just proved they
// own through a code.
type SignUpInput struct {
	App          *models.App
	Contact      CodeContact
	Password     string
	PasswordHash string
	// InviteCode is whose invite code the sign-up carried; empty for none.
	InviteCode string
	// DeviceID is the optional device fingerprint of the signing-up terminal, used to prevent
	// repeated sign-up gift farming from one device without blocking account creation.
	DeviceID string
	Now      time.Time
}

// SignUp creates the account with its contact marked verified, and grants the sign-up gift when
// the line offers one today, the canonical contact/device has not already claimed a gift on this
// line, and the trial cap has room. It reports whether the gift went out. A contact already
// registered answers ErrEmailTaken or ErrPhoneTaken.
func (s *IdentityService) SignUp(input SignUpInput) (*Identity, bool, error) {
	create := CreateEndUserInput{
		AppID:        input.App.AppID,
		Mode:         models.EndUserModeAccount,
		Password:     input.Password,
		PasswordHash: input.PasswordHash,
		Now:          input.Now,
	}
	if input.Contact.Kind == kit.ContactEmail {
		create.Email = input.Contact.Normalized
	} else {
		create.Phone = input.Contact.Normalized
	}
	credential, err := buildCredential(create)
	if err != nil {
		return nil, false, err
	}
	verifiedAt := input.Now
	credential.ContactVerifiedAt = &verifiedAt
	deviceID := strings.TrimSpace(input.DeviceID)
	if deviceID != "" {
		credential.DeviceID = &deviceID
	}
	var canonicalDigest string
	if input.Contact.Normalized != "" {
		if digest, err := kit.CanonicalContactDigest(input.Contact.Kind, input.Contact.Normalized); err == nil {
			canonicalDigest = digest
		}
	}
	var identity *Identity
	gifted := false
	err = s.db.Transaction(func(tx *gorm.DB) error {
		created, err := createEndUserInTx(tx, create, credential)
		if err != nil {
			return err
		}
		identity = created
		if err := recordInviterInTx(tx, input.App.AppID, created.EndUser.EndUserID, input.InviteCode); err != nil {
			return err
		}
		gifted, err = grantSignupGiftWithDedupInTx(tx, s.db, input.App.AppID, created.EndUser.EndUserID, input.Contact, canonicalDigest, deviceID, input.Now)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	if gifted {
		dedup := signupGiftDedupFor(s.db)
		keys := make([]string, 0, 2)
		if canonicalDigest != "" {
			keys = append(keys, input.App.AppID+"\x00c:"+canonicalDigest)
		}
		if deviceID != "" {
			keys = append(keys, input.App.AppID+"\x00d:"+deviceID)
		}
		dedup.mark(keys...)
		if identity, err = s.Get(input.App.AppID, identity.EndUser.EndUserID); err != nil {
			return nil, false, err
		}
	}
	return identity, gifted, nil
}

// grantSignupGiftInTx grants the line's sign-up gift to a new self sign-up without contact/device
// deduplication (used by third-party scan sign-ups).
func grantSignupGiftInTx(tx *gorm.DB, appID, endUserID string, now time.Time) (bool, error) {
	return grantSignupGiftWithDedupInTx(tx, tx, appID, endUserID, CodeContact{}, "", "", now)
}

// grantSignupGiftWithDedupInTx grants the line's sign-up gift to a new self sign-up. The line row
// is locked while checking prior claims and counting free grants, the same lock trial card issues
// take, so concurrent sign-ups cannot pass the trial cap or farm alias gifts together. A full cap
// or prior claim withholds the gift without failing registration.
func grantSignupGiftWithDedupInTx(tx, rootDB *gorm.DB, appID, endUserID string, contact CodeContact, canonicalDigest, deviceID string, now time.Time) (bool, error) {
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("app_id", "billing_mode").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return false, err
	}
	policy, err := (&LinePolicyService{db: tx}).GetSignupPolicy(appID)
	if err != nil {
		return false, err
	}
	grant, ok := signupGift(policy, app.BillingMode, now)
	if !ok {
		return false, nil
	}
	claimed, err := signupGiftClaimedInTx(tx, rootDB, appID, endUserID, contact, canonicalDigest, deviceID)
	if err != nil || claimed {
		return false, err
	}
	cards, err := countLiveTrialCardsInTx(tx, appID, now)
	if err != nil {
		return false, err
	}
	gifts, err := countLiveGiftsInTx(tx, appID, now)
	if err != nil {
		return false, err
	}
	if cards+gifts >= int64(config.GetTrialCap()) {
		return false, nil
	}
	if _, err := applyGrantInTx(tx, appID, endUserID, grant, now); err != nil {
		return false, err
	}
	return true, nil
}

func signupGiftClaimedInTx(tx, rootDB *gorm.DB, appID, newEndUserID string, contact CodeContact, canonicalDigest, deviceID string) (bool, error) {
	dedup := signupGiftDedupFor(rootDB)
	if canonicalDigest != "" && dedup.has(appID+"\x00c:"+canonicalDigest) {
		return true, nil
	}
	if deviceID != "" && dedup.has(appID+"\x00d:"+deviceID) {
		return true, nil
	}
	if contact.Kind == kit.ContactEmail && contact.Normalized != "" {
		if canonicalDigest != "" {
			var exactCount int64
			if err := tx.Model(&models.Credential{}).
				Where("app_id = ? AND end_user_id <> ? AND contact_verified_at IS NOT NULL AND email_digest = ?",
					appID, newEndUserID, canonicalDigest).
				Count(&exactCount).Error; err != nil {
				return false, err
			}
			if exactCount > 0 {
				return true, nil
			}
		}
		canonicalEmail := kit.CanonicalEmail(contact.Normalized)
		var priorEmails []string
		if err := tx.Model(&models.Credential{}).
			Where("app_id = ? AND end_user_id <> ? AND contact_verified_at IS NOT NULL AND email IS NOT NULL",
				appID, newEndUserID).
			Order("created_at DESC").Limit(signupGiftAliasScanLimit).
			Pluck("email", &priorEmails).Error; err != nil {
			return false, err
		}
		for _, sealed := range priorEmails {
			plain, err := kit.OpenContact(sealed)
			if err == nil && kit.CanonicalEmail(plain) == canonicalEmail {
				return true, nil
			}
		}
	}
	if deviceID != "" {
		var credCount int64
		if err := tx.Model(&models.Credential{}).
			Where("app_id = ? AND end_user_id <> ? AND contact_verified_at IS NOT NULL AND device_id = ?",
				appID, newEndUserID, deviceID).
			Count(&credCount).Error; err != nil {
			return false, err
		}
		if credCount > 0 {
			return true, nil
		}
		if tx.Migrator().HasTable(&models.ReissueCredential{}) {
			giftedUsers := tx.Model(&models.Entitlement{}).Select("end_user_id").
				Where("app_id = ? AND trial_grant = ?", appID, true)
			var chainCount int64
			if err := tx.Model(&models.ReissueCredential{}).
				Where("app_id = ? AND end_user_id <> ? AND device_id = ? AND end_user_id IN (?)",
					appID, newEndUserID, deviceID, giftedUsers).
				Count(&chainCount).Error; err != nil {
				return false, err
			}
			if chainCount > 0 {
				return true, nil
			}
		}
	}
	return false, nil
}

// signupGift returns the gift a sign-up gets today under the policy: minutes on a time line,
// coins on a coin line, inside the gift's business dates.
func signupGift(policy models.SignupPolicy, billingMode string, now time.Time) (Grant, bool) {
	if !policy.GiftEnabled {
		return Grant{}, false
	}
	today := biztime.ToBizDateStr(now)
	if (policy.GiftStart != "" && today < policy.GiftStart) || (policy.GiftEnd != "" && today > policy.GiftEnd) {
		return Grant{}, false
	}
	if TrialGrantKind(billingMode) == GrantCoin {
		if policy.GiftCoin <= 0 {
			return Grant{}, false
		}
		return Grant{Kind: GrantCoin, Tier: coinTierCustom, Coins: policy.GiftCoin, Trial: true}, true
	}
	if policy.GiftMinutes <= 0 {
		return Grant{}, false
	}
	return Grant{Kind: GrantTime, Tier: models.TimeTierCustom, Seconds: int64(policy.GiftMinutes) * 60, Trial: true}, true
}

// countLiveGiftsInTx counts the sign-up gifts of a line still being used: a free grant held by an
// identity that never redeemed a trial card, with unexpired time or recently granted unspent
// coins. Bounding coin gifts to liveCoinGiftWindow prevents dormant accounts from permanently
// saturating DefaultTrialCap. Together with live trial cards this is what the trial cap bounds.
func countLiveGiftsInTx(tx *gorm.DB, appID string, now time.Time) (int64, error) {
	redeemedTrial := tx.Model(&models.RedeemCode{}).Select("redeemed_by_end_user_id").
		Where("app_id = ? AND kind = ? AND redeemed_by_end_user_id IS NOT NULL", appID, models.RedeemCodeKindTrial)
	expiresCond, expiresVal := instantCondition(tx, "expires_at", ">", now)
	coinCond, coinVal := instantCondition(tx, "created_at", ">", now.Add(-liveCoinGiftWindow))
	var count int64
	err := tx.Model(&models.Entitlement{}).
		Where("app_id = ? AND trial_grant = ?", appID, true).
		Where("end_user_id NOT IN (?)", redeemedTrial).
		Where("((expires_at IS NOT NULL AND "+expiresCond+") OR (coin_balance > 0 AND "+coinCond+"))", expiresVal, coinVal).
		Count(&count).Error
	return count, err
}

// ErrContactUnverified refuses recovery for an account whose contact no code ever proved.
var ErrContactUnverified = errors.New("contact is not verified")

// RecoverPassword sets the password someone chose after proving their verified contact, and
// revokes every device chain of the identity: whoever signed in before must sign in again. The
// caller ends the identity's sessions.
func (s *IdentityService) RecoverPassword(appID, endUserID, password string, now time.Time) error {
	identity, err := s.validateRecoverTarget(appID, endUserID)
	if err != nil {
		return err
	}
	if err := kit.ValidateAccountPassword(password); err != nil {
		return err
	}
	hash, err := kit.HashUserPass(password)
	if err != nil {
		return err
	}
	return s.applyRecoveredPasswordHash(appID, endUserID, identity.Credential.CredentialID, hash, now)
}

// RecoverPasswordWithHash applies a pre-hashed password during account recovery so callers that
// bound KDF concurrency do not hold a hash slot across database transactions.
func (s *IdentityService) RecoverPasswordWithHash(appID, endUserID, passwordHash string, now time.Time) error {
	identity, err := s.validateRecoverTarget(appID, endUserID)
	if err != nil {
		return err
	}
	return s.applyRecoveredPasswordHash(appID, endUserID, identity.Credential.CredentialID, passwordHash, now)
}

func (s *IdentityService) validateRecoverTarget(appID, endUserID string) (*Identity, error) {
	identity, err := s.Get(appID, endUserID)
	if err != nil {
		return nil, err
	}
	if identity.EndUser.Mode != models.EndUserModeAccount {
		return nil, ErrPasswordNotApplicable
	}
	if identity.Credential.ContactVerifiedAt == nil {
		return nil, ErrContactUnverified
	}
	return identity, nil
}

func (s *IdentityService) applyRecoveredPasswordHash(appID, endUserID, credentialID, passwordHash string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Credential{}).Where("credential_id = ?", credentialID).
			Updates(map[string]any{"password_hash": passwordHash, "updated_at": now}).Error; err != nil {
			return err
		}
		_, err := revokeEndUserChainsTx(tx, appID, endUserID, now)
		return err
	})
}
