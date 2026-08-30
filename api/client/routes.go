/******************************************************************************
 *  File: api/client/routes.go
 *  Description: Route registration for public and session-authenticated client API with per-source rate limiting
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

// Package client owns registration of the public and session-authenticated
// client API routes. Handler implementations remain in the parent api package
// during the incremental domain extraction.
package client

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"
	"hexlm/internal/pressuretest"

	"github.com/gin-gonic/gin"
)

const (
	defaultPublicRate  = time.Second
	defaultPublicBurst = 60
	defaultAuthRate    = 500 * time.Millisecond
	defaultAuthBurst   = 20
)

// PublicRateLimitFor resolves the group-level public client rate limit.
func PublicRateLimitFor(sourceIP string) (time.Duration, int) {
	return pressuretest.LoadConfig().RateLimitFor(sourceIP, defaultPublicRate, defaultPublicBurst)
}

// AuthRateLimitFor resolves the group-level authenticated client rate limit.
func AuthRateLimitFor(sourceIP string) (time.Duration, int) {
	return pressuretest.LoadConfig().RateLimitFor(sourceIP, defaultAuthRate, defaultAuthBurst)
}

// RegisterRoutes registers all /client and /public/client/config endpoints.
func RegisterRoutes(r *gin.Engine) {
	clientPublic := r.Group("/client")
	clientPublic.Use(middleware.GlobalRateLimitMiddlewareWithResolver(func(c *gin.Context) (time.Duration, int) {
		return PublicRateLimitFor(c.ClientIP())
	}))
	clientPublic.Use(middleware.LocaleMiddleware())
	clientPublic.Use(middleware.ClientAuth(), middleware.ResponseEncryption())
	{
		clientPublic.POST("/register", api.ClientRegister)
		clientPublic.POST("/trial-login", api.ClientTrialLogin)
		clientPublic.POST("/login", api.ClientLogin)
		clientPublic.GET("/captcha-config", api.GetClientCaptchaConfig)
		clientPublic.GET("/captcha", api.GetClientCaptcha)
		clientPublic.GET("/service/status", api.ClientServiceStatus)
		clientPublic.GET("/announcements", api.ClientGetAnnouncements)
		clientPublic.GET("/version", api.ClientCheckVersion)
		clientPublic.GET("/error-mappings", api.ClientGetErrorCodeMappings)
		clientPublic.POST("/errors/report", api.ClientReportScriptError)
		clientPublic.POST("/send-code", api.SendVerificationCode)
		clientPublic.POST("/account/check", api.ClientAccountCheck)
		clientPublic.POST("/query/account", api.ClientQueryAccount)
		clientPublic.POST("/card/check", api.ClientCardCheck)
		clientPublic.POST("/query/card", api.ClientQueryCard)
		clientPublic.POST("/device/switch/check", api.ClientDeviceSwitchCheck)
		clientPublic.POST("/device/switch", api.ClientDeviceSwitch)
		clientPublic.GET("/auth/capabilities", api.ClientGetAuthCapabilities)
		clientPublic.GET("/auth/methods", api.ClientGetAuthMethods)
		clientPublic.POST("/reset/request", api.ClientResetRequest)
		clientPublic.POST("/reset/send-code", api.ClientSendResetCode)
		clientPublic.POST("/reset/verify", api.ClientVerifyReset)
		clientPublic.POST("/reset/password", api.ClientResetPassword)
		clientPublic.POST("/change-password", api.ClientChangePassword)
		clientPublic.POST("/forget-password", api.ClientForgetPassword)
	}

	r.GET("/public/client/config", middleware.LocaleMiddleware(), api.ClientGetConfig)

	clientAuth := r.Group("/client")
	clientAuth.Use(middleware.LocaleMiddleware())
	clientAuth.Use(middleware.GlobalRateLimitMiddlewareWithResolver(func(c *gin.Context) (time.Duration, int) {
		return AuthRateLimitFor(c.ClientIP())
	}))
	clientAuth.Use(middleware.ClientAuth(), middleware.SessionAuth(), middleware.ResponseEncryption())
	{
		clientAuth.POST("/logout", api.ClientLogout)
		clientAuth.GET("/user", api.ClientGetUserInfo)
		clientAuth.GET("/license/status", api.ClientLicenseStatus)
		clientAuth.POST("/heartbeat", api.ClientHeartbeat)
		clientAuth.GET("/verify", api.ClientVerify)
		clientAuth.POST("/access/decision", api.ClientAccessDecision)
		clientAuth.POST("/announcements/:id/read", api.ClientMarkAnnouncementRead)
		clientAuth.POST("/announcements/:id/confirm", api.ClientConfirmAnnouncement)
		clientAuth.POST("/recharge/preview", api.ClientRechargePreview)
		clientAuth.POST("/recharge", api.ClientRecharge)
		clientAuth.POST("/unbind", api.ClientUnbindDevice)
		clientAuth.POST("/deduct", api.ClientDeductPoints)
		clientAuth.GET("/configs", api.ClientGetCloudConfigs)
		clientAuth.GET("/configs/:key", api.ClientGetCloudConfigByKey)
		clientAuth.GET("/pushes", api.ClientGetCloudPushes)
		clientAuth.POST("/pushes/:id/read", api.ClientReadCloudPush)
		clientAuth.POST("/storage", api.ClientStorageSet)
		clientAuth.GET("/storage", api.ClientStorageList)
		clientAuth.GET("/storage/:key", api.ClientStorageGet)
		clientAuth.DELETE("/storage/:key", api.ClientStorageDel)
	}
}
