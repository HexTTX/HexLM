package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const refundAuditModule = "refund"

// refundBlockWords say on the refund page why an order cannot be refunded from there.
var refundBlockWords = map[services.RefundBlock]string{
	services.RefundBlockNotPaidOnline: "这一单没有走在线支付，没法原路退",
	services.RefundBlockNotFulfilled:  "这一单还没有履约，不能从这里退",
	services.RefundBlockRefunded:      "这一单已经退款",
	services.RefundBlockUnderWay:      "这一单已有退款申请在处理",
	services.RefundBlockCaseKind:      "这一类收款差异不能这样处理",
}

type refundStepRequest struct {
	Verdict string `json:"verdict"`
	Confirm string `json:"confirm"`
}

type startRefundRequest struct {
	PurchaseID string `json:"purchase_id"`
	PayCaseID  string `json:"pay_case_id"`
	Reason     string `json:"reason"`
	Confirm    string `json:"confirm"`
}

type recordRefundRequest struct {
	PayCaseID string `json:"pay_case_id"`
	Confirm   string `json:"confirm"`
}

// GetRefunds lists the owner's refund asks with the segment counts.
func GetRefunds(c *gin.Context) {
	userID, _ := getUserID(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "15"))
	items, total, counts, err := serviceProvider().Refund().List(userID, services.RefundFilter{
		Status: c.Query("status"), Query: c.Query("q"), AppID: c.Query("line"), Page: page, PageSize: pageSize,
	})
	if !respondRefundError(c, userID, "读取", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "counts": counts})
}

// GetRefundOrders finds the owner's orders by their order number for the start dialog.
func GetRefundOrders(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().Refund().Orders(userID, c.Query("order"))
	if !respondRefundError(c, userID, "查找订单", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetRefund reads one of the owner's refund asks.
func GetRefund(c *gin.Context) {
	userID, _ := getUserID(c)
	view, err := serviceProvider().Refund().View(userID, c.Param("id"))
	if !respondRefundError(c, userID, "读取", err) {
		return
	}
	c.JSON(http.StatusOK, view)
}

// StartRefund refunds an order on the owner's own initiative, or the order behind a payment case.
func StartRefund(c *gin.Context) {
	userID, _ := getUserID(c)
	var req startRefundRequest
	if err := bindStrictJSON(c, &req); err != nil || (req.PurchaseID == "") == (req.PayCaseID == "") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选一笔订单"})
		return
	}
	input, now := services.RefundOwnerInput{OwnerID: userID, Confirm: req.Confirm}, time.Now()
	refunds := serviceProvider().Refund()
	var ask *models.RefundAsk
	var err error
	if req.PurchaseID != "" {
		ask, err = refunds.Start(req.PurchaseID, req.Reason, input, now)
	} else {
		ask, err = refunds.StartFromPayCase(req.PayCaseID, req.Reason, input, now)
	}
	finishRefundStep(c, userID, "start", "发起退款", ask, err)
}

// RecordRefund books a refund the owner already made at the channel, from a payment case.
func RecordRefund(c *gin.Context) {
	userID, _ := getUserID(c)
	var req recordRefundRequest
	if err := bindStrictJSON(c, &req); err != nil || req.PayCaseID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选一条收款差异"})
		return
	}
	ask, err := serviceProvider().Refund().RecordFromPayCase(req.PayCaseID, services.RefundOwnerInput{OwnerID: userID, Confirm: req.Confirm}, time.Now())
	finishRefundStep(c, userID, "record", "补记已退", ask, err)
}

// ApproveRefund accepts a pending ask and sends the refund to the channel.
func ApproveRefund(c *gin.Context) {
	runRefundStep(c, "approve", "批准退款", serviceProvider().Refund().Approve)
}

// RejectRefund turns a pending ask down with an answer.
func RejectRefund(c *gin.Context) {
	runRefundStep(c, "reject", "驳回退款", serviceProvider().Refund().Reject)
}

// RetryRefund sends a failed refund to the channel again.
func RetryRefund(c *gin.Context) {
	runRefundStep(c, "retry", "重新提交退款", serviceProvider().Refund().Retry)
}

// MarkRefundRefunded records a failed refund as paid back outside HexLM.
func MarkRefundRefunded(c *gin.Context) {
	runRefundStep(c, "mark_refunded", "标记已退", serviceProvider().Refund().MarkRefunded)
}

// DeclineRefund ends a failed refund without paying back.
func DeclineRefund(c *gin.Context) {
	runRefundStep(c, "decline", "决定不退", serviceProvider().Refund().Decline)
}

type refundStep func(askID string, input services.RefundOwnerInput, now time.Time) (*models.RefundAsk, error)

func runRefundStep(c *gin.Context, action, words string, step refundStep) {
	userID, _ := getUserID(c)
	var req refundStepRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求不完整，请刷新后再试"})
		return
	}
	ask, err := step(c.Param("id"), services.RefundOwnerInput{OwnerID: userID, Verdict: req.Verdict, Confirm: req.Confirm}, time.Now())
	finishRefundStep(c, userID, action, words, ask, err)
}

// finishRefundStep answers a step with the ask as the refund page shows it and records the step.
// Channel trouble is not an error here: it shows on the ask as a failed refund.
func finishRefundStep(c *gin.Context, userID, action, words string, ask *models.RefundAsk, err error) {
	if !respondRefundError(c, userID, words, err) {
		return
	}
	view, err := serviceProvider().Refund().View(userID, ask.AskID)
	if !respondRefundError(c, userID, words, err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: refundAuditModule, Action: action, TargetID: view.AskID,
		Detail: words + ": 订单 " + view.OrderCode})
	c.JSON(http.StatusOK, view)
}

func respondRefundError(c *gin.Context, userID, action string, err error) bool {
	var blocked *services.RefundBlockedError
	switch {
	case err == nil:
		return true
	case errors.As(err, &blocked):
		words := refundBlockWords[blocked.Block]
		if words == "" {
			words = "这一单不能退款"
		}
		c.JSON(http.StatusConflict, gin.H{"error": words, "block": blocked.Block})
	case errors.Is(err, services.ErrRefundFilterInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件不对"})
	case errors.Is(err, services.ErrRefundTextInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "请写下理由或答复，最多 200 字"})
	case errors.Is(err, services.ErrRefundConfirmMismatch):
		c.JSON(http.StatusBadRequest, gin.H{"error": "订单号不对，请照着输入这一单的订单号"})
	case errors.Is(err, services.ErrRefundAskNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "退款申请不存在"})
	case errors.Is(err, services.ErrPurchaseNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "订单不存在"})
	case errors.Is(err, services.ErrPayCaseNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "收款差异不存在"})
	case errors.Is(err, services.ErrPayCaseResolved):
		c.JSON(http.StatusConflict, gin.H{"error": "这一条收款差异已经结案"})
	case errors.Is(err, services.ErrRefundAskStateConflict), errors.Is(err, services.ErrPurchaseStateConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "这一条已经处理过"})
	default:
		kit.Logger.Error(action+"失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	}
	return false
}
