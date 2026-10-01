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
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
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

	// 业务规则
	LoginMode   string `gorm:"default:'account,card';size:50;column:login_mode" json:"login_mode"`
	BillingMode string `gorm:"default:'time';size:20;column:billing_mode" json:"billing_mode"`

	// Device and session settings per software line. These are stored and
	// exposed through the admin API only; the current client protocol does not
	// read them yet.
	DeviceQuota        int    `gorm:"not null;default:1;column:device_quota" json:"device_quota"`                 // Devices one identity may bind
	SessionQuota       *int   `gorm:"column:session_quota" json:"session_quota"`                                  // Concurrent online devices; nil means no hard cap
	ReissueTTLSeconds  *int   `gorm:"column:reissue_ttl_seconds" json:"reissue_ttl_seconds"`                      // Session reissue lifetime; nil means platform default
	RateLimitRate      *int   `gorm:"column:rate_limit_rate" json:"rate_limit_rate"`                              // Requests per minute per session; nil means platform default
	GraceWindowSeconds int    `gorm:"not null;default:0;column:grace_window_seconds" json:"grace_window_seconds"` // Offline grace for hardware-key lines only
	PinPolicy          string `gorm:"not null;default:'strict';size:10;column:pin_policy" json:"pin_policy"`      // strict or permit

	// Rebind (device switch) settings per software line. They are stored and
	// exposed through the admin API only; the client protocol does not read them yet.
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
	// (floating-seat) authorization: organizations open only on lines that do, and
	// it stays on while any organization of the line is not disabled.
	EnterpriseEnabled bool `gorm:"not null;default:false;column:enterprise_enabled" json:"enterprise_enabled"`

	// RiskLevel is the risk control strictness of this software line
	// (relaxed|standard|strict). It is stored only; the risk engine does not
	// read it yet.
	RiskLevel string `gorm:"not null;default:'standard';size:16;column:risk_level" json:"risk_level"`

	// OAuthSignup is how far third-party sign-in is open on this line: off, bind_only (existing
	// identities may sign in and add a key) or full (new identities may sign up too, by scan or by
	// account as the sign-up policy offers). The admin page only offers bind_only and full.
	OAuthSignup string `gorm:"not null;default:'bind_only';size:16;column:oauth_signup" json:"oauth_signup"`

	// CodeSignKey is the owner's code signing public key, standard base64 of an Ed25519 key. The
	// manifests of the line's versions are checked against it; terminals embed the same key when
	// they are built, so it is set and replaced only through its own audited route.
	CodeSignKey string `gorm:"not null;default:'';size:64;column:code_sign_key" json:"code_sign_key"`

	// PayRefs is which merchant config of the owner each wallet uses, as a JSON object from wallet
	// to merchant config ID; a wallet left out falls back to the owner's defaults. Changed only
	// through the merchant config routes.
	PayRefs string `gorm:"not null;default:'';size:128;column:pay_refs" json:"-"`

	// 营销与扩展
	MarketEnabled     bool `gorm:"default:true;column:market_enabled" json:"market_enabled"`
	MarketAllowRefund bool `gorm:"default:false;column:market_allow_refund" json:"market_allow_refund"`
	PromotionEnabled  bool `gorm:"default:true;column:promotion_enabled" json:"promotion_enabled"`
	AgentEnabled      bool `gorm:"default:true;column:agent_enabled" json:"agent_enabled"`
	CloudEnabled      bool `gorm:"default:true;column:cloud_enabled" json:"cloud_enabled"`

	// 状态
	Status    string `gorm:"index:idx_app_user_status,priority:2;default:'active';size:20;column:status" json:"status"`
	SortOrder int    `gorm:"default:0;column:sort_order" json:"sort_order"`

	// LatestVersion is the newest active client version, filled when listing lines; not stored.
	LatestVersion string `gorm:"-" json:"-"`

	// LifecycleState/Fence protect app-owned asynchronous work from deletion
	// races. Existing applications begin in the active state with fence zero.
	LifecycleState          string     `gorm:"index:idx_apps_lifecycle_state;not null;default:'active';size:20;column:lifecycle_state" json:"lifecycle_state"`
	LifecycleFence          int64      `gorm:"not null;default:0;column:lifecycle_fence" json:"-"`
	LifecycleClaimToken     string     `gorm:"size:64;not null;default:'';column:lifecycle_claim_token;index:idx_apps_lifecycle_claim_token" json:"-"`
	LifecycleClaimedAt      *time.Time `gorm:"column:lifecycle_claimed_at" json:"-"`
	LifecycleClaimExpiresAt *time.Time `gorm:"column:lifecycle_claim_expires_at;index:idx_apps_lifecycle_claim_expires_at" json:"-"`
}

// How far third-party sign-in is open on a line.
// AppStatusActive is the status of a line that serves terminals; any other status closes its gate.
const AppStatusActive = "active"

const (
	OAuthSignupOff      = "off"
	OAuthSignupBindOnly = "bind_only"
	OAuthSignupFull     = "full"
)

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
