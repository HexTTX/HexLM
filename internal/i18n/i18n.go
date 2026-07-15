package i18n

import (
	"fmt"
	"strings"
	"sync"
)

// Locale 语言类型
type Locale string

const (
	LocaleZh Locale = "zh" // 中文
	LocaleEn Locale = "en" // 英文
)

// DefaultLocale 默认语言
var DefaultLocale = LocaleZh

// ResolveLocale 解析语言
// 从 Accept-Language 头或其他来源解析语言
func ResolveLocale(lang string) Locale {
	if lang == "" {
		return DefaultLocale
	}

	// 转换为小写并去除空格
	lang = strings.ToLower(strings.TrimSpace(lang))

	// 常见语言代码映射
	switch {
	case strings.HasPrefix(lang, "zh"), strings.HasPrefix(lang, "cn"):
		return LocaleZh
	case strings.HasPrefix(lang, "en"):
		return LocaleEn
	default:
		return DefaultLocale
	}
}

// ResolveLocaleFromHeader 从 HTTP Accept-Language 头解析语言
func ResolveLocaleFromHeader(acceptLanguage string) Locale {
	if acceptLanguage == "" {
		return DefaultLocale
	}

	// Accept-Language: zh-CN,zh;q=0.9,en;q=0.8
	languages := strings.Split(acceptLanguage, ",")
	if len(languages) > 0 {
		// 取第一个语言
		lang := languages[0]
		// 去除权重参数
		if idx := strings.Index(lang, ";"); idx > 0 {
			lang = lang[:idx]
		}
		return ResolveLocale(lang)
	}

	return DefaultLocale
}

// PickLocaleText 根据语言选择文本
func PickLocaleText[T any](locale Locale, zh, en T) T {
	if locale == LocaleEn {
		return en
	}
	return zh
}

// PickString 根据语言选择字符串
func PickString(locale Locale, zh, en string) string {
	if locale == LocaleEn {
		return en
	}
	return zh
}

// ========== 消息管理 ==========

// MessageKey 消息键类型
type MessageKey string

// MessageStore 消息存储
type MessageStore struct {
	mu       sync.RWMutex
	messages map[Locale]map[MessageKey]string
}

// globalStore 全局消息存储
var globalStore = &MessageStore{
	messages: make(map[Locale]map[MessageKey]string),
}

