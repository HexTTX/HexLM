/******************************************************************************
 *  File: payment/errors.go
 *  Description: Payment integration for errors, providing ErrorCode and related types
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

package payment

import (
	"errors"
	"fmt"
)

// ErrorCode 状态码
type ErrorCode string

const (
	ErrCodeConfigInvalid     ErrorCode = "CONFIG_INVALID"      // 配置无效
	ErrCodeSignFailed        ErrorCode = "SIGN_FAILED"         // 签名失败
	ErrCodeVerifyFailed      ErrorCode = "VERIFY_FAILED"       // 验签失败
	ErrCodeRequestFailed     ErrorCode = "REQUEST_FAILED"      // 请求失败
	ErrCodeResponseInvalid   ErrorCode = "RESPONSE_INVALID"    // 响应无效
	ErrCodeOrderNotFound     ErrorCode = "ORDER_NOT_FOUND"     // 订单不存在
	ErrCodeOrderExpired      ErrorCode = "ORDER_EXPIRED"       // 订单已过期
	ErrCodeOrderPaid         ErrorCode = "ORDER_PAID"          // 订单已支付
	ErrCodeOrderCancelled    ErrorCode = "ORDER_CANCELLED"     // 订单已取消
	ErrCodeRefundFailed      ErrorCode = "REFUND_FAILED"       // 退款失败
	ErrCodeChannelNotSupport ErrorCode = "CHANNEL_NOT_SUPPORT" // 渠道不支持
	// ErrCodeBillNotExist is the channel's signed answer that a day has no trade bill: no trades.
	ErrCodeBillNotExist ErrorCode = "BILL_NOT_EXIST"
)

// PaymentError 支付错误
type PaymentError struct {
	Code    ErrorCode
	Message string
	Cause   error
}

// Error 实现 error 接口
func (e *PaymentError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Unwrap 实现错误解包
func (e *PaymentError) Unwrap() error {
	return e.Cause
}

// NewPaymentError 创建支付错误
func NewPaymentError(code ErrorCode, message string, cause ...error) *PaymentError {
	var c error
	if len(cause) > 0 {
		c = cause[0]
	}
	return &PaymentError{
		Code:    code,
		Message: message,
		Cause:   c,
	}
}

// IsPaymentError 判断是否为支付错误
func IsPaymentError(err error) bool {
	_, ok := err.(*PaymentError)
	return ok
}

// GetErrorCode 获取状态码
func GetErrorCode(err error) ErrorCode {
	var pe *PaymentError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ErrCodeRequestFailed
}
