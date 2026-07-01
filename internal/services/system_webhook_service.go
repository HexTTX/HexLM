package services

import (
	"encoding/json"
	"errors"
	"strings"

	"hexlm/database/models"

	"gorm.io/gorm"
)

var ErrInvalidWebhookProvider = errors.New("invalid webhook provider")

type SystemWebhookChannelFilters struct {
	Provider string
	Enabled  *bool
	Status   string
}

type SystemWebhookDeliveryFilters struct {
	ChannelID string
	Status    string
	EventType string
	Level     string
}

type SystemWebhookChannelListResult struct {
	Total int64
	Items []models.WebhookChannel
}

type SystemWebhookDeliveryListResult struct {
	Total int64
	Items []models.WebhookDelivery
}

type WebhookChannelUpdates struct {
	Name        *string
	Provider    *string
	Enabled     *bool
	Status      *string
	MinLevel    *string
	EventTypes  *string
	ConfigJSON  string
	Description *string
	UpdatedBy   string
}

type SystemWebhookService struct {
	db *gorm.DB
}

func NewSystemWebhookService(db ...*gorm.DB) *SystemWebhookService {
	return &SystemWebhookService{db: selectServiceDB(db...)}
}

func (s *SystemWebhookService) ListChannels(filters SystemWebhookChannelFilters, page, pageSize int) (*SystemWebhookChannelListResult, error) {
	page, pageSize = normalizePage(page, pageSize)
	query := s.applyChannelFilters(s.db.Model(&models.WebhookChannel{}), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.WebhookChannel
	if err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}
	maskWebhookChannels(items)
	return &SystemWebhookChannelListResult{Total: total, Items: items}, nil
}

func (s *SystemWebhookService) GetChannel(channelID string) (*models.WebhookChannel, error) {
	var channel models.WebhookChannel
	if err := s.db.Where("channel_id = ?", channelID).First(&channel).Error; err != nil {
		return nil, err
	}
	maskWebhookChannel(&channel)
	return &channel, nil
}

func (s *SystemWebhookService) CreateChannel(channel *models.WebhookChannel) error {
	if !IsSupportedWebhookProvider(channel.Provider) {
		return ErrInvalidWebhookProvider
	}
	if channel.Status == "" {
		channel.Status = models.WebhookChannelStatusActive
	}
	if channel.MinLevel == "" {
		channel.MinLevel = models.WebhookLevelWarning
	}
	return s.db.Create(channel).Error
}

func (s *SystemWebhookService) UpdateChannel(channelID string, updates WebhookChannelUpdates) (*models.WebhookChannel, error) {
	var channel models.WebhookChannel
	if err := s.db.Where("channel_id = ?", channelID).First(&channel).Error; err != nil {
		return nil, err
	}

	values := map[string]interface{}{}
	if updates.Name != nil {
		values["name"] = *updates.Name
	}
	if updates.Provider != nil {
		if !IsSupportedWebhookProvider(*updates.Provider) {
			return nil, ErrInvalidWebhookProvider
		}
		values["provider"] = *updates.Provider
	}
	if updates.Enabled != nil {
		values["enabled"] = *updates.Enabled
	}
	if updates.Status != nil {
		values["status"] = *updates.Status
	}
	if updates.MinLevel != nil {
		values["min_level"] = *updates.MinLevel
	}
	if updates.EventTypes != nil {
		values["event_types"] = *updates.EventTypes
	}
	if updates.ConfigJSON != "" {
		values["config_json"] = mergeWebhookConfig(channel.ConfigJSON, updates.ConfigJSON)
	}
	if updates.Description != nil {
		values["description"] = *updates.Description
	}
	if updates.UpdatedBy != "" {
		values["updated_by"] = updates.UpdatedBy
	}
	if len(values) > 0 {
		if err := s.db.Model(&channel).Updates(values).Error; err != nil {
			return nil, err
		}
	}
	return s.GetChannel(channelID)
}

func (s *SystemWebhookService) DeleteChannel(channelID string) error {
	result := s.db.Where("channel_id = ?", channelID).Delete(&models.WebhookChannel{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *SystemWebhookService) ListDeliveries(filters SystemWebhookDeliveryFilters, page, pageSize int) (*SystemWebhookDeliveryListResult, error) {
	page, pageSize = normalizePage(page, pageSize)
	query := s.applyDeliveryFilters(s.db.Model(&models.WebhookDelivery{}), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.WebhookDelivery
	if err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return &SystemWebhookDeliveryListResult{Total: total, Items: items}, nil
}

func (s *SystemWebhookService) applyChannelFilters(query *gorm.DB, filters SystemWebhookChannelFilters) *gorm.DB {
	if filters.Provider != "" && filters.Provider != "all" {
		query = query.Where("provider = ?", filters.Provider)
	}
	if filters.Enabled != nil {
		query = query.Where("enabled = ?", *filters.Enabled)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}
	return query
}

func (s *SystemWebhookService) applyDeliveryFilters(query *gorm.DB, filters SystemWebhookDeliveryFilters) *gorm.DB {
	if filters.ChannelID != "" {
		query = query.Where("channel_id = ?", filters.ChannelID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}
	if filters.EventType != "" {
		query = query.Where("event_type = ?", filters.EventType)
	}
	if filters.Level != "" && filters.Level != "all" {
		query = query.Where("level = ?", filters.Level)
	}
	return query
}

func IsSupportedWebhookProvider(provider string) bool {
	switch provider {
	case models.WebhookProviderGeneric, models.WebhookProviderTelegram, models.WebhookProviderDingTalk,
		models.WebhookProviderWeCom, models.WebhookProviderFeishu, models.WebhookProviderDiscord, models.WebhookProviderBark:
		return true
	default:
		return false
	}
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return page, pageSize
}

func maskWebhookChannels(items []models.WebhookChannel) {
	for i := range items {
		maskWebhookChannel(&items[i])
	}
}

func maskWebhookChannel(channel *models.WebhookChannel) {
	channel.ConfigJSON = maskWebhookConfig(channel.ConfigJSON)
}

func maskWebhookConfig(config string) string {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(config), &data); err != nil {
		return config
	}
	for key, value := range data {
		if isWebhookSecretKey(key) {
			if text, ok := value.(string); ok {
				data[key] = maskSecretValue(text)
			}
		}
	}
	out, err := json.Marshal(data)
	if err != nil {
		return config
	}
	return string(out)
}

func mergeWebhookConfig(current, incoming string) string {
	var currentData map[string]interface{}
	var incomingData map[string]interface{}
	if err := json.Unmarshal([]byte(current), &currentData); err != nil || currentData == nil {
		currentData = map[string]interface{}{}
	}
	if err := json.Unmarshal([]byte(incoming), &incomingData); err != nil {
		return incoming
	}
	for key, value := range incomingData {
		if text, ok := value.(string); ok && isWebhookSecretKey(key) && isMaskedSecretValue(text) {
			continue
		}
		currentData[key] = value
	}
	out, err := json.Marshal(currentData)
	if err != nil {
		return incoming
	}
	return string(out)
}

func isWebhookSecretKey(key string) bool {
	normalized := strings.ToLower(key)
	return strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "key") ||
		strings.Contains(normalized, "url")
}

func maskSecretValue(value string) string {
	if value == "" {
		return ""
	}
	if len(value) <= 4 {
		return "****"
	}
	return value[:2] + "****" + value[len(value)-2:]
}

func isMaskedSecretValue(value string) bool {
	return strings.Contains(value, "****")
}
