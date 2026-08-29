/******************************************************************************
 *  File: api/version.go
 *  Description: HTTP API handlers for version, providing VersionListResponse and related types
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
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func getVersionUploadDir() string {
	return config.GetVersionUploadDir()
}

func ensureVersionUploadDir() error {
	return os.MkdirAll(getVersionUploadDir(), 0750)
}

// 文件上传安全配置
const (
	MaxVersionFileSize                  = 500 * 1024 * 1024 // 500MB 最大文件大小
	MaxVersionUploadBodySize            = MaxVersionFileSize + 1<<20
	appVersionAlreadyExistsMessage      = "该版本号已存在"
	versionUploadPlatformInvalidMessage = "平台参数无效"
	versionInvalidFilenameMessage       = "无效的文件名"
	versionNotFoundMessage              = "版本不存在"
	versionKeyGenerationFailedMessage   = "生成版本密钥失败"
	versionRecordCreateFailedMessage    = "创建版本记录失败"
)

// 允许的文件扩展名白名单
var allowedVersionExtensions = map[string]bool{
	".zip":    true,
	".exe":    true,
	".msi":    true,
	".dmg":    true,
	".pkg":    true,
	".deb":    true,
	".rpm":    true,
	".apk":    true,
	".ipa":    true,
	".tar":    true,
	".tar.gz": true,
	".tgz":    true,
	".7z":     true,
}

var versionUploadVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,49}$`)

var allowedVersionUploadPlatforms = map[string]struct{}{
	"all":     {},
	"windows": {},
	"macos":   {},
	"linux":   {},
	"android": {},
	"ios":     {},
}

type versionUploadForm struct {
	file                                  multipart.File
	header                                *multipart.FileHeader
	version, title, description, platform string
	forceUpdate                           bool
	minVersion                            string
}

type versionUploadFileResult struct {
	fileSize int64
	fileHash string
	filePath string
	filename string
}

func readVersionUploadForm(c *gin.Context) (versionUploadForm, int, string) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return versionUploadForm{}, http.StatusRequestEntityTooLarge, ""
		}
		return versionUploadForm{}, http.StatusBadRequest, "请选择要上传的文件"
	}
	form := versionUploadForm{file: file, header: header, version: c.PostForm("version"), title: c.PostForm("title"), description: c.PostForm("description"), platform: c.PostForm("platform"), forceUpdate: c.PostForm("force_update") == "true", minVersion: c.PostForm("min_version")}
	if header.Size > MaxVersionFileSize {
		return form, http.StatusBadRequest, "文件大小超过限制（最大500MB）"
	}
	if !isSafeExtension(header.Filename) {
		return form, http.StatusBadRequest, "不支持的文件类型"
	}
	if filepath.Base(header.Filename) != header.Filename {
		return form, http.StatusBadRequest, versionInvalidFilenameMessage
	}
	if form.version == "" {
		return form, http.StatusBadRequest, "版本号不能为空"
	}
	if !isSafeVersionUploadVersion(form.version) {
		return form, http.StatusBadRequest, "版本号格式无效"
	}
	if form.platform == "" {
		form.platform = "all"
	}
	if !isAllowedVersionUploadPlatform(form.platform) {
		return form, http.StatusBadRequest, versionUploadPlatformInvalidMessage
	}
	return form, 0, ""
}

func storeVersionUploadFile(form versionUploadForm, appID string) (versionUploadFileResult, error) {
	hasher := sha256.New()
	fileSize, err := io.Copy(hasher, form.file)
	if err != nil {
		return versionUploadFileResult{}, fmt.Errorf("file hash: %w", err)
	}
	seeker, ok := form.file.(interface {
		Seek(int64, int) (int64, error)
	})
	if !ok {
		return versionUploadFileResult{}, errors.New("file is not seekable")
	}
	if _, err := seeker.Seek(0, 0); err != nil {
		return versionUploadFileResult{}, fmt.Errorf("reset file: %w", err)
	}
	if err := ensureVersionUploadDir(); err != nil {
		return versionUploadFileResult{}, fmt.Errorf("create upload directory: %w", err)
	}
	appDir := filepath.Join(getVersionUploadDir(), appID)
	if err := os.MkdirAll(appDir, 0750); err != nil {
		return versionUploadFileResult{}, fmt.Errorf("create app directory: %w", err)
	}
	ext := filepath.Ext(form.header.Filename)
	filename := fmt.Sprintf("%s_%s_%d%s", form.version, form.platform, time.Now().Unix(), ext)
	filePath := filepath.Join(appDir, filename)
	if !isPathWithinDirectory(appDir, filePath) {
		return versionUploadFileResult{}, errors.New("invalid upload path")
	}
	dst, err := os.Create(filePath) // #nosec G304 -- metadata and final path containment are validated above
	if err != nil {
		return versionUploadFileResult{}, fmt.Errorf("create destination: %w", err)
	}
	_, copyErr := io.Copy(dst, form.file)
	closeErr := dst.Close()
	if copyErr != nil {
		return versionUploadFileResult{}, fmt.Errorf("save file: %w", copyErr)
	}
	if closeErr != nil {
		return versionUploadFileResult{}, fmt.Errorf("close file: %w", closeErr)
	}
	return versionUploadFileResult{fileSize: fileSize, fileHash: hex.EncodeToString(hasher.Sum(nil)), filePath: filePath, filename: filename}, nil
}

// isSafeExtension 检查文件扩展名是否安全
func isSafeExtension(filename string) bool {
	// 获取扩展名并转为小写
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		return false
	}

	// 检查是否在白名单中
	if allowedVersionExtensions[ext] {
		return true
	}

	// 检查双扩展名（如 .tar.gz）
	if strings.HasSuffix(strings.ToLower(filename), ".tar.gz") {
		return true
	}

	return false
}

func isSafeVersionUploadVersion(version string) bool {
	return versionUploadVersionPattern.MatchString(version)
}

func isAllowedVersionUploadPlatform(platform string) bool {
	_, allowed := allowedVersionUploadPlatforms[platform]
	return allowed
}

func isAllowedVersionStatus(status string) bool {
	return status == models.AppVersionStatusActive || status == models.AppVersionStatusInactive
}

func isPathWithinDirectory(directory, path string) bool {
	relativePath, err := filepath.Rel(directory, path)
	if err != nil {
		return false
	}

	return !filepath.IsAbs(relativePath) && relativePath != ".." && !strings.HasPrefix(relativePath, ".."+string(filepath.Separator))
}

func clearVersionCaches(version *models.AppVersion) {
	if version.VersionKey != "" {
		core.InvalidateVersionKeyCache(version.AppID, version.VersionKey)
	}
	core.InvalidateVersionIDCache(version.AppID, version.Version)
}

// ========== DTO ==========

type VersionListResponse struct {
	Total int64               `json:"total"`
	Items []models.AppVersion `json:"items"`
}

type CreateVersionRequest struct {
	Version     string `json:"version"`      // 版本号 如 1.2.3
	VersionCode int    `json:"version_code"` // 版本代码 如 123
	Title       string `json:"title"`        // 更新标题
	Description string `json:"description"`  // 更新说明
	Platform    string `json:"platform"`     // 平台 all/windows/macos/linux/android/ios
	ForceUpdate bool   `json:"force_update"` // 是否强制更新
	MinVersion  string `json:"min_version"`  // 最低兼容版本
	// 直链模式
	DownloadURL string `json:"download_url"` // 下载直链
	FileSize    int64  `json:"file_size"`    // 文件大小（直链模式需手动填写）
	FileHash    string `json:"file_hash"`    // 文件哈希（直链模式可选）
}

type UpdateVersionRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Platform    *string `json:"platform"`
	ForceUpdate *bool   `json:"force_update"`
	MinVersion  *string `json:"min_version"`
	DownloadURL *string `json:"download_url"`
	FileSize    *int64  `json:"file_size"`
	FileHash    *string `json:"file_hash"`
	Status      *string `json:"status"`
	VersionKey  *string `json:"version_key"` // 版本密钥，可编辑
}

type SortVersionsRequest struct {
	Orders []struct {
		ID        string `json:"id"`
		SortOrder int    `json:"sort_order"`
	} `json:"orders"`
}

// ========== API ==========

// GetVersions 获取版本列表
func GetVersions(c *gin.Context) {
	appID := c.Param("id") // 从路由参数获取 app_id
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少应用ID"})
		return
	}

	userID, _ := getUserID(c)
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}

	// 分页参数
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	platform := c.Query("platform")
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	versionService := serviceProvider().AppVersion()
	versions, total, err := versionService.ListVersions(services.AppVersionListParams{
		AppID:    appID,
		UserID:   userID,
		Platform: platform,
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		kit.Logger.Error("查询版本列表失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	c.JSON(http.StatusOK, VersionListResponse{
		Total: total,
		Items: versions,
	})
}

// GetVersion 获取单个版本详情
func GetVersion(c *gin.Context) {
	versionID := c.Param("id")
	userID, _ := getUserID(c)

	versionService := serviceProvider().AppVersion()
	version, err := versionService.GetVersionForUser(versionID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": versionNotFoundMessage})
		return
	}

	c.JSON(http.StatusOK, version)
}

// CreateVersion 创建版本（直链模式）
func CreateVersion(c *gin.Context) {
	appID := c.Param("id") // 路由参数是 :id
	userID, _ := getUserID(c)

	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}

	var req CreateVersionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 验证必填字段
	if req.Version == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "版本号不能为空"})
		return
	}
	if !isSafeVersionUploadVersion(req.Version) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "版本号格式无效"})
		return
	}

	// 检查版本号是否已存在
	versionService := serviceProvider().AppVersion()
	exists, err := versionService.VersionExists(appID, req.Version)
	if err != nil {
		kit.Logger.Error("检查版本号失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}
	if exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": appVersionAlreadyExistsMessage})
		return
	}

	// 自动生成 VersionCode
	versionCode := req.VersionCode
	if versionCode == 0 {
		versionCode = parseVersionToCode(req.Version)
	}

	// 默认平台
	platform := req.Platform
	if platform == "" {
		platform = "all"
	}
	if !isAllowedVersionUploadPlatform(platform) {
		c.JSON(http.StatusBadRequest, gin.H{"error": versionUploadPlatformInvalidMessage})
		return
	}

	// 生成版本密钥
	versionKey, err := kit.GenerateRandomKey(32)
	if err != nil {
		kit.Logger.Error(versionKeyGenerationFailedMessage, zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": versionKeyGenerationFailedMessage})
		return
	}

	now := time.Now()
	version := models.AppVersion{
		AppID:       appID,
		UserID:      userID,
		Version:     req.Version,
		VersionCode: versionCode,
		Title:       req.Title,
		Description: req.Description,
		DownloadURL: req.DownloadURL,
		FileSize:    req.FileSize,
		FileHash:    req.FileHash,
		ForceUpdate: req.ForceUpdate,
		MinVersion:  req.MinVersion,
		Platform:    platform,
		Status:      models.AppVersionStatusActive,
		VersionKey:  versionKey,
		PublishedAt: &now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := versionService.CreateVersion(&version); err != nil {
		if errors.Is(err, services.ErrAppVersionAlreadyExists) {
			c.JSON(http.StatusBadRequest, gin.H{"error": appVersionAlreadyExistsMessage})
			return
		}
		kit.Logger.Error("创建版本失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}

	kit.Logger.Info("创建版本成功",
		zap.String("app_id", appID),
		zap.String("version", req.Version))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "app_version",
		Action:   "create",
		TargetID: version.ID,
		Detail:   "创建版本: " + req.Version,
	})

	c.JSON(http.StatusOK, version)
}

// UploadVersion 上传版本文件
func UploadVersion(c *gin.Context) {
	appID := c.Param("id") // 路由参数是 :id
	userID, _ := getUserID(c)

	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}

	form, status, message := readVersionUploadForm(c)
	if status != 0 {
		if status == http.StatusRequestEntityTooLarge {
			c.Status(status)
		} else {
			c.JSON(status, gin.H{"error": message})
		}
		return
	}
	defer func() { _ = form.file.Close() }()
	versionNum, platform := form.version, form.platform

	// 检查版本号是否已存在
	versionService := serviceProvider().AppVersion()
	exists, err := versionService.VersionExists(appID, versionNum)
	if err != nil {
		kit.Logger.Error("检查版本号失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": versionRecordCreateFailedMessage})
		return
	}
	if exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": appVersionAlreadyExistsMessage})
		return
	}

	stored, err := storeVersionUploadFile(form, appID)
	if err != nil {
		kit.Logger.Error("保存版本文件失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件保存失败"})
		return
	}
	fileSize, fileHash, filePath, filename := stored.fileSize, stored.fileHash, stored.filePath, stored.filename

	// 生成下载URL
	downloadURL := fmt.Sprintf("/api/admin/versions/download/%s/%s", appID, filename)

	// 自动生成 VersionCode
	versionCode := parseVersionToCode(versionNum)

	// 生成版本密钥
	versionKey, err := kit.GenerateRandomKey(32)
	if err != nil {
		kit.Logger.Error(versionKeyGenerationFailedMessage, zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": versionKeyGenerationFailedMessage})
		return
	}

	now := time.Now()
	version := models.AppVersion{
		AppID:       appID,
		UserID:      userID,
		Version:     versionNum,
		VersionCode: versionCode,
		Title:       form.title,
		Description: form.description,
		DownloadURL: downloadURL,
		FileSize:    fileSize,
		FileHash:    fileHash,
		ForceUpdate: form.forceUpdate,
		MinVersion:  form.minVersion,
		Platform:    platform,
		Status:      models.AppVersionStatusActive,
		VersionKey:  versionKey,
		PublishedAt: &now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := versionService.CreateVersion(&version); err != nil {
		if removeErr := os.Remove(filePath); removeErr != nil && !os.IsNotExist(removeErr) {
			kit.Logger.Warn("创建版本记录失败后的文件清理失败", zap.Error(removeErr))
		}
		kit.Logger.Error(versionRecordCreateFailedMessage, zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": versionRecordCreateFailedMessage})
		return
	}

	kit.Logger.Info("上传版本成功",
		zap.String("app_id", appID),
		zap.String("version", versionNum),
		zap.Int64("file_size", fileSize))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "app_version",
		Action:   "upload",
		TargetID: version.ID,
		Detail:   "上传版本: " + versionNum,
	})

	c.JSON(http.StatusOK, version)
}

// DownloadVersion 下载版本文件
func DownloadVersion(c *gin.Context) {
	appID := c.Param("app_id")
	filename := c.Param("filename")
	userID, err := getUserID(c)
	if err != nil || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未授权"})
		return
	}

	// 安全检查：防止路径遍历攻击
	// 1. 检查是否包含路径遍历字符
	if strings.Contains(filename, "..") || strings.ContainsAny(filename, "/\\") {
		c.JSON(http.StatusBadRequest, gin.H{"error": versionInvalidFilenameMessage})
		return
	}

	// 2. 使用 filepath.Base 获取干净的文件名
	safeFilename := filepath.Base(filename)
	if safeFilename != filename {
		c.JSON(http.StatusBadRequest, gin.H{"error": versionInvalidFilenameMessage})
		return
	}

	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}
	downloadURL := fmt.Sprintf("/api/admin/versions/download/%s/%s", appID, safeFilename)
	if _, err := serviceProvider().AppVersion().FindLocalDownloadForUser(userID, appID, downloadURL); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}

	// 3. 构建完整路径
	baseDir := getVersionUploadDir()
	filePath := filepath.Join(baseDir, appID, safeFilename)

	// 4. 验证最终路径是否在预期目录内
	absBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器错误"})
		return
	}
	absFilePath, err := filepath.Abs(filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器错误"})
		return
	}

	// 5. 确保解析后的路径仍在预期目录内
	if !strings.HasPrefix(absFilePath, absBaseDir+string(filepath.Separator)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此文件"})
		return
	}

	// 检查文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}

	c.FileAttachment(filePath, safeFilename)
}

// UpdateVersion 更新版本信息
func UpdateVersion(c *gin.Context) {
	versionID := c.Param("id")
	userID, _ := getUserID(c)

	versionService := serviceProvider().AppVersion()
	version, err := versionService.GetVersionForUser(versionID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": versionNotFoundMessage})
		return
	}

	var req UpdateVersionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	updates, validationMessage := buildVersionUpdates(req, time.Now())
	if validationMessage != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": validationMessage})
		return
	}

	if err := versionService.UpdateVersion(version, updates); err != nil {
		kit.Logger.Error("更新版本失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	clearVersionCaches(version)

	reloadedVersion, err := versionService.ReloadVersion(versionID)
	if err == nil {
		version = reloadedVersion
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    version.AppID,
		Module:   "app_version",
		Action:   "update",
		TargetID: version.ID,
		Detail:   "更新版本: " + version.Version,
	})
	c.JSON(http.StatusOK, version)
}

func buildVersionUpdates(req UpdateVersionRequest, now time.Time) (map[string]interface{}, string) {
	if message := validateVersionUpdateEnums(req); message != "" {
		return nil, message
	}

	updates := map[string]interface{}{"updated_at": now}
	copyVersionUpdateFields(updates, req)
	return updates, ""
}

func validateVersionUpdateEnums(req UpdateVersionRequest) string {
	if req.Platform != nil && !isAllowedVersionUploadPlatform(*req.Platform) {
		return versionUploadPlatformInvalidMessage
	}
	if req.Status != nil && !isAllowedVersionStatus(*req.Status) {
		return "状态参数无效"
	}
	return ""
}

func copyVersionUpdateFields(updates map[string]interface{}, req UpdateVersionRequest) {
	if req.Title != nil {
		updates["title"] = *req.Title
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Platform != nil {
		updates["platform"] = *req.Platform
	}
	if req.ForceUpdate != nil {
		updates["force_update"] = *req.ForceUpdate
	}
	if req.MinVersion != nil {
		updates["min_version"] = *req.MinVersion
	}
	if req.DownloadURL != nil {
		updates["download_url"] = *req.DownloadURL
	}
	if req.FileSize != nil {
		updates["file_size"] = *req.FileSize
	}
	if req.FileHash != nil {
		updates["file_hash"] = *req.FileHash
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if req.VersionKey != nil {
		updates["version_key"] = *req.VersionKey
	}
}

// ToggleVersionStatus 切换版本状态
func ToggleVersionStatus(c *gin.Context) {
	versionID := c.Param("id")
	userID, _ := getUserID(c)

	versionService := serviceProvider().AppVersion()
	version, err := versionService.GetVersionForUser(versionID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": versionNotFoundMessage})
		return
	}

	newStatus := models.AppVersionStatusActive
	if version.Status == models.AppVersionStatusActive {
		newStatus = models.AppVersionStatusInactive
	}

	if err := versionService.UpdateVersion(version, map[string]interface{}{
		"status":     newStatus,
		"updated_at": time.Now(),
	}); err != nil {
		kit.Logger.Error("切换版本状态失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
		return
	}

	// 清除版本密钥和版本 ID 缓存（用于配置签名）。
	clearVersionCaches(version)

	version.Status = newStatus
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    version.AppID,
		Module:   "app_version",
		Action:   "status_change",
		TargetID: version.ID,
		Detail:   "更新版本状态: " + version.Version + " -> " + newStatus,
	})
	c.JSON(http.StatusOK, version)
}

// DeleteVersion 删除版本
func DeleteVersion(c *gin.Context) {
	versionID := c.Param("id")
	userID, _ := getUserID(c)

	versionService := serviceProvider().AppVersion()
	version, err := versionService.GetVersionForUser(versionID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": versionNotFoundMessage})
		return
	}

	// 软删除
	if err := versionService.DeleteVersion(version); err != nil {
		kit.Logger.Error("删除版本失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}

	// 数据库删除成功后再清理本地文件，避免数据库失败时留下不可下载的活动版本。
	if strings.HasPrefix(version.DownloadURL, "/api/admin/versions/download/") {
		relativePath := strings.TrimPrefix(version.DownloadURL, "/api/admin/versions/download/")
		parts := strings.Split(relativePath, "/")
		if len(parts) == 2 && parts[0] == version.AppID {
			filePath := filepath.Join(getVersionUploadDir(), version.AppID, parts[1])
			if removeErr := os.Remove(filePath); removeErr != nil && !os.IsNotExist(removeErr) {
				kit.Logger.Warn("删除版本后的文件清理失败", zap.Error(removeErr))
			}
		}
	}

	clearVersionCaches(version)

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    version.AppID,
		Module:   "app_version",
		Action:   "delete",
		TargetID: version.ID,
		Detail:   "删除版本: " + version.Version,
	})

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// SortVersions 更新版本排序
func SortVersions(c *gin.Context) {
	var req SortVersionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if len(req.Orders) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "排序数据不能为空"})
		return
	}

	userID, _ := getUserID(c)
	versionService := serviceProvider().AppVersion()
	orders := make([]services.AppVersionSortOrder, 0, len(req.Orders))
	for _, order := range req.Orders {
		orders = append(orders, services.AppVersionSortOrder{
			ID:        order.ID,
			SortOrder: order.SortOrder,
		})
	}

	if err := versionService.UpdateVersionSortBatch(userID, orders, time.Now()); err != nil {
		if errors.Is(err, services.ErrAppVersionSortMixedApps) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "只能对同一应用下的版本进行排序"})
			return
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "存在无权访问或不存在的版本"})
			return
		}
		kit.Logger.Error("更新版本排序失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新排序失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "app_version",
		Action: "sort",
		Detail: fmt.Sprintf("更新版本排序: %d 项", len(orders)),
	})

	c.JSON(http.StatusOK, gin.H{"message": "排序更新成功"})
}

// ========== 辅助函数 ==========

// parseVersionToCode 将版本号转换为版本代码
// 例如: "1.2.3" -> 10203, "2.0.0" -> 20000
func parseVersionToCode(version string) int {
	parts := strings.Split(version, ".")
	code := 0
	for i, p := range parts {
		n, _ := strconv.Atoi(p)
		if i < 3 {
			code = code*100 + n
		}
	}
	// 补齐位数
	if len(parts) == 1 {
		code *= 10000
	} else if len(parts) == 2 {
		code *= 100
	}
	return code
}
