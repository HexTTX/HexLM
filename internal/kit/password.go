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
	"crypto/rand"
	"errors"
	"hexlm/config"
	"math/big"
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

// Generated passwords leave out characters that read alike (0/O, 1/l/I).
const (
	generatedPasswordLength = 12
	generatedPasswordUpper  = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	generatedPasswordLower  = "abcdefghijkmnpqrstuvwxyz"
	generatedPasswordDigits = "23456789"
)

// GenerateAccountPassword returns a random password that meets the account password policy, for
// a password the server hands out once, such as one reset or created through MCP.
func GenerateAccountPassword() (string, error) {
	all := generatedPasswordUpper + generatedPasswordLower + generatedPasswordDigits
	password := make([]byte, generatedPasswordLength)
	// One character of each required class, the rest from all of them, then shuffled.
	for i, set := range []string{generatedPasswordUpper, generatedPasswordLower, generatedPasswordDigits} {
		c, err := randomChar(set)
		if err != nil {
			return "", err
		}
		password[i] = c
	}
	for i := 3; i < generatedPasswordLength; i++ {
		c, err := randomChar(all)
		if err != nil {
			return "", err
		}
		password[i] = c
	}
	for i := len(password) - 1; i > 0; i-- {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		password[i], password[j.Int64()] = password[j.Int64()], password[i]
	}
	return string(password), nil
}

func randomChar(set string) (byte, error) {
	index, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
	if err != nil {
		return 0, err
	}
	return set[index.Int64()], nil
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
