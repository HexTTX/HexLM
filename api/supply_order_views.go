package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	supplyOrderLoadError     = "供货订单暂时不可用，请稍后再试"
	supplyOrderNotMinted     = "这张供货单还没有铸卡"
	supplyOrderCodesError    = "取卡号失败，请稍后再试"
	supplyOrderCodesAudit    = "supply_order"
	supplyOrderProcessedNote = "已铸 %d 张，游商在供货订单里取卡号"
)

// SupplyOrderView is a supply order with the batch its cards form and those cards counted by
// state. Card numbers are never part of it: the agent fetches the redeemable ones on request.
type SupplyOrderView struct {
	models.SupplyOrder
	BatchID *string                   `json:"batch_id"`
	Counts  *services.CardBatchCounts `json:"counts"`
}

// supplyOrderViews pairs each order with its batch; an order that was never processed has none.
func supplyOrderViews(orders []models.SupplyOrder, batches map[string]services.SupplyOrderBatch) []SupplyOrderView {
	views := make([]SupplyOrderView, len(orders))
	for i, order := range orders {
		views[i] = SupplyOrderView{SupplyOrder: order}
		if batch, ok := batches[order.OrderNo]; ok {
			batchID, counts := batch.BatchID, batch.Counts
			views[i].BatchID, views[i].Counts = &batchID, &counts
		}
	}
	return views
}

// GetAgentSupplyOrder returns one of the agent's supply orders with its batch and card counts.
func GetAgentSupplyOrder(c *gin.Context) {
	agent, order, ok := agentSupplyOrder(c)
	if !ok {
		return
	}
	service := serviceProvider().AgentPortalOrder().WithContext(c.Request.Context())
	batches, err := service.Batches([]models.SupplyOrder{*order}, time.Now())
	if err != nil {
		kit.Logger.Error("load supply order batch failed", zap.String("agent_id", agent.AgentID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": supplyOrderLoadError})
		return
	}
	c.JSON(http.StatusOK, supplyOrderViews([]models.SupplyOrder{*order}, batches)[0])
}

// agentSupplyOrder resolves the supply order in the path among the agent's own orders on his
// lines; anyone else's order gets the same 404 as a missing one.
func agentSupplyOrder(c *gin.Context) (*models.Agent, *models.SupplyOrder, bool) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return nil, nil, false
	}
	appIDs, _, err := getAgentAuthorizedAppIDs(agent, "")
	var order *models.SupplyOrder
	if err == nil {
		order, err = serviceProvider().AgentPortalOrder().WithContext(c.Request.Context()).
			GetSupplyOrder(agent.UserID, agent.AgentID, appIDs, strings.TrimSpace(c.Param("id")))
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": supplyOrderNotFoundError})
		return nil, nil, false
	}
	if err != nil {
		kit.Logger.Error("load agent supply order failed", zap.String("agent_id", agent.AgentID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": supplyOrderLoadError})
		return nil, nil, false
	}
	return agent, order, true
}

// FetchAgentSupplyOrderCodes hands the agent the numbers of his wholesale cards that can still be
// redeemed. He may fetch again while cards stay unredeemed; each fetch that returns numbers is
// recorded for the owner's 提卡审计 page and in the operation log, never with the numbers.
func FetchAgentSupplyOrderCodes(c *gin.Context) {
	agent, order, ok := agentSupplyOrder(c)
	if !ok {
		return
	}
	result, err := serviceProvider().AgentPortalOrder().WithContext(c.Request.Context()).FetchCodes(order, services.CardFetchInput{
		AgentID: agent.AgentID, AgentName: agent.Name, IP: c.ClientIP(), Now: time.Now(),
	})
	if errors.Is(err, services.ErrSupplyOrderNotMinted) {
		c.JSON(http.StatusConflict, gin.H{"error": supplyOrderNotMinted})
		return
	}
	if err != nil {
		kit.Logger.Error("fetch supply order codes failed", zap.String("agent_id", agent.AgentID), zap.String("order_no", order.OrderNo), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": supplyOrderCodesError})
		return
	}
	if len(result.Codes) > 0 {
		recordSuccessfulAdminOperation(c, adminOperationAuditInput{
			AppID: order.AppID, Module: supplyOrderCodesAudit, Action: "fetch_codes", TargetID: order.OrderNo,
			Detail: fmt.Sprintf("取卡号 %d 张：供货单 %s", len(result.Codes), order.OrderNo),
		})
	}
	writeShopSensitiveResponseHeaders(c)
	c.JSON(http.StatusOK, gin.H{"batch_id": result.BatchID, "codes": result.Codes, "count": len(result.Codes)})
}
