package api

import (
	"hexmlm/database/models"
	"strings"
)

func getChallengeScenes() []string {
	raw := GetConfigValue(models.ConfigChallengeScenes)
	if raw == "" {
		return []string{"register"}
	}
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func challengeSceneEnabled(scene string) bool {
	for _, item := range getChallengeScenes() {
		if item == scene {
			return true
		}
	}
	return false
}

func appChallengeSceneEnabled(app *models.App, scene string) bool {
	if app == nil {
		return false
	}
	for _, item := range splitConfigList(app.CaptchaScenes) {
		if item == scene {
			return true
		}
	}
	return false
}

func hasChallengeChannel() bool {
	return GetConfigValue(models.ConfigEmailEnabled) == "true" || GetConfigValue(models.ConfigSMSEnabled) == "true"
}

func pickChallengeTarget(email, phone string) string {
	if email != "" && GetConfigValue(models.ConfigEmailEnabled) == "true" {
		return email
	}
	if phone != "" && GetConfigValue(models.ConfigSMSEnabled) == "true" {
		return phone
	}
	return ""
}

func ternaryEmail(value string) string {
	if strings.Contains(value, "@") {
		return value
	}
	return ""
}

func ternaryPhone(value string) string {
	if value != "" && !strings.Contains(value, "@") {
		return value
	}
	return ""
}

func verifyChallengeForScene(appID, scene, email, phone, code string) error {
	if !challengeSceneEnabled(scene) {
		return nil
	}
	return verifyChallengeCode(appID, scene, email, phone, code)
}

func verifyAppChallengeForScene(app *models.App, scene, email, phone, code string) error {
	if !appChallengeSceneEnabled(app, scene) {
		return nil
	}
	return verifyChallengeCode(app.AppID, scene, email, phone, code)
}

func verifyChallengeCode(appID, scene, email, phone, code string) error {
	if code == "" {
		return &ValidationError{Field: "verification_code", Message: "当前场景需要验证码"}
	}

	target := pickChallengeTarget(email, phone)
	if target == "" {
		return &ValidationError{Field: "verification_code", Message: "当前场景已启用验证码，但未配置可用的邮箱或短信验证"}
	}

	valid, err := VerifyVerificationCode(appID, scene, target, code)
	if err != nil || !valid {
		if err != nil {
			return &ValidationError{Field: "verification_code", Message: err.Error()}
		}
		return &ValidationError{Field: "verification_code", Message: "验证码错误或已过期"}
	}
	return nil
}
