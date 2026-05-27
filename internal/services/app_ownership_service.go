package services

import (
	"hexmlm/database/models"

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

// OwnsApp 检查用户是否拥有指定应用。查询失败时按无权限处理。
func (s *AppOwnershipService) OwnsApp(userID, appID string) bool {
	if userID == "" || appID == "" {
		return false
	}

	var count int64
	if err := s.db.Model(&models.App{}).
		Where("app_id = ? AND user_id = ?", appID, userID).
		Count(&count).Error; err != nil {
		return false
	}

	return count > 0
}
