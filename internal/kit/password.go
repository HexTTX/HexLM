package kit

import (
	"errors"
	"regexp"
)

// ========== 密码安全配置读取函数 ==========

const AccountPasswordPolicyHint = "8-16 位，需包含大写字母、小写字母和数字"               // #nosec G101 -- password policy text, not a credential
const AccountPasswordPolicyDescription = "密码需为 8-16 位，且同时包含大写字母、小写字母和数字" // #nosec G101 -- password policy text, not a credential

func ValidateAccountPassword(password string) error {
	if len([]rune(password)) < 8 || len([]rune(password)) > 16 {
		return errors.New(AccountPasswordPolicyDescription)
	}
	if !regexp.MustCompile(`[A-Z]`).MatchString(password) {
		return errors.New(AccountPasswordPolicyDescription)
	}
	if !regexp.MustCompile(`[a-z]`).MatchString(password) {
		return errors.New(AccountPasswordPolicyDescription)
	}
	if !regexp.MustCompile(`[0-9]`).MatchString(password) {
		return errors.New(AccountPasswordPolicyDescription)
	}
	return nil
}
