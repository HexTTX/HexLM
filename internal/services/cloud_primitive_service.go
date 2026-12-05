package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Cloud primitive errors; the terminal maps each to its status code.
var (
	// ErrCloudKeyInvalid is a key or field name the store does not take: empty, too long for a
	// cloud variable, or with characters outside its set.
	ErrCloudKeyInvalid = errors.New("cloud key is invalid")
	// ErrCloudDataTooLarge is a value, a vault name or entry over its bound, or a fetch naming
	// too many keys.
	ErrCloudDataTooLarge = errors.New("cloud data is too large")
	// ErrCloudQuotaFull refuses a new key or entry once the identity holds as many as it may;
	// keys it already holds can still be rewritten and removed.
	ErrCloudQuotaFull = errors.New("cloud storage quota is full")
	// ErrCloudKeyReserved refuses a user cloud variable named like a line key of the line.
	ErrCloudKeyReserved = errors.New("cloud variable key is reserved by a line key")
	// ErrCloudFeatureLocked is a hosted link behind a feature the identity does not hold.
	ErrCloudFeatureLocked = errors.New("cloud entry needs a feature the identity lacks")
)

// FeatureCheck reports whether the identity holds a feature code. It is called only for an entry
// that carries a lock, so reading unlocked entries never works out the feature set.
type FeatureCheck func(code string) (bool, error)

// CloudPrimitiveService keeps the cloud variables, hosted links and credential vault entries that
// terminals read and write.
type CloudPrimitiveService struct {
	db *gorm.DB
}

// NewCloudPrimitiveService builds the service on db, or on the shared database when none is given.
func NewCloudPrimitiveService(db ...*gorm.DB) *CloudPrimitiveService {
	return &CloudPrimitiveService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *CloudPrimitiveService) WithContext(ctx context.Context) *CloudPrimitiveService {
	if ctx == nil {
		return s
	}
	return &CloudPrimitiveService{db: s.db.WithContext(ctx)}
}

// validCloudVarKey reports whether key is a cloud variable name: letters, digits, dot, underscore
// and hyphen, within the configured length. The narrow set keeps names safe to show and to type.
func validCloudVarKey(key string, maxChars int) bool {
	if key == "" || len(key) > maxChars {
		return false
	}
	for i := 0; i < len(key); i++ {
		if !cloudVarKeyByte(key[i]) {
			return false
		}
	}
	return true
}

func cloudVarKeyByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

// FetchVars returns the values in effect for the identity of the keys named. A line key wins over
// a user key of the same name; a line key locked behind a feature the identity lacks is left out,
// and the user key of that name stays hidden too. Unknown and malformed names are simply absent.
func (s *CloudPrimitiveService) FetchVars(appID, endUserID string, keys []string, holds FeatureCheck) (map[string]string, error) {
	limits := config.GetCloudVarLimits()
	if len(keys) > limits.MaxFetchKeys {
		return nil, ErrCloudDataTooLarge
	}
	wanted := make([]string, 0, len(keys))
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		if !seen[key] && validCloudVarKey(key, limits.MaxKeyChars) {
			seen[key] = true
			wanted = append(wanted, key)
		}
	}
	values := make(map[string]string, len(wanted))
	if len(wanted) == 0 {
		return values, nil
	}
	var rows []models.CloudVarEntry
	if err := s.db.Where("app_id = ? AND var_key IN ? AND ((scope = ? AND end_user_id = '') OR (scope = ? AND end_user_id = ?))",
		appID, wanted, models.CloudVarScopeLine, models.CloudVarScopeUser, endUserID).Find(&rows).Error; err != nil {
		return nil, err
	}
	line := make(map[string]models.CloudVarEntry, len(rows))
	user := make(map[string]string, len(rows))
	for _, row := range rows {
		if row.Scope == models.CloudVarScopeLine {
			line[row.Key] = row
		} else {
			user[row.Key] = row.Value
		}
	}
	for _, key := range wanted {
		if row, ok := line[key]; ok {
			if row.RequiredFeat != "" {
				held, err := holds(row.RequiredFeat)
				if err != nil {
					return nil, err
				}
				if !held {
					continue
				}
			}
			values[key] = row.Value
			continue
		}
		if value, ok := user[key]; ok {
			values[key] = value
		}
	}
	return values, nil
}

