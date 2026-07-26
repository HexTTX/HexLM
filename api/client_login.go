package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/middleware"
	"hexlm/internal/pressuretest"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// ========== 登录 ==========

// ClientLoginRequest 客户端登录请求
type ClientLoginRequest struct {
	AuthCode         string `json:"authCode" binding:"required"` // 账号模式下为用户名，卡号模式下为卡号
	Password         string `json:"password"`                    // 账号模式必填，卡号模式为空
	DeviceID         string `json:"device_id"`
	DeviceInfo       string `json:"device_info"`
	ClientVersion    string `json:"client_version"`
	VerificationCode string `json:"verification_code"` // 登录验证码
	CaptchaID        string `json:"captcha_id"`        // 图形验证码 ID
	Captcha          string `json:"captcha"`           // 图形验证码答案
}

func clientAccountLoginRateLimitFor(sourceIP string) (time.Duration, int) {
	return pressuretest.LoadConfig().RateLimitFor(sourceIP, 3*time.Second, 10)
}

// ClientLogin 客户端用户登录（支持账密和卡密两种模式）
// authCode: 账号模式下为用户名，卡号模式下为卡密
// password: 账号模式必填，卡号模式为空
func ClientLogin(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	var req ClientLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	// 判断登录模式：password 为空则尝试卡密登录，否则账密登录
	if req.Password == "" {
		// ========== 卡密登录模式 ==========
		clientCardLoginWithSQLiteWriteAdmission(c, app, req.AuthCode, req.DeviceID, req.DeviceInfo, req.ClientVersion)
	} else {
		// ========== 账密登录模式 ==========
		clientAccountLogin(c, app, req.AuthCode, req.Password, req.DeviceID, req.DeviceInfo, req.ClientVersion, req.VerificationCode, req.CaptchaID, req.Captcha)
	}
}

func clientCardLoginWithSQLiteWriteAdmission(c *gin.Context, app *models.App, cardCode, deviceID, deviceInfo, clientVersion string) {
	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientCardLogin)
	if !acquired {
		kit.Error(c, http.StatusServiceUnavailable, "SQLite 写入繁忙，请稍后重试")
		return
	}
	defer release()

	clientCardLogin(c, app, cardCode, deviceID, deviceInfo, clientVersion)
}

