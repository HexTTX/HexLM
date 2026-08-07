package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
	"time"
)

// Card 卡密
type Card struct {
	CardID    string         `gorm:"primaryKey;type:varchar(36);column:card_id" json:"id"`
	CreatedAt time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	// 归属应用
	AppID string `gorm:"index:idx_card_app_status,priority:1;not null;type:varchar(36);column:app_id" json:"app_id"`

	// 归属代理商（可选，管理员创建的卡密无此字段）
	AgentID string `gorm:"index;type:varchar(36);column:agent_id" json:"agent_id"`

	// 卡密信息
	Code string `gorm:"index:idx_card_code;uniqueIndex;size:32;not null;column:code" json:"code"`
	Type string `gorm:"size:32;not null;column:type" json:"type"`

	// 用途类型: login(登录卡), recharge(充值卡)
	UsageType string `gorm:"size:20;default:'login';column:usage_type" json:"usage_type"`

	// 充值值
	TimeValue         int  `gorm:"default:0;column:time_value" json:"time_value"`
	PointsValue       int  `gorm:"default:0;column:points_value" json:"points_value"`
	IsPermanent       bool `gorm:"default:false;column:is_permanent" json:"is_permanent"`
	IsUnlimitedPoints bool `gorm:"default:false;column:is_unlimited_points" json:"is_unlimited_points"`
	UnbindQuota       int  `gorm:"default:1;column:unbind_quota" json:"unbind_quota"`

	// 状态: unused, bound, recharged, expired, disabled
	Status string `gorm:"index:idx_card_app_status,priority:2;size:20;default:'unused';column:status" json:"status"`

	// 使用信息
	UsedBy *string    `gorm:"index:idx_card_used_by;type:varchar(36);column:used_by" json:"used_by"`
	UsedAt *time.Time `gorm:"column:used_at" json:"used_at"`

	// 有效期
	ExpiresAt *time.Time `gorm:"index;column:expires_at" json:"expires_at"`

	// 批次（用于批量管理）
	BatchNo string `gorm:"size:32;index;column:batch_no" json:"batch_no"`

	// 备注
	Remark string `gorm:"size:255;column:remark" json:"remark"`
}

// TableName 指定表名
func (Card) TableName() string {
	return "cards"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (c *Card) BeforeCreate(tx *gorm.DB) (err error) {
	if c.CardID == "" {
		c.CardID = uuid.New().String()
	}
	return nil
}

// CardStatus 卡密状态枚举
const (
	CardStatusUnused    = "unused"    // 未使用
	CardStatusBound     = "bound"     // 已绑定（登录卡首次登录绑定用户，允许二次登录）
	CardStatusRecharged = "recharged" // 已充值（充值卡已使用，不可再登录）
	CardStatusExpired   = "expired"   // 已过期
	CardStatusDisabled  = "disabled"  // 已禁用
)

// CardUsageType 卡密用途类型
const (
	CardUsageLogin    = "login"    // 登录卡：允许登录，首次登录绑定用户后可二次登录
	CardUsageRecharge = "recharge" // 充值卡：仅允许充值，不可登录
	CardUsageUnbind   = "unbind"   // 解绑卡：用于设备转绑
)

// CardType 预设卡密类型
var CardTypes = map[string]struct {
	Label  string
	Time   int
	Points int
}{
	"trial":      {Label: "体验卡", Time: 1440, Points: 10},
	"week":       {Label: "周卡", Time: 10080, Points: 0},
	"month":      {Label: "月卡", Time: 43200, Points: 0},
	"quarter":    {Label: "季卡", Time: 129600, Points: 0},
	"year":       {Label: "年卡", Time: 525600, Points: 500},
	"points_100": {Label: "100点数", Time: 0, Points: 100},
	"points_500": {Label: "500点数", Time: 0, Points: 500},
}

// IsExpired 检查卡密是否过期
func (c *Card) IsExpired() bool {
	if c.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*c.ExpiresAt)
}
