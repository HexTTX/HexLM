package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrEndUserNotFound is returned when no identity on the line matches the lookup.
	ErrEndUserNotFound = errors.New("end user not found")
	// ErrIdentityModeInvalid rejects an unknown identity mode.
	ErrIdentityModeInvalid = errors.New("invalid identity mode")
	// ErrCredentialIncomplete rejects credentials that miss what the mode requires, or carry
	// fields the mode never uses.
	ErrCredentialIncomplete = errors.New("credential does not fit the identity mode")
	// ErrUserNameInvalid rejects an empty, overlong or whitespace-bearing user name.
	ErrUserNameInvalid = errors.New("invalid user name")

	ErrUserNameTaken   = errors.New("user name already taken on this line")
	ErrCardNumberTaken = errors.New("card number already bound on this line")
	ErrDogIDTaken      = errors.New("dog already bound on this line")
	ErrEmailTaken      = errors.New("email already registered on this line")
	ErrPhoneTaken      = errors.New("phone already registered on this line")
)

const maxUserNameLength = 64

// Identity is one end user with its credential and entitlement, which are one-to-one with it.
type Identity struct {
	EndUser     models.EndUser
	Credential  models.Credential
	Entitlement models.Entitlement
}

// CreateEndUserInput describes a new identity. Which credential fields are required follows the
// mode: account needs a password and a login name (user name, email or phone), onecard a card
// number, hardkey a dog, and oauthid nothing here because its keys live in OAuth bindings.
// Contacts belong to account identities only. Plaintext never reaches the database: the card
// number is hashed, the password hashed with Argon2id, and contacts sealed with digests.
type CreateEndUserInput struct {
	AppID          string
	Mode           string
	UserName       string
	Password       string
	CardCode       string
	DogID          string
	Email          string
	Phone          string
	OrganizationID string
	Now            time.Time
}

// IdentityService creates end-user identities and finds them by their login material.
type IdentityService struct {
	db *gorm.DB
}

// NewIdentityService creates an identity store. A DB may be injected for tests.
func NewIdentityService(db ...*gorm.DB) *IdentityService {
	return &IdentityService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *IdentityService) WithContext(ctx context.Context) *IdentityService {
	if ctx == nil {
		return s
	}
	return &IdentityService{db: s.db.WithContext(ctx)}
}

// CreateEndUser creates the identity, its credential and an empty entitlement together.
func (s *IdentityService) CreateEndUser(input CreateEndUserInput) (*Identity, error) {
	credential, err := buildCredential(input)
	if err != nil {
		return nil, err
	}
	var identity *Identity
	err = s.db.Transaction(func(tx *gorm.DB) error {
		created, err := createEndUserInTx(tx, input, credential)
		identity = created
		return err
	})
	if err != nil {
		return nil, err
	}
	return identity, nil
}

