/******************************************************************************
 *  File: internal/kit/errors.go
 *  Description: Shared utilities for errors, providing ErrorCode and related types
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
	"errors"
	"fmt"
	"net/http"
	"sync"
)

// ErrorCode 统一状态码
type ErrorCode int

const (
	// ========== 通用状态码（100-199）==========
	CodeSuccess          ErrorCode = 100
	CodeParamError       ErrorCode = 101
	CodeSystemError      ErrorCode = 102
	CodeNotFound         ErrorCode = 103
	CodeForbidden        ErrorCode = 104
	CodeConflict         ErrorCode = 105
	CodeSignFailed       ErrorCode = 106 // 签名验证失败
	CodeAppNotExist      ErrorCode = 107 // 应用不存在或已禁用
	CodeAppAuthFailed    ErrorCode = 108 // 应用认证失败
	CodeRateLimited      ErrorCode = 109 // 请求过于频繁
	CodeVersionNotExist  ErrorCode = 110 // 版本不存在
	CodeVersionDisabled  ErrorCode = 111 // 版本已停用
	CodeNonceUsed        ErrorCode = 112 // 请求已被使用(防重放)
	CodeTimestampExpired ErrorCode = 113 // 时间戳已过期
	CodeRequestTooLarge  ErrorCode = 114 // 请求体过大

	// ========== 认证相关（200-299）==========
	CodeUserNotLogin            ErrorCode = 200
	CodeUsernameOrPasswordError ErrorCode = 201
	CodeOldPasswordIncorrect    ErrorCode = 202
	CodeAccountLocked           ErrorCode = 203
	CodeAccountDisabled         ErrorCode = 204 // 账号已被禁用
	CodeTokenExpired            ErrorCode = 205
	CodeTokenInvalid            ErrorCode = 206
	CodeSessionExpired          ErrorCode = 207 // 会话无效或已过期
	CodeAccountExpired          ErrorCode = 208 // 账号已过期
	CodeRegisterDisabled        ErrorCode = 209 // 注册功能已关闭
	CodeLoginDisabled           ErrorCode = 210 // 登录方式未启用
	CodeResetDailyLimit         ErrorCode = 211 // 今日重置次数已达上限
	CodeNoVerificationMethod    ErrorCode = 212 // 无可用的验证方式

	// ========== 设备相关（300-399）==========
	CodeDeviceBanned        ErrorCode = 300
	CodeDeviceCheckFailed   ErrorCode = 301
	CodeDeviceLimitExceeded ErrorCode = 302 // 设备数量超限
	CodeDeviceBound         ErrorCode = 303 // 设备已被绑定
	CodeDeviceMismatch      ErrorCode = 304 // 设备不匹配
	CodeDeviceNotBound      ErrorCode = 305 // 未绑定设备

	// ========== 账号相关（400-499）==========
	CodeAccountNotExist        ErrorCode = 400
	CodeAccountAlreadyExist    ErrorCode = 401
	CodeEmailAlreadyRegistered ErrorCode = 402
	CodePhoneAlreadyRegistered ErrorCode = 403
	CodeEmailOrPhoneNotExist   ErrorCode = 404
	CodeCannotTransferToSelf   ErrorCode = 405
	CodeUserNotExist           ErrorCode = 406 // 用户不存在
	CodeEmailNotBound          ErrorCode = 407 // 未绑定邮箱
	CodePhoneNotBound          ErrorCode = 408 // 未绑定手机号
	CodeTransferTargetNotExist ErrorCode = 409 // 转赠对象不存在
	CodeTransferTargetBanned   ErrorCode = 410 // 转赠对象已被封禁

	// ========== 卡密相关（500-599）==========
	CodeCardNotExist       ErrorCode = 500
	CodeCardAlreadyUsed    ErrorCode = 501
	CodeCardExpired        ErrorCode = 502
	CodeCardTypeMismatch   ErrorCode = 503 // 卡密类型不匹配
	CodeCardInvalid        ErrorCode = 504 // 卡密无效
	CodeCardNotForRecharge ErrorCode = 505 // 卡密不支持充值

	// ========== 验证码相关（600-699）==========
	CodeVerificationCodeError       ErrorCode = 600
	CodeVerificationCodeExpired     ErrorCode = 601
	CodeVerificationCodeTooFrequent ErrorCode = 602
	CodeResetTokenInvalid           ErrorCode = 603 // 重置令牌无效
	CodeResetTokenExpired           ErrorCode = 604 // 重置令牌已过期
	CodeVerificationDailyLimit      ErrorCode = 605 // 今日验证码次数已达上限
	CodeSecurityAnswerWrong         ErrorCode = 606 // 密保答案错误
	CodeVerificationSceneDisabled   ErrorCode = 607 // 当前场景未启用验证码
	CodeEmailFormatError            ErrorCode = 608 // 邮箱格式不正确
	CodePhoneFormatError            ErrorCode = 609 // 手机号格式不正确
	CodeEmailVerifyDisabled         ErrorCode = 610 // 邮箱验证码未启用
	CodeSmsVerifyDisabled           ErrorCode = 611 // 短信验证码未启用

	// ========== 订单相关（700-749）==========
	CodeOrderNotFound    ErrorCode = 700
	CodeOrderExpired     ErrorCode = 701
	CodeOrderAlreadyPaid ErrorCode = 702
	CodeOrderCancelled   ErrorCode = 703
	CodePaymentFailed    ErrorCode = 704
	CodeRefundFailed     ErrorCode = 705

	// ========== 支付限额相关（750-799）==========
	CodeAmountTooSmall       ErrorCode = 750
	CodeAmountTooLarge       ErrorCode = 751
	CodeDailyLimitExceeded   ErrorCode = 752
	CodeChannelLimitExceeded ErrorCode = 753

	// ========== 业务逻辑（800-899）==========
	CodeInsufficientBalance     ErrorCode = 800
	CodeTrialLimitReached       ErrorCode = 801
	CodeRechargeFailed          ErrorCode = 802
	CodeDeliveryFailed          ErrorCode = 803
	CodeUnbindQuotaExhausted    ErrorCode = 804 // 解绑次数已用完
	CodeStorageQuotaExhausted   ErrorCode = 805 // 存储配额已用完
	CodeDataNotExist            ErrorCode = 806 // 数据不存在
	CodeTransferFailed          ErrorCode = 807 // 转赠失败
	CodeDeductFailed            ErrorCode = 808 // 扣费失败
	CodeUnbindFailed            ErrorCode = 809 // 解绑失败
	CodeTooFrequent             ErrorCode = 810 // 操作过于频繁
	CodeVerifyFailed            ErrorCode = 811 // 验证失败
	CodeSendFailed              ErrorCode = 812 // 发送失败
	CodeDataSizeExceeded        ErrorCode = 813 // 数据超出大小限制
	CodeAccountNameNotExist     ErrorCode = 814 // 账号名称不存在
	CodeSecurityAnswerRequired  ErrorCode = 815 // 请提供密保答案
	CodeResetCodeInvalid        ErrorCode = 816 // 重置码错误或已过期
	CodeUnsupportedVerification ErrorCode = 817 // 不支持的验证方式
	CodeEmailPhoneNotExist      ErrorCode = 818 // 邮箱/手机不存在

	// ========== 系统配置（900-999）==========
	CodeSystemInitFailed      ErrorCode = 900
	CodeConfigMismatch        ErrorCode = 901
	CodeMaintenance           ErrorCode = 902
	CodeVersionTooLow         ErrorCode = 903 // 版本过低
	CodeVersionConfigMismatch ErrorCode = 904 // 版本配置不一致
	CodeConfigNotFound        ErrorCode = 905 // 配置不存在
)

// ErrorMsg 状态信息映射
var errorMsgs = map[ErrorCode]string{ // #nosec G101 -- user-facing error message mapping, not credentials
	// 通用状态码（100-199）
	CodeSuccess:          "成功",
	CodeParamError:       "参数错误",
	CodeSystemError:      "系统错误",
	CodeNotFound:         "资源不存在",
	CodeForbidden:        "无权限访问",
	CodeConflict:         "资源冲突",
	CodeSignFailed:       "签名验证失败",
	CodeAppNotExist:      "应用不存在或已禁用",
	CodeAppAuthFailed:    "应用认证失败",
	CodeRateLimited:      "请求过于频繁",
	CodeVersionNotExist:  "版本不存在",
	CodeVersionDisabled:  "版本已停用",
	CodeNonceUsed:        "请求已被使用",
	CodeTimestampExpired: "时间戳已过期",
	CodeRequestTooLarge:  "请求体过大",

	// 认证相关（200-299）
	CodeUserNotLogin:            "用户未登录",
	CodeUsernameOrPasswordError: "用户名或密码错误",
	CodeOldPasswordIncorrect:    "旧密码不正确",
	CodeAccountLocked:           "账号已被锁定",
	CodeAccountDisabled:         "账号已被禁用",
	CodeTokenExpired:            "登录已过期",
	CodeTokenInvalid:            "无效的登录凭证",
	CodeSessionExpired:          "会话无效或已过期",
	CodeAccountExpired:          "账号已过期",
	CodeRegisterDisabled:        "注册功能已关闭",
	CodeLoginDisabled:           "登录方式未启用",
	CodeResetDailyLimit:         "今日重置次数已达上限",
	CodeNoVerificationMethod:    "无可用的验证方式",

	// 设备相关（300-399）
	CodeDeviceBanned:        "设备已被封禁",
	CodeDeviceCheckFailed:   "设备检查失败",
	CodeDeviceLimitExceeded: "设备数量超限",
	CodeDeviceBound:         "设备已被绑定",
	CodeDeviceMismatch:      "设备不匹配",
	CodeDeviceNotBound:      "未绑定设备",

	// 账号相关（400-499）
	CodeAccountNotExist:        "账号不存在",
	CodeAccountAlreadyExist:    "账号已存在",
	CodeEmailAlreadyRegistered: "邮箱已注册",
	CodePhoneAlreadyRegistered: "手机号已注册",
	CodeEmailOrPhoneNotExist:   "邮箱/手机不存在",
	CodeCannotTransferToSelf:   "不能转赠给自己",
	CodeUserNotExist:           "用户不存在",
	CodeEmailNotBound:          "未绑定邮箱",
	CodePhoneNotBound:          "未绑定手机号",
	CodeTransferTargetNotExist: "转赠对象不存在",
	CodeTransferTargetBanned:   "转赠对象已被封禁",

	// 卡密相关（500-599）
	CodeCardNotExist:       "卡密不存在",
	CodeCardAlreadyUsed:    "卡密已使用",
	CodeCardExpired:        "卡密已过期",
	CodeCardTypeMismatch:   "卡密类型不匹配",
	CodeCardInvalid:        "卡密无效",
	CodeCardNotForRecharge: "卡密不支持充值",

	// 验证码相关（600-699）
	CodeVerificationCodeError:       "验证码错误",
	CodeVerificationCodeExpired:     "验证码已过期",
	CodeVerificationCodeTooFrequent: "验证码发送过于频繁",
	CodeResetTokenInvalid:           "重置令牌无效",
	CodeResetTokenExpired:           "重置令牌已过期",
	CodeVerificationDailyLimit:      "今日验证码次数已达上限",
	CodeSecurityAnswerWrong:         "密保答案错误",
	CodeVerificationSceneDisabled:   "当前场景未启用验证码",
	CodeEmailFormatError:            "邮箱格式不正确",
	CodePhoneFormatError:            "手机号格式不正确",
	CodeEmailVerifyDisabled:         "邮箱验证码未启用",
	CodeSmsVerifyDisabled:           "短信验证码未启用",

	// 订单相关（700-749）
	CodeOrderNotFound:    "订单不存在",
	CodeOrderExpired:     "订单已过期",
	CodeOrderAlreadyPaid: "订单已支付",
	CodeOrderCancelled:   "订单已取消",
	CodePaymentFailed:    "支付失败",
	CodeRefundFailed:     "退款失败",

	// 支付限额相关（750-799）
	CodeAmountTooSmall:       "支付金额低于最小限额",
	CodeAmountTooLarge:       "支付金额超过单笔限额",
	CodeDailyLimitExceeded:   "已超过每日支付限额",
	CodeChannelLimitExceeded: "支付渠道已达每日限额",

	// 业务逻辑（800-899）
	CodeInsufficientBalance:     "余额不足",
	CodeTrialLimitReached:       "试用次数已达上限",
	CodeRechargeFailed:          "充值失败",
	CodeDeliveryFailed:          "发货失败",
	CodeUnbindQuotaExhausted:    "解绑次数已用完",
	CodeStorageQuotaExhausted:   "存储配额已用完",
	CodeDataNotExist:            "数据不存在",
	CodeTransferFailed:          "转赠失败",
	CodeDeductFailed:            "扣费失败",
	CodeUnbindFailed:            "解绑失败",
	CodeTooFrequent:             "操作过于频繁",
	CodeVerifyFailed:            "验证失败",
	CodeSendFailed:              "发送失败",
	CodeDataSizeExceeded:        "数据超出大小限制",
	CodeAccountNameNotExist:     "账号名称不存在",
	CodeSecurityAnswerRequired:  "请提供密保答案",
	CodeResetCodeInvalid:        "重置码错误或已过期",
	CodeUnsupportedVerification: "不支持的验证方式",
	CodeEmailPhoneNotExist:      "邮箱/手机不存在",

	// 系统配置（900-999）
	CodeSystemInitFailed:      "系统初始化失败",
	CodeConfigMismatch:        "配置不一致",
	CodeMaintenance:           "系统维护中",
	CodeVersionTooLow:         "版本过低，需要更新",
	CodeVersionConfigMismatch: "版本配置不一致",
	CodeConfigNotFound:        "配置不存在",
}

var errorMsgsMu sync.RWMutex

// AppError 应用错误
type AppError struct {
	Code       ErrorCode `json:"code"`
	Message    string    `json:"message"`
	Reason     string    `json:"reason,omitempty"` // 错误原因（用于国际化）
	HTTPStatus int       `json:"-"`                // HTTP 状态码
	Err        error     `json:"-"`                // 原始错误
}

// Error 实现error接口
func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%d] %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

// Unwrap 实现errors.Unwrap接口
func (e *AppError) Unwrap() error {
	return e.Err
}

// WithReason 设置错误原因
func (e *AppError) WithReason(reason string) *AppError {
	if e == nil {
		return nil
	}
	copy := *e
	copy.Reason = reason
	return &copy
}

// WithError 设置原始错误
func (e *AppError) WithError(err error) *AppError {
	if e == nil {
		return nil
	}
	copy := *e
	copy.Err = err
	return &copy
}

// WithMessage 设置自定义消息
func (e *AppError) WithMessage(msg string) *AppError {
	if e == nil {
		return nil
	}
	copy := *e
	copy.Message = msg
	return &copy
}

// HTTPStatusCode 获取 HTTP 状态码
func (e *AppError) HTTPStatusCode() int {
	if e.HTTPStatus > 0 {
		return e.HTTPStatus
	}
	return ErrorCodeToHTTPStatus(e.Code)
}

// NewAppError 创建应用错误
func NewAppError(code ErrorCode, err error) *AppError {
	errorMsgsMu.RLock()
	msg, ok := errorMsgs[code]
	errorMsgsMu.RUnlock()
	if !ok {
		msg = "未知错误"
	}
	return &AppError{
		Code:       code,
		Message:    msg,
		HTTPStatus: ErrorCodeToHTTPStatus(code),
		Err:        err,
	}
}

// NewAppErrorWithMessage 创建带自定义消息的应用错误
func NewAppErrorWithMessage(code ErrorCode, message string, err error) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		HTTPStatus: ErrorCodeToHTTPStatus(code),
		Err:        err,
	}
}

// NewAppErrorWithReason 创建带原因的应用错误
func NewAppErrorWithReason(code ErrorCode, reason string, err error) *AppError {
	errorMsgsMu.RLock()
	msg, ok := errorMsgs[code]
	errorMsgsMu.RUnlock()
	if !ok {
		msg = "未知错误"
	}
	return &AppError{
		Code:       code,
		Message:    msg,
		Reason:     reason,
		HTTPStatus: ErrorCodeToHTTPStatus(code),
		Err:        err,
	}
}

// ErrorCodeToHTTPStatus 状态码到 HTTP 状态码的映射
func ErrorCodeToHTTPStatus(code ErrorCode) int {
	switch {
	// 成功
	case code == CodeSuccess:
		return http.StatusOK
	case code == CodeRequestTooLarge:
		return http.StatusRequestEntityTooLarge

	// 400 Bad Request - 参数/格式错误
	case code == CodeParamError || code == CodeSignFailed || code == CodeNonceUsed || code == CodeTimestampExpired:
		return http.StatusBadRequest
	case code >= 600 && code < 700: // 验证码相关
		return http.StatusBadRequest
	case code >= 500 && code < 600: // 卡密相关
		return http.StatusBadRequest
	case code >= 750 && code < 800: // 支付限额
		return http.StatusBadRequest
	case code == CodeCannotTransferToSelf || code == CodeTransferTargetNotExist:
		return http.StatusBadRequest
	case code == CodeDeviceNotBound || code == CodeDeviceMismatch:
		return http.StatusBadRequest

	// 401 Unauthorized - 认证失败
	case code == CodeUserNotLogin || code == CodeTokenExpired || code == CodeTokenInvalid || code == CodeSessionExpired:
		return http.StatusUnauthorized
	case code == CodeAppAuthFailed || code == CodeAppNotExist:
		return http.StatusUnauthorized
	case code == CodeUsernameOrPasswordError || code == CodeOldPasswordIncorrect:
		return http.StatusUnauthorized

	// 403 Forbidden - 权限不足/禁止访问
	case code == CodeForbidden:
		return http.StatusForbidden
	case code == CodeAccountLocked || code == CodeAccountDisabled || code == CodeAccountExpired:
		return http.StatusForbidden
	case code == CodeDeviceBanned:
		return http.StatusForbidden
	case code == CodeRegisterDisabled || code == CodeLoginDisabled:
		return http.StatusForbidden
	case code == CodeResetDailyLimit || code == CodeNoVerificationMethod:
		return http.StatusForbidden
	case code == CodeInsufficientBalance || code == CodeTrialLimitReached:
		return http.StatusForbidden
	case code == CodeUnbindQuotaExhausted || code == CodeVerificationDailyLimit:
		return http.StatusForbidden
	case code == CodeTransferTargetBanned:
		return http.StatusForbidden
	case code == CodeVersionDisabled:
		return http.StatusForbidden

	// 404 Not Found - 资源不存在
	case code == CodeNotFound:
		return http.StatusNotFound
	case code == CodeAccountNotExist || code == CodeUserNotExist:
		return http.StatusNotFound
	case code == CodeCardNotExist || code == CodeOrderNotFound:
		return http.StatusNotFound
	case code == CodeDataNotExist || code == CodeVersionNotExist:
		return http.StatusNotFound
	case code == CodeConfigNotFound:
		return http.StatusNotFound

	// 409 Conflict - 资源冲突
	case code == CodeConflict:
		return http.StatusConflict
	case code == CodeAccountAlreadyExist || code == CodeEmailAlreadyRegistered || code == CodePhoneAlreadyRegistered:
		return http.StatusConflict
	case code == CodeOrderAlreadyPaid:
		return http.StatusConflict

	// 429 Too Many Requests - 请求过于频繁
	case code == CodeRateLimited || code == CodeVerificationCodeTooFrequent:
		return http.StatusTooManyRequests

	// 426 Upgrade Required - 需要升级
	case code == CodeVersionTooLow:
		return http.StatusUpgradeRequired

	// 500 Internal Server Error - 服务器错误
	case code == CodeSystemError || code == CodeSystemInitFailed:
		return http.StatusInternalServerError
	case code == CodeRechargeFailed || code == CodeDeliveryFailed || code == CodeTransferFailed:
		return http.StatusInternalServerError
	case code == CodeDeductFailed || code == CodeUnbindFailed:
		return http.StatusInternalServerError
	case code == CodeDeviceCheckFailed:
		return http.StatusInternalServerError

	// 503 Service Unavailable - 服务不可用
	case code == CodeMaintenance:
		return http.StatusServiceUnavailable

	default:
		// 根据状态码范围判断
		if code >= 100 && code < 200 {
			return http.StatusOK
		}
		return http.StatusBadRequest
	}
}

// GetErrorMessage 获取错误信息
func GetErrorMessage(code ErrorCode) string {
	errorMsgsMu.RLock()
	defer errorMsgsMu.RUnlock()
	if msg, ok := errorMsgs[code]; ok {
		return msg
	}
	return "未知错误"
}

// SetErrorMessage 设置错误信息（用于国际化等场景）
func SetErrorMessage(code ErrorCode, message string) {
	errorMsgsMu.Lock()
	defer errorMsgsMu.Unlock()
	errorMsgs[code] = message
}

// 预定义的错误实例
var (
	// 通用状态码（100-199）
	ErrSuccess          = NewAppError(CodeSuccess, nil)
	ErrParamError       = NewAppError(CodeParamError, nil)
	ErrSystemError      = NewAppError(CodeSystemError, nil)
	ErrNotFound         = NewAppError(CodeNotFound, nil)
	ErrForbidden        = NewAppError(CodeForbidden, nil)
	ErrConflict         = NewAppError(CodeConflict, nil)
	ErrSignFailed       = NewAppError(CodeSignFailed, nil)
	ErrAppNotExist      = NewAppError(CodeAppNotExist, nil)
	ErrAppAuthFailed    = NewAppError(CodeAppAuthFailed, nil)
	ErrRateLimited      = NewAppError(CodeRateLimited, nil)
	ErrVersionNotExist  = NewAppError(CodeVersionNotExist, nil)
	ErrVersionDisabled  = NewAppError(CodeVersionDisabled, nil)
	ErrNonceUsed        = NewAppError(CodeNonceUsed, nil)
	ErrTimestampExpired = NewAppError(CodeTimestampExpired, nil)

	// 认证相关（200-299）
	ErrUserNotLogin            = NewAppError(CodeUserNotLogin, nil)
	ErrUsernameOrPasswordError = NewAppError(CodeUsernameOrPasswordError, nil)
	ErrOldPasswordIncorrect    = NewAppError(CodeOldPasswordIncorrect, nil)
	ErrAccountLocked           = NewAppError(CodeAccountLocked, nil)
	ErrAccountDisabled         = NewAppError(CodeAccountDisabled, nil)
	ErrTokenExpired            = NewAppError(CodeTokenExpired, nil)
	ErrTokenInvalid            = NewAppError(CodeTokenInvalid, nil)
	ErrSessionExpired          = NewAppError(CodeSessionExpired, nil)
	ErrAccountExpired          = NewAppError(CodeAccountExpired, nil)
	ErrRegisterDisabled        = NewAppError(CodeRegisterDisabled, nil)
	ErrLoginDisabled           = NewAppError(CodeLoginDisabled, nil)
	ErrResetDailyLimit         = NewAppError(CodeResetDailyLimit, nil)
	ErrNoVerificationMethod    = NewAppError(CodeNoVerificationMethod, nil)

	// 设备相关（300-399）
	ErrDeviceBanned        = NewAppError(CodeDeviceBanned, nil)
	ErrDeviceCheckFailed   = NewAppError(CodeDeviceCheckFailed, nil)
	ErrDeviceLimitExceeded = NewAppError(CodeDeviceLimitExceeded, nil)
	ErrDeviceBound         = NewAppError(CodeDeviceBound, nil)
	ErrDeviceMismatch      = NewAppError(CodeDeviceMismatch, nil)
	ErrDeviceNotBound      = NewAppError(CodeDeviceNotBound, nil)

	// 账号相关（400-499）
	ErrAccountNotExist        = NewAppError(CodeAccountNotExist, nil)
	ErrAccountAlreadyExist    = NewAppError(CodeAccountAlreadyExist, nil)
	ErrEmailAlreadyRegistered = NewAppError(CodeEmailAlreadyRegistered, nil)
	ErrPhoneAlreadyRegistered = NewAppError(CodePhoneAlreadyRegistered, nil)
	ErrEmailOrPhoneNotExist   = NewAppError(CodeEmailOrPhoneNotExist, nil)
	ErrCannotTransferToSelf   = NewAppError(CodeCannotTransferToSelf, nil)
	ErrUserNotExist           = NewAppError(CodeUserNotExist, nil)
	ErrEmailNotBound          = NewAppError(CodeEmailNotBound, nil)
	ErrPhoneNotBound          = NewAppError(CodePhoneNotBound, nil)
	ErrTransferTargetNotExist = NewAppError(CodeTransferTargetNotExist, nil)
	ErrTransferTargetBanned   = NewAppError(CodeTransferTargetBanned, nil)

	// 卡密相关（500-599）
	ErrCardNotExist       = NewAppError(CodeCardNotExist, nil)
	ErrCardAlreadyUsed    = NewAppError(CodeCardAlreadyUsed, nil)
	ErrCardExpired        = NewAppError(CodeCardExpired, nil)
	ErrCardTypeMismatch   = NewAppError(CodeCardTypeMismatch, nil)
	ErrCardInvalid        = NewAppError(CodeCardInvalid, nil)
	ErrCardNotForRecharge = NewAppError(CodeCardNotForRecharge, nil)

	// 验证码相关（600-699）
	ErrVerificationCodeError       = NewAppError(CodeVerificationCodeError, nil)
	ErrVerificationCodeExpired     = NewAppError(CodeVerificationCodeExpired, nil)
	ErrVerificationCodeTooFrequent = NewAppError(CodeVerificationCodeTooFrequent, nil)
	ErrResetTokenInvalid           = NewAppError(CodeResetTokenInvalid, nil)
	ErrResetTokenExpired           = NewAppError(CodeResetTokenExpired, nil)
	ErrVerificationDailyLimit      = NewAppError(CodeVerificationDailyLimit, nil)
	ErrSecurityAnswerWrong         = NewAppError(CodeSecurityAnswerWrong, nil)
	ErrVerificationSceneDisabled   = NewAppError(CodeVerificationSceneDisabled, nil)
	ErrEmailFormatError            = NewAppError(CodeEmailFormatError, nil)
	ErrPhoneFormatError            = NewAppError(CodePhoneFormatError, nil)
	ErrEmailVerifyDisabled         = NewAppError(CodeEmailVerifyDisabled, nil)
	ErrSmsVerifyDisabled           = NewAppError(CodeSmsVerifyDisabled, nil)

	// 订单相关（700-799）
	ErrOrderNotFound    = NewAppError(CodeOrderNotFound, nil)
	ErrOrderExpired     = NewAppError(CodeOrderExpired, nil)
	ErrOrderAlreadyPaid = NewAppError(CodeOrderAlreadyPaid, nil)
	ErrOrderCancelled   = NewAppError(CodeOrderCancelled, nil)
	ErrPaymentFailed    = NewAppError(CodePaymentFailed, nil)
	ErrRefundFailed     = NewAppError(CodeRefundFailed, nil)

	// 支付限额相关（750-799）
	ErrAmountTooSmall       = NewAppError(CodeAmountTooSmall, nil)
	ErrAmountTooLarge       = NewAppError(CodeAmountTooLarge, nil)
	ErrDailyLimitExceeded   = NewAppError(CodeDailyLimitExceeded, nil)
	ErrChannelLimitExceeded = NewAppError(CodeChannelLimitExceeded, nil)

	// 业务逻辑（800-899）
	ErrInsufficientBalance   = NewAppError(CodeInsufficientBalance, nil)
	ErrTrialLimitReached     = NewAppError(CodeTrialLimitReached, nil)
	ErrRechargeFailed        = NewAppError(CodeRechargeFailed, nil)
	ErrDeliveryFailed        = NewAppError(CodeDeliveryFailed, nil)
	ErrUnbindQuotaExhausted  = NewAppError(CodeUnbindQuotaExhausted, nil)
	ErrStorageQuotaExhausted = NewAppError(CodeStorageQuotaExhausted, nil)
	ErrDataNotExist          = NewAppError(CodeDataNotExist, nil)
	ErrTransferFailed        = NewAppError(CodeTransferFailed, nil)
	ErrDeductFailed          = NewAppError(CodeDeductFailed, nil)
	ErrUnbindFailed          = NewAppError(CodeUnbindFailed, nil)

	// 系统配置（900-999）
	ErrSystemInitFailed      = NewAppError(CodeSystemInitFailed, nil)
	ErrConfigMismatch        = NewAppError(CodeConfigMismatch, nil)
	ErrMaintenance           = NewAppError(CodeMaintenance, nil)
	ErrVersionTooLow         = NewAppError(CodeVersionTooLow, nil)
	ErrVersionConfigMismatch = NewAppError(CodeVersionConfigMismatch, nil)
	ErrConfigNotFound        = NewAppError(CodeConfigNotFound, nil)
)

// ========== 错误原因常量 ==========
// 用于客户端精确区分错误类型，便于国际化处理
const (
	// 通用错误原因
	ReasonInvalidParams = "INVALID_PARAMS"
	ReasonSystemError   = "SYSTEM_ERROR"
	ReasonNotFound      = "NOT_FOUND"
	ReasonForbidden     = "FORBIDDEN"
	ReasonConflict      = "CONFLICT"

	// 认证相关
	ReasonAppAuthFailed      = "APP_AUTH_FAILED"
	ReasonTokenExpired       = "TOKEN_EXPIRED"
	ReasonTokenInvalid       = "TOKEN_INVALID"
	ReasonUserNotLogin       = "USER_NOT_LOGIN"
	ReasonUsernameOrPassword = "USERNAME_OR_PASSWORD_ERROR"
	ReasonOldPasswordWrong   = "OLD_PASSWORD_WRONG"
	ReasonAccountLocked      = "ACCOUNT_LOCKED"
	ReasonAccountDisabled    = "ACCOUNT_DISABLED"

	// 账号相关
	ReasonAccountNotExist      = "ACCOUNT_NOT_EXIST"
	ReasonAccountExists        = "ACCOUNT_EXISTS"
	ReasonEmailRegistered      = "EMAIL_REGISTERED"
	ReasonPhoneRegistered      = "PHONE_REGISTERED"
	ReasonEmailOrPhoneNotExist = "EMAIL_OR_PHONE_NOT_EXIST"

	// 设备相关
	ReasonDeviceBanned      = "DEVICE_BANNED"
	ReasonDeviceCheckFailed = "DEVICE_CHECK_FAILED"
	ReasonDeviceMismatch    = "DEVICE_MISMATCH"

	// 版本相关
	ReasonVersionTooLow   = "VERSION_TOO_LOW"
	ReasonVersionMismatch = "VERSION_MISMATCH"

	// 验证码相关
	ReasonCodeError       = "CODE_ERROR"
	ReasonCodeExpired     = "CODE_EXPIRED"
	ReasonCodeTooFrequent = "CODE_TOO_FREQUENT"

	// 卡密相关
	ReasonCardNotExist = "CARD_NOT_EXIST"
	ReasonCardUsed     = "CARD_USED"
	ReasonCardExpired  = "CARD_EXPIRED"
	ReasonCardDisabled = "CARD_DISABLED"

	// 订单相关
	ReasonOrderNotFound    = "ORDER_NOT_FOUND"
	ReasonOrderExpired     = "ORDER_EXPIRED"
	ReasonOrderAlreadyPaid = "ORDER_ALREADY_PAID"
	ReasonOrderCancelled   = "ORDER_CANCELLED"
	ReasonPaymentFailed    = "PAYMENT_FAILED"
	ReasonRefundFailed     = "REFUND_FAILED"

	// 支付限额相关
	ReasonAmountTooSmall       = "AMOUNT_TOO_SMALL"
	ReasonAmountTooLarge       = "AMOUNT_TOO_LARGE"
	ReasonDailyLimitExceeded   = "DAILY_LIMIT_EXCEEDED"
	ReasonChannelLimitExceeded = "CHANNEL_LIMIT_EXCEEDED"

	// 业务相关
	ReasonBalanceInsufficient = "BALANCE_INSUFFICIENT"
	ReasonTrialLimitReached   = "TRIAL_LIMIT_REACHED"
	ReasonTransferToSelf      = "TRANSFER_TO_SELF"
	ReasonRechargeFailed      = "RECHARGE_FAILED"
	ReasonDeliveryFailed      = "DELIVERY_FAILED"

	// 权限相关
	ReasonPermissionDenied = "PERMISSION_DENIED"
	ReasonResourceNotFound = "RESOURCE_NOT_FOUND"

	// 系统相关
	ReasonMaintenance      = "MAINTENANCE"
	ReasonSystemInitFailed = "SYSTEM_INIT_FAILED"
)

// IsAppError 检查是否为 AppError
func IsAppError(err error) bool {
	_, ok := AsAppError(err)
	return ok
}

// AsAppError 将错误转换为 AppError
func AsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

// WrapError 包装普通错误为 AppError
func WrapError(err error, code ErrorCode) *AppError {
	if appErr, ok := AsAppError(err); ok {
		return appErr
	}
	return NewAppError(code, err)
}

// WrapErrorWithReason 包装普通错误为 AppError 并设置原因
func WrapErrorWithReason(err error, code ErrorCode, reason string) *AppError {
	if appErr, ok := AsAppError(err); ok {
		// Preserve an existing application error without mutating it. The
		// original code and reason are owned by the originating error.
		return appErr
	}
	return NewAppErrorWithReason(code, reason, err)
}
