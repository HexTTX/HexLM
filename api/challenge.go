/******************************************************************************
 *  File: api/challenge.go
 *  Description: HTTP API handlers for challenge, with helper functions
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
	"hexlm/database/models"
	"hexlm/internal/services"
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
	if len(result) == 0 {
		return []string{"register"}
	}
	return result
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

func verifyAppChallengeForScene(app *models.App, scene, email, phone, code string) error {
	if !appChallengeSceneEnabled(app, scene) {
		return nil
	}
	return verifyChallengeCode(app.AppID, scene, email, phone, code)
}

func verifyChallengeCode(appID, scene, email, phone, code string) error {
	input, err := prepareChallengeCodeConsumption(appID, scene, email, phone, code)
	if err != nil {
		return err
	}
	valid, err := VerifyVerificationCode(input.AppID, input.CodeType, input.Target, input.Code)
	if err != nil || !valid {
		if err != nil {
			return &ValidationError{Field: "verification_code", Message: err.Error()}
		}
		return &ValidationError{Field: "verification_code", Message: "验证码错误或已过期"}
	}
	return nil
}

func prepareAppChallengeForScene(app *models.App, scene, email, phone, code string) (*services.ConsumeVerificationCodeInput, error) {
	if !appChallengeSceneEnabled(app, scene) {
		return nil, nil
	}
	return prepareChallengeCodeConsumption(app.AppID, scene, email, phone, code)
}

func prepareChallengeCodeConsumption(appID, scene, email, phone, code string) (*services.ConsumeVerificationCodeInput, error) {
	if code == "" {
		return nil, &ValidationError{Field: "verification_code", Message: "当前场景需要验证码"}
	}

	target := pickChallengeTarget(email, phone)
	if target == "" {
		return nil, &ValidationError{Field: "verification_code", Message: "当前场景已启用验证码，但未配置可用的邮箱或短信验证"}
	}
	return &services.ConsumeVerificationCodeInput{AppID: appID, CodeType: scene, Target: target, Code: code}, nil
}
