package payment

import (
	"time"
)

// 注意：此模块使用 hexmlm 作为模块路径

// PaymentType 支付类型
type PaymentType string

const (
	PaymentTypeNative   PaymentType = "native"   // 扫码支付
	PaymentTypeH5       PaymentType = "h5"       // H5支付
	PaymentTypeJSAPI    PaymentType = "jsapi"    // 公众号/小程序支付
	PaymentTypeApp      PaymentType = "app"      // APP支付
	PaymentTypeRedirect PaymentType = "redirect" // 跳转支付
)

// PaymentStatus 支付状态
type PaymentStatus string

const (
	PaymentStatusPending   PaymentStatus = "pending"   // 待支付
	PaymentStatusPaid      PaymentStatus = "paid"      // 已支付
	PaymentStatusFailed    PaymentStatus = "failed"    // 支付失败
	PaymentStatusCancelled PaymentStatus = "cancelled" // 已取消
	PaymentStatusRefunded  PaymentStatus = "refunded"  // 已退款
)

// CreatePaymentRequest 创建支付请求
type CreatePaymentRequest struct {
	OrderNo     string                 // 商户订单号
	Amount      float64                // 支付金额
	Subject     string                 // 订单标题
	Description string                 // 订单描述
	PaymentType PaymentType            // 支付类型
	NotifyURL   string                 // 回调地址
	ReturnURL   string                 // 前端跳转地址
	ClientIP    string                 // 客户端IP
	Extra       map[string]interface{} // 额外参数
}

// CreatePaymentResponse 创建支付响应
type CreatePaymentResponse struct {
	TradeNo     string      // 第三方交易号
	QRCode      string      // 二维码内容（Native支付）
	PayURL      string      // 支付跳转URL（H5支付）
	PrepayID    string      // 预支付ID
	PaymentType PaymentType // 支付类型
	ExpireAt    *time.Time  // 过期时间
}

// QueryOrderRequest 查询订单请求
type QueryOrderRequest struct {
	OrderNo string // 商户订单号
	TradeNo string // 第三方交易号（可选）
}

// QueryOrderResponse 查询订单响应
type QueryOrderResponse struct {
	OrderNo   string                 // 商户订单号
	TradeNo   string                 // 第三方交易号
	Amount    float64                // 订单金额
	Status    PaymentStatus          // 支付状态
	PaidAt    *time.Time             // 支付时间
	BuyerID   string                 // 买家ID
	BuyerName string                 // 买家名称
	Extra     map[string]interface{} // 额外信息
}

// PaymentNotification 支付回调通知
type PaymentNotification struct {
	OrderNo   string                 // 商户订单号
	TradeNo   string                 // 第三方交易号
	Amount    float64                // 实际支付金额
	Status    PaymentStatus          // 支付状态
	PaidAt    *time.Time             // 支付时间
	BuyerID   string                 // 买家ID
	BuyerName string                 // 买家名称
	Extra     map[string]interface{} // 额外信息
}

// RefundRequest 退款请求
type RefundRequest struct {
	OrderNo      string  // 商户订单号
	TradeNo      string  // 第三方交易号
	RefundNo     string  // 退款单号
	RefundAmount float64 // 退款金额
	Reason       string  // 退款原因
}

// RefundResponse 退款响应
type RefundResponse struct {
	RefundNo      string       // 退款单号
	RefundTradeNo string       // 第三方退款单号
	RefundAmount  float64      // 退款金额
	Status        RefundStatus // 退款状态
}

// RefundStatus 退款状态
type RefundStatus string

const (
	RefundStatusProcessing RefundStatus = "processing" // 处理中
	RefundStatusSuccess    RefundStatus = "success"    // 退款成功
	RefundStatusFailed     RefundStatus = "failed"     // 退款失败
)

// ChannelConfig 渠道配置接口
type ChannelConfig interface {
	Validate() error
}

// AlipayConfig 支付宝配置
type AlipayConfig struct {
	AppID      string `json:"app_id"`      // 应用ID
	PrivateKey string `json:"private_key"` // 应用私钥
	PublicKey  string `json:"public_key"`  // 支付宝公钥
	NotifyURL  string `json:"notify_url"`  // 异步通知地址
	ReturnURL  string `json:"return_url"`  // 同步返回地址
	Sandbox    bool   `json:"sandbox"`     // 是否沙箱环境
}

// Validate 验证配置
func (c *AlipayConfig) Validate() error {
	if c.AppID == "" {
		return NewPaymentError(ErrCodeConfigInvalid, "app_id is required")
	}
	if c.PrivateKey == "" {
		return NewPaymentError(ErrCodeConfigInvalid, "private_key is required")
	}
	if c.PublicKey == "" {
		return NewPaymentError(ErrCodeConfigInvalid, "public_key is required")
	}
	return nil
}

