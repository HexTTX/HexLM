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
	"hexlm/internal/termkeys"
	"hexlm/internal/termsession"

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

	// ErrPasswordNotApplicable is returned when resetting the password of an identity that has none.
	ErrPasswordNotApplicable = errors.New("identity has no password")
	// ErrDogNotBound is returned when reporting the dog of an identity that holds no dog.
	ErrDogNotBound = errors.New("identity holds no dog")
	// ErrNotHardKey is returned when swapping the dog of an identity that does not sign in with one.
	ErrNotHardKey = errors.New("identity does not sign in with a hardware key")
	// ErrDogSerialInvalid rejects an overlong serial, or one with spaces or control characters.
	ErrDogSerialInvalid = errors.New("invalid dog serial")
	// ErrEraseBlocked refuses to erase an identity under enforcement that has not run out; erasing
	// it would let the person shed the enforcement by signing up again.
	ErrEraseBlocked = errors.New("identity is under enforcement that has not ended")

	ErrUserNameTaken   = errors.New("user name already taken on this line")
	ErrCardNumberTaken = errors.New("card number already bound on this line")
	ErrDogIDTaken      = errors.New("dog already bound on this line")
	ErrDogSerialTaken  = errors.New("dog serial already registered on this line")
	ErrEmailTaken      = errors.New("email already registered on this line")
	ErrPhoneTaken      = errors.New("phone already registered on this line")
)

