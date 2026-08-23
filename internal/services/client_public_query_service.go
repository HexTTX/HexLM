/******************************************************************************
 *  File: internal/services/client_public_query_service.go
 *  Description: Business service for client / query / service, providing ClientPublicQueryService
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
	"errors"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrClientVersionNotFound = errors.New("client version not found")

// ClientPublicQueryService 管理客户端公共只读查询。
type ClientPublicQueryService struct {
	db *gorm.DB
}

// NewClientPublicQueryService 创建客户端公共查询服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewClientPublicQueryService(db ...*gorm.DB) *ClientPublicQueryService {
	selectedDB := selectServiceDB(db...)
	return &ClientPublicQueryService{db: selectedDB}
}

// GetLoginAnnouncements 获取登录触发公告。保持旧行为：查询失败时返回空列表，不阻断登录主流程。
func (s *ClientPublicQueryService) GetLoginAnnouncements(ctx context.Context, appID string, now time.Time) []models.Announcement {
	return s.GetLoginAnnouncementsForAudience(ctx, appID, now, ClientAnnouncementAudience{})
}

// GetLoginAnnouncementsForAudience applies the client's user and version scope before limiting results.
func (s *ClientPublicQueryService) GetLoginAnnouncementsForAudience(ctx context.Context, appID string, now time.Time, audience ClientAnnouncementAudience) []models.Announcement {
	if now.IsZero() {
		now = time.Now()
	}

	var announcements []models.Announcement
	query := s.db.WithContext(ctx).Where("app_id = ? AND status = ? AND trigger_type = ?",
		appID, models.AnnouncementStatusPublished, "login")
	query = applyAnnouncementAudience(query, audience)
	err := query.
		Where("expires_at IS NULL OR expires_at > ?", now).
		Order("priority DESC, published_at DESC").
		Limit(5).
		Find(&announcements).Error
	if err != nil {
		return []models.Announcement{}
	}

	return announcements
}

// FindLatestClientVersion 按平台查找客户端可用最新版本。
func (s *ClientPublicQueryService) FindLatestClientVersion(ctx context.Context, appID, platform string) (*models.AppVersion, error) {
	var latestVersion models.AppVersion
	query := s.db.WithContext(ctx).Where("app_id = ? AND status = ?", appID, models.AppVersionStatusActive)
	if platform != "all" {
		query = query.Where("platform IN (?, ?)", "all", platform).Order(clause.OrderBy{
			Expression: clause.Expr{
				SQL:  "version_code DESC, CASE WHEN platform = ? THEN 0 ELSE 1 END",
				Vars: []interface{}{platform},
			},
		})
	} else {
		query = query.Order("version_code DESC")
	}

	result := query.Limit(1).Find(&latestVersion)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrClientVersionNotFound
	}

	return &latestVersion, nil
}
