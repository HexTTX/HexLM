/******************************************************************************
 *  File: internal/services/admin_card_batch_service.go
 *  Description: Business service for admin / card / service, providing AdminCardBatchInput and related types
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
	"fmt"
	"sync"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

const MaxAdminCardBatchCount = 1000
const MaxAdminCardCodeGenerationAttempts = 32

var (
	ErrAdminCardBatchInvalidInput   = errors.New("批量制卡参数无效")
	ErrAdminCardBatchInvalidCount   = errors.New("生成数量必须在 1-1000 之间")
	ErrAdminCardBatchInvalidUsage   = errors.New("用途类型无效，只能是 login、recharge 或 unbind")
	ErrAdminCardBatchInvalidExpiry  = errors.New("过期时间格式无效，应为 YYYY-MM-DD")
	ErrAdminCardBatchCodeGeneration = errors.New("生成卡密失败")
	ErrAdminCardBatchUnauthorized   = errors.New("应用不属于当前操作主体")
)

// AdminCardBatchInput contains the shared REST and MCP batch-card contract.
// CodeGenerator is injectable so callers can preserve deterministic test hooks.
type AdminCardBatchInput struct {
	// ActorUserID binds authorization to the final persistence transaction.
	// Empty is reserved for trusted internal callers and legacy unit fixtures.
	ActorUserID       string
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
	Context           context.Context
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
	contract, expiresAt, batchNo, err := prepareAdminCardBatch(input)
	if err != nil {
		return nil, err
	}

	codeGenerator := input.CodeGenerator
	if codeGenerator == nil {
		codeGenerator = NewCardService(s.db).GenerateCardCode
	}
	cards, err := generateAdminBatchCards(input, contract, expiresAt, batchNo, codeGenerator)
	if err != nil {
		return nil, err
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := authorizeAdminCardBatchActor(tx, input); err != nil {
			return err
		}
		return createAdminCards(tx, cards)
	}); err != nil {
		return nil, err
	}
	return &AdminCardBatchResult{BatchNo: batchNo, Cards: cards}, nil
}

// authorizeAdminCardBatchActor 校验操作者为该应用所属管理员。
func authorizeAdminCardBatchActor(tx *gorm.DB, input AdminCardBatchInput) error {
	if input.ActorUserID == "" {
		return nil
	}
	var app models.App
	if err := tx.Where("app_id = ? AND user_id = ?", input.AppID, input.ActorUserID).First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAdminCardBatchUnauthorized
		}
		return err
	}
	return nil
}

// prepareAdminCardBatch 校验输入并归一化权益，产出契约、到期时间与批次号。
func prepareAdminCardBatch(input AdminCardBatchInput) (CardUsageContract, *time.Time, string, error) {
	if !isValidAdminCardBatchInput(input) {
		return CardUsageContract{}, nil, "", ErrAdminCardBatchInvalidInput
	}
	if input.Count < 1 || input.Count > MaxAdminCardBatchCount {
		return CardUsageContract{}, nil, "", ErrAdminCardBatchInvalidCount
	}

	timeValue, pointsValue := defaultAdminCardBatchEntitlements(input)
	timeValue, pointsValue, err := NormalizeProductEntitlements(input.Type, input.IsPermanent, input.IsUnlimitedPoints, timeValue, pointsValue)
	if err != nil {
		return CardUsageContract{}, nil, "", err
	}

	usageType, validUsage := normalizeAdminCardUsageType(input.UsageType)
	if !validUsage {
		return CardUsageContract{}, nil, "", ErrAdminCardBatchInvalidUsage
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
		return CardUsageContract{}, nil, "", err
	}

	expiresAt, err := parseAdminCardBatchExpiry(input.ExpiresAt)
	if err != nil {
		return CardUsageContract{}, nil, "", err
	}
	return contract, expiresAt, newAdminCardBatchNo(), nil
}

func isValidAdminCardBatchInput(input AdminCardBatchInput) bool {
	return input.AppID != "" && input.Type != ""
}

func defaultAdminCardBatchEntitlements(input AdminCardBatchInput) (int, int) {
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

func parseAdminCardBatchExpiry(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, ErrAdminCardBatchInvalidExpiry
	}
	parsed = parsed.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	return &parsed, nil
}

func generateAdminBatchCards(input AdminCardBatchInput, contract CardUsageContract, expiresAt *time.Time, batchNo string, codeGenerator func(string) (string, error)) ([]models.Card, error) {
	const maxConcurrency = 10
	semaphore := make(chan struct{}, maxConcurrency)
	var waitGroup sync.WaitGroup
	cards := make([]models.Card, input.Count)
	generationContext := input.Context
	if generationContext == nil {
		generationContext = context.Background()
	}
	state := &adminCardBatchGenerationState{generatedCodes: make(map[string]bool), ctx: generationContext, done: make(chan struct{})}
	task := &adminCardBatchGenerationTask{
		input:         input,
		contract:      contract,
		expiresAt:     expiresAt,
		batchNo:       batchNo,
		codeGenerator: codeGenerator,
		semaphore:     semaphore,
		state:         state,
		waitGroup:     &waitGroup,
		cards:         cards,
	}

	for index := range cards {
		waitGroup.Add(1)
		go generateAdminBatchCard(index, task)
	}

	waitGroup.Wait()
	if err := state.err(); err != nil {
		return nil, err
	}
	return cards, nil
}

type adminCardBatchGenerationTask struct {
	input         AdminCardBatchInput
	contract      CardUsageContract
	expiresAt     *time.Time
	batchNo       string
	codeGenerator func(string) (string, error)
	semaphore     chan struct{}
	state         *adminCardBatchGenerationState
	waitGroup     *sync.WaitGroup
	cards         []models.Card
}

type adminCardBatchGenerationState struct {
	mutex          sync.Mutex
	generatedCodes map[string]bool
	generateErr    error
	ctx            context.Context
	done           chan struct{}
	doneOnce       sync.Once
}

func generateAdminBatchCard(index int, task *adminCardBatchGenerationTask) {
	defer task.waitGroup.Done()
	select {
	case task.semaphore <- struct{}{}:
	case <-task.state.ctx.Done():
		task.state.setError(fmt.Errorf("%w: %w", ErrAdminCardBatchCodeGeneration, task.state.ctx.Err()))
		return
	case <-task.state.done:
		return
	}
	defer func() { <-task.semaphore }()

	code, ok := generateUniqueAdminCardCode(task.input.Prefix, task.codeGenerator, task.state)
	if !ok {
		return
	}
	task.cards[index] = models.Card{
		AppID:             task.input.AppID,
		Code:              code,
		Type:              task.input.Type,
		UsageType:         task.contract.UsageType,
		TimeValue:         task.contract.TimeValue,
		PointsValue:       task.contract.PointsValue,
		IsPermanent:       task.contract.IsPermanent,
		IsUnlimitedPoints: task.contract.IsUnlimitedPoints,
		UnbindQuota:       task.contract.UnbindQuota,
		Status:            models.CardStatusUnused,
		ExpiresAt:         task.expiresAt,
		BatchNo:           task.batchNo,
		Remark:            task.input.Remark,
	}
}

func generateUniqueAdminCardCode(prefix string, codeGenerator func(string) (string, error), state *adminCardBatchGenerationState) (string, bool) {
	for attempts := 0; attempts < MaxAdminCardCodeGenerationAttempts; attempts++ {
		select {
		case <-state.ctx.Done():
			state.setError(fmt.Errorf("%w: %w", ErrAdminCardBatchCodeGeneration, state.ctx.Err()))
			return "", false
		case <-state.done:
			return "", false
		default:
		}
		if state.err() != nil {
			return "", false
		}
		code, err := codeGenerator(prefix)
		if err != nil {
			state.setError(fmt.Errorf("%w: %w", ErrAdminCardBatchCodeGeneration, err))
			return "", false
		}
		if state.claimCode(code) {
			return code, true
		}
	}
	state.setError(fmt.Errorf("%w: exhausted %d attempts", ErrAdminCardBatchCodeGeneration, MaxAdminCardCodeGenerationAttempts))
	return "", false
}

func (state *adminCardBatchGenerationState) claimCode(code string) bool {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	if state.generatedCodes[code] {
		return false
	}
	state.generatedCodes[code] = true
	return true
}

func (state *adminCardBatchGenerationState) setError(err error) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	if state.generateErr == nil {
		state.generateErr = err
		state.doneOnce.Do(func() { close(state.done) })
	}
}

func (state *adminCardBatchGenerationState) err() error {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	return state.generateErr
}

// IsAdminCardBatchValidationError identifies errors that callers can return
// as request validation failures without treating storage failures as input errors.
func IsAdminCardBatchValidationError(err error) bool {
	return errors.Is(err, ErrAdminCardBatchInvalidInput) ||
		errors.Is(err, ErrAdminCardBatchInvalidCount) ||
		errors.Is(err, ErrAdminCardBatchInvalidUsage) ||
		errors.Is(err, ErrAdminCardBatchInvalidExpiry) ||
		errors.Is(err, ErrInvalidCardUsageContract) ||
		errors.Is(err, ErrInvalidProductCardContract) ||
		errors.Is(err, ErrEntitlementKindsConflict) ||
		errors.Is(err, ErrPermanentEntitlementRequiresTimeProduct) ||
		errors.Is(err, ErrUnlimitedPointsEntitlementRequiresPointsProduct)
}

// IsAdminCardBatchAuthorizationError identifies a final transaction scope miss.
func IsAdminCardBatchAuthorizationError(err error) bool {
	return errors.Is(err, ErrAdminCardBatchUnauthorized)
}
