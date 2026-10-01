package services

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Console errors of hosted links.
var (
	ErrLinkNotFound   = errors.New("hosted link not found")
	ErrLinkKeyTaken   = errors.New("hosted link key already exists on the line")
	ErrLinkURLInvalid = errors.New("hosted link is not a complete http or https address")
)

// LinkInput is what the owner fills in for a hosted link. Key is only read on creation: terminals
// fetch a link by its key, so the key never changes.
type LinkInput struct {
	Key          string
	TargetURL    string
	RequiredFeat string
	Note         string
}

// validLinkURL takes complete http and https addresses only. Anything a client would run rather
// than fetch, such as javascript: or data:, is refused; the server never visits the address.
func validLinkURL(raw string, maxChars int) bool {
	if raw == "" || utf8.RuneCountInString(raw) > maxChars {
		return false
	}
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func (s *CloudPrimitiveService) checkLink(appID string, in *LinkInput) error {
	in.TargetURL = strings.TrimSpace(in.TargetURL)
	in.RequiredFeat = strings.TrimSpace(in.RequiredFeat)
	in.Note = strings.TrimSpace(in.Note)
	if !validLinkURL(in.TargetURL, config.GetLinkHostLimits().MaxURLChars) {
		return ErrLinkURLInvalid
	}
	return s.checkCloudLock(appID, in.RequiredFeat, in.Note)
}

// Links lists the hosted links of a line by key.
func (s *CloudPrimitiveService) Links(appID string) ([]models.LinkHostEntry, error) {
	var rows []models.LinkHostEntry
	err := s.db.Where("app_id = ?", appID).Order("link_key").Find(&rows).Error
	return rows, err
}

// Link loads one hosted link by its entry ID.
func (s *CloudPrimitiveService) Link(entryID string) (*models.LinkHostEntry, error) {
	var row models.LinkHostEntry
	err := s.db.Where("entry_id = ?", entryID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrLinkNotFound
	}
	return &row, err
}

// CreateLink adds a hosted link; a key already on the line, or one past the line's cap, is refused.
func (s *CloudPrimitiveService) CreateLink(appID string, in LinkInput, now time.Time) (*models.LinkHostEntry, error) {
	if !validCloudVarKey(in.Key, config.GetCloudVarLimits().MaxKeyChars) {
		return nil, ErrCloudKeyInvalid
	}
	if err := s.checkLink(appID, &in); err != nil {
		return nil, err
	}
	row := models.LinkHostEntry{
		EntryID: uuid.NewString(), AppID: appID, Key: in.Key, TargetURL: in.TargetURL,
		RequiredFeat: in.RequiredFeat, Note: in.Note, CreatedAt: now, UpdatedAt: now,
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		line := tx.Model(&models.LinkHostEntry{}).Where("app_id = ?", appID)
		var taken int64
		if err := line.Session(&gorm.Session{}).Where("link_key = ?", in.Key).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return ErrLinkKeyTaken
		}
		var held int64
		if err := line.Session(&gorm.Session{}).Count(&held).Error; err != nil {
			return err
		}
		if held >= int64(config.GetLinkHostLimits().MaxEntries) {
			return ErrCloudQuotaFull
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpdateLink changes the address, the lock and the note of a hosted link; the key itself stays.
func (s *CloudPrimitiveService) UpdateLink(appID, entryID string, in LinkInput, now time.Time) (*models.LinkHostEntry, error) {
	if err := s.checkLink(appID, &in); err != nil {
		return nil, err
	}
	result := s.db.Model(&models.LinkHostEntry{}).Where("entry_id = ? AND app_id = ?", entryID, appID).
		Updates(map[string]any{"target_url": in.TargetURL, "required_feat": in.RequiredFeat, "note": in.Note, "updated_at": now})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrLinkNotFound
	}
	return s.Link(entryID)
}

// DeleteLink removes a hosted link and returns it, for the audit trail.
func (s *CloudPrimitiveService) DeleteLink(appID, entryID string) (*models.LinkHostEntry, error) {
	row, err := s.Link(entryID)
	if err != nil {
		return nil, err
	}
	if row.AppID != appID {
		return nil, ErrLinkNotFound
	}
	if err := s.db.Where("entry_id = ?", entryID).Delete(&models.LinkHostEntry{}).Error; err != nil {
		return nil, err
	}
	return row, nil
}
