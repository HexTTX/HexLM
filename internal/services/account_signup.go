package services

import (
	"errors"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SignUpInput is an account someone opens for themselves with a contact they just proved they
// own through a code.
type SignUpInput struct {
	App          *models.App
	Contact      CodeContact
	Password     string
	PasswordHash string
	// InviteCode is whose invite code the sign-up carried; empty for none.
	InviteCode string
	Now        time.Time
}

// SignUp creates the account with its contact marked verified, and grants the sign-up gift when
// the line offers one today and the trial cap has room. It reports whether the gift went out. A
// contact already registered answers ErrEmailTaken or ErrPhoneTaken.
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
		gifted, err = grantSignupGiftInTx(tx, input.App.AppID, created.EndUser.EndUserID, input.Now)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	if gifted {
		if identity, err = s.Get(input.App.AppID, identity.EndUser.EndUserID); err != nil {
			return nil, false, err
		}
	}
	return identity, gifted, nil
}

// grantSignupGiftInTx grants the line's sign-up gift to a new self sign-up. The line row is locked
// while the free grants are counted, the same lock trial card issues take, so the two cannot pass
// the trial cap together. A full cap means no gift, not a failed sign-up.
func grantSignupGiftInTx(tx *gorm.DB, appID, endUserID string, now time.Time) (bool, error) {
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
// identity that never redeemed a trial card, with time left or coins left. Together with the live
// trial cards this is what the trial cap bounds.
func countLiveGiftsInTx(tx *gorm.DB, appID string, now time.Time) (int64, error) {
	redeemedTrial := tx.Model(&models.RedeemCode{}).Select("redeemed_by_end_user_id").
		Where("app_id = ? AND kind = ? AND redeemed_by_end_user_id IS NOT NULL", appID, models.RedeemCodeKindTrial)
	var count int64
	err := tx.Model(&models.Entitlement{}).
		Where("app_id = ? AND trial_grant = ?", appID, true).
		Where("end_user_id NOT IN (?)", redeemedTrial).
		Where("(expires_at > ? OR coin_balance > 0)", now).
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