// buildCredential validates the input for its mode and turns plaintext into stored forms. It runs
// before the transaction so the slow password hash never holds a write lock.
func buildCredential(input CreateEndUserInput) (models.Credential, error) {
	var credential models.Credential
	if strings.TrimSpace(input.AppID) == "" {
		return credential, fmt.Errorf("%w: app is required", ErrCredentialIncomplete)
	}
	userName := strings.TrimSpace(input.UserName)
	hasContact := strings.TrimSpace(input.Email) != "" || strings.TrimSpace(input.Phone) != ""
	switch input.Mode {
	case models.EndUserModeAccount:
		if input.Password == "" || (userName == "" && !hasContact) {
			return credential, fmt.Errorf("%w: account needs a password and a user name, email or phone", ErrCredentialIncomplete)
		}
		if input.CardCode != "" || input.DogID != "" {
			return credential, fmt.Errorf("%w: account takes no card or dog", ErrCredentialIncomplete)
		}
	case models.EndUserModeOneCard:
		if input.CardCode == "" || input.Password != "" || userName != "" || input.DogID != "" || hasContact {
			return credential, fmt.Errorf("%w: onecard takes a card number only", ErrCredentialIncomplete)
		}
	case models.EndUserModeHardKey:
		if strings.TrimSpace(input.DogID) == "" || input.Password != "" || userName != "" || input.CardCode != "" || hasContact {
			return credential, fmt.Errorf("%w: hardkey takes a dog only", ErrCredentialIncomplete)
		}
	case models.EndUserModeOAuthID:
		if input.Password != "" || userName != "" || input.CardCode != "" || input.DogID != "" || hasContact {
			return credential, fmt.Errorf("%w: oauthid keeps its keys in OAuth bindings", ErrCredentialIncomplete)
		}
	default:
		return credential, fmt.Errorf("%w: %q", ErrIdentityModeInvalid, input.Mode)
	}

	if userName != "" {
		if err := validateUserName(userName); err != nil {
			return credential, err
		}
		credential.UserName = &userName
	}
	if input.Password != "" {
		if err := kit.ValidateAccountPassword(input.Password); err != nil {
			return credential, err
		}
		hash, err := kit.HashUserPass(input.Password)
		if err != nil {
			return credential, err
		}
		credential.PasswordHash = &hash
	}
	if input.CardCode != "" {
		hash, err := kit.HashCardCode(input.CardCode)
		if err != nil {
			return credential, err
		}
		credential.CardNumber = &hash
	}
	if dogID := strings.TrimSpace(input.DogID); dogID != "" {
		credential.DogID = &dogID
	}
	if organizationID := strings.TrimSpace(input.OrganizationID); organizationID != "" {
		credential.OrganizationID = &organizationID
	}
	for _, contact := range []struct {
		kind   kit.ContactKind
		value  string
		sealed **string
		digest **string
	}{
		{kit.ContactEmail, input.Email, &credential.Email, &credential.EmailDigest},
		{kit.ContactPhone, input.Phone, &credential.Phone, &credential.PhoneDigest},
	} {
		if strings.TrimSpace(contact.value) == "" {
			continue
		}
		ciphertext, digest, err := kit.SealContact(contact.kind, contact.value)
		if err != nil {
			return credential, err
		}
		*contact.sealed, *contact.digest = &ciphertext, &digest
	}
	return credential, nil
}

func validateUserName(name string) error {
	if utf8.RuneCountInString(name) > maxUserNameLength {
		return fmt.Errorf("%w: at most %d characters", ErrUserNameInvalid, maxUserNameLength)
	}
	for _, r := range name {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("%w: no spaces or control characters", ErrUserNameInvalid)
		}
	}
	return nil
}

func createEndUserInTx(tx *gorm.DB, input CreateEndUserInput, credential models.Credential) (*Identity, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	endUserID := uuid.NewString()
	identity := &Identity{
		EndUser: models.EndUser{EndUserID: endUserID, AppID: input.AppID, Mode: input.Mode, CreatedAt: now},
		Entitlement: models.Entitlement{
			EntitlementID: uuid.NewString(), AppID: input.AppID, EndUserID: endUserID, CreatedAt: now, UpdatedAt: now,
		},
	}
	credential.CredentialID = uuid.NewString()
	credential.AppID = input.AppID
	credential.EndUserID = endUserID
	credential.CreatedAt, credential.UpdatedAt = now, now
	identity.Credential = credential

	if err := tx.Create(&identity.EndUser).Error; err != nil {
		return nil, err
	}
	if err := tx.Create(&identity.Credential).Error; err != nil {
		return nil, credentialConflict(err)
	}
	if err := tx.Create(&identity.Entitlement).Error; err != nil {
		return nil, err
	}
	return identity, nil
}

// credentialConflict names which per-line unique key a failed insert or update ran into.
func credentialConflict(err error) error {
	for _, key := range []struct {
		index, column string
		taken         error
	}{
		{"idx_credentials_app_user_name", "user_name", ErrUserNameTaken},
		{"idx_credentials_app_card", "card_number", ErrCardNumberTaken},
		{"idx_credentials_app_dog", "dog_id", ErrDogIDTaken},
		{"idx_credentials_app_email", "email_digest", ErrEmailTaken},
		{"idx_credentials_app_phone", "phone_digest", ErrPhoneTaken},
	} {
		if isUniqueViolationOn(err, "credentials", key.index, key.column) {
			return key.taken
		}
	}
	return err
}

