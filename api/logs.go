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
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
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

// CompensationListResponse 补偿记录列表响应
type CompensationListResponse struct {
	Total int64                       `json:"total"`
	Items []models.CompensationRecord `json:"items"`
}

// GetCompensationRecords 获取补偿记录
func GetCompensationRecords(c *gin.Context) {
	appID := c.Query("app_id")
	keyword := c.Query("keyword")
	status := c.Query("status")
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
	result, err := serviceProvider().LogManagement().ListCompensationRecords(userID, services.CompensationFilters{
		AppID:     appID,
		Keyword:   keyword,
		Status:    status,
		StartDate: startDate,
		EndDate:   endDate,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, CompensationListResponse{Total: result.Total, Items: result.Items})
}

// GetCompensationStats 获取补偿记录统计
func GetCompensationStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().LogManagement().GetCompensationStats(userID, appID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":        stats.Total,
		"pending":      stats.Pending,
		"approved":     stats.Approved,
		"rejected":     stats.Rejected,
		"total_time":   stats.TotalTime,
		"total_points": stats.TotalPoints,
		"today_count":  stats.TodayCount,
		"user_count":   stats.UserCount,
	})
}

// ApproveCompensation 批准补偿申请
func ApproveCompensation(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	logService := serviceProvider().LogManagement()
	record, err := logService.GetCompensationForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}

	if record.Status != models.CompensationStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": unbindRequestProcessedMessage})
		return
	}

	adminName, err := logService.FindAdminName(userID)
	if err != nil || strings.TrimSpace(adminName) == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": adminLookupFailedMessage})
		return
	}

	now := time.Now()
	if err := logService.ApproveCompensation(record, userID, adminName, now); err != nil {
		if errors.Is(err, services.ErrLogManagementCompensationInvalid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "补偿类型或数值无效"})
		} else if errors.Is(err, services.ErrLogManagementLicenseUserNotFound) {
			kit.Logger.Error("补偿批准失败：用户不存在或不属于该应用",
				zap.String("record_id", record.RecordID),
				zap.String("license_user_id", record.LicenseUserID),
				zap.String("app_id", record.AppID),
				zap.String("operator_id", userID),
				zap.String("ip", c.ClientIP()))
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户不存在或不属于该应用，无法执行补偿"})
		} else {
			kit.Logger.Error("补偿批准失败：查询用户出错",
				zap.String("record_id", record.RecordID),
				zap.String("license_user_id", record.LicenseUserID),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "批准补偿失败"})
		}
		return
	}

	kit.Logger.Info("补偿申请批准成功",
		zap.String("record_id", record.RecordID),
		zap.String("license_user_id", record.LicenseUserID),
		zap.String("operator_name", adminName),
		zap.String("app_id", record.AppID),
		zap.Int("time_value", record.TimeValue),
		zap.Int("points_value", record.PointsValue),
		zap.String("operator_id", userID),
		zap.String("ip", c.ClientIP()))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    record.AppID,
		Module:   "compensation",
		Action:   "approve",
		TargetID: record.RecordID,
		Detail:   "批准补偿: " + record.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已批准"})
}

// RejectCompensation 拒绝补偿申请
func RejectCompensation(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	logService := serviceProvider().LogManagement()
	record, err := logService.GetCompensationForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}

	if record.Status != models.CompensationStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "该申请已处理"})
		return
	}

	adminName, err := logService.FindAdminName(userID)
	if err != nil || strings.TrimSpace(adminName) == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": adminLookupFailedMessage})
		return
	}

	now := time.Now()
	if err := logService.RejectCompensation(record, userID, adminName, now); err != nil {
		if strings.Contains(err.Error(), "no longer pending") {
			c.JSON(http.StatusBadRequest, gin.H{"error": unbindRequestProcessedMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新补偿状态失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    record.AppID,
		Module:   "compensation",
		Action:   "reject",
		TargetID: record.RecordID,
		Detail:   "拒绝补偿: " + record.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已拒绝"})
}

// CreateCompensation 创建补偿
func CreateCompensation(c *gin.Context) {
	var req struct {
		AppID         string `json:"app_id" binding:"required"`
		LicenseUserID string `json:"license_user_id" binding:"required"`
		Type          string `json:"type"`
		TimeValue     int    `json:"time_value"`
		PointsValue   int    `json:"points_value"`
		Reason        string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	userID, _ := getUserID(c)

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	logService := serviceProvider().LogManagement()
	licenseUser, err := logService.FindLicenseUserForApp(req.LicenseUserID, req.AppID)
	if err != nil {
		if errors.Is(err, services.ErrLogManagementLicenseUserNotFound) {
			kit.Logger.Warn("补偿申请失败：用户不存在或不属于该应用",
				zap.String("license_user_id", req.LicenseUserID),
				zap.String("app_id", req.AppID),
				zap.String("admin_id", userID),
				zap.String("ip", c.ClientIP()))
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在或不属于该应用"})
		} else {
			kit.Logger.Error("查询用户失败",
				zap.String("license_user_id", req.LicenseUserID),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "查询用户失败"})
		}
		return
	}

	adminName, err := logService.FindAdminName(userID)
	if err != nil || strings.TrimSpace(adminName) == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": adminLookupFailedMessage})
		return
	}

	compensationType := req.Type
	if compensationType == "" {
		compensationType = "time"
	}

	// 创建补偿记录
	record := models.CompensationRecord{
		UserID:        userID,
		AppID:         req.AppID,
		LicenseUserID: req.LicenseUserID,
		Username:      licenseUser.Username,
		Type:          compensationType,
		TimeValue:     req.TimeValue,
		PointsValue:   req.PointsValue,
		Reason:        req.Reason,
		OperatorID:    userID,
		OperatorName:  adminName,
	}
	if err := logService.CreateCompensationRecord(&record); err != nil {
		if errors.Is(err, services.ErrLogManagementCompensationInvalid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "补偿类型或数值无效"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建补偿记录失败"})
		}
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    record.AppID,
		Module:   "compensation",
		Action:   "create",
		TargetID: record.RecordID,
		Detail:   "创建补偿: " + record.Username,
	})

	c.JSON(http.StatusOK, record)
}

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
