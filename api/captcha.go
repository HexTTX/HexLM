/******************************************************************************
 *  File: api/captcha.go
 *  Description: HTTP API handlers for captcha, providing LoginCaptchaConfigResponse and related types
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
	"encoding/base64"
	"hexlm/database/models"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mojocn/base64Captcha"
)

const (
	loginCaptchaCookieName        = "captcha_id"
	defaultLoginCaptchaEnabled    = true
	defaultLoginCaptchaComplexity = "medium"
)

var loginCaptchaStore base64Captcha.Store = sharedCaptchaStore{}

func setLoginCaptchaCookie(c *gin.Context, captchaID string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		loginCaptchaCookieName,
		captchaID,
		300,
		"/auth",
		"",
		shouldUseSecureAuthCookieForContext(c),
		true,
	)
}

func isLoginCaptchaEnabled() bool {
	value := strings.TrimSpace(strings.ToLower(GetConfigValue(models.ConfigLoginCaptchaEnabled)))
	if value == "" {
		return defaultLoginCaptchaEnabled
	}
	return value == "true"
}

func getLoginCaptchaComplexity() string {
	complexity := strings.TrimSpace(strings.ToLower(GetConfigValue(models.ConfigLoginCaptchaComplexity)))
	switch complexity {
	case "low", "medium", "high":
		return complexity
	default:
		return defaultLoginCaptchaComplexity
	}
}

func buildLoginCaptchaDriver() (*base64Captcha.DriverString, error) {
	driver := &base64Captcha.DriverString{
		Height:          48,
		Width:           160,
		NoiseCount:      0,
		ShowLineOptions: 2 | 4,
		Length:          4,
		Source:          "ABCDEFGHJKMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789",
	}

	switch getLoginCaptchaComplexity() {
	case "low":
		driver.Length = 4
		driver.ShowLineOptions = 2
	case "medium":
		driver.Length = 4
		driver.ShowLineOptions = 2 | 4
	case "high":
		driver.Length = 5
		driver.NoiseCount = 2
		driver.ShowLineOptions = 2 | 4
	}

	return driver, nil
}

type LoginCaptchaConfigResponse struct {
	Enabled        bool   `json:"enabled"`
	Complexity     string `json:"complexity"`
	PasskeyEnabled bool   `json:"passkey_enabled"`
}

func GetLoginCaptchaConfig(c *gin.Context) {
	passkeyEnabled := false
	if serviceProvider().DB() != nil {
		passkeyEnabled = serviceProvider().MFA().HasAnyEnabledPasskey()
	}
	c.JSON(http.StatusOK, LoginCaptchaConfigResponse{
		Enabled:        isLoginCaptchaEnabled(),
		Complexity:     getLoginCaptchaComplexity(),
		PasskeyEnabled: passkeyEnabled,
	})
}

func GetLoginCaptcha(c *gin.Context) {
	driver, err := buildLoginCaptchaDriver()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成图形验证码失败"})
		return
	}

	captcha := base64Captcha.NewCaptcha(driver, loginCaptchaStore)
	id, b64s, _, err := captcha.Generate()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成图形验证码失败"})
		return
	}

	setLoginCaptchaCookie(c, id)
	c.Header("Content-Type", "image/png")
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")

	b64s = strings.TrimPrefix(b64s, "data:image/png;base64,")
	imgData, err := base64.StdEncoding.DecodeString(b64s)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解码图形验证码失败"})
		return
	}

	c.Data(http.StatusOK, "image/png", imgData)
}

func VerifyLoginCaptcha(c *gin.Context, captchaValue string) bool {
	captchaValue = strings.TrimSpace(captchaValue)
	if captchaValue == "" {
		return false
	}

	captchaID, err := c.Cookie(loginCaptchaCookieName)
	if err != nil || captchaID == "" {
		return false
	}

	if loginCaptchaStore.Verify(captchaID, captchaValue, false) {
		loginCaptchaStore.Verify(captchaID, captchaValue, true)
		return true
	}

	lowerValue := strings.ToLower(captchaValue)
	if loginCaptchaStore.Verify(captchaID, lowerValue, false) {
		loginCaptchaStore.Verify(captchaID, lowerValue, true)
		return true
	}

	upperValue := strings.ToUpper(captchaValue)
	return loginCaptchaStore.Verify(captchaID, upperValue, true)
}
