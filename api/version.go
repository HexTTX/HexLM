package api

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// VersionListResponse lists the versions of a line with the fingerprint of the line's code signing
// key, empty when it has none, which tells the versions that can still take a manifest.
type VersionListResponse struct {
	Items      []models.Version `json:"items"`
	CodeSignFP string           `json:"code_sign_fp"`
}

// PublishVersionRequest is the publish form. The package details come later with the signed
// manifest, since the build embeds the key pair publishing makes.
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
	service := serviceProvider().Version()
	versions, err := service.ListVersions(appID)
	if err == nil {
		var fingerprint string
		if fingerprint, err = service.LineCodeSignFP(appID); err == nil {
			c.JSON(http.StatusOK, VersionListResponse{Items: versions, CodeSignFP: fingerprint})
			return
		}
	}
	kit.Logger.Error("list versions failed", zap.String("app_id", appID), zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "获取版本列表失败"})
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

// CodeSignKeyRequest registers or replaces the line's code signing public key. Confirm repeats the
// first characters of the current key's fingerprint; replacing a key requires it.
type CodeSignKeyRequest struct {
	PublicKey string `json:"public_key"`
	Confirm   string `json:"confirm"`
}

// CodeSignKeyResponse names the new key and the one it replaced, empty when there was none.
type CodeSignKeyResponse struct {
	CodeSignFP string `json:"code_sign_fp"`
	PreviousFP string `json:"previous_fp"`
}

// codeSignConfirmChars is how much of the current fingerprint a replacement repeats.
const codeSignConfirmChars = 8

// SetCodeSignKey registers or replaces the code signing key of a line the caller owns. Terminals
// built before a replacement embed the old key and are offered nothing further, so replacing asks
// for the start of the current fingerprint, the way revoking asks for the version number.
func SetCodeSignKey(c *gin.Context) {
	appID := c.Param("id")
	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
		return
	}
	var req CodeSignKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	service := serviceProvider().Version()
	current, err := service.LineCodeSignFP(appID)
	if err != nil {
		kit.Logger.Error("read code signing key failed", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
		return
	}
	if current != "" && !strings.EqualFold(strings.TrimSpace(req.Confirm), current[:codeSignConfirmChars]) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "要输入现用公钥指纹的前 8 位"})
		return
	}
	previous, fingerprint, err := service.SetCodeSignKey(appID, req.PublicKey)
	switch {
	case errors.Is(err, services.ErrCodeSignKeyInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "公钥要是签名工具打出的那一串"})
		return
	case errors.Is(err, services.ErrCodeSignKeySame):
		c.JSON(http.StatusBadRequest, gin.H{"error": "跟现用公钥相同"})
		return
	case err != nil:
		kit.Logger.Error("save code signing key failed", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
		return
	}

	detail := "登记代码签名公钥，指纹 " + fingerprint[:codeSignConfirmChars]
	if previous != "" {
		detail = fmt.Sprintf("更换代码签名公钥，指纹 %s → %s", previous[:codeSignConfirmChars], fingerprint[:codeSignConfirmChars])
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "app_version",
		Action:   "code_sign_key",
		TargetID: appID,
		Detail:   detail,
	})
	c.JSON(http.StatusOK, CodeSignKeyResponse{CodeSignFP: fingerprint, PreviousFP: previous})
}

// ManifestRequest carries a signed manifest and its signature, both base64 of the bytes the signing
// tool wrote.
type ManifestRequest struct {
	Manifest    string `json:"manifest"`
	ManifestSig string `json:"manifest_sig"`
}

// ManifestCheckResponse is what a manifest says about the package, for the owner to compare.
type ManifestCheckResponse struct {
	DownloadURL    string `json:"download_url"`
	SizeBytes      int64  `json:"size_bytes"`
	Digest         string `json:"digest"`
	MinVersionCode int64  `json:"min_version_code"`
}

// bindManifest reads a manifest request, answering 400 when it is not two base64 values.
func bindManifest(c *gin.Context) (raw, sig []byte, ok bool) {
	var req ManifestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return nil, nil, false
	}
	raw, rawErr := base64.StdEncoding.DecodeString(strings.TrimSpace(req.Manifest))
	sig, sigErr := base64.StdEncoding.DecodeString(strings.TrimSpace(req.ManifestSig))
	if rawErr != nil || sigErr != nil || len(raw) == 0 || len(sig) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择签名工具写出的清单与签名文件"})
		return nil, nil, false
	}
	return raw, sig, true
}

// manifestRefused answers a refused manifest and reports whether it did.
func manifestRefused(c *gin.Context, versionID string, err error) bool {
	var inputErr *services.VersionInputError
	switch {
	case err == nil:
		return false
	case errors.As(err, &inputErr):
		c.JSON(http.StatusBadRequest, gin.H{"error": inputErr.Message})
	case errors.Is(err, services.ErrVersionRevoked):
		c.JSON(http.StatusConflict, gin.H{"error": "该版本已吊销"})
	case errors.Is(err, services.ErrVersionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": versionNotFoundMessage})
	default:
		kit.Logger.Error("check manifest failed", zap.String("version_id", versionID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "清单处理失败"})
	}
	return true
}

// CheckVersionManifest checks a manifest for a version the caller owns without keeping it.
func CheckVersionManifest(c *gin.Context) {
	version, ok := ownedVersion(c)
	if !ok {
		return
	}
	raw, sig, ok := bindManifest(c)
	if !ok {
		return
	}
	_, manifest, err := serviceProvider().Version().CheckManifest(version.VersionID, raw, sig)
	if manifestRefused(c, version.VersionID, err) {
		return
	}
	c.JSON(http.StatusOK, ManifestCheckResponse{
		DownloadURL: manifest.DownloadURL, SizeBytes: manifest.SizeBytes, Digest: manifest.SHA256, MinVersionCode: manifest.MinVersionCode,
	})
}

// SubmitVersionManifest keeps a manifest for a version the caller owns; a later one replaces it.
func SubmitVersionManifest(c *gin.Context) {
	version, ok := ownedVersion(c)
	if !ok {
		return
	}
	raw, sig, ok := bindManifest(c)
	if !ok {
		return
	}
	stored, err := serviceProvider().Version().SubmitManifest(version.VersionID, raw, sig)
	if manifestRefused(c, version.VersionID, err) {
		return
	}
	detail := "交清单: " + stored.VersionNumber
	if version.HasManifest() {
		detail = "重交清单: " + stored.VersionNumber
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    stored.AppID,
		Module:   "app_version",
		Action:   "manifest",
		TargetID: stored.VersionID,
		Detail:   detail,
	})
	c.JSON(http.StatusOK, stored)
}
