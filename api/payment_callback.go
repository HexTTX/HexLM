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

const paymentCallbackBodyLimit = 1 << 20

// PaymentCallbackRequest 支付回调请求
type PaymentCallbackRequest struct {
	ChannelCode string // 支付渠道代码
}

// AlipayCallback 支付宝回调
func AlipayCallback(c *gin.Context) {
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		if isRequestBodyTooLarge(err) {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		fields := append(paymentCallbackLogFields(c, "", nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback read body failed", fields...)
		}
		c.String(http.StatusBadRequest, "fail")
		return
	}

	channelCode := c.Param("channel_code")
	if channelCode == "" {
		channelCode = "alipay"
	}

	// Alipay exposes the merchant order number in the signed form body. Resolve
	// a contract order before verification so the immutable snapshot, rather
	// than the current active channel, supplies the verification key.
	candidates, err := resolvePaymentCallbackProviderCandidates(rawBody, channelCode, "alipay")
	if err != nil {
		fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback channel config failed", fields...)
		}
		c.String(http.StatusBadRequest, "fail")
		return
	}

	headers := make(map[string]string)
	for k, v := range c.Request.Header {
		if len(v) > 0 {
			headers[k] = v[0]
		}
	}

	notification, channel, err := verifyPaymentCallbackWithCandidates(candidates, channelCode, "alipay", rawBody, headers)
	if err != nil {
		var providerErr *paymentCallbackProviderCreationError
		if errors.As(err, &providerErr) {
			fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(providerErr.err))
			if kit.Logger != nil {
				kit.Logger.Error("payment callback provider creation failed", fields...)
			}
			alertPaymentCallbackProviderCreationFailed(channelCode, "alipay", providerErr.err)
		} else {
			fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
			if kit.Logger != nil {
				kit.Logger.Error("payment callback verification failed", fields...)
			}
			alertPaymentCallbackVerificationFailed(channelCode, "alipay", err)
		}
		c.String(http.StatusBadRequest, "fail")
		return
	}

	// 处理支付成功
	if notification.Status == payment.PaymentStatusPaid {
		err = handlePaymentSuccessWithEvidence(notification, "alipay", channel.ID)
		if err != nil {
			fields := append(paymentCallbackLogFields(c, channelCode, notification, kit.CodePaymentFailed), zap.Error(err))
			if kit.Logger != nil {
				kit.Logger.Error("payment callback success handling failed", fields...)
			}
			// 用户已付款但本地发货失败 —— 资金类静默故障，必须告警运维
			alert.SendEvent("order.delivery_failed", alert.LevelCritical,
				"payment_success_handler_failed:"+notification.OrderNo,
				"支付成功但发货处理失败",
				"用户已付款，但本地订单/发货事务失败，支付方将重试；若持续失败需运维介入",
				alert.Field{Key: "order_no", Value: notification.OrderNo},
				alert.Field{Key: "trade_no", Value: notification.TradeNo},
				alert.Field{Key: "channel_code", Value: channelCode},
				alert.Field{Key: "provider", Value: "alipay"},
				alert.Field{Key: "error", Value: err.Error()},
			)
			c.String(http.StatusInternalServerError, "fail")
			return
		}
	}

	// 返回成功
	c.String(http.StatusOK, "success")
}

// WxpayCallback 微信支付回调
func WxpayCallback(c *gin.Context) {
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		if isRequestBodyTooLarge(err) {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		fields := append(paymentCallbackLogFields(c, "", nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback read body failed", fields...)
		}
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "read body failed"})
		return
	}

	channelCode := c.Param("channel_code")
	if channelCode == "" {
		channelCode = "wxpay"
	}

	// WeChat encrypts the merchant order number inside the notification. Use a
	// bounded set of snapshot/live candidates and accept only the one whose
	// provider signature verifies.
	candidates, err := resolvePaymentCallbackProviderCandidates(rawBody, channelCode, "wxpay")
	if err != nil {
		fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback channel config failed", fields...)
		}
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "channel not found"})
		return
	}

	headers := make(map[string]string)
	headers["Wechatpay-Timestamp"] = c.GetHeader("Wechatpay-Timestamp")
	headers["Wechatpay-Nonce"] = c.GetHeader("Wechatpay-Nonce")
	headers["Wechatpay-Signature"] = c.GetHeader("Wechatpay-Signature")
	headers["Wechatpay-Serial"] = c.GetHeader("Wechatpay-Serial")
	headers["Wechatpay-Signature-Type"] = c.GetHeader("Wechatpay-Signature-Type")

	notification, channel, err := verifyPaymentCallbackWithCandidates(candidates, channelCode, "wxpay", rawBody, headers)
	if err != nil {
		var providerErr *paymentCallbackProviderCreationError
		if errors.As(err, &providerErr) {
			fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(providerErr.err))
			if kit.Logger != nil {
				kit.Logger.Error("payment callback provider creation failed", fields...)
			}
			alertPaymentCallbackProviderCreationFailed(channelCode, "wxpay", providerErr.err)
			c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "provider error"})
		} else {
			fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
			if kit.Logger != nil {
				kit.Logger.Error("payment callback verification failed", fields...)
			}
			alertPaymentCallbackVerificationFailed(channelCode, "wxpay", err)
			c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "verification failed"})
		}
		return
	}

	// 处理支付成功
	if notification.Status == payment.PaymentStatusPaid {
		err = handlePaymentSuccessWithEvidence(notification, "wxpay", channel.ID)
		if err != nil {
			fields := append(paymentCallbackLogFields(c, channelCode, notification, kit.CodePaymentFailed), zap.Error(err))
			if kit.Logger != nil {
				kit.Logger.Error("payment callback success handling failed", fields...)
			}
			// 用户已付款但本地发货失败 —— 资金类静默故障，必须告警运维
			alert.SendEvent("order.delivery_failed", alert.LevelCritical,
				"payment_success_handler_failed:"+notification.OrderNo,
				"支付成功但发货处理失败",
				"用户已付款，但本地订单/发货事务失败，支付方将重试；若持续失败需运维介入",
				alert.Field{Key: "order_no", Value: notification.OrderNo},
				alert.Field{Key: "trade_no", Value: notification.TradeNo},
				alert.Field{Key: "channel_code", Value: channelCode},
				alert.Field{Key: "provider", Value: "wxpay"},
				alert.Field{Key: "error", Value: err.Error()},
			)
			c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "handle failed"})
			return
		}
	}

	// 返回成功
	c.JSON(http.StatusOK, gin.H{"code": "SUCCESS", "message": "成功"})
}

// getPaymentChannelConfig 获取支付宝渠道配置
// 支持 ID 或 code 查询
func getPaymentChannelConfig(idOrCode string) (*payment.AlipayConfig, error) {
	return serviceProvider().PaymentCallback().GetAlipayChannelConfig(idOrCode)
}

// getWxpayChannelConfig 获取微信支付渠道配置
// 支持 ID 或 code 查询
func getWxpayChannelConfig(idOrCode string) (*payment.WxpayConfig, error) {
	return serviceProvider().PaymentCallback().GetWxpayChannelConfig(idOrCode)
}

type paymentCallbackProviderCreationError struct {
	err error
}

func (e *paymentCallbackProviderCreationError) Error() string {
	if e == nil || e.err == nil {
		return "payment callback provider creation failed"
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

// handlePaymentSuccess 处理支付成功
func handlePaymentSuccess(notification *payment.PaymentNotification) error {
	return serviceProvider().PaymentCallback().HandlePaymentSuccess(notification)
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
