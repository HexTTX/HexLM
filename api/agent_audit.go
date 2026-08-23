/******************************************************************************
 *  File: api/agent_audit.go
 *  Description: HTTP API handlers for agent / audit, providing AgentAuditListResponse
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
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
)

// AgentAuditListResponse 审计记录列表响应
type AgentAuditListResponse struct {
	Total int64                     `json:"total"`
	Items []models.AgentAuditRecord `json:"items"`
}

// GetAgentAuditRecords 获取审计记录列表
func GetAgentAuditRecords(c *gin.Context) {
	appID := c.Query("app_id")
	agentID := c.Query("agent_id")
	status := c.Query("status")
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

	var parsedStartDate *time.Time
	if startDate != "" {
		if t, err := time.Parse("2006-01-02", startDate); err == nil {
			parsedStartDate = &t
		}
	}
	var parsedEndDate *time.Time
	if endDate != "" {
		if t, err := time.Parse("2006-01-02", endDate); err == nil {
			t = t.Add(24*time.Hour - time.Second)
			parsedEndDate = &t
		}
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().AgentAudit().ListRecords(userID, services.AgentAuditFilters{
		AppID:     appID,
		AgentID:   agentID,
		Status:    status,
		Keyword:   keyword,
		StartDate: parsedStartDate,
		EndDate:   parsedEndDate,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询审计记录失败"})
		return
	}

	c.JSON(http.StatusOK, AgentAuditListResponse{
		Total: result.Total,
		Items: result.Items,
	})
}

// GetAgentAuditStats 获取审计记录统计
func GetAgentAuditStats(c *gin.Context) {
	appID := c.Query("app_id")
	agentID := c.Query("agent_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().AgentAudit().GetStats(userID, services.AgentAuditExportFilters{
		AppID:   appID,
		AgentID: agentID,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询审计统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":   stats.Total,
		"unused":  stats.Unused,
		"used":    stats.Used,
		"expired": stats.Expired,
	})
}

// GetAgentAuditRecord 获取单个审计记录
func GetAgentAuditRecord(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	record, err := serviceProvider().AgentAudit().GetRecord(userID, id)
	if errors.Is(err, services.ErrAgentAuditRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询审计记录失败"})
		return
	}

	c.JSON(http.StatusOK, record)
}

// SyncAuditRecordStatus 同步审计记录状态（从卡密状态同步）
func SyncAuditRecordStatus(c *gin.Context) {
	userID, _ := getUserID(c)

	updatedCount, err := serviceProvider().AgentAudit().SyncStatuses(userID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "同步审计记录状态失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "同步完成",
		"updated": updatedCount,
	})
}

// ExportAgentAuditRecords 导出审计记录
func ExportAgentAuditRecords(c *gin.Context) {
	appID := c.Query("app_id")
	agentID := c.Query("agent_id")
	status := c.Query("status")
	userID, _ := getUserID(c)

	auditService := serviceProvider().AgentAudit()
	result, err := auditService.ExportRecords(userID, services.AgentAuditExportFilters{
		AppID:   appID,
		AgentID: agentID,
		Status:  status,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "导出审计记录失败"})
		return
	}

	// 记录敏感操作日志
	detail := fmt.Sprintf("导出代理审计记录 %d 条，截断: %t", len(result.Records), result.Truncated)
	if appID != "" {
		detail += fmt.Sprintf(", 应用: %s", appID)
	}
	if agentID != "" {
		detail += fmt.Sprintf(", 代理: %s", agentID)
	}
	if err := auditService.CreateExportLog(services.AgentAuditExportLogInput{
		AppID:     appID,
		UserID:    userID,
		Detail:    detail,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
	}); err != nil {
		kit.Logger.Warn("记录代理审计导出日志失败",
			zap.String("user_id", userID),
			zap.String("app_id", appID),
			zap.Error(err))
	}

	kit.Logger.Info("导出代理审计记录",
		zap.String("user_id", userID),
		zap.String("app_id", appID),
		zap.Int("count", len(result.Records)),
		zap.Bool("truncated", result.Truncated),
		zap.String("ip", c.ClientIP()))

	// 返回简化数据
	type ExportRecord struct {
		CardCode    string `json:"card_code"`
		AgentName   string `json:"agent_name"`
		ProductName string `json:"product_name"`
		FetchTime   string `json:"fetch_time"`
		Status      string `json:"status"`
		UseUser     string `json:"use_user"`
	}

	exports := make([]ExportRecord, len(result.Records))
	for i, r := range result.Records {
		exports[i] = ExportRecord{
			CardCode:    kit.MaskCardCredential(r.CardCode),
			AgentName:   r.AgentName,
			ProductName: r.ProductName,
			FetchTime:   r.FetchTime.Format("2006-01-02 15:04:05"),
			Status:      r.Status,
			UseUser:     r.UseUser,
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"count":     len(exports),
		"limit":     services.AgentAuditExportLimit,
		"truncated": result.Truncated,
		"records":   exports,
	})
}