var cloudVarKeyColumns = []clause.Column{{Name: "app_id"}, {Name: "scope"}, {Name: "end_user_id"}, {Name: "var_key"}}

// lockEndUserInTx locks the identity row for the duration of a transaction so concurrent
// per-identity quota checks serialize on dialects that support row locks.
func lockEndUserInTx(tx *gorm.DB, appID, endUserID string) error {
	var row models.EndUser
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("end_user_id").
		Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}

// StoreVar writes a user key of the identity. A name taken by a line key of the line is refused,
// so the owner's configuration never has a shadow; a new key past the identity's cap is refused,
// while one it holds can always be rewritten.
func (s *CloudPrimitiveService) StoreVar(appID, endUserID, key, value string, now time.Time) error {
	limits := config.GetCloudVarLimits()
	if !validCloudVarKey(key, limits.MaxKeyChars) {
		return ErrCloudKeyInvalid
	}
	if len(value) > limits.MaxUserValueBytes {
		return ErrCloudDataTooLarge
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockEndUserInTx(tx, appID, endUserID); err != nil {
			return err
		}
		var reserved int64
		if err := tx.Model(&models.CloudVarEntry{}).
			Where("app_id = ? AND scope = ? AND end_user_id = '' AND var_key = ?", appID, models.CloudVarScopeLine, key).
			Count(&reserved).Error; err != nil {
			return err
		}
		if reserved > 0 {
			return ErrCloudKeyReserved
		}
		mine := tx.Model(&models.CloudVarEntry{}).Where("app_id = ? AND scope = ? AND end_user_id = ?", appID, models.CloudVarScopeUser, endUserID)
		var existing models.CloudVarEntry
		err := mine.Session(&gorm.Session{}).Select("entry_id").Where("var_key = ?", key).Take(&existing).Error
		if err == nil {
			return tx.Model(&models.CloudVarEntry{}).Where("entry_id = ?", existing.EntryID).
				Updates(map[string]any{"var_value": value, "updated_at": now}).Error
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var held int64
		if err := mine.Session(&gorm.Session{}).Count(&held).Error; err != nil {
			return err
		}
		if held >= int64(limits.MaxUserKeys) {
			return ErrCloudQuotaFull
		}
		row := models.CloudVarEntry{
			EntryID: uuid.NewString(), AppID: appID, Scope: models.CloudVarScopeUser, EndUserID: endUserID,
			Key: key, Value: value, CreatedAt: now, UpdatedAt: now,
		}
		// Two stores of the same new key can race past the lookup; the second one updates.
		return tx.Clauses(clause.OnConflict{Columns: cloudVarKeyColumns, DoUpdates: clause.AssignmentColumns([]string{"var_value", "updated_at"})}).
			Create(&row).Error
	})
}

// DeleteVar removes a user key of the identity. Removing a key that is not there succeeds, so a
// retry answers like the first try.
func (s *CloudPrimitiveService) DeleteVar(appID, endUserID, key string) error {
	return s.db.Where("app_id = ? AND scope = ? AND end_user_id = ? AND var_key = ?", appID, models.CloudVarScopeUser, endUserID, key).
		Delete(&models.CloudVarEntry{}).Error
}

// FetchLink returns the hosted link of key, or an empty string when the line has none. A link
// locked behind a feature the identity lacks answers ErrCloudFeatureLocked, so the client can say
// what is missing instead of "not found".
func (s *CloudPrimitiveService) FetchLink(appID, key string, holds FeatureCheck) (string, error) {
	var row models.LinkHostEntry
	err := s.db.Where("app_id = ? AND link_key = ?", appID, key).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if row.RequiredFeat != "" {
		held, err := holds(row.RequiredFeat)
		if err != nil {
			return "", err
		}
		if !held {
			return "", ErrCloudFeatureLocked
		}
	}
	return row.TargetURL, nil
}

