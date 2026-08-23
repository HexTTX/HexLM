/******************************************************************************
 *  File: payment/provider.go
 *  Description: Payment integration for provider, providing Provider and related types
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
	"sync"
)

// Provider 支付提供商接口
type Provider interface {
	// Name 提供商名称
	Name() string

	// Code 提供商代码（用于路由）
	Code() string

	// Capabilities describes provider certainty and retry semantics.
	Capabilities() ProviderCapabilities

	// SupportedTypes 支持的支付类型
	SupportedTypes() []PaymentType

	// CreatePayment 创建支付
	CreatePayment(req *CreatePaymentRequest) (*CreatePaymentResponse, error)

	// QueryOrder 查询订单
	QueryOrder(req *QueryOrderRequest) (*QueryOrderResponse, error)

	// VerifyNotification 验证回调通知
	// rawBody: 原始请求体
	// headers: 请求头
	VerifyNotification(rawBody []byte, headers map[string]string) (*PaymentNotification, error)

	// Refund 退款
	Refund(req *RefundRequest) (*RefundResponse, error)

	// CloseOrder 关闭订单（可选）
	CloseOrder(orderNo string) error
}

// ProviderFactory 提供商工厂函数
type ProviderFactory func(config ChannelConfig) (Provider, error)

// Registry 提供商注册表
type Registry struct {
	mu        sync.RWMutex
	providers map[string]ProviderFactory
}

// globalRegistry 全局注册表
var globalRegistry = &Registry{
	providers: make(map[string]ProviderFactory),
}

// Register 注册提供商工厂
func Register(code string, factory ProviderFactory) {
	globalRegistry.Register(code, factory)
}

// Get 获取提供商
func Get(code string, config ChannelConfig) (Provider, error) {
	return globalRegistry.Get(code, config)
}

// Register 注册提供商工厂
func (r *Registry) Register(code string, factory ProviderFactory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[code] = factory
}

// Get 获取提供商
func (r *Registry) Get(code string, config ChannelConfig) (Provider, error) {
	r.mu.RLock()
	factory, ok := r.providers[code]
	r.mu.RUnlock()

	if !ok {
		return nil, NewPaymentError(ErrCodeChannelNotSupport, "payment provider not found: "+code)
	}

	return factory(config)
}
