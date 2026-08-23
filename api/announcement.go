/******************************************************************************
 *  File: api/announcement.go
 *  Description: HTTP API handlers for announcement, providing AnnouncementListResponse and related types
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
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"
)

// AnnouncementListResponse 公告列表响应
type AnnouncementListResponse struct {
	Total int64                 `json:"total"`
	Items []models.Announcement `json:"items"`
}

// GetAnnouncements 获取公告列表
func GetAnnouncements(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	announcementType := c.Query("type")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().Announcement().ListAnnouncements(userID, services.AnnouncementFilters{
		AppID:  appID,
		Status: status,
		Type:   announcementType,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取公告列表失败"})
		return
	}

	c.JSON(http.StatusOK, AnnouncementListResponse{Total: result.Total, Items: result.Items})
}

// GetAnnouncement 获取单个公告
func GetAnnouncement(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	item, err := serviceProvider().Announcement().GetAnnouncementForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "公告不存在"})
		return
	}

	c.JSON(http.StatusOK, *item)
}

// CreateAnnouncementRequest 创建公告请求
type CreateAnnouncementRequest struct {
	AppID         string `json:"app_id" binding:"required"`
	Title         string `json:"title" binding:"required"`
	Content       string `json:"content"`
	Category      string `json:"category"`
	Type          string `json:"type"`
	Priority      int    `json:"priority"`
	Status        string `json:"status"`
	ExpiresAt     string `json:"expires_at"`
	Pinned        bool   `json:"pinned"`
	TargetUsers   string `json:"target_users"`
	TargetVersion string `json:"target_version"`
	TriggerType   string `json:"trigger_type"`
	TriggerValue  int    `json:"trigger_value"`
	IdleMinutes   int    `json:"idle_minutes"`
}

// CreateAnnouncement 创建公告
func CreateAnnouncement(c *gin.Context) {
	var req CreateAnnouncementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	userID, _ := getUserID(c)

	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	item := models.Announcement{
		UserID:        userID,
		AppID:         req.AppID,
		Title:         req.Title,
		Content:       req.Content,
		Category:      req.Category,
		Type:          req.Type,
		Priority:      req.Priority,
		Status:        req.Status,
		Pinned:        req.Pinned,
		TargetUsers:   req.TargetUsers,
		TargetVersion: req.TargetVersion,
		TriggerType:   req.TriggerType,
		TriggerValue:  req.TriggerValue,
		IdleMinutes:   req.IdleMinutes,
	}

	if item.Type == "" {
		item.Type = models.AnnouncementTypePopup
	}
	if item.Category == "" {
		item.Category = "user"
	}
	if item.Status == "" {
		item.Status = models.AnnouncementStatusDraft
	}
	if item.TargetUsers == "" {
		item.TargetUsers = "all"
	}

	if item.Status == models.AnnouncementStatusPublished {
		now := time.Now()
		item.PublishedAt = &now
	}

	if req.ExpiresAt != "" {
		expiresAt, err := parseAnnouncementExpiration(req.ExpiresAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "expires_at 日期格式错误"})
			return
		}
		item.ExpiresAt = expiresAt
	}

	if err := serviceProvider().Announcement().CreateAnnouncement(&item); err != nil {
		kit.Logger.Error("创建公告失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败: " + err.Error()})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "announcement",
		Action:   "create",
		TargetID: item.AnnouncementID,
		Detail:   "创建公告: " + item.Title,
	})
	invalidateAnnouncementClientConfig(item.AppID)

	c.JSON(http.StatusOK, item)
}

func parseAnnouncementExpiration(value string) (*time.Time, error) {
	for _, layout := range []string{"2006-01-02T15:04", time.RFC3339, "2006-01-02 15:04:05"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return &parsed, nil
		}
	}
	return nil, fmt.Errorf("invalid announcement expiration")
}

// UpdateAnnouncement 更新公告
func UpdateAnnouncement(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	announcementService := serviceProvider().Announcement()
	item, err := announcementService.GetAnnouncementForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "公告不存在"})
		return
	}

	var req announcementUpdateRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	updates, err := req.updates()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if !hasPartialUpdates(updates) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "至少提供一个更新字段"})
		return
	}

	item, err = announcementService.UpdateAnnouncement(item, updates)
	if err != nil {
		if errors.Is(err, services.ErrUnsupportedUpdateField) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "announcement",
		Action:   "update",
		TargetID: item.AnnouncementID,
		Detail:   "更新公告: " + item.Title,
	})
	invalidateAnnouncementClientConfig(item.AppID)

	c.JSON(http.StatusOK, *item)
}

// DeleteAnnouncement 删除公告
func DeleteAnnouncement(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	announcementService := serviceProvider().Announcement()
	item, err := announcementService.GetAnnouncementForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "公告不存在"})
		return
	}

	if err := announcementService.DeleteAnnouncement(item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "announcement",
		Action:   "delete",
		TargetID: item.AnnouncementID,
		Detail:   "删除公告: " + item.Title,
	})
	invalidateAnnouncementClientConfig(item.AppID)
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// PublishAnnouncement 发布公告
func PublishAnnouncement(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	announcementService := serviceProvider().Announcement()
	item, err := announcementService.GetAnnouncementForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "公告不存在"})
		return
	}

	now := time.Now()
	if err := announcementService.PublishAnnouncement(item, now); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "发布失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "announcement",
		Action:   "publish",
		TargetID: item.AnnouncementID,
		Detail:   "发布公告: " + item.Title,
	})
	invalidateAnnouncementClientConfig(item.AppID)

	c.JSON(http.StatusOK, gin.H{"message": "发布成功"})
}

func invalidateAnnouncementClientConfig(appID string) {
	if appID == "" {
		return
	}
	core.InvalidateClientConfig(appID)
}

// ClientGetAnnouncements 客户端获取公告（需要应用认证）
func ClientGetAnnouncements(c *gin.Context) {
	appIDValue, exists := c.Get("app_db_id")
	if !exists {
		kit.UserNotLogin(c)
		return
	}
	appID := appIDValue.(string)

	allowed, errMsg := checkRateLimit(c, 20*time.Millisecond, 100)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	now := time.Now()
	items, err := serviceProvider().Announcement().ListClientAnnouncements(appID, now)
	if err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": items,
	})
}

func ClientMarkAnnouncementRead(c *gin.Context) {
	clientMarkAnnouncementReceipt(c, false)
}

func ClientConfirmAnnouncement(c *gin.Context) {
	clientMarkAnnouncementReceipt(c, true)
}

func clientMarkAnnouncementReceipt(c *gin.Context, confirm bool) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	id := c.Param("id")
	if id == "" {
		kit.ParamError(c)
		return
	}

	now := time.Now()
	result, err := serviceProvider().Announcement().MarkClientAnnouncementReceipt(app.AppID, user.UserID, id, confirm, now)
	if errors.Is(err, services.ErrAnnouncementNotAvailable) {
		kit.BusinessError(c, kit.CodeDataNotExist, "公告不存在或已过期")
		return
	}
	if err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "操作成功",
		"data": gin.H{
			"announcement_id": result.AnnouncementID,
			"read":            result.Read,
			"confirmed":       result.Confirmed,
		},
	})
}

// GetAppAnnouncements 获取指定应用的公告列表
func GetAppAnnouncements(c *gin.Context) {
	appID := c.Param("id")
	status := c.Query("status")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}

	result, err := serviceProvider().Announcement().ListAppAnnouncements(appID, status, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取公告列表失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"total": result.Total, "items": result.Items})
}

// GetAppAnnouncementTasks 获取指定应用的公告任务列表
func GetAppAnnouncementTasks(c *gin.Context) {
	appID := c.Param("id")
	status := c.Query("status")

	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}

	items, err := serviceProvider().Announcement().ListAppAnnouncementTasks(appID, status)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取任务列表失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"items": items})
}

// CreateAnnouncementTask 创建公告任务
func CreateAnnouncementTask(c *gin.Context) {
	var req struct {
		AppID         string `json:"app_id" binding:"required"`
		Title         string `json:"title" binding:"required"`
		Content       string `json:"content"`
		Category      string `json:"category"`
		Type          string `json:"type"`
		Target        string `json:"target"`
		TargetVersion string `json:"target_version"`
		ScheduledAt   string `json:"scheduled_at" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	userID, _ := getUserID(c)

	scheduledAt, err := time.Parse("2006-01-02T15:04", req.ScheduledAt)
	if err != nil {
		scheduledAt, err = time.Parse("2006-01-02 15:04:05", req.ScheduledAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "日期格式错误"})
			return
		}
	}

	task := models.AnnouncementTask{
		UserID:        userID,
		AppID:         req.AppID,
		Title:         req.Title,
		Content:       req.Content,
		Category:      req.Category,
		Type:          req.Type,
		Target:        req.Target,
		TargetVersion: req.TargetVersion,
		ScheduledAt:   scheduledAt,
		Status:        models.AnnouncementTaskStatusPending,
	}

	if task.Type == "" {
		task.Type = "popup"
	}
	if task.Category == "" {
		task.Category = "user"
	}
	if task.Target == "" {
		task.Target = "all"
	}

	if err := serviceProvider().Announcement().CreateAnnouncementTask(&task); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    task.AppID,
		Module:   "announcement_task",
		Action:   "create",
		TargetID: task.TaskID,
		Detail:   "创建公告任务: " + task.Title,
	})
	c.JSON(http.StatusOK, task)
}

// UpdateAnnouncementTaskStatus 更新公告任务状态 (pause/resume)
func UpdateAnnouncementTaskStatus(c *gin.Context) {
	id := c.Param("id")
	action := c.Param("action") // pause, resume
	userID, _ := getUserID(c)

	announcementService := serviceProvider().Announcement()
	task, err := announcementService.GetAnnouncementTaskForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	switch action {
	case "pause":
		if task.Status != models.AnnouncementTaskStatusPending {
			c.JSON(http.StatusBadRequest, gin.H{"error": "只能暂停等待中的任务"})
			return
		}
		if err := announcementService.PauseAnnouncementTask(task); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "暂停失败"})
			return
		}
		recordSuccessfulAdminOperation(c, adminOperationAuditInput{
			AppID:    task.AppID,
			Module:   "announcement_task",
			Action:   "pause",
			TargetID: task.TaskID,
			Detail:   "暂停公告任务: " + task.Title,
		})
		c.JSON(http.StatusOK, gin.H{"message": "已暂停"})

	case "resume":
		if task.Status != models.AnnouncementTaskStatusPaused {
			c.JSON(http.StatusBadRequest, gin.H{"error": "只能恢复已暂停的任务"})
			return
		}
		if err := announcementService.ResumeAnnouncementTask(task); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "恢复失败"})
			return
		}
		recordSuccessfulAdminOperation(c, adminOperationAuditInput{
			AppID:    task.AppID,
			Module:   "announcement_task",
			Action:   "resume",
			TargetID: task.TaskID,
			Detail:   "恢复公告任务: " + task.Title,
		})
		c.JSON(http.StatusOK, gin.H{"message": "已恢复"})

	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的操作"})
	}
}

// RetryAnnouncementTask 重试失败的公告任务
func RetryAnnouncementTask(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	announcementService := serviceProvider().Announcement()
	task, err := announcementService.GetAnnouncementTaskForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	if task.Status != models.AnnouncementTaskStatusFailed {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能重试失败的任务"})
		return
	}

	if err := announcementService.RetryAnnouncementTask(task); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重试失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    task.AppID,
		Module:   "announcement_task",
		Action:   "retry",
		TargetID: task.TaskID,
		Detail:   "重试公告任务: " + task.Title,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已重新加入队列"})
}

// SendAnnouncementTask 立即发送公告任务
func SendAnnouncementTask(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	announcementService := serviceProvider().Announcement()
	task, err := announcementService.GetAnnouncementTaskForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	if task.Status != models.AnnouncementTaskStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能发送等待中或已暂停的任务"})
		return
	}

	if err := announcementService.MarkAnnouncementTaskSending(task); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "发送失败"})
		return
	}

	// 执行发送逻辑
	now := time.Now()
	targetCount, err := announcementService.ExecuteAnnouncementTask(task, now)
	if err != nil {
		_ = announcementService.FailAnnouncementTask(task, err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 更新为完成
	if err := announcementService.CompleteAnnouncementTask(task, targetCount, now); err != nil {
		_ = announcementService.ReconcileAnnouncementTask(task, err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"error": "发送完成状态更新失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    task.AppID,
		Module:   "announcement_task",
		Action:   "send",
		TargetID: task.TaskID,
		Detail:   fmt.Sprintf("发送公告任务: %s，目标 %d 个", task.Title, targetCount),
	})

	c.JSON(http.StatusOK, gin.H{
		"message":      "发送成功",
		"target_count": targetCount,
	})
}

// DeleteAnnouncementTask 删除公告任务
func DeleteAnnouncementTask(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	announcementService := serviceProvider().Announcement()
	task, err := announcementService.GetAnnouncementTaskForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}

	// 不能删除正在发送的任务
	if task.Status == models.AnnouncementTaskStatusSending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不能删除正在发送的任务"})
		return
	}

	if err := announcementService.DeleteAnnouncementTask(task); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    task.AppID,
		Module:   "announcement_task",
		Action:   "delete",
		TargetID: task.TaskID,
		Detail:   "删除公告任务: " + task.Title,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}
