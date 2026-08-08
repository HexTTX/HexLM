package api

import (
	"errors"
	"io"
	"net/http"

	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/middleware"
	"hexlm/payment"
	"hexlm/payment/alipay"
	"hexlm/payment/wxpay"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const paymentCallbackBodyLimit = 1 << 20

// PaymentCallbackRequest 支付回调请求
type PaymentCallbackRequest struct {
	ChannelCode string // 支付渠道代码
}

// AlipayCallback 支付宝回调
func AlipayCallback(c *gin.Context) {
	// 读取原始请求体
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

	// 获取支付渠道配置
	channelCode := c.Param("channel_code")
	if channelCode == "" {
		channelCode = "alipay"
	}

	// 获取渠道配置
	config, err := getPaymentChannelConfig(channelCode)
	if err != nil {
		fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback channel config failed", fields...)
		}
		c.String(http.StatusBadRequest, "fail")
		return
	}

	// 创建支付提供商
	provider, err := alipay.New(config)
	if err != nil {
		fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback provider creation failed", fields...)
		}
		alertPaymentCallbackProviderCreationFailed(channelCode, "alipay", err)
		c.String(http.StatusBadRequest, "fail")
		return
	}
	channel, err := serviceProvider().PaymentCallback().ResolvePaymentChannel(channelCode)
	if err != nil {
		c.String(http.StatusBadRequest, "fail")
		return
	}

	// 验证回调通知
	headers := make(map[string]string)
	for k, v := range c.Request.Header {
		if len(v) > 0 {
			headers[k] = v[0]
		}
	}

	notification, err := provider.VerifyNotification(rawBody, headers)
	if err != nil {
		fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback verification failed", fields...)
		}
		alertPaymentCallbackVerificationFailed(channelCode, "alipay", err)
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
	// 读取原始请求体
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

	// 获取支付渠道配置
	channelCode := c.Param("channel_code")
	if channelCode == "" {
		channelCode = "wxpay"
	}

	// 获取渠道配置
	config, err := getWxpayChannelConfig(channelCode)
	if err != nil {
		fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback channel config failed", fields...)
		}
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "channel not found"})
		return
	}

	// 创建微信支付提供商
	provider, err := wxpay.New(config)
	if err != nil {
		fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback provider creation failed", fields...)
		}
		alertPaymentCallbackProviderCreationFailed(channelCode, "wxpay", err)
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "provider error"})
		return
	}
	channel, err := serviceProvider().PaymentCallback().ResolvePaymentChannel(channelCode)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "channel not found"})
		return
	}

	// 提取请求头
	headers := make(map[string]string)
	headers["Wechatpay-Timestamp"] = c.GetHeader("Wechatpay-Timestamp")
	headers["Wechatpay-Nonce"] = c.GetHeader("Wechatpay-Nonce")
	headers["Wechatpay-Signature"] = c.GetHeader("Wechatpay-Signature")
	headers["Wechatpay-Serial"] = c.GetHeader("Wechatpay-Serial")
	headers["Wechatpay-Signature-Type"] = c.GetHeader("Wechatpay-Signature-Type")

	// 验证回调通知
	notification, err := provider.VerifyNotification(rawBody, headers)
	if err != nil {
		fields := append(paymentCallbackLogFields(c, channelCode, nil, kit.CodePaymentFailed), zap.Error(err))
		if kit.Logger != nil {
			kit.Logger.Error("payment callback verification failed", fields...)
		}
		alertPaymentCallbackVerificationFailed(channelCode, "wxpay", err)
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "verification failed"})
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
