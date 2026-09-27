/******************************************************************************
 *  File: api/script_error.go
 *  Description: HTTP API handlers for script error, providing ScriptErrorLogListResponse and related types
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

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

type ScriptErrorLogListResponse struct {
	Total int64                        `json:"total"`
	Items []services.ScriptErrorLogDTO `json:"items"`
}

// GetScriptErrorLogs 获取客户端脚本错误日志
func GetScriptErrorLogs(c *gin.Context) {
	appID := c.Query("app_id")
	level := c.Query("level")
	module := c.Query("module")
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

	parsedStartDate, parsedEndDate, dateErr := parseAPIQueryDateRange(startDate, endDate)
	if dateErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": dateErr.Error()})
		return
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().ScriptError().ListLogs(userID, services.ScriptErrorLogFilters{
		AppID:     appID,
		Level:     level,
		Module:    module,
		Keyword:   keyword,
		StartDate: parsedStartDate,
		EndDate:   parsedEndDate,
	}, page, pageSize)
	if err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, ScriptErrorLogListResponse{Total: result.Total, Items: result.Items})
}

// GetScriptErrorLogStats 获取客户端脚本错误日志统计
func GetScriptErrorLogStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().ScriptError().GetStats(userID, appID, time.Now())
	if err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":          stats.Total,
		"error_count":    stats.ErrorCount,
		"fatal_count":    stats.FatalCount,
		"warn_count":     stats.WarnCount,
		"today_count":    stats.TodayCount,
		"affected_users": stats.AffectedUsers,
	})
}
