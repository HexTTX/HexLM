/******************************************************************************
 *  File: internal/kit/response.go
 *  Description: Shared utilities for response, providing Response and related types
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

package kit

import (
	"fmt"
	"net/http"

	"hexlm/internal/i18n"

	"github.com/gin-gonic/gin"
)

// ========== HTTP 状态码定义 ==========

const (
	// 成功
	HTTPCodeSuccess = 0

	// 客户端错误 4xxx
	HTTPCodeBadRequest      = 400
	HTTPCodeUnauthorized    = 401
	HTTPCodeForbidden       = 403
	HTTPCodeNotFound        = 404
	HTTPCodeConflict        = 409
	HTTPCodeTooManyRequests = 429

	// 服务器错误 5xxx
	HTTPCodeInternalError      = 500
	HTTPCodeNotImplemented     = 501
	HTTPCodeServiceUnavailable = 503
)

// ========== 业务状态码（使用 ErrorCode 类型）==========
// 这些状态码用于业务逻辑，客户端可以根据状态码做精确处理

// ========== 统一响应格式 ==========

// Response 统一响应格式（使用 HTTP 状态码）
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// BusinessResponse 业务响应格式（使用业务状态码）
type BusinessResponse struct {
	Code    ErrorCode   `json:"code"`
	Message string      `json:"message"`
	Reason  string      `json:"reason,omitempty"` // 错误原因码，便于客户端精确处理
	Data    interface{} `json:"data,omitempty"`
}

// LocaleTemplateArg carries a safe, pre-translated template argument.
type LocaleTemplateArg struct {
	Zh string
	En string
}

const localeContextKey = "locale"

// BusinessError 业务错误响应（使用业务状态码）
func BusinessError(c *gin.Context, code ErrorCode, message string) {
	message = renderBusinessErrorMessage(c, code, message)
	c.JSON(http.StatusOK, BusinessResponse{
		Code:    code,
		Message: message,
	})
}

// BusinessErrorWithReason 业务错误响应（带错误原因）
func BusinessErrorWithReason(c *gin.Context, code ErrorCode, message string, reason string) {
	message = renderBusinessErrorMessage(c, code, message)
	c.JSON(http.StatusOK, BusinessResponse{
		Code:    code,
		Message: message,
		Reason:  reason,
	})
}

// BusinessErrorWithData 业务错误响应（带数据）
func BusinessErrorWithData(c *gin.Context, code ErrorCode, message string, data interface{}) {
	message = renderBusinessErrorMessage(c, code, message)
	c.JSON(http.StatusOK, BusinessResponse{
		Code:    code,
		Message: message,
		Data:    data,
	})
}

// BusinessErrorCode 业务错误响应（按错误码和请求 locale 渲染）。
func BusinessErrorCode(c *gin.Context, code ErrorCode) {
	BusinessErrorWithReason(c, code, GetErrorMessage(code), GetErrorReason(code))
}

// BusinessErrorTemplate renders a localized dynamic business error.
func BusinessErrorTemplate(c *gin.Context, code ErrorCode, zhTemplate, enTemplate string, args ...interface{}) {
	locale := LocaleFromContext(c)
	template := i18n.PickString(locale, zhTemplate, enTemplate)
	c.JSON(http.StatusOK, BusinessResponse{
		Code:    code,
		Message: fmt.Sprintf(template, localeTemplateArgs(locale, args)...),
		Reason:  GetErrorReason(code),
	})
}

// SetLocaleToContext stores the resolved locale in Gin context.
func SetLocaleToContext(c *gin.Context, locale interface{}) {
	c.Set(localeContextKey, locale)
}

// LocalizedArg creates a locale-aware template argument.
func LocalizedArg(zh, en string) LocaleTemplateArg {
	return LocaleTemplateArg{Zh: zh, En: en}
}

// LocaleFromContext returns the request locale, falling back to the default locale.
func LocaleFromContext(c *gin.Context) i18n.Locale {
	if c == nil {
		return i18n.DefaultLocale
	}
	if value, exists := c.Get(localeContextKey); exists {
		if locale, ok := value.(i18n.Locale); ok {
			return locale
		}
		if localeString, ok := value.(string); ok {
			return i18n.ResolveLocale(localeString)
		}
	}
	return i18n.DefaultLocale
}

func localeTemplateArgs(locale i18n.Locale, args []interface{}) []interface{} {
	if len(args) == 0 {
		return nil
	}
	result := make([]interface{}, 0, len(args))
	for _, arg := range args {
		if text, ok := arg.(LocaleTemplateArg); ok {
			result = append(result, i18n.PickString(locale, text.Zh, text.En))
			continue
		}
		result = append(result, arg)
	}
	return result
}

func renderBusinessErrorMessage(c *gin.Context, code ErrorCode, message string) string {
	locale := LocaleFromContext(c)
	if locale == i18n.DefaultLocale {
		return message
	}
	if message == "" || message == GetErrorMessage(code) {
		return GetErrorMessageForLocale(code, locale)
	}
	return message
}

// ========== 错误响应 ==========

// Error 错误响应（使用 HTTP 状态码）
func Error(c *gin.Context, code int, message string) {
	c.JSON(code, Response{
		Code:    code,
		Message: message,
	})
}

// NotFound 404 错误
func NotFound(c *gin.Context, message string) {
	Error(c, http.StatusNotFound, message)
}

// ========== 常用错误消息 ==========

const (
	// 通用错误
	MsgInvalidParams   = "参数错误"
	MsgUnauthorized    = "未授权"
	MsgForbidden       = "无权访问"
	MsgNotFound        = "资源不存在"
	MsgInternalError   = "服务器内部错误"
	MsgConflict        = "资源冲突"
	MsgTooManyRequests = "请求过于频繁"

	// 认证错误
	MsgInvalidCredentials = "账号或密码错误" // #nosec G101 -- user-facing authentication error text
	MsgTokenInvalid       = "无效的令牌"   // #nosec G101 -- user-facing authentication error text
	MsgTokenExpired       = "令牌已过期"   // #nosec G101 -- user-facing authentication error text

	// 业务错误
	MsgUserDisabled        = "账号已被禁用"
	MsgUserExpired         = "账号已过期"
	MsgDeviceMismatch      = "设备不匹配"
	MsgCardInvalid         = "卡密无效"
	MsgCardUsed            = "卡密已使用"
	MsgBalanceInsufficient = "余额不足"
)

// ========== 便捷函数 ==========

// ========== 业务错误便捷函数 ==========

// ParamError 参数错误（业务状态码）
func ParamError(c *gin.Context) {
	BusinessError(c, CodeParamError, GetErrorMessage(CodeParamError))
}

// ParamErrorWithMessage 参数错误（带自定义消息）
func ParamErrorWithMessage(c *gin.Context, message string) {
	BusinessError(c, CodeParamError, message)
}

// AppNotExist 应用不存在或已禁用
func AppNotExist(c *gin.Context) {
	BusinessError(c, CodeAppNotExist, GetErrorMessage(CodeAppNotExist))
}

// AppAuthFailed 应用认证失败
func AppAuthFailed(c *gin.Context) {
	BusinessError(c, CodeAppAuthFailed, GetErrorMessage(CodeAppAuthFailed))
}

// SystemError 系统错误
func SystemError(c *gin.Context) {
	BusinessError(c, CodeSystemError, GetErrorMessage(CodeSystemError))
}

// UserNotLogin 用户未登录
func UserNotLogin(c *gin.Context) {
	BusinessError(c, CodeUserNotLogin, GetErrorMessage(CodeUserNotLogin))
}

// OldPasswordIncorrect 旧密码不正确
func OldPasswordIncorrect(c *gin.Context) {
	BusinessError(c, CodeOldPasswordIncorrect, GetErrorMessage(CodeOldPasswordIncorrect))
}

// AccountLocked 账号已被锁定
func AccountLocked(c *gin.Context) {
	BusinessError(c, CodeAccountLocked, GetErrorMessage(CodeAccountLocked))
}

// AccountDisabled 账号已被禁用
func AccountDisabled(c *gin.Context) {
	BusinessError(c, CodeAccountDisabled, GetErrorMessage(CodeAccountDisabled))
}

// DeviceBanned 设备已被封禁
func DeviceBanned(c *gin.Context) {
	BusinessError(c, CodeDeviceBanned, GetErrorMessage(CodeDeviceBanned))
}

// DeviceCheckFailed 设备检查失败
func DeviceCheckFailed(c *gin.Context) {
	BusinessError(c, CodeDeviceCheckFailed, GetErrorMessage(CodeDeviceCheckFailed))
}

// AccountNotExist 账号不存在
func AccountNotExist(c *gin.Context) {
	BusinessError(c, CodeAccountNotExist, GetErrorMessage(CodeAccountNotExist))
}

// AccountAlreadyExist 账号已存在
func AccountAlreadyExist(c *gin.Context) {
	BusinessError(c, CodeAccountAlreadyExist, GetErrorMessage(CodeAccountAlreadyExist))
}

// EmailAlreadyRegistered 邮箱已注册
func EmailAlreadyRegistered(c *gin.Context) {
	BusinessError(c, CodeEmailAlreadyRegistered, GetErrorMessage(CodeEmailAlreadyRegistered))
}

// PhoneAlreadyRegistered 手机号已注册
func PhoneAlreadyRegistered(c *gin.Context) {
	BusinessError(c, CodePhoneAlreadyRegistered, GetErrorMessage(CodePhoneAlreadyRegistered))
}

// CannotTransferToSelf 不能转赠给自己
func CannotTransferToSelf(c *gin.Context) {
	BusinessError(c, CodeCannotTransferToSelf, GetErrorMessage(CodeCannotTransferToSelf))
}

// CardNotExist 卡密不存在
func CardNotExist(c *gin.Context) {
	BusinessError(c, CodeCardNotExist, GetErrorMessage(CodeCardNotExist))
}

// CardAlreadyUsed 卡密已使用
func CardAlreadyUsed(c *gin.Context) {
	BusinessError(c, CodeCardAlreadyUsed, GetErrorMessage(CodeCardAlreadyUsed))
}

// CardExpired 卡密已过期
func CardExpired(c *gin.Context) {
	BusinessError(c, CodeCardExpired, GetErrorMessage(CodeCardExpired))
}

// InsufficientBalance 余额不足
func InsufficientBalance(c *gin.Context) {
	BusinessError(c, CodeInsufficientBalance, GetErrorMessage(CodeInsufficientBalance))
}

// RechargeFailed 充值失败
func RechargeFailed(c *gin.Context) {
	BusinessError(c, CodeRechargeFailed, GetErrorMessage(CodeRechargeFailed))
}

// SystemInitFailed 系统初始化失败
func SystemInitFailed(c *gin.Context) {
	BusinessError(c, CodeSystemInitFailed, GetErrorMessage(CodeSystemInitFailed))
}

// RateLimitedWithMessage 请求过于频繁（带自定义消息）
func RateLimitedWithMessage(c *gin.Context, message string) {
	BusinessError(c, CodeRateLimited, message)
}

// RateLimitedWithHTTPStatus returns a semantic HTTP 429 while preserving the business error body.
func RateLimitedWithHTTPStatus(c *gin.Context, message string) {
	message = renderBusinessErrorMessage(c, CodeRateLimited, message)
	c.JSON(http.StatusTooManyRequests, BusinessResponse{
		Code:    CodeRateLimited,
		Message: message,
	})
}

// VersionNotExist 版本不存在
func VersionNotExist(c *gin.Context) {
	BusinessError(c, CodeVersionNotExist, GetErrorMessage(CodeVersionNotExist))
}

// VersionDisabled 版本已停用
func VersionDisabled(c *gin.Context) {
	BusinessError(c, CodeVersionDisabled, GetErrorMessage(CodeVersionDisabled))
}

// AccountExpired 账号已过期
func AccountExpired(c *gin.Context) {
	BusinessError(c, CodeAccountExpired, GetErrorMessage(CodeAccountExpired))
}

// RegisterDisabled 注册功能已关闭
func RegisterDisabled(c *gin.Context) {
	BusinessError(c, CodeRegisterDisabled, GetErrorMessage(CodeRegisterDisabled))
}

// LoginDisabled 登录方式未启用
func LoginDisabled(c *gin.Context) {
	BusinessError(c, CodeLoginDisabled, GetErrorMessage(CodeLoginDisabled))
}

// DeviceMismatch 设备不匹配
func DeviceMismatch(c *gin.Context) {
	BusinessError(c, CodeDeviceMismatch, GetErrorMessage(CodeDeviceMismatch))
}

// DeviceNotBound 未绑定设备
func DeviceNotBound(c *gin.Context) {
	BusinessError(c, CodeDeviceNotBound, GetErrorMessage(CodeDeviceNotBound))
}

// UserNotExist 用户不存在
func UserNotExist(c *gin.Context) {
	BusinessError(c, CodeUserNotExist, GetErrorMessage(CodeUserNotExist))
}

// EmailNotBound 未绑定邮箱
func EmailNotBound(c *gin.Context) {
	BusinessError(c, CodeEmailNotBound, GetErrorMessage(CodeEmailNotBound))
}

// PhoneNotBound 未绑定手机号
func PhoneNotBound(c *gin.Context) {
	BusinessError(c, CodePhoneNotBound, GetErrorMessage(CodePhoneNotBound))
}

// TransferTargetNotExist 转赠对象不存在
func TransferTargetNotExist(c *gin.Context) {
	BusinessError(c, CodeTransferTargetNotExist, GetErrorMessage(CodeTransferTargetNotExist))
}

// TransferTargetBanned 转赠对象已被封禁
func TransferTargetBanned(c *gin.Context) {
	BusinessError(c, CodeTransferTargetBanned, GetErrorMessage(CodeTransferTargetBanned))
}

// CardNotForRecharge 卡密不支持充值
func CardNotForRecharge(c *gin.Context) {
	BusinessError(c, CodeCardNotForRecharge, GetErrorMessage(CodeCardNotForRecharge))
}

// ResetTokenExpired 重置令牌已过期
func ResetTokenExpired(c *gin.Context) {
	BusinessError(c, CodeResetTokenExpired, GetErrorMessage(CodeResetTokenExpired))
}

// VerificationDailyLimit 今日验证码次数已达上限
func VerificationDailyLimit(c *gin.Context) {
	BusinessError(c, CodeVerificationDailyLimit, GetErrorMessage(CodeVerificationDailyLimit))
}

// SecurityAnswerWrong 密保答案错误
func SecurityAnswerWrong(c *gin.Context) {
	BusinessError(c, CodeSecurityAnswerWrong, GetErrorMessage(CodeSecurityAnswerWrong))
}

// VerificationSceneDisabled 当前场景未启用验证码
func VerificationSceneDisabled(c *gin.Context) {
	BusinessError(c, CodeVerificationSceneDisabled, GetErrorMessage(CodeVerificationSceneDisabled))
}

// EmailFormatError 邮箱格式不正确
func EmailFormatError(c *gin.Context) {
	BusinessError(c, CodeEmailFormatError, GetErrorMessage(CodeEmailFormatError))
}

// PhoneFormatError 手机号格式不正确
func PhoneFormatError(c *gin.Context) {
	BusinessError(c, CodePhoneFormatError, GetErrorMessage(CodePhoneFormatError))
}

// EmailVerifyDisabled 邮箱验证码未启用
func EmailVerifyDisabled(c *gin.Context) {
	BusinessError(c, CodeEmailVerifyDisabled, GetErrorMessage(CodeEmailVerifyDisabled))
}

// SmsVerifyDisabled 短信验证码未启用
func SmsVerifyDisabled(c *gin.Context) {
	BusinessError(c, CodeSmsVerifyDisabled, GetErrorMessage(CodeSmsVerifyDisabled))
}

// TransferFailed 转赠失败
func TransferFailed(c *gin.Context) {
	BusinessError(c, CodeTransferFailed, GetErrorMessage(CodeTransferFailed))
}

// DeductFailed 扣费失败
func DeductFailed(c *gin.Context) {
	BusinessError(c, CodeDeductFailed, GetErrorMessage(CodeDeductFailed))
}

// UnbindFailed 解绑失败
func UnbindFailed(c *gin.Context) {
	BusinessError(c, CodeUnbindFailed, GetErrorMessage(CodeUnbindFailed))
}

// NonceUsed 请求已被使用
func NonceUsed(c *gin.Context) {
	BusinessError(c, CodeNonceUsed, GetErrorMessage(CodeNonceUsed))
}

// TimestampExpired 时间戳已过期
func TimestampExpired(c *gin.Context) {
	BusinessError(c, CodeTimestampExpired, GetErrorMessage(CodeTimestampExpired))
}

// ResetDailyLimit 今日重置次数已达上限
func ResetDailyLimit(c *gin.Context) {
	BusinessError(c, CodeResetDailyLimit, GetErrorMessage(CodeResetDailyLimit))
}

// NoVerificationMethod 无可用的验证方式
func NoVerificationMethod(c *gin.Context) {
	BusinessError(c, CodeNoVerificationMethod, GetErrorMessage(CodeNoVerificationMethod))
}

// TooFrequent 操作过于频繁
func TooFrequent(c *gin.Context) {
	BusinessError(c, CodeTooFrequent, GetErrorMessage(CodeTooFrequent))
}

// VerifyFailed 验证失败
func VerifyFailed(c *gin.Context) {
	BusinessError(c, CodeVerifyFailed, GetErrorMessage(CodeVerifyFailed))
}

// SendFailedWithError 发送失败（带错误信息）
func SendFailedWithError(c *gin.Context, err error) {
	// Provider errors may contain credentials, recipient data or internal
	// topology. Keep the public contract stable and generic; callers can log
	// the wrapped error through their internal error path.
	BusinessError(c, CodeSendFailed, GetErrorMessage(CodeSendFailed))
}

// DataSizeExceeded 数据超出大小限制
func DataSizeExceeded(c *gin.Context) {
	BusinessError(c, CodeDataSizeExceeded, GetErrorMessage(CodeDataSizeExceeded))
}

// AccountNameNotExist 账号名称不存在
func AccountNameNotExist(c *gin.Context) {
	BusinessError(c, CodeAccountNameNotExist, GetErrorMessage(CodeAccountNameNotExist))
}

// SecurityAnswerRequired 请提供密保答案
func SecurityAnswerRequired(c *gin.Context) {
	BusinessError(c, CodeSecurityAnswerRequired, GetErrorMessage(CodeSecurityAnswerRequired))
}

// ResetCodeInvalid 重置码错误或已过期
func ResetCodeInvalid(c *gin.Context) {
	BusinessError(c, CodeResetCodeInvalid, GetErrorMessage(CodeResetCodeInvalid))
}

// UnsupportedVerification 不支持的验证方式
func UnsupportedVerification(c *gin.Context) {
	BusinessError(c, CodeUnsupportedVerification, GetErrorMessage(CodeUnsupportedVerification))
}

// EmailPhoneNotExist 邮箱/手机不存在
func EmailPhoneNotExist(c *gin.Context) {
	BusinessError(c, CodeEmailPhoneNotExist, GetErrorMessage(CodeEmailPhoneNotExist))
}

// UnbindQuotaExhausted 解绑次数已用完
func UnbindQuotaExhausted(c *gin.Context) {
	BusinessError(c, CodeUnbindQuotaExhausted, GetErrorMessage(CodeUnbindQuotaExhausted))
}

// DataNotExist 数据不存在
func DataNotExist(c *gin.Context) {
	BusinessError(c, CodeDataNotExist, GetErrorMessage(CodeDataNotExist))
}

// VerifyCodeInvalid 验证码错误或已过期
func VerifyCodeInvalid(c *gin.Context) {
	BusinessErrorTemplate(c, CodeVerificationCodeError, "验证码错误或已过期", "Verification code is invalid or expired")
}

// ResetTokenInvalid 重置令牌无效
func ResetTokenInvalid(c *gin.Context) {
	BusinessError(c, CodeResetTokenInvalid, GetErrorMessage(CodeResetTokenInvalid))
}

// StorageQuotaExhausted 存储配额已用完
func StorageQuotaExhausted(c *gin.Context) {
	BusinessError(c, CodeStorageQuotaExhausted, GetErrorMessage(CodeStorageQuotaExhausted))
}

// CardInvalidForUser 卡密无效或不属于该用户
func CardInvalidForUser(c *gin.Context) {
	BusinessErrorTemplate(c, CodeCardInvalid, "卡密无效或不属于该用户", "Card is invalid or does not belong to this user")
}
