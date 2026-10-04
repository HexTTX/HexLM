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

const commissionAuditModule = "commission"

// commissionErrorAnswers say on the commission pages why a step did not go through.
var commissionErrorAnswers = []struct {
	err    error
	status int
	words  string
}{
	{services.ErrCommissionFilterInvalid, http.StatusBadRequest, "筛选条件不对"},
	{services.ErrPayoutRefInvalid, http.StatusBadRequest, "打款流水号必填，最多 64 位"},
	{services.ErrPayoutNotDue, http.StatusNotFound, "这个游商眼下没有待打款的佣金"},
	{services.ErrPayoutChanged, http.StatusConflict, "这一笔变了，已刷新"},
}

type markPayoutRequest struct {
	AgentID     string `json:"agent_id"`
	PayoutRef   string `json:"payout_ref"`
	Count       int64  `json:"count"`
	AmountMinor int64  `json:"amount_minor"`
}

func respondCommissionError(c *gin.Context, action string, err error) bool {
	if err == nil {
		return true
	}
	for _, answer := range commissionErrorAnswers {
		if errors.Is(err, answer.err) {
			c.JSON(answer.status, gin.H{"error": answer.words})
			return false
		}
	}
	kit.Logger.Error(action+"失败", zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	return false
}

func commissionPageParams(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "15"))
	return page, size
}

// GetCommissionQueue reads this month's payout: per agent what is due.
func GetCommissionQueue(c *gin.Context) {
	userID, _ := getUserID(c)
	queue, err := serviceProvider().Commissions().Queue(userID, time.Now())
	if !respondCommissionError(c, "读取打款队列", err) {
		return
	}
	c.JSON(http.StatusOK, queue)
}

// GetCommissionSummary totals the commissions still locked and the payouts marked this month, for
// the business board.
func GetCommissionSummary(c *gin.Context) {
	userID, _ := getUserID(c)
	summary, err := serviceProvider().Commissions().OwnerSummary(userID, time.Now())
	if !respondCommissionError(c, "读取打款汇总", err) {
		return
	}
	c.JSON(http.StatusOK, summary)
}

// MarkCommissionPayout marks an agent's payout of this month paid with the reference of the
// offline transfer. Every mark is audited.
func MarkCommissionPayout(c *gin.Context) {
	userID, _ := getUserID(c)
	var req markPayoutRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求不完整，请刷新后再试"})
		return
	}
	marked, err := serviceProvider().Commissions().MarkPayout(services.PayoutMarkInput{
		OwnerID: userID, UserID: userID, AgentID: strings.TrimSpace(req.AgentID), PayoutRef: req.PayoutRef,
		Count: req.Count, AmountMinor: req.AmountMinor,
	}, time.Now())
	if !respondCommissionError(c, "标已打款", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: commissionAuditModule, Action: "payout", TargetID: marked.AgentID,
		Detail: fmt.Sprintf("标已打款: 游商 %s，%d 笔，¥%d.%02d，流水号 %s", marked.AgentName, marked.Count,
			marked.AmountMinor/100, marked.AmountMinor%100, marked.PayoutRef)})
	c.JSON(http.StatusOK, marked)
}

// GetCommissions lists one page of the owner's commissions.
func GetCommissions(c *gin.Context) {
	userID, _ := getUserID(c)
	page, size := commissionPageParams(c)
	items, total, err := serviceProvider().Commissions().List(userID, services.CommissionFilter{
		Status: c.Query("status"), AgentID: c.Query("agent"), AppID: c.Query("line"), Query: c.Query("q"), Page: page, PageSize: size,
	}, time.Now())
	if !respondCommissionError(c, "读取佣金明细", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// GetCommissionPayouts lists one page of the owner's payout marks.
func GetCommissionPayouts(c *gin.Context) {
	userID, _ := getUserID(c)
	page, size := commissionPageParams(c)
	items, total, err := serviceProvider().Commissions().Payouts(userID, services.PayoutFilter{Query: c.Query("q"), Page: page, PageSize: size})
	if !respondCommissionError(c, "读取打款记录", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// GetAgentCommissions lists one page of the agent's own commissions with his totals.
func GetAgentCommissions(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	page, size := commissionPageParams(c)
	commissions, now := serviceProvider().Commissions(), time.Now()
	items, total, err := commissions.AgentList(agent.AgentID, services.CommissionFilter{
		Status: c.Query("status"), Query: c.Query("q"), Page: page, PageSize: size,
	}, now)
	if !respondCommissionError(c, "读取佣金明细", err) {
		return
	}
	summary, err := commissions.AgentSummary(agent.AgentID, now)
	if !respondCommissionError(c, "读取佣金明细", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "summary": summary})
}

// GetAgentCommissionPayouts lists one page of the agent's own payouts.
func GetAgentCommissionPayouts(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	page, size := commissionPageParams(c)
	items, total, err := serviceProvider().Commissions().AgentPayouts(agent.AgentID, page, size)
	if !respondCommissionError(c, "读取打款记录", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// GetAgentSalesLedger lists one page of the agent's own sales ledger on one of his lines, or all.
func GetAgentSalesLedger(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	appIDs, ok := agentLineIDs(c, agent, c.Query("app_id"), "读取销售流水失败，请稍后再试")
	if !ok {
		return
	}
	filter := ledgerFilterFrom(c)
	page, err := serviceProvider().SalesLedger().AgentList(agent.AgentID, appIDs, filter, time.Now())
	if !respondLedgerError(c, agent.AgentID, "读取销售流水", err) {
		return
	}
	c.JSON(http.StatusOK, page)
}

// GetAgentRevenueBreak breaks the agent's own share down by item on his lines, or on the one he
// asks for: his shop and in-app orders and the wholesale orders he bought.
func GetAgentRevenueBreak(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}
	appIDs, ok := agentLineIDs(c, agent, c.Query("app_id"), "读取营收构成失败，请稍后再试")
	if !ok {
		return
	}
	result, err := serviceProvider().SalesLedger().AgentRevenue(agent.AgentID, appIDs, c.Query("from"), c.Query("to"), time.Now())
	if !respondLedgerError(c, agent.AgentID, "读取营收构成", err) {
		return
	}
	c.JSON(http.StatusOK, result)
}
