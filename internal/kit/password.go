package kit

import (
	"errors"
	"hexlm/config"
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

// GetPasswordMinLength 获取密码最小长度
// ⚠️ 安全提示：密码长度越长，暴力破解难度越大
// 💡 强度对比：6位密码可在数小时内破解，8位密码需要数天，12位密码需要数年
func GetPasswordMinLength() int {
	return config.GetPasswordMinLength()
}

// GetPasswordRequireUpper 获取是否要求包含大写字母
// 🔒 安全提示：混合大小写字母可以显著增加密码空间
func GetPasswordRequireUpper() bool {
	return config.GetPasswordRequireUpper()
}

// GetPasswordRequireLower 获取是否要求包含小写字母
// 🔒 安全提示：混合大小写字母可以显著增加密码空间
func GetPasswordRequireLower() bool {
	return config.GetPasswordRequireLower()
}

// GetPasswordRequireDigit 获取是否要求包含数字
// 🔒 安全提示：数字可以增加密码复杂度
func GetPasswordRequireDigit() bool {
	return config.GetPasswordRequireDigit()
}

// GetPasswordRequireSpecial 获取是否要求包含特殊字符
// 🔒 安全提示：特殊字符可以大幅增加密码空间，但可能降低用户体验
// 💡 用户体验：特殊字符可能导致用户记忆困难，建议根据实际需求调整
func GetPasswordRequireSpecial() bool {
	return config.GetPasswordRequireSpecial()
}
