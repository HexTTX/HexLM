package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"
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

	// 验证应用归属
	if appID != "" && !verifyAppOwnership(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
		return
	}

	cardService := serviceProvider().AdminCard()
	var appIDs []string
	if appID != "" {
		appIDs = []string{appID}
	} else {
		userID, _ := getUserID(c)
		var err error
		appIDs, err = cardService.ListOwnerAppIDs(userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "获取应用列表失败"})
			return
		}
		if len(appIDs) == 0 {
			c.JSON(http.StatusOK, CardListResponse{Total: 0, Items: []models.Card{}})
			return
		}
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取卡密列表失败"})
		return
	}
	usersMap, err := cardService.GetCardUsernames(result.Items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取用户信息失败"})
		return
	}
	shopMetadata, err := loadShopCardFulfillmentMetadata(serviceProvider().DB(), result.Items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取商城卡密来源失败"})
		return
	}

	// 填充使用者用户名
	cardItems := make([]gin.H, len(result.Items))
	for i, card := range result.Items {
		code := card.Code
		if card.Source == "shop" {
			code = "••••••••"
		}
		cardItems[i] = gin.H{
			"id":                  card.CardID,
			"app_id":              card.AppID,
			"code":                code,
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
			"source":              card.Source,
			"is_code_masked":      card.Source == "shop",
		}
		if card.SourceFulfillmentID != nil {
			if metadata, ok := shopMetadata[*card.SourceFulfillmentID]; ok {
				cardItems[i]["order_no"] = metadata.OrderNo
				cardItems[i]["delivered_at"] = metadata.DeliveredAt
			}
		}

		// 从 Map 中获取用户名
		if card.UsedBy != nil {
			if username, ok := usersMap[*card.UsedBy]; ok {
				cardItems[i]["used_by_name"] = username
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"total": result.Total,
		"items": cardItems,
	})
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

// RevealShopCardCode exposes one shop-issued code only after an explicit,
// auditable administrator action. Listing endpoints never return that value.
func RevealShopCardCode(c *gin.Context) {
	card, err := serviceProvider().AdminCard().GetCardByID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "卡密不存在"})
		return
	}
	if !verifyAppOwnershipByAppID(c, card.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此卡密"})
		return
	}
	if card.Source != "shop" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅商城来源卡密需要单独查看"})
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
		AppID: card.AppID, Module: "card", Action: action, TargetID: card.CardID, Detail: detail,
	})
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("Referrer-Policy", "no-referrer")
	c.JSON(http.StatusOK, gin.H{"code": card.Code})
}