// init 初始化默认消息
func init() {
	// 注册默认错误消息
	RegisterMessages(LocaleZh, map[MessageKey]string{ // #nosec G101 -- localized user-facing messages, not credentials
		// 通用
		"success":        "成功",
		"error":          "错误",
		"invalid_params": "参数错误",
		"system_error":   "系统错误",
		"not_found":      "资源不存在",
		"forbidden":      "无权限访问",
		"conflict":       "资源冲突",

		// 认证
		"auth_failed":             "认证失败",
		"user_not_login":          "用户未登录",
		"token_expired":           "登录已过期",
		"token_invalid":           "无效的登录凭证",
		"username_password_error": "用户名或密码错误",
		"account_locked":          "账号已被锁定",

		// 账号
		"account_not_exist": "账号不存在",
		"account_exists":    "账号已存在",
		"email_registered":  "邮箱已注册",
		"phone_registered":  "手机号已注册",

		// 设备
		"device_banned":   "设备已被封禁",
		"device_mismatch": "设备不匹配",

		// 验证码
		"code_error":        "验证码错误",
		"code_expired":      "验证码已过期",
		"code_too_frequent": "验证码发送过于频繁",

		// 卡密
		"card_not_exist": "卡密不存在",
		"card_used":      "卡密已使用",
		"card_expired":   "卡密已过期",

		// 订单
		"order_not_found": "订单不存在",
		"order_expired":   "订单已过期",
		"order_paid":      "订单已支付",
		"order_cancelled": "订单已取消",
		"payment_failed":  "支付失败",
		"refund_failed":   "退款失败",

		// 支付限额
		"amount_too_small":       "支付金额低于最小限额",
		"amount_too_large":       "支付金额超过单笔限额",
		"daily_limit_exceeded":   "已超过每日支付限额",
		"channel_limit_exceeded": "支付渠道已达每日限额",

		// 业务
		"balance_insufficient": "余额不足",
		"recharge_failed":      "充值失败",
		"delivery_failed":      "发货失败",

		// 订单状态
		"order_status_pending":    "待支付",
		"order_status_paid":       "已支付",
		"order_status_recharging": "充值中",
		"order_status_delivered":  "已发货",
		"order_status_completed":  "已完成",
		"order_status_refunding":  "退款中",
		"order_status_refunded":   "已退款",
		"order_status_cancelled":  "已取消",
	})

	RegisterMessages(LocaleEn, map[MessageKey]string{ // #nosec G101 -- localized user-facing messages, not credentials
		// Common
		"success":        "Success",
		"error":          "Error",
		"invalid_params": "Invalid parameters",
		"system_error":   "System error",
		"not_found":      "Resource not found",
		"forbidden":      "Access denied",
		"conflict":       "Resource conflict",

		// Auth
		"auth_failed":             "Authentication failed",
		"user_not_login":          "User not logged in",
		"token_expired":           "Login expired",
		"token_invalid":           "Invalid credential",
		"username_password_error": "Invalid username or password",
		"account_locked":          "Account is locked",

		// Account
		"account_not_exist": "Account not found",
		"account_exists":    "Account already exists",
		"email_registered":  "Email already registered",
		"phone_registered":  "Phone already registered",

		// Device
		"device_banned":   "Device is banned",
		"device_mismatch": "Device mismatch",

		// Verification Code
		"code_error":        "Invalid verification code",
		"code_expired":      "Verification code expired",
		"code_too_frequent": "Verification code sent too frequently",

		// Card
		"card_not_exist": "Card not found",
		"card_used":      "Card already used",
		"card_expired":   "Card expired",

		// Order
		"order_not_found": "Order not found",
		"order_expired":   "Order expired",
		"order_paid":      "Order already paid",
		"order_cancelled": "Order cancelled",
		"payment_failed":  "Payment failed",
		"refund_failed":   "Refund failed",

		// Payment Limit
		"amount_too_small":       "Amount below minimum limit",
		"amount_too_large":       "Amount exceeds maximum limit",
		"daily_limit_exceeded":   "Daily limit exceeded",
		"channel_limit_exceeded": "Channel daily limit exceeded",

		// Business
		"balance_insufficient": "Insufficient balance",
		"recharge_failed":      "Recharge failed",
		"delivery_failed":      "Delivery failed",

		// Order Status
		"order_status_pending":    "Pending",
		"order_status_paid":       "Paid",
		"order_status_recharging": "Recharging",
		"order_status_delivered":  "Delivered",
		"order_status_completed":  "Completed",
		"order_status_refunding":  "Refunding",
		"order_status_refunded":   "Refunded",
		"order_status_cancelled":  "Cancelled",
	})
}

// RegisterMessages 注册消息
func RegisterMessages(locale Locale, messages map[MessageKey]string) {
	globalStore.mu.Lock()
	defer globalStore.mu.Unlock()

	if globalStore.messages[locale] == nil {
		globalStore.messages[locale] = make(map[MessageKey]string)
	}

	for key, msg := range messages {
		globalStore.messages[locale][key] = msg
	}
}

// GetMessage 获取消息
func GetMessage(locale Locale, key MessageKey) string {
	globalStore.mu.RLock()
	defer globalStore.mu.RUnlock()

	if msgs, ok := globalStore.messages[locale]; ok {
		if msg, ok := msgs[key]; ok {
			return msg
		}
	}

	// 回退到默认语言
	if msgs, ok := globalStore.messages[DefaultLocale]; ok {
		if msg, ok := msgs[key]; ok {
			return msg
		}
	}

	return string(key)
}

// T 翻译消息（简写）
func T(locale Locale, key MessageKey) string {
	return GetMessage(locale, key)
}

// Tf 翻译消息并格式化
func Tf(locale Locale, key MessageKey, args ...interface{}) string {
	msg := GetMessage(locale, key)
	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}
