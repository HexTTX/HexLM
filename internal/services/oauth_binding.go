package services

import (
	"errors"
	"slices"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrOAuthSubjectTaken refuses a third-party account that already points at another identity.
	ErrOAuthSubjectTaken = errors.New("third-party account is bound to another identity")
	// ErrOAuthAlreadyBound refuses a second key of the same issuer on one identity.
	ErrOAuthAlreadyBound = errors.New("identity already has a key of this issuer")
	// ErrOAuthBindingNotFound reports an issuer the identity holds no key of.
	ErrOAuthBindingNotFound = errors.New("identity has no key of this issuer")
	// ErrOAuthLastKey refuses to remove the only way the identity can still sign in.
	ErrOAuthLastKey = errors.New("last sign-in key of the identity")
	// ErrAccountNotApplicable refuses setting an account on an identity that is not pure
	// third-party: the others already have their own credential.
	ErrAccountNotApplicable = errors.New("identity already has its own credential")
	// ErrAccountLoginClosed refuses setting an account on a line that takes no account sign-ins.
	ErrAccountLoginClosed = errors.New("line does not take account sign-ins")
)

// OAuthBindingView is one key as the console and the terminal list it; the subject stays inside.
type OAuthBindingView struct {
	Issuer  string    `json:"issuer"`
	BoundAt time.Time `json:"bound_at"`
}

// LineOffersLogin reports whether the line takes sign-ins of one mode, as apps.login_mode lists them.
func LineOffersLogin(app *models.App, mode string) bool {
	for _, allowed := range strings.Split(app.LoginMode, ",") {
		if strings.TrimSpace(allowed) == mode {
			return true
		}
	}
	return false
}

// ScanOffer returns the owner's app a line offers for third-party sign-in through one issuer, with
// the line's sign-up policy. The app is nil when the line does not offer it: the issuer is not one
// of the line's scan platforms, the owner has no enabled app of it, the sign-up switch is off, or
// the server has no public address a provider could send the browser back to.
func (s *LinePolicyService) ScanOffer(app *models.App, issuer string) (*OAuthAppSecret, models.SignupPolicy, error) {
	policy, err := s.GetSignupPolicy(app.AppID)
	if err != nil {
		return nil, policy, err
	}
	// Without a public base URL the callback is only a path, which no provider can redirect to.
	absolute := strings.Contains(OAuthCallbackURL(issuer), "://")
	if app.OAuthSignup == models.OAuthSignupOff || !slices.Contains(strings.Split(policy.ScanIssuers, ","), issuer) || !absolute {
		return nil, policy, nil
	}
	secret, err := NewOAuthAppService(s.db).EnabledOAuthApp(app.UserID, issuer)
	return secret, policy, err
}

// ScanSignupOpen reports whether scanning with an account no identity holds creates one.
func ScanSignupOpen(app *models.App, policy models.SignupPolicy) bool {
	return app.OAuthSignup == models.OAuthSignupFull &&
		(policy.SignupMode == models.SignupModeScan || policy.SignupMode == models.SignupModeMixed)
}

// HasNativeCredential reports whether an identity can sign in without any third-party key: an
// account password, a card or a dog.
func HasNativeCredential(credential models.Credential) bool {
	return (credential.PasswordHash != nil && *credential.PasswordHash != "") || credential.CardNumber != nil || credential.DogID != nil
}

// FindByOAuth looks an identity up by one of its third-party keys.
func (s *IdentityService) FindByOAuth(appID, issuer, subject string) (*Identity, error) {
	var binding models.OAuthBinding
	err := s.db.Where("app_id = ? AND issuer = ? AND subject_id = ?", appID, issuer, subject).Take(&binding).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEndUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.Get(appID, binding.EndUserID)
}

// OAuthBindings lists the keys of an identity in the order the issuers are shown.
func (s *IdentityService) OAuthBindings(appID, endUserID string) ([]OAuthBindingView, error) {
	var rows []models.OAuthBinding
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Find(&rows).Error; err != nil {
		return nil, err
	}
	return bindingViews(rows), nil
}

func bindingViews(rows []models.OAuthBinding) []OAuthBindingView {
	slices.SortFunc(rows, func(a, b models.OAuthBinding) int {
		return slices.Index(OAuthIssuers, a.Issuer) - slices.Index(OAuthIssuers, b.Issuer)
	})
	views := make([]OAuthBindingView, 0, len(rows))
	for _, row := range rows {
		// A member's key from the organization's identity source is the identity itself, not a
		// personal key to list or unbind.
		if !slices.Contains(OAuthIssuers, row.Issuer) {
			continue
		}
		views = append(views, OAuthBindingView{Issuer: row.Issuer, BoundAt: row.BoundAt})
	}
	return views
}

// BindOAuthInput is one third-party key to add to an identity.
type BindOAuthInput struct {
	App       *models.App
	EndUserID string
	Issuer    string
	Subject   string
	// DisplayName is the name an organization's identity source gave the member.
	DisplayName string
	Now         time.Time
}

// BindOAuth adds a key. A subject another identity holds answers ErrOAuthSubjectTaken; a second
// key of the same issuer answers ErrOAuthAlreadyBound.
func (s *IdentityService) BindOAuth(input BindOAuthInput) error {
	return bindOAuthInTx(s.db, input)
}

