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

type challengeTarget struct {
	Method string
	Target string
}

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

// hasChallengeChannel reports whether an owner has an enabled email or SMS sending service.
func hasChallengeChannel(ownerID string) bool {
	return ownerChannelEnabled(ownerID, models.SenderChannelEmail) || ownerChannelEnabled(ownerID, models.SenderChannelSMS)
}

func pickChallengeTarget(ownerID, email, phone string) string {
	target, err := resolveChallengeTarget(ownerID, "", email, phone)
	if err != nil {
		return ""
	}
	return target.Target
}

func challengeTargetAvailable(ownerID, email, phone string) bool {
	if _, err := resolveChallengeTarget(ownerID, "email", email, phone); err == nil {
		return true
	}
	if _, err := resolveChallengeTarget(ownerID, "sms", email, phone); err == nil {
		return true
	}
	return false
}

// resolveChallengeTarget picks where to send a code; a channel counts only when the app's owner
// has an enabled sending service on it.
func resolveChallengeTarget(ownerID, method, email, phone string) (challengeTarget, error) {
	method = strings.ToLower(strings.TrimSpace(method))
	email = strings.TrimSpace(email)
	phone = strings.TrimSpace(phone)
	if method == "" {
		switch {
		case email != "" && phone == "":
			method = "email"
		case phone != "" && email == "":
			method = "sms"
		default:
			return challengeTarget{}, &ValidationError{Field: "verification_method", Message: "同时配置邮箱和手机号时必须明确验证方式"}
		}
	}

	switch method {
	case "email":
		if email == "" || !ownerChannelEnabled(ownerID, models.SenderChannelEmail) {
			return challengeTarget{}, &ValidationError{Field: "verification_method", Message: "邮箱验证不可用"}
		}
		return challengeTarget{Method: method, Target: email}, nil
	case "sms":
		if phone == "" || !ownerChannelEnabled(ownerID, models.SenderChannelSMS) {
			return challengeTarget{}, &ValidationError{Field: "verification_method", Message: "短信验证不可用"}
		}
		return challengeTarget{Method: method, Target: phone}, nil
	default:
		return challengeTarget{}, &ValidationError{Field: "verification_method", Message: "验证方式必须为 email 或 sms"}
	}
}

func ternaryEmail(value string) string {
	value = strings.TrimSpace(value)
	if strings.Contains(value, "@") {
		return value
	}
	return ""
}

func ternaryPhone(value string) string {
	value = strings.TrimSpace(value)
	if value != "" && !strings.Contains(value, "@") {
		return value
	}
	return ""
}

func verifyAppChallengeForScene(app *models.App, scene, email, phone, code string, methods ...string) error {
	if !appChallengeSceneEnabled(app, scene) {
		return nil
	}
	return verifyChallengeCode(app.UserID, app.AppID, scene, email, phone, code, methods...)
}

func verifyChallengeCode(ownerID, appID, scene, email, phone, code string, methods ...string) error {
	input, err := prepareChallengeCodeConsumption(ownerID, appID, scene, email, phone, code, methods...)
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

func prepareAppChallengeForScene(app *models.App, scene, email, phone, code string, methods ...string) (*services.ConsumeVerificationCodeInput, error) {
	if !appChallengeSceneEnabled(app, scene) {
		return nil, nil
	}
	return prepareChallengeCodeConsumption(app.UserID, app.AppID, scene, email, phone, code, methods...)
}

func prepareChallengeCodeConsumption(ownerID, appID, scene, email, phone, code string, methods ...string) (*services.ConsumeVerificationCodeInput, error) {
	if code == "" {
		return nil, &ValidationError{Field: "verification_code", Message: "当前场景需要验证码"}
	}

	method := ""
	if len(methods) > 0 {
		method = methods[0]
	}
	target, err := resolveChallengeTarget(ownerID, method, email, phone)
	if err != nil {
		return nil, err
	}
	return &services.ConsumeVerificationCodeInput{AppID: appID, CodeType: scene, Target: target.Target, Code: code}, nil
}
