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
	SecretKey      string `gorm:"size:64;column:secret_key" json:"secret_key"`
	ObfuscationKey string `gorm:"size:64;column:obfuscation_key" json:"obfuscation_key"`

	// 签名密钥 (用于请求和响应签名验证，与加密密钥分开)
	SignKey          string `gorm:"size:64;column:sign_key" json:"sign_key"`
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

	// 加密 SecretKey
	if app.SecretKey != "" {
		encryptedSessionKey, encryptedAppKey, err := kit.EncryptAppKey(app.SecretKey)
		if err != nil {
			return fmt.Errorf("加密 SecretKey 失败: %w", err)
		}
		app.SecretKeyEncrypted = encryptedAppKey
		app.EncryptedSessionKey = encryptedSessionKey
		app.SecretKey = "" // 清空明文
	}

	// 加密 ObfuscationKey（使用相同的会话密钥）
	if app.ObfuscationKey != "" && app.EncryptedSessionKey != "" {
		encryptedAppKey, err := kit.EncryptAppKeyWithSessionKey(app.ObfuscationKey, app.EncryptedSessionKey)
		if err != nil {
			return fmt.Errorf("加密 ObfuscationKey 失败: %w", err)
		}
		app.ObfuscationKeyEncrypted = encryptedAppKey
		app.ObfuscationKey = "" // 清空明文
	}

	// 加密 SignKey（使用相同的会话密钥）
	if app.SignKey != "" && app.EncryptedSessionKey != "" {
		encryptedAppKey, err := kit.EncryptAppKeyWithSessionKey(app.SignKey, app.EncryptedSessionKey)
		if err != nil {
			return fmt.Errorf("加密 SignKey 失败: %w", err)
		}
		app.SignKeyEncrypted = encryptedAppKey
		app.SignKey = "" // 清空明文
	}

	// 加密 MLKEMPrivateKey（使用相同的会话密钥）
	if app.MLKEMPrivateKey != "" && app.EncryptedSessionKey != "" {
		encryptedAppKey, err := kit.EncryptAppKeyWithSessionKey(app.MLKEMPrivateKey, app.EncryptedSessionKey)
		if err != nil {
			return fmt.Errorf("加密 MLKEMPrivateKey 失败: %w", err)
		}
		app.MLKEMPrivateKeyEncrypted = encryptedAppKey
		app.MLKEMPrivateKey = "" // 清空明文
	}

	// 加密 EdPrivateKey（使用相同的会话密钥）
	if app.EdPrivateKey != "" && app.EncryptedSessionKey != "" {
		encryptedAppKey, err := kit.EncryptAppKeyWithSessionKey(app.EdPrivateKey, app.EncryptedSessionKey)
		if err != nil {
			return fmt.Errorf("加密 EdPrivateKey 失败: %w", err)
		}
		app.EdPrivateKeyEncrypted = encryptedAppKey
		app.EdPrivateKey = "" // 清空明文
	}

	// 加密 X25519PrivateKey（使用相同的会话密钥）
	if app.X25519PrivateKey != "" && app.EncryptedSessionKey != "" {
		encryptedAppKey, err := kit.EncryptAppKeyWithSessionKey(app.X25519PrivateKey, app.EncryptedSessionKey)
		if err != nil {
			return fmt.Errorf("加密 X25519PrivateKey 失败: %w", err)
		}
		app.X25519PrivateKeyEncrypted = encryptedAppKey
		app.X25519PrivateKey = "" // 清空明文
	}

	return nil
}

// AfterFind 查询后的钩子：解密密钥
func (app *App) AfterFind(tx *gorm.DB) (err error) {
	// 确保初始化 RSA 密钥对
	if err := kit.InitKeyPair(); err != nil {
		return fmt.Errorf("初始化 RSA 密钥对失败: %w", err)
	}

	// 解密 SecretKey
	if app.SecretKeyEncrypted != "" && app.EncryptedSessionKey != "" {
		decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.SecretKeyEncrypted)
		if err != nil {
			return fmt.Errorf("解密 SecretKey 失败: %w", err)
		}
		app.SecretKey = decrypted
	}

	// 解密 ObfuscationKey
	if app.ObfuscationKeyEncrypted != "" && app.EncryptedSessionKey != "" {
		decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.ObfuscationKeyEncrypted)
		if err != nil {
			return fmt.Errorf("解密 ObfuscationKey 失败: %w", err)
		}
		app.ObfuscationKey = decrypted
	}

	// 解密 SignKey
	if app.SignKeyEncrypted != "" && app.EncryptedSessionKey != "" {
		decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.SignKeyEncrypted)
		if err != nil {
			return fmt.Errorf("解密 SignKey 失败: %w", err)
		}
		app.SignKey = decrypted
	}

	// 解密 MLKEMPrivateKey
	if app.MLKEMPrivateKeyEncrypted != "" && app.EncryptedSessionKey != "" {
		decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.MLKEMPrivateKeyEncrypted)
		if err != nil {
			return fmt.Errorf("解密 MLKEMPrivateKey 失败: %w", err)
		}
		app.MLKEMPrivateKey = decrypted
	}

	// 解密 EdPrivateKey
	if app.EdPrivateKeyEncrypted != "" && app.EncryptedSessionKey != "" {
		decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.EdPrivateKeyEncrypted)
		if err != nil {
			return fmt.Errorf("解密 EdPrivateKey 失败: %w", err)
		}
		app.EdPrivateKey = decrypted
	}

	// 解密 X25519PrivateKey
	if app.X25519PrivateKeyEncrypted != "" && app.EncryptedSessionKey != "" {
		decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.X25519PrivateKeyEncrypted)
		if err != nil {
			return fmt.Errorf("解密 X25519PrivateKey 失败: %w", err)
		}
		app.X25519PrivateKey = decrypted
	}

	return nil
}
