/******************************************************************************
 *  File: internal/bootstrap/routes_client.go
 *  Description: Startup bootstrap for client, with helper functions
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

package bootstrap

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"
	"hexlm/internal/pressuretest"

	"github.com/gin-gonic/gin"
)

const (
	defaultClientPublicRate  = time.Second
	defaultClientPublicBurst = 60
	defaultClientAuthRate    = 500 * time.Millisecond
	defaultClientAuthBurst   = 20
)

func clientPublicRateLimitFor(sourceIP string) (time.Duration, int) {
	return pressuretest.LoadConfig().RateLimitFor(sourceIP, defaultClientPublicRate, defaultClientPublicBurst)
}

func clientAuthRateLimitFor(sourceIP string) (time.Duration, int) {
	return pressuretest.LoadConfig().RateLimitFor(sourceIP, defaultClientAuthRate, defaultClientAuthBurst)
}

// registerClientRoutes 注册客户端 SDK 调用的 /client/* 路由
//
// 包含三组：
//   - /client/* 公开接口：仅 ClientAuth + ResponseEncryption
//   - /public/client/config：独立路径，绕过 /client 组的中间件
//   - /client/* 会话接口：ClientAuth + SessionAuth + ResponseEncryption
func registerClientRoutes(r *gin.Engine) {
	// 公开接口（只需应用认证）
	clientPublic := r.Group("/client")
	// 组级 IP 限流作为纵深防御：在应用认证之前拦截批量滥用，
	// 敏感端点（登录/注册/查询等）仍保留各自更严格的 per-endpoint 限流。
	clientPublic.Use(middleware.GlobalRateLimitMiddlewareWithResolver(func(c *gin.Context) (time.Duration, int) {
		return clientPublicRateLimitFor(c.ClientIP())
	}))
	clientPublic.Use(middleware.LocaleMiddleware())
	clientPublic.Use(middleware.ClientAuth(), middleware.ResponseEncryption())
	{
		clientPublic.POST("/register", api.ClientRegister)
		clientPublic.POST("/trial-login", api.ClientTrialLogin)
		clientPublic.POST("/login", api.ClientLogin) // 统一登录接口（支持账密和卡密两种模式）
		clientPublic.GET("/captcha-config", api.GetClientCaptchaConfig)
		clientPublic.GET("/captcha", api.GetClientCaptcha)
		clientPublic.GET("/service/status", api.ClientServiceStatus)
		clientPublic.GET("/announcements", api.ClientGetAnnouncements)
		clientPublic.GET("/version", api.ClientCheckVersion)
		clientPublic.GET("/error-mappings", api.ClientGetErrorCodeMappings)
		clientPublic.POST("/errors/report", api.ClientReportScriptError)
		// 验证码发送
		clientPublic.POST("/send-code", api.SendVerificationCode)
		// 授权查询（公开接口）
		clientPublic.POST("/account/check", api.ClientAccountCheck)
		clientPublic.POST("/query/account", api.ClientQueryAccount)
		clientPublic.POST("/card/check", api.ClientCardCheck)
		clientPublic.POST("/query/card", api.ClientQueryCard)
		clientPublic.POST("/device/switch/check", api.ClientDeviceSwitchCheck)
		clientPublic.POST("/device/switch", api.ClientDeviceSwitch)
		// 密码重置（公开接口）
		clientPublic.GET("/auth/capabilities", api.ClientGetAuthCapabilities)
		clientPublic.GET("/auth/methods", api.ClientGetAuthMethods)
		clientPublic.POST("/reset/request", api.ClientResetRequest)
		clientPublic.POST("/reset/send-code", api.ClientSendResetCode)
		clientPublic.POST("/reset/verify", api.ClientVerifyReset)
		clientPublic.POST("/reset/password", api.ClientResetPassword)
		// 账号改密（公开接口）
		clientPublic.POST("/change-password", api.ClientChangePassword)
		// 账号忘密（公开接口）
		clientPublic.POST("/forget-password", api.ClientForgetPassword)
	}

	// 客户端配置接口（独立验证，无需 ClientAuth 中间件）
	// 注意：不能放在 /client 路径下，否则会被 clientPublic 组的中间件拦截
	r.GET("/public/client/config", middleware.LocaleMiddleware(), api.ClientGetConfig)

	// 需要会话认证的接口
	clientAuth := r.Group("/client")
	clientAuth.Use(middleware.LocaleMiddleware())
	clientAuth.Use(middleware.GlobalRateLimitMiddlewareWithResolver(func(c *gin.Context) (time.Duration, int) {
		return clientAuthRateLimitFor(c.ClientIP())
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
		clientAuth.POST("/recharge", api.ClientRecharge) // 充值卡密（需登录）

		clientAuth.POST("/unbind", api.ClientUnbindDevice)
		clientAuth.POST("/deduct", api.ClientDeductPoints)

		clientAuth.GET("/configs", api.ClientGetCloudConfigs)          // 获取所有云配置
		clientAuth.GET("/configs/:key", api.ClientGetCloudConfigByKey) // 获取单个云配置

		clientAuth.GET("/pushes", api.ClientGetCloudPushes)          // 获取客户端云推送
		clientAuth.POST("/pushes/:id/read", api.ClientReadCloudPush) // 标记云推送已读

		// 用户云存储
		clientAuth.POST("/storage", api.ClientStorageSet)        // 保存数据
		clientAuth.GET("/storage", api.ClientStorageList)        // 列出所有键
		clientAuth.GET("/storage/:key", api.ClientStorageGet)    // 读取数据
		clientAuth.DELETE("/storage/:key", api.ClientStorageDel) // 删除数据
	}
}
