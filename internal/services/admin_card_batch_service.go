package services

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"hexlm/database/models"
)

const MaxAdminCardBatchCount = 1000

var (
	ErrAdminCardBatchInvalidInput   = errors.New("批量制卡参数无效")
	ErrAdminCardBatchInvalidCount   = errors.New("生成数量必须在 1-1000 之间")
	ErrAdminCardBatchInvalidUsage   = errors.New("用途类型无效，只能是 login、recharge 或 unbind")
	ErrAdminCardBatchCodeGeneration = errors.New("生成卡密失败")
)

// AdminCardBatchInput contains the shared REST and MCP batch-card contract.
// CodeGenerator is injectable so callers can preserve deterministic test hooks.
type AdminCardBatchInput struct {
	AppID             string
	Type              string
	UsageType         string
	Count             int
	TimeValue         int
	PointsValue       int
	IsPermanent       bool
	IsUnlimitedPoints bool
	UnbindQuota       int
	ExpiresAt         string
	Prefix            string
	Remark            string
	CodeGenerator     func(prefix string) (string, error)
}

// AdminCardBatchResult reports only non-sensitive batch metadata. Cards are
// retained for internal callers and must never be serialized to external MCP responses.
type AdminCardBatchResult struct {
	BatchNo string
	Cards   []models.Card
}

// GenerateCardBatch creates a normalized, persistent card batch. It is the
// single batch-generation implementation shared by administrative surfaces.
func (s *AdminCardService) GenerateCardBatch(input AdminCardBatchInput) (*AdminCardBatchResult, error) {
	if input.AppID == "" || input.Type == "" {
		return nil, ErrAdminCardBatchInvalidInput
	}
	if input.Count < 1 || input.Count > MaxAdminCardBatchCount {
		return nil, ErrAdminCardBatchInvalidCount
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
	timeValue, pointsValue, err := NormalizeProductEntitlements(input.Type, input.IsPermanent, input.IsUnlimitedPoints, timeValue, pointsValue)
	if err != nil {
		return nil, err
	}

	usageType := input.UsageType
	if usageType == "" {
		usageType = models.CardUsageLogin
	} else if usageType != models.CardUsageLogin && usageType != models.CardUsageRecharge && usageType != models.CardUsageUnbind {
		return nil, ErrAdminCardBatchInvalidUsage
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
		if parsed, parseErr := time.Parse("2006-01-02", input.ExpiresAt); parseErr == nil {
			parsed = parsed.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
			expiresAt = &parsed
		}
	}

	codeGenerator := input.CodeGenerator
	if codeGenerator == nil {
		codeGenerator = NewCardService(s.db).GenerateCardCode
	}
	batchNo := fmt.Sprintf("B%s", time.Now().Format("20060102150405"))
	cards, err := generateAdminBatchCards(input, contract, expiresAt, batchNo, codeGenerator)
	if err != nil {
		return nil, err
	}
	if err := s.CreateCards(cards); err != nil {
		return nil, err
	}
	return &AdminCardBatchResult{BatchNo: batchNo, Cards: cards}, nil
}

func generateAdminBatchCards(input AdminCardBatchInput, contract CardUsageContract, expiresAt *time.Time, batchNo string, codeGenerator func(string) (string, error)) ([]models.Card, error) {
	const maxConcurrency = 10
	semaphore := make(chan struct{}, maxConcurrency)
	var waitGroup sync.WaitGroup
	var mutex sync.Mutex
	cards := make([]models.Card, input.Count)
	generatedCodes := make(map[string]bool)
	var generateErr error

	for index := range cards {
		waitGroup.Add(1)
		go func(index int) {
			defer waitGroup.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			var code string
			for {
				generatedCode, err := codeGenerator(input.Prefix)
				if err != nil {
					mutex.Lock()
					if generateErr == nil {
						generateErr = fmt.Errorf("%w: %w", ErrAdminCardBatchCodeGeneration, err)
					}
					mutex.Unlock()
					return
				}

				mutex.Lock()
				exists := generatedCodes[generatedCode]
				if !exists {
					generatedCodes[generatedCode] = true
				}
				mutex.Unlock()
				if !exists {
					code = generatedCode
					break
				}
			}

			cards[index] = models.Card{
				AppID:             input.AppID,
				Code:              code,
				Type:              input.Type,
				UsageType:         contract.UsageType,
				TimeValue:         contract.TimeValue,
				PointsValue:       contract.PointsValue,
				IsPermanent:       contract.IsPermanent,
				IsUnlimitedPoints: contract.IsUnlimitedPoints,
				UnbindQuota:       contract.UnbindQuota,
				Status:            models.CardStatusUnused,
				ExpiresAt:         expiresAt,
				BatchNo:           batchNo,
				Remark:            input.Remark,
			}
		}(index)
	}

	waitGroup.Wait()
	if generateErr != nil {
		return nil, generateErr
	}
	return cards, nil
}

// IsAdminCardBatchValidationError identifies errors that callers can return
// as request validation failures without treating storage failures as input errors.
func IsAdminCardBatchValidationError(err error) bool {
	return errors.Is(err, ErrAdminCardBatchInvalidInput) ||
		errors.Is(err, ErrAdminCardBatchInvalidCount) ||
		errors.Is(err, ErrAdminCardBatchInvalidUsage) ||
		errors.Is(err, ErrInvalidCardUsageContract) ||
		errors.Is(err, ErrInvalidProductCardContract) ||
		errors.Is(err, ErrEntitlementKindsConflict) ||
		errors.Is(err, ErrPermanentEntitlementRequiresTimeProduct) ||
		errors.Is(err, ErrUnlimitedPointsEntitlementRequiresPointsProduct)
}
