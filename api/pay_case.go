package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const payCaseAuditModule = "pay_case"

var payCaseKindLabels = map[string]string{
	"LocalMissing": "本地缺单", "RemoteMissing": "平台缺单", "ClosedButPaid": "已关已付",
	"AmountMismatch": "金额不符", "RefundMissing": "退款缺记", "FulfillStuck": "履约受阻",
}

type resolvePayCaseRequest struct {
	Resolution *string `json:"resolution"`
}

// GetPayCases lists the owner's payment cases, filtered by status, kind and a search.
func GetPayCases(c *gin.Context) {
	userID, _ := getUserID(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "15"))
	items, total, err := serviceProvider().PayCase().List(userID, services.PayCaseFilter{
		Status: c.Query("status"), Kind: c.Query("kind"), Query: c.Query("q"), Page: page, PageSize: pageSize,
	})
	if !respondPayCaseError(c, userID, "读取", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "max_resolution_chars": services.PayCaseResolutionMaxRunes})
}

// ResolvePayCase writes the owner's conclusion on a case and closes it.
func ResolvePayCase(c *gin.Context) {
	userID, _ := getUserID(c)
	var req resolvePayCaseRequest
	if err := bindStrictJSON(c, &req); err != nil || req.Resolution == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请写下结论"})
		return
	}
	view, err := serviceProvider().PayCase().Resolve(userID, c.Param("id"), *req.Resolution, time.Now())
	if !respondPayCaseError(c, userID, "结案", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: payCaseAuditModule, Action: "resolve", TargetID: view.PayCaseID,
		Detail: "结案收款差异: " + payCaseKindLabels[view.Kind] + " " + view.OutTradeNo})
	c.JSON(http.StatusOK, view)
}

// GetReconProgress reports how far reconciliation got for each of the owner's merchant configs.
func GetReconProgress(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().PayCase().ReconProgress(userID, time.Now())
	if !respondPayCaseError(c, userID, "读取对账进度", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func respondPayCaseError(c *gin.Context, userID, action string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, services.ErrPayCaseInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件不对，或结论为空、超过 200 字"})
	case errors.Is(err, services.ErrPayCaseNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "收款差异不存在"})
	case errors.Is(err, services.ErrPayCaseResolved):
		c.JSON(http.StatusConflict, gin.H{"error": "这一条已经结案"})
	default:
		kit.Logger.Error(action+"收款差异失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	}
	return false
}
