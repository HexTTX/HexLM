package services

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"hexlm/database/models"

	"gorm.io/gorm"
)

const shopLinkAlphabet = "23456789abcdefghijkmnpqrstuvwxyz"

// ShopLinkService 管理公开商城销售链接。
type ShopLinkService struct {
	db *gorm.DB
}

func NewShopLinkService(db ...*gorm.DB) *ShopLinkService {
	selectedDB := selectServiceDB(db...)
	return &ShopLinkService{db: selectedDB}
}

func (s *ShopLinkService) EnsureDefaultAdminLink(appID, ownerID string) (*models.ShopLink, error) {
	var link models.ShopLink
	err := s.db.Where("app_id = ? AND owner_type = ? AND owner_id = ? AND sequence = ? AND status = ?",
		appID, models.ShopLinkOwnerAdmin, ownerID, 1, models.ShopLinkStatusActive).First(&link).Error
	if err == nil {
		return &link, s.syncAppShopKey(appID, link.PublicCode)
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}

	var app models.App
	if err := s.db.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, err
	}
	legacyCode := ""
	if app.ShopKey != nil && isLegacyShopKey(*app.ShopKey) {
		legacyCode = *app.ShopKey
	} else if app.LegacyShopKey != nil && *app.LegacyShopKey != "" {
		legacyCode = *app.LegacyShopKey
	}
	return s.CreateLink(appID, models.ShopLinkOwnerAdmin, ownerID, legacyCode)
}

func (s *ShopLinkService) CreateLink(appID, ownerType, ownerID, legacyCode string) (*models.ShopLink, error) {
	sequence, err := s.nextSequence(appID, ownerType, ownerID)
	if err != nil {
		return nil, err
	}
	rawKey, err := BuildShopLinkRawKey(appID, ownerType, sequence)
	if err != nil {
		return nil, err
	}
	publicCode, err := s.generateUniquePublicCode(rawKey, appID, ownerType, ownerID, sequence)
	if err != nil {
		return nil, err
	}

	link := &models.ShopLink{
		AppID:      appID,
		OwnerType:  ownerType,
		OwnerID:    ownerID,
		Sequence:   sequence,
		RawKey:     rawKey,
		PublicCode: publicCode,
		LegacyCode: stringPtrOrNil(legacyCode),
		Status:     models.ShopLinkStatusActive,
	}
	if err := s.db.Create(link).Error; err != nil {
		return nil, err
	}
	if ownerType == models.ShopLinkOwnerAdmin && sequence == 1 {
		if err := s.syncAppShopKey(appID, publicCode); err != nil {
			return nil, err
		}
	}
	return link, nil
}

func (s *ShopLinkService) RegenerateDefaultAdminLink(appID, ownerID string) (*models.ShopLink, error) {
	link, err := s.EnsureDefaultAdminLink(appID, ownerID)
	if err != nil {
		return nil, err
	}
	publicCode, err := s.generateUniquePublicCode(link.RawKey, link.AppID, link.OwnerType, link.OwnerID, link.Sequence)
	if err != nil {
		return nil, err
	}
	if publicCode == link.PublicCode {
		publicCode, err = s.generateUniquePublicCode(link.RawKey+"-regen", link.AppID, link.OwnerType, link.OwnerID, link.Sequence)
		if err != nil {
			return nil, err
		}
	}
	if err := s.db.Model(&models.ShopLink{}).Where("id = ?", link.ID).Update("public_code", publicCode).Error; err != nil {
		return nil, err
	}
	link.PublicCode = publicCode
	if err := s.syncAppShopKey(appID, publicCode); err != nil {
		return nil, err
	}
	return link, nil
}

func (s *ShopLinkService) Resolve(code string) (*models.App, *models.ShopLink, error) {
	if code == "" {
		return nil, nil, gorm.ErrRecordNotFound
	}

	var link models.ShopLink
	err := s.db.Where("status = ? AND (public_code = ? OR legacy_code = ?)", models.ShopLinkStatusActive, code, code).First(&link).Error
	if err != nil {
		return nil, nil, err
	}

	var app models.App
	if err := s.db.Where("app_id = ? AND status = ? AND market_enabled = ?", link.AppID, "active", true).First(&app).Error; err != nil {
		return nil, nil, err
	}
	return &app, &link, nil
}

func (s *ShopLinkService) nextSequence(appID, ownerType, ownerID string) (int, error) {
	var maxSequence int
	if err := s.db.Model(&models.ShopLink{}).
		Where("app_id = ? AND owner_type = ? AND owner_id = ?", appID, ownerType, ownerID).
		Select("COALESCE(MAX(sequence), 0)").
		Scan(&maxSequence).Error; err != nil {
		return 0, err
	}
	return maxSequence + 1, nil
}

func (s *ShopLinkService) generateUniquePublicCode(parts ...interface{}) (string, error) {
	seed := fmt.Sprint(parts...)
	for i := 0; i < 20; i++ {
		code := buildPublicCode(seed, i)
		var count int64
		if err := s.db.Model(&models.ShopLink{}).Where("public_code = ?", code).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return code, nil
		}
	}
	return "", ErrShopAliasTaken
}

func (s *ShopLinkService) syncAppShopKey(appID, publicCode string) error {
	return s.db.Model(&models.App{}).Where("app_id = ?", appID).Update("shop_key", publicCode).Error
}

func BuildShopLinkRawKey(appID, ownerType string, sequence int) (string, error) {
	var segments []string
	if strings.HasPrefix(appID, "Hex-") {
		segments = strings.Split(strings.TrimPrefix(appID, "Hex-"), "-")
	}
	if len(segments) < 2 {
		segments = fallbackAppIDSegments(appID)
	}
	prefix := ""
	switch ownerType {
	case models.ShopLinkOwnerAdmin:
		prefix = "ad"
	case models.ShopLinkOwnerAgent:
		prefix = "ag"
	default:
		return "", ErrInvalidShopAlias
	}
	return fmt.Sprintf("%s-%s-%s%02d", segments[0], segments[1], prefix, sequence), nil
}

func fallbackAppIDSegments(appID string) []string {
	sum := sha256.Sum256([]byte(appID))
	return []string{hex.EncodeToString(sum[:2]), hex.EncodeToString(sum[2:4])}
}

func buildPublicCode(seed string, attempt int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("hexmlm-shop-link:%s:%d", seed, attempt)))
	hexValue := hex.EncodeToString(sum[:])
	chars := make([]byte, 8)
	for i := range chars {
		index := int(sum[i]) % len(shopLinkAlphabet)
		chars[i] = shopLinkAlphabet[index]
	}
	code := string(chars[:4]) + "-" + string(chars[4:])
	if strings.Contains(code, "ad") || strings.Contains(code, "ag") {
		return buildPublicCode(hexValue, attempt+1)
	}
	return code
}

func stringPtrOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