// clientAccountLogin 账密登录逻辑
func clientAccountLogin(c *gin.Context, app *models.App, username, password, deviceID, deviceInfo, clientVersion, verificationCode, captchaID, captcha string) {
	authService := serviceProvider().ClientAuth().WithContext(c.Request.Context())
	CreateLoginLog := func(appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg string) {
		CreateLoginLogWithService(authService, appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg)
	}

	// 检查是否允许账密登录
	if !strings.Contains(app.LoginMode, "account") {
		kit.LoginDisabled(c)
		return
	}

	// 限流检查（每3秒1次，突发10次；压测环境使用显式覆盖）。
	rate, burst := clientAccountLoginRateLimitFor(c.ClientIP())
	allowed, errMsg := checkRateLimit(c, rate, burst)
	if !allowed {
		CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", errMsg)
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}
	allowed, errMsg = checkRateLimitWithKey(c, clientAccountLoginRateLimitKey(app.AppID, username), rate, burst)
	if !allowed {
		CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", errMsg)
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	lockResult := checkLoginCaptchaLock(username, c.ClientIP())
	if lockResult.Locked {
		CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "图形验证码失败次数过多")
		data := clientLoginCaptchaChallengeData(true)
		data["retry_after"] = lockResult.RetryAfter
		kit.BusinessErrorWithData(c, kit.CodeRateLimited, kit.GetErrorMessage(kit.CodeRateLimited), data)
		return
	}

	captchaRequired := isClientLoginCaptchaRequired(username, c.ClientIP())
	if captchaRequired && !VerifyClientCaptcha(captchaID, captcha) {
		CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "图形验证码错误或已过期")
		kit.BusinessErrorWithData(c, kit.CodeVerificationCodeError, "图形验证码错误或已过期", clientLoginCaptchaChallengeData(true))
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if app.ForceUpdate && clientVersion != "" {
		if err := ValidateClientVersion(app, clientVersion); err != nil {
			CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", err.Error())
			kit.BusinessError(c, kit.CodeParamError, err.Error())
			return
		}
	}

	// 检查设备黑名单
	if deviceID != "" {
		isBanned, err := authService.CheckDeviceBlacklist(app.AppID, deviceID)
		if err != nil {
			CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "设备检查失败")
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "设备已被封禁")
			kit.DeviceBanned(c)
			return
		}
	}

	accountCheck, err := authService.CheckAccountLogin(services.AccountLoginCheckInput{
		App:      app,
		Username: username,
		Password: password,
		Now:      time.Now(),
	})
	if err != nil {
		if errors.Is(err, services.ErrSQLiteWriteAdmissionBusy) {
			kit.Error(c, http.StatusServiceUnavailable, "SQLite 写入繁忙，请稍后重试")
			return
		}
		CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "用户名或密码错误")
		kit.SystemError(c)
		return
	}
	if accountCheck == nil {
		CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "用户名或密码错误")
		writeClientLoginInvalidCredentials(c, username)
		return
	}
	if accountCheck.Failure == services.AccountLoginCheckFailureInvalidCredentials {
		userID := ""
		if accountCheck.User != nil {
			userID = accountCheck.User.UserID
		}
		CreateLoginLog(app.AppID, userID, username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "用户名或密码错误")
		writeClientLoginInvalidCredentials(c, username)
		return
	}
	if accountCheck.Failure == services.AccountLoginCheckFailureLocked {
		CreateLoginLog(app.AppID, accountCheck.User.UserID, username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "账号已被锁定")
		alert.SendEvent("auth.client_login_locked", alert.LevelWarning,
			"client_login_locked:"+accountCheck.User.UserID,
			"客户端用户被锁定",
			"客户端用户尝试登录被锁定的账号",
			alert.Field{Key: "user_id", Value: accountCheck.User.UserID},
			alert.Field{Key: "app_id", Value: app.AppID},
			alert.Field{Key: "username", Value: username},
		)
		kit.AccountLocked(c)
		return
	}
	if accountCheck.Failure == services.AccountLoginCheckFailureLockedByFailures {
		CreateLoginLog(app.AppID, accountCheck.User.UserID, username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "登录失败次数过多，账号已被锁定")
		alert.SendEvent("auth.client_login_locked", alert.LevelWarning,
			"client_login_locked_by_failures:"+accountCheck.User.UserID,
			"客户端用户被锁定",
			"客户端用户因登录失败次数过多被锁定",
			alert.Field{Key: "user_id", Value: accountCheck.User.UserID},
			alert.Field{Key: "app_id", Value: app.AppID},
			alert.Field{Key: "username", Value: username},
		)
		kit.AccountLocked(c)
		return
	}
	if accountCheck.Failure == services.AccountLoginCheckFailureBanned {
		CreateLoginLog(app.AppID, accountCheck.User.UserID, username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "账号已被禁用")
		alert.SendEvent("auth.disabled_account_login", alert.LevelWarning,
			"client_disabled_account:"+accountCheck.User.UserID,
			"停用账号尝试登录",
			"客户端被禁用的账号尝试登录",
			alert.Field{Key: "user_id", Value: accountCheck.User.UserID},
			alert.Field{Key: "app_id", Value: app.AppID},
			alert.Field{Key: "username", Value: username},
		)
		kit.AccountDisabled(c)
		return
	}
	if accountCheck.User == nil {
		CreateLoginLog(app.AppID, "", username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "用户名或密码错误")
		writeClientLoginInvalidCredentials(c, username)
		return
	}
	user := *accountCheck.User

	challengeCode, err := prepareAppChallengeForScene(app, "login", user.Email, user.Phone, verificationCode)
	if err != nil {
		CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", err.Error())
		kit.BusinessError(c, kit.CodeParamError, err.Error())
		return
	}

	if accountCheck.IsExpired && !app.AllowExpiredLogin {
		CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "账号已过期")
		kit.AccountExpired(c)
		return
	}

	// 设备绑定检查
	if app.BindDevice && user.DeviceID != "" && deviceID != "" {
		if user.DeviceID != deviceID {
			allowed, err := CheckDeviceUnbindLimit(app, user.UserID)
			if err != nil || !allowed {
				CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
					c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "设备不匹配且无法转绑")
				kit.DeviceMismatch(c)
				return
			}
		}
	}

	now := time.Now()
	finalizeResult, err := authService.FinalizeAccountLogin(services.AccountLoginFinalizeInput{
		App:        app,
		User:       &user,
		DeviceID:   deviceID,
		DeviceInfo: deviceInfo,
		IP:         c.ClientIP(),
		UserAgent:  c.GetHeader("User-Agent"),
		Now:        now,
		Challenge:  challengeCode,
	})
	if err != nil {
		if errors.Is(err, services.ErrSQLiteWriteAdmissionBusy) {
			kit.Error(c, http.StatusServiceUnavailable, "SQLite 写入繁忙，请稍后重试")
			return
		}
		if errors.Is(err, services.ErrAccountLoginFinalizeUserBanned) {
			CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "账号已被禁用")
			alert.SendEvent("auth.disabled_account_login", alert.LevelWarning,
				"client_disabled_account:"+user.UserID,
				"停用账号尝试登录",
				"客户端被禁用的账号尝试登录",
				alert.Field{Key: "user_id", Value: user.UserID},
				alert.Field{Key: "app_id", Value: app.AppID},
				alert.Field{Key: "username", Value: username},
			)
			kit.AccountDisabled(c)
			return
		}
		if errors.Is(err, services.ErrAccountLoginFinalizeUserLocked) {
			CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "账号已被锁定")
			alert.SendEvent("auth.client_login_locked", alert.LevelWarning,
				"client_login_locked:"+user.UserID,
				"客户端用户被锁定",
				"客户端用户尝试登录被锁定的账号",
				alert.Field{Key: "user_id", Value: user.UserID},
				alert.Field{Key: "app_id", Value: app.AppID},
				alert.Field{Key: "username", Value: username},
			)
			kit.AccountLocked(c)
			return
		}
		if errors.Is(err, services.ErrAccountLoginFinalizeUserExpired) {
			CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "账号已过期")
			kit.AccountExpired(c)
			return
		}
		if errors.Is(err, services.ErrAccountLoginFinalizeDeviceRebindLimit) {
			CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "设备不匹配且无法转绑")
			kit.DeviceMismatch(c)
			return
		}
		if errors.Is(err, services.ErrVerificationCodeInvalid) || errors.Is(err, services.ErrVerificationCodeUsed) || errors.Is(err, services.ErrVerificationCodeExpired) {
			CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", err.Error())
			kit.BusinessError(c, kit.CodeParamError, err.Error())
			return
		}
		CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "failed", "会话创建失败")
		kit.SystemError(c)
		return
	}

	CreateLoginLog(app.AppID, user.UserID, username, deviceID, c.ClientIP(),
		c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "password", "success", "")
	clearLoginCaptchaFailureState(username, c.ClientIP())

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "登录成功",
		"data": gin.H{
			"token":              finalizeResult.SessionToken,
			"user_id":            user.UserID,
			"username":           user.Username,
			"vip_level":          user.VipLevel,
			"balance_time":       user.BalanceTime,
			"balance_points":     user.BalancePoints,
			"heartbeat_interval": app.HeartbeatInterval,
			"announcements":      getLoginAnnouncements(app.AppID),
		},
	})
}

