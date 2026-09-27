/******************************************************************************
 *  File: api/security_center.go
 *  Description: HTTP API handlers for security center, providing SecurityCenterStatus and related types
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

package api

import (
	"fmt"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type SecurityCenterStatus struct {
	JWT struct {
		Version            int    `json:"version"`
		SecretPreview      string `json:"secret_preview"`
		AccessTokenExpire  int    `json:"access_token_expire"`
		RefreshTokenExpire int    `json:"refresh_token_expire"`
	} `json:"jwt"`
	Captcha struct {
		Enabled                  bool   `json:"enabled"`
		Complexity               string `json:"complexity"`
		LockEnabled              bool   `json:"lock_enabled"`
		UserIPWindow             int    `json:"userip_window_seconds"`
		UserIPMaxFails           int    `json:"userip_max_fails"`
		UserIPLock               int    `json:"userip_lock_seconds"`
		IPWindow                 int    `json:"ip_window_seconds"`
		IPMaxFails               int    `json:"ip_max_fails"`
		IPLock                   int    `json:"ip_lock_seconds"`
		RegistrationIPDailyLimit int    `json:"registration_ip_daily_limit"`
	} `json:"captcha"`
	Challenges struct {
		EmailEnabled bool     `json:"email_enabled"`
		SMSEnabled   bool     `json:"sms_enabled"`
		Scenes       []string `json:"scenes"`
	} `json:"challenges"`
}

type JWTActionRequest struct {
	Action string `json:"action" binding:"required,oneof=rotate invalidate"`
}

type AppKeyReencryptionRequest struct {
	DryRun  bool `json:"dry_run"`
	Confirm bool `json:"confirm"`
}

type UpdateSecurityCenterRequest struct {
	Scenes                   *[]string `json:"scenes"`
	CaptchaEnabled           *bool     `json:"captcha_enabled"`
	CaptchaComplexity        *string   `json:"captcha_complexity"`
	CaptchaLockEnabled       *bool     `json:"captcha_lock_enabled"`
	CaptchaLockUserIPWindow  *int      `json:"captcha_lock_userip_window_seconds"`
	CaptchaLockUserIPFails   *int      `json:"captcha_lock_userip_max_fails"`
	CaptchaLockUserIPTTL     *int      `json:"captcha_lock_userip_lock_seconds"`
	CaptchaLockIPWindow      *int      `json:"captcha_lock_ip_window_seconds"`
	CaptchaLockIPFails       *int      `json:"captcha_lock_ip_max_fails"`
	CaptchaLockIPTTL         *int      `json:"captcha_lock_ip_lock_seconds"`
	RegistrationIPDailyLimit *int      `json:"registration_ip_daily_limit"`
}

// Challenge scenes need a way to send codes: the admin saving them must have an enabled sending
// service of their own.
func validateSecurityCenterRequest(ownerID string, req UpdateSecurityCenterRequest) string {
	if req.Scenes != nil && len(*req.Scenes) > 0 && !hasChallengeChannel(ownerID) {
		return "请先在系统设置的发信通道中启用一套邮件或短信通道，再开启验证场景"
	}
	if req.CaptchaComplexity != nil {
		complexity := strings.TrimSpace(strings.ToLower(*req.CaptchaComplexity))
		if complexity != "low" && complexity != "medium" && complexity != "high" {
			return "验证码复杂度仅支持 low、medium、high"
		}
	}
	intFields := []struct {
		value *int
		name  string
	}{
		{req.CaptchaLockUserIPWindow, "用户名+IP 失败窗口"},
		{req.CaptchaLockUserIPFails, "用户名+IP 最大失败次数"},
		{req.CaptchaLockUserIPTTL, "用户名+IP 锁定时长"},
		{req.CaptchaLockIPWindow, "IP 失败窗口"},
		{req.CaptchaLockIPFails, "IP 最大失败次数"},
		{req.CaptchaLockIPTTL, "IP 锁定时长"},
	}
	for _, field := range intFields {
		if field.value != nil && *field.value <= 0 {
			return field.name + "必须大于 0"
		}
	}
	if req.RegistrationIPDailyLimit != nil && *req.RegistrationIPDailyLimit < 0 {
		return "每日成功注册上限不能小于 0"
	}
	return ""
}

func buildSecurityCenterConfigInputs(req UpdateSecurityCenterRequest) []services.SecurityCenterConfigInput {
	inputs := make([]services.SecurityCenterConfigInput, 0, 11)
	if req.Scenes != nil {
		inputs = append(inputs, services.SecurityCenterConfigInput{Key: models.ConfigChallengeScenes, Value: strings.Join(*req.Scenes, ",")})
	}
	if req.CaptchaEnabled != nil {
		inputs = append(inputs, services.SecurityCenterConfigInput{Key: models.ConfigLoginCaptchaEnabled, Value: fmt.Sprintf("%t", *req.CaptchaEnabled)})
	}
	if req.CaptchaComplexity != nil {
		inputs = append(inputs, services.SecurityCenterConfigInput{Key: models.ConfigLoginCaptchaComplexity, Value: strings.TrimSpace(strings.ToLower(*req.CaptchaComplexity))})
	}
	if req.CaptchaLockEnabled != nil {
		inputs = append(inputs, services.SecurityCenterConfigInput{Key: models.ConfigLoginCaptchaLockEnabled, Value: fmt.Sprintf("%t", *req.CaptchaLockEnabled)})
	}
	intConfigs := []struct {
		value *int
		key   string
	}{
		{req.CaptchaLockUserIPWindow, models.ConfigLoginCaptchaLockUserIPWindowSeconds},
		{req.CaptchaLockUserIPFails, models.ConfigLoginCaptchaLockUserIPMaxFails},
		{req.CaptchaLockUserIPTTL, models.ConfigLoginCaptchaLockUserIPLockSeconds},
		{req.CaptchaLockIPWindow, models.ConfigLoginCaptchaLockIPWindowSeconds},
		{req.CaptchaLockIPFails, models.ConfigLoginCaptchaLockIPMaxFails},
		{req.CaptchaLockIPTTL, models.ConfigLoginCaptchaLockIPLockSeconds},
	}
	for _, item := range intConfigs {
		if item.value != nil {
			inputs = append(inputs, services.SecurityCenterConfigInput{Key: item.key, Value: strconv.Itoa(*item.value)})
		}
	}
	if req.RegistrationIPDailyLimit != nil {
		inputs = append(inputs, services.SecurityCenterConfigInput{Key: models.ConfigRegistrationIPDailyLimit, Value: strconv.Itoa(*req.RegistrationIPDailyLimit)})
	}
	return inputs
}

func GetSecurityCenterStatus(c *gin.Context) {
	userID, _ := getUserID(c)

	var status SecurityCenterStatus
	status.JWT.Version = config.GetJWTVersion()
	status.JWT.SecretPreview = kit.RedactString(config.GetJWTSecret())
	status.JWT.AccessTokenExpire = int(config.GetJWTAccessTokenExpire().Seconds())
	status.JWT.RefreshTokenExpire = int(config.GetJWTRefreshTokenExpire().Seconds())
	status.Captcha.Enabled = isLoginCaptchaEnabled()
	status.Captcha.Complexity = getLoginCaptchaComplexity()
	status.Captcha.LockEnabled = getBoolConfigValue(models.ConfigLoginCaptchaLockEnabled, defaultLoginCaptchaLockEnabled)
	status.Captcha.UserIPWindow = getIntConfigValue(models.ConfigLoginCaptchaLockUserIPWindowSeconds, defaultLoginCaptchaLockUserIPWindow)
	status.Captcha.UserIPMaxFails = getIntConfigValue(models.ConfigLoginCaptchaLockUserIPMaxFails, defaultLoginCaptchaLockUserIPMaxFails)
	status.Captcha.UserIPLock = getIntConfigValue(models.ConfigLoginCaptchaLockUserIPLockSeconds, defaultLoginCaptchaLockUserIPSeconds)
	status.Captcha.IPWindow = getIntConfigValue(models.ConfigLoginCaptchaLockIPWindowSeconds, defaultLoginCaptchaLockIPWindow)
	status.Captcha.IPMaxFails = getIntConfigValue(models.ConfigLoginCaptchaLockIPMaxFails, defaultLoginCaptchaLockIPMaxFails)
	status.Captcha.IPLock = getIntConfigValue(models.ConfigLoginCaptchaLockIPLockSeconds, defaultLoginCaptchaLockIPSeconds)
	status.Captcha.RegistrationIPDailyLimit = getIntConfigValue(models.ConfigRegistrationIPDailyLimit, 0)
	status.Challenges.EmailEnabled = ownerChannelEnabled(userID, models.SenderChannelEmail)
	status.Challenges.SMSEnabled = ownerChannelEnabled(userID, models.SenderChannelSMS)
	status.Challenges.Scenes = getChallengeScenes()

	c.JSON(http.StatusOK, status)
}

func UpdateSecurityCenter(c *gin.Context) {
	var req UpdateSecurityCenterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	userID, _ := getUserID(c)
	if validationMessage := validateSecurityCenterRequest(userID, req); validationMessage != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": validationMessage})
		return
	}

	configInputs := buildSecurityCenterConfigInputs(req)

	if err := serviceProvider().SecurityCenter().SaveConfigs(configInputs, time.Now()); err != nil {
		kit.Logger.Error("保存安全中心配置失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存安全中心配置失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "security_center",
		Action:   "update_config",
		TargetID: "security",
		Detail:   "更新安全中心配置",
	})

	c.JSON(http.StatusOK, gin.H{"message": "安全中心配置已保存"})
}

func ExecuteJWTAction(c *gin.Context) {
	var req JWTActionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	userID, _ := getUserID(c)
	var version int
	var err error

	switch req.Action {
	case "rotate":
		_, version, err = config.RotateJWTSecret()
		if err == nil {
			err = kit.ValidateSecretKey()
		}
	case "invalidate":
		version, err = config.InvalidateJWTs()
		if err == nil {
			err = kit.ValidateSecretKey()
		}
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("JWT 操作失败: %v", err)})
		return
	}

	_ = serviceProvider().SecurityCenter().CreateJWTActionLog(services.JWTActionLogInput{
		UserID:    userID,
		Action:    req.Action,
		Version:   version,
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "操作成功", "version": version})
}

func ExecuteAppKeyReencryption(c *gin.Context) {
	var req AppKeyReencryptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if !req.DryRun && !req.Confirm {
		c.JSON(http.StatusBadRequest, gin.H{"error": "执行应用密钥重加密前必须先确认"})
		return
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().SecurityCenter().ReencryptAppKeys(services.AppKeyReencryptionRequest{
		DryRun:    req.DryRun,
		Confirm:   req.Confirm,
		UserID:    userID,
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	})
	if err != nil {
		kit.Logger.Error("应用密钥重加密失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("应用密钥重加密失败: %v", err)})
		return
	}

	c.JSON(http.StatusOK, result)
}
