package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
)

// SupplyOrderListResponse 供货订单列表响应
type SupplyOrderListResponse struct {
	Total int64                `json:"total"`
	Items []models.SupplyOrder `json:"items"`
}

// GetSupplyOrders 获取供货订单列表
func GetSupplyOrders(c *gin.Context) {
	appID := c.Query("app_id")
	agentID := c.Query("agent_id")
	status := c.Query("status")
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
	result, err := serviceProvider().AdminSupplyOrder().ListSupplyOrders(userID, services.AdminSupplyOrderFilters{
		AppID:   appID,
		AgentID: agentID,
		Status:  status,
		Keyword: keyword,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取供货订单列表失败"})
		return
	}

	c.JSON(http.StatusOK, SupplyOrderListResponse{
		Total: result.Total,
		Items: result.Items,
	})
}

// GetSupplyOrderStats 获取供货订单统计
func GetSupplyOrderStats(c *gin.Context) {
	appID := c.Query("app_id")
	userID, _ := getUserID(c)

	stats, err := serviceProvider().AdminSupplyOrder().GetSupplyOrderStats(userID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取供货订单统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":        stats.Total,
		"pending":      stats.Pending,
		"processing":   stats.Processing,
		"completed":    stats.Completed,
		"failed":       stats.Failed,
		"total_amount": stats.TotalAmount,
	})
}

// GetSupplyOrder 获取单个供货订单
func GetSupplyOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	order, err := serviceProvider().AdminSupplyOrder().GetSupplyOrderByOrderNo(userID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return
	}

	c.JSON(http.StatusOK, *order)
}

// CreateSupplyOrderRequest 创建供货订单请求
type CreateSupplyOrderRequest struct {
	AppID       string  `json:"app_id" binding:"required"`
	AgentID     string  `json:"agent_id" binding:"required"`
	ProductID   string  `json:"product_id"`
	ProductName string  `json:"product_name"`
	ProductType string  `json:"product_type"`
	Quantity    int     `json:"quantity" binding:"required,min=1"`
	UnitPrice   float64 `json:"unit_price"`
	Remark      string  `json:"remark"`
}

// CreateSupplyOrder 创建供货订单
func CreateSupplyOrder(c *gin.Context) {
	var req CreateSupplyOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}
	if err := services.ValidateSupplyOrderQuantity(req.Quantity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "供货数量必须在 1 到 1000 之间"})
		return
	}

	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()

	// 验证代理商
	agent, err := supplyOrderService.FindAgentForUser(req.AgentID, userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "代理商不存在"})
		return
	}

	// 验证代理商状态
	if agent.Status != models.AgentStatusActive {
		c.JSON(http.StatusForbidden, gin.H{"error": "代理商账户未激活"})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}
	if !services.IsAgentAuthorizedForApp(agent, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "代理商无权操作此应用"})
		return
	}

	unitPrice := req.UnitPrice
	productName := req.ProductName
	productType := req.ProductType

	if req.ProductID != "" {
		product, err := supplyOrderService.FindActiveProductForApp(req.ProductID, req.AppID)
		if err != nil {
			if errors.Is(err, services.ErrSupplyOrderProductUnavailable) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "商品不存在或已下架"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "商品读取失败"})
			return
		}
		if productName == "" {
			productName = product.Name
		}
		if productType == "" {
			productType = product.Type
		}
		if unitPrice == 0 {
			// 应用代理商折扣
			unitPrice = product.Price * agent.DiscountRate / 100
		}
	}

	totalPrice := unitPrice * float64(req.Quantity)

	// 检查代理商余额是否充足
	if agent.Balance < totalPrice {
		c.JSON(http.StatusBadRequest, gin.H{"error": "代理商余额不足"})
		return
	}

	order, err := supplyOrderService.CreateSupplyOrder(userID, services.AdminCreateSupplyOrderInput{
		AppID:       req.AppID,
		AgentID:     req.AgentID,
		ProductID:   req.ProductID,
		ProductName: productName,
		ProductType: productType,
		Quantity:    req.Quantity,
		UnitPrice:   unitPrice,
		Remark:      req.Remark,
	})
	if err != nil {
		if errors.Is(err, services.ErrSupplyOrderQuantityExceeded) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "供货数量必须在 1 到 1000 之间"})
			return
		}
		if errors.Is(err, services.ErrSupplyOrderInsufficientFunds) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "代理商余额不足"})
			return
		}
		if errors.Is(err, services.ErrSupplyOrderProductUnavailable) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "商品不存在或已下架"})
			return
		}
		if errors.Is(err, services.ErrSupplyOrderAgentAppUnauthorized) {
			c.JSON(http.StatusForbidden, gin.H{"error": "代理商无权操作此应用"})
			return
		}
		if services.IsDuplicateSupplyOrderNoError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "订单号冲突，请重试"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "supply_order",
		Action:   "create",
		TargetID: order.OrderNo,
		Detail:   "创建供货订单: " + order.OrderNo,
	})

	c.JSON(http.StatusOK, *order)
}

