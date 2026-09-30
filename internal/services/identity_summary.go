package services

import (
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// IdentitySummary is what the console needs to name an identity: its user name when it has one,
// otherwise a masked contact, the serial of its dog or the login method.
type IdentitySummary struct {
	ID          string  `json:"id"`
	Mode        string  `json:"mode"`
	UserName    *string `json:"user_name"`
	EmailMasked string  `json:"email_masked"`
	PhoneMasked string  `json:"phone_masked"`
	DogSerial   *string `json:"dog_serial"`
}

// loadIdentitySummaries names the given identities; an ID with no identity behind it is left out.
func loadIdentitySummaries(db *gorm.DB, ids []string) (map[string]*IdentitySummary, error) {
	summaries := make(map[string]*IdentitySummary, len(ids))
	if len(ids) == 0 {
		return summaries, nil
	}
	var endUsers []models.EndUser
	if err := db.Select("end_user_id", "mode").Where("end_user_id IN ?", ids).Find(&endUsers).Error; err != nil {
		return nil, err
	}
	var credentials []models.Credential
	if err := db.Where("end_user_id IN ?", ids).Find(&credentials).Error; err != nil {
		return nil, err
	}
	credentialByID := make(map[string]models.Credential, len(credentials))
	for _, credential := range credentials {
		credentialByID[credential.EndUserID] = credential
	}
	for _, endUser := range endUsers {
		credential := credentialByID[endUser.EndUserID]
		summaries[endUser.EndUserID] = &IdentitySummary{
			ID: endUser.EndUserID, Mode: endUser.Mode, UserName: credential.UserName,
			EmailMasked: maskedContact(kit.ContactEmail, credential.Email),
			PhoneMasked: maskedContact(kit.ContactPhone, credential.Phone), DogSerial: credential.DogSerial,
		}
	}
	return summaries, nil
}
