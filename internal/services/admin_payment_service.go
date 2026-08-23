/******************************************************************************
 *  File: internal/services/admin_payment_service.go
 *  Description: Business service for admin / payment / service, providing AdminPaymentChannelFilters and related types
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
	"encoding/json"
	"errors"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrPaymentChannelReconciliationCaseNotFound = errors.New("payment channel reconciliation case not found")
var ErrInvalidPromotionStatus = errors.New("invalid promotion status")
var ErrInvalidPaymentChannelConfig = errors.New("invalid payment channel config")

// AdminPaymentChannelFilters 管理后台支付渠道筛选条件。
type AdminPaymentChannelFilters struct {
	Status string
	Type   string
}

// AdminPaymentChannelListResult 管理后台支付渠道列表结果。
type AdminPaymentChannelListResult struct {
	Total int64
	Items []models.PaymentChannel
}

// AdminPaymentChannelSortOrder 管理后台支付渠道排序项。
type AdminPaymentChannelSortOrder struct {
	ID        string
	SortOrder int
}

// AdminPromotionFilters 管理后台促销活动筛选条件。
type AdminPromotionFilters struct {
	AppID   string
	Status  string
	Type    string
	Keyword string
}

// AdminPromotionListResult 管理后台促销活动列表结果。
type AdminPromotionListResult struct {
	Total int64
	Items []models.Promotion
}

// AdminPromotionStats 管理后台促销活动统计。
type AdminPromotionStats struct {
	Total  int64
	Active int64
	Ended  int64
	Draft  int64
}

// AdminPaymentService 管理后台支付配置 DB 访问。
type AdminPaymentService struct {
	db *gorm.DB
}

// NewAdminPaymentService 创建管理后台支付配置服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAdminPaymentService(db ...*gorm.DB) *AdminPaymentService {
	selectedDB := selectServiceDB(db...)
	return &AdminPaymentService{db: selectedDB}
}

// ListPaymentChannels 查询支付渠道列表。
func (s *AdminPaymentService) ListPaymentChannels(userID string, filters AdminPaymentChannelFilters, page, pageSize int) (*AdminPaymentChannelListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.applyPaymentChannelFilters(s.db.Model(&models.PaymentChannel{}).Where("user_id = ?", userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.PaymentChannel
	if err := query.Order("sort_order ASC, created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &AdminPaymentChannelListResult{Total: total, Items: items}, nil
}

// GetPaymentChannelForUser 读取管理员名下支付渠道。
func (s *AdminPaymentService) GetPaymentChannelForUser(id, userID string) (*models.PaymentChannel, error) {
	var item models.PaymentChannel
	if err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// CreatePaymentChannel 创建支付渠道。
func (s *AdminPaymentService) CreatePaymentChannel(channel *models.PaymentChannel) error {
	return s.db.Create(channel).Error
}

// UpdatePaymentChannel 更新支付渠道并重新读取。
func (s *AdminPaymentService) UpdatePaymentChannel(channel *models.PaymentChannel, updates map[string]interface{}) (*models.PaymentChannel, error) {
	updates, err := allowUpdateFields(updates,
		"name", "code", "type", "icon", "remark", "config", "fee_rate", "fixed_fee",
		"min_amount", "max_amount", "status", "sort_order",
	)
	if err != nil {
		return nil, err
	}
	if config, ok := updates["config"].(string); ok {
		var incomingData map[string]interface{}
		if err := json.Unmarshal([]byte(config), &incomingData); err != nil || incomingData == nil {
			return nil, ErrInvalidPaymentChannelConfig
		}
		updates["config"] = mergePaymentChannelConfig(channel.Config, config)
	}
	if err := s.db.Model(channel).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := s.db.Where("id = ?", channel.ID).First(channel).Error; err != nil {
		return nil, err
	}
	return channel, nil
}

// DeletePaymentChannel 删除支付渠道。
func (s *AdminPaymentService) DeletePaymentChannel(channel *models.PaymentChannel) error {
	return s.db.Delete(channel).Error
}

// SortPaymentChannels 批量更新支付渠道排序。
func (s *AdminPaymentService) SortPaymentChannels(userID string, orders []AdminPaymentChannelSortOrder) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, order := range orders {
			if err := tx.Model(&models.PaymentChannel{}).
				Where("id = ? AND user_id = ?", order.ID, userID).
				Update("sort_order", order.SortOrder).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ListPaymentChannelsForHealth 查询当前管理员支付渠道用于健康检查。
func (s *AdminPaymentService) ListPaymentChannelsForHealth(userID string) ([]models.PaymentChannel, error) {
	var channels []models.PaymentChannel
	if err := s.db.Where("user_id = ?", userID).Order("sort_order ASC").Find(&channels).Error; err != nil {
		return nil, err
	}
	return channels, nil
}

// ListPaymentChannelReconciliationCases lists pending historical channel mappings owned by an administrator.
func (s *AdminPaymentService) ListPaymentChannelReconciliationCases(userID, appID string) ([]models.PaymentChannelReconciliationCase, error) {
	if !s.db.Migrator().HasTable(&models.PaymentChannelReconciliationCase{}) {
		return []models.PaymentChannelReconciliationCase{}, nil
	}
	query := s.db.Model(&models.PaymentChannelReconciliationCase{}).
		Joins("JOIN apps ON apps.app_id = payment_channel_reconciliation_cases.app_id").
		Where("apps.user_id = ? AND payment_channel_reconciliation_cases.status = ?", userID, models.PaymentChannelReconciliationStatusPending)
	if appID != "" {
		query = query.Where("payment_channel_reconciliation_cases.app_id = ?", appID)
	}
	var cases []models.PaymentChannelReconciliationCase
	if err := query.Order("payment_channel_reconciliation_cases.created_at ASC, payment_channel_reconciliation_cases.case_id ASC").Find(&cases).Error; err != nil {
		return nil, err
	}
	return cases, nil
}

// ResolvePaymentChannelReconciliationCase assigns a proven channel to one legacy order.
func (s *AdminPaymentService) ResolvePaymentChannelReconciliationCase(orderID, channelID, userID string) (string, error) {
	if orderID == "" || channelID == "" || userID == "" {
		return "", ErrPaymentChannelReconciliationCaseNotFound
	}
	var appID string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		resolvedAppID, err := resolvePaymentChannelReconciliationCaseTx(tx, orderID, channelID, userID)
		if err != nil {
			return err
		}
		appID = resolvedAppID
		return nil
	})
	return appID, err
}

// resolvePaymentChannelReconciliationCaseTx 校验对账单、订单归属与渠道后完成绑定。
func resolvePaymentChannelReconciliationCaseTx(tx *gorm.DB, orderID, channelID, userID string) (string, error) {
	var reconciliationCase models.PaymentChannelReconciliationCase
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_id = ? AND status = ?", orderID, models.PaymentChannelReconciliationStatusPending).First(&reconciliationCase).Error; err != nil {
		return "", ErrPaymentChannelReconciliationCaseNotFound
	}
	var order models.Order
	if err := tx.Where("order_id = ? AND app_id = ?", orderID, reconciliationCase.AppID).First(&order).Error; err != nil {
		return "", ErrPaymentChannelReconciliationCaseNotFound
	}
	var app models.App
	if err := tx.Select("user_id").Where("app_id = ? AND user_id = ?", order.AppID, userID).First(&app).Error; err != nil {
		return "", ErrPaymentChannelReconciliationCaseNotFound
	}
	var channel models.PaymentChannel
	if err := tx.Where("id = ? AND user_id = ? AND status = ?", channelID, app.UserID, models.PaymentChannelStatusActive).First(&channel).Error; err != nil {
		return "", ErrPaymentChannelReconciliationCaseNotFound
	}
	orderResult := tx.Model(&models.Order{}).Where("order_id = ? AND payment_channel_id IS NULL", orderID).
		Update("payment_channel_id", channel.ID)
	if orderResult.Error != nil {
		return "", orderResult.Error
	}
	if orderResult.RowsAffected == 0 {
		return "", ErrPaymentChannelReconciliationCaseNotFound
	}
	resolvedAt := time.Now()
	caseResult := tx.Model(&models.PaymentChannelReconciliationCase{}).
		Where("case_id = ? AND status = ?", reconciliationCase.CaseID, models.PaymentChannelReconciliationStatusPending).
		Updates(map[string]interface{}{
			"status":              models.PaymentChannelReconciliationStatusResolved,
			"resolved_channel_id": channel.ID,
			"resolved_by":         userID,
			"resolved_at":         resolvedAt,
			"updated_at":          resolvedAt,
		})
	if caseResult.Error != nil {
		return "", caseResult.Error
	}
	if caseResult.RowsAffected == 0 {
		return "", ErrPaymentChannelReconciliationCaseNotFound
	}
	return order.AppID, nil
}

// ListPromotions 查询促销活动列表。
func (s *AdminPaymentService) ListPromotions(userID string, filters AdminPromotionFilters, page, pageSize int) (*AdminPromotionListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.applyPromotionFilters(s.db.Model(&models.Promotion{}).Where("user_id = ?", userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.Promotion
	if err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &AdminPromotionListResult{Total: total, Items: items}, nil
}

// GetPromotionStats 获取促销活动统计。
func (s *AdminPaymentService) GetPromotionStats(userID, appID string) (AdminPromotionStats, error) {
	var stats AdminPromotionStats
	if err := s.applyPromotionAppFilter(s.db.Model(&models.Promotion{}).Where("user_id = ?", userID), appID).Count(&stats.Total).Error; err != nil {
		return stats, err
	}
	if err := s.applyPromotionAppFilter(s.db.Model(&models.Promotion{}).Where("user_id = ?", userID), appID).Where("status = ?", "active").Count(&stats.Active).Error; err != nil {
		return stats, err
	}
	if err := s.applyPromotionAppFilter(s.db.Model(&models.Promotion{}).Where("user_id = ?", userID), appID).Where("status = ?", "ended").Count(&stats.Ended).Error; err != nil {
		return stats, err
	}
	if err := s.applyPromotionAppFilter(s.db.Model(&models.Promotion{}).Where("user_id = ?", userID), appID).Where("status = ?", "draft").Count(&stats.Draft).Error; err != nil {
		return stats, err
	}
	return stats, nil
}

// GetPromotionForUser 读取管理员名下促销活动。
func (s *AdminPaymentService) GetPromotionForUser(id, userID string) (*models.Promotion, error) {
	var item models.Promotion
	if err := s.db.Where("channel_id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// CreatePromotion 创建促销活动。
func (s *AdminPaymentService) CreatePromotion(promotion *models.Promotion) error {
	if promotion != nil && strings.TrimSpace(promotion.Code) != "" {
		promotion.Code = strings.ToUpper(strings.TrimSpace(promotion.Code))
		var count int64
		if err := s.db.Model(&models.Promotion{}).Where("app_id = ? AND code = ?", promotion.AppID, strings.TrimSpace(promotion.Code)).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrShopPromotionCodeConflict
		}
	}
	if err := s.db.Create(promotion).Error; err != nil {
		if isPromotionCodeConflictError(err) {
			return ErrShopPromotionCodeConflict
		}
		return err
	}
	return nil
}

// UpdatePromotion 更新促销活动并重新读取。
func (s *AdminPaymentService) UpdatePromotion(promotion *models.Promotion, updates map[string]interface{}) (*models.Promotion, error) {
	updates, err := allowUpdateFields(updates,
		"name", "description", "banner", "code", "type", "discount_type", "discount_value", "gift_time", "gift_points",
		"min_purchase", "max_usage_total", "max_usage_user", "apply_to_products", "apply_to_users", "start_at", "end_at", "status",
	)
	if err != nil {
		return nil, err
	}
	if rawCode, ok := updates["code"].(string); ok {
		code := strings.ToUpper(strings.TrimSpace(rawCode))
		updates["code"] = code
		if code != "" {
			var count int64
			if err := s.db.Model(&models.Promotion{}).Where("app_id = ? AND code = ? AND channel_id <> ?", promotion.AppID, code, promotion.ChannelID).Count(&count).Error; err != nil {
				return nil, err
			}
			if count > 0 {
				return nil, ErrShopPromotionCodeConflict
			}
		}
	}
	if err := s.db.Model(promotion).Updates(updates).Error; err != nil {
		if isPromotionCodeConflictError(err) {
			return nil, ErrShopPromotionCodeConflict
		}
		return nil, err
	}
	if err := s.db.Where("channel_id = ?", promotion.ChannelID).First(promotion).Error; err != nil {
		return nil, err
	}
	return promotion, nil
}

// DeletePromotion 删除促销活动。
func (s *AdminPaymentService) DeletePromotion(promotion *models.Promotion) error {
	return s.db.Delete(promotion).Error
}

// UpdatePromotionStatus 更新促销活动状态。
func (s *AdminPaymentService) UpdatePromotionStatus(promotion *models.Promotion, status string) error {
	if !isValidPromotionStatus(status) {
		return ErrInvalidPromotionStatus
	}
	return s.db.Model(promotion).Update("status", status).Error
}

func (s *AdminPaymentService) applyPaymentChannelFilters(query *gorm.DB, filters AdminPaymentChannelFilters) *gorm.DB {
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}
	if filters.Type != "" && filters.Type != "all" {
		query = query.Where("type = ?", filters.Type)
	}
	return query
}

func (s *AdminPaymentService) applyPromotionFilters(query *gorm.DB, filters AdminPromotionFilters) *gorm.DB {
	query = s.applyPromotionAppFilter(query, filters.AppID)
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}
	if filters.Type != "" && filters.Type != "all" {
		query = query.Where("type = ?", filters.Type)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("name LIKE ? OR description LIKE ? OR channel_id LIKE ?", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	return query
}

func (s *AdminPaymentService) applyPromotionAppFilter(query *gorm.DB, appID string) *gorm.DB {
	if appID != "" {
		query = query.Where("app_id = ? OR app_id = '' OR app_id = 0", appID)
	}
	return query
}

func isValidPromotionStatus(status string) bool {
	switch status {
	case models.PromotionStatusDraft, models.PromotionStatusActive, models.PromotionStatusPaused, models.PromotionStatusEnded:
		return true
	default:
		return false
	}
}

func isPromotionCodeConflictError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "idx_promotions_app_code") ||
		strings.Contains(message, "promotions.app_id") && strings.Contains(message, "promotions.code")
}
