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

// BusinessErrorCode 业务错误响应（按错误码和请求 locale 渲染）。
func BusinessErrorCode(c *gin.Context, code ErrorCode) {
	BusinessErrorWithReason(c, code, GetErrorMessage(code), GetErrorReason(code))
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

// SystemError 系统错误
func SystemError(c *gin.Context) {
	BusinessError(c, CodeSystemError, GetErrorMessage(CodeSystemError))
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

// ResetDailyLimit 今日重置次数已达上限
func ResetDailyLimit(c *gin.Context) {
	BusinessError(c, CodeResetDailyLimit, GetErrorMessage(CodeResetDailyLimit))
}
