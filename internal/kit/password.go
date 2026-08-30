/******************************************************************************
 *  File: internal/kit/password.go
 *  Description: Shared utilities for password, exposing ValidateAccountPassword
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"errors"
	"hexlm/config"
	"regexp"

	"golang.org/x/crypto/bcrypt"
)

// ========== 密码安全配置读取函数 ==========

const AccountPasswordPolicyHint = "8-16 位，需包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字"               // #nosec G101 -- password policy text, not a credential
const AccountPasswordPolicyDescription = "密码需为 8-16 位，且同时包含 ASCII 大写字母、ASCII 小写字母和 ASCII 数字" // #nosec G101 -- password policy text, not a credential

var (
	passwordUpperPattern = regexp.MustCompile(`[A-Z]`)
	passwordLowerPattern = regexp.MustCompile(`[a-z]`)
	passwordDigitPattern = regexp.MustCompile(`[0-9]`)
)

func ValidateAccountPassword(password string) error {
	if len([]rune(password)) < 8 || len([]rune(password)) > 16 {
		return errors.New(AccountPasswordPolicyDescription)
	}
	if !passwordUpperPattern.MatchString(password) {
		return errors.New(AccountPasswordPolicyDescription)
	}
	if !passwordLowerPattern.MatchString(password) {
		return errors.New(AccountPasswordPolicyDescription)
	}
	if !passwordDigitPattern.MatchString(password) {
		return errors.New(AccountPasswordPolicyDescription)
	}
	return nil
}

// HashPassword creates a bcrypt hash using the configured cost for newly
// generated account credentials.
func HashPassword(password string) (string, error) {
	hash, err := GenerateBcryptHash([]byte(password))
	return string(hash), err
}

// GenerateBcryptHash creates a bcrypt hash using the configured cost. The
// encoded result retains its cost so verification remains compatible with old
// hashes after a configuration change.
func GenerateBcryptHash(value []byte) ([]byte, error) {
	return bcrypt.GenerateFromPassword(value, config.GetBcryptCost())
}
