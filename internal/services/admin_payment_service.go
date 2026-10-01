package services

import (
	"encoding/json"
	"errors"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// ErrInvalidPaymentChannelConfig rejects a channel config that is not a JSON object.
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

	query := s.applyPaymentChannelFilters(s.db.Model(&models.PaymentChannel{}).Where(serviceUserIDScope, userID), filters)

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
	if err := s.db.Where(serviceIDUserScope, id, userID).First(&item).Error; err != nil {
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
				Where(serviceIDUserScope, order.ID, userID).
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
	if err := s.db.Where(serviceUserIDScope, userID).Order("sort_order ASC").Find(&channels).Error; err != nil {
		return nil, err
	}
	return channels, nil
}

func (s *AdminPaymentService) applyPaymentChannelFilters(query *gorm.DB, filters AdminPaymentChannelFilters) *gorm.DB {
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(serviceStatusScope, filters.Status)
	}
	if filters.Type != "" && filters.Type != "all" {
		query = query.Where("type = ?", filters.Type)
	}
	return query
}
