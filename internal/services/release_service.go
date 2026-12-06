package services

import (
	"context"
	"errors"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"hexlm/database/models"

	"gorm.io/gorm"
)

// Code signing errors.
var (
	ErrCodeSignKeyInvalid = errors.New("code signing key is not base64 of an Ed25519 key")
	ErrCodeSignKeySame    = errors.New("code signing key is the one already registered")
)

// WithContext returns a service whose database work honors ctx.
func (s *VersionService) WithContext(ctx context.Context) *VersionService {
	if ctx == nil {
		return s
	}
	return &VersionService{db: s.db.WithContext(ctx)}
}

// PickRelease returns the newest build a terminal on current can install over it, or nil when
// there is none. Candidates are the line's active versions with a manifest signed by the key
// current was published under, of current's platform or for all platforms (a terminal on a build
// for all platforms only looks at builds for all), with a larger version code. Among them it takes
// the newest whose lowest installable code current reaches, so a terminal far behind first gets a
// build it can install directly and climbs from there.
func (s *VersionService) PickRelease(current *models.Version) (*models.Version, error) {
	if current.CodeSignFP == "" {
		return nil, nil
	}
	platforms := []string{models.VersionPlatformAll}
	if current.Platform != models.VersionPlatformAll {
		platforms = append(platforms, current.Platform)
	}
	// Find rather than Take: most sign-ins find nothing newer, which is no error worth logging.
	var targets []models.Version
	err := s.db.Where("app_id = ? AND status = ? AND code_sign_fp = ? AND download_url <> '' AND platform IN ? AND version_code > ? AND min_version_code <= ?",
		current.AppID, models.VersionStatusActive, current.CodeSignFP, platforms, current.VersionCode, current.VersionCode).
		Order("version_code DESC").Limit(1).Find(&targets).Error
	if err != nil || len(targets) == 0 {
		return nil, err
	}
	return &targets[0], nil
}

// SetCodeSignKey registers or replaces the line's code signing public key and returns the
// fingerprints of the key it replaced, empty when there was none, and of the new one. Versions keep
// the fingerprint they were published under, so after a replacement the terminals of earlier
// versions are offered nothing further.
func (s *VersionService) SetCodeSignKey(appID, encoded string) (previous, current string, err error) {
	key, err := codesign.ParsePublicKey(encoded)
	if err != nil {
		return "", "", ErrCodeSignKeyInvalid
	}
	var app models.App
	if err := s.db.Select("app_id", "code_sign_key").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return "", "", err
	}
	if app.CodeSignKey != "" {
		if old, err := codesign.ParsePublicKey(app.CodeSignKey); err == nil {
			previous = codesign.Fingerprint(old)
		}
	}
	current = codesign.Fingerprint(key)
	if previous == current {
		return previous, current, ErrCodeSignKeySame
	}
	err = s.db.Model(&models.App{}).Where("app_id = ?", appID).Update("code_sign_key", codesign.EncodePublicKey(key)).Error
	return previous, current, err
}

// LineCodeSignFP returns the fingerprint of the line's code signing key, or "" when it has none.
func (s *VersionService) LineCodeSignFP(appID string) (string, error) {
	return lineCodeSignFP(s.db, appID)
}

func lineCodeSignFP(tx *gorm.DB, appID string) (string, error) {
	var app models.App
	err := tx.Select("app_id", "code_sign_key").Where("app_id = ?", appID).Take(&app).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if app.CodeSignKey == "" {
		return "", nil
	}
	key, err := codesign.ParsePublicKey(app.CodeSignKey)
	if err != nil {
		return "", err
	}
	return codesign.Fingerprint(key), nil
}

// manifestFieldMessages say which field of a manifest does not fit, in words the owner can act on.
var manifestFieldMessages = map[string]string{
	"software_id":      "清单里的软件线跟这条线对不上",
	"version_id":       "清单里的版本 ID 跟这个版本对不上",
	"version_number":   "清单里的版本号跟这个版本对不上",
	"version_code":     "清单里的版本码跟这个版本对不上",
	"platform":         "清单里的平台跟这个版本对不上",
	"download_url":     "下载直链须为完整的 http 或 https 地址（v2 清单仅允许 https），不超过 500 个字符",
	"size_bytes":       "清单里的安装包大小不对",
	"sha256":           "清单里的摘要要是 64 位小写十六进制",
	"min_version_code": "最低起装版本码要小于这个版本的版本码",
	"issued_at":        "清单里的签发时间无效",
	"expires_at":       "清单里的过期时间须晚于签发时间",
	"min_epoch":        "清单里的最低安全纪元不能为负数",
}

