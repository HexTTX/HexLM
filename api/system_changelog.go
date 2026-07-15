package api

import (
	"encoding/json"
	"hexlm/config"
	"hexlm/database/models"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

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
	return os.WriteFile(GetChangelogFilePath(), data, 0600)
}

func normalizeChangelogLatestTag(items []changelogFileItem) {
	for i := range items {
		if items[i].Tag == "latest" && i != 0 {
			items[i].Tag = "stable"
		}
	}
}

func paginateChangelogItems(items []changelogFileItem, page, pageSize int) []changelogFileItem {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}

	start := (page - 1) * pageSize
	if start >= len(items) {
		return []changelogFileItem{}
	}

	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}

	return items[start:end]
}

// GetSystemChangelog 获取系统更新日志
func GetSystemChangelog(c *gin.Context) {
	items, err := loadChangelogFileItems()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取更新日志失败"})
		return
	}

	normalizeChangelogLatestTag(items)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	pagedItems := paginateChangelogItems(items, page, pageSize)

	c.JSON(http.StatusOK, gin.H{
		"items":     pagedItems,
		"total":     len(items),
		"page":      page,
		"page_size": pageSize,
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

	items, err := loadChangelogFileItems()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败: 读取更新日志文件失败"})
		return
	}

	for _, item := range items {
		if item.Version == req.Version {
			c.JSON(http.StatusBadRequest, gin.H{"error": "版本号已存在"})
			return
		}
	}

	newItem := changelogFileItem{
		ID:      uuid.NewString(),
		Version: req.Version,
		Date:    req.Date,
		Tag:     req.Tag,
		Changes: req.Changes,
	}

	items = append([]changelogFileItem{newItem}, items...)
	if err := writeChangelogFileItems(items); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败: 写入更新日志文件失败"})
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
	items, err := loadChangelogFileItems()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败: 读取更新日志文件失败"})
		return
	}

	filtered := make([]changelogFileItem, 0, len(items))
	deletedVersion := ""
	for _, item := range items {
		if item.ID != id {
			filtered = append(filtered, item)
		} else {
			deletedVersion = item.Version
		}
	}

	if err := writeChangelogFileItems(filtered); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败: 写入更新日志文件失败"})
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
