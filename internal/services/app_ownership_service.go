/******************************************************************************
 *  File: internal/services/app_ownership_service.go
 *  Description: Business service for application / service, providing AppOwnershipService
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

	"hexlm/database/models"

	"gorm.io/gorm"
)

// AppOwnershipService 管理应用归属校验查询。
type AppOwnershipService struct {
	db *gorm.DB
}

// NewAppOwnershipService 创建应用归属校验服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAppOwnershipService(db ...*gorm.DB) *AppOwnershipService {
	return &AppOwnershipService{db: selectServiceDB(db...)}
}

// WithContext returns an immutable request-scoped service instance.
func (s *AppOwnershipService) WithContext(ctx context.Context) *AppOwnershipService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// OwnsApp 检查用户是否拥有指定应用。查询失败时按无权限处理。
func (s *AppOwnershipService) OwnsApp(userID, appID string) bool {
	owned, _ := s.OwnsAppWithError(userID, appID)
	return owned
}

// OwnsAppWithError keeps database failures distinct from an ownership miss.
func (s *AppOwnershipService) OwnsAppWithError(userID, appID string) (bool, error) {
	if userID == "" || appID == "" {
		return false, nil
	}

	var count int64
	if err := s.db.Model(&models.App{}).
		Where("app_id = ? AND user_id = ?", appID, userID).
		Count(&count).Error; err != nil {
		return false, err
	}

	return count > 0, nil
}
