/******************************************************************************
 *  File: api/cloud_push.go
 *  Description: HTTP API handlers for cloud, providing CloudPushListResponse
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
	"strings"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// ========== 云推送 ==========

// CloudPushListResponse 云推送列表响应
type CloudPushListResponse struct {
	Total int64              `json:"total"`
	Items []models.CloudPush `json:"items"`
}

// GetCloudPushes 获取云推送列表
func GetCloudPushes(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	userID, _ := getUserID(c)

	if appID != "" && !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}

	result, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).ListCloudPushes(userID, services.CloudPushFilters{
		AppID:  appID,
		Status: status,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, CloudPushListResponse{Total: result.Total, Items: result.Items})
}

// GetCloudPushStats 获取云推送统计
func GetCloudPushStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).GetCloudPushStats(userID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":     stats.Total,
		"pending":   stats.Pending,
		"sent":      stats.Sent,
		"cancelled": stats.Cancelled,
	})
}

// CreateCloudPush 创建云推送
func CreateCloudPush(c *gin.Context) {
	var req struct {
		AppID       string `json:"app_id" binding:"required"`
		Title       string `json:"title" binding:"required"`
		Content     string `json:"content"`
		Data        string `json:"data"`
		Type        string `json:"type"`
		TargetType  string `json:"target_type" binding:"required"`
		TargetValue string `json:"target_value"`
		ScheduledAt string `json:"scheduled_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	userID, _ := getUserID(c)

	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	pushType := req.Type
	if pushType == "" {
		pushType = "notification"
	}

	item := models.CloudPush{
		UserID:      userID,
		AppID:       req.AppID,
		Title:       req.Title,
		Content:     req.Content,
		Data:        req.Data,
		Type:        pushType,
		TargetType:  req.TargetType,
		TargetValue: strings.Join(splitTargetValue(req.TargetValue), ","),
		Status:      models.CloudPushStatusPending,
	}

	if req.ScheduledAt != "" {
		t, err := biztime.ParseBizDateTime(req.ScheduledAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "定时发送时间格式错误"})
			return
		}
		item.ScheduledAt = &t
	}
	if err := services.ValidateCloudPushTarget(&item); err != nil {
		writeCloudPushTargetValidationError(c, err)
		return
	}

	if err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).CreateCloudPush(&item); err != nil {
		if isCloudPushTargetValidationError(err) {
			writeCloudPushTargetValidationError(c, err)
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_push",
		Action:   "create",
		TargetID: item.ID,
		Detail:   "创建云推送: " + item.Title,
	})

	c.JSON(http.StatusOK, item)
}

// SendCloudPush 发送云推送
func SendCloudPush(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudPushForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "推送不存在"})
		return
	}

	if item.Status != models.CloudPushStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "推送状态不允许发送"})
		return
	}

	targetCount, err := services.NewCloudPushDispatchService(serviceProvider().DB()).WithContext(c.Request.Context()).DispatchCloudPushByID(item.ID)
	if err != nil {
		if errors.Is(err, services.ErrCloudPushStatusInvalid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "推送状态不允许发送"})
			return
		}
		if isCloudPushTargetValidationError(err) {
			writeCloudPushTargetValidationError(c, err)
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "推送失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_push",
		Action:   "send",
		TargetID: item.ID,
		Detail:   fmt.Sprintf("发送云推送: %s，目标 %d 个", item.Title, targetCount),
	})

	c.JSON(http.StatusOK, gin.H{
		"message":      "推送成功",
		"target_count": targetCount,
	})
}

// splitTargetValue 分割目标值（逗号分隔）
func splitTargetValue(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	var result []string
	for _, v := range parts {
		v = strings.TrimSpace(v)
		if v != "" {
			result = append(result, v)
		}
	}
	return result
}

// CancelCloudPush 取消云推送
func CancelCloudPush(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudPushForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "推送不存在"})
		return
	}

	if item.Status != models.CloudPushStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能取消待发送的推送"})
		return
	}

	if err := cloudService.CancelCloudPush(item); err != nil {
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_push",
			Action:   "cancel",
			TargetID: item.ID,
			Detail:   "取消云推送失败: " + item.Title,
			Success:  false,
			Error:    err.Error(),
		})
		if errors.Is(err, services.ErrCloudPushStatusInvalid) {
			c.JSON(http.StatusConflict, gin.H{"error": "推送状态已变化，请刷新后重试"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "取消失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_push",
		Action:   "cancel",
		TargetID: item.ID,
		Detail:   "取消云推送: " + item.Title,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已取消"})
}

// DeleteCloudPush 删除云推送
func DeleteCloudPush(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudPushForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "推送不存在"})
		return
	}

	if err := cloudService.DeleteCloudPush(item); err != nil {
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_push",
			Action:   "delete",
			TargetID: item.ID,
			Detail:   "删除云推送失败: " + item.Title,
			Success:  false,
			Error:    err.Error(),
		})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_push",
		Action:   "delete",
		TargetID: item.ID,
		Detail:   "删除云推送: " + item.Title,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// RetryCloudPush 重试失败的云推送
func RetryCloudPush(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudPushForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "推送不存在"})
		return
	}

	// 只能重试失败或已取消的推送
	if item.Status != models.CloudPushStatusFailed && item.Status != models.CloudPushStatusCancelled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能重试失败或已取消的推送"})
		return
	}

	// 重置状态为待发送
	if err := cloudService.RetryCloudPush(item); err != nil {
		if isCloudPushTargetValidationError(err) {
			writeCloudPushTargetValidationError(c, err)
			return
		}
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_push",
			Action:   "retry",
			TargetID: item.ID,
			Detail:   "重试云推送失败: " + item.Title,
			Success:  false,
			Error:    err.Error(),
		})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重试失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_push",
		Action:   "retry",
		TargetID: item.ID,
		Detail:   "重试云推送: " + item.Title,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已重新加入发送队列"})
}

func isCloudPushTargetValidationError(err error) bool {
	return errors.Is(err, services.ErrCloudPushTargetUnsupported) || errors.Is(err, services.ErrCloudPushTargetInvalid)
}

func writeCloudPushTargetValidationError(c *gin.Context, err error) {
	message := "推送目标值无效"
	if errors.Is(err, services.ErrCloudPushTargetUnsupported) {
		message = "不支持的推送目标类型"
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": message})
}
