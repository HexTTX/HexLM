/******************************************************************************
 *  File: api/agent_portal_audit.go
 *  Description: HTTP API handlers for agent / audit, exposing GetAgentAuditRecordsPortal, GetAgentAuditStatsPortal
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const agentPortalAuditLoadError = "加载审计记录失败，请稍后再试"

func GetAgentAuditRecordsPortal(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))
	status := strings.TrimSpace(c.Query("status"))
	keyword := strings.TrimSpace(c.Query("keyword"))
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
		kit.Logger.Error("获取代理授权应用失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalAuditLoadError})
		return
	}

	allowedAppIDs := make([]string, 0, len(allowedApps))
	for _, app := range allowedApps {
		allowedAppIDs = append(allowedAppIDs, app.AppID)
	}

	if appID != "" {
		_, ok, authErr := getAuthorizedAgentApp(agent, appID)
		if authErr != nil {
			kit.Logger.Error("校验代理授权应用失败",
				zap.String("agent_id", agent.AgentID),
				zap.Error(authErr))
			c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalAuditLoadError})
			return
		}
		if !ok {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
			return
		}
		allowedAppIDs = []string{appID}
	}

	if len(allowedAppIDs) == 0 {
		c.JSON(http.StatusOK, AgentAuditListResponse{Total: 0, Items: []models.AgentAuditRecord{}})
		return
	}

	if keyword != "" {
		keyword = kit.SanitizeSearchKeyword(keyword)
	}

	result, err := serviceProvider().AgentPortalAudit().ListRecords(agent.UserID, agent.AgentID, allowedAppIDs, services.AgentPortalAuditFilters{
		Status:  status,
		Keyword: keyword,
	}, page, pageSize)
	if err != nil {
		kit.Logger.Error("获取代理审计记录失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalAuditLoadError})
		return
	}

	c.JSON(http.StatusOK, AgentAuditListResponse{Total: result.Total, Items: result.Items})
}

func GetAgentAuditStatsPortal(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))

	allowedApps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		kit.Logger.Error("获取代理授权应用失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载审计统计失败，请稍后再试"})
		return
	}

	allowedAppIDs := make([]string, 0, len(allowedApps))
	for _, app := range allowedApps {
		allowedAppIDs = append(allowedAppIDs, app.AppID)
	}

	if appID != "" {
		_, ok, authErr := getAuthorizedAgentApp(agent, appID)
		if authErr != nil {
			kit.Logger.Error("校验代理授权应用失败",
				zap.String("agent_id", agent.AgentID),
				zap.Error(authErr))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "加载审计统计失败，请稍后再试"})
			return
		}
		if !ok {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
			return
		}
		allowedAppIDs = []string{appID}
	}

	if len(allowedAppIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"total":    0,
			"unused":   0,
			"used":     0,
			"expired":  0,
			"use_rate": 0,
		})
		return
	}

	stats, err := serviceProvider().AgentPortalAudit().GetStats(agent.UserID, agent.AgentID, allowedAppIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询审计统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    stats.Total,
		"unused":   stats.Unused,
		"used":     stats.Used,
		"expired":  stats.Expired,
		"use_rate": stats.UseRate,
	})
}