const (
	maxUserNameLength  = 64
	maxDogSerialLength = 64
)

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
	AppID        string
	Mode         string
	UserName     string
	Password     string
	PasswordHash string
	CardCode     string
	// DogID is the dog's public key in hex, checked against DogKeyVer; DogSerial is the serial
	// printed on it. A hardkey identity needs all three.
	DogID          string
	DogSerial      string
	DogKeyVer      string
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
	hasDog := strings.TrimSpace(input.DogID) != "" || strings.TrimSpace(input.DogSerial) != "" || strings.TrimSpace(input.DogKeyVer) != ""
	switch input.Mode {
	case models.EndUserModeAccount:
		if (input.Password == "" && input.PasswordHash == "") || (userName == "" && !hasContact) {
			return credential, fmt.Errorf("%w: account needs a password and a user name, email or phone", ErrCredentialIncomplete)
		}
		if input.CardCode != "" || hasDog {
			return credential, fmt.Errorf("%w: account takes no card or dog", ErrCredentialIncomplete)
		}
	case models.EndUserModeOneCard:
		if input.CardCode == "" || input.Password != "" || input.PasswordHash != "" || userName != "" || hasDog || hasContact {
			return credential, fmt.Errorf("%w: onecard takes a card number only", ErrCredentialIncomplete)
		}
	case models.EndUserModeHardKey:
		if input.Password != "" || input.PasswordHash != "" || userName != "" || input.CardCode != "" || hasContact {
			return credential, fmt.Errorf("%w: hardkey takes a dog only", ErrCredentialIncomplete)
		}
		dog, err := normalizeDog(DogInput{PublicKey: input.DogID, Serial: input.DogSerial, KeyVer: input.DogKeyVer})
		if err != nil {
			return credential, err
		}
		credential.DogID, credential.DogSerial, credential.DogKeyVer = &dog.PublicKey, &dog.Serial, &dog.KeyVer
	case models.EndUserModeOAuthID:
		if input.Password != "" || input.PasswordHash != "" || userName != "" || input.CardCode != "" || hasDog || hasContact {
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
	if input.PasswordHash != "" {
		hash := input.PasswordHash
		credential.PasswordHash = &hash
	} else if input.Password != "" {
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

// DogInput is one hardware key as the owner registers it.
type DogInput struct {
	// Serial is the serial printed on the dog.
	Serial string
	// PublicKey is the public key of the dog's private key, in hex.
	PublicKey string
	// KeyVer names the algorithm the dog signs with.
	KeyVer string
}

// normalizeDog checks a dog and returns it in stored form: the serial trimmed and upper-cased, the
// key version lower-cased, and the public key as the lowercase hex of its fixed encoding.
func normalizeDog(dog DogInput) (DogInput, error) {
	serial := strings.ToUpper(strings.TrimSpace(dog.Serial))
	if serial == "" || strings.TrimSpace(dog.PublicKey) == "" || strings.TrimSpace(dog.KeyVer) == "" {
		return dog, fmt.Errorf("%w: a hardware key needs a serial, a public key and a key version", ErrCredentialIncomplete)
	}
	if utf8.RuneCountInString(serial) > maxDogSerialLength {
		return dog, fmt.Errorf("%w: at most %d characters", ErrDogSerialInvalid, maxDogSerialLength)
	}
	for _, r := range serial {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return dog, fmt.Errorf("%w: no spaces or control characters", ErrDogSerialInvalid)
		}
	}
	keyVer := strings.ToLower(strings.TrimSpace(dog.KeyVer))
	publicKey, err := termkeys.NormalizeDogKey(keyVer, dog.PublicKey)
	if err != nil {
		return dog, err
	}
	return DogInput{Serial: serial, PublicKey: publicKey, KeyVer: keyVer}, nil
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
		{"idx_credentials_app_dog_serial", "dog_serial", ErrDogSerialTaken},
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

// FindByDogID looks a hardkey identity up by its dog's public key, in the stored lowercase hex.
func (s *IdentityService) FindByDogID(appID, dogID string) (*Identity, error) {
	dogID = strings.ToLower(strings.TrimSpace(dogID))
	if dogID == "" {
		return nil, ErrEndUserNotFound
	}
	return s.findBy(appID, "dog_id = ?", dogID)
}

// FindByDogSerial looks a hardkey identity up by the serial printed on its dog.
func (s *IdentityService) FindByDogSerial(appID, serial string) (*Identity, error) {
	serial = strings.ToUpper(strings.TrimSpace(serial))
	if serial == "" {
		return nil, ErrEndUserNotFound
	}
	return s.findBy(appID, "dog_serial = ?", serial)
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

// SetPromoOptOut records whether the identity turned marketing messages off. Only the identity
// itself changes it, from its own session.
func (s *IdentityService) SetPromoOptOut(appID, endUserID string, optOut bool) error {
	result := s.db.Model(&models.EndUser{}).Where("app_id = ? AND end_user_id = ?", appID, endUserID).
		Update("promo_opt_out", optOut)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrEndUserNotFound
	}
	return nil
}

// ResetPassword sets a new password on an account identity. It only stops new sign-ins; sessions
// already established run out on their own.
func (s *IdentityService) ResetPassword(appID, endUserID, password string, now time.Time) error {
	identity, err := s.Get(appID, endUserID)
	if err != nil {
		return err
	}
	if identity.EndUser.Mode != models.EndUserModeAccount {
		return ErrPasswordNotApplicable
	}
	if err := kit.ValidateAccountPassword(password); err != nil {
		return err
	}
	hash, err := kit.HashUserPass(password)
	if err != nil {
		return err
	}
	return s.db.Model(&models.Credential{}).
		Where("credential_id = ?", identity.Credential.CredentialID).
		Updates(map[string]any{"password_hash": hash, "updated_at": now}).Error
}

// ReportLostDog clears the dog of a hardkey identity and ends its device chains, so the lost dog
// signs nobody in and cannot rebuild a session. A replacement dog is bound with SwapDog.
func (s *IdentityService) ReportLostDog(appID, endUserID string, now time.Time) error {
	identity, err := s.Get(appID, endUserID)
	if err != nil {
		return err
	}
	if identity.EndUser.Mode != models.EndUserModeHardKey {
		return ErrDogNotBound
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.Credential{}).
			Where("credential_id = ? AND dog_id IS NOT NULL", identity.Credential.CredentialID).
			Updates(map[string]any{"dog_id": nil, "dog_serial": nil, "dog_key_ver": nil, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrDogNotBound
		}
		_, err := revokeEndUserChainsTx(tx, appID, endUserID, now)
		return err
	})
}

// DogEnrollment is how one dog of a batch went: the identity it opened, or why it did not.
type DogEnrollment struct {
	Index     int
	Serial    string
	EndUserID string
	Err       error
}

// EnrollDogs registers each dog as a hardkey identity of its own. The dogs are independent: one
// that fails, say for a serial already taken, leaves the others registered.
func (s *IdentityService) EnrollDogs(appID string, dogs []DogInput, now time.Time) []DogEnrollment {
	return s.enrollDogs(appID, "", dogs, now)
}

// enrollDogs registers the dogs, as shared credentials of an organization when orgID is set.
func (s *IdentityService) enrollDogs(appID, orgID string, dogs []DogInput, now time.Time) []DogEnrollment {
	results := make([]DogEnrollment, len(dogs))
	for i, dog := range dogs {
		results[i] = DogEnrollment{Index: i, Serial: strings.ToUpper(strings.TrimSpace(dog.Serial))}
		identity, err := s.CreateEndUser(CreateEndUserInput{
			AppID: appID, Mode: models.EndUserModeHardKey, DogSerial: dog.Serial, DogID: dog.PublicKey, DogKeyVer: dog.KeyVer,
			OrganizationID: orgID, Now: now,
		})
		if err != nil {
			results[i].Err = err
			continue
		}
		results[i].EndUserID = identity.EndUser.EndUserID
	}
	return results
}

// SwapDog binds a new dog to a hardkey identity, lost or not: the new serial, key and algorithm
// overwrite the old ones and every device chain of the identity is revoked, so the old dog signs
// nobody in and its sessions cannot rebuild. The caller ends the identity's sessions.
func (s *IdentityService) SwapDog(appID, endUserID string, dog DogInput, now time.Time) (*Identity, error) {
	identity, err := s.Get(appID, endUserID)
	if err != nil {
		return nil, err
	}
	if identity.EndUser.Mode != models.EndUserModeHardKey {
		return nil, ErrNotHardKey
	}
	dog, err = normalizeDog(dog)
	if err != nil {
		return nil, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Credential{}).Where("credential_id = ?", identity.Credential.CredentialID).
			Updates(map[string]any{"dog_id": dog.PublicKey, "dog_serial": dog.Serial, "dog_key_ver": dog.KeyVer, "updated_at": now}).Error; err != nil {
			return credentialConflict(err)
		}
		_, err := revokeEndUserChainsTx(tx, appID, endUserID, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	identity.Credential.DogID, identity.Credential.DogSerial, identity.Credential.DogKeyVer = &dog.PublicKey, &dog.Serial, &dog.KeyVer
	return identity, nil
}

// Erase deletes an identity with its credential, third-party keys, entitlement, device chains,
// terminal sessions, login logs, hosted files, level points, online days, level credits and
// trials, and the invite rewards it earned as inviter; the files leave the disk once the rows are
// gone. Facts other people rely on stay and only lose the link: redemptions, coin spends,
// purchases, appeals, ended enforcement, risk signals, an organization's seat trail, the
// identities it invited and the reward its own sign-up earned its inviter.
func (s *IdentityService) Erase(appID, endUserID string, now time.Time) error {
	cleanup := NewAppFileCleanupService(s.db)
	var filesTask string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := getEndUserInTx(tx, appID, endUserID); err != nil {
			return err
		}
		var running int64
		if err := tx.Model(&models.EnforcementRecord{}).
			Where("app_id = ? AND end_user_id = ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)",
				appID, endUserID, models.EnforceStatusActive, now).
			Count(&running).Error; err != nil {
			return err
		}
		if running > 0 {
			return ErrEraseBlocked
		}
		if err := tx.Unscoped().Where("app_id = ? AND user_id = ?", appID, endUserID).Delete(&models.LoginLog{}).Error; err != nil {
			return err
		}
		// An organization's seat trail stays; its rows only lose the chains erased here.
		chains := tx.Model(&models.ReissueCredential{}).Select("chain_id").Where("app_id = ? AND end_user_id = ?", appID, endUserID)
		if err := revokeChainGrantsTx(tx, chains, now); err != nil {
			return err
		}
		for _, model := range []any{&models.SeatGrant{}, &models.SeatLog{}} {
			if err := tx.Model(model).Where("chain_id IN (?)", chains).Update("chain_id", nil).Error; err != nil {
				return err
			}
		}
		// Line cloud variables carry no identity, so only the identity's own keys go with it.
		for _, model := range []any{
			&models.ReissueCredential{}, &models.PushMessage{}, &models.OAuthBinding{}, &models.CloudVarEntry{},
			&models.CredHostEntry{}, &models.DataHostObject{}, &models.TelemetryEvent{}, &models.Credential{}, &models.Entitlement{},
			&models.LevelLedger{}, &models.ActiveDay{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.EndUser{},
		} {
			if err := tx.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Delete(model).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("app_id = ? AND inviter_id = ?", appID, endUserID).Delete(&models.InviteReward{}).Error; err != nil {
			return err
		}
		unlinks := []struct {
			model  any
			column string
		}{
			{&models.RedeemCode{}, "redeemed_by_end_user_id"},
			{&models.CoinSpend{}, "end_user_id"},
			{&models.TimeSpend{}, "end_user_id"},
			{&models.EnforcementRecord{}, "end_user_id"},
			{&models.Purchase{}, "end_user_id"},
			{&models.Appeal{}, "end_user_id"},
			{&models.EndUser{}, "invited_by"},
			{&models.RiskSignal{}, "end_user_id"},
			{&models.SeatGrant{}, "end_user_id"},
			{&models.SeatLog{}, "end_user_id"},
			// A send to this one identity keeps its counts; only who it went to is gone.
			{&models.PushSend{}, "end_user_id"},
		}
		for _, unlink := range unlinks {
			if err := tx.Model(unlink.model).Where("app_id = ? AND "+unlink.column+" = ?", appID, endUserID).
				Update(unlink.column, nil).Error; err != nil {
				return err
			}
		}
		task, err := cleanup.CreateDataHostUserTask(tx, appID, endUserID)
		if err != nil {
			return err
		}
		filesTask = task.ID
		return nil
	})
	if err != nil {
		return err
	}
	// A removal that fails now is retried by the cleanup schedule.
	_, _ = cleanup.ProcessTask(filesTask)
	// Sessions go without a trace: an erased identity has nobody left to tell it was kicked.
	termsession.Default().Remove(termsession.Match{AppIDs: []string{appID}, EndUserID: endUserID})
	return nil
}
