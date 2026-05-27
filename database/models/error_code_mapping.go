package models

import (
	"time"

	"gorm.io/gorm"
)

// ErrorCodeMapping 状态码映射模型
// 用于将内部状态码映射为对外传输的状态码，防止状态码被检测分析
type ErrorCodeMapping struct {
	ID           uint           `gorm:"primaryKey;autoIncrement" json:"id"`
	AppID        string         `gorm:"uniqueIndex:idx_app_original;not null;type:varchar(36);column:app_id" json:"app_id"`
	OriginalCode int            `gorm:"uniqueIndex:idx_app_original;not null;column:original_code" json:"original_code"` // 原始状态码
	MappedCode   int            `gorm:"not null;column:mapped_code" json:"mapped_code"`                                  // 映射后的状态码
	CreatedAt    time.Time      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index;column:deleted_at" json:"-"`

	// 关联
	App *App `gorm:"foreignKey:AppID;references:AppID" json:"app,omitempty"`
}

// TableName 指定表名
func (ErrorCodeMapping) TableName() string {
	return "error_code_mappings"
}

// BeforeCreate 创建前的钩子
func (m *ErrorCodeMapping) BeforeCreate(tx *gorm.DB) (err error) {
	if m.ID == 0 {
		m.ID = uint(time.Now().UnixNano())
	}
	return nil
}

// GenerateRandomMappedCode 生成随机映射状态码
// 生成范围: 1000-9999
func GenerateRandomMappedCode() int {
	// 使用时间戳生成伪随机数，范围 1000-9999
	// 实际应用中应使用 crypto/rand
	return int(time.Now().UnixNano()%9000) + 1000
}

// GetDefaultMappings 获取默认状态码列表
func GetDefaultMappings() []int {
	return []int{
		// 通用状态码 100-199
		100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114,
		// 认证相关 200-299
		200, 201, 202, 203, 204, 205, 206, 207, 208, 209, 210, 211, 212,
		// 设备相关 300-399
		300, 301, 302, 303, 304, 305,
		// 账号相关 400-499
		400, 401, 402, 403, 404, 405, 406, 407, 408, 409, 410,
		// 卡密相关 500-599
		500, 501, 502, 503, 504, 505,
		// 验证码相关 600-699
		600, 601, 602, 603, 604, 605,
	}
}

// BatchCreateMappings 批量创建映射
func BatchCreateMappings(appID string, mappings map[int]int) []ErrorCodeMapping {
	var result []ErrorCodeMapping
	now := time.Now()
	for original, mapped := range mappings {
		result = append(result, ErrorCodeMapping{
			AppID:        appID,
			OriginalCode: original,
			MappedCode:   mapped,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}
	return result
}
