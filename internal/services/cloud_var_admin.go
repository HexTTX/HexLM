package services

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Console errors of line cloud variables and hosted links.
var (
	ErrCloudVarNotFound    = errors.New("cloud variable not found")
	ErrCloudVarKeyTaken    = errors.New("cloud variable key already exists on the line")
	ErrCloudNoteTooLong    = errors.New("cloud note is too long")
	ErrCloudFeatureUnknown = errors.New("feature code is not used on the line")
)

// CloudNoteMaxChars bounds the note an owner keeps on a line key or a hosted link.
const CloudNoteMaxChars = 100

// checkCloudLock takes a lock and a note the owner set on a line entry. A lock must be a feature
// code the line uses, so a typo cannot lock an entry away from everyone for good.
func (s *CloudPrimitiveService) checkCloudLock(appID, requiredFeat, note string) error {
	if utf8.RuneCountInString(note) > CloudNoteMaxChars {
		return ErrCloudNoteTooLong
	}
	if requiredFeat == "" {
		return nil
	}
	editions, err := NewLinePolicyService(s.db).GetEditions(appID)
	if err != nil {
		return err
	}
	for _, code := range editions.BaseFeatCodes {
		if code == requiredFeat {
			return nil
		}
	}
	for _, edition := range editions.Editions {
		for _, code := range edition.FeatCodes {
			if code == requiredFeat {
				return nil
			}
		}
	}
	return ErrCloudFeatureUnknown
}

// LineVarInput is what the owner fills in for a line key. Key is only read on creation: a key
// cannot be renamed, since terminals read it by name.
type LineVarInput struct {
	Key          string
	Value        string
	RequiredFeat string
	Note         string
}

// LineVars lists the line keys of a line by name. User keys are the identities' own and never
// listed.
func (s *CloudPrimitiveService) LineVars(appID string) ([]models.CloudVarEntry, error) {
	var rows []models.CloudVarEntry
	err := s.db.Where("app_id = ? AND scope = ?", appID, models.CloudVarScopeLine).Order("var_key").Find(&rows).Error
	return rows, err
}

// LineVar loads one line key by its entry ID.
func (s *CloudPrimitiveService) LineVar(entryID string) (*models.CloudVarEntry, error) {
	var row models.CloudVarEntry
	err := s.db.Where("entry_id = ? AND scope = ?", entryID, models.CloudVarScopeLine).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCloudVarNotFound
	}
	return &row, err
}

// UserKeyCount says how many identities of the line stored a user key of that name, which a new
// line key would shadow. Only the count is told; who they are and what they wrote stay theirs.
func (s *CloudPrimitiveService) UserKeyCount(appID, key string) (int64, error) {
	var count int64
	err := s.db.Model(&models.CloudVarEntry{}).Where("app_id = ? AND scope = ? AND var_key = ?", appID, models.CloudVarScopeUser, key).Count(&count).Error
	return count, err
}

// checkLineVar takes the value, the lock and the note of a line key.
func (s *CloudPrimitiveService) checkLineVar(appID string, in *LineVarInput) error {
	in.Note = strings.TrimSpace(in.Note)
	in.RequiredFeat = strings.TrimSpace(in.RequiredFeat)
	if len(in.Value) > config.GetCloudVarLimits().MaxLineValueBytes {
		return ErrCloudDataTooLarge
	}
	return s.checkCloudLock(appID, in.RequiredFeat, in.Note)
}

// CreateLineVar adds a line key. A name already on the line, or one past the line's cap, is
// refused; a user key of the same name stays where it is and is shadowed from now on.
func (s *CloudPrimitiveService) CreateLineVar(appID string, in LineVarInput, now time.Time) (*models.CloudVarEntry, error) {
	limits := config.GetCloudVarLimits()
	if !validCloudVarKey(in.Key, limits.MaxKeyChars) {
		return nil, ErrCloudKeyInvalid
	}
	if err := s.checkLineVar(appID, &in); err != nil {
		return nil, err
	}
	row := models.CloudVarEntry{
		EntryID: uuid.NewString(), AppID: appID, Scope: models.CloudVarScopeLine, Key: in.Key, Value: in.Value,
		RequiredFeat: in.RequiredFeat, Note: in.Note, CreatedAt: now, UpdatedAt: now,
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		line := tx.Model(&models.CloudVarEntry{}).Where("app_id = ? AND scope = ?", appID, models.CloudVarScopeLine)
		var taken int64
		if err := line.Session(&gorm.Session{}).Where("var_key = ?", in.Key).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return ErrCloudVarKeyTaken
		}
		var held int64
		if err := line.Session(&gorm.Session{}).Count(&held).Error; err != nil {
			return err
		}
		if held >= int64(limits.MaxLineKeys) {
			return ErrCloudQuotaFull
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpdateLineVar changes the value, the lock and the note of a line key; the key itself stays.
func (s *CloudPrimitiveService) UpdateLineVar(appID, entryID string, in LineVarInput, now time.Time) (*models.CloudVarEntry, error) {
	if err := s.checkLineVar(appID, &in); err != nil {
		return nil, err
	}
	result := s.db.Model(&models.CloudVarEntry{}).Where("entry_id = ? AND app_id = ? AND scope = ?", entryID, appID, models.CloudVarScopeLine).
		Updates(map[string]any{"var_value": in.Value, "required_feat": in.RequiredFeat, "note": in.Note, "updated_at": now})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrCloudVarNotFound
	}
	return s.LineVar(entryID)
}

// DeleteLineVar removes a line key and returns it, for the audit trail. A user key of the same
// name becomes readable again.
func (s *CloudPrimitiveService) DeleteLineVar(appID, entryID string) (*models.CloudVarEntry, error) {
	row, err := s.LineVar(entryID)
	if err != nil {
		return nil, err
	}
	if row.AppID != appID {
		return nil, ErrCloudVarNotFound
	}
	if err := s.db.Where("entry_id = ?", entryID).Delete(&models.CloudVarEntry{}).Error; err != nil {
		return nil, err
	}
	return row, nil
}
