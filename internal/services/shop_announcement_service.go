/******************************************************************************
 *  File: internal/services/shop_announcement_service.go
 *  Description: Business service for shop / announcement / service, providing ShopAnnouncementService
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

package services

import (
	"errors"
	"regexp"
	"strings"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrShopAnnouncementInvalidConfig 校验失败时返回，调用方映射为参数错误。
	ErrShopAnnouncementInvalidConfig = errors.New("shop announcement invalid config")
)

// 公开接口返回上限（正文/客服字段），防御异常长内容拖垮游客接口。
const (
	shopAnnouncementMaxTitleLen        = 200
	shopAnnouncementMaxContentLen      = 5000
	shopAnnouncementMaxContentInputLen = 20000
	shopAnnouncementMaxContentHTMLLen  = 20000
	shopAnnouncementMaxContactLabelLen = 50
	shopAnnouncementMaxContactValueLen = 500
)

// ShopAnnouncementAssetURLPrefix upload 模式客服图的公开相对 URL 前缀。
// API 层公开资产路由必须以此前缀注册，保存校验只接受此前缀下的相对路径。
const ShopAnnouncementAssetURLPrefix = "/api/shop/announcement/asset/"

// ShopAnnouncementService 商城公告配置 DB 访问与校验。
type ShopAnnouncementService struct {
	db *gorm.DB
}

// NewShopAnnouncementService 创建商城公告服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewShopAnnouncementService(db ...*gorm.DB) *ShopAnnouncementService {
	selectedDB := selectServiceDB(db...)
	return &ShopAnnouncementService{db: selectedDB}
}

// GetShopAnnouncement 读取应用商城公告配置；不存在时返回全零值配置（不视为错误）。
func (s *ShopAnnouncementService) GetShopAnnouncement(appID string) (models.ShopAnnouncement, error) {
	var config models.ShopAnnouncement
	if appID == "" {
		return config, ErrShopAnnouncementInvalidConfig
	}
	err := s.db.Where("app_id = ?", appID).First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.ShopAnnouncement{AppID: appID}, nil
	}
	if err != nil {
		return models.ShopAnnouncement{}, err
	}
	return config, nil
}

// SaveShopAnnouncement 校验并全量覆盖保存应用商城公告配置（每 app 唯一一行）。
func (s *ShopAnnouncementService) SaveShopAnnouncement(config models.ShopAnnouncement) (models.ShopAnnouncement, error) {
	normalized, err := normalizeShopAnnouncement(config)
	if err != nil {
		return models.ShopAnnouncement{}, err
	}
	if err := validateShopAnnouncement(normalized); err != nil {
		return models.ShopAnnouncement{}, err
	}

	err = s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "app_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"updated_at", "enabled", "title", "content",
			"contact_enabled", "contact_mode", "contact_label", "contact_value", "updated_by",
		}),
	}).Create(&normalized).Error
	if err != nil {
		return models.ShopAnnouncement{}, err
	}
	return normalized, nil
}

// normalizeShopAnnouncement 规范化字段：去空白、截断长度、补默认值。
func normalizeShopAnnouncement(config models.ShopAnnouncement) (models.ShopAnnouncement, error) {
	config.AppID = strings.TrimSpace(config.AppID)
	if config.AppID == "" {
		return models.ShopAnnouncement{}, ErrShopAnnouncementInvalidConfig
	}
	config.Title = truncateString(strings.TrimSpace(config.Title), shopAnnouncementMaxTitleLen)
	content := strings.TrimSpace(config.Content)
	if len([]rune(content)) > shopAnnouncementMaxContentInputLen {
		return models.ShopAnnouncement{}, ErrShopAnnouncementInvalidConfig
	}
	config.Content = strings.TrimSpace(NormalizeShopAnnouncementContent(content))
	if shopAnnouncementVisibleTextLength(config.Content) > shopAnnouncementMaxContentLen {
		return models.ShopAnnouncement{}, ErrShopAnnouncementInvalidConfig
	}
	if len([]rune(config.Content)) > shopAnnouncementMaxContentHTMLLen {
		return models.ShopAnnouncement{}, ErrShopAnnouncementInvalidConfig
	}
	config.ContactMode = strings.TrimSpace(config.ContactMode)
	config.ContactLabel = truncateString(strings.TrimSpace(config.ContactLabel), shopAnnouncementMaxContactLabelLen)
	config.ContactValue = truncateString(strings.TrimSpace(config.ContactValue), shopAnnouncementMaxContactValueLen)
	switch config.ContactMode {
	case models.ShopAnnouncementContactModeUpload, models.ShopAnnouncementContactModeDirect, models.ShopAnnouncementContactModeLink:
	default:
		if config.ContactMode == "" {
			config.ContactMode = models.ShopAnnouncementContactModeLink
		} else {
			return models.ShopAnnouncement{}, ErrShopAnnouncementInvalidConfig
		}
	}
	if config.ContactLabel == "" {
		config.ContactLabel = "联系客服"
	}
	return config, nil
}

// validateShopAnnouncement 校验有效性规则：
// enabled 时至少正文非空，或客服开启且 contact_value 与当前 mode 匹配合法。
func validateShopAnnouncement(config models.ShopAnnouncement) error {
	if !config.Enabled {
		return nil
	}
	hasContent := hasShopAnnouncementText(config.Content)
	hasContact := false
	if config.ContactEnabled {
		if err := validateShopAnnouncementContactValue(config.AppID, config.ContactMode, config.ContactValue); err != nil {
			return err
		}
		hasContact = config.ContactValue != ""
	}
	if !hasContent && !hasContact {
		return ErrShopAnnouncementInvalidConfig
	}
	return nil
}

// validateShopAnnouncementContactValue 校验客服值与模式的匹配：
// upload 仅接受本系统相对路径；direct/link 仅接受 http(s) URL。
func validateShopAnnouncementContactValue(appID, mode, value string) error {
	if value == "" {
		return nil
	}
	switch mode {
	case models.ShopAnnouncementContactModeUpload:
		if !isShopAnnouncementAssetURL(appID, value) {
			return ErrShopAnnouncementInvalidConfig
		}
	case models.ShopAnnouncementContactModeDirect, models.ShopAnnouncementContactModeLink:
		if !isHTTPURL(value) {
			return ErrShopAnnouncementInvalidConfig
		}
	default:
		return ErrShopAnnouncementInvalidConfig
	}
	return nil
}

var shopAnnouncementAssetFilenamePattern = regexp.MustCompile(`^qr_[0-9]+_[a-f0-9]{32}\.(?:png|jpg|jpeg|webp)$`)

func isShopAnnouncementAssetURL(appID, value string) bool {
	if appID == "" || strings.ContainsAny(appID, `/\\?#`) || strings.ContainsAny(value, "?#") {
		return false
	}
	remainder, ok := strings.CutPrefix(value, ShopAnnouncementAssetURLPrefix)
	if !ok {
		return false
	}
	parts := strings.Split(remainder, "/")
	return len(parts) == 2 && parts[0] == appID && shopAnnouncementAssetFilenamePattern.MatchString(parts[1])
}

// isHTTPURL 仅接受 http(s) 绝对地址，拒绝 javascript:、data: 等协议。
func isHTTPURL(raw string) bool {
	return isSafeShopAnnouncementURL(raw)
}

func truncateString(value string, maxLength int) string {
	runes := []rune(value)
	if len(runes) <= maxLength {
		return value
	}
	return string(runes[:maxLength])
}
