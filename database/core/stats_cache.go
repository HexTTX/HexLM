/******************************************************************************
 *  File: database/core/stats_cache.go
 *  Description: Core database for statistics, providing DashboardStats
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

package core

import (
	"encoding/json"
	"time"

	"hexlm/database/models"
)

const (
	StatsCachePrefix = "stats:dashboard:"
	StatsCacheTTL    = 30 * time.Second // 30秒刷新一次
)

type DashboardStats struct {
	TotalApps         int64     `json:"total_apps"`
	ActiveApps        int64     `json:"active_apps"`
	TotalUsers        int64     `json:"total_users"`
	OnlineUsers       int64     `json:"online_users"`
	TodayNewUsers     int64     `json:"today_new_users"`
	TodayActiveUsers  int64     `json:"today_active_users"`
	YesterdayNewUsers int64     `json:"yesterday_new_users"`
	UserGrowth        float64   `json:"user_growth"`
	OnlineChange      float64   `json:"online_change"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// GetDashboardStats 获取仪表盘统计（带缓存）
func GetDashboardStats(appID string) (*DashboardStats, error) {
	cacheKey := StatsCachePrefix + appID

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var stats DashboardStats
			if err := json.Unmarshal([]byte(cached), &stats); err == nil {
				return &stats, nil
			}
		}
	}

	// 2. 缓存未命中，执行统计查询
	stats, err := calculateDashboardStats(appID)
	if err != nil {
		return nil, err
	}

	// 3. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(stats); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "dashboard_stats", StatsCacheTTL)
		}
	}

	return stats, nil
}

// calculateDashboardStats 执行实际的统计查询
func calculateDashboardStats(appID string) (*DashboardStats, error) {
	var stats DashboardStats

	// 使用单次查询获取所有统计
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	cutoff := time.Now().Add(-120 * time.Second)
	appIDs := []string{appID}

	err := DB.Raw(`
		SELECT
			(SELECT COUNT(*) FROM apps WHERE user_id = ? AND deleted_at IS NULL) as total_apps,
			(SELECT COUNT(*) FROM apps WHERE user_id = ? AND deleted_at IS NULL AND status = ?) as active_apps,
			(SELECT COUNT(*) FROM license_users WHERE app_id IN ? AND deleted_at IS NULL) as total_users,
			(SELECT COUNT(DISTINCT sessions.user_id) FROM sessions
			 INNER JOIN license_users ON sessions.user_id = license_users.user_id AND sessions.app_id = license_users.app_id AND license_users.deleted_at IS NULL
			 WHERE sessions.app_id IN ? AND sessions.status = ? AND sessions.last_heartbeat_at > ?) as online_users,
			(SELECT COUNT(*) FROM license_users
			 WHERE app_id IN ? AND deleted_at IS NULL AND DATE(created_at) = ?) as today_new_users,
			(SELECT COUNT(*) FROM license_users
			 WHERE app_id IN ? AND deleted_at IS NULL AND DATE(last_login_at) = ?) as today_active_users,
			(SELECT COUNT(*) FROM license_users
			 WHERE app_id IN ? AND deleted_at IS NULL AND DATE(created_at) = ?) as yesterday_new_users
	`,
		appID, appID, "active",
		appIDs, appIDs, models.SessionStatusOnline, cutoff,
		appIDs, today,
		appIDs, today,
		appIDs, yesterday).Scan(&stats).Error

	stats.UpdatedAt = time.Now()

	// 计算增长率
	if stats.YesterdayNewUsers > 0 {
		stats.UserGrowth = float64(stats.TodayNewUsers-stats.YesterdayNewUsers) / float64(stats.YesterdayNewUsers) * 100
	}

	return &stats, err
}

// RefreshDashboardStats 主动刷新统计缓存（后台定时任务调用）
func RefreshDashboardStats(appID string) {
	stats, err := calculateDashboardStats(appID)
	if err == nil && Cache != nil {
		cacheKey := StatsCachePrefix + appID
		if data, err := json.Marshal(stats); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "dashboard_stats", StatsCacheTTL)
		}
	}
}
