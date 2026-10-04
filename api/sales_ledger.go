package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const salesLedgerAuditModule = "sales_ledger"

func ledgerFilterFrom(c *gin.Context) services.LedgerFilter {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "15"))
	return services.LedgerFilter{
		From: c.Query("from"), To: c.Query("to"), Kind: c.Query("kind"), Source: c.Query("source"), Merchant: c.Query("merchant"),
		AppID: c.Query("line"), Query: c.Query("q"), Page: page, PageSize: pageSize,
	}
}

// GetSalesLedger lists one page of the owner's sales ledger with the summary of its range.
func GetSalesLedger(c *gin.Context) {
	userID, _ := getUserID(c)
	page, err := serviceProvider().SalesLedger().List(userID, ledgerFilterFrom(c), time.Now())
	if !respondLedgerError(c, userID, "读取销售流水", err) {
		return
	}
	c.JSON(http.StatusOK, page)
}

// GetRevenueBreak breaks the owner's money of a range down by item for the business board, on
// one line or all of them.
func GetRevenueBreak(c *gin.Context) {
	userID, _ := getUserID(c)
	result, err := serviceProvider().SalesLedger().Revenue(userID, c.Query("line"), c.Query("from"), c.Query("to"), time.Now())
	if !respondLedgerError(c, userID, "读取营收构成", err) {
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetSalesLedgerMerchants lists the owner's merchant configs for the ledger's channel filter.
func GetSalesLedgerMerchants(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().SalesLedger().Merchants(userID)
	if !respondLedgerError(c, userID, "读取收款配置", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// ExportSalesLedger hands out the ledger of the current filter as CSV. Every export is audited.
func ExportSalesLedger(c *gin.Context) {
	userID, _ := getUserID(c)
	export, err := serviceProvider().SalesLedger().Export(userID, ledgerFilterFrom(c), time.Now())
	if !respondLedgerError(c, userID, "导出销售流水", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: salesLedgerAuditModule, Action: "export",
		Detail: fmt.Sprintf("导出销售流水: %s 至 %s，共 %d 条", export.From, export.To, export.Rows)})
	name := fmt.Sprintf("销售流水-%s-%s.csv", export.From, export.To)
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="sales-ledger-%s-%s.csv"; filename*=UTF-8''%s`,
		export.From, export.To, url.PathEscape(name)))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", export.Data)
}

func respondLedgerError(c *gin.Context, userID, action string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, services.ErrLedgerFilterInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件不对"})
	case errors.Is(err, services.ErrLedgerRangeInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "日期不对：截止不能早于起始，最长 366 天"})
	case errors.Is(err, services.ErrLedgerTooLarge):
		c.JSON(http.StatusBadRequest, gin.H{"error": "超过一万行，请缩小范围"})
	default:
		kit.Logger.Error(action+"失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	}
	return false
}