// credHostAAD binds a vault entry's ciphertext to its line, identity and key.
func credHostAAD(appID, endUserID, key string) []byte {
	return []byte("hexlm/cred-host/v1\x00" + appID + "\x00" + endUserID + "\x00" + key)
}

// checkVaultName takes a vault key or field name: not empty, no control characters, within the
// configured length.
func checkVaultName(name string, maxChars int) error {
	if name == "" {
		return ErrCloudKeyInvalid
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return ErrCloudKeyInvalid
		}
	}
	if utf8.RuneCountInString(name) > maxChars {
		return ErrCloudDataTooLarge
	}
	return nil
}

var credHostKeyColumns = []clause.Column{{Name: "app_id"}, {Name: "end_user_id"}, {Name: "cred_key"}}

// StoreCred replaces one entry of the identity's vault as a whole; empty fields remove it. The
// fields are sealed with the storage key before they reach the database, bound to the line, the
// identity and the key.
func (s *CloudPrimitiveService) StoreCred(appID, endUserID, key string, fields map[string]string, now time.Time) error {
	limits := config.GetCredHostLimits()
	if err := checkVaultName(key, limits.MaxNameChars); err != nil {
		return err
	}
	owned := s.db.Where("app_id = ? AND end_user_id = ? AND cred_key = ?", appID, endUserID, key)
	if len(fields) == 0 {
		return owned.Delete(&models.CredHostEntry{}).Error
	}
	if len(fields) > limits.MaxFields {
		return ErrCloudDataTooLarge
	}
	size := 0
	for name, value := range fields {
		if err := checkVaultName(name, limits.MaxNameChars); err != nil {
			return err
		}
		size += len(name) + len(value)
	}
	if size > limits.MaxEntryBytes {
		return ErrCloudDataTooLarge
	}
	plaintext, err := json.Marshal(fields)
	if err != nil {
		return fmt.Errorf("encode vault entry: %w", err)
	}
	sealed, err := kit.SealBound(plaintext, credHostAAD(appID, endUserID, key))
	if err != nil {
		return fmt.Errorf("seal vault entry: %w", err)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockEndUserInTx(tx, appID, endUserID); err != nil {
			return err
		}
		var existing models.CredHostEntry
		err := tx.Select("entry_id").Where("app_id = ? AND end_user_id = ? AND cred_key = ?", appID, endUserID, key).Take(&existing).Error
		if err == nil {
			return tx.Model(&models.CredHostEntry{}).Where("entry_id = ?", existing.EntryID).
				Updates(map[string]any{"fields_cipher": sealed, "updated_at": now}).Error
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var held int64
		if err := tx.Model(&models.CredHostEntry{}).Where("app_id = ? AND end_user_id = ?", appID, endUserID).Count(&held).Error; err != nil {
			return err
		}
		if held >= int64(limits.MaxEntries) {
			return ErrCloudQuotaFull
		}
		row := models.CredHostEntry{
			EntryID: uuid.NewString(), AppID: appID, EndUserID: endUserID, Key: key,
			FieldsCipher: sealed, CreatedAt: now, UpdatedAt: now,
		}
		return tx.Clauses(clause.OnConflict{Columns: credHostKeyColumns, DoUpdates: clause.AssignmentColumns([]string{"fields_cipher", "updated_at"})}).
			Create(&row).Error
	})
}

// FetchCred returns one entry of the identity's vault, or nil when it holds none of that key.
// Lookups always name the identity too: another identity's key answers exactly like a missing one.
func (s *CloudPrimitiveService) FetchCred(appID, endUserID, key string) (map[string]string, error) {
	var row models.CredHostEntry
	err := s.db.Where("app_id = ? AND end_user_id = ? AND cred_key = ?", appID, endUserID, key).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	plaintext, err := kit.OpenBound(row.FieldsCipher, credHostAAD(appID, endUserID, key))
	if err != nil {
		return nil, fmt.Errorf("open vault entry: %w", err)
	}
	var fields map[string]string
	if err := json.Unmarshal(plaintext, &fields); err != nil {
		return nil, fmt.Errorf("decode vault entry: %w", err)
	}
	return fields, nil
}
