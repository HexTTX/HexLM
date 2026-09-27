/******************************************************************************
 *  File: api/dashboard.go
 *  Description: HTTP API handlers for dashboard, providing DashboardStats and related types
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

package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/services"
)

const dashboardUserStatsLoadError = "加载用户统计失败"

// dashboardRegionStatsLoadError 是获取地区分布失败时的统一错误文案。
const dashboardRegionStatsLoadError = "获取地区分布失败"

// DashboardStats 仪表盘统计响应
type DashboardStats = services.DashboardStats

// GetDashboardStats 获取仪表盘统计数据
func GetDashboardStats(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}

	stats, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetDashboardStats(userID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载仪表盘统计失败"})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// RealtimeStats 实时统计（可选的 WebSocket 端点数据）
type RealtimeStats = services.RealtimeStats

type AppOnlineStats = services.AppOnlineStats

// GetRealtimeStats 获取实时统计（轻量级，用于频繁刷新）
func GetRealtimeStats(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}

	stats, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetRealtimeStats(userID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载实时统计失败"})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// ServerLoadResponse 服务器负载响应
type ServerLoadResponse struct {
	Level           string `json:"level"`             // 负载级别: low, medium, high, critical
	ActiveRequests  int64  `json:"active_requests"`   // 当前活跃请求数
	OnlineSessions  int64  `json:"online_sessions"`   // 在线会话总数
	AvgRPS          int64  `json:"avg_rps"`           // 平均每秒请求数
	AvgResponseTime int64  `json:"avg_response_time"` // 平均响应时间(ms)
	MemoryUsageMB   int64  `json:"memory_usage_mb"`   // 内存使用(MB)
	HeartbeatConfig struct {
		MinInterval   int     `json:"min_interval"`   // 最小心跳间隔
		MaxInterval   int     `json:"max_interval"`   // 最大心跳间隔
		MediumRatio   float64 `json:"medium_ratio"`   // 中负载倍率
		HighRatio     float64 `json:"high_ratio"`     // 高负载倍率
		CriticalRatio float64 `json:"critical_ratio"` // 危险负载倍率
	} `json:"heartbeat_config"`
}

// GetServerLoad 获取服务器负载状态
func GetServerLoad(c *gin.Context) {
	_, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}

	// 获取负载统计
	stats := core.GetLoadMonitor().GetStats()

	response := ServerLoadResponse{
		Level:           stats.Level.String(),
		ActiveRequests:  stats.ActiveRequests,
		OnlineSessions:  stats.OnlineSessions,
		AvgRPS:          stats.AvgRPS,
		AvgResponseTime: stats.AvgResponseTime,
		MemoryUsageMB:   stats.MemoryUsageMB,
	}

	// 心跳配置
	hbConfig := core.DefaultHeartbeatConfig()
	response.HeartbeatConfig.MinInterval = hbConfig.MinInterval
	response.HeartbeatConfig.MaxInterval = hbConfig.MaxInterval
	response.HeartbeatConfig.MediumRatio = hbConfig.MediumRatio
	response.HeartbeatConfig.HighRatio = hbConfig.HighRatio
	response.HeartbeatConfig.CriticalRatio = hbConfig.CriticalRatio

	c.JSON(http.StatusOK, response)
}

// GetStatsTrends 获取请求趋势数据
func GetStatsTrends(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}

	appIDsParam := c.Query("app_ids")
	period := c.DefaultQuery("period", "24h")

	var appIDs []string
	if appIDsParam != "" {
		appIDs = splitAppIDs(appIDsParam)
	}

	// 只允许查询自己拥有的应用
	appIDs, err = filterOwnedAppIDs(c, userID, appIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取趋势数据失败"})
		return
	}

	trends, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetTrends(appIDs, period, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "趋势数据查询失败"})
		return
	}
	c.JSON(http.StatusOK, trends)
}

// GetAgentStatsTrends 获取代理商请求趋势数据
func GetAgentStatsTrends(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appIDsParam := c.Query("app_ids")
	period := c.DefaultQuery("period", "24h")

	var requestedAppIDs []string
	if appIDsParam != "" {
		requestedAppIDs = splitAppIDs(appIDsParam)
	}

	// 获取代理商授权的应用
	allowedApps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载趋势数据失败"})
		return
	}

	allowedSet := make(map[string]bool, len(allowedApps))
	for _, app := range allowedApps {
		allowedSet[app.AppID] = true
	}

	// 过滤为授权范围内的应用
	var appIDs []string
	if len(requestedAppIDs) == 0 {
		for _, app := range allowedApps {
			appIDs = append(appIDs, app.AppID)
		}
	} else {
		for _, id := range requestedAppIDs {
			if allowedSet[id] {
				appIDs = append(appIDs, id)
			}
		}
	}

	trends, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetTrends(appIDs, period, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "趋势数据查询失败"})
		return
	}
	c.JSON(http.StatusOK, trends)
}

func splitAppIDs(s string) []string {
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func filterOwnedAppIDs(c *gin.Context, userID string, requestedIDs []string) ([]string, error) {
	db := serviceProvider().Dashboard().WithContext(c.Request.Context()).DB()
	var ownedAppIDs []string
	if err := db.Model(&models.App{}).Where("user_id = ?", userID).Pluck("app_id", &ownedAppIDs).Error; err != nil {
		return nil, err
	}

	if len(requestedIDs) == 0 {
		return ownedAppIDs, nil
	}

	ownedSet := make(map[string]bool, len(ownedAppIDs))
	for _, id := range ownedAppIDs {
		ownedSet[id] = true
	}

	filtered := make([]string, 0, len(requestedIDs))
	for _, id := range requestedIDs {
		if ownedSet[id] {
			filtered = append(filtered, id)
		}
	}
	return filtered, nil
}

// GetRegionDistribution 获取地区分布
func GetRegionDistribution(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}

	appIDsParam := c.Query("app_ids")
	period := c.DefaultQuery("period", "24h")
	scope := c.DefaultQuery("scope", "domestic")
	province := c.Query("province")

	var appIDs []string
	if appIDsParam != "" {
		appIDs = splitAppIDs(appIDsParam)
	}
	appIDs, err = filterOwnedAppIDs(c, userID, appIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": dashboardRegionStatsLoadError})
		return
	}

	result, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetRegionDistribution(appIDs, period, scope, time.Now(), province)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": dashboardRegionStatsLoadError})
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetAgentRegionDistribution 获取代理商地区分布
func GetAgentRegionDistribution(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appIDsParam := c.Query("app_ids")
	period := c.DefaultQuery("period", "24h")
	scope := c.DefaultQuery("scope", "domestic")
	province := c.Query("province")

	appIDs, err := filterAgentAppIDs(agent, appIDsParam)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": dashboardRegionStatsLoadError})
		return
	}

	result, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetRegionDistribution(appIDs, period, scope, time.Now(), province)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": dashboardRegionStatsLoadError})
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetUserStats 获取用户统计
func GetUserStats(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}

	appIDsParam := c.Query("app_ids")
	period := c.DefaultQuery("period", "24h")

	var appIDs []string
	if appIDsParam != "" {
		appIDs = splitAppIDs(appIDsParam)
	}
	appIDs, err = filterOwnedAppIDs(c, userID, appIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": dashboardUserStatsLoadError})
		return
	}

	result, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetUserStats(appIDs, period, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": dashboardUserStatsLoadError})
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetAgentUserStats 获取代理商用户统计
func GetAgentUserStats(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appIDsParam := c.Query("app_ids")
	period := c.DefaultQuery("period", "24h")

	appIDs, err := filterAgentAppIDs(agent, appIDsParam)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": dashboardUserStatsLoadError})
		return
	}

	result, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetUserStats(appIDs, period, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": dashboardUserStatsLoadError})
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetFinanceStats 获取财务统计
func GetFinanceStats(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}

	appIDsParam := c.Query("app_ids")
	period := c.DefaultQuery("period", "24h")

	var appIDs []string
	if appIDsParam != "" {
		appIDs = splitAppIDs(appIDsParam)
	}
	appIDs, err = filterOwnedAppIDs(c, userID, appIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载财务统计失败"})
		return
	}

	result, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetFinanceStats(appIDs, period, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载财务统计失败"})
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetFinanceTrends 获取财务趋势数据
func GetFinanceTrends(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}

	appIDsParam := c.Query("app_ids")
	period := c.DefaultQuery("period", "24h")

	var appIDs []string
	if appIDsParam != "" {
		appIDs = splitAppIDs(appIDsParam)
	}
	appIDs, err = filterOwnedAppIDs(c, userID, appIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载财务趋势失败"})
		return
	}

	result, err := serviceProvider().Dashboard().WithContext(c.Request.Context()).GetFinanceTrends(appIDs, period, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "财务趋势查询失败"})
		return
	}
	c.JSON(http.StatusOK, result)
}

// filterAgentAppIDs 过滤代理商授权的应用ID
func filterAgentAppIDs(agent *models.Agent, appIDsParam string) ([]string, error) {
	allowedApps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		return nil, err
	}

	allowedSet := make(map[string]bool, len(allowedApps))
	for _, app := range allowedApps {
		allowedSet[app.AppID] = true
	}

	if appIDsParam == "" {
		appIDs := make([]string, 0, len(allowedApps))
		for _, app := range allowedApps {
			appIDs = append(appIDs, app.AppID)
		}
		return appIDs, nil
	}

	requestedAppIDs := splitAppIDs(appIDsParam)
	appIDs := make([]string, 0, len(requestedAppIDs))
	for _, id := range requestedAppIDs {
		if allowedSet[id] {
			appIDs = append(appIDs, id)
		}
	}
	return appIDs, nil
}
