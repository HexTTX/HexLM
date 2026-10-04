package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestTheOwnerReadsAndExportsTheSalesLedger(t *testing.T) {
	db, store := setupOrderAPITest(t)
	// The order was paid an hour ago; a range ending today keeps it in whatever month the test runs.
	now := time.Now()
	span := "?from=" + biztime.ToBizDateStr(now.AddDate(0, 0, -2)) + "&to=" + biztime.ToBizDateStr(now)

	recorder := callRefundHandler(t, GetSalesLedger, http.MethodGet, "/api/v1/ledger/sales"+span, merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var page services.LedgerPage
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &page))
	require.EqualValues(t, 1, page.Total)
	require.Equal(t, store.PurchaseID, page.Items[0].PurchaseID)
	require.Equal(t, services.LedgerKindReceipt, page.Items[0].Kind)
	require.EqualValues(t, 2990, page.Summary.ReceiptMinor)
	require.EqualValues(t, 2990, page.Summary.NetMinor)

	recorder = callRefundHandler(t, GetSalesLedger, http.MethodGet, "/api/v1/ledger/sales?kind=nope", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	recorder = callRefundHandler(t, GetSalesLedger, http.MethodGet, "/api/v1/ledger/sales?from=2026-10-31&to=2026-10-01", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "最长 366 天")
	recorder = callRefundHandler(t, GetSalesLedger, http.MethodGet, "/api/v1/ledger/sales", "someone-else", nil, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"total":0`)

	recorder = callRefundHandler(t, GetRevenueBreak, http.MethodGet, "/api/v1/ledger/revenue"+span, merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var revenue services.RevenueBreak
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &revenue))
	require.Equal(t, page.Summary.ReceiptMinor-page.Summary.RefundMinor, revenue.Summary.NetMinor, "the same money as the ledger")
	require.Len(t, revenue.Groups, 1)
	require.Equal(t, store.ItemType, revenue.Groups[0].ItemType)
	require.Equal(t, "绘图工坊", revenue.Groups[0].Items[0].AppName)
	recorder = callRefundHandler(t, GetRevenueBreak, http.MethodGet, "/api/v1/ledger/revenue?from=2026-10-31&to=2026-10-01", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	recorder = callRefundHandler(t, GetSalesLedgerMerchants, http.MethodGet, "/api/v1/ledger/sales/merchants", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"merchant_config_id":"mc-Wech-at01"`)

	recorder = callRefundHandler(t, ExportSalesLedger, http.MethodGet, "/api/v1/ledger/sales/export"+span, merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "text/csv; charset=utf-8", recorder.Header().Get("Content-Type"))
	require.Contains(t, recorder.Header().Get("Content-Disposition"), "filename*=UTF-8''")
	require.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	body := recorder.Body.String()
	require.True(t, strings.HasPrefix(body, string(rune(0xFEFF))))
	require.Contains(t, body, ",收款,29.90,绘图工坊,"+store.DisplayCode+",")
	var logged models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", salesLedgerAuditModule, "export").Take(&logged).Error)
	require.Contains(t, logged.Detail, "共 1 条")
}
