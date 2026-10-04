/******************************************************************************
 *  File: api/system_webhook.go
 *  Description: HTTP API handlers for system / webhook, providing SystemWebhookChannelListResponse and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-01
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SystemWebhookChannelListResponse struct {
	Total int64                 `json:"total"`
	Items []models.AlertChannel `json:"items"`
}

type SystemWebhookDeliveryListResponse struct {
	Total int64                              `json:"total"`
	Items []SystemWebhookDeliveryListItemDTO `json:"items"`
}

type SystemWebhookDeliveryListItemDTO struct {
	DeliveryID          string     `json:"delivery_id"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	ChannelID           string     `json:"channel_id"`
	EventType           string     `json:"event_type"`
	Level               string     `json:"level"`
	Status              string     `json:"status"`
	Attempts            int        `json:"attempts"`
	NextRetryAt         *time.Time `json:"next_retry_at"`
	SentAt              *time.Time `json:"sent_at"`
	RequestSummary      string     `json:"request_summary"`
	ResponseStatus      int        `json:"response_status"`
	ResponseBodyExcerpt string     `json:"response_body_excerpt"`
	ErrorMessage        string     `json:"error_message"`
}

const (
	systemWebhookInvalidRequestMessage = "参数错误"
	systemWebhookNotFoundMessage       = "告警渠道不存在"
)

type systemWebhookChannelRequest struct {
	Name                 string                 `json:"name"`
	Provider             string                 `json:"provider"`
	Enabled              *bool                  `json:"enabled"`
	Status               string                 `json:"status"`
	MinLevel             string                 `json:"min_level"`
	EventTypes           *[]string              `json:"event_types"`
	Config               map[string]interface{} `json:"config"`
	Description          string                 `json:"description"`
	MaxRetries           *int                   `json:"max_retries"`
	RetryStrategy        *string                `json:"retry_strategy"`
	RetryIntervalSeconds *int                   `json:"retry_interval_seconds"`
	MaxRetryDelaySeconds *int                   `json:"max_retry_delay_seconds"`
}

func GetSystemWebhookChannels(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	var enabled *bool
	if raw := c.Query("enabled"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "启用状态参数错误"})
			return
		}
		enabled = &parsed
	}

	result, err := serviceProvider().SystemWebhook().ListChannels(services.SystemWebhookChannelFilters{
		AccountID: currentAccountID(c),
		Provider:  c.Query("provider"),
		Status:    c.Query("status"),
		Enabled:   enabled,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取告警渠道列表失败"})
		return
	}
	c.JSON(http.StatusOK, SystemWebhookChannelListResponse{Total: result.Total, Items: result.Items})
}

func GetSystemWebhookChannel(c *gin.Context) {
	if !ownAlertChannel(c, c.Param("id")) {
		return
	}
	channel, err := serviceProvider().SystemWebhook().GetChannel(c.Param("id"))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": systemWebhookNotFoundMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取告警渠道失败"})
		return
	}
	c.JSON(http.StatusOK, *channel)
}

func CreateSystemWebhookChannel(c *gin.Context) {
	req, ok := bindSystemWebhookChannelRequest(c, true)
	if !ok {
		return
	}
	configJSON, ok := encodeSystemWebhookConfigJSON(c, req.Config)
	if !ok {
		return
	}
	eventTypesJSON, ok := encodeSystemWebhookEventTypesJSON(c, req.EventTypes)
	if !ok {
		return
	}
	userID, _ := getUserID(c)
	channel := newSystemWebhookChannel(req, userID, configJSON, eventTypesJSON)
	channel.AccountID = userID
	if err := serviceProvider().SystemWebhook().CreateChannel(&channel); err != nil {
		writeSystemWebhookCreateError(c, err)
		return
	}
	masked, err := serviceProvider().SystemWebhook().GetChannel(channel.ChannelID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取告警渠道失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "alert",
		Action:   "create",
		TargetID: channel.ChannelID,
		Detail:   "创建告警渠道: " + channel.Name,
	})
	c.JSON(http.StatusOK, *masked)
}

func UpdateSystemWebhookChannel(c *gin.Context) {
	if !ownAlertChannel(c, c.Param("id")) {
		return
	}
	req, ok := bindSystemWebhookChannelRequest(c, false)
	if !ok {
		return
	}
	if !validateSystemWebhookUpdateConfig(c, req) {
		return
	}
	configJSON, ok := encodeSystemWebhookConfigJSON(c, req.Config)
	if !ok {
		return
	}
	eventTypesJSON, ok := encodeSystemWebhookEventTypesJSON(c, req.EventTypes)
	if !ok {
		return
	}
	userID, _ := getUserID(c)
	updates := newSystemWebhookChannelUpdates(req, userID, configJSON, eventTypesJSON)
	channel, err := serviceProvider().SystemWebhook().UpdateChannel(c.Param("id"), updates)
	if err != nil {
		writeSystemWebhookUpdateError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "alert",
		Action:   "update",
		TargetID: channel.ChannelID,
		Detail:   "更新告警渠道: " + channel.Name,
	})
	c.JSON(http.StatusOK, *channel)
}

func bindSystemWebhookChannelRequest(c *gin.Context, requireProvider bool) (systemWebhookChannelRequest, bool) {
	var req systemWebhookChannelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": systemWebhookInvalidRequestMessage})
		return req, false
	}
	if req.Name == "" || (requireProvider && req.Provider == "") {
		if requireProvider {
			c.JSON(http.StatusBadRequest, gin.H{"error": "名称和类型不能为空"})
		}
		return req, !requireProvider
	}
	if requireProvider {
		if err := services.ValidateSystemWebhookOutboundConfig(req.Provider, req.Config); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Webhook 目标地址不安全"})
			return req, false
		}
	}
	return req, true
}

func newSystemWebhookChannel(req systemWebhookChannelRequest, userID, configJSON, eventTypesJSON string) models.AlertChannel {
	channel := models.AlertChannel{
		Name: req.Name, Provider: req.Provider, Enabled: req.Enabled == nil || *req.Enabled,
		Status: req.Status, MinLevel: req.MinLevel, EventTypes: eventTypesJSON,
		ConfigJSON: configJSON, Description: req.Description, CreatedBy: userID, UpdatedBy: userID,
	}
	if req.MaxRetries != nil {
		channel.MaxRetries = *req.MaxRetries
	}
	if req.RetryStrategy != nil {
		channel.RetryStrategy = *req.RetryStrategy
	}
	if req.RetryIntervalSeconds != nil {
		channel.RetryIntervalSeconds = *req.RetryIntervalSeconds
	}
	if req.MaxRetryDelaySeconds != nil {
		channel.MaxRetryDelaySeconds = *req.MaxRetryDelaySeconds
	}
	return channel
}

func newSystemWebhookChannelUpdates(req systemWebhookChannelRequest, userID, configJSON, eventTypesJSON string) services.WebhookChannelUpdates {
	return services.WebhookChannelUpdates{
		Name: optionalString(req.Name), Provider: optionalString(req.Provider), Enabled: req.Enabled,
		Status: optionalString(req.Status), MinLevel: optionalString(req.MinLevel),
		EventTypes: optionalString(eventTypesJSON), ConfigJSON: configJSON, Description: optionalString(req.Description),
		MaxRetries: req.MaxRetries, RetryStrategy: req.RetryStrategy, RetryIntervalSeconds: req.RetryIntervalSeconds,
		MaxRetryDelaySeconds: req.MaxRetryDelaySeconds, UpdatedBy: userID,
	}
}

func validateSystemWebhookUpdateConfig(c *gin.Context, req systemWebhookChannelRequest) bool {
	if req.Config == nil {
		return true
	}
	provider := req.Provider
	if provider == "" {
		channel, err := serviceProvider().SystemWebhook().GetChannel(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": systemWebhookNotFoundMessage})
			return false
		}
		provider = channel.Provider
	}
	if err := services.ValidateSystemWebhookOutboundConfig(provider, req.Config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Webhook 目标地址不安全"})
		return false
	}
	return true
}

func writeSystemWebhookCreateError(c *gin.Context, err error) {
	status, message := systemWebhookServiceError(err, "创建告警渠道失败")
	c.JSON(status, gin.H{"error": message})
}

func writeSystemWebhookUpdateError(c *gin.Context, err error) {
	status, message := systemWebhookServiceError(err, "更新告警渠道失败")
	c.JSON(status, gin.H{"error": message})
}

func systemWebhookServiceError(err error, fallback string) (int, string) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return http.StatusNotFound, systemWebhookNotFoundMessage
	case errors.Is(err, services.ErrInvalidWebhookProvider):
		return http.StatusBadRequest, "不支持的告警渠道类型"
	case errors.Is(err, services.ErrInvalidWebhookRetryPolicy):
		return http.StatusBadRequest, "重试策略参数错误"
	default:
		return http.StatusInternalServerError, fallback
	}
}

func SortSystemWebhookChannels(c *gin.Context) {
	var req struct {
		Orders []struct {
			ID        string `json:"id"`
			SortOrder int    `json:"sort_order"`
		} `json:"orders"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	orders := make([]services.WebhookChannelSortOrder, 0, len(req.Orders))
	for _, order := range req.Orders {
		if !ownAlertChannel(c, order.ID) {
			return
		}
		orders = append(orders, services.WebhookChannelSortOrder{ID: order.ID, SortOrder: order.SortOrder})
	}
	if err := serviceProvider().SystemWebhook().SortChannels(orders); err != nil {
		if errors.Is(err, services.ErrInvalidWebhookChannelSort) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "排序参数错误"})
			return
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": systemWebhookNotFoundMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "排序更新失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "alert",
		Action: "sort",
		Detail: "更新告警渠道排序",
	})

	c.JSON(http.StatusOK, gin.H{"message": "排序更新成功"})
}

func DeleteSystemWebhookChannel(c *gin.Context) {
	channelID := c.Param("id")
	if !ownAlertChannel(c, channelID) {
		return
	}
	channel, _ := serviceProvider().SystemWebhook().GetChannel(channelID)
	if err := serviceProvider().SystemWebhook().DeleteChannel(channelID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": systemWebhookNotFoundMessage})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除告警渠道失败"})
		return
	}
	detail := "删除告警渠道"
	if channel != nil && channel.Name != "" {
		detail += ": " + channel.Name
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "alert",
		Action:   "delete",
		TargetID: channelID,
		Detail:   detail,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

func TestSystemWebhookChannel(c *gin.Context) {
	channelID := c.Param("id")
	if !ownAlertChannel(c, channelID) {
		return
	}
	result, err := serviceProvider().SystemWebhook().TestChannel(channelID, time.Now())
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "告警渠道不存在"})
			return
		}
		if errors.Is(err, services.ErrSQLiteWriteAdmissionBusy) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "SQLite 写入繁忙，请稍后重试"})
			return
		}
		recordAdminOperation(c, adminOperationAuditInput{
			Module:   "alert",
			Action:   "test",
			TargetID: channelID,
			Detail:   "测试告警渠道失败: " + channelID,
			Success:  false,
			Error:    err.Error(),
		})
		c.JSON(http.StatusBadGateway, gin.H{
			"success":       false,
			"status_code":   result.StatusCode,
			"request":       result.RequestSummary,
			"response_body": result.ResponseBodyExcerpt,
			"error":         err.Error(),
		})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "alert",
		Action:   "test",
		TargetID: channelID,
		Detail:   "测试告警渠道: " + channelID,
	})
	c.JSON(http.StatusOK, gin.H{
		"success":       result.Success,
		"status_code":   result.StatusCode,
		"request":       result.RequestSummary,
		"response_body": result.ResponseBodyExcerpt,
	})
}

func GetSystemWebhookDeliveries(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	result, err := serviceProvider().SystemWebhook().ListDeliveries(services.SystemWebhookDeliveryFilters{
		AccountID: currentAccountID(c),
		ChannelID: c.Query("channel_id"),
		Status:    c.Query("status"),
		EventType: c.Query("event_type"),
		Level:     c.Query("level"),
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取告警投递日志失败"})
		return
	}
	c.JSON(http.StatusOK, SystemWebhookDeliveryListResponse{Total: result.Total, Items: mapSystemWebhookDeliveryListItems(result.Items)})
}

func mapSystemWebhookDeliveryListItems(items []models.AlertDelivery) []SystemWebhookDeliveryListItemDTO {
	mapped := make([]SystemWebhookDeliveryListItemDTO, 0, len(items))
	for _, item := range items {
		mapped = append(mapped, SystemWebhookDeliveryListItemDTO{
			DeliveryID:          item.DeliveryID,
			CreatedAt:           item.CreatedAt,
			UpdatedAt:           item.UpdatedAt,
			ChannelID:           item.ChannelID,
			EventType:           item.EventType,
			Level:               item.Level,
			Status:              item.Status,
			Attempts:            item.Attempts,
			NextRetryAt:         item.NextRetryAt,
			SentAt:              item.SentAt,
			RequestSummary:      item.RequestSummary,
			ResponseStatus:      item.ResponseStatus,
			ResponseBodyExcerpt: item.ResponseBodyExcerpt,
			ErrorMessage:        item.ErrorMessage,
		})
	}
	return mapped
}

func ReplaySystemWebhookDelivery(c *gin.Context) {
	deliveryID := c.Param("id")
	owns, err := serviceProvider().SystemWebhook().OwnsDelivery(currentAccountID(c), deliveryID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重放告警投递失败"})
		return
	}
	if !owns {
		c.JSON(http.StatusNotFound, gin.H{"error": "告警投递记录不存在"})
		return
	}
	replayed, err := serviceProvider().SystemWebhook().ReplayDelivery(deliveryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "告警投递记录不存在"})
			return
		}
		if errors.Is(err, services.ErrWebhookDeliveryNotReplayable) {
			c.JSON(http.StatusConflict, gin.H{"error": "仅失败的投递记录可以重放"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重放告警投递失败"})
		return
	}

	replayedDTO := mapSystemWebhookDeliveryListItems([]models.AlertDelivery{*replayed})[0]
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "alert",
		Action:   "replay_delivery",
		TargetID: deliveryID,
		Detail:   "重放告警投递: " + deliveryID,
	})
	c.JSON(http.StatusOK, replayedDTO)
}

func DeleteSystemWebhookDeliveries(c *gin.Context) {
	channelID := c.Query("channel_id")
	if channelID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "渠道 ID 不能为空"})
		return
	}

	if !ownAlertChannel(c, channelID) {
		return
	}
	deleted, err := serviceProvider().SystemWebhook().DeleteDeliveries(services.SystemWebhookDeliveryFilters{
		AccountID: currentAccountID(c),
		ChannelID: channelID,
		Status:    c.Query("status"),
		EventType: c.Query("event_type"),
		Level:     c.Query("level"),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除告警投递日志失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "alert",
		Action:   "delete_deliveries",
		TargetID: channelID,
		Detail:   fmt.Sprintf("删除告警投递日志: %d 条", deleted),
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功", "deleted": deleted})
}

// currentAccountID is the signed-in operator account, or empty when the context carries none.
func currentAccountID(c *gin.Context) string {
	accountID, _ := getUserID(c)
	return accountID
}

// ownAlertChannel answers 404 and returns false unless the channel belongs to the signed-in account.
func ownAlertChannel(c *gin.Context, channelID string) bool {
	owns, err := serviceProvider().SystemWebhook().OwnsChannel(currentAccountID(c), channelID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取告警渠道失败"})
		return false
	}
	if !owns {
		c.JSON(http.StatusNotFound, gin.H{"error": systemWebhookNotFoundMessage})
		return false
	}
	return true
}

func encodeSystemWebhookConfigJSON(c *gin.Context, config map[string]interface{}) (string, bool) {
	if config == nil {
		config = map[string]interface{}{}
	}
	configBytes, err := json.Marshal(config)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "配置格式错误"})
		return "", false
	}
	return string(configBytes), true
}

func encodeSystemWebhookEventTypesJSON(c *gin.Context, eventTypes *[]string) (string, bool) {
	if eventTypes == nil {
		return "", true
	}
	eventBytes, err := json.Marshal(*eventTypes)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "事件订阅格式错误"})
		return "", false
	}
	return string(eventBytes), true
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
