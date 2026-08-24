/******************************************************************************
 *  File: internal/services/client_cloud_push_service.go
 *  Description: Business service for client / cloud / service, providing ClientCloudPushService and related types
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
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

var ErrClientCloudPushNotFound = errors.New("client cloud push not found")
var ErrClientCloudPushInvalidPagination = errors.New("client cloud push pagination is invalid")

// readCountIncrementSQL 是云推送已读计数的自增 SQL 表达式。
const (
	readCountIncrementSQL             = "read_count + ?"
	cloudPushReceiptIdentityPredicate = "app_id = ? AND push_id = ? AND license_user_id = ?"
)

const (
	clientCloudPushMaxPage     = 1_000_000
	clientCloudPushMaxPageSize = 100
)

// ClientCloudPushService 管理客户端云推送读取与回执。
type ClientCloudPushService struct {
	db *gorm.DB
}

// NewClientCloudPushService 创建客户端云推送服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewClientCloudPushService(db ...*gorm.DB) *ClientCloudPushService {
	selectedDB := selectServiceDB(db...)
	return &ClientCloudPushService{db: selectedDB}
}

// WithContext returns a service whose database work honors the supplied request context.
func (s *ClientCloudPushService) WithContext(ctx context.Context) *ClientCloudPushService {
	if ctx == nil {
		return s
	}
	return &ClientCloudPushService{db: s.db.WithContext(ctx)}
}

type ClientCloudPushListInput struct {
	AppID      string
	UserID     string
	DeviceID   string
	Page       int
	PageSize   int
	Type       string
	UnreadOnly bool
}

type ClientCloudPushItem struct {
	ID        string     `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	SentAt    *time.Time `json:"sent_at"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	Data      string     `json:"data"`
	Type      string     `json:"type"`
	Read      bool       `json:"read"`
	ReadAt    *time.Time `json:"read_at"`
}

type ClientCloudPushListResult struct {
	Total int64                 `json:"total"`
	Items []ClientCloudPushItem `json:"items"`
}

type ClientCloudPushReadInput struct {
	AppID     string
	UserID    string
	DeviceID  string
	SessionID string
	PushID    string
	Now       time.Time
}

type ClientCloudPushReadResult struct {
	ID     string
	ReadAt time.Time
}

// List 获取当前客户端可见的云推送列表。
func (s *ClientCloudPushService) List(input ClientCloudPushListInput) (*ClientCloudPushListResult, error) {
	if input.Page < 1 || input.Page > clientCloudPushMaxPage || input.PageSize < 1 || input.PageSize > clientCloudPushMaxPageSize {
		return nil, ErrClientCloudPushInvalidPagination
	}
	query := s.db.Model(&models.CloudPush{}).
		Where("cloud_pushes.app_id = ? AND cloud_pushes.status = ?", input.AppID, models.CloudPushStatusSent)

	if input.Type != "" && input.Type != "all" {
		query = query.Where("cloud_pushes.type = ?", input.Type)
	}

	targetCondition, targetArgs := buildClientCloudPushTargetCondition(input.UserID, input.DeviceID)
	query = query.Where(targetCondition, targetArgs...)

	if input.UnreadOnly {
		query = query.Joins(
			"LEFT JOIN cloud_push_receipts ON cloud_push_receipts.push_id = cloud_pushes.id AND cloud_push_receipts.app_id = ? AND cloud_push_receipts.license_user_id = ? AND cloud_push_receipts.deleted_at IS NULL",
			input.AppID,
			input.UserID,
		).Where("cloud_push_receipts.read_at IS NULL")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var pushes []models.CloudPush
	if err := query.Order("COALESCE(cloud_pushes.sent_at, cloud_pushes.created_at) DESC").
		Offset((input.Page - 1) * input.PageSize).
		Limit(input.PageSize).
		Find(&pushes).Error; err != nil {
		return nil, err
	}

	receiptByPushID, err := s.loadCloudPushReceipts(query.Statement.Context, input.AppID, input.UserID, pushes)
	if err != nil {
		return nil, err
	}

	items := make([]ClientCloudPushItem, 0, len(pushes))
	for _, push := range pushes {
		receipt, ok := receiptByPushID[push.ID]
		items = append(items, ClientCloudPushItem{
			ID:        push.ID,
			CreatedAt: push.CreatedAt,
			SentAt:    push.SentAt,
			Title:     push.Title,
			Content:   push.Content,
			Data:      push.Data,
			Type:      push.Type,
			Read:      ok && receipt.ReadAt != nil,
			ReadAt:    receipt.ReadAt,
		})
	}

	return &ClientCloudPushListResult{
		Total: total,
		Items: items,
	}, nil
}

// loadCloudPushReceipts 批量加载当前客户端对应的云推送回执；无推送时返回空映射。
func (s *ClientCloudPushService) loadCloudPushReceipts(ctx context.Context, appID, userID string, pushes []models.CloudPush) (map[string]models.CloudPushReceipt, error) {
	receiptByPushID := make(map[string]models.CloudPushReceipt)
	if len(pushes) == 0 {
		return receiptByPushID, nil
	}
	pushIDs := make([]string, 0, len(pushes))
	for _, push := range pushes {
		pushIDs = append(pushIDs, push.ID)
	}
	var receipts []models.CloudPushReceipt
	receiptDB := s.db.WithContext(ctx)
	if err := receiptDB.Where("app_id = ? AND license_user_id = ? AND push_id IN ?", appID, userID, pushIDs).
		Where("deleted_at IS NULL").
		Find(&receipts).Error; err != nil {
		return nil, err
	}
	for _, receipt := range receipts {
		receiptByPushID[receipt.PushID] = receipt
	}
	return receiptByPushID, nil
}

// MarkRead 标记当前客户端可见云推送为已读。
func (s *ClientCloudPushService) MarkRead(input ClientCloudPushReadInput) (*ClientCloudPushReadResult, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var push models.CloudPush
	if err := s.db.Where("id = ? AND app_id = ? AND status = ?", input.PushID, input.AppID, models.CloudPushStatusSent).First(&push).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClientCloudPushNotFound
		}
		return nil, err
	}
	if !clientCloudPushTargetsClient(&push, input.UserID, input.DeviceID) {
		return nil, ErrClientCloudPushNotFound
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		var receipt models.CloudPushReceipt
		err := tx.Unscoped().Where(cloudPushReceiptIdentityPredicate, input.AppID, push.ID, input.UserID).First(&receipt).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			receipt = models.CloudPushReceipt{
				AppID:         input.AppID,
				PushID:        push.ID,
				LicenseUserID: input.UserID,
				SessionID:     input.SessionID,
				ReadAt:        &now,
			}
			if err := tx.Create(&receipt).Error; err != nil {
				if !isCloudPushReceiptConflict(err) {
					return err
				}
				return markExistingCloudPushReceiptRead(tx, input, push.ID, now)
			}
			return tx.Model(&push).Update("read_count", gorm.Expr(readCountIncrementSQL, 1)).Error
		case err != nil:
			return err
		default:
			if receipt.DeletedAt.Valid {
				updates := map[string]interface{}{"deleted_at": nil, "read_at": now}
				if input.SessionID != "" {
					updates["session_id"] = input.SessionID
				}
				if err := tx.Unscoped().Model(&models.CloudPushReceipt{}).
					Where("id = ? AND deleted_at IS NOT NULL", receipt.ID).Updates(updates).Error; err != nil {
					return err
				}
				return tx.Model(&push).Update("read_count", gorm.Expr(readCountIncrementSQL, 1)).Error
			}
			if receipt.ReadAt != nil {
				return nil
			}
			updates := map[string]interface{}{
				"read_at": now,
			}
			if input.SessionID != "" {
				updates["session_id"] = input.SessionID
			}
			result := tx.Model(&models.CloudPushReceipt{}).
				Where("id = ? AND deleted_at IS NULL AND read_at IS NULL", receipt.ID).
				Updates(updates)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return nil
			}
			if result.RowsAffected != 1 {
				return err
			}
			return tx.Model(&push).Update("read_count", gorm.Expr(readCountIncrementSQL, 1)).Error
		}
	})
	if err != nil {
		return nil, err
	}
	var persistedReceipt models.CloudPushReceipt
	if err := s.db.Unscoped().Where(cloudPushReceiptIdentityPredicate, input.AppID, push.ID, input.UserID).First(&persistedReceipt).Error; err != nil {
		return nil, err
	}
	if persistedReceipt.ReadAt == nil {
		return nil, errors.New("client cloud push receipt has no read timestamp")
	}

	return &ClientCloudPushReadResult{
		ID:     push.ID,
		ReadAt: *persistedReceipt.ReadAt,
	}, nil
}

func markExistingCloudPushReceiptRead(tx *gorm.DB, input ClientCloudPushReadInput, pushID string, now time.Time) error {
	var receipt models.CloudPushReceipt
	if err := tx.Unscoped().Where(cloudPushReceiptIdentityPredicate, input.AppID, pushID, input.UserID).First(&receipt).Error; err != nil {
		return err
	}
	if receipt.DeletedAt.Valid {
		updates := map[string]interface{}{"deleted_at": nil, "read_at": now}
		if input.SessionID != "" {
			updates["session_id"] = input.SessionID
		}
		if err := tx.Unscoped().Model(&models.CloudPushReceipt{}).Where("id = ? AND deleted_at IS NOT NULL", receipt.ID).Updates(updates).Error; err != nil {
			return err
		}
		return tx.Model(&models.CloudPush{}).Where("id = ?", pushID).Update("read_count", gorm.Expr(readCountIncrementSQL, 1)).Error
	}
	if receipt.ReadAt != nil {
		return nil
	}
	updates := map[string]interface{}{"read_at": now}
	if input.SessionID != "" {
		updates["session_id"] = input.SessionID
	}
	result := tx.Model(&models.CloudPushReceipt{}).Where("id = ? AND deleted_at IS NULL AND read_at IS NULL", receipt.ID).Updates(updates)
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	return tx.Model(&models.CloudPush{}).Where("id = ?", pushID).Update("read_count", gorm.Expr(readCountIncrementSQL, 1)).Error
}

func isCloudPushReceiptConflict(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint failed") && strings.Contains(message, "cloud_push_receipts")
}

func buildClientCloudPushTargetCondition(userID string, deviceID string) (string, []interface{}) {
	clauses := []string{"cloud_pushes.target_type = ?"}
	args := []interface{}{"all"}

	if clause, clauseArgs := buildClientCloudPushCSVMatchClause("user", userID); clause != "" {
		clauses = append(clauses, clause)
		args = append(args, clauseArgs...)
	}
	if clause, clauseArgs := buildClientCloudPushCSVMatchClause("device", deviceID); clause != "" {
		clauses = append(clauses, clause)
		args = append(args, clauseArgs...)
	}

	return fmt.Sprintf("(%s)", strings.Join(clauses, " OR ")), args
}

func buildClientCloudPushCSVMatchClause(targetType string, value string) (string, []interface{}) {
	value = normalizeClientCloudPushTargetToken(value)
	if value == "" {
		return "", nil
	}

	normalizedColumn := "REPLACE(cloud_pushes.target_value, ' ', '')"
	escapedValue := escapeClientCloudPushLikePattern(value)
	clause := fmt.Sprintf(
		"(cloud_pushes.target_type = ? AND (%s = ? OR %s LIKE ? ESCAPE '\\' OR %s LIKE ? ESCAPE '\\' OR %s LIKE ? ESCAPE '\\'))",
		normalizedColumn,
		normalizedColumn,
		normalizedColumn,
		normalizedColumn,
	)

	return clause, []interface{}{
		targetType,
		value,
		escapedValue + ",%",
		"%," + escapedValue,
		"%," + escapedValue + ",%",
	}
}

func escapeClientCloudPushLikePattern(value string) string {
	replacer := strings.NewReplacer(
		"\\", "\\\\",
		"%", "\\%",
		"_", "\\_",
	)
	return replacer.Replace(value)
}

func clientCloudPushTargetsClient(push *models.CloudPush, userID string, deviceID string) bool {
	switch push.TargetType {
	case "all":
		return true
	case "user":
		return clientCloudPushContainsTargetValue(push.TargetValue, userID)
	case "device":
		return clientCloudPushContainsTargetValue(push.TargetValue, deviceID)
	default:
		return false
	}
}

func clientCloudPushContainsTargetValue(targetValue string, expected string) bool {
	expected = normalizeClientCloudPushTargetToken(expected)
	if expected == "" {
		return false
	}

	for _, item := range splitClientCloudPushTargetValue(targetValue) {
		if normalizeClientCloudPushTargetToken(item) == expected {
			return true
		}
	}
	return false
}

func normalizeClientCloudPushTargetToken(value string) string {
	return strings.ReplaceAll(strings.TrimSpace(value), " ", "")
}

func splitClientCloudPushTargetValue(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, item := range parts {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