// WxpayConfig 微信支付配置
type WxpayConfig struct {
	AppID      string `json:"app_id"`      // 应用ID
	MchID      string `json:"mch_id"`      // 商户号
	APIKey     string `json:"api_key"`     // API密钥（V2）
	APIV3Key   string `json:"api_v3_key"`  // API V3密钥
	PrivateKey string `json:"private_key"` // 商户私钥
	SerialNo   string `json:"serial_no"`   // 商户证书序列号
	NotifyURL  string `json:"notify_url"`  // 异步通知地址

	// 平台证书（用于验签回调）
	PlatformCerts []PlatformCert `json:"platform_certs"` // 平台证书列表（支持多证书）
}

// PlatformCert 微信平台证书
type PlatformCert struct {
	SerialNo     string     `json:"serial_no"`     // 证书序列号
	Certificate  string     `json:"certificate"`   // 证书内容（PEM格式）
	EffectiveAt  *time.Time `json:"effective_at"`  // 生效时间
	ExpireAt     *time.Time `json:"expire_at"`     // 过期时间
	DownloadedAt time.Time  `json:"downloaded_at"` // 下载时间
}

// Validate 验证配置
func (c *WxpayConfig) Validate() error {
	if c.AppID == "" {
		return NewPaymentError(ErrCodeConfigInvalid, "app_id is required")
	}
	if c.MchID == "" {
		return NewPaymentError(ErrCodeConfigInvalid, "mch_id is required")
	}
	if c.APIV3Key == "" {
		return NewPaymentError(ErrCodeConfigInvalid, "api_v3_key is required")
	}
	return nil
}

// GetCertBySerial 根据序列号获取平台证书
func (c *WxpayConfig) GetCertBySerial(serialNo string) *PlatformCert {
	for i := range c.PlatformCerts {
		if c.PlatformCerts[i].SerialNo == serialNo {
			return &c.PlatformCerts[i]
		}
	}
	return nil
}

// AddOrUpdateCert 添加或更新平台证书
func (c *WxpayConfig) AddOrUpdateCert(cert PlatformCert) {
	for i := range c.PlatformCerts {
		if c.PlatformCerts[i].SerialNo == cert.SerialNo {
			c.PlatformCerts[i] = cert
			return
		}
	}
	c.PlatformCerts = append(c.PlatformCerts, cert)
}

// RemoveExpiredCerts 移除过期的证书
func (c *WxpayConfig) RemoveExpiredCerts() {
	now := time.Now()
	var validCerts []PlatformCert
	for _, cert := range c.PlatformCerts {
		if cert.ExpireAt == nil || cert.ExpireAt.After(now) {
			validCerts = append(validCerts, cert)
		}
	}
	c.PlatformCerts = validCerts
}

// HasValidCert 检查是否有有效的平台证书
func (c *WxpayConfig) HasValidCert() bool {
	now := time.Now()
	for _, cert := range c.PlatformCerts {
		if cert.ExpireAt == nil || cert.ExpireAt.After(now) {
			return true
		}
	}
	return false
}

// CertStatus 证书状态（用于前端展示）
type CertStatus struct {
	SerialNo        string `json:"serial_no"`
	EffectiveAt     string `json:"effective_at"`
	ExpireAt        string `json:"expire_at"`
	IsExpired       bool   `json:"is_expired"`
	DaysUntilExpiry int    `json:"days_until_expiry"`
	DownloadedAt    string `json:"downloaded_at"`
}

// GetCertStatus 获取证书状态列表
func (c *WxpayConfig) GetCertStatus() []CertStatus {
	now := time.Now()
	var statuses []CertStatus

	for _, cert := range c.PlatformCerts {
		status := CertStatus{
			SerialNo:     cert.SerialNo,
			DownloadedAt: cert.DownloadedAt.Format("2006-01-02 15:04:05"),
		}

		if cert.EffectiveAt != nil {
			status.EffectiveAt = cert.EffectiveAt.Format("2006-01-02 15:04:05")
		}
		if cert.ExpireAt != nil {
			status.ExpireAt = cert.ExpireAt.Format("2006-01-02 15:04:05")
			status.IsExpired = cert.ExpireAt.Before(now)
			status.DaysUntilExpiry = int(time.Until(*cert.ExpireAt).Hours() / 24)
			if status.DaysUntilExpiry < 0 {
				status.DaysUntilExpiry = 0
			}
		}

		statuses = append(statuses, status)
	}

	return statuses
}