// Get loads one identity of the line.
func (s *IdentityService) Get(appID, endUserID string) (*Identity, error) {
	return s.findBy(appID, "end_user_id = ?", endUserID)
}

// FindByUserName looks an account up by its user name.
func (s *IdentityService) FindByUserName(appID, userName string) (*Identity, error) {
	userName = strings.TrimSpace(userName)
	if userName == "" {
		return nil, ErrEndUserNotFound
	}
	return s.findBy(appID, "user_name = ?", userName)
}

// FindByCardCode looks a onecard identity up by the card number the user typed.
func (s *IdentityService) FindByCardCode(appID, cardCode string) (*Identity, error) {
	hash, err := kit.HashCardCode(cardCode)
	if err != nil {
		return nil, ErrEndUserNotFound
	}
	return s.findBy(appID, "card_number = ?", hash)
}

// FindByDogID looks a hardkey identity up by its dog.
func (s *IdentityService) FindByDogID(appID, dogID string) (*Identity, error) {
	dogID = strings.TrimSpace(dogID)
	if dogID == "" {
		return nil, ErrEndUserNotFound
	}
	return s.findBy(appID, "dog_id = ?", dogID)
}

// FindByContact looks an account up by email or phone through the peppered digest.
func (s *IdentityService) FindByContact(appID string, kind kit.ContactKind, value string) (*Identity, error) {
	digest, err := kit.ContactDigest(kind, value)
	if err != nil {
		if errors.Is(err, kit.ErrContactInvalid) {
			return nil, ErrEndUserNotFound
		}
		return nil, err
	}
	column := "email_digest = ?"
	if kind == kit.ContactPhone {
		column = "phone_digest = ?"
	}
	return s.findBy(appID, column, digest)
}

func (s *IdentityService) findBy(appID, credentialCondition string, value any) (*Identity, error) {
	var identity Identity
	err := s.db.Where("app_id = ?", appID).Where(credentialCondition, value).Take(&identity.Credential).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEndUserNotFound
	}
	if err != nil {
		return nil, err
	}
	endUserID := identity.Credential.EndUserID
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&identity.EndUser).Error; err != nil {
		return nil, missingIdentityPart(err)
	}
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&identity.Entitlement).Error; err != nil {
		return nil, missingIdentityPart(err)
	}
	return &identity, nil
}

func missingIdentityPart(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrEndUserNotFound
	}
	return err
}

// VerifyPassword checks an account password. A match made with older Argon2id parameters is
// rehashed on the spot, but only if nobody changed the password in between.
func (s *IdentityService) VerifyPassword(identity *Identity, password string) (bool, error) {
	stored := identity.Credential.PasswordHash
	if stored == nil || *stored == "" {
		return false, nil
	}
	ok, needsRehash, err := kit.VerifyUserPass(*stored, password)
	if err != nil || !ok {
		return false, err
	}
	if needsRehash {
		fresh, err := kit.HashUserPass(password)
		if err != nil {
			return true, err
		}
		result := s.db.Model(&models.Credential{}).
			Where("credential_id = ? AND password_hash = ?", identity.Credential.CredentialID, *stored).
			Updates(map[string]any{"password_hash": fresh, "updated_at": time.Now()})
		if result.Error != nil {
			return true, result.Error
		}
		if result.RowsAffected == 1 {
			identity.Credential.PasswordHash = &fresh
		}
	}
	return true, nil
}

// TouchLastSeen records a first authentication or session rebuild; heartbeats never call it.
func (s *IdentityService) TouchLastSeen(appID, endUserID string, now time.Time) error {
	result := s.db.Model(&models.EndUser{}).Where("app_id = ? AND end_user_id = ?", appID, endUserID).
		Update("last_seen_at", now)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrEndUserNotFound
	}
	return nil
}
