/******************************************************************************
 *  File: api/supply_order.go
 *  Description: HTTP API handlers for order, providing SupplyOrderListResponse and related types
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

const (
	supplyOrderQuantityValidationError = "供货数量必须在 1 到 1000 之间"
	supplyOrderSnapshotInvalidError    = "订单权益快照无效，请先修复或取消订单"
	supplyOrderNotFoundError           = "订单不存在"
	supplyOrderProcessingError         = "订单状态不允许处理"
	supplyOrderSnapshotReviewError     = "订单快照待核对，请先修复或取消订单"
	supplyOrderCannotCancelError       = "只能取消待处理或快照待核对的失败订单"
	supplyOrderCannotDeleteError       = "只能删除待处理或失败的订单"
)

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
		c.JSON(http.StatusNotFound, gin.H{"error": supplyOrderNotFoundError})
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
func validateCreateSupplyOrderRequest(req CreateSupplyOrderRequest) string {
	if err := services.ValidateSupplyOrderQuantity(req.Quantity); err != nil {
		return supplyOrderQuantityValidationError
	}
	if strings.TrimSpace(req.ProductID) == "" {
		return "请选择商品"
	}
	return ""
}

func respondCreateSupplyOrderError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, services.ErrSupplyOrderQuantityExceeded):
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderQuantityValidationError})
	case errors.Is(err, services.ErrSupplyOrderInsufficientFunds):
		c.JSON(http.StatusBadRequest, gin.H{"error": "代理商余额不足"})
	case errors.Is(err, services.ErrSupplyOrderProductUnavailable):
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品不存在或已下架"})
	case errors.Is(err, services.ErrSupplyOrderAgentAppUnauthorized):
		c.JSON(http.StatusForbidden, gin.H{"error": "代理商无权操作此应用"})
	case isProductCardContractError(err):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case services.IsDuplicateSupplyOrderNoError(err):
		c.JSON(http.StatusConflict, gin.H{"error": "订单号冲突，请重试"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
	}
	return true
}

func respondSupplyOrderProductResolutionError(c *gin.Context, err error) {
	if errors.Is(err, services.ErrSupplyOrderProductUnavailable) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品不存在或已下架"})
		return
	}
	if isProductCardContractError(err) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "商品读取失败"})
}

func CreateSupplyOrder(c *gin.Context) {
	var req CreateSupplyOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}
	if message := validateCreateSupplyOrderRequest(req); message != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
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

	details, err := resolveSupplyOrderProductDetails(supplyOrderService, req, agent)
	if err != nil {
		respondSupplyOrderProductResolutionError(c, err)
		return
	}

	totalPrice := details.unitPrice * float64(req.Quantity)

	// 检查代理商余额是否充足
	if agent.Balance < totalPrice {
		c.JSON(http.StatusBadRequest, gin.H{"error": "代理商余额不足"})
		return
	}

	order, err := supplyOrderService.CreateSupplyOrder(userID, services.AdminCreateSupplyOrderInput{
		AppID:       req.AppID,
		AgentID:     req.AgentID,
		ProductID:   req.ProductID,
		ProductName: details.productName,
		ProductType: details.productType,
		Quantity:    req.Quantity,
		UnitPrice:   details.unitPrice,
		Remark:      req.Remark,
	})
	if err != nil {
		respondCreateSupplyOrderError(c, err)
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

type supplyOrderProductDetails struct {
	productName string
	productType string
	unitPrice   float64
}

func resolveSupplyOrderProductDetails(service *services.AdminSupplyOrderService, req CreateSupplyOrderRequest, agent *models.Agent) (supplyOrderProductDetails, error) {
	details := supplyOrderProductDetails{
		productName: req.ProductName,
		productType: req.ProductType,
		unitPrice:   req.UnitPrice,
	}
	if req.ProductID == "" {
		return details, nil
	}
	product, err := service.FindActiveProductForApp(req.ProductID, req.AppID)
	if err != nil {
		return supplyOrderProductDetails{}, err
	}
	if err := services.ValidateProductCardContract(services.ProductCardContractFromProduct(product)); err != nil {
		return supplyOrderProductDetails{}, err
	}
	if details.productName == "" {
		details.productName = product.Name
	}
	if details.productType == "" {
		details.productType = product.Type
	}
	if details.unitPrice == 0 {
		details.unitPrice = product.Price * agent.DiscountRate / 100
	}
	return details, nil
}

// ProcessSupplyOrder 处理供货订单（生成卡密）
func ProcessSupplyOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()

	order, err := supplyOrderService.GetSupplyOrderByOrderNo(userID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": supplyOrderNotFoundError})
		return
	}

	if !validateProcessSupplyOrder(c, order) {
		return
	}

	cards, err := generateSupplyCardCodes(order.Quantity)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成卡密失败"})
		return
	}

	cards, err = supplyOrderService.ProcessSupplyOrder(order, cards, time.Now())
	if err != nil {
		writeProcessSupplyOrderError(c, err)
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

func validateProcessSupplyOrder(c *gin.Context, order *models.SupplyOrder) bool {
	if order.Status != models.SupplyOrderStatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderProcessingError})
		return false
	}
	if order.SnapshotStatus != models.SupplyOrderSnapshotReady {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderSnapshotReviewError})
		return false
	}
	if err := services.ValidateProductCardContract(services.ProductCardContractFromSupplyOrder(order)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderSnapshotInvalidError})
		return false
	}
	if err := services.ValidateSupplyOrderQuantity(order.Quantity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderQuantityValidationError})
		return false
	}
	return true
}

func generateSupplyCardCodes(quantity int) ([]string, error) {
	cards := make([]string, quantity)
	for index := range cards {
		cardCode, err := generateSupplyCardCode()
		if err != nil {
			return nil, err
		}
		cards[index] = cardCode
	}
	return cards, nil
}

func writeProcessSupplyOrderError(c *gin.Context, err error) {
	if errors.Is(err, services.ErrSupplyOrderQuantityExceeded) {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderQuantityValidationError})
		return
	}
	if errors.Is(err, services.ErrSupplyOrderNotPending) {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderProcessingError})
		return
	}
	if errors.Is(err, services.ErrSupplyOrderSnapshotNotReady) || isProductCardContractError(err) {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderSnapshotInvalidError})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "生成卡密失败"})
}

// CancelSupplyOrder 取消供货订单
func CancelSupplyOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()

	order, err := supplyOrderService.GetSupplyOrderByOrderNo(userID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": supplyOrderNotFoundError})
		return
	}

	if order.Status != models.SupplyOrderStatusPending &&
		(order.Status != models.SupplyOrderStatusFailed || order.SnapshotStatus != models.SupplyOrderSnapshotManualReview) {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderCannotCancelError})
		return
	}

	if err := supplyOrderService.CancelSupplyOrder(order, userID); err != nil {
		if errors.Is(err, services.ErrSupplyOrderNotPending) {
			c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderCannotCancelError})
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

// RepairSupplyOrderSnapshotRequest 修复供货订单快照请求。
type RepairSupplyOrderSnapshotRequest struct {
	ProductID string `json:"product_id" binding:"required"`
}

// RepairSupplyOrderSnapshot 使用同应用有效商品一次性冻结人工核对订单的制卡快照。
func RepairSupplyOrderSnapshot(c *gin.Context) {
	var req RepairSupplyOrderSnapshotRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择用于修复快照的商品"})
		return
	}

	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()
	order, err := supplyOrderService.GetSupplyOrderByOrderNo(userID, c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": supplyOrderNotFoundError})
		return
	}

	repaired, err := supplyOrderService.RepairSupplyOrderSnapshot(order, userID, req.ProductID)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrSupplyOrderProductUnavailable):
			c.JSON(http.StatusBadRequest, gin.H{"error": "商品不存在、已下架或不属于当前应用"})
		case errors.Is(err, services.ErrSupplyOrderSnapshotRepairDenied):
			c.JSON(http.StatusBadRequest, gin.H{"error": "当前订单不允许修复快照"})
		case isProductCardContractError(err):
			c.JSON(http.StatusBadRequest, gin.H{"error": "所选商品的制卡配置无效"})
		default:
			kit.Logger.Error("修复供货订单快照失败", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "修复供货订单快照失败"})
		}
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    repaired.AppID,
		Module:   "supply_order",
		Action:   "repair_snapshot",
		TargetID: repaired.OrderNo,
		Detail:   "修复供货订单快照: " + repaired.OrderNo,
	})
	c.JSON(http.StatusOK, repaired)
}

// DeleteSupplyOrder 删除供货订单
func DeleteSupplyOrder(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)
	supplyOrderService := serviceProvider().AdminSupplyOrder()

	order, err := supplyOrderService.GetSupplyOrderByOrderNo(userID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": supplyOrderNotFoundError})
		return
	}

	// 只能删除待处理或失败的订单
	if order.Status != models.SupplyOrderStatusPending && order.Status != models.SupplyOrderStatusFailed {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderCannotDeleteError})
		return
	}

	if err := supplyOrderService.DeleteSupplyOrder(order); err != nil {
		if errors.Is(err, services.ErrSupplyOrderNotDeletable) {
			c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderCannotDeleteError})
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
		c.JSON(http.StatusNotFound, gin.H{"error": supplyOrderNotFoundError})
		return
	}

	// 只能重试失败的订单
	if order.Status != models.SupplyOrderStatusFailed {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只能重试失败的订单"})
		return
	}
	if order.SnapshotStatus != models.SupplyOrderSnapshotReady {
		c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderSnapshotReviewError})
		return
	}

	// 重置状态为待处理
	if err := supplyOrderService.RetrySupplyOrder(order); err != nil {
		if errors.Is(err, services.ErrSupplyOrderRetryNotAllowed) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "已取消并退款的订单不可重试"})
			return
		}
		if isProductCardContractError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": supplyOrderSnapshotInvalidError})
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
