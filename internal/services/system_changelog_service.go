/******************************************************************************
 *  File: internal/services/system_changelog_service.go
 *  Description: Business service for system / service, providing SystemChangelogItem and related types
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
	"encoding/json"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// SystemChangelogItem 是旧 DB 更新日志迁移到文件前的中间结构。
type SystemChangelogItem struct {
	ID      string
	Version string
	Date    string
	Tag     string
	Changes []models.ChangeItem
}

// SystemChangelogService 管理系统更新日志旧 DB fallback。
type SystemChangelogService struct {
	db *gorm.DB
}

// NewSystemChangelogService 创建系统更新日志服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewSystemChangelogService(db ...*gorm.DB) *SystemChangelogService {
	selectedDB := selectServiceDB(db...)
	return &SystemChangelogService{db: selectedDB}
}

// LoadLegacyDBItems 从旧 changelogs 表读取最多 100 条更新日志，并解析 changes JSON。
func (s *SystemChangelogService) LoadLegacyDBItems() ([]SystemChangelogItem, error) {
	var changelogs []models.Changelog
	if err := s.db.Order("created_at DESC, changelog_id DESC").Limit(100).Find(&changelogs).Error; err != nil {
		return nil, err
	}

	items := make([]SystemChangelogItem, 0, len(changelogs))
	for _, log := range changelogs {
		var changes []models.ChangeItem
		if log.Changes != "" {
			if err := json.Unmarshal([]byte(log.Changes), &changes); err != nil {
				continue
			}
		}

		items = append(items, SystemChangelogItem{
			ID:      log.ChangelogID,
			Version: log.Version,
			Date:    log.Date,
			Tag:     log.Tag,
			Changes: changes,
		})
	}

	return items, nil
}