// ProcessSupplyOrder 处理供货订单（生成卡密）
func ProcessSupplyOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()

	order, err := supplyOrderService.GetSupplyOrderByOrderNo(userID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return
	}

	if order.Status != models.SupplyOrderStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "订单状态不允许处理"})
		return
	}
	if err := services.ValidateSupplyOrderQuantity(order.Quantity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "供货数量必须在 1 到 1000 之间"})
		return
	}

	cards := make([]string, order.Quantity)
	for i := 0; i < order.Quantity; i++ {
		cardCode, err := generateSupplyCardCode()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成卡密失败"})
			return
		}
		cards[i] = cardCode
	}

	cards, err = supplyOrderService.ProcessSupplyOrder(order, cards, time.Now())
	if err != nil {
		if errors.Is(err, services.ErrSupplyOrderQuantityExceeded) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "供货数量必须在 1 到 1000 之间"})
			return
		}
		if errors.Is(err, services.ErrSupplyOrderNotPending) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "订单状态不允许处理"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成卡密失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "supply_order",
		Action:   "process",
		TargetID: order.OrderNo,
		Detail:   fmt.Sprintf("处理供货订单: %s，共生成 %d 张卡密", order.OrderNo, len(cards)),
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "处理成功",
		"cards":   cards,
		"count":   len(cards),
	})
}

// CancelSupplyOrder 取消供货订单
func CancelSupplyOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()

	order, err := supplyOrderService.GetSupplyOrderByOrderNo(userID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return
	}

	if order.Status != models.SupplyOrderStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能取消待处理的订单"})
		return
	}

	if err := supplyOrderService.CancelSupplyOrder(order, userID); err != nil {
		if errors.Is(err, services.ErrSupplyOrderNotPending) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "只能取消待处理的订单"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "代理商不存在"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "supply_order",
		Action:   "cancel",
		TargetID: order.OrderNo,
		Detail:   "取消供货订单: " + order.OrderNo,
	})

	c.JSON(http.StatusOK, gin.H{"message": "订单已取消，余额已退还"})
}

// DeleteSupplyOrder 删除供货订单
func DeleteSupplyOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()

	order, err := supplyOrderService.GetSupplyOrderByOrderNo(userID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return
	}

	// 只能删除待处理或失败的订单
	if order.Status != models.SupplyOrderStatusPending && order.Status != models.SupplyOrderStatusFailed {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能删除待处理或失败的订单"})
		return
	}

	if err := supplyOrderService.DeleteSupplyOrder(order); err != nil {
		if errors.Is(err, services.ErrSupplyOrderNotDeletable) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "只能删除待处理或失败的订单"})
			return
		}
		kit.Logger.Error("删除供货订单失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除供货订单失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "supply_order",
		Action:   "delete",
		TargetID: order.OrderNo,
		Detail:   "删除供货订单: " + order.OrderNo,
	})
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// RetrySupplyOrder 重试失败的供货订单
func RetrySupplyOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()

	order, err := supplyOrderService.GetSupplyOrderByOrderNo(userID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
		return
	}

	// 只能重试失败的订单
	if order.Status != models.SupplyOrderStatusFailed {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能重试失败的订单"})
		return
	}

	// 重置状态为待处理
	if err := supplyOrderService.RetrySupplyOrder(order); err != nil {
		if errors.Is(err, services.ErrSupplyOrderRetryNotAllowed) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "已取消并退款的订单不可重试"})
			return
		}
		kit.Logger.Error("重试供货订单失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重试供货订单失败"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "supply_order",
		Action:   "retry",
		TargetID: order.OrderNo,
		Detail:   "重试供货订单: " + order.OrderNo,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已重新加入处理队列"})
}

// generateSupplyCardCode 生成供货卡密码
func generateSupplyCardCode() (string, error) {
	hexCode, err := generateRandomHex(8)
	if err != nil {
		return "", err
	}
	code := strings.ToUpper(hexCode)
	return fmt.Sprintf("%s-%s-%s-%s", code[0:4], code[4:8], code[8:12], code[12:16]), nil
}
