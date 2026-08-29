/******************************************************************************
 *  File: api/payment_callback.go
 *  Description: HTTP API handlers for payment, providing PaymentCallbackRequest and related types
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
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/middleware"
	"hexlm/payment"
	"hexlm/payment/alipay"
	"hexlm/payment/wxpay"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	paymentCallbackBodyLimit                   = 1 << 20
	paymentCallbackProviderCreationFailureText = "payment callback provider creation failed"
)

// PaymentCallbackRequest 支付回调请求
type PaymentCallbackRequest struct {
	ChannelCode string // 支付渠道代码
}

// AlipayCallback 支付宝回调
func AlipayCallback(c *gin.Context) {
	writePaymentCallbackResult(c, handlePaymentCallback(c, "alipay"))
}

// WxpayCallback 微信支付回调
func WxpayCallback(c *gin.Context) {
	writePaymentCallbackResult(c, handlePaymentCallback(c, "wxpay"))
}

type paymentCallbackResult struct {
	status int
	text   string
	json   gin.H
}

func writePaymentCallbackResult(c *gin.Context, result paymentCallbackResult) {
	if result.json != nil {
		c.JSON(result.status, result.json)
		return
	}
	c.String(result.status, result.text)
}

func handlePaymentCallback(c *gin.Context, providerCode string) paymentCallbackResult {
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return paymentCallbackReadFailure(c, providerCode, err)
	}

	channelCode := paymentCallbackChannelCode(c, providerCode)
	candidates, err := resolvePaymentCallbackProviderCandidates(rawBody, channelCode, providerCode)
	if err != nil {
		return paymentCallbackChannelFailure(c, providerCode, channelCode, err)
	}

	notification, channel, err := verifyPaymentCallbackWithCandidates(candidates, channelCode, providerCode, rawBody, paymentCallbackHeaders(c, providerCode))
	if err != nil {
		return paymentCallbackVerificationFailure(c, providerCode, channelCode, err)
	}
	return completePaymentCallback(c, providerCode, channelCode, notification, channel)
}

func paymentCallbackChannelCode(c *gin.Context, providerCode string) string {
	channelCode := c.Param("channel_code")
	if channelCode != "" {
		return channelCode
	}
	return providerCode
}

func completePaymentCallback(c *gin.Context, providerCode, channelCode string, notification *payment.PaymentNotification, channel *models.PaymentChannel) paymentCallbackResult {
	if notification.Status != payment.PaymentStatusPaid {
		return paymentCallbackSuccessResult(providerCode)
	}
	if err := handlePaymentSuccessWithEvidence(notification, providerCode, channel.ID); err != nil {
		return paymentCallbackSuccessFailure(c, providerCode, channelCode, notification, err)
	}
	return paymentCallbackSuccessResult(providerCode)
}

func paymentCallbackReadFailure(c *gin.Context, providerCode string, err error) paymentCallbackResult {
	if isRequestBodyTooLarge(err) {
		return paymentCallbackResult{status: http.StatusRequestEntityTooLarge}
	}
	logPaymentCallbackError(c, "", nil, "payment callback read body failed", err)
	if providerCode == "alipay" {
		return paymentCallbackResult{status: http.StatusBadRequest, text: "fail"}
	}
	return paymentCallbackResult{status: http.StatusOK, json: gin.H{"code": "FAIL", "message": "read body failed"}}
}

func paymentCallbackChannelFailure(c *gin.Context, providerCode, channelCode string, err error) paymentCallbackResult {
	logPaymentCallbackError(c, channelCode, nil, "payment callback channel config failed", err)
	if providerCode == "alipay" {
		return paymentCallbackResult{status: http.StatusBadRequest, text: "fail"}
	}
	return paymentCallbackResult{status: http.StatusOK, json: gin.H{"code": "FAIL", "message": "channel not found"}}
}

func paymentCallbackVerificationFailure(c *gin.Context, providerCode, channelCode string, err error) paymentCallbackResult {
	logPaymentCallbackVerificationError(c, channelCode, providerCode, err)
	if providerCode == "alipay" {
		return paymentCallbackResult{status: http.StatusBadRequest, text: "fail"}
	}
	message := "verification failed"
	var providerErr *paymentCallbackProviderCreationError
	if errors.As(err, &providerErr) {
		message = "provider error"
	}
	return paymentCallbackResult{status: http.StatusOK, json: gin.H{"code": "FAIL", "message": message}}
}

func paymentCallbackSuccessFailure(c *gin.Context, providerCode, channelCode string, notification *payment.PaymentNotification, err error) paymentCallbackResult {
	logPaymentCallbackError(c, channelCode, notification, "payment callback success handling failed", err)
	alertPaymentCallbackDeliveryFailed(channelCode, providerCode, notification, err)
	if providerCode == "alipay" {
		return paymentCallbackResult{status: http.StatusInternalServerError, text: "fail"}
	}
	return paymentCallbackResult{status: http.StatusOK, json: gin.H{"code": "FAIL", "message": "handle failed"}}
}

func paymentCallbackSuccessResult(providerCode string) paymentCallbackResult {
	if providerCode == "alipay" {
		return paymentCallbackResult{status: http.StatusOK, text: "success"}
	}
	return paymentCallbackResult{status: http.StatusOK, json: gin.H{"code": "SUCCESS", "message": "成功"}}
}

func paymentCallbackHeaders(c *gin.Context, providerCode string) map[string]string {
	headers := make(map[string]string)
	if providerCode == "alipay" {
		for key, values := range c.Request.Header {
			if len(values) > 0 {
				headers[key] = values[0]
			}
		}
		return headers
	}
	for _, key := range []string{"Wechatpay-Timestamp", "Wechatpay-Nonce", "Wechatpay-Signature", "Wechatpay-Serial", "Wechatpay-Signature-Type"} {
		headers[key] = c.GetHeader(key)
	}
	return headers
}

func logPaymentCallbackError(c *gin.Context, channelCode string, notification *payment.PaymentNotification, message string, err error) {
	fields := append(paymentCallbackLogFields(c, channelCode, notification, kit.CodePaymentFailed), zap.Error(err))
	if kit.Logger != nil {
		kit.Logger.Error(message, fields...)
	}
}

func logPaymentCallbackVerificationError(c *gin.Context, channelCode, providerCode string, err error) {
	var providerErr *paymentCallbackProviderCreationError
	if errors.As(err, &providerErr) {
		logPaymentCallbackError(c, channelCode, nil, paymentCallbackProviderCreationFailureText, providerErr.err)
		alertPaymentCallbackProviderCreationFailed(channelCode, providerCode, providerErr.err)
		return
	}
	logPaymentCallbackError(c, channelCode, nil, "payment callback verification failed", err)
	alertPaymentCallbackVerificationFailed(channelCode, providerCode, err)
}

func alertPaymentCallbackDeliveryFailed(channelCode, providerCode string, notification *payment.PaymentNotification, err error) {
	alert.SendEvent("order.delivery_failed", alert.LevelCritical,
		"payment_success_handler_failed:"+notification.OrderNo,
		"支付成功但发货处理失败",
		"用户已付款，但本地订单/发货事务失败，支付方将重试；若持续失败需运维介入",
		alert.Field{Key: "order_no", Value: notification.OrderNo},
		alert.Field{Key: "trade_no", Value: notification.TradeNo},
		alert.Field{Key: "channel_code", Value: channelCode},
		alert.Field{Key: "provider", Value: providerCode},
		alert.Field{Key: "error", Value: err.Error()},
	)
}

type paymentCallbackProviderCreationError struct {
	err error
}

func (e *paymentCallbackProviderCreationError) Error() string {
	if e == nil || e.err == nil {
		return paymentCallbackProviderCreationFailureText
	}
	return e.err.Error()
}

func (e *paymentCallbackProviderCreationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func resolvePaymentCallbackProviderCandidates(rawBody []byte, route, providerCode string) ([]models.PaymentChannel, error) {
	orderNo := ""
	if strings.EqualFold(strings.TrimSpace(providerCode), "alipay") {
		if values, err := url.ParseQuery(string(rawBody)); err == nil {
			orderNo = strings.TrimSpace(values.Get("out_trade_no"))
		}
	}
	return serviceProvider().PaymentCallback().ResolvePaymentCallbackChannels(orderNo, route, providerCode)
}

func verifyPaymentCallbackWithCandidates(candidates []models.PaymentChannel, route, providerCode string, rawBody []byte, headers map[string]string) (*payment.PaymentNotification, *models.PaymentChannel, error) {
	if len(candidates) == 0 {
		return nil, nil, gorm.ErrRecordNotFound
	}
	var lastVerificationErr error
	var lastProviderErr error
	for index := range candidates {
		provider, err := newPaymentCallbackProvider(&candidates[index], providerCode)
		if err != nil {
			lastProviderErr = err
			continue
		}
		notification, verifyErr := provider.VerifyNotification(rawBody, headers)
		if verifyErr != nil {
			lastVerificationErr = verifyErr
			continue
		}
		channel, bindErr := serviceProvider().PaymentCallback().BindVerifiedPaymentCallbackChannel(notification.OrderNo, route, providerCode, &candidates[index])
		if bindErr != nil {
			lastVerificationErr = bindErr
			continue
		}
		return notification, channel, nil
	}
	if lastVerificationErr != nil {
		return nil, nil, lastVerificationErr
	}
	if lastProviderErr != nil {
		return nil, nil, &paymentCallbackProviderCreationError{err: lastProviderErr}
	}
	return nil, nil, gorm.ErrRecordNotFound
}

func newPaymentCallbackProvider(channel *models.PaymentChannel, providerCode string) (payment.Provider, error) {
	if channel == nil {
		return nil, errors.New("payment callback channel is missing")
	}
	switch strings.ToLower(strings.TrimSpace(providerCode)) {
	case "alipay":
		config := &payment.AlipayConfig{}
		if err := json.Unmarshal([]byte(channel.Config), config); err != nil {
			return nil, err
		}
		return alipay.New(config)
	case "wxpay", "wechat":
		config := &payment.WxpayConfig{}
		if err := json.Unmarshal([]byte(channel.Config), config); err != nil {
			return nil, err
		}
		return wxpay.New(config)
	default:
		return nil, errors.New("unsupported payment callback provider")
	}
}

func handlePaymentSuccessWithEvidence(notification *payment.PaymentNotification, providerCode, channelID string) error {
	return serviceProvider().PaymentCallback().HandlePaymentSuccessWithProvider(notification, providerCode, channelID)
}

func paymentCallbackLogFields(c *gin.Context, channelCode string, notification *payment.PaymentNotification, code kit.ErrorCode) []zap.Field {
	var operationCandidates []string
	if notification != nil {
		operationCandidates = append(operationCandidates, notification.OrderNo, notification.TradeNo)
	}

	fields := kit.LogRequestFields(c, operationCandidates...)
	if channelCode != "" {
		fields = append(fields, zap.String(kit.LogFieldPaymentChannelID, channelCode))
	}
	if notification != nil {
		if notification.OrderNo != "" {
			fields = append(fields, zap.String(kit.LogFieldOrderNo, notification.OrderNo))
		}
		if notification.TradeNo != "" {
			fields = append(fields, zap.String(kit.LogFieldTradeNo, notification.TradeNo))
		}
		if notification.Status != "" {
			fields = append(fields, zap.String(kit.LogFieldPaymentStatus, string(notification.Status)))
		}
	}
	fields = append(fields, kit.LogErrorCode(code))
	return fields
}

func alertPaymentCallbackProviderCreationFailed(channelCode, provider string, err error) {
	alert.SendEvent("payment.callback_failed", alert.LevelCritical,
		"payment_callback_provider_creation_failed:"+provider+":"+channelCode,
		"支付回调提供商创建失败",
		"支付渠道配置可能损坏，支付回调无法完成验签和发货处理",
		alert.Field{Key: "channel_code", Value: channelCode},
		alert.Field{Key: "provider", Value: provider},
		alert.Field{Key: "error", Value: err.Error()},
	)
}

func alertPaymentCallbackVerificationFailed(channelCode, provider string, err error) {
	alert.SendEvent("payment.verify_failed", alert.LevelWarning,
		"payment_callback_verification_failed:"+provider+":"+channelCode,
		"支付回调验签失败",
		"支付回调验签失败，可能是渠道密钥不匹配或异常回调",
		alert.Field{Key: "channel_code", Value: channelCode},
		alert.Field{Key: "provider", Value: provider},
		alert.Field{Key: "error", Value: err.Error()},
	)
}

// RegisterPaymentCallbackRoutes 注册支付回调路由
func RegisterPaymentCallbackRoutes(r *gin.Engine) {
	callback := r.Group("/payment/callback")
	callback.Use(middleware.RequestBodyLimit(paymentCallbackBodyLimit))
	{
		callback.POST("/alipay/:channel_code", AlipayCallback)
		callback.POST("/alipay", AlipayCallback)
		callback.POST("/wxpay/:channel_code", WxpayCallback)
		callback.POST("/wxpay", WxpayCallback)
	}
}

func isRequestBodyTooLarge(err error) bool {
	var maxBytesError *http.MaxBytesError
	return errors.As(err, &maxBytesError)
}
