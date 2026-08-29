/******************************************************************************
 *  File: api/client_login.go
 *  Description: HTTP API handlers for client / login, providing ClientLoginRequest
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
	AuthCode           string `json:"authCode" binding:"required"` // 账号模式下为用户名，卡号模式下为卡号
	Password           string `json:"password"`                    // 账号模式必填，卡号模式为空
	DeviceID           string `json:"device_id"`
	DeviceInfo         string `json:"device_info"`
	ClientVersion      string `json:"client_version"`
	VerificationCode   string `json:"verification_code"`   // 登录验证码
	VerificationMethod string `json:"verification_method"` // email 或 sms
	CaptchaID          string `json:"captcha_id"`          // 图形验证码 ID
	Captcha            string `json:"captcha"`             // 图形验证码答案
}

const (
	clientLoginUserAgentHeader    = "User-Agent"
	clientLoginInvalidCredentials = "用户名或密码错误" // #nosec G101 -- user-facing authentication error text, not a credential.
	clientLoginDeviceCheckFailed  = "设备检查失败"
	clientLoginDeviceBanned       = "设备已被封禁"
	clientLoginAccountDisabled    = "账号已被禁用"
	clientLoginDeviceRebindFailed = "设备不匹配且无法转绑"
	clientLoginSQLiteBusy         = "SQLite 写入繁忙，请稍后重试"
)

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
		clientAccountLogin(c, app, req)
	}
}

func clientCardLoginWithSQLiteWriteAdmission(c *gin.Context, app *models.App, cardCode, deviceID, deviceInfo, clientVersion string) {
	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientCardLogin)
	if !acquired {
		kit.Error(c, http.StatusServiceUnavailable, clientLoginSQLiteBusy)
		return
	}
	defer release()

	clientCardLogin(c, app, cardCode, deviceID, deviceInfo, clientVersion)
}

// clientAccountLogin 账密登录逻辑
func clientAccountLogin(c *gin.Context, app *models.App, request ClientLoginRequest) {
	flow := newClientAccountLoginFlow(c, app, request)
	if !flow.allowAccountLogin() || !flow.allowRateLimits() || !flow.allowCaptcha() || !flow.allowClientVersion() || !flow.allowDevice() {
		return
	}

	accountCheck, ok := flow.checkAccountLogin()
	if !ok {
		return
	}
	user := *accountCheck.User

	challenge, ok := flow.prepareLoginChallenge(&user, accountCheck.IsExpired)
	if !ok {
		return
	}
	finalizeResult, ok := flow.finalizeAccountLogin(&user, challenge)
	if !ok {
		return
	}

	flow.recordLoginSuccess(&user)
	flow.writeSuccessResponse(&user, finalizeResult)
}

type clientAccountLoginFlow struct {
	c           *gin.Context
	app         *models.App
	request     ClientLoginRequest
	authService *services.ClientAuthService
	audit       clientLoginAuditRecorder
	ip          string
	userAgent   string
}

func newClientAccountLoginFlow(c *gin.Context, app *models.App, request ClientLoginRequest) *clientAccountLoginFlow {
	ip := c.ClientIP()
	userAgent := c.GetHeader(clientLoginUserAgentHeader)
	authService := serviceProvider().ClientAuth().WithContext(c.Request.Context())
	return &clientAccountLoginFlow{
		c:           c,
		app:         app,
		request:     request,
		authService: authService,
		ip:          ip,
		userAgent:   userAgent,
		audit: clientLoginAuditRecorder{
			authService:   authService,
			appID:         app.AppID,
			ip:            ip,
			userAgent:     userAgent,
			deviceInfo:    request.DeviceInfo,
			clientIP:      ip,
			clientVersion: request.ClientVersion,
			loginMethod:   "password",
		},
	}
}

func (f *clientAccountLoginFlow) allowAccountLogin() bool {
	if strings.Contains(f.app.LoginMode, "account") {
		return true
	}
	kit.LoginDisabled(f.c)
	return false
}

func (f *clientAccountLoginFlow) allowRateLimits() bool {
	rate, burst := clientAccountLoginRateLimitFor(f.ip)
	allowed, errMsg := checkRateLimit(f.c, rate, burst)
	if allowed {
		allowed, errMsg = checkRateLimitWithKey(f.c, clientAccountLoginRateLimitKey(f.app.AppID, f.request.AuthCode), rate, burst)
	}
	if allowed {
		return true
	}
	f.audit.record("", f.request.AuthCode, f.request.DeviceID, "failed", errMsg)
	kit.RateLimitedWithMessage(f.c, errMsg)
	return false
}

func (f *clientAccountLoginFlow) allowCaptcha() bool {
	lockResult := checkLoginCaptchaLock(f.request.AuthCode, f.ip)
	if lockResult.Locked {
		f.audit.record("", f.request.AuthCode, f.request.DeviceID, "failed", "图形验证码失败次数过多")
		data := clientLoginCaptchaChallengeData(true)
		data["retry_after"] = lockResult.RetryAfter
		kit.BusinessErrorWithData(f.c, kit.CodeRateLimited, kit.GetErrorMessage(kit.CodeRateLimited), data)
		return false
	}
	if !isClientLoginCaptchaRequired(f.request.AuthCode, f.ip) || VerifyClientCaptcha(f.request.CaptchaID, f.request.Captcha) {
		return true
	}
	f.audit.record("", f.request.AuthCode, f.request.DeviceID, "failed", "图形验证码错误或已过期")
	kit.BusinessErrorWithData(f.c, kit.CodeVerificationCodeError, "图形验证码错误或已过期", clientLoginCaptchaChallengeData(true))
	return false
}

func (f *clientAccountLoginFlow) allowClientVersion() bool {
	if !f.app.ForceUpdate || f.request.ClientVersion == "" {
		return true
	}
	if err := ValidateClientVersion(f.app, f.request.ClientVersion); err != nil {
		f.audit.record("", f.request.AuthCode, f.request.DeviceID, "failed", err.Error())
		kit.BusinessError(f.c, kit.CodeParamError, err.Error())
		return false
	}
	return true
}

func (f *clientAccountLoginFlow) allowDevice() bool {
	if f.request.DeviceID == "" {
		return true
	}
	isBanned, err := f.authService.CheckDeviceBlacklist(f.app.AppID, f.request.DeviceID)
	if err != nil {
		f.audit.record("", f.request.AuthCode, f.request.DeviceID, "failed", clientLoginDeviceCheckFailed)
		kit.DeviceCheckFailed(f.c)
		return false
	}
	if isBanned {
		f.audit.record("", f.request.AuthCode, f.request.DeviceID, "failed", clientLoginDeviceBanned)
		kit.DeviceBanned(f.c)
		return false
	}
	return true
}

func (f *clientAccountLoginFlow) checkAccountLogin() (*services.AccountLoginCheckResult, bool) {
	accountCheck, err := f.authService.CheckAccountLogin(services.AccountLoginCheckInput{
		App:      f.app,
		Username: f.request.AuthCode,
		Password: f.request.Password,
		Now:      time.Now(),
	})
	if err != nil {
		if errors.Is(err, services.ErrSQLiteWriteAdmissionBusy) {
			kit.Error(f.c, http.StatusServiceUnavailable, clientLoginSQLiteBusy)
			return nil, false
		}
		f.audit.record("", f.request.AuthCode, f.request.DeviceID, "failed", clientLoginInvalidCredentials)
		kit.SystemError(f.c)
		return nil, false
	}
	if accountCheck == nil {
		f.rejectInvalidCredentials("")
		return nil, false
	}
	if f.rejectAccountCheckFailure(accountCheck) {
		return nil, false
	}
	if accountCheck.User == nil {
		f.rejectInvalidCredentials("")
		return nil, false
	}
	return accountCheck, true
}

func (f *clientAccountLoginFlow) rejectAccountCheckFailure(accountCheck *services.AccountLoginCheckResult) bool {
	userID := ""
	if accountCheck.User != nil {
		userID = accountCheck.User.UserID
	}

	switch accountCheck.Failure {
	case services.AccountLoginCheckFailureNone:
		return false
	case services.AccountLoginCheckFailureInvalidCredentials:
		f.rejectInvalidCredentials(userID)
	case services.AccountLoginCheckFailureLocked:
		f.rejectLockedAccount(userID, "账号已被锁定", "client_login_locked:", "客户端用户尝试登录被锁定的账号")
	case services.AccountLoginCheckFailureLockedByFailures:
		f.rejectLockedAccount(userID, "登录失败次数过多，账号已被锁定", "client_login_locked_by_failures:", "客户端用户因登录失败次数过多被锁定")
	case services.AccountLoginCheckFailureBanned:
		f.rejectDisabledAccount(userID)
	default:
		return false
	}
	return true
}

func (f *clientAccountLoginFlow) rejectInvalidCredentials(userID string) {
	f.audit.record(userID, f.request.AuthCode, f.request.DeviceID, "failed", clientLoginInvalidCredentials)
	writeClientLoginInvalidCredentials(f.c, f.request.AuthCode)
}

func (f *clientAccountLoginFlow) rejectLockedAccount(userID, message, eventPrefix, detail string) {
	f.audit.record(userID, f.request.AuthCode, f.request.DeviceID, "failed", message)
	alert.SendEvent("auth.client_login_locked", alert.LevelWarning,
		eventPrefix+userID,
		"客户端用户被锁定",
		detail,
		alert.Field{Key: "user_id", Value: userID},
		alert.Field{Key: "app_id", Value: f.app.AppID},
		alert.Field{Key: "username", Value: f.request.AuthCode},
	)
	kit.AccountLocked(f.c)
}

func (f *clientAccountLoginFlow) rejectDisabledAccount(userID string) {
	f.audit.record(userID, f.request.AuthCode, f.request.DeviceID, "failed", clientLoginAccountDisabled)
	alert.SendEvent("auth.disabled_account_login", alert.LevelWarning,
		"client_disabled_account:"+userID,
		"停用账号尝试登录",
		"客户端被禁用的账号尝试登录",
		alert.Field{Key: "user_id", Value: userID},
		alert.Field{Key: "app_id", Value: f.app.AppID},
		alert.Field{Key: "username", Value: f.request.AuthCode},
	)
	kit.AccountDisabled(f.c)
}

func (f *clientAccountLoginFlow) prepareLoginChallenge(user *models.LicenseUser, isExpired bool) (*services.ConsumeVerificationCodeInput, bool) {
	challenge, err := prepareAppChallengeForScene(f.app, "login", user.Email, user.Phone, f.request.VerificationCode, f.request.VerificationMethod)
	if err != nil {
		f.audit.record(user.UserID, f.request.AuthCode, f.request.DeviceID, "failed", err.Error())
		kit.BusinessError(f.c, kit.CodeParamError, err.Error())
		return nil, false
	}
	if isExpired && !f.app.AllowExpiredLogin {
		f.audit.record(user.UserID, f.request.AuthCode, f.request.DeviceID, "failed", "账号已过期")
		kit.AccountExpired(f.c)
		return nil, false
	}
	if f.app.BindDevice && user.DeviceID != "" && f.request.DeviceID != "" && user.DeviceID != f.request.DeviceID {
		allowed, err := CheckDeviceUnbindLimit(f.app, user.UserID)
		if err != nil || !allowed {
			f.audit.record(user.UserID, f.request.AuthCode, f.request.DeviceID, "failed", clientLoginDeviceRebindFailed)
			kit.DeviceMismatch(f.c)
			return nil, false
		}
	}
	return challenge, true
}

func (f *clientAccountLoginFlow) finalizeAccountLogin(user *models.LicenseUser, challenge *services.ConsumeVerificationCodeInput) (*services.AccountLoginFinalizeResult, bool) {
	result, err := f.authService.FinalizeAccountLogin(services.AccountLoginFinalizeInput{
		App:        f.app,
		User:       user,
		DeviceID:   f.request.DeviceID,
		DeviceInfo: f.request.DeviceInfo,
		IP:         f.ip,
		UserAgent:  f.userAgent,
		Now:        time.Now(),
		Challenge:  challenge,
	})
	if err == nil {
		return result, true
	}
	if errors.Is(err, services.ErrSQLiteWriteAdmissionBusy) {
		kit.Error(f.c, http.StatusServiceUnavailable, clientLoginSQLiteBusy)
		return nil, false
	}
	f.rejectFinalizeError(user, err)
	return nil, false
}

func (f *clientAccountLoginFlow) rejectFinalizeError(user *models.LicenseUser, err error) {
	switch {
	case errors.Is(err, services.ErrAccountLoginFinalizeUserBanned):
		f.rejectDisabledAccount(user.UserID)
	case errors.Is(err, services.ErrAccountLoginFinalizeUserLocked):
		f.rejectLockedAccount(user.UserID, "账号已被锁定", "client_login_locked:", "客户端用户尝试登录被锁定的账号")
	case errors.Is(err, services.ErrAccountLoginFinalizeUserExpired):
		f.audit.record(user.UserID, f.request.AuthCode, f.request.DeviceID, "failed", "账号已过期")
		kit.AccountExpired(f.c)
	case errors.Is(err, services.ErrAccountLoginFinalizeDeviceRebindLimit):
		f.audit.record(user.UserID, f.request.AuthCode, f.request.DeviceID, "failed", clientLoginDeviceRebindFailed)
		kit.DeviceMismatch(f.c)
	case errors.Is(err, services.ErrVerificationCodeInvalid), errors.Is(err, services.ErrVerificationCodeUsed), errors.Is(err, services.ErrVerificationCodeExpired):
		f.audit.record(user.UserID, f.request.AuthCode, f.request.DeviceID, "failed", err.Error())
		kit.BusinessError(f.c, kit.CodeParamError, err.Error())
	default:
		f.audit.record(user.UserID, f.request.AuthCode, f.request.DeviceID, "failed", "会话创建失败")
		kit.SystemError(f.c)
	}
}

func (f *clientAccountLoginFlow) recordLoginSuccess(user *models.LicenseUser) {
	f.audit.record(user.UserID, f.request.AuthCode, f.request.DeviceID, "success", "")
	clearLoginCaptchaFailureState(f.request.AuthCode, f.ip)
}

func (f *clientAccountLoginFlow) writeSuccessResponse(user *models.LicenseUser, finalizeResult *services.AccountLoginFinalizeResult) {
	f.c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "登录成功",
		"data": gin.H{
			"token":               finalizeResult.SessionToken,
			"user_id":             user.UserID,
			"username":            user.Username,
			"vip_level":           user.VipLevel,
			"balance_time":        user.BalanceTime,
			"balance_points":      user.BalancePoints,
			"is_permanent":        user.IsPermanent,
			"is_unlimited_points": user.IsUnlimitedPoints,
			"heartbeat_interval":  f.app.HeartbeatInterval,
			"announcements":       getLoginAnnouncements(f.c.Request.Context(), f.app.AppID),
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
	loginAudit := clientLoginAuditRecorder{
		authService:   authService,
		appID:         app.AppID,
		ip:            c.ClientIP(),
		userAgent:     c.GetHeader(clientLoginUserAgentHeader),
		deviceInfo:    deviceInfo,
		clientIP:      c.ClientIP(),
		clientVersion: clientVersion,
		loginMethod:   "card",
	}
	rateLimitAudit := loginAudit
	rateLimitAudit.deviceInfo = ""
	rateLimitAudit.clientVersion = ""

	if !allowCardLogin(c, app) {
		return
	}
	if !allowCardLoginRate(c, &rateLimitAudit) {
		return
	}
	if !allowCardLoginVersion(c, app, clientVersion, &loginAudit, deviceID) {
		return
	}
	if !allowCardLoginDevice(c, authService, app, deviceID, &loginAudit) {
		return
	}

	cardLoginResult, err := authService.PrepareCardLogin(services.PrepareCardLoginInput{
		AppID:    app.AppID,
		CardCode: cardCode,
		DeviceID: deviceID,
	})
	if err != nil {
		loginAudit.recordWithSQLiteWriteAdmissionHeld("", "", deviceID, "failed", "卡密验证失败")
		kit.LogSecurityEvent(c, "card_validation_failed", "medium", map[string]interface{}{"code": cardCode, "reason": err.Error()})
		kit.BusinessError(c, kit.CodeParamError, err.Error())
		return
	}

	card := cardLoginResult.Card
	user := cardLoginResult.User
	isCardUsedLogin := cardLoginResult.IsCardUsedLogin
	if !allowCardLoginUser(c, app, user, deviceID, &loginAudit) {
		return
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
		loginAudit.recordWithSQLiteWriteAdmissionHeld(user.UserID, user.Username, deviceID, "failed", "充值失败")
		kit.LogError(c, err, "充值失败", nil)
		kit.RechargeFailed(c)
		return
	}

	sessionResult, err := authService.CreateCardLoginSession(services.CreateCardLoginSessionInput{
		App: app, User: user, DeviceID: deviceID, DeviceInfo: deviceInfo,
		IP: c.ClientIP(), UserAgent: c.Request.UserAgent(),
	})
	if err != nil {
		loginAudit.recordWithSQLiteWriteAdmissionHeld(user.UserID, user.Username, deviceID, "failed", "创建会话失败")
		kit.LogError(c, err, "创建会话失败", nil)
		kit.SystemError(c)
		return
	}
	writeCardLoginSuccess(cardLoginSuccessInput{
		context: c, app: app, user: user, card: card, session: sessionResult.Session,
		deviceID: deviceID, reused: isCardUsedLogin, audit: &loginAudit,
	})
}

func allowCardLogin(c *gin.Context, app *models.App) bool {
	if strings.Contains(app.LoginMode, "card") {
		return true
	}
	kit.LoginDisabled(c)
	return false
}

func allowCardLoginRate(c *gin.Context, audit *clientLoginAuditRecorder) bool {
	allowed, errMsg := checkRateLimit(c, 12*time.Second, 10)
	if allowed {
		return true
	}
	audit.recordWithSQLiteWriteAdmissionHeld("", "", "", "failed", errMsg)
	kit.RateLimitedWithMessage(c, errMsg)
	return false
}

func allowCardLoginVersion(c *gin.Context, app *models.App, clientVersion string, audit *clientLoginAuditRecorder, deviceID string) bool {
	if !app.ForceUpdate || clientVersion == "" {
		return true
	}
	if err := ValidateClientVersion(app, clientVersion); err == nil {
		return true
	} else {
		audit.recordWithSQLiteWriteAdmissionHeld("", "", deviceID, "failed", err.Error())
		kit.BusinessError(c, kit.CodeParamError, err.Error())
		return false
	}
}

func allowCardLoginDevice(c *gin.Context, authService *services.ClientAuthService, app *models.App, deviceID string, audit *clientLoginAuditRecorder) bool {
	if deviceID == "" {
		return true
	}
	isBanned, err := authService.CheckDeviceBlacklist(app.AppID, deviceID)
	if err != nil {
		audit.recordWithSQLiteWriteAdmissionHeld("", "", deviceID, "failed", clientLoginDeviceCheckFailed)
		kit.DeviceCheckFailed(c)
		return false
	}
	if isBanned {
		audit.recordWithSQLiteWriteAdmissionHeld("", "", deviceID, "failed", clientLoginDeviceBanned)
		kit.DeviceBanned(c)
		return false
	}
	return true
}

func allowCardLoginUser(c *gin.Context, app *models.App, user *models.LicenseUser, deviceID string, audit *clientLoginAuditRecorder) bool {
	if user.Status == models.UserStatusBanned {
		audit.recordWithSQLiteWriteAdmissionHeld(user.UserID, user.Username, deviceID, "failed", clientLoginAccountDisabled)
		alert.SendEvent("auth.disabled_account_login", alert.LevelWarning, "card_login_disabled:"+user.UserID, "停用账号尝试登录", "客户端卡密登录被禁用的账号", alert.Field{Key: "user_id", Value: user.UserID}, alert.Field{Key: "app_id", Value: app.AppID}, alert.Field{Key: "username", Value: user.Username})
		kit.AccountDisabled(c)
		return false
	}
	if app.BindDevice && user.DeviceID != "" && deviceID != "" && user.DeviceID != deviceID {
		allowed, checkErr := CheckDeviceUnbindLimit(app, user.UserID)
		if checkErr != nil || !allowed {
			audit.recordWithSQLiteWriteAdmissionHeld(user.UserID, user.Username, deviceID, "failed", clientLoginDeviceRebindFailed)
			kit.DeviceMismatch(c)
			return false
		}
		if unbindErr := UnbindDeviceInternal(user, app, deviceID, "auto"); unbindErr != nil {
			audit.recordWithSQLiteWriteAdmissionHeld(user.UserID, user.Username, deviceID, "failed", unbindErr.Error())
			kit.BusinessError(c, kit.CodeForbidden, unbindErr.Error())
			return false
		}
	}
	return true
}

type cardLoginSuccessInput struct {
	context  *gin.Context
	app      *models.App
	user     *models.LicenseUser
	card     *models.Card
	session  *models.Session
	deviceID string
	reused   bool
	audit    *clientLoginAuditRecorder
}

func writeCardLoginSuccess(input cardLoginSuccessInput) {
	c, app, user, card, session := input.context, input.app, input.user, input.card, input.session
	event := "card_activated"
	message := ""
	if input.reused {
		event = "card_relogin"
		message = "卡密二次登录"
	}
	kit.LogBusinessEvent(c, event, map[string]interface{}{"card_id": card.CardID, "user_id": user.UserID})
	input.audit.recordWithSQLiteWriteAdmissionHeld(user.UserID, user.Username, input.deviceID, "success", message)
	c.JSON(http.StatusOK, gin.H{"code": 100, "message": "登录成功", "data": gin.H{"token": session.SessionToken, "user_id": user.UserID, "username": user.Username, "balance_time": user.BalanceTime, "balance_points": user.BalancePoints, "is_permanent": user.IsPermanent, "is_unlimited_points": user.IsUnlimitedPoints, "heartbeat_interval": app.HeartbeatInterval, "announcements": getLoginAnnouncements(c.Request.Context(), app.AppID)}})
}