func clientAccountLoginRateLimitKey(appID, username string) string {
	return "client_login:" + strings.TrimSpace(appID) + ":" + strings.ToLower(strings.TrimSpace(username))
}

func isClientLoginCaptchaRequired(username, ip string) bool {
	if !isLoginCaptchaEnabled() {
		return false
	}

	userFailKey, _, ipFailKey, _ := buildLoginCaptchaLockKeys(username, ip)
	if exists, _ := core.CacheExists(userFailKey); exists {
		return true
	}
	if exists, _ := core.CacheExists(ipFailKey); exists {
		return true
	}
	return false
}

func clientLoginCaptchaChallengeData(required bool) gin.H {
	return gin.H{
		"captcha_required": required,
		"captcha": gin.H{
			"required":   required,
			"config_url": "/client/captcha-config",
			"image_url":  "/client/captcha",
		},
	}
}

func writeClientLoginInvalidCredentials(c *gin.Context, username string) {
	lockResult := recordLoginCaptchaFailure(username, c.ClientIP())
	data := clientLoginCaptchaChallengeData(true)
	if lockResult.Locked {
		data["retry_after"] = lockResult.RetryAfter
	}
	kit.BusinessErrorWithData(c, kit.CodeUsernameOrPasswordError, kit.GetErrorMessage(kit.CodeUsernameOrPasswordError), data)
}

