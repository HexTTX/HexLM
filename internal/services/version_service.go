package services

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termkeys"
	"hexlm/internal/termsession"

	"gorm.io/gorm"
)

// Version errors.
var (
	ErrVersionNotFound      = errors.New("version not found")
	ErrVersionNumberTaken   = errors.New("version number already exists on this line")
	ErrVersionRevoked       = errors.New("version is already revoked")
	ErrVersionNotRevoked    = errors.New("only a revoked version can be deleted")
	errVersionIDUnavailable = errors.New("no free version identifier")
)

// VersionInputError carries a message about a publish request that is safe to show to the
// administrator.
type VersionInputError struct {
	Message string
}

func (e *VersionInputError) Error() string {
	return e.Message
}

const (
	versionIDPrefix     = "vr"
	maxVersionTitleLen  = 200
	maxVersionNotesLen  = 10000
	maxVersionCode      = math.MaxInt32
	versionIDCandidates = 3
)

// versionNumberPattern is semantic versioning 2.0: major.minor.patch with optional pre-release
// and build parts.
var versionNumberPattern = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

// PublishVersionInput is what the owner fills in to publish a version. The package details come
// later with the signed manifest: the build embeds the key pair publishing makes.
type PublishVersionInput struct {
	VersionNumber string
	VersionCode   int64
	Platform      string
	Title         string
	Notes         string
}

// VersionService publishes, revokes and deletes the versions of a line.
type VersionService struct {
	db *gorm.DB
}

// NewVersionService creates a version service; tests may inject the DB.
func NewVersionService(db ...*gorm.DB) *VersionService {
	return &VersionService{db: selectServiceDB(db...)}
}

// ListVersions returns the versions of a line, largest version code first.
func (s *VersionService) ListVersions(appID string) ([]models.Version, error) {
	var versions []models.Version
	err := s.db.Where("app_id = ?", appID).Order("version_code DESC, created_at DESC").Find(&versions).Error
	return versions, err
}

// GetVersion returns one version or ErrVersionNotFound.
func (s *VersionService) GetVersion(versionID string) (*models.Version, error) {
	var version models.Version
	err := s.db.Where("version_id = ?", versionID).Take(&version).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrVersionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &version, nil
}

