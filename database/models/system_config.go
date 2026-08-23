/******************************************************************************
 *  File: database/models/system_config.go
 *  Description: Data models for system / configuration, providing SystemConfig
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

package models

import (
	"time"
)

// SystemConfig 系统配置
type SystemConfig struct {
	ID        string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	Key       string    `gorm:"uniqueIndex;size:64;not null" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	Category  string    `gorm:"size:32;index" json:"category"`  // email, sms, general
	Encrypted bool      `gorm:"default:false" json:"encrypted"` // 是否加密存储
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName 指定表名
func (SystemConfig) TableName() string {
	return "system_configs"
}

// 配置键常量 - 邮箱
const (
	ConfigEmailSMTPHost = "email_smtp_host"
	ConfigEmailSMTPPort = "email_smtp_port"
	ConfigEmailUsername = "email_username"
	ConfigEmailPassword = "email_password"
	ConfigEmailFromName = "email_from_name"
	ConfigEmailEnabled  = "email_enabled"
)

// 配置键常量 - 短信
const (
	ConfigSMSProvider    = "sms_provider" // aliyun, tencent, juhe
	ConfigSMSAccessKey   = "sms_access_key"
	ConfigSMSSecretKey   = "sms_secret_key" // #nosec G101 -- system configuration key name, not a credential value
	ConfigSMSSignName    = "sms_sign_name"
	ConfigSMSTemplateID  = "sms_template_id"
	ConfigSMSAppID       = "sms_app_id"
	ConfigSMSRegion      = "sms_region"
	ConfigSMSEndpoint    = "sms_endpoint"
	ConfigSMSTemplateVar = "sms_template_var"
	ConfigSMSEnabled     = "sms_enabled"
)

// SystemConfigEncryptedValuePrefix 标识可由系统运行时解密的版本化配置密文。
const SystemConfigEncryptedValuePrefix = "enc:v1:"

// IsSensitiveSystemConfigKey reports whether a system configuration key stores
// a credential that must not be persisted or supplied at runtime in plaintext.
func IsSensitiveSystemConfigKey(key string) bool {
	switch key {
	case ConfigEmailPassword, ConfigSMSAccessKey, ConfigSMSSecretKey:
		return true
	default:
		return false
	}
}

// 配置键常量 - 安全中心
const (
	ConfigChallengeScenes                     = "challenge_scenes"
	ConfigLoginCaptchaEnabled                 = "login_captcha_enabled"
	ConfigLoginCaptchaComplexity              = "login_captcha_complexity"
	ConfigLoginCaptchaLockEnabled             = "login_captcha_lock_enabled"
	ConfigLoginCaptchaLockUserIPWindowSeconds = "login_captcha_lock_userip_window_seconds" // #nosec G101 -- rate-limit configuration key name
	ConfigLoginCaptchaLockUserIPMaxFails      = "login_captcha_lock_userip_max_fails"
	ConfigLoginCaptchaLockUserIPLockSeconds   = "login_captcha_lock_userip_lock_seconds"
	ConfigLoginCaptchaLockIPWindowSeconds     = "login_captcha_lock_ip_window_seconds" // #nosec G101 -- rate-limit configuration key name
	ConfigLoginCaptchaLockIPMaxFails          = "login_captcha_lock_ip_max_fails"
	ConfigLoginCaptchaLockIPLockSeconds       = "login_captcha_lock_ip_lock_seconds"
	ConfigRegistrationIPDailyLimit            = "registration_ip_daily_limit"
)

// SMS 服务商
const (
	SMSProviderAliyun  = "aliyun"
	SMSProviderTencent = "tencent"
	SMSProviderJuhe    = "juhe"
)
