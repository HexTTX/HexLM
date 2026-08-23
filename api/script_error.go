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
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

type ScriptErrorLogListResponse struct {
	Total int64                        `json:"total"`
	Items []services.ScriptErrorLogDTO `json:"items"`
}

type reportScriptErrorRequest struct {
	Level         string `json:"level"`
	Module        string `json:"module"`
	ErrorCode     string `json:"error_code"`
	Message       string `json:"message"`
	Stack         string `json:"stack"`
	FileName      string `json:"file_name"`
	LineNo        int    `json:"line_no"`
	ColumnNo      int    `json:"column_no"`
	ExtraData     string `json:"extra_data"`
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

// ClientReportScriptError 客户端脚本错误上报
func ClientReportScriptError(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 200*time.Millisecond, 20)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req reportScriptErrorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		kit.ParamError(c)
		return
	}

	level := normalizeScriptErrorLevel(req.Level)
	module := strings.TrimSpace(req.Module)
	if len(module) > 50 {
		module = module[:50]
	}

	log, err := serviceProvider().ScriptError().CreateLog(services.ScriptErrorLogInput{
		AppID:         app.AppID,
		UserID:        app.UserID,
		SessionToken:  strings.TrimSpace(c.GetHeader("X-Session-Token")),
		DeviceID:      strings.TrimSpace(req.DeviceID),
		DeviceInfo:    strings.TrimSpace(req.DeviceInfo),
		ClientVersion: strings.TrimSpace(req.ClientVersion),
		IP:            c.ClientIP(),
		UserAgent:     c.Request.UserAgent(),
		Level:         level,
		Module:        module,
		ErrorCode:     strings.TrimSpace(req.ErrorCode),
		Message:       req.Message,
		Stack:         strings.TrimSpace(req.Stack),
		FileName:      strings.TrimSpace(req.FileName),
		LineNo:        req.LineNo,
		ColumnNo:      req.ColumnNo,
		ExtraData:     strings.TrimSpace(req.ExtraData),
	})
	if err != nil {
		if errors.Is(err, services.ErrScriptErrorInvalidCoordinates) {
			kit.ParamError(c)
			return
		}
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "上报成功",
		"data": gin.H{
			"id": log.ID,
		},
	})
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

func normalizeScriptErrorLevel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug", "info", "warn", "error", "fatal":
		return strings.ToLower(strings.TrimSpace(level))
	default:
		return "error"
	}
}
