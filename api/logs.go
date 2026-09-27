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
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

const (
	unbindRequestProcessedMessage = "该申请已处理"
	adminLookupFailedMessage      = "查询操作人失败"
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

	userID, _ := getUserID(c)
	result, err := serviceProvider().LogManagement().ListOperationLogs(userID, services.OperationLogFilters{
		AppID:       appID,
		Scope:       scope,
		Module:      module,
		Action:      action,
		ActionGroup: actionGroup,
		Level:       level,
		Keyword:     keyword,
		StartDate:   startDate,
		EndDate:     endDate,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, OperationLogListResponse{Total: result.Total, Items: result.Items})
}

// ========== 激活日志 ==========

// ActivationLogListResponse 激活日志列表响应
type ActivationLogListResponse struct {
	Total int64                       `json:"total"`
	Items []services.ActivationLogDTO `json:"items"`
}

// GetActivationLogs 获取激活日志
func GetActivationLogs(c *gin.Context) {
	appID := c.Query("app_id")
	cardType := c.Query("card_type")
	source := c.Query("source")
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
	result, err := serviceProvider().LogManagement().ListActivationLogs(userID, services.ActivationLogFilters{
		AppID:     appID,
		CardType:  cardType,
		Source:    source,
		Keyword:   keyword,
		StartDate: startDate,
		EndDate:   endDate,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, ActivationLogListResponse{Total: result.Total, Items: result.Items})
}

// GetActivationLogStats 获取激活日志统计
func GetActivationLogStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().LogManagement().GetActivationLogStats(userID, appID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":        stats.Total,
		"total_time":   stats.TotalTime,
		"total_points": stats.TotalPoints,
		"today_count":  stats.TodayCount,
	})
}

// ========== 余额变动记录 ==========

// BalanceLogListResponse 余额变动列表响应
type BalanceLogListResponse struct {
	Total int64               `json:"total"`
	Items []models.BalanceLog `json:"items"`
}

type AgentLedgerListResponse struct {
	Total int64               `json:"total"`
	Items []models.BalanceLog `json:"items"`
}

// GetBalanceLogs 获取余额变动记录
func GetBalanceLogs(c *gin.Context) {
	appID := c.Query("app_id")
	licenseUserID := c.Query("license_user_id")
	logType := c.Query("type")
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
	result, err := serviceProvider().LogManagement().ListBalanceLogs(userID, services.BalanceLogFilters{
		AppID:         appID,
		LicenseUserID: licenseUserID,
		Type:          logType,
		Keyword:       c.Query("keyword"),
		StartDate:     startDate,
		EndDate:       endDate,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, BalanceLogListResponse{Total: result.Total, Items: result.Items})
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

// GetBalanceLogStats 获取余额变动统计
func GetBalanceLogStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().LogManagement().GetBalanceLogStats(userID, appID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":            stats.Total,
		"total_time_in":    stats.TotalTimeIn,
		"total_time_out":   stats.TotalTimeOut,
		"total_points_in":  stats.TotalPointsIn,
		"total_points_out": stats.TotalPointsOut,
		"today_count":      stats.TodayCount,
	})
}

// ========== 解绑记录 ==========

// UnbindLogListResponse 解绑记录列表响应
type UnbindLogListResponse struct {
	Total int64              `json:"total"`
	Items []models.UnbindLog `json:"items"`
}

// GetUnbindLogs 获取解绑记录
func GetUnbindLogs(c *gin.Context) {
	appID := c.Query("app_id")
	keyword := c.Query("keyword")
	method := c.Query("method")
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
	result, err := serviceProvider().LogManagement().ListUnbindLogs(userID, services.UnbindLogFilters{
		AppID:     appID,
		Keyword:   keyword,
		Method:    method,
		StartDate: startDate,
		EndDate:   endDate,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, UnbindLogListResponse{Total: result.Total, Items: result.Items})
}

// GetUnbindLogStats 获取解绑记录统计
func GetUnbindLogStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().LogManagement().GetUnbindLogStats(userID, appID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":        stats.Total,
		"admin_count":  stats.AdminCount,
		"user_count":   stats.UserCount,
		"system_count": stats.SystemCount,
		"today_count":  stats.TodayCount,
	})
}

// ApproveUnbindLog 批准换机申请
func ApproveUnbindLog(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	logService := serviceProvider().LogManagement()
	item, err := logService.GetUnbindLogForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}

	if item.Status != models.UnbindLogStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": unbindRequestProcessedMessage})
		return
	}

	adminName, err := logService.FindAdminName(userID)
	if err != nil || strings.TrimSpace(adminName) == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": adminLookupFailedMessage})
		return
	}

	now := time.Now()
	if err := logService.ApproveUnbindLog(item, adminName, now); err != nil {
		if errors.Is(err, services.ErrLogManagementUnbindStateConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "该申请已被其他请求处理，请刷新后重试"})
			return
		}
		if errors.Is(err, services.ErrLogManagementLicenseUserNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "授权用户不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "批准换机申请失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "unbind_log",
		Action:   "approve",
		TargetID: item.UnbindLogID,
		Detail:   "批准换机申请: " + item.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已批准"})
}

// RejectUnbindLog 拒绝换机申请
func RejectUnbindLog(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	logService := serviceProvider().LogManagement()
	item, err := logService.GetUnbindLogForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}

	if item.Status != models.UnbindLogStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": unbindRequestProcessedMessage})
		return
	}

	adminName, err := logService.FindAdminName(userID)
	if err != nil || strings.TrimSpace(adminName) == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": adminLookupFailedMessage})
		return
	}

	now := time.Now()
	if err := logService.RejectUnbindLog(item, adminName, now); err != nil {
		if errors.Is(err, services.ErrLogManagementUnbindStateConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "该申请已被其他请求处理，请刷新后重试"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "拒绝换机申请失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "unbind_log",
		Action:   "reject",
		TargetID: item.UnbindLogID,
		Detail:   "拒绝换机申请: " + item.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已拒绝"})
}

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
