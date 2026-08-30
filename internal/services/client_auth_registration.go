/******************************************************************************
 *  File: internal/services/client_auth_registration.go
 *  Description: Client auth license user registration with validation and duplicate handling
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"errors"
	"fmt"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *ClientAuthService) RegisterLicenseUser(input RegisterLicenseUserInput) (*RegisterLicenseUserResult, error) {
	if err := s.validateRegisterLicenseUser(input); err != nil {
		return nil, err
	}

	hashedPassword, err := kit.HashPassword(input.Password)
	if err != nil {
		return nil, err
	}

	user := newRegisteredLicenseUser(input, hashedPassword)
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return registerLicenseUserInTransaction(tx, input, &user)
	}); err != nil {
		if isRegisterDuplicateError(err) {
			return nil, s.registerDuplicateIdentityError(input)
		}
		return nil, err
	}

	return &RegisterLicenseUserResult{User: &user}, nil
}

func (s *ClientAuthService) validateRegisterLicenseUser(input RegisterLicenseUserInput) error {
	if input.App == nil {
		return gorm.ErrInvalidData
	}
	return s.CheckRegisterIdentityAvailable(input)
}

func newRegisteredLicenseUser(input RegisterLicenseUserInput, passwordHash string) models.LicenseUser {
	user := models.LicenseUser{
		AppID:        input.App.AppID,
		Username:     input.Username,
		PasswordHash: passwordHash,
		Email:        input.Email,
		Phone:        input.Phone,
		Status:       models.UserStatusActive,
	}
	if input.App.BindDevice && input.DeviceID != "" {
		user.DeviceID = input.DeviceID
		user.UnbindQuota = input.App.DefaultUnbindQuota
	}
	if input.App.AllowTrial && input.App.TrialTime > 0 {
		user.BalanceTime = input.App.TrialTime
		user.TrialUsed = true
	}
	if input.App.AllowTrial && input.App.TrialPoints > 0 {
		user.BalancePoints = input.App.TrialPoints
	}
	return user
}

func registerLicenseUserInTransaction(tx *gorm.DB, input RegisterLicenseUserInput, user *models.LicenseUser) error {
	if err := enforceRegistrationTrialLimit(tx, input); err != nil {
		return err
	}
	if err := tx.Create(user).Error; err != nil {
		return err
	}
	return createRegistrationTrialRecord(tx, input, user)
}

func registrationRequiresTrialRecord(input RegisterLicenseUserInput) bool {
	return input.App.AllowTrial && input.App.TrialLimitEnabled && input.TrialIP != ""
}

func enforceRegistrationTrialLimit(tx *gorm.DB, input RegisterLicenseUserInput) error {
	if !registrationRequiresTrialRecord(input) {
		return nil
	}
	quotaApp, err := lockRegistrationTrialQuotaApp(tx, input.App)
	if err != nil {
		return err
	}
	allowed, limitErr := checkTrialLimitWithDB(tx, quotaApp, input.DeviceID, input.TrialIP)
	if !allowed {
		if limitErr != nil {
			return fmt.Errorf("%w: %v", ErrTrialLimitReached, limitErr)
		}
		return ErrTrialLimitReached
	}
	return limitErr
}

func lockRegistrationTrialQuotaApp(tx *gorm.DB, app *models.App) (*models.App, error) {
	quotaApp := &models.App{}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("app_id = ?", app.AppID).First(quotaApp).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		return app, nil
	}
	return quotaApp, nil
}

func createRegistrationTrialRecord(tx *gorm.DB, input RegisterLicenseUserInput, user *models.LicenseUser) error {
	if !registrationRequiresTrialRecord(input) {
		return nil
	}
	if err := tx.Create(&models.TrialRecord{
		AppID: input.App.AppID, DeviceID: input.DeviceID, IP: input.TrialIP,
		Username: user.Username, Email: input.Email, Phone: input.Phone,
	}).Error; err != nil {
		return fmt.Errorf("%w: %v", ErrTrialRecordCreate, err)
	}
	return nil
}

func (s *ClientAuthService) registerDuplicateIdentityError(input RegisterLicenseUserInput) error {
	duplicate, _ := findRegisterDuplicateIdentity(s.db, input, true)
	if duplicate != nil {
		return duplicate
	}
	return ErrRegisterUsernameExists
}

func isRegisterDuplicateError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "idx_license_user_app_username_unique") ||
		strings.Contains(errText, "license_users.app_id, license_users.username") ||
		strings.Contains(errText, "unique constraint failed") ||
		strings.Contains(errText, "duplicate") ||
		strings.Contains(errText, "duplicated")
}

// CheckRegisterIdentityAvailable 检查客户端注册身份字段是否可用。
func (s *ClientAuthService) CheckRegisterIdentityAvailable(input RegisterLicenseUserInput) error {
	if input.App == nil {
		return gorm.ErrInvalidData
	}
	duplicate, err := findRegisterDuplicateIdentity(s.db, input, false)
	if err != nil {
		return err
	}
	return duplicate
}

const (
	registerUsernameIdentityPredicate = "app_id = ? AND username = ?"
	registerEmailIdentityPredicate    = "app_id = ? AND email = ?"
	registerPhoneIdentityPredicate    = "app_id = ? AND phone = ?"
)

type registerIdentityField struct {
	predicate      string
	value          string
	duplicateError error
}

func registerIdentityFields(input RegisterLicenseUserInput) []registerIdentityField {
	fields := []registerIdentityField{{
		predicate:      registerUsernameIdentityPredicate,
		value:          input.Username,
		duplicateError: ErrRegisterUsernameExists,
	}}
	if input.Email != "" {
		fields = append(fields, registerIdentityField{
			predicate:      registerEmailIdentityPredicate,
			value:          input.Email,
			duplicateError: ErrRegisterEmailExists,
		})
	}
	if input.Phone != "" {
		fields = append(fields, registerIdentityField{
			predicate:      registerPhoneIdentityPredicate,
			value:          input.Phone,
			duplicateError: ErrRegisterPhoneExists,
		})
	}
	return fields
}

func findRegisterDuplicateIdentity(db *gorm.DB, input RegisterLicenseUserInput, ignoreQueryErrors bool) (error, error) {
	for _, field := range registerIdentityFields(input) {
		var count int64
		if err := db.Model(&models.LicenseUser{}).
			Where(field.predicate, input.App.AppID, field.value).
			Count(&count).Error; err != nil {
			if ignoreQueryErrors {
				continue
			}
			return nil, err
		}
		if count > 0 {
			return field.duplicateError, nil
		}
	}
	return nil, nil
}

// PrepareCardLogin 解析卡密登录中的卡密和用户，不执行充值、绑定和登录元数据写入。
