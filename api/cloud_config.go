/******************************************************************************
 *  File: api/cloud_config.go
 *  Description: HTTP API handlers for cloud / configuration, providing CloudConfigListResponse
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ========== 云配置 ==========

const cloudConfigPendingConflictMessage = "此配置键存在待处理的历史冲突"

// CloudConfigListResponse 云配置列表响应
type CloudConfigListResponse struct {
	Total int64                `json:"total"`
	Items []models.CloudConfig `json:"items"`
}

func isCloudConfigValidationError(err error) bool {
	return errors.Is(err, services.ErrCloudConfigTypeUnsupported) ||
		errors.Is(err, services.ErrCloudConfigStatusUnsupported) ||
		errors.Is(err, services.ErrCloudConfigValueInvalid)
}

// GetCloudConfigs 获取云配置列表
func GetCloudConfigs(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	keyword := c.Query("keyword")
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

	result, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).ListCloudConfigs(userID, services.CloudConfigFilters{
		AppID:   appID,
		Status:  status,
		Keyword: keyword,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, CloudConfigListResponse{Total: result.Total, Items: result.Items})
}

// GetCloudConfigStats 获取云配置统计
func GetCloudConfigStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).GetCloudConfigStats(userID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":    stats.Total,
		"active":   stats.Active,
		"inactive": stats.Inactive,
	})
}

// GetCloudConfig 获取单个云配置
func GetCloudConfig(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	item, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).GetCloudConfigForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "配置不存在"})
		return
	}

	c.JSON(http.StatusOK, item)
}

// GetCloudConfigKeyReconciliationCases lists unresolved legacy duplicate-key cases for an app.
func GetCloudConfigKeyReconciliationCases(c *gin.Context) {
	appID := strings.TrimSpace(c.Query("app_id"))
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "应用不能为空"})
		return
	}
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}

	cases, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).ListCloudConfigKeyReconciliationCases(appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": cases})
}

// CreateCloudConfig 创建云配置
func CreateCloudConfig(c *gin.Context) {
	var req struct {
		AppID       string `json:"app_id" binding:"required"`
		Key         string `json:"key" binding:"required"`
		Value       string `json:"value"`
		Type        string `json:"type"`
		Description string `json:"description"`
		Status      string `json:"status"`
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

	configType := req.Type
	if configType == "" {
		configType = "string"
	}
	status := req.Status
	if status == "" {
		status = "active"
	}

	item := models.CloudConfig{
		UserID:      userID,
		AppID:       req.AppID,
		Key:         req.Key,
		Value:       req.Value,
		Type:        configType,
		Description: req.Description,
		Status:      status,
		Version:     1,
	}

	if err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).CreateCloudConfig(&item); err != nil {
		if isCloudConfigValidationError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
			return
		}
		if errors.Is(err, services.ErrCloudConfigKeyConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "当前应用已存在同名启用配置"})
			return
		}
		if errors.Is(err, services.ErrCloudConfigKeyReconciliationRequired) {
			c.JSON(http.StatusConflict, gin.H{"error": cloudConfigPendingConflictMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_config",
		Action:   "create",
		TargetID: item.ID,
		Detail:   "创建云配置: " + item.Key,
	})

	c.JSON(http.StatusOK, item)
}

// UpdateCloudConfig 更新云配置
func UpdateCloudConfig(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudConfigForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "配置不存在"})
		return
	}

	var req cloudConfigUpdateRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	updates := req.updates()
	if !hasPartialUpdates(updates) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "至少提供一个更新字段"})
		return
	}
	updated, err := cloudService.UpdateCloudConfig(item, updates)
	if err != nil {
		if errors.Is(err, services.ErrUnsupportedUpdateField) || isCloudConfigValidationError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
			return
		}
		if errors.Is(err, services.ErrCloudConfigVersionConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "配置已被其他请求修改，请刷新后重试"})
			return
		}
		if errors.Is(err, services.ErrCloudConfigKeyConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "当前应用已存在同名启用配置"})
			return
		}
		if errors.Is(err, services.ErrCloudConfigKeyReconciliationRequired) {
			c.JSON(http.StatusConflict, gin.H{"error": cloudConfigPendingConflictMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    updated.AppID,
		Module:   "cloud_config",
		Action:   "update",
		TargetID: updated.ID,
		Detail:   "更新云配置: " + updated.Key,
	})

	c.JSON(http.StatusOK, updated)
}

// ResolveCloudConfigKeyReconciliationCase chooses one quarantined legacy config to enable.
func ResolveCloudConfigKeyReconciliationCase(c *gin.Context) {
	var req struct {
		AppID    string `json:"app_id"`
		Key      string `json:"key"`
		ConfigID string `json:"config_id"`
	}
	if err := bindStrictJSON(c, &req); err != nil || strings.TrimSpace(req.AppID) == "" || strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.ConfigID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	req.AppID = strings.TrimSpace(req.AppID)
	req.Key = strings.TrimSpace(req.Key)
	req.ConfigID = strings.TrimSpace(req.ConfigID)
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}
	userID, _ := getUserID(c)

	resolved, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).
		ResolveCloudConfigKeyReconciliation(req.AppID, req.Key, req.ConfigID, userID)
	if err != nil {
		recordAdminOperation(c, adminOperationAuditInput{
			AppID: req.AppID, Module: "cloud_config", Action: "reconcile_key", TargetID: req.ConfigID,
			Detail: "处理云配置键冲突失败: " + req.Key, Success: false, Error: err.Error(),
		})
		switch {
		case errors.Is(err, services.ErrCloudConfigKeyConflict), errors.Is(err, services.ErrCloudConfigKeyReconciliationRequired):
			c.JSON(http.StatusConflict, gin.H{"error": "配置键冲突状态已变化，请刷新后重试"})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "待处理配置不存在"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "处理失败"})
		}
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: req.AppID, Module: "cloud_config", Action: "reconcile_key", TargetID: resolved.ID,
		Detail: "处理云配置键冲突: " + req.Key,
	})
	c.JSON(http.StatusOK, resolved)
}

// DeleteCloudConfig 删除云配置
func DeleteCloudConfig(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudConfigForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "配置不存在"})
		return
	}

	if err := cloudService.DeleteCloudConfig(item); err != nil {
		if errors.Is(err, services.ErrCloudConfigKeyReconciliationRequired) {
			c.JSON(http.StatusConflict, gin.H{"error": cloudConfigPendingConflictMessage})
			return
		}
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_config",
			Action:   "delete",
			TargetID: item.ID,
			Detail:   "删除云配置失败: " + item.Key,
			Success:  false,
			Error:    err.Error(),
		})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_config",
		Action:   "delete",
		TargetID: item.ID,
		Detail:   "删除云配置: " + item.Key,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// ClientGetCloudConfigs 客户端获取云配置（需要会话认证）
func ClientGetCloudConfigs(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	// 支持按 key 查询单个配置
	key := c.Query("key")

	configs, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).ListActiveClientCloudConfigs(app.AppID, key)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	// 转换为 map，根据类型进行值转换
	result := make(map[string]interface{})
	for _, cfg := range configs {
		result[cfg.Key] = convertConfigValue(cfg.Value, cfg.Type)
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": result,
	})
}

// ClientGetCloudConfigByKey 客户端获取单个云配置
func ClientGetCloudConfigByKey(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	key := c.Param("key")
	if key == "" {
		kit.ParamError(c)
		return
	}

	cfg, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).GetActiveClientCloudConfigByKey(app.AppID, key)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			kit.NotFound(c, "配置不存在")
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"key":     cfg.Key,
			"value":   convertConfigValue(cfg.Value, cfg.Type),
			"type":    cfg.Type,
			"version": cfg.Version,
		},
	})
}

// convertConfigValue 根据类型转换配置值
func convertConfigValue(value string, configType string) interface{} {
	switch configType {
	case "number":
		// 尝试解析为整数
		if i, err := strconv.ParseInt(value, 10, 64); err == nil {
			return i
		}
		// 尝试解析为浮点数
		if f, err := strconv.ParseFloat(value, 64); err == nil {
			return f
		}
		return value
	case "boolean":
		return value == "true" || value == "1" || value == "yes"
	case "json":
		// 返回原始 JSON 字符串，客户端自行解析
		return value
	default:
		// string 或其他类型
		return value
	}
}
