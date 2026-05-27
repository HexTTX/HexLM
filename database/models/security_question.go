package models

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"time"
)

// PresetSecurityQuestion 预设密保问题
type PresetSecurityQuestion struct {
	QuestionID int       `gorm:"primaryKey;column:question_id" json:"question_id"`
	Question   string    `gorm:"type:text;not null;column:question" json:"question"`
	Category   string    `gorm:"size:50;column:category" json:"category"`
	Status     string    `gorm:"size:20;default:'active';column:status" json:"status"`
	SortOrder  int       `gorm:"default:0;column:sort_order" json:"sort_order"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名
func (PresetSecurityQuestion) TableName() string {
	return "preset_security_questions"
}

// UserSecurityQuestion 用户密保问题
type UserSecurityQuestion struct {
	ID     string `gorm:"primaryKey;type:varchar(36);column:id" json:"id"`
	UserID string `gorm:"index;not null;type:varchar(36);column:user_id" json:"user_id"`
	AppID  string `gorm:"index;not null;type:varchar(36);column:app_id" json:"app_id"`

	QuestionID int    `gorm:"not null;column:question_id" json:"question_id"`
	Question   string `gorm:"type:text;not null;column:question" json:"question"`
	AnswerHash string `gorm:"size:64;not null;column:answer_hash" json:"-"`
	Salt       string `gorm:"size:32;not null;column:salt" json:"-"`

	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 指定表名
func (UserSecurityQuestion) TableName() string {
	return "user_security_questions"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (usq *UserSecurityQuestion) BeforeCreate(tx *gorm.DB) (err error) {
	if usq.ID == "" {
		usq.ID = uuid.New().String()
	}
	return nil
}

// SecurityQuestionLog 密保问题使用记录
type SecurityQuestionLog struct {
	LogID  string `gorm:"primaryKey;type:varchar(36);column:log_id" json:"log_id"`
	UserID string `gorm:"index;not null;type:varchar(36);column:user_id" json:"user_id"`
	AppID  string `gorm:"index;not null;type:varchar(36);column:app_id" json:"app_id"`

	Action     string `gorm:"size:20;not null;column:action" json:"action"`
	QuestionID int    `gorm:"column:question_id" json:"question_id"`
	Success    bool   `gorm:"column:success" json:"success"`
	IP         string `gorm:"size:45;column:ip" json:"ip"`
	UserAgent  string `gorm:"size:255;column:user_agent" json:"user_agent"`

	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名
func (SecurityQuestionLog) TableName() string {
	return "security_question_logs"
}

// BeforeCreate 创建前的钩子：生成 UUID
func (sql *SecurityQuestionLog) BeforeCreate(tx *gorm.DB) (err error) {
	if sql.LogID == "" {
		sql.LogID = uuid.New().String()
	}
	return nil
}

// =====================================================
// 工具函数
// =====================================================

// GenerateSalt 生成随机盐值（32位十六进制字符串）
func GenerateSalt() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// HashAnswer 哈希答案（使用 SHA256(answer + salt)）
func HashAnswer(answer, salt string) string {
	hash := sha256.Sum256([]byte(answer + salt))
	return hex.EncodeToString(hash[:])
}

// VerifyAnswer 验证答案
func VerifyAnswer(answer, salt, hash string) bool {
	return HashAnswer(answer, salt) == hash
}

// =====================================================
// 枚举常量
// =====================================================

// SecurityQuestionAction 密保问题操作类型
const (
	SecurityQuestionActionSet    = "set"
	SecurityQuestionActionVerify = "verify"
	SecurityQuestionActionReset  = "reset"
)

// PresetSecurityQuestionCategory 预设问题分类
const (
	PresetQuestionCategoryPersonal = "personal"
	PresetQuestionCategoryFamily   = "family"
	PresetQuestionCategoryWork     = "work"
	PresetQuestionCategoryOther    = "other"
)

// PresetSecurityQuestionStatus 预设问题状态
const (
	PresetQuestionStatusActive   = "active"
	PresetQuestionStatusDisabled = "disabled"
)