func bindOAuthInTx(tx *gorm.DB, input BindOAuthInput) error {
	row := models.OAuthBinding{
		ID: uuid.NewString(), AppID: input.App.AppID, EndUserID: input.EndUserID, Issuer: input.Issuer,
		SubjectID: input.Subject, OwnerID: input.App.UserID, BoundAt: input.Now, DisplayName: input.DisplayName,
	}
	err := tx.Create(&row).Error
	switch {
	case isUniqueViolationOn(err, "oauth_bindings", "idx_oauth_bindings_subject", "subject_id"):
		return ErrOAuthSubjectTaken
	case isUniqueViolationOn(err, "oauth_bindings", "idx_oauth_bindings_user_issuer", "end_user_id"):
		return ErrOAuthAlreadyBound
	}
	return err
}

// UnbindOAuth removes the key of one issuer. It refuses with ErrOAuthLastKey when the identity
// would be left with no way to sign in: no native credential and no other key.
func (s *IdentityService) UnbindOAuth(appID, endUserID, issuer string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var credential models.Credential
		if err := tx.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&credential).Error; err != nil {
			return missingIdentityPart(err)
		}
		var rows []models.OAuthBinding
		if err := tx.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Find(&rows).Error; err != nil {
			return err
		}
		index := slices.IndexFunc(rows, func(row models.OAuthBinding) bool { return row.Issuer == issuer })
		if index < 0 {
			return ErrOAuthBindingNotFound
		}
		if !HasNativeCredential(credential) && len(rows) == 1 {
			return ErrOAuthLastKey
		}
		return tx.Where("id = ?", rows[index].ID).Delete(&models.OAuthBinding{}).Error
	})
}

// ScanSignUpInput is an identity someone opens for themselves by scanning with a third-party
// account no identity of the line holds yet.
type ScanSignUpInput struct {
	App     *models.App
	Issuer  string
	Subject string
	// InviteCode is whose invite code the sign-up carried; empty for none.
	InviteCode string
	Now        time.Time
}

// ScanSignUp creates a pure third-party identity with its key and grants the sign-up gift when the
// line offers one today and the trial cap has room, all in one transaction. It reports whether the
// gift went out. A key that another sign-up took a moment ago answers ErrOAuthSubjectTaken.
func (s *IdentityService) ScanSignUp(input ScanSignUpInput) (*Identity, bool, error) {
	create := CreateEndUserInput{AppID: input.App.AppID, Mode: models.EndUserModeOAuthID, Now: input.Now}
	credential, err := buildCredential(create)
	if err != nil {
		return nil, false, err
	}
	var identity *Identity
	gifted := false
	err = s.db.Transaction(func(tx *gorm.DB) error {
		created, err := createEndUserInTx(tx, create, credential)
		if err != nil {
			return err
		}
		identity = created
		if err := bindOAuthInTx(tx, BindOAuthInput{
			App: input.App, EndUserID: created.EndUser.EndUserID, Issuer: input.Issuer, Subject: input.Subject, Now: input.Now,
		}); err != nil {
			return err
		}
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

// SetAccount gives a pure third-party identity a user name and a password, so someone who lost the
// only account they signed in with can come back and bind a new one. The identity becomes an
// account identity. The line must take account sign-ins, or the account could not be used.
func (s *IdentityService) SetAccount(appID, endUserID, userName, password string, now time.Time) error {
	identity, err := s.Get(appID, endUserID)
	if err != nil {
		return err
	}
	if identity.EndUser.Mode != models.EndUserModeOAuthID || HasNativeCredential(identity.Credential) {
		return ErrAccountNotApplicable
	}
	var app models.App
	if err := s.db.Select("app_id", "login_mode").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return err
	}
	if !LineOffersLogin(&app, "account") {
		return ErrAccountLoginClosed
	}
	userName = strings.TrimSpace(userName)
	if userName == "" {
		return ErrCredentialIncomplete
	}
	if err := validateUserName(userName); err != nil {
		return err
	}
	if err := kit.ValidateAccountPassword(password); err != nil {
		return err
	}
	hash, err := kit.HashUserPass(password)
	if err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.Credential{}).
			Where("credential_id = ? AND user_name IS NULL AND password_hash IS NULL", identity.Credential.CredentialID).
			Updates(map[string]any{"user_name": userName, "password_hash": hash, "updated_at": now})
		if result.Error != nil {
			return credentialConflict(result.Error)
		}
		if result.RowsAffected == 0 {
			return ErrAccountNotApplicable
		}
		return tx.Model(&models.EndUser{}).Where("app_id = ? AND end_user_id = ?", appID, endUserID).
			Update("mode", models.EndUserModeAccount).Error
	})
}

// OAuthBindingCounts counts the keys each of an owner's apps holds across the owner's lines.
func (s *OAuthAppService) OAuthBindingCounts(userID string) (map[string]int64, error) {
	var rows []struct {
		Issuer string
		Count  int64
	}
	err := s.db.Model(&models.OAuthBinding{}).Select("issuer, COUNT(*) AS count").
		Where("owner_id = ?", userID).Group("issuer").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.Issuer] = row.Count
	}
	return counts, nil
}