// clientCardLogin 卡密登录逻辑
func clientCardLogin(c *gin.Context, app *models.App, cardCode, deviceID, deviceInfo, clientVersion string) {
	authService := serviceProvider().ClientAuth().WithContext(c.Request.Context())
	CreateLoginLogWithSQLiteWriteAdmissionHeld := func(appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg string) {
		CreateLoginLogWithServiceAndSQLiteWriteAdmissionHeld(authService, appID, userID, username, deviceID, ip, userAgent, deviceInfo, clientIP, clientVersion, loginMethod, status, errorMsg)
	}

	// 检查是否允许卡密登录
	if !strings.Contains(app.LoginMode, "card") {
		kit.LoginDisabled(c)
		return
	}

	// IP 限流检查（每分钟 5 次，突发 10 次）
	allowed, errMsg := checkRateLimit(c, 12*time.Second, 10)
	if !allowed {
		CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, "", "", "", c.ClientIP(),
			c.GetHeader("User-Agent"), "", c.ClientIP(), "", "card", "failed", errMsg)
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	// 检查版本要求
	if app.ForceUpdate && clientVersion != "" {
		if err := ValidateClientVersion(app, clientVersion); err != nil {
			CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, "", "", deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", err.Error())
			kit.BusinessError(c, kit.CodeParamError, err.Error())
			return
		}
	}

	// 检查设备黑名单
	if deviceID != "" {
		isBanned, err := authService.CheckDeviceBlacklist(app.AppID, deviceID)
		if err != nil {
			CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, "", "", deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", "设备检查失败")
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, "", "", deviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", "设备已被封禁")
			kit.DeviceBanned(c)
			return
		}
	}

	cardLoginResult, err := authService.PrepareCardLogin(services.PrepareCardLoginInput{
		AppID:    app.AppID,
		CardCode: cardCode,
		DeviceID: deviceID,
	})
	if err != nil {
		CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, "", "", deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", "卡密验证失败")
		kit.LogSecurityEvent(c, "card_validation_failed", "medium", map[string]interface{}{
			"code":   cardCode,
			"reason": err.Error(),
		})
		kit.BusinessError(c, kit.CodeParamError, err.Error())
		return
	}

	card := cardLoginResult.Card
	user := cardLoginResult.User
	isCardUsedLogin := cardLoginResult.IsCardUsedLogin

	// 检查用户状态
	if user.Status == models.UserStatusBanned {
		CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, user.UserID, user.Username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", "账号已被禁用")
		alert.SendEvent("auth.disabled_account_login", alert.LevelWarning,
			"card_login_disabled:"+user.UserID,
			"停用账号尝试登录",
			"客户端卡密登录被禁用的账号",
			alert.Field{Key: "user_id", Value: user.UserID},
			alert.Field{Key: "app_id", Value: app.AppID},
			alert.Field{Key: "username", Value: user.Username},
		)
		kit.AccountDisabled(c)
		return
	}

	// 设备绑定检查
	if app.BindDevice && user.DeviceID != "" && deviceID != "" {
		if user.DeviceID != deviceID {
			allowed, checkErr := CheckDeviceUnbindLimit(app, user.UserID)
			if checkErr != nil || !allowed {
				CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, user.UserID, user.Username, deviceID, c.ClientIP(),
					c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", "设备不匹配且无法转绑")
				kit.DeviceMismatch(c)
				return
			}
			if unbindErr := UnbindDeviceInternal(user, app, deviceID, "auto"); unbindErr != nil {
				CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, user.UserID, user.Username, deviceID, c.ClientIP(),
					c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", unbindErr.Error())
				kit.BusinessError(c, kit.CodeForbidden, unbindErr.Error())
				return
			}
		}
	}

	if err := authService.CompleteCardLoginPreSession(services.CompleteCardLoginPreSessionInput{
		App:             app,
		Card:            card,
		User:            user,
		DeviceID:        deviceID,
		IP:              c.ClientIP(),
		IsNewUser:       cardLoginResult.IsNewUser,
		IsCardUsedLogin: isCardUsedLogin,
	}); err != nil {
		CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, user.UserID, user.Username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", "充值失败")
		kit.LogError(c, err, "充值失败", nil)
		kit.RechargeFailed(c)
		return
	}

	sessionResult, err := authService.CreateCardLoginSession(services.CreateCardLoginSessionInput{
		App:        app,
		User:       user,
		DeviceID:   deviceID,
		DeviceInfo: deviceInfo,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
	})
	if err != nil {
		CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, user.UserID, user.Username, deviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "failed", "创建会话失败")
		kit.LogError(c, err, "创建会话失败", nil)
		kit.SystemError(c)
		return
	}
	session := sessionResult.Session

	// 记录日志
	if isCardUsedLogin {
		kit.LogBusinessEvent(c, "card_relogin", map[string]interface{}{
			"card_id": card.CardID,
			"user_id": user.UserID,
		})
	} else {
		kit.LogBusinessEvent(c, "card_activated", map[string]interface{}{
			"card_id": card.CardID,
			"user_id": user.UserID,
		})
	}

	loginMsg := ""
	if isCardUsedLogin {
		loginMsg = "卡密二次登录"
	}
	CreateLoginLogWithSQLiteWriteAdmissionHeld(app.AppID, user.UserID, user.Username, deviceID, c.ClientIP(),
		c.GetHeader("User-Agent"), deviceInfo, c.ClientIP(), clientVersion, "card", "success", loginMsg)

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "登录成功",
		"data": gin.H{
			"token":              session.SessionToken,
			"user_id":            user.UserID,
			"username":           user.Username,
			"balance_time":       user.BalanceTime,
			"balance_points":     user.BalancePoints,
			"heartbeat_interval": app.HeartbeatInterval,
			"announcements":      getLoginAnnouncements(app.AppID),
		},
	})
}
