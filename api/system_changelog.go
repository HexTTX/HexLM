/******************************************************************************
 *  File: api/system_changelog.go
 *  Description: HTTP API handlers for system, providing changelogFileItem and related types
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
	"encoding/json"
	"errors"
	"hexlm/config"
	"hexlm/database/models"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type changelogFileItem struct {
	ID      string              `json:"id"`
	Version string              `json:"version"`
	Date    string              `json:"date"`
	Tag     string              `json:"tag,omitempty"`
	Changes []models.ChangeItem `json:"changes"`
}

type changelogStatistics struct {
	Total   int `json:"total"`
	Feature int `json:"feature"`
	Fix     int `json:"fix"`
	Improve int `json:"improve"`
}

var (
	changelogFileMu           sync.Mutex
	errChangelogVersionExists = errors.New("changelog version already exists")
	errChangelogNotFound      = errors.New("changelog not found")
)

// GetChangelogFilePath 返回更新日志文件路径
func GetChangelogFilePath() string {
	return filepath.Join(config.GetDataDir(), "changelogs.json")
}

func getDefaultChangelogFilePath() string {
	return config.ResolveAssetPath("changelogs.json")
}

func loadChangelogFileItems() ([]changelogFileItem, error) {
	filePath := GetChangelogFilePath()
	data, err := os.ReadFile(filePath) // #nosec G304 -- changelog path is derived from the configured data directory
	if err == nil {
		if strings.TrimSpace(string(data)) == "" {
			return []changelogFileItem{}, nil
		}

		var items []changelogFileItem
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, err
		}
		return items, nil
	}

	if !os.IsNotExist(err) {
		return nil, err
	}

	data, err = os.ReadFile(getDefaultChangelogFilePath())
	if err == nil {
		if strings.TrimSpace(string(data)) == "" {
			return []changelogFileItem{}, nil
		}

		var items []changelogFileItem
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, err
		}
		return items, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	return migrateChangelogFileItemsFromDB()
}

func readChangelogFileItems() ([]changelogFileItem, error) {
	changelogFileMu.Lock()
	defer changelogFileMu.Unlock()

	return loadChangelogFileItems()
}

func modifyChangelogFileItems(modify func([]changelogFileItem) ([]changelogFileItem, error)) ([]changelogFileItem, error) {
	changelogFileMu.Lock()
	defer changelogFileMu.Unlock()

	items, err := loadChangelogFileItems()
	if err != nil {
		return nil, err
	}

	items, err = modify(items)
	if err != nil {
		return nil, err
	}

	if err := writeChangelogFileItems(items); err != nil {
		return nil, err
	}

	return items, nil
}

func migrateChangelogFileItemsFromDB() ([]changelogFileItem, error) {
	legacyItems, err := serviceProvider().SystemChangelog().LoadLegacyDBItems()
	if err != nil {
		return nil, err
	}

	items := make([]changelogFileItem, 0, len(legacyItems))
	for _, log := range legacyItems {
		items = append(items, changelogFileItem{
			ID:      log.ID,
			Version: log.Version,
			Date:    log.Date,
			Tag:     log.Tag,
			Changes: log.Changes,
		})
	}

	if err := writeChangelogFileItems(items); err != nil {
		return nil, err
	}

	return items, nil
}

func writeChangelogFileItems(items []changelogFileItem) error {
	if err := os.MkdirAll(config.GetDataDir(), 0750); err != nil {
		return err
	}

	normalizeChangelogLatestTag(items)

	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}

	data = append(data, '\n')
	tempFile, err := os.CreateTemp(config.GetDataDir(), ".changelogs-*.tmp")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	closed := false
	defer func() {
		if !closed {
			_ = tempFile.Close()
		}
		_ = os.Remove(tempPath)
	}()

	if err := tempFile.Chmod(0600); err != nil {
		return err
	}
	if _, err := tempFile.Write(data); err != nil {
		return err
	}
	if err := tempFile.Sync(); err != nil {
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	closed = true

	return os.Rename(tempPath, GetChangelogFilePath())
}

func normalizeChangelogLatestTag(items []changelogFileItem) {
	for i := range items {
		if items[i].Tag == "latest" && i != 0 {
			items[i].Tag = "stable"
		}
	}
}

func paginateChangelogItems(items []changelogFileItem, page, pageSize int) []changelogFileItem {
	page, pageSize = normalizeChangelogPagination(page, pageSize)

	if len(items) == 0 || page > (len(items)-1)/pageSize+1 {
		return []changelogFileItem{}
	}

	start := (page - 1) * pageSize
	end := len(items)
	if pageSize <= len(items)-start {
		end = start + pageSize
	}
	if end > len(items) {
		end = len(items)
	}

	return items[start:end]
}

func normalizeChangelogPagination(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	return page, pageSize
}

func summarizeChangelogItems(items []changelogFileItem) changelogStatistics {
	stats := changelogStatistics{Total: len(items)}
	for _, item := range items {
		for _, change := range item.Changes {
			switch change.Type {
			case "feature":
				stats.Feature++
			case "fix":
				stats.Fix++
			case "improve":
				stats.Improve++
			}
		}
	}
	return stats
}

// GetSystemChangelog 获取系统更新日志
func GetSystemChangelog(c *gin.Context) {
	items, err := readChangelogFileItems()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取更新日志失败"})
		return
	}

	normalizeChangelogLatestTag(items)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	page, pageSize = normalizeChangelogPagination(page, pageSize)
	pagedItems := paginateChangelogItems(items, page, pageSize)
	stats := summarizeChangelogItems(items)

	c.JSON(http.StatusOK, gin.H{
		"items":     pagedItems,
		"total":     stats.Total,
		"page":      page,
		"page_size": pageSize,
		"stats":     stats,
	})
}

// CreateChangelog 创建更新日志（需启用 changelog.manage）
func CreateChangelog(c *gin.Context) {
	if !IsChangelogManageEnabled() {
		c.JSON(http.StatusForbidden, gin.H{"error": "未启用更新日志编辑"})
		return
	}

	var req struct {
		Version string              `json:"version" binding:"required"`
		Date    string              `json:"date" binding:"required"`
		Tag     string              `json:"tag"`
		Changes []models.ChangeItem `json:"changes" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	newItem := changelogFileItem{
		ID:      uuid.NewString(),
		Version: req.Version,
		Date:    req.Date,
		Tag:     req.Tag,
		Changes: req.Changes,
	}

	_, err := modifyChangelogFileItems(func(items []changelogFileItem) ([]changelogFileItem, error) {
		for _, item := range items {
			if item.Version == req.Version {
				return nil, errChangelogVersionExists
			}
		}

		return append([]changelogFileItem{newItem}, items...), nil
	})
	if errors.Is(err, errChangelogVersionExists) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "版本号已存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败: 读写更新日志文件失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "system_changelog",
		Action:   "create",
		TargetID: newItem.ID,
		Detail:   "创建更新日志: " + newItem.Version,
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "发布成功",
		"id":      newItem.ID,
	})
}

// DeleteChangelog 删除更新日志（需启用 changelog.manage）
func DeleteChangelog(c *gin.Context) {
	if !IsChangelogManageEnabled() {
		c.JSON(http.StatusForbidden, gin.H{"error": "未启用更新日志编辑"})
		return
	}

	id := c.Param("id")
	deletedVersion := ""
	_, err := modifyChangelogFileItems(func(items []changelogFileItem) ([]changelogFileItem, error) {
		filtered := make([]changelogFileItem, 0, len(items))
		for _, item := range items {
			if item.ID != id {
				filtered = append(filtered, item)
			} else {
				deletedVersion = item.Version
			}
		}
		if deletedVersion == "" {
			return nil, errChangelogNotFound
		}

		return filtered, nil
	})
	if err != nil {
		if errors.Is(err, errChangelogNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "更新日志不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败: 读写更新日志文件失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "system_changelog",
		Action:   "delete",
		TargetID: id,
		Detail:   "删除更新日志: " + deletedVersion,
	})

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// GetDebugMode 返回当前是否允许编辑更新日志
func GetDebugMode(c *gin.Context) {
	enabled := IsChangelogManageEnabled()
	c.JSON(http.StatusOK, gin.H{
		"debug":   enabled,
		"enabled": enabled,
	})
}

// GetChangelogManageFilePath 返回更新日志管理开关文件路径
func GetChangelogManageFilePath() string {
	return config.ResolvePath(filepath.Join(config.GetDataDir(), "changelog.manage"))
}

// IsChangelogManageEnabled 判断是否启用更新日志管理
func IsChangelogManageEnabled() bool {
	_, err := os.Stat(GetChangelogManageFilePath())
	return err == nil
}

// IsDebugMode 判断是否为 debug 模式
// 通过环境变量 GIN_MODE 或 DEBUG 判断
func IsDebugMode() bool {
	ginMode := os.Getenv("GIN_MODE")
	debugEnv := os.Getenv("DEBUG")

	// 如果 GIN_MODE 不是 release，或者 DEBUG=true，则为开发模式
	return ginMode != "release" || debugEnv == "true"
}

// 系统版本信息（可通过编译时注入）
