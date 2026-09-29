/******************************************************************************
 *  File: api/shop_announcement.go
 *  Description: HTTP API handlers for shop / announcement, providing UpdateAppShopAnnouncementRequest and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	shopAnnouncementReadError      = "读取商城公告失败"
	shopAnnouncementImageSizeError = "图片大小超过限制（最大5MB）"
	shopAnnouncementImageSaveError = "图片保存失败"
)

// GetAppShopAnnouncement 读取应用商城公告配置（管理端）。
func GetAppShopAnnouncement(c *gin.Context) {
	appID := c.Param("id")
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}
	configRow, err := serviceProvider().ShopAnnouncement().GetShopAnnouncement(appID)
	if err != nil {
		kit.Logger.Error(shopAnnouncementReadError, zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": shopAnnouncementReadError})
		return
	}
	c.JSON(http.StatusOK, configRow)
}

// UpdateAppShopAnnouncementRequest 全量覆盖保存请求。
type UpdateAppShopAnnouncementRequest struct {
	Enabled        bool   `json:"enabled"`
	Title          string `json:"title"`
	Content        string `json:"content"`
	ContactEnabled bool   `json:"contact_enabled"`
	ContactMode    string `json:"contact_mode"`
	ContactLabel   string `json:"contact_label"`
	ContactValue   string `json:"contact_value"`
}

// UpdateAppShopAnnouncement 保存应用商城公告配置（管理端，覆盖写）。
func UpdateAppShopAnnouncement(c *gin.Context) {
	appID := c.Param("id")
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	var req UpdateAppShopAnnouncementRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	userID, _ := getUserID(c)
	configRow := models.ShopAnnouncement{
		AppID:          appID,
		Enabled:        req.Enabled,
		Title:          req.Title,
		Content:        req.Content,
		ContactEnabled: req.ContactEnabled,
		ContactMode:    req.ContactMode,
		ContactLabel:   req.ContactLabel,
		ContactValue:   req.ContactValue,
		UpdatedBy:      userID,
	}

	saved, err := serviceProvider().ShopAnnouncement().SaveShopAnnouncement(configRow)
	if err != nil {
		if errors.Is(err, services.ErrShopAnnouncementInvalidConfig) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "公告内容或联系方式无效"})
			return
		}
		kit.Logger.Error("保存商城公告失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "shop_announcement",
		Action:   "update",
		TargetID: appID,
		Detail:   shopAnnouncementAuditDetail(saved),
	})

	c.JSON(http.StatusOK, saved)
}

func shopAnnouncementAuditDetail(configRow models.ShopAnnouncement) string {
	if configRow.Enabled {
		return "保存商城公告: 已启用"
	}
	return "保存商城公告: 已停用"
}

// GetShopAnnouncementPublicResponse 公开商城公告响应；Content 为服务端清洗后的受限 HTML。
type GetShopAnnouncementPublicResponse struct {
	Enabled        bool   `json:"enabled"`
	Title          string `json:"title"`
	Content        string `json:"content"` // 服务端清洗后的受限 HTML
	ContactEnabled bool   `json:"contact_enabled"`
	ContactMode    string `json:"contact_mode"`
	ContactLabel   string `json:"contact_label"`
	ContactValue   string `json:"contact_value"`
}

// GetShopAnnouncementPublic 公开商城公告读取接口（游客，无认证）。
// 未启用或无有效内容时返回 enabled:false 空结构，不返回草稿内容。
func GetShopAnnouncementPublic(c *gin.Context) {
	writeShopSensitiveResponseHeaders(c)
	app, status, errBody := getShopAccessibleAppByRef(c.Query("shop_key"), c.Query("app_id"))
	if errBody != nil {
		c.JSON(status, errBody)
		return
	}

	configRow, err := serviceProvider().ShopAnnouncement().GetShopAnnouncement(app.AppID)
	if err != nil {
		kit.Logger.Error(shopAnnouncementReadError, zap.String("app_id", app.AppID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取公告失败"})
		return
	}

	response := GetShopAnnouncementPublicResponse{Enabled: false}
	if !configRow.Enabled {
		c.JSON(http.StatusOK, response)
		return
	}

	hasContent := services.HasShopAnnouncementContent(configRow.Content)
	hasContact := configRow.ContactEnabled && configRow.ContactValue != ""
	if !hasContent && !hasContact {
		c.JSON(http.StatusOK, response)
		return
	}

	response = GetShopAnnouncementPublicResponse{
		Enabled:        true,
		Title:          configRow.Title,
		Content:        configRow.Content,
		ContactEnabled: hasContact,
		ContactMode:    configRow.ContactMode,
		ContactLabel:   configRow.ContactLabel,
		ContactValue:   configRow.ContactValue,
	}
	c.JSON(http.StatusOK, response)
}

// 商城公告客服图上传约束。
const (
	MaxShopAnnouncementQRFileSize     = 5 * 1024 * 1024 // 5MB
	MaxShopAnnouncementQRBodySize     = MaxShopAnnouncementQRFileSize + 1<<20
	shopAnnouncementAssetCacheControl = "public, max-age=300"
)

// allowedShopAnnouncementImageExtensions 客服图扩展名白名单。
var allowedShopAnnouncementImageExtensions = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".webp": true,
}

func getShopAnnouncementUploadDir() string {
	return config.ResolvePath(filepath.Join("uploads", "shop-announcements"))
}

// UploadShopAnnouncementQR 上传商城公告客服扫一扫图片（管理端，仅 upload 模式使用）。
// 文件名由服务端随机生成，按应用隔离目录，返回可公开访问的相对 URL。
func UploadShopAnnouncementQR(c *gin.Context) {
	appID := c.Param("id")
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要上传的图片"})
		return
	}
	defer func() { _ = file.Close() }()

	if header.Size > MaxShopAnnouncementQRFileSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopAnnouncementImageSizeError})
		return
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !allowedShopAnnouncementImageExtensions[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅支持 png/jpg/jpeg/webp 图片"})
		return
	}

	// 读取内容并按魔数校验真实类型，不信任扩展名。
	imageData, err := io.ReadAll(io.LimitReader(file, MaxShopAnnouncementQRFileSize+1))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "图片处理失败"})
		return
	}
	if int64(len(imageData)) > MaxShopAnnouncementQRFileSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": shopAnnouncementImageSizeError})
		return
	}
	if !isShopAnnouncementAllowedImage(imageData) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "图片内容无效"})
		return
	}

	appDir := filepath.Join(getShopAnnouncementUploadDir(), appID)
	if err := os.MkdirAll(appDir, 0750); err != nil {
		kit.Logger.Error("创建商城公告上传目录失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建上传目录失败"})
		return
	}

	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		kit.Logger.Error("生成文件名失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件保存失败"})
		return
	}
	filename := fmt.Sprintf("qr_%d_%s%s", time.Now().Unix(), hex.EncodeToString(randomBytes), ext)
	filePath := filepath.Join(appDir, filename)
	if !isPathWithinDirectory(appDir, filePath) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的上传路径"})
		return
	}

	dst, err := os.Create(filePath) // #nosec G304 -- path is server-generated and containment validated above
	if err != nil {
		kit.Logger.Error("保存图片失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": shopAnnouncementImageSaveError})
		return
	}
	if _, err := dst.Write(imageData); err != nil {
		_ = dst.Close()
		_ = os.Remove(filePath)
		kit.Logger.Error("写入图片失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": shopAnnouncementImageSaveError})
		return
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(filePath)
		kit.Logger.Error("关闭图片文件失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": shopAnnouncementImageSaveError})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "shop_announcement",
		Action:   "upload_qr",
		TargetID: appID,
		Detail:   fmt.Sprintf("上传商城公告客服图片: %s", filename),
	})

	c.JSON(http.StatusOK, gin.H{
		"url":      services.ShopAnnouncementAssetURLPrefix + appID + "/" + filename,
		"filename": filename,
	})
}

// isShopAnnouncementAllowedImage 按魔数校验图片真实类型。
func isShopAnnouncementAllowedImage(data []byte) bool {
	if len(data) < 12 {
		return false
	}
	// PNG: 89 50 4E 47
	if data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' {
		return true
	}
	// JPEG: FF D8 FF
	if data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return true
	}
	// WebP: RIFF....WEBP
	if string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return true
	}
	return false
}

// GetShopAnnouncementAssetPublic 公开读取客服扫一扫图片（游客，无认证）。
// 仅允许读取上传目录内应用子目录下的白名单扩展名文件。
func GetShopAnnouncementAssetPublic(c *gin.Context) {
	appID := c.Param("app_id")
	filename := c.Param("filename")
	if appID == "" || filename == "" || strings.Contains(appID, "/") || strings.Contains(appID, "\\") ||
		strings.Contains(filename, "/") || strings.Contains(filename, "\\") || filename == "." || filename == ".." {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	ext := strings.ToLower(filepath.Ext(filename))
	if !allowedShopAnnouncementImageExtensions[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的文件类型"})
		return
	}

	filePath := filepath.Join(getShopAnnouncementUploadDir(), appID, filename)
	baseDir := filepath.Join(getShopAnnouncementUploadDir(), appID)
	if !isPathWithinDirectory(baseDir, filePath) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文件路径"})
		return
	}

	file, err := os.Open(filePath) // #nosec G304 -- path segments validated above
	if err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "图片不存在"})
			return
		}
		kit.Logger.Error("读取商城公告图片失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取图片失败"})
		return
	}
	defer func() { _ = file.Close() }()

	stat, err := file.Stat()
	if err != nil || stat.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "图片不存在"})
		return
	}

	contentType := shopAnnouncementImageContentType(ext)
	c.Header("Cache-Control", shopAnnouncementAssetCacheControl)
	c.Header("Content-Type", contentType)
	http.ServeContent(c.Writer, c.Request, filename, stat.ModTime(), file)
}

func shopAnnouncementImageContentType(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}

// isPathWithinDirectory reports whether path stays inside directory once both are cleaned.
func isPathWithinDirectory(directory, path string) bool {
	relativePath, err := filepath.Rel(directory, path)
	if err != nil {
		return false
	}
	return !filepath.IsAbs(relativePath) && relativePath != ".." && !strings.HasPrefix(relativePath, ".."+string(filepath.Separator))
}
