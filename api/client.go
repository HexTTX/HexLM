/******************************************************************************
 *  File: api/client.go
 *  Description: HTTP API handlers for client, exposing ClientGetAuthMethods, ClientGetAuthCapabilities, ClientCheckVersion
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
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ========== 限流检查辅助函数 ==========

// checkRateLimit 检查 IP 限流
// rate: 限流速率（每N秒允许1次请求）
// burst: 突发容量
// 返回: 是否允许通过，错误信息
func checkRateLimit(c *gin.Context, rate time.Duration, burst int) (bool, string) {
	return checkRateLimitWithKey(c, c.ClientIP(), rate, burst)
}

func checkSessionRateLimit(c *gin.Context, action string, rate time.Duration, burst int) (bool, string) {
	return checkRateLimitWithKey(c, sessionRateLimitKey(c, action), rate, burst)
}

func sessionRateLimitKey(c *gin.Context, action string) string {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		action = "session"
	}

	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app != nil && app.AppID != "" && user != nil && user.UserID != "" {
		return fmt.Sprintf("app:%s:user:%s:action:%s", app.AppID, user.UserID, action)
	}

	return fmt.Sprintf("ip:%s:action:%s", c.ClientIP(), action)
}

func checkRateLimitWithKey(c *gin.Context, key string, rate time.Duration, burst int) (bool, string) {
	limiter := kit.CurrentRateLimiter()
	if limiter == nil {
		// 限流器未初始化属于异常状态（启动应在 bootstrap.InitRateLimiter 完成），
		// fail-closed：拒绝请求，避免限流被绕过。
		kit.Logger.Error("全局限流器未初始化，拒绝请求",
			zap.String("ip", c.ClientIP()),
			zap.String("rate_limit_key", key),
			zap.String("path", c.FullPath()))
		return false, "限流服务未就绪，请稍后再试"
	}

	// 使用自定义限流参数
	allowed, err := limiter.AllowWithLimit(c.Request.Context(), key, rate, burst)
	if err != nil {
		kit.Logger.Error("限流检查失败",
			zap.String("ip", c.ClientIP()),
			zap.String("rate_limit_key", key),
			zap.Error(err))
		return false, "限流检查失败"
	}

	if !allowed {
		return false, "请求过于频繁，请稍后再试"
	}

	return true, ""
}

// getLoginAnnouncements 获取登录触发的公告
func getLoginAnnouncements(ctx context.Context, appID string) []models.Announcement {
	return serviceProvider().ClientPublicQuery().GetLoginAnnouncements(ctx, appID, time.Now())
}

// ========== 鉴权方式查询 ==========

// ClientGetAuthMethods 获取应用支持的鉴权方式
func ClientGetAuthMethods(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每秒 20 次，突发 40 次）
	allowed, errMsg := checkRateLimit(c, 50*time.Millisecond, 40)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	// 解析启用的鉴权方式
	methods := strings.Split(app.AuthMethods, ",")
	enabledMethods := make(map[string]bool)
	for _, m := range methods {
		m = strings.TrimSpace(m)
		if m != "" {
			enabledMethods[m] = true
		}
	}

	// Email and SMS are offered only when the app's owner has an enabled sending service.
	emailEnabled := ownerChannelEnabled(app.UserID, models.SenderChannelEmail)
	smsEnabled := ownerChannelEnabled(app.UserID, models.SenderChannelSMS)

	// 构建可用方式列表
	available := []gin.H{}

	if enabledMethods["email"] && emailEnabled {
		available = append(available, gin.H{
			"method":      "email",
			"label":       "邮箱验证",
			"description": "通过注册邮箱接收验证码",
		})
	}
	if enabledMethods["sms"] && smsEnabled {
		available = append(available, gin.H{
			"method":      "sms",
			"label":       "短信验证",
			"description": "通过绑定手机接收验证码",
		})
	}
	if enabledMethods["security"] {
		available = append(available, gin.H{
			"method":      "security",
			"label":       "密保问题",
			"description": "回答预设的密保问题",
		})
	}
	if enabledMethods["device"] {
		available = append(available, gin.H{
			"method":      "device",
			"label":       "设备验证",
			"description": "使用已绑定设备验证身份",
		})
	}
	if enabledMethods["card"] {
		available = append(available, gin.H{
			"method":      "card",
			"label":       "卡密验证",
			"description": "使用有效卡密验证身份",
		})
	}
	if enabledMethods["manual"] {
		available = append(available, gin.H{
			"method":      "manual",
			"label":       "人工客服",
			"description": "联系客服获取重置码",
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"methods": available,
			"rate_limits": gin.H{
				"code_cooldown":     app.ResetCodeCooldown,
				"daily_code_limit":  app.ResetCodeDailyLimit,
				"daily_reset_limit": app.ResetDailyLimit,
			},
		},
	})
}

func ClientGetAuthCapabilities(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 50*time.Millisecond, 40)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	loginModes := splitConfigList(app.LoginMode)
	authMethods := splitConfigList(app.AuthMethods)
	captchaScenes := splitConfigList(app.CaptchaScenes)

	emailEnabled := ownerChannelEnabled(app.UserID, models.SenderChannelEmail)
	smsEnabled := ownerChannelEnabled(app.UserID, models.SenderChannelSMS)

	// The trial is offered only while the sign-up gift window is open. If the window cannot be
	// read, the switch alone decides; the trial login itself still checks the window.
	trialEnabled, err := serviceProvider().LinePolicy().SignupGiftOpen(app, time.Now())
	if err != nil {
		kit.Logger.Warn("读取注册福利配置失败", zap.String("app_id", app.AppID), zap.Error(err))
		trialEnabled = app.AllowTrial
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"auth": gin.H{
				"login_modes":            loginModes,
				"account_login_enabled":  stringListContains(loginModes, "account"),
				"card_login_enabled":     stringListContains(loginModes, "card"),
				"register_enabled":       app.AllowRegister,
				"password_reset_enabled": len(authMethods) > 0,
				"auth_methods":           authMethods,
				"email_enabled":          emailEnabled,
				"sms_enabled":            smsEnabled,
			},
			"captcha": gin.H{
				"enabled":    isLoginCaptchaEnabled(),
				"complexity": getLoginCaptchaComplexity(),
				"scenes":     captchaScenes,
			},
			"device": gin.H{
				"bind_enabled":         app.BindDevice,
				"allow_multi_instance": app.AllowMultiInstance,
				"allow_multi_device":   app.AllowMultiDevice,
				"max_instances":        app.MaxInstances,
				"max_devices":          app.MaxDevices,
			},
			"unbind": gin.H{
				"free_quota_enabled": app.DefaultUnbindQuota > 0,
				"balance_enabled":    app.UnbindCostTime > 0 || app.UnbindCost > 0,
				"card_enabled":       true,
				"default_quota":      app.DefaultUnbindQuota,
				"daily_limit":        app.MaxUnbindsDaily,
				"cost_time":          app.UnbindCostTime,
				"cost_points":        app.UnbindCost,
			},
			"trial": gin.H{
				"enabled":      trialEnabled,
				"trial_time":   app.TrialTime,
				"trial_points": app.TrialPoints,
				"card_type":    app.TrialCardType,
			},
			"limits": gin.H{
				"heartbeat_interval":     app.HeartbeatInterval,
				"reset_code_cooldown":    app.ResetCodeCooldown,
				"reset_code_daily_limit": app.ResetCodeDailyLimit,
				"reset_daily_limit":      app.ResetDailyLimit,
			},
		},
	})
}

// ========== 版本检查 API ==========

func parseClientVersionQuery(c *gin.Context) (string, int, bool) {
	currentVersion := c.Query("version")
	versionCodeText := c.Query("version_code")
	if versionCodeText == "" {
		return currentVersion, 0, true
	}
	versionCode, err := strconv.Atoi(versionCodeText)
	if err != nil || versionCode <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "version_code 必须为正整数"})
		return "", 0, false
	}
	return currentVersion, versionCode, true
}

func clientVersionUpdateState(latest *models.AppVersion, currentVersion string, currentVersionCode int) (bool, bool) {
	hasUpdate := currentVersionCode > 0 && latest.VersionCode > currentVersionCode
	if currentVersionCode == 0 && currentVersion != "" {
		hasUpdate = compareVersion(latest.Version, currentVersion) > 0
	}
	forceUpdate := hasUpdate && latest.ForceUpdate && (latest.MinVersion == "" ||
		(currentVersion != "" && compareVersion(currentVersion, latest.MinVersion) < 0))
	return hasUpdate, forceUpdate
}

// ClientCheckVersion 检查版本更新
func ClientCheckVersion(c *gin.Context) {
	app := c.MustGet("app").(*models.App)

	// IP 限流检查（每秒 50 次，突发 100 次）
	allowed, errMsg := checkRateLimit(c, 20*time.Millisecond, 100)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	currentVersion, currentVersionCode, valid := parseClientVersionQuery(c)
	if !valid {
		return
	}
	platform := c.DefaultQuery("platform", "all")

	latestVersion, err := serviceProvider().ClientPublicQuery().FindLatestClientVersion(c.Request.Context(), app.AppID, platform)
	if err != nil {
		if !errors.Is(err, services.ErrClientVersionNotFound) {
			kit.SystemError(c)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"code": 100,
			"data": gin.H{
				"has_update": false,
			},
		})
		return
	}

	hasUpdate, forceUpdate := clientVersionUpdateState(latestVersion, currentVersion, currentVersionCode)

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"has_update":   hasUpdate,
			"force_update": forceUpdate,
			"version":      latestVersion.Version,
			"version_code": latestVersion.VersionCode,
			"title":        latestVersion.Title,
			"description":  latestVersion.Description,
			"download_url": latestVersion.DownloadURL,
			"file_size":    latestVersion.FileSize,
			"file_hash":    latestVersion.FileHash,
			"published_at": latestVersion.PublishedAt,
		},
	})
}

// ========== 辅助函数 ==========

// getUsedBy 获取卡密使用者ID（处理指针）
func getUsedBy(usedBy *string) string {
	if usedBy == nil {
		return ""
	}
	return *usedBy
}

// maskCardCode 隐藏卡密的部分信息
func maskCardCode(code string) string {
	if len(code) < 4 {
		return "****"
	}
	if len(code) <= 8 {
		return code[:4] + "****"
	}
	return code[:4] + "****" + code[len(code)-4:]
}
