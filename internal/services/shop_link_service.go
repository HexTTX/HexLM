/******************************************************************************
 *  File: internal/services/shop_link_service.go
 *  Description: Business service for shop / service, providing ShopLinkService
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-29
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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"hexlm/database/models"

	"gorm.io/gorm"
)

var shopPublicCodePattern = regexp.MustCompile(`^[bcdfghjkmnpqrstvwxyz][aeiou][bcdfghjkmnpqrstvwxyz][aeiou]-[0-9]{4}$`)

// shopLinkAppIDPredicate 是商城销售链接按应用查找的公共 SQL 谓词。
const shopLinkAppIDPredicate = "app_id = ?"

const createShopLinkMaxAttempts = 5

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
	if err := s.db.Where(shopLinkAppIDPredicate, appID).First(&app).Error; err != nil {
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
	var created *models.ShopLink
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		created, err = s.createLinkInTransaction(tx, appID, ownerType, ownerID, legacyCode)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *ShopLinkService) createLinkInTransaction(tx *gorm.DB, appID, ownerType, ownerID, legacyCode string) (*models.ShopLink, error) {
	worker := &ShopLinkService{db: tx}
	for sequenceAttempt := 0; sequenceAttempt < createShopLinkMaxAttempts; sequenceAttempt++ {
		sequence, err := worker.nextSequence(appID, ownerType, ownerID)
		if err != nil {
			return nil, err
		}
		rawKey, err := BuildShopLinkRawKey(appID, ownerType, sequence)
		if err != nil {
			return nil, err
		}

		link, rawKeyConflict, err := worker.createLinkWithPublicCodeAttempts(tx, appID, ownerType, ownerID, legacyCode, sequence, rawKey)
		if err != nil {
			return nil, err
		}
		if link != nil {
			return link, nil
		}
		if !rawKeyConflict {
			return nil, ErrShopAliasTaken
		}
	}
	return nil, ErrShopAliasTaken
}

// createLinkWithPublicCodeAttempts 在给定序号下尝试生成唯一公开码并创建链接；
// 第二返回值表示是否因 rawKey 冲突而需要重试新的序号。
func (s *ShopLinkService) createLinkWithPublicCodeAttempts(tx *gorm.DB, appID, ownerType, ownerID, legacyCode string, sequence int, rawKey string) (*models.ShopLink, bool, error) {
	for publicCodeAttempt := 0; publicCodeAttempt < createShopLinkMaxAttempts; publicCodeAttempt++ {
		publicCode, err := s.generateUniquePublicCode(rawKey, appID, ownerType, ownerID, sequence, publicCodeAttempt)
		if err != nil {
			return nil, false, err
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
		if err := tx.Create(link).Error; err != nil {
			if isShopLinkRawKeyDuplicateError(err) {
				return nil, true, nil
			}
			if isShopLinkPublicCodeDuplicateError(err) {
				continue
			}
			return nil, false, err
		}
		if err := syncAdminLinkShopKey(tx, ownerType, sequence, appID, link); err != nil {
			return nil, false, err
		}
		return link, false, nil
	}
	return nil, false, nil
}

// syncAdminLinkShopKey 默认管理员链接生成后同步应用的 shop_key。
func syncAdminLinkShopKey(tx *gorm.DB, ownerType string, sequence int, appID string, link *models.ShopLink) error {
	if ownerType == models.ShopLinkOwnerAdmin && sequence == 1 {
		return tx.Model(&models.App{}).Where(shopLinkAppIDPredicate, appID).Update("shop_key", link.PublicCode).Error
	}
	return nil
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

func (s *ShopLinkService) UpdateDefaultAdminPublicCode(appID, ownerID, publicCode string) (*models.ShopLink, error) {
	normalized, err := NormalizeShopPublicCode(publicCode)
	if err != nil {
		return nil, err
	}
	link, err := s.EnsureDefaultAdminLink(appID, ownerID)
	if err != nil {
		return nil, err
	}
	var count int64
	if err := s.db.Model(&models.ShopLink{}).
		Where("id <> ? AND public_code = ?", link.ID, normalized).
		Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrShopAliasTaken
	}
	if err := s.db.Model(&models.ShopLink{}).Where("id = ?", link.ID).Update("public_code", normalized).Error; err != nil {
		return nil, err
	}
	link.PublicCode = normalized
	if err := s.syncAppShopKey(appID, normalized); err != nil {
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
	return s.db.Model(&models.App{}).Where(shopLinkAppIDPredicate, appID).Update("shop_key", publicCode).Error
}

func isShopLinkPublicCodeDuplicateError(err error) bool {
	if err == nil {
		return false
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "shop_links.public_code") ||
		strings.Contains(errText, "idx_shop_links_public_code")
}

func isShopLinkRawKeyDuplicateError(err error) bool {
	if err == nil {
		return false
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "shop_links.raw_key") ||
		strings.Contains(errText, "idx_shop_links_raw_key")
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
	code := string([]byte{
		consonantFromByte(sum[0]),
		vowelFromByte(sum[1]),
		consonantFromByte(sum[2]),
		vowelFromByte(sum[3]),
		'-',
		'0' + sum[4]%10,
		'0' + sum[5]%10,
		'0' + sum[6]%10,
		'0' + sum[7]%10,
	})
	if strings.Contains(code, "ad") || strings.Contains(code, "ag") {
		return buildPublicCode(hexValue, attempt+1)
	}
	return code
}

func NormalizeShopPublicCode(publicCode string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(publicCode))
	if !shopPublicCodePattern.MatchString(normalized) {
		return "", ErrInvalidShopAlias
	}
	if strings.Contains(normalized, "ad") || strings.Contains(normalized, "ag") ||
		strings.Contains(normalized, "admin") || strings.Contains(normalized, "agent") {
		return "", ErrInvalidShopAlias
	}
	return normalized, nil
}

func consonantFromByte(value byte) byte {
	const consonants = "bcdfghjkmnpqrstvwxyz"
	return consonants[int(value)%len(consonants)]
}

func vowelFromByte(value byte) byte {
	const vowels = "aeiou"
	return vowels[int(value)%len(vowels)]
}

func stringPtrOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
