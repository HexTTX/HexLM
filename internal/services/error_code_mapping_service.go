/******************************************************************************
 *  File: internal/services/error_code_mapping_service.go
 *  Description: Business service for code / service, providing ErrorCodeMappedConflictError and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"sort"
	"strconv"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const errorCodeMappingScopeCondition = "app_id = ? AND original_code = ?"

var (
	ErrErrorCodeAppNotFound         = errors.New("error code app not found")
	ErrErrorCodeActiveAppNotFound   = errors.New("active error code app not found")
	ErrErrorCodeMappedDuplicate     = errors.New("mapped code duplicate in request")
	ErrErrorCodeInvalidOriginalCode = errors.New("invalid original error code")
)

// ErrorCodeMappedConflictError 表示 mapped code 与其它 original code 冲突。
type ErrorCodeMappedConflictError struct {
	MappedCode int
}

func (e *ErrorCodeMappedConflictError) Error() string {
	return fmt.Sprintf("mapped code %d conflicts with another original code", e.MappedCode)
}

// SaveErrorCodeMappingInput 是单个状态码映射保存参数。
type SaveErrorCodeMappingInput struct {
	AppID        string
	OriginalCode int
	MappedCode   int
}

type batchErrorCodeMapping struct {
	originalCode int
	mappedCode   int
}

// ErrorCodeMappingService 管理状态码映射 DB 访问。
type ErrorCodeMappingService struct {
	db *gorm.DB
}

// NewErrorCodeMappingService 创建状态码映射服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewErrorCodeMappingService(db ...*gorm.DB) *ErrorCodeMappingService {
	selectedDB := selectServiceDB(db...)
	return &ErrorCodeMappingService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *ErrorCodeMappingService) WithContext(ctx context.Context) *ErrorCodeMappingService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// ListMappingsForOwner 获取管理员自有应用的状态码映射。
func (s *ErrorCodeMappingService) ListMappingsForOwner(userID, appID string) (map[int]int, error) {
	if err := s.ensureOwnedApp(userID, appID); err != nil {
		return nil, err
	}
	return s.mappingMap(appID)
}

// SaveMapping 创建或更新单个状态码映射。
func (s *ErrorCodeMappingService) SaveMapping(userID string, input SaveErrorCodeMappingInput) (*models.ErrorCodeMapping, error) {
	if err := s.ensureOwnedApp(userID, input.AppID); err != nil {
		return nil, err
	}
	if err := s.ensureMappedCodeAvailable(input.AppID, input.MappedCode, input.OriginalCode); err != nil {
		return nil, err
	}

	var mapping models.ErrorCodeMapping
	err := s.db.Where(errorCodeMappingScopeCondition, input.AppID, input.OriginalCode).First(&mapping).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if errors.Is(err, gorm.ErrRecordNotFound) {
		mapping = models.ErrorCodeMapping{
			AppID:        input.AppID,
			OriginalCode: input.OriginalCode,
			MappedCode:   input.MappedCode,
		}
		if err := s.db.Create(&mapping).Error; err != nil {
			return nil, err
		}
		return &mapping, nil
	}

	mapping.MappedCode = input.MappedCode
	if err := s.db.Save(&mapping).Error; err != nil {
		return nil, err
	}
	return &mapping, nil
}

// BatchSaveMappings 批量创建或更新状态码映射。
func (s *ErrorCodeMappingService) BatchSaveMappings(userID, appID string, mappings map[string]int, now time.Time) error {
	if now.IsZero() {
		now = time.Now()
	}
	if err := s.ensureOwnedApp(userID, appID); err != nil {
		return err
	}
	entries, err := normalizeBatchMappings(mappings)
	if err != nil {
		return err
	}
	if err := ensureNoDuplicateMappedCodes(entries); err != nil {
		return err
	}
	if err := s.ensureBatchMappedCodesAvailable(appID, entries); err != nil {
		return err
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		return saveBatchMappings(tx, appID, entries, now)
	})
}

func saveBatchMappings(db *gorm.DB, appID string, entries []batchErrorCodeMapping, now time.Time) error {
	for _, entry := range entries {
		var mapping models.ErrorCodeMapping
		err := db.Where(errorCodeMappingScopeCondition, appID, entry.originalCode).First(&mapping).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			mapping = models.ErrorCodeMapping{
				AppID:        appID,
				OriginalCode: entry.originalCode,
				MappedCode:   entry.mappedCode,
				CreatedAt:    now,
			}
			if err := db.Create(&mapping).Error; err != nil {
				return err
			}
			continue
		}
		mapping.MappedCode = entry.mappedCode
		mapping.UpdatedAt = now
		if err := db.Save(&mapping).Error; err != nil {
			return err
		}
	}
	return nil
}

// GenerateRandomMappings 为应用生成默认状态码映射。
func (s *ErrorCodeMappingService) GenerateRandomMappings(userID, appID string, now time.Time) (map[int]int, error) {
	if now.IsZero() {
		now = time.Now()
	}
	var mappings map[int]int
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		mappings, err = s.generateRandomMappingsTx(tx, userID, appID, now)
		return err
	})
	return mappings, err
}

// generateRandomMappingsTx 在事务内为应用生成随机映射并持久化新条目。
func (s *ErrorCodeMappingService) generateRandomMappingsTx(tx *gorm.DB, userID, appID string, now time.Time) (map[int]int, error) {
	var app models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("app_id = ? AND user_id = ?", appID, userID).First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrErrorCodeAppNotFound
		}
		return nil, err
	}
	var existingMappings []models.ErrorCodeMapping
	if err := tx.Where("app_id = ?", appID).Find(&existingMappings).Error; err != nil {
		return nil, err
	}

	mappedSet := make(map[int]bool)
	existingByOriginal := make(map[int]int)
	for _, mapping := range existingMappings {
		mappedSet[mapping.MappedCode] = true
		existingByOriginal[mapping.OriginalCode] = mapping.MappedCode
	}

	mappings := make(map[int]int)
	for _, original := range models.GetDefaultMappings() {
		if mapped, ok := existingByOriginal[original]; ok {
			mappings[original] = mapped
			continue
		}

		mapped := generateAvailableMappedCode(mappedSet)
		mappedSet[mapped] = true
		mappings[original] = mapped
	}

	for original, mapped := range mappings {
		if _, ok := existingByOriginal[original]; ok {
			continue
		}
		mapping := models.ErrorCodeMapping{
			AppID:        appID,
			OriginalCode: original,
			MappedCode:   mapped,
			CreatedAt:    now,
		}
		if err := tx.Create(&mapping).Error; err != nil {
			return nil, err
		}
	}
	return mappings, nil
}

// DeleteMapping 删除状态码映射。
func (s *ErrorCodeMappingService) DeleteMapping(userID, appID string, originalCode int) error {
	if err := s.ensureOwnedApp(userID, appID); err != nil {
		return err
	}
	return s.db.Where(errorCodeMappingScopeCondition, appID, originalCode).Delete(&models.ErrorCodeMapping{}).Error
}

// ListActiveAppMappings 获取启用应用的状态码映射。
func (s *ErrorCodeMappingService) ListActiveAppMappings(appID string) (map[int]int, error) {
	var app models.App
	if err := s.db.Where("app_id = ? AND status = ?", appID, "active").First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrErrorCodeActiveAppNotFound
		}
		return nil, err
	}
	return s.mappingMap(appID)
}

// ListRuntimeMappings 获取运行时中间件使用的状态码映射。
func (s *ErrorCodeMappingService) ListRuntimeMappings(appID string) (map[int]int, error) {
	return s.mappingMap(appID)
}

func (s *ErrorCodeMappingService) ensureOwnedApp(userID, appID string) error {
	var app models.App
	if err := s.db.Where("app_id = ? AND user_id = ?", appID, userID).First(&app).Error; err != nil {
		return ErrErrorCodeAppNotFound
	}
	return nil
}

func (s *ErrorCodeMappingService) mappingMap(appID string) (map[int]int, error) {
	var mappings []models.ErrorCodeMapping
	if err := s.db.Where("app_id = ?", appID).Find(&mappings).Error; err != nil {
		return nil, err
	}

	result := make(map[int]int)
	for _, mapping := range mappings {
		result[mapping.OriginalCode] = mapping.MappedCode
	}
	return result, nil
}

func (s *ErrorCodeMappingService) ensureMappedCodeAvailable(appID string, mappedCode int, originalCode int) error {
	var existing models.ErrorCodeMapping
	err := s.db.Where("app_id = ? AND mapped_code = ? AND original_code != ?", appID, mappedCode, originalCode).First(&existing).Error
	if err == nil {
		return &ErrorCodeMappedConflictError{MappedCode: mappedCode}
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}

func (s *ErrorCodeMappingService) ensureBatchMappedCodesAvailable(appID string, mappings []batchErrorCodeMapping) error {
	for _, mapping := range mappings {
		if err := s.ensureMappedCodeAvailable(appID, mapping.mappedCode, mapping.originalCode); err != nil {
			return err
		}
	}
	return nil
}

func ensureNoDuplicateMappedCodes(mappings []batchErrorCodeMapping) error {
	mappedCodes := make(map[int]bool)
	for _, mapping := range mappings {
		if mappedCodes[mapping.mappedCode] {
			return ErrErrorCodeMappedDuplicate
		}
		mappedCodes[mapping.mappedCode] = true
	}
	return nil
}

func normalizeBatchMappings(mappings map[string]int) ([]batchErrorCodeMapping, error) {
	entries := make([]batchErrorCodeMapping, 0, len(mappings))
	originalCodes := make(map[int]bool, len(mappings))
	for originalStr, mappedCode := range mappings {
		originalCode, err := parseOriginalCode(originalStr)
		if err != nil {
			return nil, err
		}
		if originalCodes[originalCode] {
			return nil, ErrErrorCodeInvalidOriginalCode
		}
		originalCodes[originalCode] = true
		entries = append(entries, batchErrorCodeMapping{originalCode: originalCode, mappedCode: mappedCode})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].originalCode < entries[j].originalCode
	})
	return entries, nil
}

func parseOriginalCode(value string) (int, error) {
	original, err := strconv.Atoi(value)
	if err != nil {
		return 0, ErrErrorCodeInvalidOriginalCode
	}
	return original, nil
}

func generateAvailableMappedCode(mappedSet map[int]bool) int {
	for {
		mapped := models.GenerateRandomMappedCode()
		if !mappedSet[mapped] {
			return mapped
		}
		time.Sleep(time.Nanosecond)
	}
}
