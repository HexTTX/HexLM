/******************************************************************************
 *  File: api/logs.go
 *  Description: HTTP API handlers for logs, providing OperationLogListResponse and related types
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// ========== 操作日志 ==========

// OperationLogListResponse 操作日志列表响应
type OperationLogListResponse struct {
	Total int64                      `json:"total"`
	Items []services.OperationLogDTO `json:"items"`
}

// GetOperationLogs 获取操作日志
func GetOperationLogs(c *gin.Context) {
	appID := c.Query("app_id")
	scope := c.Query("scope")
	module := c.Query("module")
	action := c.Query("action")
	actionGroup := c.Query("action_group")
	level := c.Query("level")
	keyword := c.Query("keyword")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// One organization's entries: it must sit on a line the caller owns.
	organizationID := c.Query("organization_id")
	if organizationID != "" {
		if _, ok := ownedOrganizationByID(c, organizationID); !ok {
			return
		}
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().LogManagement().ListOperationLogs(userID, services.OperationLogFilters{
		AppID:          appID,
		Scope:          scope,
		Module:         module,
		Action:         action,
		ActionGroup:    actionGroup,
		Level:          level,
		Keyword:        keyword,
		StartDate:      startDate,
		EndDate:        endDate,
		OrganizationID: organizationID,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, OperationLogListResponse{Total: result.Total, Items: result.Items})
}

// ========== 激活日志 ==========

// ========== 余额变动记录 ==========

type AgentLedgerListResponse struct {
	Total int64               `json:"total"`
	Items []models.BalanceLog `json:"items"`
}

// GetAgentLedger 获取代理商余额流水。
func GetAgentLedger(c *gin.Context) {
	appID := c.Query("app_id")
	agentID := c.Query("agent_id")
	logType := c.Query("type")
	keyword := c.Query("keyword")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().LogManagement().ListAgentLedger(userID, services.AgentLedgerFilters{
		AppID:     appID,
		AgentID:   agentID,
		Type:      logType,
		Keyword:   keyword,
		StartDate: startDate,
		EndDate:   endDate,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, AgentLedgerListResponse{Total: result.Total, Items: result.Items})
}

// ========== 解绑记录 ==========

// ========== 补偿记录 ==========

// ========== 销售流水 ==========

// SalesRecordListResponse 销售流水列表响应
type SalesRecordListResponse struct {
	Total int64                `json:"total"`
	Items []models.SalesRecord `json:"items"`
}

// GetSalesRecords 获取销售流水
func GetSalesRecords(c *gin.Context) {
	appID := c.Query("app_id")
	orderType := c.Query("order_type")
	paymentMethod := c.Query("payment_method")
	keyword := c.Query("keyword")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().LogManagement().ListSalesRecords(userID, services.SalesRecordFilters{
		AppID:         appID,
		OrderType:     orderType,
		PaymentMethod: paymentMethod,
		Keyword:       keyword,
		StartDate:     startDate,
		EndDate:       endDate,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, SalesRecordListResponse{Total: result.Total, Items: result.Items})
}

// GetSalesStats 获取销售统计
func GetSalesStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().LogManagement().GetSalesStats(userID, appID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total_count":      stats.TotalCount,
		"total_amount":     stats.TotalAmount,
		"total_profit":     stats.TotalProfit,
		"total_commission": stats.TotalCommission,
		"today_count":      stats.TodayCount,
		"today_amount":     stats.TodayAmount,
	})
}
