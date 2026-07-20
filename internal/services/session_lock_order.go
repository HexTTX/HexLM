package services

import (
	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func lockLicenseUsersBeforeSessionMutation(tx *gorm.DB, condition string, args ...interface{}) error {
	if tx == nil {
		return gorm.ErrInvalidData
	}

	var users []models.LicenseUser
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Model(&models.LicenseUser{}).
		Select("user_id").
		Where(condition, args...).
		Order("user_id ASC").
		Find(&users).Error
}
