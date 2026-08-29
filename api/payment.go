/******************************************************************************
 *  File: api/payment.go
 *  Description: HTTP API handlers for payment, providing PaymentChannelListResponse and related types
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

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/payment/wxpay"

	"github.com/gin-gonic/gin"
)

var refreshPaymentChannelCert = func(channelID string) error {
	return wxpay.NewPlatformCertService(serviceProvider().DB()).RefreshChannelCert(channelID)
}

const (
	paymentTimeLayout        = "2006-01-02 15:04:05"
	paymentChannelTestDetail = "测试支付渠道: "
	paymentPromotionNotFound = "促销活动不存在"
)

// ========== 支付渠道 ==========

// PaymentChannelListResponse 支付渠道列表响应
type PaymentChannelListResponse struct {
	Total int64                    `json:"total"`
	Items []PaymentChannelResponse `json:"items"`
}

// PaymentChannelResponse is the management API representation of a payment channel.
type PaymentChannelResponse models.PaymentChannel

const (
	paymentChannelNotFoundError = "支付渠道不存在"
	paymentChannelRequestError  = "参数错误"
	paymentChannelCreateError   = "创建失败"
	paymentChannelUpdateError   = "更新失败"
	paymentChannelDeleteError   = "删除失败"
)

func paymentChannelResponse(channel models.PaymentChannel) PaymentChannelResponse {
	channel.Config = services.MaskPaymentChannelConfig(channel.Config)
	return PaymentChannelResponse(channel)
}

func paymentChannelResponses(channels []models.PaymentChannel) []PaymentChannelResponse {
	responses := make([]PaymentChannelResponse, len(channels))
	for index, channel := range channels {
		responses[index] = paymentChannelResponse(channel)
	}
	return responses
}

// GetPaymentChannels 获取支付渠道列表
func GetPaymentChannels(c *gin.Context) {
	status := c.Query("status")
	channelType := c.Query("type")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().AdminPayment().ListPaymentChannels(userID, services.AdminPaymentChannelFilters{
		Status: status,
		Type:   channelType,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取支付渠道列表失败"})
		return
	}

	c.JSON(http.StatusOK, PaymentChannelListResponse{Total: result.Total, Items: paymentChannelResponses(result.Items)})
}

// GetPaymentChannel 获取单个支付渠道
func GetPaymentChannel(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	item, err := serviceProvider().AdminPayment().GetPaymentChannelForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentChannelNotFoundError})
		return
	}

	c.JSON(http.StatusOK, paymentChannelResponse(*item))
}

// GetPaymentChannelReconciliationCases lists legacy orders waiting for an explicit channel mapping.
func GetPaymentChannelReconciliationCases(c *gin.Context) {
	appID := c.Query("app_id")
	if appID != "" && !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}
	userID, _ := getUserID(c)
	cases, err := serviceProvider().AdminPayment().ListPaymentChannelReconciliationCases(userID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取支付渠道待对账项失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": cases})
}

// ResolvePaymentChannelReconciliationCase assigns one proven channel to a legacy order.
func ResolvePaymentChannelReconciliationCase(c *gin.Context) {
	var req struct {
		OrderID   string `json:"order_id"`
		ChannelID string `json:"channel_id"`
	}
	if err := bindStrictJSON(c, &req); err != nil || req.OrderID == "" || req.ChannelID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": paymentChannelRequestError})
		return
	}
	userID, _ := getUserID(c)
	appID, err := serviceProvider().AdminPayment().ResolvePaymentChannelReconciliationCase(req.OrderID, req.ChannelID, userID)
	if err != nil {
		if errors.Is(err, services.ErrPaymentChannelReconciliationCaseNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "待对账项不存在或无权处理"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "处理支付渠道待对账项失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "payment_channel",
		Action:   "reconcile",
		TargetID: req.OrderID,
		Detail:   "完成历史支付渠道归属对账",
	})
	c.JSON(http.StatusOK, gin.H{"message": "对账成功"})
}

// CreatePaymentChannel 创建支付渠道
func CreatePaymentChannel(c *gin.Context) {
	var req struct {
		Name      string  `json:"name" binding:"required"`
		Code      string  `json:"code" binding:"required"`
		Type      string  `json:"type" binding:"required"`
		Icon      string  `json:"icon"`
		Remark    string  `json:"remark"`
		Config    string  `json:"config"`
		FeeRate   float64 `json:"fee_rate"`
		FixedFee  float64 `json:"fixed_fee"`
		MinAmount float64 `json:"min_amount"`
		MaxAmount float64 `json:"max_amount"`
		Status    string  `json:"status"`
		SortOrder int     `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	userID, _ := getUserID(c)

	status := req.Status
	if status == "" {
		status = models.PaymentChannelStatusActive
	}

	item := models.PaymentChannel{
		UserID:    userID,
		Name:      req.Name,
		Code:      req.Code,
		Type:      req.Type,
		Icon:      req.Icon,
		Remark:    req.Remark,
		Config:    req.Config,
		FeeRate:   req.FeeRate,
		FixedFee:  req.FixedFee,
		MinAmount: req.MinAmount,
		MaxAmount: req.MaxAmount,
		Status:    status,
		SortOrder: req.SortOrder,
	}

	if err := serviceProvider().AdminPayment().CreatePaymentChannel(&item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": paymentChannelCreateError})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "payment_channel",
		Action:   "create",
		TargetID: item.ID,
		Detail:   "创建支付渠道: " + item.Name,
	})

	c.JSON(http.StatusOK, paymentChannelResponse(item))
}

// UpdatePaymentChannel 更新支付渠道
func UpdatePaymentChannel(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	paymentService := serviceProvider().AdminPayment()
	item, err := paymentService.GetPaymentChannelForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentChannelNotFoundError})
		return
	}

	var req paymentChannelUpdateRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": paymentChannelRequestError})
		return
	}

	updates := req.updates()
	if !hasPartialUpdates(updates) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "至少提供一个更新字段"})
		return
	}
	item, err = paymentService.UpdatePaymentChannel(item, updates)
	if err != nil {
		if errors.Is(err, services.ErrUnsupportedUpdateField) {
			c.JSON(http.StatusBadRequest, gin.H{"error": paymentChannelRequestError})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": paymentChannelUpdateError})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "payment_channel",
		Action:   "update",
		TargetID: item.ID,
		Detail:   "更新支付渠道: " + item.Name,
	})

	c.JSON(http.StatusOK, paymentChannelResponse(*item))
}

// DeletePaymentChannel 删除支付渠道
func DeletePaymentChannel(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	paymentService := serviceProvider().AdminPayment()
	item, err := paymentService.GetPaymentChannelForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentChannelNotFoundError})
		return
	}

	if err := paymentService.DeletePaymentChannel(item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": paymentChannelDeleteError})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "payment_channel",
		Action:   "delete",
		TargetID: item.ID,
		Detail:   "删除支付渠道: " + item.Name,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// TestPaymentChannel 测试支付渠道连通性
func TestPaymentChannel(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	item, err := serviceProvider().AdminPayment().GetPaymentChannelForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentChannelNotFoundError})
		return
	}

	// 检查配置
	if item.Config == "" {
		recordAdminOperation(c, adminOperationAuditInput{
			Module:   "payment_channel",
			Action:   "test",
			TargetID: item.ID,
			Detail:   paymentChannelTestDetail + item.Name,
			Success:  false,
			Error:    "未配置渠道参数",
		})
		c.JSON(http.StatusOK, gin.H{
			"success":      false,
			"channel_name": item.Name,
			"channel_type": item.Type,
			"message":      "未配置渠道参数",
		})
		return
	}

	// 解析配置
	var config map[string]interface{}
	if err := json.Unmarshal([]byte(item.Config), &config); err != nil {
		recordAdminOperation(c, adminOperationAuditInput{
			Module:   "payment_channel",
			Action:   "test",
			TargetID: item.ID,
			Detail:   paymentChannelTestDetail + item.Name,
			Success:  false,
			Error:    "配置格式错误",
		})
		c.JSON(http.StatusOK, gin.H{
			"success":      false,
			"channel_name": item.Name,
			"channel_type": item.Type,
			"message":      "配置格式错误",
		})
		return
	}

	// 根据渠道类型进行测试
	startTime := time.Now()
	success, message := testPaymentChannelConnection(item.Code, config)
	latency := time.Since(startTime).Milliseconds()
	recordAdminOperation(c, adminOperationAuditInput{
		Module:   "payment_channel",
		Action:   "test",
		TargetID: item.ID,
		Detail:   paymentChannelTestDetail + item.Name,
		Success:  success,
		Error: func() string {
			if success {
				return ""
			}
			return message
		}(),
	})

	c.JSON(http.StatusOK, gin.H{
		"success":      success,
		"channel_name": item.Name,
		"channel_type": item.Type,
		"channel_code": item.Code,
		"latency_ms":   latency,
		"message":      message,
		"tested_at":    time.Now(),
	})
}

// testPaymentChannelConnection 测试支付渠道连接
func paymentConfigValue(config map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := config[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

func testPaymentChannelConnection(code string, config map[string]interface{}) (bool, string) {
	client := &http.Client{Timeout: 10 * time.Second}

	switch code {
	case "alipay":
		if paymentConfigValue(config, "app_id", "alipay_app_id") == "" {
			return false, "缺少 app_id 配置"
		}
		return testPaymentGateway(client, "https://openapi.alipay.com/gateway.do", "支付宝网关连接正常", "网关", false)

	case "wechat", "wxpay":
		if paymentConfigValue(config, "mch_id", "wechat_mch_id") == "" {
			return false, "缺少 mch_id 配置"
		}
		return testPaymentGateway(client, "https://api.mch.weixin.qq.com/", "微信支付网关连接正常", "网关", true)

	case "paypal":
		clientID, _ := config["client_id"].(string)
		if clientID == "" {
			return false, "缺少 client_id 配置"
		}
		return testPaymentGateway(client, "https://api.paypal.com/", "PayPal 网关连接正常", "网关", true)

	case "stripe":
		apiKey, _ := config["api_key"].(string)
		if apiKey == "" {
			return false, "缺少 api_key 配置"
		}
		return testPaymentGateway(client, "https://api.stripe.com/", "Stripe 网关连接正常", "网关", true)

	case "card":
		// 卡密支付不需要外部连接
		return true, "卡密支付无需外部连接"

	case "balance":
		// 余额支付不需要外部连接
		return true, "余额支付无需外部连接"

	case "manual":
		// 人工处理不需要外部连接
		return true, "人工处理无需外部连接"

	default:
		apiURL, ok := config["api_url"].(string)
		if !ok || apiURL == "" {
			return true, "配置已保存（无需连接测试）"
		}
		if err := services.ValidateExternalAPIURL(apiURL); err != nil {
			return false, fmt.Sprintf("API 地址不允许访问: %v", err)
		}
		return testPaymentGateway(client, apiURL, "API 连接正常", "API", true)
	}
}

func testPaymentGateway(client *http.Client, endpoint, successMessage, failureLabel string, acceptAny2xx bool) (bool, string) {
	failurePrefix := failureLabel
	if failureLabel == "API" {
		failurePrefix += " "
	}
	resp, err := client.Get(endpoint)
	if err != nil {
		return false, fmt.Sprintf("%s连接失败: %v", failurePrefix, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if (acceptAny2xx && resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices) || (!acceptAny2xx && resp.StatusCode == http.StatusOK) {
		return true, successMessage
	}
	return false, fmt.Sprintf("%s响应异常: %d", failurePrefix, resp.StatusCode)
}

// SortPaymentChannels 更新支付渠道排序
func SortPaymentChannels(c *gin.Context) {
	var req struct {
		Orders []struct {
			ID        string `json:"id"`
			SortOrder int    `json:"sort_order"`
		} `json:"orders"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": paymentChannelRequestError})
		return
	}

	userID, _ := getUserID(c)

	orders := make([]services.AdminPaymentChannelSortOrder, 0, len(req.Orders))
	for _, order := range req.Orders {
		orders = append(orders, services.AdminPaymentChannelSortOrder{ID: order.ID, SortOrder: order.SortOrder})
	}
	if err := serviceProvider().AdminPayment().SortPaymentChannels(userID, orders); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "排序更新失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "payment_channel",
		Action: "sort",
		Detail: fmt.Sprintf("更新支付渠道排序: %d 项", len(orders)),
	})

	c.JSON(http.StatusOK, gin.H{"message": "排序更新成功"})
}

// ========== 渠道健康检查 ==========

// GetAvailableChannels 获取可用渠道列表
func GetAvailableChannels(c *gin.Context) {
	userID, _ := getUserID(c)

	channels, err := services.GetChannelHealthService().GetAvailableChannels(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取渠道列表失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"channels": channels,
		"total":    len(channels),
	})
}

// CheckChannelHealth 检查单个渠道健康状态
func CheckChannelHealth(c *gin.Context) {
	channelID := c.Param("id")
	userID, _ := getUserID(c)

	channel, err := serviceProvider().AdminPayment().GetPaymentChannelForUser(channelID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "渠道不存在"})
		return
	}

	// 执行健康检查
	info, err := services.GetChannelHealthService().CheckChannelHealth(channel)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存渠道健康状态失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "payment_channel",
		Action:   "health_check",
		TargetID: channel.ID,
		Detail:   "检查支付渠道健康状态: " + channel.Name,
	})

	c.JSON(http.StatusOK, info)
}

// CheckAllChannelsHealth 检查所有渠道健康状态
func CheckAllChannelsHealth(c *gin.Context) {
	userID, _ := getUserID(c)

	channels, err := serviceProvider().AdminPayment().ListPaymentChannelsForHealth(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取渠道列表失败"})
		return
	}

	var results []services.ChannelHealthInfo
	for i := range channels {
		info, err := services.GetChannelHealthService().CheckChannelHealth(&channels[i])
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存渠道健康状态失败"})
			return
		}
		results = append(results, *info)
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "payment_channel",
		Action: "health_check_all",
		Detail: fmt.Sprintf("检查全部支付渠道健康状态: %d 个", len(results)),
	})

	c.JSON(http.StatusOK, gin.H{
		"channels": results,
		"total":    len(results),
	})
}

// ========== 促销活动 ==========

// PromotionListResponse 促销活动列表响应
type PromotionListResponse struct {
	Total int64              `json:"total"`
	Items []models.Promotion `json:"items"`
}

func parsePromotionDate(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return &parsed, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

// GetPromotions 获取促销活动列表
func GetPromotions(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	promotionType := c.Query("type")
	keyword := c.Query("keyword")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().AdminPayment().ListPromotions(userID, services.AdminPromotionFilters{
		AppID:   appID,
		Status:  status,
		Type:    promotionType,
		Keyword: keyword,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取促销活动列表失败"})
		return
	}

	c.JSON(http.StatusOK, PromotionListResponse{Total: result.Total, Items: result.Items})
}

// GetPromotionStats 获取促销活动统计
func GetPromotionStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().AdminPayment().GetPromotionStats(userID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取促销活动统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":  stats.Total,
		"active": stats.Active,
		"ended":  stats.Ended,
		"draft":  stats.Draft,
	})
}

// GetPromotion 获取单个促销活动
func GetPromotion(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	item, err := serviceProvider().AdminPayment().GetPromotionForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentPromotionNotFound})
		return
	}

	c.JSON(http.StatusOK, *item)
}

// CreatePromotion 创建促销活动
func CreatePromotion(c *gin.Context) {
	var req struct {
		AppID           string  `json:"app_id"`
		Name            string  `json:"name" binding:"required"`
		Description     string  `json:"description"`
		Banner          string  `json:"banner"`
		Code            string  `json:"code"`
		Type            string  `json:"type" binding:"required"`
		DiscountType    string  `json:"discount_type"`
		DiscountValue   float64 `json:"discount_value"`
		GiftTime        int     `json:"gift_time"`
		GiftPoints      int     `json:"gift_points"`
		MinPurchase     float64 `json:"min_purchase"`
		MaxUsageTotal   int     `json:"max_usage_total"`
		MaxUsageUser    int     `json:"max_usage_user"`
		ApplyToProducts string  `json:"apply_to_products"`
		ApplyToUsers    string  `json:"apply_to_users"`
		StartAt         string  `json:"start_at"`
		EndAt           string  `json:"end_at"`
		Status          string  `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	userID, _ := getUserID(c)

	status := req.Status
	if status == "" {
		status = models.PromotionStatusDraft
	}
	startAt, err := parsePromotionDate(req.StartAt)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "开始时间格式错误"})
		return
	}
	endAt, err := parsePromotionDate(req.EndAt)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "结束时间格式错误"})
		return
	}

	if req.AppID != "" && !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	item := models.Promotion{
		UserID:          userID,
		AppID:           req.AppID,
		Name:            req.Name,
		Description:     req.Description,
		Banner:          req.Banner,
		Code:            strings.TrimSpace(req.Code),
		Type:            req.Type,
		DiscountType:    req.DiscountType,
		DiscountValue:   req.DiscountValue,
		GiftTime:        req.GiftTime,
		GiftPoints:      req.GiftPoints,
		MinPurchase:     req.MinPurchase,
		MaxUsageTotal:   req.MaxUsageTotal,
		MaxUsageUser:    req.MaxUsageUser,
		ApplyToProducts: req.ApplyToProducts,
		ApplyToUsers:    req.ApplyToUsers,
		StartAt:         startAt,
		EndAt:           endAt,
		Status:          status,
	}

	if err := serviceProvider().AdminPayment().CreatePromotion(&item); err != nil {
		if errors.Is(err, services.ErrInvalidPromotion) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "促销活动参数错误"})
			return
		}
		if errors.Is(err, services.ErrShopPromotionCodeConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "商城优惠代码已存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "promotion",
		Action:   "create",
		TargetID: item.ChannelID,
		Detail:   "创建促销活动: " + item.Name,
	})

	c.JSON(http.StatusOK, item)
}

// UpdatePromotion 更新促销活动
func UpdatePromotion(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	paymentService := serviceProvider().AdminPayment()
	item, err := paymentService.GetPromotionForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentPromotionNotFound})
		return
	}

	var req promotionUpdateRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": paymentChannelRequestError})
		return
	}
	updates, err := req.updates()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": paymentChannelRequestError})
		return
	}
	if !hasPartialUpdates(updates) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "至少提供一个更新字段"})
		return
	}

	item, err = paymentService.UpdatePromotion(item, updates)
	if err != nil {
		if errors.Is(err, services.ErrUnsupportedUpdateField) || errors.Is(err, services.ErrInvalidPromotion) {
			c.JSON(http.StatusBadRequest, gin.H{"error": paymentChannelRequestError})
			return
		}
		if errors.Is(err, services.ErrShopPromotionCodeConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "商城优惠代码已存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "promotion",
		Action:   "update",
		TargetID: item.ChannelID,
		Detail:   "更新促销活动: " + item.Name,
	})

	c.JSON(http.StatusOK, *item)
}

// DeletePromotion 删除促销活动
func DeletePromotion(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	paymentService := serviceProvider().AdminPayment()
	item, err := paymentService.GetPromotionForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentPromotionNotFound})
		return
	}

	if err := paymentService.DeletePromotion(item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "promotion",
		Action:   "delete",
		TargetID: item.ChannelID,
		Detail:   "删除促销活动: " + item.Name,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// UpdatePromotionStatus 更新促销活动状态
func UpdatePromotionStatus(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	paymentService := serviceProvider().AdminPayment()
	item, err := paymentService.GetPromotionForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentPromotionNotFound})
		return
	}

	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定状态"})
		return
	}

	if err := paymentService.UpdatePromotionStatus(item, req.Status); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "状态更新失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    item.AppID,
		Module:   "promotion",
		Action:   "status_change",
		TargetID: item.ChannelID,
		Detail:   "更新促销活动状态: " + item.Name + " -> " + req.Status,
	})
	c.JSON(http.StatusOK, gin.H{"message": "状态更新成功"})
}

// ========== 平台证书管理 ==========

// CertStatusResponse 证书状态响应
type CertStatusResponse struct {
	ChannelID    string           `json:"channel_id"`
	ChannelName  string           `json:"channel_name"`
	Certs        []CertStatusItem `json:"certs"`
	HasValidCert bool             `json:"has_valid_cert"`
}

// CertStatusItem 证书状态项
type CertStatusItem struct {
	SerialNo        string `json:"serial_no"`
	EffectiveAt     string `json:"effective_at"`
	ExpireAt        string `json:"expire_at"`
	IsExpired       bool   `json:"is_expired"`
	DaysUntilExpiry int    `json:"days_until_expiry"`
	DownloadedAt    string `json:"downloaded_at"`
}

// GetPaymentChannelCertStatus 获取支付渠道证书状态
func GetPaymentChannelCertStatus(c *gin.Context) {
	channelID := c.Param("id")
	userID, _ := getUserID(c)

	channel, err := serviceProvider().AdminPayment().GetPaymentChannelForUser(channelID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentChannelNotFoundError})
		return
	}

	// 只有微信支付渠道有证书
	if channel.Code != "wxpay" && channel.Code != "wechat" {
		c.JSON(http.StatusOK, CertStatusResponse{
			ChannelID:    channel.ID,
			ChannelName:  channel.Name,
			Certs:        nil,
			HasValidCert: true, // 非微信渠道视为有效
		})
		return
	}

	// 解析配置
	type WxpayConfigWithCerts struct {
		PlatformCerts []struct {
			SerialNo     string     `json:"serial_no"`
			EffectiveAt  *time.Time `json:"effective_at"`
			ExpireAt     *time.Time `json:"expire_at"`
			DownloadedAt time.Time  `json:"downloaded_at"`
		} `json:"platform_certs"`
	}

	var config WxpayConfigWithCerts
	if err := json.Unmarshal([]byte(channel.Config), &config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "配置解析失败"})
		return
	}

	now := time.Now()
	var certs []CertStatusItem
	hasValidCert := false

	for _, cert := range config.PlatformCerts {
		item := CertStatusItem{
			SerialNo:     cert.SerialNo,
			DownloadedAt: cert.DownloadedAt.Format(paymentTimeLayout),
		}

		if cert.EffectiveAt != nil {
			item.EffectiveAt = cert.EffectiveAt.Format(paymentTimeLayout)
		}
		if cert.ExpireAt != nil {
			item.ExpireAt = cert.ExpireAt.Format(paymentTimeLayout)
			item.IsExpired = cert.ExpireAt.Before(now)
			item.DaysUntilExpiry = int(time.Until(*cert.ExpireAt).Hours() / 24)
			if item.DaysUntilExpiry < 0 {
				item.DaysUntilExpiry = 0
			}
			if !item.IsExpired {
				hasValidCert = true
			}
		}

		certs = append(certs, item)
	}

	c.JSON(http.StatusOK, CertStatusResponse{
		ChannelID:    channel.ID,
		ChannelName:  channel.Name,
		Certs:        certs,
		HasValidCert: hasValidCert,
	})
}

// RefreshPaymentChannelCert 刷新支付渠道证书
func RefreshPaymentChannelCert(c *gin.Context) {
	channelID := c.Param("id")
	userID, _ := getUserID(c)

	channel, err := serviceProvider().AdminPayment().GetPaymentChannelForUser(channelID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": paymentChannelNotFoundError})
		return
	}

	// 只有微信支付渠道支持证书刷新
	if channel.Code != "wxpay" && channel.Code != "wechat" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只有微信支付渠道支持证书刷新"})
		return
	}

	if err := refreshPaymentChannelCert(channel.ID); err != nil {
		recordAdminOperation(c, adminOperationAuditInput{
			Module:   "payment_channel",
			Action:   "refresh_cert",
			TargetID: channel.ID,
			Detail:   "刷新支付渠道证书: " + channel.Name,
			Success:  false,
			Error:    "证书刷新失败",
		})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "证书刷新失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module:   "payment_channel",
		Action:   "refresh_cert",
		TargetID: channel.ID,
		Detail:   "刷新支付渠道证书: " + channel.Name,
	})
	c.JSON(http.StatusOK, gin.H{
		"message": "证书刷新成功",
	})
}
