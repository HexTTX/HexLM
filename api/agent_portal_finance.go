/******************************************************************************
 *  File: api/agent_portal_finance.go
 *  Description: HTTP API handlers for agent, exposing GetAgentSalesStats, GetAgentSalesRecords, GetAgentBalanceStats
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
	"strconv"
	"strings"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const agentPortalSalesLoadError = "加载销售记录失败"

func GetAgentSalesStats(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))

	allowedApps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载销售统计失败"})
		return
	}

	allowedAppIDs := make([]string, 0, len(allowedApps))
	for _, app := range allowedApps {
		allowedAppIDs = append(allowedAppIDs, app.AppID)
	}

	if appID != "" {
		if _, ok, authErr := getAuthorizedAgentApp(agent, appID); authErr != nil {
			kit.Logger.Error("校验代理授权应用失败", zap.String("agent_id", agent.AgentID), zap.Error(authErr))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "加载销售统计失败"})
			return
		} else if !ok {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
			return
		}
		allowedAppIDs = []string{appID}
	}

	if len(allowedAppIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"total_sales":      0,
			"total_orders":     0,
			"completed_orders": 0,
			"pending_orders":   0,
		})
		return
	}

	stats, err := serviceProvider().AgentPortalFinance().GetSalesStats(agent.UserID, agent.AgentID, allowedAppIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询销售统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total_sales":      stats.TotalSales,
		"total_orders":     stats.TotalOrders,
		"completed_orders": stats.CompletedOrders,
		"pending_orders":   stats.PendingOrders,
	})
}

// GetAgentSalesRecords 获取代理销售记录
func GetAgentSalesRecords(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.TrimSpace(c.Query("status"))
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	allowedApps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalSalesLoadError})
		return
	}

	allowedAppIDs := make([]string, 0, len(allowedApps))
	for _, app := range allowedApps {
		allowedAppIDs = append(allowedAppIDs, app.AppID)
	}

	if appID != "" {
		if _, ok, authErr := getAuthorizedAgentApp(agent, appID); authErr != nil {
			kit.Logger.Error("校验代理授权应用失败", zap.String("agent_id", agent.AgentID), zap.Error(authErr))
			c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalSalesLoadError})
			return
		} else if !ok {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
			return
		}
		allowedAppIDs = []string{appID}
	}

	if len(allowedAppIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{"total": 0, "items": []interface{}{}})
		return
	}

	start, end, dateErr := parseAPIQueryDateRange(startDate, endDate)
	if dateErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": dateErr.Error()})
		return
	}

	result, err := serviceProvider().AgentPortalFinance().ListSalesRecords(agent.UserID, agent.AgentID, allowedAppIDs, services.AgentPortalSalesFilters{
		Keyword:   keyword,
		Status:    status,
		StartDate: start,
		EndDate:   end,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalSalesLoadError})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total": result.Total,
		"items": result.Items,
	})
}

// GetAgentBalanceStats 获取代理余额统计
func GetAgentBalanceStats(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	allowedApps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询余额统计失败"})
		return
	}
	allowedAppIDs := make([]string, 0, len(allowedApps))
	for _, app := range allowedApps {
		allowedAppIDs = append(allowedAppIDs, app.AppID)
	}
	stats, err := serviceProvider().AgentPortalFinance().GetBalanceStatsForApps(agent.UserID, agent.AgentID, allowedAppIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询余额统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"balance":       stats.Balance,
		"total_income":  stats.TotalIncome,
		"total_expense": stats.TotalExpense,
	})
}

// GetAgentBalanceRecords 获取代理余额变动记录
func GetAgentBalanceRecords(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	// 简化处理：从供货订单生成余额变动记录
	// 后续可添加专门的余额明细表
	keyword := strings.TrimSpace(c.Query("keyword"))
	recordType := strings.TrimSpace(c.Query("type"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// 当前仅支持支出记录
	if recordType != "" && recordType != "all" && recordType != "expense" {
		c.JSON(http.StatusOK, gin.H{
			"total": 0,
			"items": []gin.H{},
		})
		return
	}
	allowedApps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载余额记录失败"})
		return
	}
	allowedAppIDs := make([]string, 0, len(allowedApps))
	for _, app := range allowedApps {
		allowedAppIDs = append(allowedAppIDs, app.AppID)
	}

	result, err := serviceProvider().AgentPortalFinance().ListBalanceRecordsForApps(agent.UserID, agent.AgentID, allowedAppIDs, agent.Balance, services.AgentPortalBalanceFilters{
		Keyword: keyword,
		Type:    recordType,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载余额记录失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total": result.Total,
		"items": result.Items,
	})
}
