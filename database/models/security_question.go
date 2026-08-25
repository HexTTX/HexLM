/******************************************************************************
 *  File: database/models/security_question.go
 *  Description: Data models for security question, providing UserSecurityQuestion and related types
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
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"time"
)

// UserSecurityQuestion 用户密保问题
type UserSecurityQuestion struct {
	ID     string `gorm:"primaryKey;type:varchar(36);column:id" json:"id"`
	UserID string `gorm:"index;not null;type:varchar(36);column:user_id" json:"user_id"`
	AppID  string `gorm:"index;not null;type:varchar(36);column:app_id" json:"app_id"`

	QuestionID int    `gorm:"not null;column:question_id" json:"question_id"`
	Question   string `gorm:"type:text;not null;column:question" json:"question"`
	AnswerHash string `gorm:"size:128;not null;column:answer_hash" json:"-"`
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

const SecurityAnswerHashPrefix = "bcrypt-v1$"

// HashSecurityAnswer creates a versioned, deliberately slow verifier for
// low-entropy security answers. bcrypt carries its own random salt and cost.
func HashSecurityAnswer(answer string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(answer), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return SecurityAnswerHashPrefix + string(hash), nil
}

// VerifySecurityAnswer accepts the current bcrypt format and legacy SHA-256
// records. A legacy match is returned separately so callers can migrate it.
func VerifySecurityAnswer(answer, salt, hash string) (valid bool, legacy bool) {
	if strings.HasPrefix(hash, SecurityAnswerHashPrefix) {
		return bcrypt.CompareHashAndPassword([]byte(strings.TrimPrefix(hash, SecurityAnswerHashPrefix)), []byte(answer)) == nil, false
	}
	if strings.Contains(hash, "$") || salt == "" || len(hash) != sha256.Size*2 {
		return false, false
	}
	computed := HashAnswer(answer, salt)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(hash)) == 1, true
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
