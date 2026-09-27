/******************************************************************************
 *  File: api/card.go
 *  Description: HTTP API handlers for card, providing CardListResponse and related types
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
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// CardListResponse 卡密列表响应
type CardListResponse struct {
	Total int64         `json:"total"`
	Items []models.Card `json:"items"`
}

type shopCardFulfillmentMetadata struct {
	OrderNo     string
	DeliveredAt *time.Time
}

// 卡密处理器使用稳定的错误文案，避免相同响应在多条路径中分散维护。
const (
	cardOperationForbidden = "无权操作此应用"
	cardAppAccessError     = "无权访问此应用"
	cardAppListError       = "获取应用列表失败"
	cardListError          = "获取卡密列表失败"
	cardUserInfoError      = "获取用户信息失败"
	cardStatsError         = "获取卡密统计失败"
	cardAgentAuthError     = "未登录"
	cardOperationError     = "操作失败"
	cardDeleteFailed       = "删除卡密失败，请稍后再试"
	cardParamErrorPrefix   = "参数错误: "
)

// GetCards 获取卡密列表
func GetCards(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	cardType := c.Query("type")
	keyword := c.Query("keyword")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	cardService := serviceProvider().AdminCard()
	appIDs, ok := resolveCardListAppIDs(c, cardService, appID)
	if !ok {
		return
	}

	if keyword != "" {
		keyword = kit.SanitizeSearchKeyword(keyword)
	}

	result, err := cardService.ListCards(services.AdminCardFilters{
		AppIDs:  appIDs,
		Status:  status,
		Type:    cardType,
		Keyword: keyword,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardListError})
		return
	}
	usersMap, err := cardService.GetCardUsernames(result.Items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardUserInfoError})
		return
	}
	shopMetadata, err := loadShopCardFulfillmentMetadata(serviceProvider().DB(), result.Items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取商城卡密来源失败"})
		return
	}

	cardItems := buildAdminCardItems(result.Items, usersMap, shopMetadata)

	c.JSON(http.StatusOK, gin.H{
		"total": result.Total,
		"items": cardItems,
	})
}

func resolveCardListAppIDs(c *gin.Context, service *services.AdminCardService, appID string) ([]string, bool) {
	if appID != "" {
		if !verifyAppOwnership(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": cardAppAccessError})
			return nil, false
		}
		return []string{appID}, true
	}
	userID, _ := getUserID(c)
	appIDs, err := service.ListOwnerAppIDs(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardAppListError})
		return nil, false
	}
	if len(appIDs) == 0 {
		c.JSON(http.StatusOK, CardListResponse{Total: 0, Items: []models.Card{}})
		return nil, false
	}
	return appIDs, true
}

func buildAdminCardItems(cards []models.Card, users map[string]string, metadata map[string]shopCardFulfillmentMetadata) []gin.H {
	items := make([]gin.H, len(cards))
	for i, card := range cards {
		code := card.Code
		if card.Source == "shop" {
			code = "••••••••"
		}
		items[i] = gin.H{"id": card.CardID, "app_id": card.AppID, "code": code, "type": card.Type, "usage_type": card.UsageType, "time_value": card.TimeValue, "points_value": card.PointsValue, "is_permanent": card.IsPermanent, "is_unlimited_points": card.IsUnlimitedPoints, "unbind_quota": card.UnbindQuota, "status": card.Status, "used_by": card.UsedBy, "used_at": card.UsedAt, "expires_at": card.ExpiresAt, "batch_no": card.BatchNo, "source": card.Source, "is_code_masked": card.Source == "shop"}
		if card.SourceFulfillmentID != nil {
			if fulfillment, ok := metadata[*card.SourceFulfillmentID]; ok {
				items[i]["order_no"] = fulfillment.OrderNo
				items[i]["delivered_at"] = fulfillment.DeliveredAt
			}
		}
		if card.UsedBy != nil {
			if username, ok := users[*card.UsedBy]; ok {
				items[i]["used_by_name"] = username
			}
		}
	}
	return items
}

func loadShopCardFulfillmentMetadata(db *gorm.DB, cards []models.Card) (map[string]shopCardFulfillmentMetadata, error) {
	fulfillmentIDs := make([]string, 0)
	for _, card := range cards {
		if card.Source != "shop" || card.SourceFulfillmentID == nil || *card.SourceFulfillmentID == "" {
			continue
		}
		fulfillmentIDs = append(fulfillmentIDs, *card.SourceFulfillmentID)
	}
	metadata := make(map[string]shopCardFulfillmentMetadata, len(fulfillmentIDs))
	if len(fulfillmentIDs) == 0 {
		return metadata, nil
	}
	var fulfillments []models.OrderFulfillment
	if err := db.Where("fulfillment_id IN ?", fulfillmentIDs).Find(&fulfillments).Error; err != nil {
		return nil, err
	}
	orderIDs := make([]string, 0, len(fulfillments))
	for _, fulfillment := range fulfillments {
		orderIDs = append(orderIDs, fulfillment.OrderID)
	}
	var orders []models.Order
	if len(orderIDs) > 0 {
		if err := db.Select("order_id", "order_no").Where("order_id IN ?", orderIDs).Find(&orders).Error; err != nil {
			return nil, err
		}
	}
	orderNos := make(map[string]string, len(orders))
	for _, order := range orders {
		orderNos[order.OrderID] = order.OrderNo
	}
	for _, fulfillment := range fulfillments {
		metadata[fulfillment.FulfillmentID] = shopCardFulfillmentMetadata{OrderNo: orderNos[fulfillment.OrderID], DeliveredAt: fulfillment.DeliveredAt}
	}
	return metadata, nil
}

type revealShopCardCodeRequest struct {
	Purpose string `json:"purpose"`
}

// RevealShopCardCode derives the number of a shop order's card after an explicit, audited
// administrator action. Listings never carry it, and only a card that can still be redeemed has a
// number to show.
func RevealShopCardCode(c *gin.Context) {
	cards := serviceProvider().RedeemCodes()
	card, err := cards.Get(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "卡密不存在"})
		return
	}
	if !verifyAppOwnershipByAppID(c, card.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此卡密"})
		return
	}
	order, err := serviceProvider().Order().GetOrderByID(card.PurchaseID)
	if err != nil || order.AppID != card.AppID || (order.Source != "shop" && order.ShopContractVersion <= 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅商城订单的卡密可以在这里查看"})
		return
	}
	code, err := cards.Reveal(card.AppID, card.RedeemCodeID, time.Now())
	if err != nil {
		writeRevealShopCardError(c, err)
		return
	}
	var request revealShopCardCodeRequest
	_ = c.ShouldBindJSON(&request)
	action := "reveal"
	detail := "查看商城来源卡密"
	if request.Purpose == "copy" {
		action = "copy"
		detail = "复制商城来源卡密"
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: card.AppID, Module: "card", Action: action, TargetID: card.RedeemCodeID, Detail: detail,
	})
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("Referrer-Policy", "no-referrer")
	c.JSON(http.StatusOK, gin.H{"code": code})
}

func writeRevealShopCardError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrRedeemCodeRedeemed):
		c.JSON(http.StatusConflict, gin.H{"error": "卡密已兑换，不再显示卡号"})
	case errors.Is(err, services.ErrRedeemCodeRevoked):
		c.JSON(http.StatusConflict, gin.H{"error": "卡密已吊销，不再显示卡号"})
	case errors.Is(err, services.ErrRedeemCodeExpired):
		c.JSON(http.StatusConflict, gin.H{"error": "卡密已过兑换期限，不再显示卡号"})
	case errors.Is(err, services.ErrRedeemCodeNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "卡密不存在"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取卡密失败"})
	}
}

// GetCardStats 获取卡密统计
func GetCardStats(c *gin.Context) {
	appID := c.Query("app_id")

	userID, _ := getUserID(c)
	var appIDs []string
	cardService := serviceProvider().AdminCard()

	if appID != "" {
		if !verifyAppOwnership(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": cardAppAccessError})
			return
		}
		appIDs = []string{appID}
	} else {
		var err error
		appIDs, err = cardService.ListOwnerAppIDs(userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": cardAppListError})
			return
		}
	}

	if len(appIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"total": 0, "unused": 0, "used": 0, "expired": 0,
		})
		return
	}

	stats, err := cardService.GetCardStats(appIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardStatsError})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":   stats.Total,
		"unused":  stats.Unused,
		"used":    stats.Used,
		"expired": stats.Expired,
	})
}

// GenerateCardsRequest 批量生成卡密请求
type GenerateCardsRequest struct {
	AppID             string `json:"app_id" binding:"required"`
	Type              string `json:"type" binding:"required"`
	UsageType         string `json:"usage_type"` // 用途类型: login(登录卡), recharge(充值卡)，默认 login
	Count             int    `json:"count" binding:"required,min=1,max=1000"`
	TimeValue         int    `json:"time_value"`
	PointsValue       int    `json:"points_value"`
	IsPermanent       bool   `json:"is_permanent"`
	IsUnlimitedPoints bool   `json:"is_unlimited_points"`
	UnbindQuota       int    `json:"unbind_quota"`
	ExpiresAt         string `json:"expires_at"` // 可选，格式 "2025-12-31"
	Prefix            string `json:"prefix"`     // 可选，卡密前缀
	Remark            string `json:"remark"`
}

var generateAdminCardCode = func(prefix string) (string, error) {
	return serviceProvider().Card().GenerateCardCode(prefix)
}

// GenerateCards 批量生成卡密
func GenerateCards(c *gin.Context) {
	var req GenerateCardsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查输入的参数是否正确"})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": cardOperationForbidden})
		return
	}
	userID, _ := getUserID(c)

	adminCardService := serviceProvider().AdminCard()
	result, err := adminCardService.GenerateCardBatch(services.AdminCardBatchInput{
		ActorUserID:       userID,
		AppID:             req.AppID,
		Type:              req.Type,
		UsageType:         req.UsageType,
		Count:             req.Count,
		TimeValue:         req.TimeValue,
		PointsValue:       req.PointsValue,
		IsPermanent:       req.IsPermanent,
		IsUnlimitedPoints: req.IsUnlimitedPoints,
		UnbindQuota:       req.UnbindQuota,
		ExpiresAt:         req.ExpiresAt,
		Prefix:            req.Prefix,
		Remark:            req.Remark,
		CodeGenerator:     generateAdminCardCode,
	})
	if err != nil {
		if services.IsAdminCardBatchValidationError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if services.IsAdminCardBatchAuthorizationError(err) {
			c.JSON(http.StatusForbidden, gin.H{"error": cardOperationForbidden})
			return
		}
		kit.Logger.Error("批量生成卡密失败",
			zap.String("app_id", req.AppID),
			zap.Int("count", req.Count),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成卡密失败，请稍后再试"})
		return
	}

	// 记录敏感操作日志
	detail := fmt.Sprintf("生成卡密 %d 张, 类型: %s, 批次: %s", req.Count, req.Type, result.BatchNo)
	_ = adminCardService.CreateOperationLog(&models.OperationLog{
		LogID:     uuid.New().String(),
		AppID:     req.AppID,
		UserID:    userID,
		Module:    "card",
		Action:    "generate",
		Detail:    detail,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		Success:   true,
	})

	kit.Logger.Info("批量生成卡密成功",
		zap.String("app_id", req.AppID),
		zap.Int("count", req.Count),
		zap.String("batch_no", result.BatchNo),
		zap.String("card_type", req.Type))

	c.JSON(http.StatusOK, gin.H{
		"message":  "生成成功",
		"count":    req.Count,
		"batch_no": result.BatchNo,
	})
}

// ExportCards 导出卡密
func ExportCards(c *gin.Context) {
	appID := c.Query("app_id")
	batchNo := c.Query("batch_no")
	status := c.Query("status")

	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定应用"})
		return
	}

	if !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": cardAppAccessError})
		return
	}

	userID, _ := getUserID(c)

	// 限制最大导出数量，防止内存溢出
	const maxExportLimit = 10000
	cardService := serviceProvider().AdminCard()
	codes, err := cardService.ListExportCardCodes(appID, batchNo, status, maxExportLimit)
	if err != nil {
		kit.Logger.Error("导出卡密查询失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	// 记录敏感操作日志
	detail := fmt.Sprintf("导出卡密 %d 张", len(codes))
	if batchNo != "" {
		detail += fmt.Sprintf(", 批次: %s", batchNo)
	}
	if status != "" && status != "all" {
		detail += fmt.Sprintf(", 状态筛选: %s", status)
	}
	_ = cardService.CreateOperationLog(&models.OperationLog{
		LogID:     uuid.New().String(),
		AppID:     appID,
		UserID:    userID,
		Module:    "card",
		Action:    "export",
		Detail:    detail,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		Success:   true,
	})

	kit.Logger.Info("导出卡密",
		zap.String("user_id", userID),
		zap.String("app_id", appID),
		zap.Int("count", len(codes)),
		zap.String("batch_no", batchNo),
		zap.String("status", status),
		zap.String("ip", c.ClientIP()))

	c.JSON(http.StatusOK, gin.H{
		"count": len(codes),
		"codes": codes,
	})
}

// DeleteCard 删除单个卡密
func DeleteCard(c *gin.Context) {
	id := c.Param("id")

	cardService := serviceProvider().AdminCard()
	card, err := cardService.GetCardByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "卡密不存在或无权访问"})
		return
	}

	if !verifyAppOwnershipByAppID(c, card.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此卡密"})
		return
	}

	if err := cardService.DeleteCard(card); err != nil {
		kit.Logger.Error("删除卡密失败",
			zap.String("card_code", card.Code),
			zap.String("app_id", card.AppID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardDeleteFailed})
		return
	}

	kit.Logger.Warn("删除卡密成功",
		zap.String("card_code", card.Code),
		zap.String("app_id", card.AppID),
		zap.String("batch_no", card.BatchNo),
		zap.String("ip", c.ClientIP()))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    card.AppID,
		Module:   "card",
		Action:   "delete",
		TargetID: card.CardID,
		Detail:   "删除卡密: " + card.Code,
	})

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// BatchDeleteCards 批量删除卡密
func BatchDeleteCards(c *gin.Context) {
	var req struct {
		IDs []string `json:"ids" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择卡密"})
		return
	}

	// 验证归属
	userID, _ := getUserID(c)
	cardService := serviceProvider().AdminCard()
	appIDs, err := cardService.ListOwnerAppIDs(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardAppListError})
		return
	}

	validCount, err := cardService.CountOwnedCards(req.IDs, appIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "校验卡密失败"})
		return
	}
	if validCount != int64(len(req.IDs)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "包含无权操作的卡密"})
		return
	}

	if err := cardService.DeleteCardsByIDs(req.IDs); err != nil {
		kit.Logger.Error("批量删除卡密失败",
			zap.Int("count", len(req.IDs)),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardDeleteFailed})
		return
	}

	kit.Logger.Warn("批量删除卡密成功",
		zap.Int("count", len(req.IDs)),
		zap.String("ip", c.ClientIP()))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "card",
		Action: "batch_delete",
		Detail: fmt.Sprintf("批量删除卡密: %d 个", len(req.IDs)),
	})

	c.JSON(http.StatusOK, gin.H{"message": "删除成功", "count": len(req.IDs)})
}

// BatchDeleteByBatch 按批次删除
func BatchDeleteByBatch(c *gin.Context) {
	var req struct {
		AppID   string `json:"app_id" binding:"required"`
		BatchNo string `json:"batch_no" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	cardService := serviceProvider().AdminCard()
	deletedCount, err := cardService.DeleteCardsByBatch(req.AppID, req.BatchNo)
	if err != nil {

		kit.Logger.Error("按批次删除卡密失败",

			zap.String("app_id", req.AppID),

			zap.String("batch_no", req.BatchNo),

			zap.Error(err))

		c.JSON(http.StatusInternalServerError, gin.H{"error": cardDeleteFailed})

		return

	}

	kit.Logger.Warn("按批次删除卡密成功",

		zap.String("app_id", req.AppID),

		zap.String("batch_no", req.BatchNo),

		zap.Int64("count", deletedCount),

		zap.String("ip", c.ClientIP()))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    req.AppID,
		Module:   "card",
		Action:   "batch_delete",
		TargetID: req.BatchNo,
		Detail:   fmt.Sprintf("按批次删除卡密: %s，共 %d 个", req.BatchNo, deletedCount),
	})

	c.JSON(http.StatusOK, gin.H{"message": "删除成功", "count": deletedCount})
}

// CreateCardRequest 创建单张卡密请求
type CreateCardRequest struct {
	AppID             string `json:"app_id" binding:"required"`
	Code              string `json:"code" binding:"required"`
	Type              string `json:"type" binding:"required"`
	UsageType         string `json:"usage_type"` // 用途类型: login(登录卡), recharge(充值卡)
	TimeValue         int    `json:"time_value"`
	PointsValue       int    `json:"points_value"`
	IsPermanent       bool   `json:"is_permanent"`
	IsUnlimitedPoints bool   `json:"is_unlimited_points"`
	UnbindQuota       int    `json:"unbind_quota"`
	ExpiresAt         string `json:"expires_at"` // 格式 "2025-12-31"
}

// UpdateCardRequest 更新卡密请求。
type UpdateCardRequest struct {
	Code              *string `json:"code"`
	Type              *string `json:"type"`
	UsageType         *string `json:"usage_type"`
	TimeValue         *int    `json:"time_value"`
	PointsValue       *int    `json:"points_value"`
	IsPermanent       *bool   `json:"is_permanent"`
	IsUnlimitedPoints *bool   `json:"is_unlimited_points"`
	UnbindQuota       *int    `json:"unbind_quota"`
	ExpiresAt         *string `json:"expires_at"`
	Remark            *string `json:"remark"`
}

// CreateCard 创建单张卡密
func CreateCard(c *gin.Context) {
	var req CreateCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardParamErrorPrefix + err.Error()})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": cardOperationForbidden})
		return
	}

	cardService := serviceProvider().AdminCard()
	card, err := cardService.CreateAdminCard(services.AdminCardCreateInput{
		AppID:             req.AppID,
		Code:              req.Code,
		Type:              req.Type,
		UsageType:         req.UsageType,
		TimeValue:         req.TimeValue,
		PointsValue:       req.PointsValue,
		IsPermanent:       req.IsPermanent,
		IsUnlimitedPoints: req.IsUnlimitedPoints,
		UnbindQuota:       req.UnbindQuota,
		ExpiresAt:         req.ExpiresAt,
	})
	if err != nil {
		if errors.Is(err, services.ErrAdminCardCreateCodeExists) || services.IsAdminCardCreateValidationError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		kit.Logger.Error("创建卡密失败",
			zap.String("app_id", req.AppID),
			zap.String("card_type", req.Type),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建卡密失败，请稍后再试"})
		return
	}

	kit.Logger.Info("创建卡密成功",
		zap.String("card_code", card.Code),
		zap.String("app_id", card.AppID),
		zap.String("card_type", card.Type),
		zap.Int("time_value", card.TimeValue),
		zap.Int("points_value", card.PointsValue),
		zap.String("batch_no", card.BatchNo))

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    card.AppID,
		Module:   "card",
		Action:   "create",
		TargetID: card.CardID,
		Detail:   "创建卡密: " + card.Code,
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "创建成功",
		"card":    card,
	})
}

// UpdateCard 更新单张卡密。
func UpdateCard(c *gin.Context) {
	id := c.Param("id")
	var req UpdateCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardParamErrorPrefix + err.Error()})
		return
	}

	cardService := serviceProvider().AdminCard()
	card, err := cardService.GetCardByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "卡密不存在或无权访问"})
		return
	}
	if !verifyAppOwnershipByAppID(c, card.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此卡密"})
		return
	}
	if card.Status != models.CardStatusUnused && card.Status != models.CardStatusDisabled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "该卡密已使用或已过期，不能编辑"})
		return
	}

	updates, err := buildCardUpdates(cardService, card, req)
	if err != nil {
		var lookupErr *cardCodeLookupError
		if errors.As(err, &lookupErr) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "检查卡密失败"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(updates) > 0 {
		if err := cardService.UpdateCard(card, updates); err != nil {
			if errors.Is(err, services.ErrInvalidCardUsageContract) || errors.Is(err, services.ErrInvalidProductCardContract) || errors.Is(err, services.ErrEntitlementKindsConflict) {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			kit.Logger.Error("更新卡密失败",
				zap.String("card_id", card.CardID),
				zap.String("app_id", card.AppID),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "更新卡密失败，请稍后再试"})
			return
		}
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    card.AppID,
		Module:   "card",
		Action:   "update",
		TargetID: card.CardID,
		Detail:   "更新卡密: " + card.Code,
	})

	c.JSON(http.StatusOK, gin.H{"message": "保存成功", "card": card})
}

type cardCodeLookupError struct{ err error }

func (e *cardCodeLookupError) Error() string { return e.err.Error() }

func (e *cardCodeLookupError) Unwrap() error { return e.err }

type cardUpdateState struct {
	cardType          string
	usageType         string
	isPermanent       bool
	isUnlimitedPoints bool
	timeValue         int
	pointsValue       int
	unbindQuota       int
}

func buildCardUpdates(service *services.AdminCardService, card *models.Card, req UpdateCardRequest) (map[string]interface{}, error) {
	updates := make(map[string]interface{})
	state := cardUpdateState{
		cardType:          card.Type,
		usageType:         card.UsageType,
		isPermanent:       card.IsPermanent,
		isUnlimitedPoints: card.IsUnlimitedPoints,
		timeValue:         card.TimeValue,
		pointsValue:       card.PointsValue,
		unbindQuota:       card.UnbindQuota,
	}
	if err := applyCardCodeUpdate(service, card, req.Code, updates); err != nil {
		return nil, err
	}
	if err := applyCardTypeUpdate(&state, req, updates); err != nil {
		return nil, err
	}
	if err := applyCardEntitlementUpdates(&state, req, updates); err != nil {
		return nil, err
	}
	if err := applyCardExpiryUpdate(req.ExpiresAt, updates); err != nil {
		return nil, err
	}
	if err := applyCardRemarkUpdate(req.Remark, updates); err != nil {
		return nil, err
	}
	return updates, nil
}

func applyCardCodeUpdate(service *services.AdminCardService, card *models.Card, code *string, updates map[string]interface{}) error {
	if code == nil {
		return nil
	}
	normalized := strings.TrimSpace(*code)
	if normalized == "" {
		return errors.New("卡密码不能为空")
	}
	if normalized != card.Code {
		exists, err := service.CardCodeExists(normalized)
		if err != nil {
			return &cardCodeLookupError{err: err}
		}
		if exists {
			return errors.New("卡密已存在，请重新生成")
		}
	}
	updates["code"] = normalized
	return nil
}

func applyCardTypeUpdate(state *cardUpdateState, req UpdateCardRequest, updates map[string]interface{}) error {
	if req.Type != nil {
		state.cardType = strings.TrimSpace(*req.Type)
		if state.cardType == "" {
			return errors.New("卡密类型不能为空")
		}
		updates["type"] = state.cardType
	}
	if req.UsageType != nil {
		state.usageType = strings.TrimSpace(*req.UsageType)
		if state.usageType != models.CardUsageLogin && state.usageType != models.CardUsageRecharge && state.usageType != models.CardUsageUnbind {
			return errors.New("用途类型无效，只能是 login、recharge 或 unbind")
		}
		updates["usage_type"] = state.usageType
	}
	return nil
}

func applyCardEntitlementUpdates(state *cardUpdateState, req UpdateCardRequest, updates map[string]interface{}) error {
	if err := applyCardTimeUpdate(state, req.TimeValue, updates); err != nil {
		return err
	}
	applyCardPermanentUpdate(state, req.IsPermanent, updates)
	if err := applyCardPointsUpdate(state, req.PointsValue, updates); err != nil {
		return err
	}
	applyCardUnlimitedPointsUpdate(state, req.IsUnlimitedPoints, updates)
	if err := applyCardUnbindQuotaUpdate(state, req.UnbindQuota, updates); err != nil {
		return err
	}
	return applyNormalizedCardEntitlements(state, updates)
}

func applyCardTimeUpdate(state *cardUpdateState, value *int, updates map[string]interface{}) error {
	if value == nil {
		return nil
	}
	if *value < 0 {
		return errors.New("时长不能小于 0")
	}
	state.timeValue = *value
	updates["time_value"] = state.timeValue
	return nil
}

func applyCardPermanentUpdate(state *cardUpdateState, value *bool, updates map[string]interface{}) {
	if value == nil {
		return
	}
	state.isPermanent = *value
	updates["is_permanent"] = state.isPermanent
}

func applyCardPointsUpdate(state *cardUpdateState, value *int, updates map[string]interface{}) error {
	if value == nil {
		return nil
	}
	if *value < 0 {
		return errors.New("点数不能小于 0")
	}
	state.pointsValue = *value
	updates["points_value"] = state.pointsValue
	return nil
}

func applyCardUnlimitedPointsUpdate(state *cardUpdateState, value *bool, updates map[string]interface{}) {
	if value == nil {
		return
	}
	state.isUnlimitedPoints = *value
	updates["is_unlimited_points"] = state.isUnlimitedPoints
}

func applyCardUnbindQuotaUpdate(state *cardUpdateState, value *int, updates map[string]interface{}) error {
	if value == nil {
		return nil
	}
	if *value < 0 {
		return errors.New("换绑次数不能小于 0")
	}
	state.unbindQuota = *value
	updates["unbind_quota"] = state.unbindQuota
	return nil
}

func applyNormalizedCardEntitlements(state *cardUpdateState, updates map[string]interface{}) error {
	normalizedTime, normalizedPoints, err := services.NormalizeProductEntitlements(state.cardType, state.isPermanent, state.isUnlimitedPoints, state.timeValue, state.pointsValue)
	if err != nil {
		return err
	}
	if state.isPermanent {
		updates["time_value"] = normalizedTime
	}
	if state.isUnlimitedPoints {
		updates["points_value"] = normalizedPoints
	}
	contract, err := services.PrepareCardEntitlementContract(services.CardUsageContract{
		CardType: state.cardType, UsageType: state.usageType, TimeValue: normalizedTime,
		PointsValue: normalizedPoints, IsPermanent: state.isPermanent,
		IsUnlimitedPoints: state.isUnlimitedPoints, UnbindQuota: state.unbindQuota,
	})
	if err != nil {
		return err
	}
	if services.IsModernProductCardType(state.cardType) {
		updates["time_value"] = contract.TimeValue
		updates["points_value"] = contract.PointsValue
		updates["is_permanent"] = contract.IsPermanent
		updates["is_unlimited_points"] = contract.IsUnlimitedPoints
		updates["unbind_quota"] = contract.UnbindQuota
	}
	return nil
}

func applyCardExpiryUpdate(expiresAt *string, updates map[string]interface{}) error {
	if expiresAt == nil {
		return nil
	}
	expiresAtText := strings.TrimSpace(*expiresAt)
	if expiresAtText == "" {
		updates["expires_at"] = nil
		return nil
	}
	t, err := time.Parse("2006-01-02", expiresAtText)
	if err != nil {
		return errors.New("有效期格式错误，请使用 YYYY-MM-DD")
	}
	t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	updates["expires_at"] = &t
	return nil
}

func applyCardRemarkUpdate(remark *string, updates map[string]interface{}) error {
	if remark == nil {
		return nil
	}
	normalized := strings.TrimSpace(*remark)
	if len([]rune(normalized)) > 255 {
		return errors.New("备注不能超过 255 个字符")
	}
	updates["remark"] = normalized
	return nil
}

// BatchUpdateCardsRequest 批量操作卡密请求
type BatchUpdateCardsRequest struct {
	Action  string   `json:"action" binding:"required"` // delete, set_expired, disable, enable
	CardIDs []string `json:"card_ids" binding:"required"`
}

// BatchUpdateCards 批量操作卡密
func BatchUpdateCards(c *gin.Context) {
	var req BatchUpdateCardsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": cardParamErrorPrefix + err.Error()})
		return
	}

	if len(req.CardIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择卡密"})
		return
	}

	// 验证归属
	userID, _ := getUserID(c)
	cardService := serviceProvider().AdminCard()
	appIDs, err := cardService.ListOwnerAppIDs(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardAppListError})
		return
	}

	if len(appIDs) == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	// 验证所有卡密都属于用户的应用
	validCount, err := cardService.CountOwnedCards(req.CardIDs, appIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "校验卡密失败"})
		return
	}
	if validCount != int64(len(req.CardIDs)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "包含无权操作的卡密"})
		return
	}

	outcome, err := executeBatchCardAction(c, cardService, req)
	if err != nil {
		var invalidEnableErr *invalidBatchCardEnableError
		if errors.As(err, &invalidEnableErr) {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":         "无法重新启用已使用或已过期的卡密",
				"invalid_count": invalidEnableErr.count,
			})
			return
		}
		var invalidDisableErr *invalidBatchCardDisableError
		if errors.As(err, &invalidDisableErr) {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":         "无法禁用已充值的卡密",
				"invalid_count": invalidDisableErr.count,
			})
			return
		}
		var unsupportedErr *unsupportedBatchCardActionError
		if errors.As(err, &unsupportedErr) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的操作: " + unsupportedErr.action})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardOperationError})
		return
	}

	response := gin.H{
		"message": outcome.message,
		"count":   len(req.CardIDs),
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "card",
		Action: "batch_" + req.Action,
		Detail: fmt.Sprintf("批量操作卡密: %s，共 %d 个", req.Action, len(req.CardIDs)),
	})

	if err := addBatchCardDisableWarning(response, cardService, req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardOperationError})
		return
	}

	c.JSON(http.StatusOK, response)
}

func addBatchCardDisableWarning(response gin.H, service *services.AdminCardService, req BatchUpdateCardsRequest) error {
	if req.Action != "disable" {
		return nil
	}
	usedCount, err := service.CountUsedCards(req.CardIDs)
	if err != nil {
		return err
	}
	if usedCount > 0 {
		response["used_count"] = usedCount
		response["warning"] = "这些卡密已被用户使用，禁用不会影响已授权的用户"
	}
	return nil
}

type batchCardActionOutcome struct {
	message string
}

type invalidBatchCardEnableError struct{ count int }

func (e *invalidBatchCardEnableError) Error() string { return "invalid cards cannot be enabled" }

type invalidBatchCardDisableError struct{ count int }

func (e *invalidBatchCardDisableError) Error() string { return "recharged cards cannot be disabled" }

type unsupportedBatchCardActionError struct{ action string }

func (e *unsupportedBatchCardActionError) Error() string { return "unsupported batch card action" }

func executeBatchCardAction(c *gin.Context, service *services.AdminCardService, req BatchUpdateCardsRequest) (batchCardActionOutcome, error) {
	switch req.Action {
	case "delete":
		return executeBatchCardDelete(c, service, req.CardIDs)
	case "set_expired":
		return executeBatchCardExpire(c, service, req.CardIDs)
	case "disable":
		return executeBatchCardDisable(c, service, req.CardIDs)
	case "enable":
		return executeBatchCardEnable(c, service, req.CardIDs)
	default:
		kit.Logger.Warn("批量操作卡密失败：不支持的操作",
			zap.String("action", req.Action),
			zap.Int("count", len(req.CardIDs)))
		return batchCardActionOutcome{}, &unsupportedBatchCardActionError{action: req.Action}
	}
}

func executeBatchCardDelete(c *gin.Context, service *services.AdminCardService, cardIDs []string) (batchCardActionOutcome, error) {
	if err := service.DeleteCardsByIDs(cardIDs); err != nil {
		kit.Logger.Error("批量操作卡密失败：删除",
			zap.Int("count", len(cardIDs)),
			zap.Error(err))
		return batchCardActionOutcome{}, err
	}
	kit.Logger.Warn("批量操作卡密成功：删除",
		zap.Int("count", len(cardIDs)),
		zap.String("ip", c.ClientIP()))
	return batchCardActionOutcome{message: "删除成功"}, nil
}

func executeBatchCardExpire(c *gin.Context, service *services.AdminCardService, cardIDs []string) (batchCardActionOutcome, error) {
	cards, err := service.GetCardsByIDs(cardIDs)
	if err != nil {
		return batchCardActionOutcome{}, err
	}
	statusChanges := cardStatusCounts(cards)
	if err := service.ExpireCards(cardIDs); err != nil {
		kit.Logger.Error("批量操作卡密失败：设为过期",
			zap.Int("count", len(cardIDs)),
			zap.Any("status_changes", statusChanges),
			zap.Error(err))
		return batchCardActionOutcome{}, err
	}
	kit.Logger.Info("批量操作卡密成功：设为过期",
		zap.Int("count", len(cardIDs)),
		zap.Any("status_changes", statusChanges),
		zap.String("new_status", models.CardStatusExpired),
		zap.String("ip", c.ClientIP()))
	return batchCardActionOutcome{message: "已设为过期"}, nil
}

func executeBatchCardDisable(c *gin.Context, service *services.AdminCardService, cardIDs []string) (batchCardActionOutcome, error) {
	invalidCards, err := service.FindInvalidDisableCards(cardIDs)
	if err != nil {
		return batchCardActionOutcome{}, err
	}
	if len(invalidCards) > 0 {
		kit.Logger.Warn("尝试禁用已充值卡密",
			zap.Int("invalid_count", len(invalidCards)),
			zap.String("ip", c.ClientIP()))
		return batchCardActionOutcome{}, &invalidBatchCardDisableError{count: len(invalidCards)}
	}

	usedCount, err := service.CountUsedCards(cardIDs)
	if err != nil {
		return batchCardActionOutcome{}, err
	}
	cards, err := service.GetCardsByIDs(cardIDs)
	if err != nil {
		return batchCardActionOutcome{}, err
	}
	statusChanges := cardStatusCounts(cards)
	if err := service.DisableCards(cardIDs); err != nil {
		kit.Logger.Error("批量操作卡密失败：禁用",
			zap.Int("count", len(cardIDs)),
			zap.Int64("used_count", usedCount),
			zap.Any("status_changes", statusChanges),
			zap.Error(err))
		return batchCardActionOutcome{}, err
	}
	kit.Logger.Info("批量操作卡密成功：禁用",
		zap.Int("count", len(cardIDs)),
		zap.Int64("used_count", usedCount),
		zap.Any("status_changes", statusChanges),
		zap.String("new_status", models.CardStatusDisabled),
		zap.String("ip", c.ClientIP()))
	return batchCardActionOutcome{message: "已禁用"}, nil
}

func executeBatchCardEnable(c *gin.Context, service *services.AdminCardService, cardIDs []string) (batchCardActionOutcome, error) {
	invalidCards, err := service.FindInvalidEnableCards(cardIDs)
	if err != nil {
		return batchCardActionOutcome{}, err
	}
	if len(invalidCards) > 0 {
		kit.Logger.Warn("尝试重新启用无效卡密",
			zap.Int("invalid_count", len(invalidCards)),
			zap.String("ip", c.ClientIP()))
		return batchCardActionOutcome{}, &invalidBatchCardEnableError{count: len(invalidCards)}
	}
	enabledCards, err := service.ListDisabledCards(cardIDs)
	if err != nil {
		return batchCardActionOutcome{}, err
	}
	if err := service.EnableDisabledCards(cardIDs); err != nil {
		kit.Logger.Error("批量操作卡密失败：启用",
			zap.Int("count", len(cardIDs)),
			zap.Int("enabled_count", len(enabledCards)),
			zap.Error(err))
		return batchCardActionOutcome{}, err
	}
	kit.Logger.Info("批量操作卡密成功：启用",
		zap.Int("count", len(cardIDs)),
		zap.Int("enabled_count", len(enabledCards)),
		zap.String("old_status", models.CardStatusDisabled),
		zap.String("new_status", models.CardStatusUnused),
		zap.String("ip", c.ClientIP()))
	return batchCardActionOutcome{message: "已启用"}, nil
}

func cardStatusCounts(cards []models.Card) map[string]int {
	statusChanges := make(map[string]int)
	for _, card := range cards {
		statusChanges[card.Status]++
	}
	return statusChanges
}

// CheckCardStatus 检查并更新所有卡密状态
// 这个函数应该被定时任务调用
func CheckCardStatus() {
	cardService := serviceProvider().Card()
	cardService.CheckCardStatus()
}

// GetAgentCards 代理商查看自己生成的卡密
func GetAgentCards(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	cardType := c.Query("type")
	keyword := c.Query("keyword")
	supplyOrder := c.Query("supply_order") // 供货订单号
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// 获取代理商信息
	agent := middleware.GetAgentFromContext(c)
	if agent == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": cardAgentAuthError})
		return
	}

	if appID != "" && !agentHasAppAccess(agent, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": cardAppAccessError})
		return
	}

	// 关键字搜索
	if keyword != "" {
		keyword = kit.SanitizeSearchKeyword(keyword)
	}

	cardService := serviceProvider().AdminCard()
	result, err := cardService.ListAgentCards(agent.AgentID, services.AgentCardFilters{
		AppID:       appID,
		Status:      status,
		Type:        cardType,
		Keyword:     keyword,
		SupplyOrder: supplyOrder,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardListError})
		return
	}

	// 批量查询用户信息（修复 N+1 查询问题）
	usersMap, err := cardService.GetCardUsernames(result.Items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardUserInfoError})
		return
	}

	cardItems := buildAgentCardItems(result.Items, usersMap)

	c.JSON(http.StatusOK, gin.H{
		"total": result.Total,
		"items": cardItems,
	})
}

func agentHasAppAccess(agent *models.Agent, appID string) bool {
	for _, authorizedApp := range agent.AuthorizedApps {
		if authorizedApp == appID {
			return true
		}
	}
	return false
}

func buildAgentCardItems(cards []models.Card, users map[string]string) []gin.H {
	items := make([]gin.H, len(cards))
	for i, card := range cards {
		items[i] = gin.H{
			"id":                  card.CardID,
			"app_id":              card.AppID,
			"code":                maskCardListCode(card.Code),
			"type":                card.Type,
			"usage_type":          card.UsageType,
			"time_value":          card.TimeValue,
			"points_value":        card.PointsValue,
			"is_permanent":        card.IsPermanent,
			"is_unlimited_points": card.IsUnlimitedPoints,
			"unbind_quota":        card.UnbindQuota,
			"status":              card.Status,
			"used_by":             card.UsedBy,
			"used_at":             card.UsedAt,
			"expires_at":          card.ExpiresAt,
			"batch_no":            card.BatchNo,
			"remark":              card.Remark,
			"created_at":          card.CreatedAt,
			"updated_at":          card.UpdatedAt,
		}
		if card.UsedBy != nil {
			if username, ok := users[*card.UsedBy]; ok {
				items[i]["used_by_name"] = username
			}
		}
	}
	return items
}

// GetAgentCardStats 代理商获取卡密统计
func GetAgentCardStats(c *gin.Context) {
	appID := c.Query("app_id")

	// 获取代理商信息
	agent := middleware.GetAgentFromContext(c)
	if agent == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": cardAgentAuthError})
		return
	}

	// 应用筛选
	if appID != "" {
		// 验证应用是否在代理商的授权应用列表中
		hasAccess := false
		for _, authorizedApp := range agent.AuthorizedApps {
			if authorizedApp == appID {
				hasAccess = true
				break
			}
		}
		if !hasAccess {
			c.JSON(http.StatusForbidden, gin.H{"error": cardAppAccessError})
			return
		}
	}

	stats, err := serviceProvider().AdminCard().GetAgentCardStats(agent.AgentID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardStatsError})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":     stats.Total,
		"unused":    stats.Unused,
		"bound":     stats.Bound,
		"recharged": stats.Recharged,
		"expired":   stats.Expired,
		"disabled":  stats.Disabled,
		"by_app":    stats.ByApp,
	})
}

func maskCardListCode(code string) string {
	if len(code) < 2 {
		return "****"
	}
	if len(code) <= 8 {
		return code[:2] + "****"
	}
	return code[:4] + "****" + code[len(code)-4:]
}
