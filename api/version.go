package api

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// VersionListResponse lists the versions of a line.
type VersionListResponse struct {
	Items []models.Version `json:"items"`
}

// PublishVersionRequest is the publish form. The manifest fields wait for the manifest format.
type PublishVersionRequest struct {
	VersionNumber string `json:"version_number"`
	VersionCode   int64  `json:"version_code"`
	Platform      string `json:"platform"`
	Title         string `json:"title"`
	Notes         string `json:"notes"`
}

// RevokeVersionResponse is a revoked version and how many live sessions ended with it.
type RevokeVersionResponse struct {
	Version       *models.Version `json:"version"`
	EndedSessions int             `json:"ended_sessions"`
}

const versionNotFoundMessage = "版本不存在"

// GetVersions lists the versions of a line the caller owns, largest version code first.
func GetVersions(c *gin.Context) {
	appID := c.Param("id")
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}
	versions, err := serviceProvider().Version().ListVersions(appID)
	if err != nil {
		kit.Logger.Error("list versions failed", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取版本列表失败"})
		return
	}
	c.JSON(http.StatusOK, VersionListResponse{Items: versions})
}

// PublishVersion publishes a version with a fresh key pair on a line the caller owns.
func PublishVersion(c *gin.Context) {
	appID := c.Param("id")
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}
	var req PublishVersionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	version, err := serviceProvider().Version().PublishVersion(appID, services.PublishVersionInput{
		VersionNumber: req.VersionNumber,
		VersionCode:   req.VersionCode,
		Platform:      req.Platform,
		Title:         req.Title,
		Notes:         req.Notes,
	}, time.Now())
	var inputErr *services.VersionInputError
	switch {
	case errors.As(err, &inputErr):
		c.JSON(http.StatusBadRequest, gin.H{"error": inputErr.Message})
		return
	case errors.Is(err, services.ErrVersionNumberTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "这个平台已有这个版本号"})
		return
	case err != nil:
		kit.Logger.Error("publish version failed", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "发布失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "app_version",
		Action:   "publish",
		TargetID: version.VersionID,
		Detail:   "发布版本: " + version.VersionNumber,
	})
	c.JSON(http.StatusOK, version)
}

// ownedVersion loads a version on a line the caller owns. A version on someone else's line
// reads as missing, so its existence does not leak.
func ownedVersion(c *gin.Context) (*models.Version, bool) {
	version, err := serviceProvider().Version().GetVersion(c.Param("id"))
	if err != nil && !errors.Is(err, services.ErrVersionNotFound) {
		kit.Logger.Error("load version failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
		return nil, false
	}
	if err != nil || !verifyAppOwnershipByAppID(c, version.AppID) {
		c.JSON(http.StatusNotFound, gin.H{"error": versionNotFoundMessage})
		return nil, false
	}
	return version, true
}

// RevokeVersion revokes an active version for good: new logins on it are refused and its live
// sessions end at once.
func RevokeVersion(c *gin.Context) {
	version, ok := ownedVersion(c)
	if !ok {
		return
	}
	revoked, ended, err := serviceProvider().Version().RevokeVersion(version.VersionID, time.Now())
	switch {
	case errors.Is(err, services.ErrVersionRevoked):
		c.JSON(http.StatusConflict, gin.H{"error": "该版本已吊销"})
		return
	case errors.Is(err, services.ErrVersionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": versionNotFoundMessage})
		return
	case err != nil:
		kit.Logger.Error("revoke version failed", zap.String("version_id", version.VersionID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "吊销失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    revoked.AppID,
		Module:   "app_version",
		Action:   "revoke",
		TargetID: revoked.VersionID,
		Detail:   fmt.Sprintf("吊销版本: %s，结束在线会话 %d 个", revoked.VersionNumber, ended),
	})
	c.JSON(http.StatusOK, RevokeVersionResponse{Version: revoked, EndedSessions: ended})
}

// DeleteVersion removes a revoked version and its keys.
func DeleteVersion(c *gin.Context) {
	version, ok := ownedVersion(c)
	if !ok {
		return
	}
	deleted, err := serviceProvider().Version().DeleteVersion(version.VersionID)
	switch {
	case errors.Is(err, services.ErrVersionNotRevoked):
		c.JSON(http.StatusConflict, gin.H{"error": "只有已吊销的版本才能删除"})
		return
	case errors.Is(err, services.ErrVersionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": versionNotFoundMessage})
		return
	case err != nil:
		kit.Logger.Error("delete version failed", zap.String("version_id", version.VersionID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    deleted.AppID,
		Module:   "app_version",
		Action:   "delete",
		TargetID: deleted.VersionID,
		Detail:   "删除版本: " + deleted.VersionNumber,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}
