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

// wholesaleErrorAnswers say on the wholesale pages why a step did not go through.
var wholesaleErrorAnswers = []struct {
	err    error
	status int
	words  string
}{
	{services.ErrOrderFilterInvalid, http.StatusBadRequest, "筛选条件不对"},
	{services.ErrOrderLineNotFound, http.StatusNotFound, "软件线不存在"},
	{services.ErrWholesaleBuyerInvalid, http.StatusBadRequest, "请选正常状态、设了批发折扣的批发型游商"},
	{services.ErrWholesaleLineNotAuthorized, http.StatusBadRequest, "这条线还没授权给他，先在游商管理里给他授权"},
	{services.ErrWholesaleItemInvalid, http.StatusBadRequest, "这一项没勾批发或铸不成卡，请刷新后再选"},
	{services.ErrWholesalePacksInvalid, http.StatusBadRequest, "份数至少 1"},
	{services.ErrWholesaleBelowMinimum, http.StatusBadRequest, "张数不到他的起订量"},
	{services.ErrWholesaleAboveMaximum, http.StatusBadRequest, "一张批发单最多 1000 张"},
	{services.ErrOrderNoteInvalid, http.StatusBadRequest, "备注最多 150 字"},
	{services.ErrWholesaleNotFulfilled, http.StatusConflict, "这张单还没登记收款，还没有卡"},
	{services.ErrPurchaseNotFound, http.StatusNotFound, "批发单不存在"},
}

type createWholesaleRequest struct {
	AgentID  string `json:"agent_id"`
	AppID    string `json:"app_id"`
	ItemType string `json:"item_type"`
	ItemCode string `json:"item_code"`
	Edition  string `json:"edition"`
	Packs    int64  `json:"packs"`
	Note     string `json:"note"`
}

func respondWholesaleError(c *gin.Context, action string, err error) bool {
	if err == nil {
		return true
	}
	for _, answer := range wholesaleErrorAnswers {
		if errors.Is(err, answer.err) {
			c.JSON(answer.status, gin.H{"error": answer.words})
			return false
		}
	}
	kit.Logger.Error(action+"失败", zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	return false
}

func wholesalePage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "15"))
	return page, size
}

// GetWholesaleOrders lists the owner's wholesale orders across lines.
func GetWholesaleOrders(c *gin.Context) {
	userID, _ := getUserID(c)
	page, size := wholesalePage(c)
	items, total, err := serviceProvider().Wholesale().List(userID, services.WholesaleFilter{
		Status: c.Query("status"), AppID: c.Query("line"), Query: c.Query("q"), Page: page, PageSize: size,
	}, time.Now())
	if !respondWholesaleError(c, "读取批发单", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// GetWholesaleBuyers lists the wholesalers an order can be opened for.
func GetWholesaleBuyers(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().Wholesale().Buyers(userID)
	if !respondWholesaleError(c, "读取批发型游商", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetWholesaleItems lists what an order for one wholesaler can sell on one line.
func GetWholesaleItems(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().Wholesale().Items(userID, c.Query("agent_id"), c.Query("app_id"))
	if !respondWholesaleError(c, "读取批发价目", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// CreateWholesaleOrder opens a wholesale order that waits for its offline payment.
func CreateWholesaleOrder(c *gin.Context) {
	userID, _ := getUserID(c)
	var req createWholesaleRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求不完整，请刷新后再试"})
		return
	}
	wholesale, now := serviceProvider().Wholesale(), time.Now()
	purchase, err := wholesale.Create(services.WholesaleCreateInput{
		OwnerID: userID, AgentID: strings.TrimSpace(req.AgentID), AppID: strings.TrimSpace(req.AppID), ItemType: req.ItemType,
		ItemCode: req.ItemCode, Edition: req.Edition, Packs: req.Packs, Note: req.Note,
	}, now)
	if !respondWholesaleError(c, "开批发单", err) {
		return
	}
	order, err := wholesale.View(userID, purchase.PurchaseID, now)
	if !respondWholesaleError(c, "开批发单", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: orderAuditModule, Action: "create", AppID: order.AppID, TargetID: order.PurchaseID,
		Detail: fmt.Sprintf("开批发单: 订单 %s，游商 %s，%s × %d 张，¥%d.%02d", order.OrderCode, order.BuyerAgentName, order.ItemWords,
			order.Cards, order.AmountMinor/100, order.AmountMinor%100)})
	c.JSON(http.StatusCreated, order)
}

// GetWholesaleFetches lists the times the owner's agents fetched card numbers.
func GetWholesaleFetches(c *gin.Context) {
	userID, _ := getUserID(c)
	page, size := wholesalePage(c)
	items, total, err := serviceProvider().Wholesale().Fetches(userID, services.WholesaleFilter{
		AppID: c.Query("line"), Query: c.Query("q"), Page: page, PageSize: size,
	})
	if !respondWholesaleError(c, "读取取卡记录", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// GetAgentWholesaleOrders lists the agent's own wholesale orders on one of his lines, or on all.
func GetAgentWholesaleOrders(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	appIDs, ok := agentLineIDs(c, agent, c.Query("app_id"), "读取批发单失败，请稍后再试")
	if !ok {
		return
	}
	page, size := wholesalePage(c)
	items, total, err := serviceProvider().Wholesale().AgentOrders(agent.AgentID, appIDs, page, size, time.Now())
	if !respondWholesaleError(c, "读取批发单", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// FetchAgentWholesaleCodes gives the agent the numbers of the cards of his paid wholesale order that
// can still be redeemed; each fetch that gives any is recorded.
func FetchAgentWholesaleCodes(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	appIDs, ok := agentLineIDs(c, agent, "", "读取批发单失败，请稍后再试")
	if !ok {
		return
	}
	codes, err := serviceProvider().Wholesale().FetchCodes(agent, appIDs, c.Param("id"), c.ClientIP(), time.Now())
	if !respondWholesaleError(c, "取卡号", err) {
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"codes": codes})
}

// GetAgentWholesalePrices lists the agent's wholesale terms and what he can buy on one of his lines.
func GetAgentWholesalePrices(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	appID := strings.TrimSpace(c.Query("app_id"))
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请先选软件线"})
		return
	}
	if _, ok := agentLineIDs(c, agent, appID, "读取批发价目失败，请稍后再试"); !ok {
		return
	}
	list, err := serviceProvider().Wholesale().AgentPrices(agent, appID)
	if !respondWholesaleError(c, "读取批发价目", err) {
		return
	}
	c.JSON(http.StatusOK, list)
}
