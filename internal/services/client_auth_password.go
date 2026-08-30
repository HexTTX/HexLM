/******************************************************************************
 *  File: internal/services/client_auth_password.go
 *  Description: Client auth change-password check, update, and logging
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
	"fmt"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func (s *ClientAuthService) CheckChangePassword(input ChangePasswordCheckInput) (*ChangePasswordCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", input.App.AppID, input.Username).First(&user).Error; err != nil {
		return nil, ErrChangePasswordAccountNotFound
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.OldPassword)); err != nil {
		return nil, ErrChangePasswordOldPasswordIncorrect
	}

	var userCheck models.LicenseUser
	if err := s.db.Where("user_id = ?", user.UserID).First(&userCheck).Error; err != nil {
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(userCheck.PasswordHash), []byte(input.OldPassword)); err != nil {
		return nil, ErrChangePasswordOldPasswordIncorrect
	}

	return &ChangePasswordCheckResult{User: &userCheck}, nil
}

// UpdateChangePassword 生成新密码 hash 并更新客户端账号密码。
func (s *ClientAuthService) UpdateChangePassword(input ChangePasswordUpdateInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}

	hashedPassword, err := kit.HashPassword(input.NewPassword)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrChangePasswordHashFailed, err)
	}

	return s.db.Model(input.User).Updates(map[string]interface{}{
		"password_hash": hashedPassword,
	}).Error
}

// CreateChangePasswordLog 写入客户端改密日志。
func (s *ClientAuthService) CreateChangePasswordLog(input ChangePasswordLogInput) error {
	changePasswordLog := models.ChangePasswordLog{
		AppID:         input.AppID,
		Username:      input.Username,
		EmailOrPhone:  input.EmailOrPhone,
		DeviceID:      input.DeviceID,
		DeviceInfo:    input.DeviceInfo,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		ClientVersion: input.ClientVersion,
		Success:       input.Success,
		FailReason:    input.FailReason,
	}

	return s.db.Create(&changePasswordLog).Error
}

// CheckForgetPassword 查询客户端忘密账号。
func (s *ClientAuthService) CheckForgetPassword(input ForgetPasswordCheckInput) (*ForgetPasswordCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", input.App.AppID, input.Username).First(&user).Error; err != nil {
		return nil, ErrForgetPasswordAccountNotFound
	}

	return &ForgetPasswordCheckResult{User: &user}, nil
}

// ValidateForgetPasswordContact 校验客户端忘密邮箱或手机号是否属于当前账号。
func (s *ClientAuthService) ValidateForgetPasswordContact(input ForgetPasswordContactInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}
	if input.EmailOrPhone == "" {
		return ErrForgetPasswordContactNotMatch
	}
	if input.User.Email == input.EmailOrPhone || input.User.Phone == input.EmailOrPhone {
		return nil
	}
	return ErrForgetPasswordContactNotMatch
}

// UpdateForgetPassword 生成新密码 hash 并更新客户端忘密账号密码。
func (s *ClientAuthService) UpdateForgetPassword(input ForgetPasswordUpdateInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}

	hashedPassword, err := kit.HashPassword(input.NewPassword)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrForgetPasswordHashFailed, err)
	}

	return s.db.Model(input.User).Updates(map[string]interface{}{
		"password_hash": hashedPassword,
	}).Error
}

// CreateForgetPasswordLog 写入客户端忘密日志。
func (s *ClientAuthService) CreateForgetPasswordLog(input ForgetPasswordLogInput) error {
	forgetPasswordLog := models.ForgetPasswordLog{
		AppID:         input.AppID,
		Username:      input.Username,
		EmailOrPhone:  input.EmailOrPhone,
		DeviceID:      input.DeviceID,
		DeviceInfo:    input.DeviceInfo,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		ClientVersion: input.ClientVersion,
		Success:       input.Success,
		FailReason:    input.FailReason,
	}

	return s.db.Create(&forgetPasswordLog).Error
}

// CheckResetRequest 完成客户端多步骤密码重置入口的用户查询和门禁检查。