func manifestFieldError(field string) error {
	message, ok := manifestFieldMessages[field]
	if !ok {
		message = "清单格式不对，请用签名工具重新生成"
	}
	return &VersionInputError{Message: message}
}

// CheckManifest checks a signed manifest (v1 or v2) against the version and the line's code
// signing key without keeping it, so the owner can compare what it says before handing it in.
func (s *VersionService) CheckManifest(versionID string, raw, sig []byte) (*models.Version, *codesign.Manifest, error) {
	return s.checkManifestAt(versionID, raw, sig, time.Now())
}

func (s *VersionService) checkManifestAt(versionID string, raw, sig []byte, now time.Time) (*models.Version, *codesign.Manifest, error) {
	version, err := s.GetVersion(versionID)
	if err != nil {
		return nil, nil, err
	}
	if version.Status != models.VersionStatusActive {
		return nil, nil, ErrVersionRevoked
	}
	var app models.App
	if err := s.db.Select("app_id", "code_sign_key").Where("app_id = ?", version.AppID).Take(&app).Error; err != nil {
		return nil, nil, err
	}
	if app.CodeSignKey == "" {
		return nil, nil, &VersionInputError{Message: "这条线还没登记代码签名公钥"}
	}
	key, err := codesign.ParsePublicKey(app.CodeSignKey)
	if err != nil {
		return nil, nil, err
	}
	switch fingerprint := codesign.Fingerprint(key); {
	case version.CodeSignFP == "":
		return nil, nil, &VersionInputError{Message: "这个版本发布时还没登记代码签名公钥，补交不了清单"}
	case version.CodeSignFP != fingerprint:
		return nil, nil, &VersionInputError{Message: "这个版本发布时用的是换钥之前的代码签名公钥，补交不了清单"}
	}
	if !codesign.Verify(key, raw, sig) {
		return nil, nil, &VersionInputError{Message: "清单签名验不过，请用本线登记的代码签名私钥签"}
	}
	manifest, err := codesign.Parse(raw)
	var fieldErr *codesign.FieldError
	switch {
	case errors.As(err, &fieldErr):
		return nil, nil, manifestFieldError(fieldErr.Field)
	case err != nil:
		return nil, nil, manifestFieldError("")
	}
	switch {
	case !codesign.SameID(manifest.SoftwareID, version.AppID):
		return nil, nil, manifestFieldError("software_id")
	case !codesign.SameID(manifest.VersionID, version.VersionID):
		return nil, nil, manifestFieldError("version_id")
	case manifest.VersionNumber != version.VersionNumber:
		return nil, nil, manifestFieldError("version_number")
	case manifest.VersionCode != version.VersionCode:
		return nil, nil, manifestFieldError("version_code")
	case manifest.Platform != version.Platform:
		return nil, nil, manifestFieldError("platform")
	}
	if manifest.Format == codesign.FormatV2 {
		if err := manifest.CheckFreshness(now.UnixMilli(), 0); err != nil {
			return nil, nil, &VersionInputError{Message: "清单已过期或签发时间超出允许范围，请重新签发"}
		}
	}
	return version, manifest, nil
}

// SubmitManifest checks a signed manifest like CheckManifest and keeps it as received; a later one
// replaces it. The package details the version shows are read from the manifest, never typed in,
// so they can only change together with a new signature.
func (s *VersionService) SubmitManifest(versionID string, raw, sig []byte) (*models.Version, error) {
	version, manifest, err := s.CheckManifest(versionID, raw, sig)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{
		"manifest": raw, "manifest_sig": sig, "download_url": manifest.DownloadURL,
		"digest": manifest.SHA256, "size_bytes": manifest.SizeBytes, "min_version_code": manifest.MinVersionCode,
	}
	result := s.db.Model(&models.Version{}).Where("version_id = ? AND status = ?", versionID, models.VersionStatusActive).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		// Revoked between the two reads.
		return nil, ErrVersionRevoked
	}
	version.Manifest, version.ManifestSig = raw, sig
	version.DownloadURL, version.Digest = manifest.DownloadURL, manifest.SHA256
	version.SizeBytes, version.MinVersionCode = manifest.SizeBytes, manifest.MinVersionCode
	return version, nil
}
