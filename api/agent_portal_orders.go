/******************************************************************************
 *  File: api/agent_portal_orders.go
 *  Description: HTTP API handlers for agent, providing AgentCreateSupplyOrderRequest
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

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// agentPortalAuthAppLoadError 是代理授权应用加载失败的统一日志文案。
const (
	agentPortalAuthAppLoadError      = "获取代理授权应用失败"
	agentPortalSupplyOrdersLoadError = "加载供货订单失败，请稍后再试"
)

type AgentCreateSupplyOrderRequest struct {
	AppID     string `json:"app_id" binding:"required"`
	ProductID string `json:"product_id" binding:"required"`
	Quantity  int    `json:"quantity" binding:"required,min=1"`
	Remark    string `json:"remark"`
}

func GetAgentProducts(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))
	keyword := strings.TrimSpace(c.Query("keyword"))

	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择应用"})
		return
	}

	if _, ok, authErr := getAuthorizedAgentApp(agent, appID); authErr != nil {
		kit.Logger.Error(agentPortalAuthAppLoadError, zap.String("agent_id", agent.AgentID), zap.Error(authErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载商品列表失败，请稍后再试"})
		return
	} else if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppMessage})
		return
	}

	products, err := serviceProvider().AgentPortalOrder().ListProducts(agent, appID, keyword)
	if err != nil {
		kit.Logger.Error("获取代理商品列表失败",
			zap.String("agent_id", agent.AgentID),
			zap.String("app_id", appID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载商品列表失败，请稍后再试"})
		return
	}

	c.JSON(http.StatusOK, ProductListResponse{Total: int64(len(products)), Items: products})
}

// GetAgentProductStats 获取代理商品统计
func GetAgentProductStats(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))

	if appID == "" {
		c.JSON(http.StatusOK, gin.H{
			"total":        0,
			"active":       0,
			"inactive":     0,
			"soldout":      0,
			"totalSold":    0,
			"totalRevenue": 0,
		})
		return
	}

	app, ok, authErr := serviceProvider().AgentPortal().GetAuthorizedAppWithError(agent, appID)
	if authErr != nil {
		kit.Logger.Error(agentPortalAuthAppLoadError,
			zap.String("agent_id", agent.AgentID),
			zap.Error(authErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询商品统计失败"})
		return
	}
	if !ok || app == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppMessage})
		return
	}

	stats, err := serviceProvider().AgentPortalOrder().GetProductStats(agent, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询商品统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":        stats.Total,
		"active":       stats.Active,
		"inactive":     stats.Inactive,
		"soldout":      stats.Soldout,
		"totalSold":    stats.TotalSold,    // 只算这个游商自己已完成的供货单
		"totalRevenue": stats.TotalRevenue, // 同上，别的游商的量不算
	})
}

func GetAgentSupplyOrders(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))
	status := strings.TrimSpace(c.Query("status"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	allowedAppIDs, authorized, err := getAgentAuthorizedAppIDs(agent, appID)
	if err != nil {
		kit.Logger.Error(agentPortalAuthAppLoadError,
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalSupplyOrdersLoadError})
		return
	}

	if !authorized {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppMessage})
		return
	}

	if len(allowedAppIDs) == 0 {
		c.JSON(http.StatusOK, SupplyOrderListResponse{Total: 0, Items: []SupplyOrderView{}})
		return
	}

	result, err := serviceProvider().AgentPortalOrder().ListSupplyOrders(agent.UserID, agent.AgentID, allowedAppIDs, services.AgentPortalSupplyOrderFilters{
		Status:  status,
		Keyword: keyword,
	}, page, pageSize)
	var batches map[string]services.SupplyOrderBatch
	if err == nil {
		batches, err = serviceProvider().AgentPortalOrder().Batches(result.Items, time.Now())
	}
	if err != nil {
		kit.Logger.Error("获取代理供货订单失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalSupplyOrdersLoadError})
		return
	}

	c.JSON(http.StatusOK, SupplyOrderListResponse{Total: result.Total, Items: supplyOrderViews(result.Items, batches)})
}

func GetAgentSupplyOrderStats(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))

	allowedAppIDs, authorized, err := getAgentAuthorizedAppIDs(agent, appID)
	if err != nil {
		kit.Logger.Error(agentPortalAuthAppLoadError,
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载供货统计失败，请稍后再试"})
		return
	}

	if !authorized {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppMessage})
		return
	}

	if len(allowedAppIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"total":        0,
			"pending":      0,
			"processing":   0,
			"completed":    0,
			"failed":       0,
			"total_amount": 0,
		})
		return
	}

	stats, err := serviceProvider().AgentPortalOrder().GetSupplyOrderStats(agent.UserID, agent.AgentID, allowedAppIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询供货订单统计失败"})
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

func respondAgentSupplyOrderError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrSupplyOrderQuantityExceeded):
		c.JSON(http.StatusBadRequest, gin.H{"error": "供货数量必须在 1 到 1000 之间"})
	case errors.Is(err, services.ErrAgentPortalOrderProductUnavailable):
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品不存在或不可下单"})
	case errors.Is(err, services.ErrAgentPortalOrderInvalidDiscount):
		c.JSON(http.StatusBadRequest, gin.H{"error": "折扣率配置异常，请联系管理员"})
	case errors.Is(err, services.ErrAgentPortalOrderInsufficientFunds):
		c.JSON(http.StatusBadRequest, gin.H{"error": "余额不足，请先联系管理员充值"})
	case errors.Is(err, services.ErrAgentPortalOrderConcurrentBalanceChange):
		c.JSON(http.StatusBadRequest, gin.H{"error": "余额不足，请刷新后重试"})
	case isProductCardContractError(err):
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品的制卡配置无效，请联系管理员"})
	case services.IsDuplicateSupplyOrderNoError(err):
		c.JSON(http.StatusConflict, gin.H{"error": "订单号冲突，请重试"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建供货订单失败，请稍后再试"})
	}
}

func CreateAgentSupplyOrder(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	var req AgentCreateSupplyOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查输入的参数是否正确"})
		return
	}

	if err := services.ValidateSupplyOrderQuantity(req.Quantity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "供货数量必须在 1 到 1000 之间"})
		return
	}

	if _, ok, authErr := getAuthorizedAgentApp(agent, req.AppID); authErr != nil {
		kit.Logger.Error(agentPortalAuthAppLoadError, zap.String("agent_id", agent.AgentID), zap.Error(authErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalVerifyAppErrorMessage})
		return
	} else if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppOperationMessage})
		return
	}

	order, err := serviceProvider().AgentPortalOrder().CreateSupplyOrder(agent, services.AgentPortalCreateSupplyOrderRequest{
		AppID:     req.AppID,
		ProductID: req.ProductID,
		Quantity:  req.Quantity,
		Remark:    req.Remark,
	})
	if err != nil {
		respondAgentSupplyOrderError(c, err)
		return
	}

	kit.Logger.Info("代理创建供货订单成功",
		zap.String("agent_id", agent.AgentID),
		zap.String("app_id", req.AppID),
		zap.String("order_no", order.OrderNo),
		zap.String("product_id", order.ProductID),
		zap.Int("quantity", req.Quantity))
	// 记进会长的操作日志，操作人是这个游商
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    order.AppID,
		Module:   "supply_order",
		Action:   "create",
		TargetID: order.OrderNo,
		Detail:   fmt.Sprintf("创建供货订单: %s，%d 张", order.OrderNo, order.Quantity),
	})

	c.JSON(http.StatusOK, order)
}
