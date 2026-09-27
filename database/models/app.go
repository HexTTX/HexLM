/******************************************************************************
 *  File: database/models/app.go
 *  Description: Data models for application, providing App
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

package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"hexlm/internal/kit"
)

// App 应用模型
type App struct {
	AppID     string         `gorm:"primaryKey;type:varchar(36);not null;column:app_id" json:"app_id"` // ⭐ 修复: 改为 app_id
	UserID    string         `gorm:"index:idx_app_user_status,priority:1;not null;type:varchar(36);column:user_id" json:"user_id"`
	CreatedAt time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	Name          string  `gorm:"index:idx_app_name;size:100;not null;column:name" json:"name"`
	Description   string  `gorm:"size:255;column:description" json:"description"`
	Icon          string  `gorm:"type:text;column:icon" json:"icon"`
	ShopKey       *string `gorm:"uniqueIndex;size:32;column:shop_key" json:"shop_key"`
	LegacyShopKey *string `gorm:"uniqueIndex;size:32;column:legacy_shop_key" json:"legacy_shop_key,omitempty"`

	// 加密模式与凭证: plain(明文), lightweight(轻量), static(静态), dynamic(动态)
	EncryptionMode string `gorm:"default:'dynamic';size:20;column:encryption_mode" json:"encryption_mode"`

	// 对称密钥 (高效模式和混淆模式各自独立)
	SecretKey      string `gorm:"size:64;column:secret_key" json:"-"`
	ObfuscationKey string `gorm:"size:64;column:obfuscation_key" json:"-"`

	// 签名密钥 (用于请求和响应签名验证，与加密密钥分开)
	SignKey          string `gorm:"size:64;column:sign_key" json:"-"`
	SignKeyEncrypted string `gorm:"column:sign_key_encrypted;type:text" json:"-"`

	// 加密存储的密钥（使用 RSA 加密）
	SecretKeyEncrypted       string `gorm:"column:secret_key_encrypted;type:text" json:"-"`
	ObfuscationKeyEncrypted  string `gorm:"column:obfuscation_key_encrypted;type:text" json:"-"`
	MLKEMPrivateKeyEncrypted string `gorm:"column:mlkem_private_key_encrypted;type:text" json:"-"`
	EdPrivateKeyEncrypted    string `gorm:"column:ed_private_key_encrypted;type:text" json:"-"`
	EncryptedSessionKey      string `gorm:"column:encrypted_session_key;type:text" json:"-"`

	// 后量子/非对称密钥 (用于超前模式)
	// MLKEM768 密钥对 (后量子密钥交换)
	MLKEMPublicKey  string `gorm:"column:mlkem_public_key;type:text" json:"mlkem_public_key"`
	MLKEMPrivateKey string `gorm:"column:mlkem_private_key;type:text" json:"-"`

	// Ed25519 密钥对 (顶级签名)
	EdPublicKey  string `gorm:"column:ed_public_key;type:text" json:"ed_public_key"`
	EdPrivateKey string `gorm:"column:ed_private_key;type:text" json:"-"`

	// X25519 密钥对 (用于高效模式和混淆模式的密钥协商)
	// 经典 ECDH 密钥交换，性能优于 Kyber768
	X25519PublicKey           string `gorm:"column:x25519_public_key;type:text" json:"x25519_public_key"`
	X25519PrivateKey          string `gorm:"column:x25519_private_key;type:text" json:"-"`
	X25519PrivateKeyEncrypted string `gorm:"column:x25519_private_key_encrypted;type:text" json:"-"`

	// 业务规则
	LoginMode   string `gorm:"default:'account,card';size:50;column:login_mode" json:"login_mode"`
	BillingMode string `gorm:"default:'time';size:20;column:billing_mode" json:"billing_mode"`

	// 安全风控
	HeartbeatInterval  int    `gorm:"default:60;column:heartbeat_interval" json:"heartbeat_interval"`
	AdaptiveHeartbeat  bool   `gorm:"default:false;column:adaptive_heartbeat" json:"adaptive_heartbeat"`
	MinHeartbeat       int    `gorm:"default:30;column:min_heartbeat" json:"min_heartbeat"`
	MaxHeartbeat       int    `gorm:"default:300;column:max_heartbeat" json:"max_heartbeat"`
	BindDevice         bool   `gorm:"default:true;column:bind_device" json:"bind_device"`
	MaxUnbindsDaily    int    `gorm:"default:3;column:max_unbinds_daily" json:"max_unbinds_daily"`
	UnbindCost         int    `gorm:"default:30;column:unbind_cost" json:"unbind_cost"`           // 转绑扣除点数
	UnbindCostTime     int    `gorm:"default:60;column:unbind_cost_time" json:"unbind_cost_time"` // 转绑扣除时长（分钟）
	DefaultUnbindQuota int    `gorm:"default:3;column:default_unbind_quota" json:"default_unbind_quota"`
	LogCost            bool   `gorm:"default:true;column:log_cost" json:"log_cost"`
	AllowExpiredLogin  bool   `gorm:"default:false;column:allow_expired_login" json:"allow_expired_login"`
	CaptchaScenes      string `gorm:"default:'register';size:50;column:captcha_scenes" json:"captcha_scenes"`

	// 用户鉴权
	AuthMethods          string `gorm:"default:'device,card,manual';size:50;column:auth_methods" json:"auth_methods"`
	ResetCodeCooldown    int    `gorm:"default:60;column:reset_code_cooldown" json:"reset_code_cooldown"`
	ResetCodeDailyLimit  int    `gorm:"default:5;column:reset_code_daily_limit" json:"reset_code_daily_limit"`
	ResetFailLockMinutes int    `gorm:"default:30;column:reset_fail_lock_minutes" json:"reset_fail_lock_minutes"`
	ResetFailMaxAttempts int    `gorm:"default:5;column:reset_fail_max_attempts" json:"reset_fail_max_attempts"`
	ResetDailyLimit      int    `gorm:"default:3;column:reset_daily_limit" json:"reset_daily_limit"`
	ResetLimitCycleDays  int    `gorm:"default:1;column:reset_limit_cycle_days" json:"reset_limit_cycle_days"` // ⭐ 重置周期（天）

	// 并发控制
	AllowMultiInstance bool `gorm:"default:false;column:allow_multi_instance" json:"allow_multi_instance"` // 允许同设备多开
	AllowMultiDevice   bool `gorm:"default:false;column:allow_multi_device" json:"allow_multi_device"`     // 允许多设备登录
	MaxInstances       int  `gorm:"default:1;column:max_instances" json:"max_instances"`                   // 最大实例数
	MaxDevices         int  `gorm:"default:1;column:max_devices" json:"max_devices"`                       // 最大设备数

	// Device and session settings per software line. These are stored and
	// exposed through the admin API only; the current client protocol does not
	// read them yet, so bind_device/max_devices above remain authoritative.
	DeviceQuota        int    `gorm:"not null;default:1;column:device_quota" json:"device_quota"`                 // Devices one identity may bind
	SessionQuota       *int   `gorm:"column:session_quota" json:"session_quota"`                                  // Concurrent online devices; nil means no hard cap
	ReissueTTLSeconds  *int   `gorm:"column:reissue_ttl_seconds" json:"reissue_ttl_seconds"`                      // Session reissue lifetime; nil means platform default
	RateLimitRate      *int   `gorm:"column:rate_limit_rate" json:"rate_limit_rate"`                              // Requests per minute per session; nil means platform default
	GraceWindowSeconds int    `gorm:"not null;default:0;column:grace_window_seconds" json:"grace_window_seconds"` // Offline grace for hardware-key lines only
	PinPolicy          string `gorm:"not null;default:'strict';size:10;column:pin_policy" json:"pin_policy"`      // strict or permit

	// Rebind (device switch) settings per software line. They are stored and
	// exposed through the admin API only; client unbind still follows
	// bind_device/default_unbind_quota/unbind_cost/unbind_cost_time/max_unbinds_daily.
	FreeRebindQuota   int    `gorm:"not null;default:2;column:free_rebind_quota" json:"free_rebind_quota"`               // Free device switches per reset period (single-device mode)
	RebindResetCount  int    `gorm:"not null;default:1;column:rebind_reset_count" json:"rebind_reset_count"`             // Reset period length, in RebindResetUnit
	RebindResetUnit   string `gorm:"not null;default:'month';size:16;column:rebind_reset_unit" json:"rebind_reset_unit"` // month|quarter|year
	RebindOverflow    string `gorm:"not null;default:'purchase';size:16;column:rebind_overflow" json:"rebind_overflow"`  // deduct|purchase: what happens after free switches are used up
	RebindCostPoints  int    `gorm:"not null;default:0;column:rebind_cost_points" json:"rebind_cost_points"`             // Deducted per switch on point-billed lines
	RebindCostSeconds int    `gorm:"not null;default:86400;column:rebind_cost_seconds" json:"rebind_cost_seconds"`       // Deducted per switch on time-billed lines
	DeviceOverflow    string `gorm:"not null;default:'reject';size:16;column:device_overflow" json:"device_overflow"`    // reject|evict: what a new device login does once the multi-device cap is full
	DeviceSwitchCount int    `gorm:"not null;default:10;column:device_switch_count" json:"device_switch_count"`          // Minimum gap between device swaps once the multi-device cap is full, in DeviceSwitchUnit; 0 = no limit
	DeviceSwitchUnit  string `gorm:"not null;default:'day';size:16;column:device_switch_unit" json:"device_switch_unit"` // day|week|month
	RebindStrategy    string `gorm:"not null;default:'mixed';size:16;column:rebind_strategy" json:"rebind_strategy"`     // free|paid|mixed: free switches only, paid switches only, or free first then paid

	// EnterpriseEnabled records whether this software line accepts enterprise
	// (floating-seat) authorization. It is stored only; the client protocol does
	// not read it yet.
	EnterpriseEnabled bool `gorm:"not null;default:false;column:enterprise_enabled" json:"enterprise_enabled"`

	// RiskLevel is the risk control strictness of this software line
	// (relaxed|standard|strict). It is stored only; the risk engine does not
	// read it yet.
	RiskLevel string `gorm:"not null;default:'standard';size:16;column:risk_level" json:"risk_level"`

	// 试用与营销
	AllowRegister     bool   `gorm:"default:true;column:allow_register" json:"allow_register"`
	AllowTrial        bool   `gorm:"default:false;column:allow_trial" json:"allow_trial"`
	TrialTime         int    `gorm:"default:0;column:trial_time" json:"trial_time"`
	TrialPoints       int    `gorm:"default:0;column:trial_points" json:"trial_points"`
	TrialCardType     string `gorm:"default:'none';size:20;column:trial_card_type" json:"trial_card_type"`
	TrialLimitEnabled bool   `gorm:"default:false;column:trial_limit_enabled" json:"trial_limit_enabled"`
	TrialLimit        int    `gorm:"default:1;column:trial_limit" json:"trial_limit"`
	MarketEnabled     bool   `gorm:"default:true;column:market_enabled" json:"market_enabled"`
	MarketAutoDeliver bool   `gorm:"default:true;column:market_auto_deliver" json:"market_auto_deliver"`
	MarketAllowRefund bool   `gorm:"default:false;column:market_allow_refund" json:"market_allow_refund"`
	MarketStockAlert  int    `gorm:"default:10;column:market_stock_alert" json:"market_stock_alert"`
	PromotionEnabled  bool   `gorm:"default:true;column:promotion_enabled" json:"promotion_enabled"`
	AgentEnabled      bool   `gorm:"default:true;column:agent_enabled" json:"agent_enabled"`
	CloudEnabled      bool   `gorm:"default:true;column:cloud_enabled" json:"cloud_enabled"`

	// 版本与状态
	Version     string `gorm:"default:'1.0.0';size:20;column:version" json:"version"`
	MinVersion  string `gorm:"default:'1.0.0';size:20;column:min_version" json:"min_version"`
	ForceUpdate bool   `gorm:"default:false;column:force_update" json:"force_update"`
	Status      string `gorm:"index:idx_app_user_status,priority:2;default:'active';size:20;column:status" json:"status"`
	SortOrder   int    `gorm:"default:0;column:sort_order" json:"sort_order"`

	// LifecycleState/Fence protect app-owned asynchronous work from deletion
	// races. Existing applications begin in the active state with fence zero.
	LifecycleState          string     `gorm:"index:idx_apps_lifecycle_state;not null;default:'active';size:20;column:lifecycle_state" json:"lifecycle_state"`
	LifecycleFence          int64      `gorm:"not null;default:0;column:lifecycle_fence" json:"-"`
	LifecycleClaimToken     string     `gorm:"size:64;not null;default:'';column:lifecycle_claim_token;index:idx_apps_lifecycle_claim_token" json:"-"`
	LifecycleClaimedAt      *time.Time `gorm:"column:lifecycle_claimed_at" json:"-"`
	LifecycleClaimExpiresAt *time.Time `gorm:"column:lifecycle_claim_expires_at;index:idx_apps_lifecycle_claim_expires_at" json:"-"`
}

// IsSupportedEncryptionMode 判断模式是否属于公开应用加密契约。
func IsSupportedEncryptionMode(mode string) bool {
	switch mode {
	case "plain", "lightweight", "static", "dynamic":
		return true
	default:
		return false
	}
}

// Billing modes of a line: rights are sold as time or as coins.
const (
	BillingModeTime   = "time"
	BillingModePoints = "points"
)

// TableName 指定表名
func (App) TableName() string {
	return "apps"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (app *App) BeforeCreate(tx *gorm.DB) (err error) {
	if app.AppID == "" {
		app.AppID = uuid.New().String()
	}
	if app.ShopKey == nil || *app.ShopKey == "" {
		shopKey := GenerateShopKey()
		app.ShopKey = &shopKey
	}
	return nil
}

// GenerateShopKey 生成公开商城入口标识。
func GenerateShopKey() string {
	return GenerateShortShopKey()
}

// GenerateShortShopKey 生成适合公开传播的短商城入口标识。
func GenerateShortShopKey() string {
	const alphabet = "23456789abcdefghijkmnpqrstuvwxyz"
	id := strings.ReplaceAll(uuid.New().String(), "-", "")
	var builder strings.Builder
	builder.Grow(8)
	for i := 0; i < 8; i++ {
		pair := id[i*2 : i*2+2]
		var value byte
		for _, ch := range pair {
			value <<= 4
			switch {
			case ch >= '0' && ch <= '9':
				value += byte(ch - '0')
			case ch >= 'a' && ch <= 'f':
				value += byte(ch-'a') + 10
			}
		}
		builder.WriteByte(alphabet[int(value)%len(alphabet)])
	}
	return builder.String()
}

// BeforeSave 保存前的钩子：加密密钥
func (app *App) BeforeSave(tx *gorm.DB) (err error) {
	// 确保初始化 RSA 密钥对
	if err := kit.InitKeyPair(); err != nil {
		return fmt.Errorf("初始化 RSA 密钥对失败: %w", err)
	}

	if app.SecretKey != "" {
		encryptedSessionKey, encryptedAppKey, err := kit.EncryptAppKey(app.SecretKey)
		if err != nil {
			return fmt.Errorf("加密 SecretKey 失败: %w", err)
		}
		app.SecretKeyEncrypted = encryptedAppKey
		app.EncryptedSessionKey = encryptedSessionKey
		app.SecretKey = "" // 清空明文
	}
	for _, key := range app.privateKeyFields() {
		if err := key.encrypt(app.EncryptedSessionKey); err != nil {
			return err
		}
	}

	return nil
}

// AfterFind 查询后的钩子：解密密钥
func (app *App) AfterFind(tx *gorm.DB) (err error) {
	// 确保初始化 RSA 密钥对
	if err := kit.InitKeyPair(); err != nil {
		return fmt.Errorf("初始化 RSA 密钥对失败: %w", err)
	}

	for _, key := range app.privateKeyFields() {
		if err := key.decrypt(app.EncryptedSessionKey); err != nil {
			return err
		}
	}

	return nil
}

type appPrivateKeyField struct {
	name      string
	plaintext *string
	encrypted *string
}

func (app *App) privateKeyFields() []appPrivateKeyField {
	return []appPrivateKeyField{
		{name: "SecretKey", plaintext: &app.SecretKey, encrypted: &app.SecretKeyEncrypted},
		{name: "ObfuscationKey", plaintext: &app.ObfuscationKey, encrypted: &app.ObfuscationKeyEncrypted},
		{name: "SignKey", plaintext: &app.SignKey, encrypted: &app.SignKeyEncrypted},
		{name: "MLKEMPrivateKey", plaintext: &app.MLKEMPrivateKey, encrypted: &app.MLKEMPrivateKeyEncrypted},
		{name: "EdPrivateKey", plaintext: &app.EdPrivateKey, encrypted: &app.EdPrivateKeyEncrypted},
		{name: "X25519PrivateKey", plaintext: &app.X25519PrivateKey, encrypted: &app.X25519PrivateKeyEncrypted},
	}
}

func (field appPrivateKeyField) encrypt(sessionKey string) error {
	if *field.plaintext == "" || sessionKey == "" {
		return nil
	}
	encrypted, err := kit.EncryptAppKeyWithSessionKey(*field.plaintext, sessionKey)
	if err != nil {
		return fmt.Errorf("加密 %s 失败: %w", field.name, err)
	}
	*field.encrypted = encrypted
	*field.plaintext = ""
	return nil
}

func (field appPrivateKeyField) decrypt(sessionKey string) error {
	if *field.encrypted == "" || sessionKey == "" {
		return nil
	}
	decrypted, err := kit.DecryptAppKey(sessionKey, *field.encrypted)
	if err != nil {
		return fmt.Errorf("解密 %s 失败: %w", field.name, err)
	}
	*field.plaintext = decrypted
	return nil
}
