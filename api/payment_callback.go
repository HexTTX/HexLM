package api

import (
	"io"
	"net/http"

	"hexmlm/internal/kit"
	"hexmlm/payment"
	"hexmlm/payment/alipay"
	"hexmlm/payment/wxpay"

	"github.com/gin-gonic/gin"
)

// PaymentCallbackRequest 支付回调请求
type PaymentCallbackRequest struct {
	ChannelCode string // 支付渠道代码
}

// AlipayCallback 支付宝回调
func AlipayCallback(c *gin.Context) {
	// 读取原始请求体
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		kit.SugaredLogger.Error("failed to read callback body: %v", err)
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
		kit.SugaredLogger.Error("failed to get channel config: %v", err)
		c.String(http.StatusBadRequest, "fail")
		return
	}

	// 创建支付提供商
	provider, err := alipay.New(config)
	if err != nil {
		kit.SugaredLogger.Error("failed to create provider: %v", err)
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
		kit.SugaredLogger.Error("failed to verify notification: %v", err)
		c.String(http.StatusBadRequest, "fail")
		return
	}

	// 处理支付成功
	if notification.Status == payment.PaymentStatusPaid {
		err = handlePaymentSuccess(notification)
		if err != nil {
			kit.SugaredLogger.Error("failed to handle payment success: %v", err)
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
		kit.SugaredLogger.Error("failed to read callback body: %v", err)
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
		kit.SugaredLogger.Error("failed to get channel config: %v", err)
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "channel not found"})
		return
	}

	// 创建微信支付提供商
	provider, err := wxpay.New(config)
	if err != nil {
		kit.SugaredLogger.Error("failed to create provider: %v", err)
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "provider error"})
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
		kit.SugaredLogger.Error("failed to verify notification: %v", err)
		c.JSON(http.StatusOK, gin.H{"code": "FAIL", "message": "verification failed"})
		return
	}

	// 处理支付成功
	if notification.Status == payment.PaymentStatusPaid {
		err = handlePaymentSuccess(notification)
		if err != nil {
			kit.SugaredLogger.Error("failed to handle payment success: %v", err)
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

// RegisterPaymentCallbackRoutes 注册支付回调路由
func RegisterPaymentCallbackRoutes(r *gin.Engine) {
	callback := r.Group("/payment/callback")
	{
		callback.POST("/alipay/:channel_code", AlipayCallback)
		callback.POST("/alipay", AlipayCallback)
		callback.POST("/wxpay/:channel_code", WxpayCallback)
		callback.POST("/wxpay", WxpayCallback)
	}
}