// GetCardStats 获取卡密统计
func GetCardStats(c *gin.Context) {
	appID := c.Query("app_id")

	userID, _ := getUserID(c)
	var appIDs []string
	cardService := serviceProvider().AdminCard()

	if appID != "" {
		if !verifyAppOwnership(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
			return
		}
		appIDs = []string{appID}
	} else {
		var err error
		appIDs, err = cardService.ListOwnerAppIDs(userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "获取应用列表失败"})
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取卡密统计失败"})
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

	// 安全检查：限制最大生成数量
	if req.Count < 1 || req.Count > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "生成数量必须在 1-1000 之间"})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	// 确定时间和点数值
	timeValue := req.TimeValue
	pointsValue := req.PointsValue
	if cardType, ok := models.CardTypes[req.Type]; ok {
		if timeValue == 0 {
			timeValue = cardType.Time
		}
		if pointsValue == 0 {
			pointsValue = cardType.Points
		}
	}
	timeValue, pointsValue, err := services.NormalizeProductEntitlements(req.Type, req.IsPermanent, req.IsUnlimitedPoints, timeValue, pointsValue)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 确定用途类型，默认为登录卡
	usageType := req.UsageType
	if usageType == "" {
		usageType = models.CardUsageLogin
	} else if usageType != models.CardUsageLogin && usageType != models.CardUsageRecharge && usageType != models.CardUsageUnbind {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用途类型无效，只能是 login、recharge 或 unbind"})
		return
	}
	cardContract, err := services.PrepareCardEntitlementContract(services.CardUsageContract{
		CardType:          req.Type,
		UsageType:         usageType,
		TimeValue:         timeValue,
		PointsValue:       pointsValue,
		IsPermanent:       req.IsPermanent,
		IsUnlimitedPoints: req.IsUnlimitedPoints,
		UnbindQuota:       req.UnbindQuota,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	timeValue = cardContract.TimeValue
	pointsValue = cardContract.PointsValue
	usageType = cardContract.UsageType

	// 解析过期时间
	var expiresAt *time.Time
	if req.ExpiresAt != "" {
		t, err := time.Parse("2006-01-02", req.ExpiresAt)
		if err == nil {
			t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second) // 设为当天最后一秒
			expiresAt = &t
		}
	}

	// 生成批次号
	batchNo := fmt.Sprintf("B%s", time.Now().Format("20060102150405"))

	// 批量生成（使用并发控制）
	const maxConcurrency = 10 // 最大并发数
	sem := make(chan struct{}, maxConcurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	cards := make([]models.Card, req.Count)
	generatedCodes := make(map[string]bool) // 用于防止并发时生成重复卡密
	var generateErr error

	for i := 0; i < req.Count; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}        // 获取信号量
			defer func() { <-sem }() // 释放信号量

			var code string
			var exists bool

			for {
				generatedCode, err := generateAdminCardCode(req.Prefix)
				if err != nil {
					mu.Lock()
					if generateErr == nil {
						generateErr = err
					}
					mu.Unlock()
					return
				}
				code = generatedCode

				mu.Lock()
				exists = generatedCodes[code]
				if !exists {
					generatedCodes[code] = true
				}
				mu.Unlock()

				if !exists {
					break
				}
				// 如果已存在，继续生成
			}

			card := models.Card{
				AppID:             req.AppID,
				Code:              code,
				Type:              req.Type,
				UsageType:         usageType,
				TimeValue:         timeValue,
				PointsValue:       pointsValue,
				IsPermanent:       cardContract.IsPermanent,
				IsUnlimitedPoints: cardContract.IsUnlimitedPoints,
				UnbindQuota:       cardContract.UnbindQuota,
				Status:            models.CardStatusUnused,
				ExpiresAt:         expiresAt,
				BatchNo:           batchNo,
				Remark:            req.Remark,
			}

			mu.Lock()
			cards[idx] = card
			mu.Unlock()
		}(i)
	}

	wg.Wait() // 等待所有 goroutine 完成
	if generateErr != nil {
		kit.Logger.Error("生成卡密随机源失败",
			zap.String("app_id", req.AppID),
			zap.Int("count", req.Count),
			zap.Error(generateErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成卡密失败，请稍后再试"})
		return
	}

	// 批量插入（数据库有唯一约束，会自动处理重复）
	adminCardService := serviceProvider().AdminCard()
	if err := adminCardService.CreateCards(cards); err != nil {
		kit.Logger.Error("批量生成卡密失败",
			zap.String("app_id", req.AppID),
			zap.Int("count", req.Count),
			zap.String("batch_no", batchNo),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成卡密失败，请稍后再试"})
		return
	}

	userID, _ := getUserID(c)

	// 记录敏感操作日志
	detail := fmt.Sprintf("生成卡密 %d 张, 类型: %s, 批次: %s", req.Count, req.Type, batchNo)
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
		zap.String("batch_no", batchNo),
		zap.String("card_type", req.Type))

	c.JSON(http.StatusOK, gin.H{
		"message":  "生成成功",
		"count":    req.Count,
		"batch_no": batchNo,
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
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除卡密失败，请稍后再试"})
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取应用列表失败"})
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除卡密失败，请稍后再试"})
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

		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除卡密失败，请稍后再试"})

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
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	// 检查卡密码是否已存在
	cardService := serviceProvider().AdminCard()
	exists, err := cardService.CardCodeExists(req.Code)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "检查卡密失败"})
		return
	}
	if exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "卡密已存在，请重新生成"})
		return
	}

	// 确定时间和点数值
	timeValue := req.TimeValue
	pointsValue := req.PointsValue
	if cardType, ok := models.CardTypes[req.Type]; ok {
		if timeValue == 0 {
			timeValue = cardType.Time
		}
		if pointsValue == 0 {
			pointsValue = cardType.Points
		}
	}
	timeValue, pointsValue, err = services.NormalizeProductEntitlements(req.Type, req.IsPermanent, req.IsUnlimitedPoints, timeValue, pointsValue)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 确定用途类型，默认为登录卡
	usageType := req.UsageType
	if usageType == "" {
		usageType = models.CardUsageLogin
	} else if usageType != models.CardUsageLogin && usageType != models.CardUsageRecharge && usageType != models.CardUsageUnbind {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用途类型无效，只能是 login、recharge 或 unbind"})
		return
	}
	cardContract, err := services.PrepareCardEntitlementContract(services.CardUsageContract{
		CardType:          req.Type,
		UsageType:         usageType,
		TimeValue:         timeValue,
		PointsValue:       pointsValue,
		IsPermanent:       req.IsPermanent,
		IsUnlimitedPoints: req.IsUnlimitedPoints,
		UnbindQuota:       req.UnbindQuota,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	timeValue = cardContract.TimeValue
	pointsValue = cardContract.PointsValue
	usageType = cardContract.UsageType

	// 解析过期时间
	var expiresAt *time.Time
	if req.ExpiresAt != "" {
		t, err := time.Parse("2006-01-02", req.ExpiresAt)
		if err == nil {
			t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
			expiresAt = &t
		}
	}

	card := models.Card{
		AppID:             req.AppID,
		Code:              req.Code,
		Type:              req.Type,
		UsageType:         usageType,
		TimeValue:         timeValue,
		PointsValue:       pointsValue,
		IsPermanent:       cardContract.IsPermanent,
		IsUnlimitedPoints: cardContract.IsUnlimitedPoints,
		UnbindQuota:       cardContract.UnbindQuota,
		Status:            models.CardStatusUnused,
		ExpiresAt:         expiresAt,
		BatchNo:           "M" + time.Now().Format("20060102150405"), // M = Manual
	}

	if err := cardService.CreateCard(&card); err != nil {
		if errors.Is(err, services.ErrInvalidCardUsageContract) || errors.Is(err, services.ErrInvalidProductCardContract) || errors.Is(err, services.ErrEntitlementKindsConflict) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		kit.Logger.Error("创建卡密失败",
			zap.String("card_code", card.Code),
			zap.String("app_id", card.AppID),
			zap.String("card_type", card.Type),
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
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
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

	updates := make(map[string]interface{})
	cardType := card.Type
	usageType := card.UsageType
	isPermanent := card.IsPermanent
	isUnlimitedPoints := card.IsUnlimitedPoints
	requestedTimeValue := card.TimeValue
	requestedPointsValue := card.PointsValue
	unbindQuota := card.UnbindQuota
	if req.Code != nil {
		code := strings.TrimSpace(*req.Code)
		if code == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "卡密码不能为空"})
			return
		}
		if code != card.Code {
			exists, err := cardService.CardCodeExists(code)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "检查卡密失败"})
				return
			}
			if exists {
				c.JSON(http.StatusBadRequest, gin.H{"error": "卡密已存在，请重新生成"})
				return
			}
		}
		updates["code"] = code
	}
	if req.Type != nil {
		cardType = strings.TrimSpace(*req.Type)
		if cardType == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "卡密类型不能为空"})
			return
		}
		updates["type"] = cardType
	}
	if req.UsageType != nil {
		usageType = strings.TrimSpace(*req.UsageType)
		if usageType != models.CardUsageLogin && usageType != models.CardUsageRecharge && usageType != models.CardUsageUnbind {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用途类型无效，只能是 login、recharge 或 unbind"})
			return
		}
		updates["usage_type"] = usageType
	}
	if req.TimeValue != nil {
		if *req.TimeValue < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "时长不能小于 0"})
			return
		}
		requestedTimeValue = *req.TimeValue
		updates["time_value"] = *req.TimeValue
	}
	if req.IsPermanent != nil {
		isPermanent = *req.IsPermanent
		updates["is_permanent"] = isPermanent
	}
	if req.PointsValue != nil {
		if *req.PointsValue < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "点数不能小于 0"})
			return
		}
		requestedPointsValue = *req.PointsValue
		updates["points_value"] = requestedPointsValue
	}
	if req.IsUnlimitedPoints != nil {
		isUnlimitedPoints = *req.IsUnlimitedPoints
		updates["is_unlimited_points"] = isUnlimitedPoints
	}
	normalizedTimeValue, normalizedPointsValue, err := services.NormalizeProductEntitlements(cardType, isPermanent, isUnlimitedPoints, requestedTimeValue, requestedPointsValue)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if isPermanent {
		updates["time_value"] = normalizedTimeValue
	}
	if isUnlimitedPoints {
		updates["points_value"] = normalizedPointsValue
	}
	if req.UnbindQuota != nil {
		if *req.UnbindQuota < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "换绑次数不能小于 0"})
			return
		}
		unbindQuota = *req.UnbindQuota
		updates["unbind_quota"] = *req.UnbindQuota
	}
	cardContract, err := services.PrepareCardEntitlementContract(services.CardUsageContract{
		CardType:          cardType,
		UsageType:         usageType,
		TimeValue:         normalizedTimeValue,
		PointsValue:       normalizedPointsValue,
		IsPermanent:       isPermanent,
		IsUnlimitedPoints: isUnlimitedPoints,
		UnbindQuota:       unbindQuota,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	normalizedTimeValue = cardContract.TimeValue
	normalizedPointsValue = cardContract.PointsValue
	usageType = cardContract.UsageType
	if services.IsModernProductCardType(cardType) {
		updates["time_value"] = cardContract.TimeValue
		updates["points_value"] = cardContract.PointsValue
		updates["is_permanent"] = cardContract.IsPermanent
		updates["is_unlimited_points"] = cardContract.IsUnlimitedPoints
		updates["unbind_quota"] = cardContract.UnbindQuota
	}
	if req.ExpiresAt != nil {
		expiresAtText := strings.TrimSpace(*req.ExpiresAt)
		if expiresAtText == "" {
			updates["expires_at"] = nil
		} else {
			t, err := time.Parse("2006-01-02", expiresAtText)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "有效期格式错误，请使用 YYYY-MM-DD"})
				return
			}
			t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
			updates["expires_at"] = &t
		}
	}
	if req.Remark != nil {
		remark := strings.TrimSpace(*req.Remark)
		if len([]rune(remark)) > 255 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "备注不能超过 255 个字符"})
			return
		}
		updates["remark"] = remark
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

