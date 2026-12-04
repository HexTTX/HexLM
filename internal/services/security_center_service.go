/******************************************************************************
 *  File: internal/services/security_center_service.go
 *  Description: Business service for service, providing SecurityCenterConfigInput and related types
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

package services

import (
	"context"
	"fmt"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SecurityCenterConfigInput 是安全中心配置保存参数。
type SecurityCenterConfigInput struct {
	Key   string
	Value string
}

// JWTActionLogInput 是 JWT 操作日志参数。
type JWTActionLogInput struct {
	UserID    string
	Action    string
	Version   int
	IP        string
	UserAgent string
}

// SecurityCenterService 管理安全中心 DB 写入。
type SecurityCenterService struct {
	db *gorm.DB
}

// NewSecurityCenterService 创建安全中心服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewSecurityCenterService(db ...*gorm.DB) *SecurityCenterService {
	selectedDB := selectServiceDB(db...)
	return &SecurityCenterService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *SecurityCenterService) WithContext(ctx context.Context) *SecurityCenterService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// SaveConfig 保存单个安全中心配置。
func (s *SecurityCenterService) SaveConfig(key, value string, now time.Time) error {
	return s.SaveConfigs([]SecurityCenterConfigInput{{Key: key, Value: value}}, now)
}

// SaveConfigs 批量保存安全中心配置。
func (s *SecurityCenterService) SaveConfigs(configs []SecurityCenterConfigInput, now time.Time) error {
	if now.IsZero() {
		now = time.Now()
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, input := range configs {
			cfg := models.SystemConfig{
				ID:        uuid.New().String(),
				Key:       input.Key,
				Value:     input.Value,
				Category:  "security",
				Encrypted: false,
				UpdatedAt: now,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value", "category", "updated_at"}),
			}).Create(&cfg).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		keys := make([]string, 0, len(configs))
		for _, input := range configs {
			keys = append(keys, input.Key)
		}
		InvalidateSystemConfigCache(s.db, keys...)
	}
	return err
}

// CreateJWTActionLog 写入 JWT 操作日志。
func (s *SecurityCenterService) CreateJWTActionLog(input JWTActionLogInput) error {
	return s.db.Create(&models.OperationLog{
		LogID:     uuid.New().String(),
		CreatedAt: time.Now(),
		UserID:    input.UserID,
		Module:    "security_center",
		Action:    input.Action,
		TargetID:  "jwt",
		Detail:    fmt.Sprintf("jwt_version=%d", input.Version),
		IP:        input.IP,
		UserAgent: input.UserAgent,
		Success:   true,
	}).Error
}
