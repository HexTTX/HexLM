/******************************************************************************
 *  File: internal/services/admin_card_create_service.go
 *  Description: Business service for admin / card / service, providing AdminCardCreateInput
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
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrAdminCardCreateInvalidInput  = errors.New("单张制卡参数无效")
	ErrAdminCardCreateInvalidUsage  = errors.New("用途类型无效，只能是 login、recharge 或 unbind")
	ErrAdminCardCreateInvalidExpiry = errors.New("过期时间格式无效，应为 YYYY-MM-DD")
	ErrAdminCardCreateCodeExists    = errors.New("卡密已存在，请重新生成")
	ErrAdminCardCreateForbidden     = errors.New("应用不属于当前管理员")
)

// AdminCardCreateInput contains the shared REST and MCP single-card contract.
type AdminCardCreateInput struct {
	AppID             string
	Code              string
	Type              string
	UsageType         string
	TimeValue         int
	PointsValue       int
	IsPermanent       bool
	IsUnlimitedPoints bool
	UnbindQuota       int
	ExpiresAt         string
}

// CreateAdminCard creates one normalized manual card for an administrative surface.
func (s *AdminCardService) CreateAdminCard(input AdminCardCreateInput) (*models.Card, error) {
	input = normalizeAdminCardCreateInput(input)
	if !isValidAdminCardCreateInput(input) {
		return nil, ErrAdminCardCreateInvalidInput
	}

	exists, err := s.CardCodeExists(input.Code)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrAdminCardCreateCodeExists
	}

	timeValue, pointsValue := defaultAdminCardEntitlements(input)
	timeValue, pointsValue, err = NormalizeProductEntitlements(input.Type, input.IsPermanent, input.IsUnlimitedPoints, timeValue, pointsValue)
	if err != nil {
		return nil, err
	}

	usageType, validUsage := normalizeAdminCardUsageType(input.UsageType)
	if !validUsage {
		return nil, ErrAdminCardCreateInvalidUsage
	}
	contract, err := PrepareCardEntitlementContract(CardUsageContract{
		CardType:          input.Type,
		UsageType:         usageType,
		TimeValue:         timeValue,
		PointsValue:       pointsValue,
		IsPermanent:       input.IsPermanent,
		IsUnlimitedPoints: input.IsUnlimitedPoints,
		UnbindQuota:       input.UnbindQuota,
	})
	if err != nil {
		return nil, err
	}

	expiresAt, err := parseAdminCardExpiry(input.ExpiresAt)
	if err != nil {
		return nil, err
	}

	card := &models.Card{
		AppID:             input.AppID,
		Code:              input.Code,
		Type:              input.Type,
		UsageType:         contract.UsageType,
		TimeValue:         contract.TimeValue,
		PointsValue:       contract.PointsValue,
		IsPermanent:       contract.IsPermanent,
		IsUnlimitedPoints: contract.IsUnlimitedPoints,
		UnbindQuota:       contract.UnbindQuota,
		Status:            models.CardStatusUnused,
		ExpiresAt:         expiresAt,
		BatchNo:           newAdminCardBatchNo(),
	}
	if err := s.CreateCard(card); err != nil {
		if isAdminCardCodeConflict(err) {
			return nil, ErrAdminCardCreateCodeExists
		}
		return nil, err
	}
	return card, nil
}

// CreateAdminCardForOwner binds the application ownership check and card
// insertion to one transaction. It is intended for scoped integrations such
// as MCP where a caller-provided authorization snapshot is not trustworthy.
func (s *AdminCardService) CreateAdminCardForOwner(ctx context.Context, ownerID string, input AdminCardCreateInput) (*models.Card, error) {
	input = normalizeAdminCardCreateInput(input)
	if !isValidAdminCardCreateInput(input) {
		return nil, ErrAdminCardCreateInvalidInput
	}
	var card *models.Card
	// Keep the SQLite connection usable when a request is cancelled while a
	// driver callback is still unwinding; all mutation points re-check ctx.
	txDB := s.db.Session(&gorm.Session{NewDB: true}).WithContext(context.Background())
	err := txDB.Transaction(func(tx *gorm.DB) error {
		if err := s.assertAdminCardCreateAuthorized(tx, input, ownerID); err != nil {
			return err
		}
		prepared, err := s.createUniqueAdminCard(tx, ctx, input)
		if err != nil {
			return err
		}
		card = prepared
		return nil
	})
	if err != nil {
		return nil, err
	}
	return card, nil
}

// assertAdminCardCreateAuthorized 校验卡归属应用属于 owner。
func (s *AdminCardService) assertAdminCardCreateAuthorized(tx *gorm.DB, input AdminCardCreateInput, ownerID string) error {
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("app_id").Where("app_id = ? AND user_id = ?", input.AppID, ownerID).First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAdminCardCreateForbidden
		}
		return err
	}
	return nil
}

// createUniqueAdminCard 检查卡号唯一性后创建卡片，卡号冲突映射为存在错误。
func (s *AdminCardService) createUniqueAdminCard(tx *gorm.DB, ctx context.Context, input AdminCardCreateInput) (*models.Card, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	var exists int64
	if err := tx.Model(&models.Card{}).Where("code = ?", input.Code).Count(&exists).Error; err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, ErrAdminCardCreateCodeExists
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	prepared, err := prepareAdminCard(input)
	if err != nil {
		return nil, err
	}
	if err := tx.Create(prepared).Error; err != nil {
		if isAdminCardCodeConflict(err) {
			return nil, ErrAdminCardCreateCodeExists
		}
		return nil, err
	}
	return prepared, nil
}

func prepareAdminCard(input AdminCardCreateInput) (*models.Card, error) {
	timeValue, pointsValue := defaultAdminCardEntitlements(input)
	var err error
	timeValue, pointsValue, err = NormalizeProductEntitlements(input.Type, input.IsPermanent, input.IsUnlimitedPoints, timeValue, pointsValue)
	if err != nil {
		return nil, err
	}
	usageType, validUsage := normalizeAdminCardUsageType(input.UsageType)
	if !validUsage {
		return nil, ErrAdminCardCreateInvalidUsage
	}
	contract, err := PrepareCardEntitlementContract(CardUsageContract{
		CardType: input.Type, UsageType: usageType, TimeValue: timeValue,
		PointsValue: pointsValue, IsPermanent: input.IsPermanent,
		IsUnlimitedPoints: input.IsUnlimitedPoints, UnbindQuota: input.UnbindQuota,
	})
	if err != nil {
		return nil, err
	}
	expiresAt, err := parseAdminCardExpiry(input.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return &models.Card{AppID: input.AppID, Code: input.Code, Type: input.Type,
		UsageType: contract.UsageType, TimeValue: contract.TimeValue,
		PointsValue: contract.PointsValue, IsPermanent: contract.IsPermanent,
		IsUnlimitedPoints: contract.IsUnlimitedPoints, UnbindQuota: contract.UnbindQuota,
		Status: models.CardStatusUnused, ExpiresAt: expiresAt, BatchNo: newAdminCardBatchNo()}, nil
}

func newAdminCardBatchNo() string {
	// Keep the historical M prefix while fitting the card batch column's 32-byte limit.
	return "M" + strings.ReplaceAll(uuid.NewString(), "-", "")[:31]
}

func normalizeAdminCardCreateInput(input AdminCardCreateInput) AdminCardCreateInput {
	input.AppID = strings.TrimSpace(input.AppID)
	input.Code = strings.TrimSpace(input.Code)
	input.Type = strings.TrimSpace(input.Type)
	input.UsageType = strings.TrimSpace(input.UsageType)
	input.ExpiresAt = strings.TrimSpace(input.ExpiresAt)
	return input
}

func isValidAdminCardCreateInput(input AdminCardCreateInput) bool {
	return input.AppID != "" && input.Code != "" && input.Type != "" &&
		utf8.RuneCountInString(input.AppID) <= 36 && utf8.RuneCountInString(input.Code) <= 32 &&
		utf8.RuneCountInString(input.Type) <= 32 && utf8.RuneCountInString(input.UsageType) <= 20 &&
		utf8.RuneCountInString(input.ExpiresAt) <= 10 && input.TimeValue >= 0 &&
		input.PointsValue >= 0 && input.UnbindQuota >= 0
}

func defaultAdminCardEntitlements(input AdminCardCreateInput) (int, int) {
	timeValue := input.TimeValue
	pointsValue := input.PointsValue
	if cardType, ok := models.CardTypes[input.Type]; ok {
		if timeValue == 0 {
			timeValue = cardType.Time
		}
		if pointsValue == 0 {
			pointsValue = cardType.Points
		}
	}
	return timeValue, pointsValue
}

func normalizeAdminCardUsageType(usageType string) (string, bool) {
	if usageType == "" {
		return models.CardUsageLogin, true
	}
	return usageType, usageType == models.CardUsageLogin || usageType == models.CardUsageRecharge || usageType == models.CardUsageUnbind
}

func parseAdminCardExpiry(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.ParseInLocation("2006-01-02", value, biztime.GetBizLocation())
	if err != nil {
		return nil, ErrAdminCardCreateInvalidExpiry
	}
	parsed = parsed.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	return &parsed, nil
}

// IsAdminCardCreateValidationError identifies client-correctable single-card errors.
func IsAdminCardCreateValidationError(err error) bool {
	return errors.Is(err, ErrAdminCardCreateInvalidInput) ||
		errors.Is(err, ErrAdminCardCreateInvalidUsage) ||
		errors.Is(err, ErrAdminCardCreateInvalidExpiry) ||
		errors.Is(err, ErrInvalidCardUsageContract) ||
		errors.Is(err, ErrInvalidProductCardContract) ||
		errors.Is(err, ErrEntitlementKindsConflict) ||
		errors.Is(err, ErrPermanentEntitlementRequiresTimeProduct) ||
		errors.Is(err, ErrUnlimitedPointsEntitlementRequiresPointsProduct)
}

func isAdminCardCodeConflict(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") ||
		strings.Contains(message, "duplicate") ||
		strings.Contains(message, "duplicated")
}
