/******************************************************************************
 *  File: api/cloud_function.go
 *  Description: HTTP API handlers for cloud, providing cloudFunctionResourceError and related types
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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ========== 云函数 ==========

const (
	maxCloudFunctionCodeBytes      = 64 * 1024
	maxCloudFunctionParamsBytes    = 32 * 1024
	maxCloudFunctionTimeoutSeconds = 30
	maxCloudFunctionConcurrency    = 2
	maxCloudAppConcurrency         = 10
	maxCloudFunctionMemoryBytes    = 64 * 1024 * 1024
	maxCloudFunctionResultBytes    = 1 * 1024 * 1024
	cloudFunctionQueryError        = "查询失败"
	cloudFunctionNotFoundError     = "云函数不存在"
)

func normalizeCloudFunctionTimeout(timeout int) int {
	if timeout <= 0 {
		return maxCloudFunctionTimeoutSeconds
	}
	return timeout
}

var cloudFunctionRuns = newCloudFunctionRunLimiter()

type cloudFunctionResourceError struct {
	Code    string `json:"code"`
	Message string `json:"error"`
}

func (e cloudFunctionResourceError) Error() string {
	return e.Message
}

func newCloudFunctionResourceError(code, message string) error {
	return cloudFunctionResourceError{Code: code, Message: message}
}

func cloudFunctionErrorPayload(err error) gin.H {
	payload := gin.H{"error": err.Error()}
	var resourceErr cloudFunctionResourceError
	if errors.As(err, &resourceErr) {
		payload["code"] = resourceErr.Code
	}
	return payload
}

func logCloudFunctionResourceRejection(c *gin.Context, item *models.CloudFunction, err error) {
	if kit.Logger == nil {
		return
	}
	var resourceErr cloudFunctionResourceError
	if !errors.As(err, &resourceErr) {
		return
	}
	kit.Logger.Warn("云函数资源限制拒绝执行",
		zap.String("code", resourceErr.Code),
		zap.String("function_id", item.ID),
		zap.String("app_id", item.AppID),
		zap.String("user_id", item.UserID),
		zap.String("ip", c.ClientIP()))
}

type cloudFunctionRunLimiter struct {
	mu         sync.Mutex
	byFunction map[string]int
	byApp      map[string]int
}

func newCloudFunctionRunLimiter() *cloudFunctionRunLimiter {
	return &cloudFunctionRunLimiter{
		byFunction: make(map[string]int),
		byApp:      make(map[string]int),
	}
}

func (l *cloudFunctionRunLimiter) acquire(appID, functionID string) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.byFunction[functionID] >= maxCloudFunctionConcurrency {
		return nil, newCloudFunctionResourceError("CLOUD_FUNCTION_CONCURRENCY_EXCEEDED", "云函数并发执行已达上限")
	}
	if l.byApp[appID] >= maxCloudAppConcurrency {
		return nil, newCloudFunctionResourceError("CLOUD_FUNCTION_APP_CONCURRENCY_EXCEEDED", "应用云函数并发执行已达上限")
	}

	l.byFunction[functionID]++
	l.byApp[appID]++

	return func() {
		l.release(appID, functionID)
	}, nil
}

func (l *cloudFunctionRunLimiter) release(appID, functionID string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.byFunction[functionID] > 1 {
		l.byFunction[functionID]--
	} else {
		delete(l.byFunction, functionID)
	}
	if l.byApp[appID] > 1 {
		l.byApp[appID]--
	} else {
		delete(l.byApp, appID)
	}
}

// CloudFunctionListResponse 云函数列表响应
type CloudFunctionListResponse struct {
	Total int64                  `json:"total"`
	Items []models.CloudFunction `json:"items"`
}

// CloudFunctionTriggerReconciliationResponse returns legacy trigger snapshots that need explicit review.
type CloudFunctionTriggerReconciliationResponse struct {
	Items []models.CloudFunctionTriggerReconciliationCase `json:"items"`
}

// GetCloudFunctions 获取云函数列表
func GetCloudFunctions(c *gin.Context) {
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
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}

	result, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).ListCloudFunctions(userID, services.CloudFunctionFilters{
		AppID:  appID,
		Status: status,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cloudFunctionQueryError})
		return
	}

	c.JSON(http.StatusOK, CloudFunctionListResponse{Total: result.Total, Items: result.Items})
}

// GetCloudFunctionStats 获取云函数统计
func GetCloudFunctionStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).GetCloudFunctionStats(userID, appID)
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

// GetCloudFunctionTriggerReconciliationCases lists pending legacy trigger snapshots for an owned app.
func GetCloudFunctionTriggerReconciliationCases(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	if appID != "" && !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}

	cases, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).ListCloudFunctionTriggerReconciliationCases(userID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cloudFunctionQueryError})
		return
	}

	c.JSON(http.StatusOK, CloudFunctionTriggerReconciliationResponse{Items: cases})
}

// CreateCloudFunction 创建云函数
func CreateCloudFunction(c *gin.Context) {
	var req struct {
		AppID         string `json:"app_id" binding:"required"`
		Name          string `json:"name" binding:"required"`
		Description   string `json:"description"`
		Code          string `json:"code"`
		Runtime       string `json:"runtime"`
		Timeout       int    `json:"timeout"`
		TriggerType   string `json:"trigger_type"`
		TriggerConfig string `json:"trigger_config"`
		Status        string `json:"status"`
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

	timeout := normalizeCloudFunctionTimeout(req.Timeout)
	runtime := req.Runtime
	if runtime == "" {
		runtime = "javascript"
	}
	triggerType := req.TriggerType
	if triggerType == "" {
		triggerType = models.CloudFunctionTriggerManual
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	if err := validateCloudFunctionExecutionFields(&runtime, &triggerType, &status); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := validateCloudFunctionTriggerContract(triggerType, req.TriggerConfig); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := validateCloudFunctionResources(req.Code, nil, timeout); err != nil {
		c.JSON(http.StatusBadRequest, cloudFunctionErrorPayload(err))
		return
	}

	item := models.CloudFunction{
		UserID:        userID,
		AppID:         req.AppID,
		Name:          req.Name,
		Description:   req.Description,
		Code:          req.Code,
		Runtime:       runtime,
		Timeout:       timeout,
		TriggerType:   triggerType,
		TriggerConfig: req.TriggerConfig,
		Status:        status,
	}

	if err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).CreateCloudFunction(&item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_function",
		Action:   "create",
		TargetID: item.ID,
		Detail:   "创建云函数: " + item.Name,
	})

	c.JSON(http.StatusOK, item)
}

// UpdateCloudFunction 更新云函数
func UpdateCloudFunction(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudFunctionForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": cloudFunctionNotFoundError})
		return
	}

	var req cloudFunctionUpdateRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	code, timeout, err := prepareCloudFunctionUpdate(item, req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := validateCloudFunctionResources(code, nil, timeout); err != nil {
		c.JSON(http.StatusBadRequest, cloudFunctionErrorPayload(err))
		return
	}

	updates := req.updates()
	if req.Timeout != nil {
		updates["timeout"] = timeout
	}
	if !hasPartialUpdates(updates) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "至少提供一个更新字段"})
		return
	}
	updated, err := cloudService.UpdateCloudFunction(item, updates)
	if err != nil {
		if errors.Is(err, services.ErrUnsupportedUpdateField) || errors.Is(err, services.ErrCloudFunctionTriggerUnsupported) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    updated.AppID,
		Module:   "cloud_function",
		Action:   "update",
		TargetID: updated.ID,
		Detail:   "更新云函数: " + updated.Name,
	})

	c.JSON(http.StatusOK, updated)
}

func prepareCloudFunctionUpdate(item *models.CloudFunction, req cloudFunctionUpdateRequest) (string, int, error) {
	if err := validateCloudFunctionExecutionFields(req.Runtime, req.TriggerType, req.Status); err != nil {
		return "", 0, err
	}

	triggerType, triggerConfig := item.TriggerType, item.TriggerConfig
	triggerChanged, configChanged := req.TriggerType != nil, req.TriggerConfig != nil
	if triggerChanged {
		triggerType = *req.TriggerType
	}
	if configChanged {
		triggerConfig = *req.TriggerConfig
	}
	if triggerChanged || configChanged {
		if err := validateCloudFunctionTriggerContract(triggerType, triggerConfig); err != nil {
			return "", 0, err
		}
	}

	code := item.Code
	if req.Code != nil {
		code = *req.Code
	}
	timeout := item.Timeout
	if req.Timeout != nil {
		timeout = normalizeCloudFunctionTimeout(*req.Timeout)
	}
	return code, timeout, nil
}

// DeleteCloudFunction 删除云函数
func DeleteCloudFunction(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudFunctionForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": cloudFunctionNotFoundError})
		return
	}

	if err := cloudService.DeleteCloudFunction(item); err != nil {
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_function",
			Action:   "delete",
			TargetID: item.ID,
			Detail:   "删除云函数失败: " + item.Name,
			Success:  false,
			Error:    err.Error(),
		})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_function",
		Action:   "delete",
		TargetID: item.ID,
		Detail:   "删除云函数: " + item.Name,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// RunCloudFunction 运行云函数
func RunCloudFunction(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudFunctionForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": cloudFunctionNotFoundError})
		return
	}

	if item.Status != "active" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "云函数未启用"})
		return
	}

	// 获取运行参数
	var req struct {
		Params map[string]interface{} `json:"params"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		kit.ParamError(c)
		return
	}

	startTime := time.Now()

	release, err := cloudFunctionRuns.acquire(item.AppID, item.ID)
	if err != nil {
		logCloudFunctionResourceRejection(c, item, err)
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_function",
			Action:   "run",
			TargetID: item.ID,
			Detail:   "运行云函数失败: " + item.Name,
			Success:  false,
			Error:    err.Error(),
		})
		payload := cloudFunctionErrorPayload(err)
		payload["success"] = false
		payload["duration"] = "0ms"
		payload["timestamp"] = startTime
		c.JSON(http.StatusOK, payload)
		return
	}
	defer release()

	// 执行云函数
	result, err := executeCloudFunction(c.Request.Context(), item.Code, item.Runtime, req.Params, item.Timeout)

	duration := time.Since(startTime)
	now := time.Now()

	// The function result is authoritative; invocation metrics are best effort.
	if statsErr := cloudService.RecordCloudFunctionRun(item, float64(duration.Milliseconds()), now); statsErr != nil && kit.Logger != nil {
		kit.Logger.Error("更新云函数运行统计失败",
			zap.String("cloud_function_id", item.ID),
			zap.Error(statsErr))
	}

	if err != nil {
		logCloudFunctionResourceRejection(c, item, err)
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_function",
			Action:   "run",
			TargetID: item.ID,
			Detail:   "运行云函数失败: " + item.Name,
			Success:  false,
			Error:    err.Error(),
		})
		payload := cloudFunctionErrorPayload(err)
		payload["success"] = false
		payload["duration"] = fmt.Sprintf("%dms", duration.Milliseconds())
		payload["timestamp"] = now
		c.JSON(http.StatusOK, payload)
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_function",
		Action:   "run",
		TargetID: item.ID,
		Detail:   "运行云函数: " + item.Name,
	})

	c.JSON(http.StatusOK, gin.H{
		"success":   true,
		"result":    result,
		"duration":  fmt.Sprintf("%dms", duration.Milliseconds()),
		"timestamp": now,
	})
}

// executeCloudFunction 执行云函数代码
func executeCloudFunction(ctx context.Context, code, runtime string, params map[string]interface{}, timeout int) (interface{}, error) {
	timeout = normalizeCloudFunctionTimeout(timeout)
	if err := validateCloudFunctionResources(code, params, timeout); err != nil {
		return nil, err
	}

	// 创建带超时的上下文
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	switch runtime {
	case "javascript", "js":
		return executeJavaScript(ctx, code, params)
	case "lua":
		return nil, fmt.Errorf("lua 运行时暂未支持")
	default:
		return nil, fmt.Errorf("不支持的云函数运行时: %s", runtime)
	}
}

func validateCloudFunctionExecutionFields(runtime, triggerType, status *string) error {
	if runtime != nil && *runtime != "javascript" && *runtime != "js" {
		return errors.New("无效的运行时")
	}
	if triggerType != nil && *triggerType != models.CloudFunctionTriggerManual {
		return errors.New("云函数仅支持手动运行")
	}
	if status != nil && *status != "active" && *status != "inactive" {
		return errors.New("无效的状态值")
	}
	return nil
}

func validateCloudFunctionTriggerContract(triggerType, triggerConfig string) error {
	if triggerType != models.CloudFunctionTriggerManual {
		return errors.New("云函数仅支持手动运行")
	}
	if strings.TrimSpace(triggerConfig) != "" {
		return errors.New("手动运行云函数不支持触发器配置")
	}
	return nil
}

func validateCloudFunctionResources(code string, params map[string]interface{}, timeout int) error {
	if len([]byte(code)) > maxCloudFunctionCodeBytes {
		return newCloudFunctionResourceError("CLOUD_FUNCTION_CODE_SIZE_EXCEEDED", fmt.Sprintf("云函数代码体积超限，最大 %d bytes", maxCloudFunctionCodeBytes))
	}
	timeout = normalizeCloudFunctionTimeout(timeout)
	if timeout > maxCloudFunctionTimeoutSeconds {
		return newCloudFunctionResourceError("CLOUD_FUNCTION_TIMEOUT_EXCEEDED", fmt.Sprintf("云函数超时时间超限，最大 %d 秒", maxCloudFunctionTimeoutSeconds))
	}
	if params != nil {
		data, err := json.Marshal(params)
		if err != nil {
			return newCloudFunctionResourceError("CLOUD_FUNCTION_PARAMS_INVALID", "云函数参数无法序列化")
		}
		if len(data) > maxCloudFunctionParamsBytes {
			return newCloudFunctionResourceError("CLOUD_FUNCTION_PARAMS_SIZE_EXCEEDED", fmt.Sprintf("云函数参数体积超限，最大 %d bytes", maxCloudFunctionParamsBytes))
		}
	}
	return nil
}

// UpdateCloudFunctionStatus 更新云函数状态
func UpdateCloudFunctionStatus(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudFunctionForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "云函数不存在"})
		return
	}

	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定状态"})
		return
	}

	if req.Status != "active" && req.Status != "inactive" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的状态值"})
		return
	}

	if err := cloudService.UpdateCloudFunctionStatus(item, req.Status); err != nil {
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_function",
			Action:   "status_change",
			TargetID: item.ID,
			Detail:   "更新云函数状态失败: " + item.Name + " -> " + req.Status,
			Success:  false,
			Error:    err.Error(),
		})
		if errors.Is(err, services.ErrCloudFunctionTriggerUnsupported) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "云函数仅支持手动运行"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "状态更新失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_function",
		Action:   "status_change",
		TargetID: item.ID,
		Detail:   "更新云函数状态: " + item.Name + " -> " + req.Status,
	})
	c.JSON(http.StatusOK, gin.H{"message": "状态更新成功"})
}
