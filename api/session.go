/******************************************************************************
 *  File: api/session.go
 *  Description: HTTP API handlers for session, providing SessionListResponse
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
	"gorm.io/gorm"
	"hexlm/internal/services"
)

// SessionListResponse 会话列表响应
type SessionListResponse struct {
	Total int64                           `json:"total"`
	Items []services.AdminSessionWithUser `json:"items"`
}

const sessionOperationForbiddenMessage = "无权操作"

func requireSessionAppAccess(c *gin.Context, appID string) bool {
	if appID == "" || verifyAppOwnership(c, appID) {
		return true
	}
	c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
	return false
}

// GetSessions 获取会话列表（在线用户监控）
func GetSessions(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	keyword := c.Query("keyword")
	page, pageSize, err := parseSessionPagination(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	if !requireSessionAppAccess(c, appID) {
		return
	}

	userID, _ := getUserID(c)
	sessionService := serviceProvider().Session()
	result, err := sessionService.ListAdminSessions(userID, services.AdminSessionFilters{
		AppID:   appID,
		Status:  status,
		Keyword: keyword,
	}, page, pageSize, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取会话列表失败"})
		return
	}

	c.JSON(http.StatusOK, SessionListResponse{Total: result.Total, Items: result.Items})
}

func parseSessionPagination(c *gin.Context) (int, int, error) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		return 0, 0, errors.New("page 参数错误")
	}
	pageSize, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil {
		return 0, 0, errors.New("page_size 参数错误")
	}
	return page, pageSize, nil
}

// GetSessionStats 获取会话统计
func GetSessionStats(c *gin.Context) {
	appID := c.Query("app_id")

	userID, _ := getUserID(c)
	if !requireSessionAppAccess(c, appID) {
		return
	}

	sessionService := serviceProvider().Session()
	stats, err := sessionService.GetAdminSessionStats(userID, appID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取会话统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":      stats.Total,
		"online":     stats.Online,
		"offline":    stats.Offline,
		"peak_today": stats.PeakToday,
	})
}

// KickSession 踢出会话
func KickSession(c *gin.Context) {
	id := c.Param("id")

	sessionService := serviceProvider().Session()
	session, err := sessionService.GetSessionByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "会话不存在"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "获取会话失败"})
		}
		return
	}

	if !verifyAppOwnershipByAppID(c, session.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": sessionOperationForbiddenMessage})
		return
	}

	if err := sessionService.KickSession(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "踢出失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    session.AppID,
		Module:   "session",
		Action:   "kick",
		TargetID: session.SessionID,
		Detail:   "踢出会话: " + session.UserID,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已踢出"})
}

// KickUserSessions 踢出用户所有会话
func KickUserSessions(c *gin.Context) {
	var req struct {
		UserID string `json:"user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	sessionService := serviceProvider().Session()

	// 验证用户归属
	endUser, err := sessionService.FindEndUser(req.UserID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	if !verifyAppOwnershipByAppID(c, endUser.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": sessionOperationForbiddenMessage})
		return
	}

	count, err := sessionService.KickUserSessions(endUser.EndUserID, endUser.AppID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "踢出失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    endUser.AppID,
		Module:   "session",
		Action:   "kick_user",
		TargetID: endUser.EndUserID,
		Detail:   fmt.Sprintf("踢出用户全部会话: %s，共 %d 个", endUser.EndUserID, count),
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "已踢出",
		"count":   count,
	})
}

// CleanOfflineSessions 清理离线会话
func CleanOfflineSessions(c *gin.Context) {
	appID := c.Query("app_id")

	userID, _ := getUserID(c)
	if !requireSessionAppAccess(c, appID) {
		return
	}

	sessionService := serviceProvider().Session()
	result, err := sessionService.CleanAdminOfflineSessions(userID, appID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "清理失败"})
		return
	}

	if !result.HasApps {
		c.JSON(http.StatusOK, gin.H{"message": "无数据", "deleted": 0})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:  appID,
		Module: "session",
		Action: "clean",
		Detail: fmt.Sprintf("清理离线会话: %d 个", result.Deleted),
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "清理完成",
		"deleted": result.Deleted,
	})
}
