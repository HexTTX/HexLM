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
