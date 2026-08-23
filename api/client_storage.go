/******************************************************************************
 *  File: api/client_storage.go
 *  Description: HTTP API handlers for client, exposing ClientStorageSet, ClientStorageGet, ClientStorageDel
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

func clientStorageService() *services.ClientStorageService {
	return serviceProvider().ClientStorage()
}

func validClientStorageKey(key string) bool {
	return key != "" && len(key) <= 100
}

// ========== 用户云存储 API ==========

// ClientStorageSet 保存用户数据
func ClientStorageSet(c *gin.Context) {
	app := c.MustGet("app").(*models.App)
	user := c.MustGet("user").(*models.LicenseUser)

	var req struct {
		Key   string `json:"key" binding:"required,max=100"`
		Value string `json:"value" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	// 限流检查（每200ms 1次，突发20次）
	allowed, errMsg := checkSessionRateLimit(c, "storage_set", 200*time.Millisecond, 20)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	now := time.Now()
	result, err := clientStorageService().WithContext(c.Request.Context()).Set(services.ClientStorageSetInput{
		AppID:         app.AppID,
		LicenseUserID: user.UserID,
		Key:           req.Key,
		Value:         req.Value,
		Now:           now,
	})
	if err != nil {
		switch {
		case errors.Is(err, services.ErrClientStorageValueTooLarge):
			kit.DataSizeExceeded(c)
		case errors.Is(err, services.ErrClientStorageQuotaExceeded):
			kit.StorageQuotaExhausted(c)
		case errors.Is(err, services.ErrClientStorageKeyLimitExceeded):
			kit.StorageQuotaExhausted(c)
		default:
			kit.SystemError(c)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"key":        result.Key,
			"size":       result.Size,
			"updated_at": result.UpdatedAt,
		},
	})
}

// ClientStorageGet 读取用户数据
func ClientStorageGet(c *gin.Context) {
	app := c.MustGet("app").(*models.App)
	user := c.MustGet("user").(*models.LicenseUser)
	key := c.Param("key")

	if !validClientStorageKey(key) {
		kit.ParamError(c)
		return
	}

	result, err := clientStorageService().WithContext(c.Request.Context()).Get(app.AppID, user.UserID, key)
	if err != nil {
		if !errors.Is(err, services.ErrClientStorageNotFound) {
			kit.SystemError(c)
			return
		}
		kit.DataNotExist(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"key":        result.Key,
			"value":      result.Value,
			"size":       result.Size,
			"updated_at": result.UpdatedAt,
		},
	})
}

// ClientStorageDel 删除用户数据
func ClientStorageDel(c *gin.Context) {
	app := c.MustGet("app").(*models.App)
	user := c.MustGet("user").(*models.LicenseUser)
	key := c.Param("key")

	if !validClientStorageKey(key) {
		kit.ParamError(c)
		return
	}

	if err := clientStorageService().WithContext(c.Request.Context()).Delete(app.AppID, user.UserID, key); err != nil {
		if !errors.Is(err, services.ErrClientStorageNotFound) {
			kit.SystemError(c)
			return
		}
		kit.DataNotExist(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{"code": kit.CodeSuccess, "message": "删除成功"})
}

// ClientStorageList 列出用户所有存储键
func ClientStorageList(c *gin.Context) {
	app := c.MustGet("app").(*models.App)
	user := c.MustGet("user").(*models.LicenseUser)

	result, err := clientStorageService().WithContext(c.Request.Context()).List(app.AppID, user.UserID)
	if err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"items":      result.Items,
			"total":      len(result.Items),
			"total_size": result.TotalSize,
			"max_size":   result.MaxSize,
			"max_items":  result.MaxKeys,
		},
	})
}