// BatchUpdateCardsRequest 批量操作卡密请求
type BatchUpdateCardsRequest struct {
	Action  string   `json:"action" binding:"required"` // delete, set_expired, disable, enable
	CardIDs []string `json:"card_ids" binding:"required"`
}

// BatchUpdateCards 批量操作卡密
func BatchUpdateCards(c *gin.Context) {
	var req BatchUpdateCardsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取应用列表失败"})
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

	var result error
	var message string

	switch req.Action {
	case "delete":
		result = cardService.DeleteCardsByIDs(req.CardIDs)
		message = "删除成功"
		if result == nil {
			kit.Logger.Warn("批量操作卡密成功：删除",
				zap.Int("count", len(req.CardIDs)),
				zap.String("ip", c.ClientIP()))
		} else {
			kit.Logger.Error("批量操作卡密失败：删除",
				zap.Int("count", len(req.CardIDs)),
				zap.Error(err))
		}

	case "set_expired":
		// 查询卡密当前状态（用于日志记录）
		cards, err := cardService.GetCardsByIDs(req.CardIDs)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
			return
		}

		// 记录状态转换前的信息
		statusChanges := make(map[string]int)
		for _, card := range cards {
			statusChanges[card.Status]++
		}

		result = cardService.ExpireCards(req.CardIDs)
		message = "已设为过期"

		if result == nil {
			kit.Logger.Info("批量操作卡密成功：设为过期",
				zap.Int("count", len(req.CardIDs)),
				zap.Any("status_changes", statusChanges),
				zap.String("new_status", models.CardStatusExpired),
				zap.String("ip", c.ClientIP()))
		} else {
			kit.Logger.Error("批量操作卡密失败：设为过期",
				zap.Int("count", len(req.CardIDs)),
				zap.Any("status_changes", statusChanges),
				zap.Error(result))
		}

	case "disable":
		// 检查有多少用户已经使用了这些卡密
		usedCount, err := cardService.CountUsedCards(req.CardIDs)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
			return
		}

		// 查询卡密当前状态（用于日志记录）
		cards, err := cardService.GetCardsByIDs(req.CardIDs)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
			return
		}

		// 记录状态转换前的信息
		statusChanges := make(map[string]int)
		for _, card := range cards {
			statusChanges[card.Status]++
		}

		result = cardService.DisableCards(req.CardIDs)
		message = "已禁用"

		if result == nil {
			kit.Logger.Info("批量操作卡密成功：禁用",
				zap.Int("count", len(req.CardIDs)),
				zap.Int64("used_count", usedCount),
				zap.Any("status_changes", statusChanges),
				zap.String("new_status", models.CardStatusDisabled),
				zap.String("ip", c.ClientIP()))
		} else {
			kit.Logger.Error("批量操作卡密失败：禁用",
				zap.Int("count", len(req.CardIDs)),
				zap.Int64("used_count", usedCount),
				zap.Any("status_changes", statusChanges),
				zap.Error(result))
		}

	case "enable":
		// 只允许重新启用已禁用的卡密
		// 检查是否有已使用或已过期的卡密
		invalidCards, err := cardService.FindInvalidEnableCards(req.CardIDs)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
			return
		}

		if len(invalidCards) > 0 {
			// 有已使用或已过期的卡密，不允许重新启用
			kit.Logger.Warn("尝试重新启用无效卡密",
				zap.Int("invalid_count", len(invalidCards)),
				zap.String("ip", c.ClientIP()))
			c.JSON(http.StatusBadRequest, gin.H{
				"error":         "无法重新启用已使用或已过期的卡密",
				"invalid_count": len(invalidCards),
			})
			return
		}

		// 查询将被启用的卡密（用于日志记录）
		enabledCards, err := cardService.ListDisabledCards(req.CardIDs)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
			return
		}

		result = cardService.EnableDisabledCards(req.CardIDs)
		message = "已启用"

		if result == nil {
			kit.Logger.Info("批量操作卡密成功：启用",
				zap.Int("count", len(req.CardIDs)),
				zap.Int("enabled_count", len(enabledCards)),
				zap.String("old_status", models.CardStatusDisabled),
				zap.String("new_status", models.CardStatusUnused),
				zap.String("ip", c.ClientIP()))
		} else {
			kit.Logger.Error("批量操作卡密失败：启用",
				zap.Int("count", len(req.CardIDs)),
				zap.Int("enabled_count", len(enabledCards)),
				zap.Error(result))
		}

	default:
		kit.Logger.Warn("批量操作卡密失败：不支持的操作",
			zap.String("action", req.Action),
			zap.Int("count", len(req.CardIDs)))
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的操作: " + req.Action})
		return
	}

	if result != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
		return

	}

	response := gin.H{
		"message": message,
		"count":   len(req.CardIDs),
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "card",
		Action: "batch_" + req.Action,
		Detail: fmt.Sprintf("批量操作卡密: %s，共 %d 个", req.Action, len(req.CardIDs)),
	})

	// 如果是禁用操作且有已使用的卡密，添加提示信息

	if req.Action == "disable" {

		usedCount, err := cardService.CountUsedCards(req.CardIDs)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
			return
		}

		if usedCount > 0 {

			response["used_count"] = usedCount

			response["warning"] = "这些卡密已被用户使用，禁用不会影响已授权的用户"

		}

	}

	c.JSON(http.StatusOK, response)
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
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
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
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
			return
		}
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取卡密列表失败"})
		return
	}

	// 卡密码脱敏函数
	maskCode := func(code string) string {
		if len(code) <= 8 {
			return code[:2] + "****"
		}
		return code[:4] + "****" + code[len(code)-4:]
	}

	// 批量查询用户信息（修复 N+1 查询问题）
	usersMap, err := cardService.GetCardUsernames(result.Items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取用户信息失败"})
		return
	}

	// 填充 used_by_name
	cardItems := make([]gin.H, len(result.Items))
	for i, card := range result.Items {
		cardItems[i] = gin.H{
			"id":                  card.CardID,
			"app_id":              card.AppID,
			"code":                maskCode(card.Code), // 返回脱敏后的卡密码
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

		// 从 Map 中获取用户名
		if card.UsedBy != nil {
			if username, ok := usersMap[*card.UsedBy]; ok {
				cardItems[i]["used_by_name"] = username
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"total": result.Total,
		"items": cardItems,
	})
}

// GetAgentCardStats 代理商获取卡密统计
func GetAgentCardStats(c *gin.Context) {
	appID := c.Query("app_id")

	// 获取代理商信息
	agent := middleware.GetAgentFromContext(c)
	if agent == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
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
			c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此应用"})
			return
		}
	}

	stats, err := serviceProvider().AdminCard().GetAgentCardStats(agent.AgentID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取卡密统计失败"})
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
