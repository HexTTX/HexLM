package services

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"

	"gorm.io/gorm"
)

var (
	ErrAdminCardCreateInvalidInput  = errors.New("单张制卡参数无效")
	ErrAdminCardCreateInvalidUsage  = errors.New("用途类型无效，只能是 login、recharge 或 unbind")
	ErrAdminCardCreateInvalidExpiry = errors.New("过期时间格式无效，应为 YYYY-MM-DD")
	ErrAdminCardCreateCodeExists    = errors.New("卡密已存在，请重新生成")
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
	input.AppID = strings.TrimSpace(input.AppID)
	input.Code = strings.TrimSpace(input.Code)
	input.Type = strings.TrimSpace(input.Type)
	input.UsageType = strings.TrimSpace(input.UsageType)
	input.ExpiresAt = strings.TrimSpace(input.ExpiresAt)
	if input.AppID == "" || input.Code == "" || input.Type == "" ||
		utf8.RuneCountInString(input.AppID) > 36 || utf8.RuneCountInString(input.Code) > 32 ||
		utf8.RuneCountInString(input.Type) > 32 || utf8.RuneCountInString(input.UsageType) > 20 ||
		utf8.RuneCountInString(input.ExpiresAt) > 10 || input.TimeValue < 0 ||
		input.PointsValue < 0 || input.UnbindQuota < 0 {
		return nil, ErrAdminCardCreateInvalidInput
	}

	exists, err := s.CardCodeExists(input.Code)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrAdminCardCreateCodeExists
	}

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
	timeValue, pointsValue, err = NormalizeProductEntitlements(
		input.Type,
		input.IsPermanent,
		input.IsUnlimitedPoints,
		timeValue,
		pointsValue,
	)
	if err != nil {
		return nil, err
	}

	usageType := input.UsageType
	if usageType == "" {
		usageType = models.CardUsageLogin
	} else if usageType != models.CardUsageLogin && usageType != models.CardUsageRecharge && usageType != models.CardUsageUnbind {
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

	var expiresAt *time.Time
	if input.ExpiresAt != "" {
		parsed, parseErr := time.Parse("2006-01-02", input.ExpiresAt)
		if parseErr != nil {
			return nil, ErrAdminCardCreateInvalidExpiry
		}
		parsed = parsed.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
		expiresAt = &parsed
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
		BatchNo:           "M" + time.Now().Format("20060102150405"),
	}
	if err := s.CreateCard(card); err != nil {
		if isAdminCardCodeConflict(err) {
			return nil, ErrAdminCardCreateCodeExists
		}
		return nil, err
	}
	return card, nil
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
