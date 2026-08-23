/******************************************************************************
 *  File: api/cloud_storage.go
 *  Description: HTTP API handlers for cloud, providing CloudStorageListResponse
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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ========== 云存储 ==========

// CloudStorageListResponse 云存储列表响应
type CloudStorageListResponse struct {
	Total int64                 `json:"total"`
	Items []models.CloudStorage `json:"items"`
}

func requireCloudStorageAppScope(c *gin.Context, appID string) bool {
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定应用"})
		return false
	}
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return false
	}
	return true
}

// GetCloudStorageFiles 获取云存储文件列表
func GetCloudStorageFiles(c *gin.Context) {
	appID := c.Query("app_id")
	category := c.Query("category")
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

	if !requireCloudStorageAppScope(c, appID) {
		return
	}

	result, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).ListCloudStorageFiles(userID, services.CloudStorageFilters{
		AppID:    appID,
		Category: category,
		Keyword:  keyword,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, CloudStorageListResponse{Total: result.Total, Items: result.Items})
}

// GetCloudStorageStats 获取云存储统计
func GetCloudStorageStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)
	if !requireCloudStorageAppScope(c, appID) {
		return
	}

	stats, err := serviceProvider().CloudManagement().WithContext(c.Request.Context()).GetCloudStorageStats(userID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total_count": stats.TotalCount,
		"total_size":  stats.TotalSize,
	})
}

// DeleteCloudStorageFile 删除云存储文件
func DeleteCloudStorageFile(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudStorageFileForUser(id, userID)
	if err != nil {
		item, err = cloudService.GetCloudStorageFileForUserIncludingDeleted(id, userID)
		if err != nil || !item.DeletedAt.Valid {
			c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
			return
		}
	}
	if item.AppID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "云存储记录缺少应用范围"})
		return
	}
	if !verifyAppOwnership(c, item.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}

	cleanupService := serviceProvider().AppFileCleanup()
	var task *models.AppFileCleanupTask
	if item.DeletedAt.Valid {
		task, err = cleanupService.FindCloudStorageFileTask(item.ID)
	} else {
		task, err = cloudService.DeleteCloudStorageFileAndQueueCleanup(item)
	}
	if err != nil || task == nil {
		if kit.Logger != nil {
			kit.Logger.Error("保存云存储删除意图失败",
				zap.String("cloud_storage_id", item.ID),
				zap.Error(err),
			)
		}
		recordAdminOperation(c, adminOperationAuditInput{
			AppID:    item.AppID,
			Module:   "cloud_storage",
			Action:   "delete",
			TargetID: item.ID,
			Detail:   "删除云存储失败: " + item.Name,
			Error:    "delete_intent_failed",
		})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除记录失败"})
		return
	}
	_, processErr := cleanupService.ProcessTask(task.ID)
	if processErr != nil {
		recordAdminOperation(c, adminOperationAuditInput{AppID: item.AppID, Module: "cloud_storage", Action: "delete", TargetID: item.ID, Detail: "删除云存储清理失败: " + item.Name, Error: "cleanup_process_failed"})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除文件失败"})
		return
	}
	var storedTask models.AppFileCleanupTask
	if err := serviceProvider().DB().First(&storedTask, "id = ?", task.ID).Error; err != nil {
		recordAdminOperation(c, adminOperationAuditInput{AppID: item.AppID, Module: "cloud_storage", Action: "delete", TargetID: item.ID, Detail: "删除云存储清理状态未知: " + item.Name, Error: "cleanup_status_unavailable"})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除状态未知"})
		return
	}
	if storedTask.Status != models.AppFileCleanupStatusCompleted {
		recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: item.AppID, Module: "cloud_storage", Action: "delete", TargetID: item.ID, Detail: "删除云存储已排队清理: " + item.Name})
		c.JSON(http.StatusAccepted, gin.H{"message": "删除已受理，文件清理将在后台重试", "status": storedTask.Status})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "cloud_storage",
		Action:   "delete",
		TargetID: item.ID,
		Detail:   "删除云存储: " + item.Name,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

func removeCloudStorageFileFromDisk(item *models.CloudStorage) error {
	if item.Path == "" {
		return nil
	}

	storagePath, err := resolveCloudStoragePath(item.Path)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Warn("云存储文件路径越界，跳过磁盘删除",
				zap.String("cloud_storage_id", item.ID),
				zap.String("path_status", "unsafe"),
			)
		}
		return nil
	}

	if err := os.Remove(storagePath); err != nil && !os.IsNotExist(err) {
		if kit.Logger != nil {
			kit.Logger.Error("删除云存储文件失败",
				zap.String("cloud_storage_id", item.ID),
				zap.String("path_status", "safe"),
				zap.String("error_type", classifyFileOperationError(err)),
			)
		}
		return err
	}
	return nil
}

var errUnsafeCloudStoragePath = errors.New("unsafe cloud storage path")

// resolveCloudStorageRoot 获取云存储根目录的绝对 clean 路径。
func resolveCloudStorageRoot() (string, error) {
	baseDir := os.Getenv("STORAGE_PATH")
	if baseDir == "" {
		baseDir = "storage"
	}
	absBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absBaseDir), nil
}

// resolveCloudStoragePath 获取存储根目录内的安全文件路径。
func resolveCloudStoragePath(relativePath string) (string, error) {
	root, err := resolveCloudStorageRoot()
	if err != nil {
		return "", err
	}
	if !isSafeCloudStorageRelativePath(relativePath) {
		return "", errUnsafeCloudStoragePath
	}
	cleanPath := filepath.Clean(relativePath)
	resolved := filepath.Join(root, cleanPath)
	if _, err := safeCloudStorageRelativePath(root, resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

func isSafeCloudStorageRelativePath(path string) bool {
	if strings.TrimSpace(path) == "" || filepath.IsAbs(path) {
		return false
	}
	cleanPath := filepath.Clean(path)
	if cleanPath == "." || cleanPath == ".." {
		return false
	}
	for _, segment := range strings.FieldsFunc(path, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		if segment == ".." {
			return false
		}
	}
	return true
}

func safeCloudStorageRelativePath(root, path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, filepath.Clean(absPath))
	if err != nil {
		return "", err
	}
	if rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errUnsafeCloudStoragePath
	}
	return filepath.ToSlash(filepath.Clean(rel)), nil
}

func classifyFileOperationError(err error) string {
	switch {
	case os.IsPermission(err):
		return "permission"
	case os.IsNotExist(err):
		return "not_exist"
	default:
		return "other"
	}
}

// UpdateCloudStorage 更新云存储文件信息
func UpdateCloudStorage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	cloudService := serviceProvider().CloudManagement().WithContext(c.Request.Context())
	item, err := cloudService.GetCloudStorageFileForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}
	if item.AppID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "云存储记录缺少应用范围"})
		return
	}
	if !verifyAppOwnership(c, item.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}

	var req struct {
		Name     string `json:"name"`
		Category string `json:"category"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	updates := make(map[string]interface{})
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Category != "" {
		updates["category"] = req.Category
	}

	updated, err := cloudService.UpdateCloudStorageFile(item, updates)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    updated.AppID,
		Module:   "cloud_storage",
		Action:   "update",
		TargetID: updated.ID,
		Detail:   "更新云存储: " + updated.Name,
	})

	c.JSON(http.StatusOK, updated)
}

// SyncCloudStorage 同步云存储（刷新文件列表）
func SyncCloudStorage(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	if !requireCloudStorageAppScope(c, appID) {
		return
	}
	requestContext := c.Request.Context()
	if requestContext.Err() != nil {
		return
	}

	baseDir, err := resolveCloudStorageRoot()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "存储路径无效"})
		return
	}

	// 只扫描已授权应用的目录。
	scanDir, err := resolveCloudStoragePath(filepath.Join("apps", appID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "存储路径无效"})
		return
	}

	// 确保目录存在
	if _, err := os.Stat(scanDir); os.IsNotExist(err) {
		if requestContext.Err() != nil {
			return
		}
		recordSuccessfulAdminOperation(c, adminOperationAuditInput{
			AppID:  appID,
			Module: "cloud_storage",
			Action: "sync",
			Detail: "同步云存储: 目录不存在",
		})
		c.JSON(http.StatusOK, gin.H{
			"success":       true,
			"message":       "同步完成（目录不存在）",
			"synced_at":     time.Now(),
			"files_added":   0,
			"files_removed": 0,
		})
		return
	}

	var filesAdded, filesRemoved int64
	cloudService := serviceProvider().CloudManagement().WithContext(requestContext)
	scanStartedAt := time.Now()

	// 扫描目录中的文件
	var foundPaths []string
	if err := filepath.Walk(scanDir, func(path string, info os.FileInfo, err error) error {
		if err := requestContext.Err(); err != nil {
			return err
		}
		if err != nil {
			return fmt.Errorf("walk storage path: %w", err)
		}
		if info.IsDir() {
			return nil
		}

		relativePath, err := safeCloudStorageRelativePath(baseDir, path)
		if err != nil {
			if kit.Logger != nil {
				kit.Logger.Warn("同步云存储时跳过越界路径",
					zap.String("path_status", "unsafe"),
				)
			}
			return nil
		}
		foundPaths = append(foundPaths, relativePath)

		hash, err := calculateFileHash(path)
		if err != nil {
			return fmt.Errorf("calculate file hash: %w", err)
		}
		if err := requestContext.Err(); err != nil {
			return err
		}
		newFile := models.CloudStorage{
			AppID:    appID,
			UserID:   userID,
			Name:     info.Name(),
			Path:     relativePath,
			Type:     getFileType(info.Name()),
			Size:     info.Size(),
			Hash:     hash,
			Category: getCategoryFromExt(filepath.Ext(info.Name())),
		}
		added, err := cloudService.EnsureCloudStorageFile(&newFile)
		if err != nil {
			return fmt.Errorf("ensure cloud storage file: %w", err)
		}
		if added {
			filesAdded++
		}
		return nil
	}); err != nil {
		kit.Logger.Error("同步云存储失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "同步云存储失败"})
		return
	}

	pathSet := make(map[string]struct{}, len(foundPaths))
	for _, p := range foundPaths {
		pathSet[p] = struct{}{}
	}
	if requestContext.Err() != nil {
		return
	}
	filesRemoved, err = cloudService.ReconcileMissingCloudStorageFiles(userID, appID, pathSet, scanStartedAt)
	if err != nil {
		kit.Logger.Error("删除失效云存储记录失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "同步云存储失败"})
		return
	}

	if requestContext.Err() != nil {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:  appID,
		Module: "cloud_storage",
		Action: "sync",
		Detail: fmt.Sprintf("同步云存储: 新增 %d 个，移除 %d 个", filesAdded, filesRemoved),
	})

	c.JSON(http.StatusOK, gin.H{
		"success":       true,
		"message":       "同步完成",
		"synced_at":     time.Now(),
		"files_added":   filesAdded,
		"files_removed": filesRemoved,
	})
}

// calculateFileHash calculates a SHA-256 content digest.
func calculateFileHash(path string) (string, error) {
	file, err := os.Open(path) // #nosec G304 -- callers resolve cloud storage paths beneath the configured storage root
	if err != nil {
		return "", fmt.Errorf("open file: %w", err)
	}
	defer func() { _ = file.Close() }()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// getFileType 根据文件名获取 MIME 类型
func getFileType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	types := map[string]string{
		".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
		".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml",
		".pdf": "application/pdf", ".doc": "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		".xls":  "application/vnd.ms-excel",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		".zip":  "application/zip", ".rar": "application/x-rar-compressed",
		".mp4": "video/mp4", ".mp3": "audio/mpeg", ".wav": "audio/wav",
		".txt": "text/plain", ".json": "application/json", ".xml": "application/xml",
	}
	if t, ok := types[ext]; ok {
		return t
	}
	return "application/octet-stream"
}

// getCategoryFromExt 根据扩展名获取分类
func getCategoryFromExt(ext string) string {
	ext = strings.ToLower(ext)
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".bmp":
		return "image"
	case ".mp4", ".avi", ".mov", ".wmv", ".flv":
		return "video"
	case ".mp3", ".wav", ".flac", ".aac", ".ogg":
		return "audio"
	case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt":
		return "document"
	default:
		return "other"
	}
}
