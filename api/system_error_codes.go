/******************************************************************************
 *  File: api/system_error_codes.go
 *  Description: HTTP API handlers for system, exposing GetErrorCodeMappings, SaveErrorCodeMapping, BatchSaveErrorCodeMappings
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
	"strconv"
	"time"

	"hexlm/internal/middleware"
	"hexlm/internal/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ==================== 状态码映射 API ====================

// GetErrorCodeMappings 获取应用的状态码映射
func GetErrorCodeMappings(c *gin.Context) {
	appID := c.Query("app_id")
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "app_id 参数必填"})
		return
	}

	// 验证应用是否存在且属于当前用户
	userID := c.GetString("user_id")
	mappingMap, err := serviceProvider().ErrorCodeMapping().ListMappingsForOwner(userID, appID)
	if errors.Is(err, services.ErrErrorCodeAppNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取映射失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"app_id":   appID,
		"mappings": mappingMap,
	})
}

// SaveErrorCodeMapping 保存单个状态码映射
func SaveErrorCodeMapping(c *gin.Context) {
	var req struct {
		AppID        string `json:"app_id" binding:"required"`
		OriginalCode int    `json:"original_code" binding:"required"`
		MappedCode   int    `json:"mapped_code" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 验证应用是否存在且属于当前用户
	userID := c.GetString("user_id")
	mapping, err := serviceProvider().ErrorCodeMapping().SaveMapping(userID, services.SaveErrorCodeMappingInput{
		AppID:        req.AppID,
		OriginalCode: req.OriginalCode,
		MappedCode:   req.MappedCode,
	})
	if errors.Is(err, services.ErrErrorCodeAppNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在"})
		return
	}
	var conflict *services.ErrorCodeMappedConflictError
	if errors.As(err, &conflict) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "映射状态码已被使用"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存映射失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "保存成功",
		"mapping": mapping,
	})

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    req.AppID,
		Module:   "error_code_mapping",
		Action:   "update",
		TargetID: strconv.Itoa(req.OriginalCode),
		Detail:   fmt.Sprintf("保存错误码映射: %d -> %d", req.OriginalCode, req.MappedCode),
	})

	// 刷新缓存
	middleware.RefreshMappingCacheWithContext(c.Request.Context(), req.AppID)
}

// BatchSaveErrorCodeMappings 批量保存状态码映射
func BatchSaveErrorCodeMappings(c *gin.Context) {
	var req struct {
		AppID    string         `json:"app_id" binding:"required"`
		Mappings map[string]int `json:"mappings" binding:"required"` // key: original_code, value: mapped_code
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 验证应用是否存在且属于当前用户
	userID := c.GetString("user_id")
	err := serviceProvider().ErrorCodeMapping().BatchSaveMappings(userID, req.AppID, req.Mappings, time.Now())
	if errors.Is(err, services.ErrErrorCodeAppNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在"})
		return
	}
	if errors.Is(err, services.ErrErrorCodeMappedDuplicate) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "映射状态码存在重复"})
		return
	}
	if errors.Is(err, services.ErrErrorCodeInvalidOriginalCode) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "原始状态码格式错误"})
		return
	}
	var conflict *services.ErrorCodeMappedConflictError
	if errors.As(err, &conflict) {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("映射状态码 %d 已被其他状态码使用", conflict.MappedCode)})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "批量保存失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "批量保存成功"})

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:  req.AppID,
		Module: "error_code_mapping",
		Action: "batch_update",
		Detail: fmt.Sprintf("批量保存错误码映射: %d 项", len(req.Mappings)),
	})

	// 刷新缓存
	middleware.RefreshMappingCacheWithContext(c.Request.Context(), req.AppID)
}

// GenerateRandomMappings 为应用生成随机映射
func GenerateRandomMappings(c *gin.Context) {
	appID := c.Query("app_id")
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "app_id 参数必填"})
		return
	}

	// 验证应用是否存在且属于当前用户
	userID := c.GetString("user_id")
	mappings, err := serviceProvider().ErrorCodeMapping().GenerateRandomMappings(userID, appID, time.Now())
	if errors.Is(err, services.ErrErrorCodeAppNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成映射失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "生成成功",
		"mappings": mappings,
	})

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:  appID,
		Module: "error_code_mapping",
		Action: "generate",
		Detail: fmt.Sprintf("生成随机错误码映射: %d 项", len(mappings)),
	})

	// 刷新缓存
	middleware.RefreshMappingCacheWithContext(c.Request.Context(), appID)
}

// DeleteErrorCodeMapping 删除状态码映射
func DeleteErrorCodeMapping(c *gin.Context) {
	appID := c.Query("app_id")
	originalCode := c.Query("original_code")

	if appID == "" || originalCode == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数不完整"})
		return
	}

	// 验证应用是否存在且属于当前用户
	userID := c.GetString("user_id")
	original, err := strconv.Atoi(originalCode)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "original_code 参数错误"})
		return
	}
	err = serviceProvider().ErrorCodeMapping().DeleteMapping(userID, appID, original)
	if errors.Is(err, services.ErrErrorCodeAppNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "error_code_mapping",
		Action:   "delete",
		TargetID: originalCode,
		Detail:   "删除错误码映射: " + originalCode,
	})

	// 刷新缓存
	middleware.RefreshMappingCacheWithContext(c.Request.Context(), appID)
}

// ClientGetErrorCodeMappings 客户端获取状态码映射（公开接口）
func ClientGetErrorCodeMappings(c *gin.Context) {
	appID := c.GetHeader("X-App-ID")
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 X-App-ID"})
		return
	}

	// 验证应用是否存在且启用
	mappingMap, err := serviceProvider().ErrorCodeMapping().ListActiveAppMappings(appID)
	if errors.Is(err, services.ErrErrorCodeActiveAppNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在或已禁用"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取映射失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mappings": mappingMap,
	})
}