// PublishVersion creates an active version with a fresh key seed and records the fingerprint of the
// line's code signing key, the one the build should embed. The version code must be larger than
// every code already on its platform, revoked ones included, or terminals would not see it as an
// upgrade; a version for all platforms counts on every platform.
func (s *VersionService) PublishVersion(appID string, input PublishVersionInput, now time.Time) (*models.Version, error) {
	input, err := normalizePublishVersionInput(input)
	if err != nil {
		return nil, err
	}
	seed := make([]byte, termcrypto.SecretSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	keys, err := termkeys.DeriveVersionKeys(seed)
	if err != nil {
		return nil, err
	}
	sealed, err := kit.EncryptKey(base64.StdEncoding.EncodeToString(seed))
	if err != nil {
		return nil, err
	}
	version := models.Version{
		AppID:         appID,
		VersionNumber: input.VersionNumber,
		PublicKey:     keys.PublicKey(),
		PrivateKey:    sealed,
		Status:        models.VersionStatusActive,
		Platform:      input.Platform,
		VersionCode:   input.VersionCode,
		Title:         input.Title,
		Notes:         input.Notes,
		CreatedAt:     now,
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := checkVersionPlacement(tx, appID, input); err != nil {
			return err
		}
		fingerprint, err := lineCodeSignFP(tx, appID)
		if err != nil {
			return err
		}
		version.CodeSignFP = fingerprint
		id, err := freeVersionID(tx)
		if err != nil {
			return err
		}
		version.VersionID = id
		if err := tx.Create(&version).Error; err != nil {
			if isVersionNumberDuplicateError(err) {
				return ErrVersionNumberTaken
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &version, nil
}

func normalizePublishVersionInput(input PublishVersionInput) (PublishVersionInput, error) {
	input.VersionNumber = strings.TrimSpace(input.VersionNumber)
	input.Title = strings.TrimSpace(input.Title)
	input.Notes = strings.TrimSpace(input.Notes)
	if input.Platform == "" {
		input.Platform = models.VersionPlatforms[0]
	}
	switch {
	case len(input.VersionNumber) > 50 || !versionNumberPattern.MatchString(input.VersionNumber):
		return input, &VersionInputError{Message: "版本号须为语义化版本，如 1.0.0"}
	case input.VersionCode < 1 || input.VersionCode > maxVersionCode:
		return input, &VersionInputError{Message: fmt.Sprintf("版本码须为 1 到 %d 之间的整数", maxVersionCode)}
	case !slices.Contains(models.VersionPlatforms, input.Platform):
		return input, &VersionInputError{Message: "平台参数无效"}
	case utf8.RuneCountInString(input.Title) > maxVersionTitleLen:
		return input, &VersionInputError{Message: fmt.Sprintf("标题不能超过 %d 个字符", maxVersionTitleLen)}
	case utf8.RuneCountInString(input.Notes) > maxVersionNotesLen:
		return input, &VersionInputError{Message: fmt.Sprintf("更新说明不能超过 %d 个字符", maxVersionNotesLen)}
	}
	return input, nil
}

// samePlatform narrows a query to the versions that share a platform with a new one: a version for
// all platforms shares it with every version of the line, any other with its own and those for all.
func samePlatform(query *gorm.DB, platform string) *gorm.DB {
	if platform == models.VersionPlatformAll {
		return query
	}
	return query.Where("platform IN ?", []string{platform, models.VersionPlatformAll})
}

func checkVersionPlacement(tx *gorm.DB, appID string, input PublishVersionInput) error {
	var taken int64
	if err := samePlatform(tx.Model(&models.Version{}).Where("app_id = ? AND version_number = ?", appID, input.VersionNumber), input.Platform).Count(&taken).Error; err != nil {
		return err
	}
	if taken > 0 {
		return ErrVersionNumberTaken
	}
	var largest struct{ Code *int64 }
	if err := samePlatform(tx.Model(&models.Version{}).Select("MAX(version_code) AS code").Where("app_id = ?", appID), input.Platform).Scan(&largest).Error; err != nil {
		return err
	}
	if largest.Code != nil && input.VersionCode <= *largest.Code {
		return &VersionInputError{Message: fmt.Sprintf("版本码须大于这个平台现有最大值 %d，否则不会被识别为升级", *largest.Code)}
	}
	return nil
}

// isVersionNumberDuplicateError reports an insert that lost a race for the same version number.
func isVersionNumberDuplicateError(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	message := strings.ToLower(err.Error())
	return (strings.Contains(message, "unique constraint") || strings.Contains(message, "duplicate")) &&
		(strings.Contains(message, "versions.version_number") || strings.Contains(message, "idx_versions_app_platform_number"))
}

func freeVersionID(tx *gorm.DB) (string, error) {
	for range versionIDCandidates {
		id := kit.NewDevFriendlyID(versionIDPrefix)
		var count int64
		if err := tx.Model(&models.Version{}).Where("version_id = ?", id).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return id, nil
		}
	}
	return "", errVersionIDUnavailable
}

// RevokeVersion revokes an active version for good and ends its live sessions at once: a
// heartbeat keeps extending a session, so waiting for it to expire would never end it.
func (s *VersionService) RevokeVersion(versionID string, now time.Time) (*models.Version, int, error) {
	version, err := s.GetVersion(versionID)
	if err != nil {
		return nil, 0, err
	}
	result := s.db.Model(&models.Version{}).
		Where("version_id = ? AND status = ?", versionID, models.VersionStatusActive).
		Update("status", models.VersionStatusRevoked)
	if result.Error != nil {
		return nil, 0, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, 0, ErrVersionRevoked
	}
	version.Status = models.VersionStatusRevoked
	ended := termsession.Default().End(termsession.Match{AppIDs: []string{version.AppID}, VersionID: versionID}, termsession.EndRevoked, now)
	return version, ended, nil
}

// DeleteVersion removes a revoked version and its keys. Terminals still on it get
// VersionUnknown instead of VersionRevoked afterwards and lose the upgrade link, so revoking is
// the usual end of a version.
func (s *VersionService) DeleteVersion(versionID string) (*models.Version, error) {
	version, err := s.GetVersion(versionID)
	if err != nil {
		return nil, err
	}
	result := s.db.Where("version_id = ? AND status = ?", versionID, models.VersionStatusRevoked).Delete(&models.Version{})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrVersionNotRevoked
	}
	return version, nil
}

const maxCachedVersionKeys = 256

var (
	versionKeysCacheMu sync.RWMutex
	versionKeysCache   = map[string]*termkeys.VersionKeys{}
)

// OpenVersionKeys unseals the seed of a version and derives its key pairs.
// Derived keys are immutable for a given sealed PrivateKey ciphertext and are cached in memory
// to avoid repeating AES-GCM decryption, HKDF derivation, and Ed25519 keygen on every bootstrap.
func OpenVersionKeys(version *models.Version) (*termkeys.VersionKeys, error) {
	if version == nil {
		return nil, fmt.Errorf("version is required")
	}
	cacheKey := version.PrivateKey
	if cacheKey != "" {
		versionKeysCacheMu.RLock()
		cached := versionKeysCache[cacheKey]
		versionKeysCacheMu.RUnlock()
		if cached != nil {
			return cached, nil
		}
	}

	encoded, err := kit.DecryptKey(version.PrivateKey)
	if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(seed) != termcrypto.SecretSize {
		return nil, fmt.Errorf("stored version seed is corrupt")
	}
	keys, err := termkeys.DeriveVersionKeys(seed)
	if err != nil {
		return nil, err
	}
	if cacheKey != "" {
		versionKeysCacheMu.Lock()
		if len(versionKeysCache) >= maxCachedVersionKeys {
			clear(versionKeysCache)
		}
		versionKeysCache[cacheKey] = keys
		versionKeysCacheMu.Unlock()
	}
	return keys, nil
}
