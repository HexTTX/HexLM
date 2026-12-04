package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/services"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTheOwnerPaysOutCommissionsAndTheAgentSeesHisOwn(t *testing.T) {
	db, agent := setupWholesaleAPITest(t)
	var sold models.Purchase
	require.NoError(t, db.Where("channel = ?", models.PurchaseChannelStore).First(&sold).Error)
	require.NoError(t, db.Model(&sold).Update("sold_by_agent_id", agent.AgentID).Error)
	accrued := time.Now().AddDate(0, -3, 0)
	for _, amount := range []int64{150, 90} {
		require.NoError(t, db.Create(&models.CommissionRecord{CommissionID: uuid.NewString(), AppID: sold.AppID, PurchaseID: sold.PurchaseID,
			AgentID: agent.AgentID, Tier: models.CommissionTierSeller, AmountMinor: amount, Status: models.CommissionLocked, AccruedAt: accrued}).Error)
	}

	recorder := callRefundHandler(t, GetCommissionQueue, http.MethodGet, "/api/v1/agents/commissions/queue", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var queue services.PayoutQueue
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &queue))
	require.Len(t, queue.Items, 1)
	require.EqualValues(t, 240, queue.Items[0].AmountMinor)

	mark := func(body string) *httptest.ResponseRecorder {
		return callRefundHandler(t, MarkCommissionPayout, http.MethodPost, "/api/v1/agents/commissions/payouts", merchantTestOwner, nil, body)
	}
	recorder = mark(`{"agent_id":"ws-api","payout_ref":"","count":2,"amount_minor":240}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "打款流水号必填")
	recorder = mark(`{"agent_id":"ws-api","payout_ref":"BANK-C-1","count":2,"amount_minor":200}`)
	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), "这一笔变了")
	recorder = mark(`{"agent_id":"ws-api","payout_ref":"BANK-C-1","count":2,"amount_minor":240,"settled_by":"x"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, "unknown fields are refused")
	recorder = mark(`{"agent_id":"ws-api","payout_ref":"BANK-C-1","count":2,"amount_minor":240}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"payout_ref":"BANK-C-1"`)
	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", commissionAuditModule, "payout").First(&log).Error)
	require.Contains(t, log.Detail, "标已打款: 游商 星河数码，2 笔，¥2.40，流水号 BANK-C-1")
	recorder = mark(`{"agent_id":"ws-api","payout_ref":"BANK-C-2","count":2,"amount_minor":240}`)
	require.Equal(t, http.StatusNotFound, recorder.Code, "nothing is due any more")
	recorder = callRefundHandler(t, GetCommissionSummary, http.MethodGet, "/api/v1/agents/commissions/summary", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.JSONEq(t, `{"locked_minor":0,"paid_count":1,"paid_minor":240}`, recorder.Body.String())

	recorder = callRefundHandler(t, GetCommissions, http.MethodGet, "/api/v1/agents/commissions?status=settled&q=BANK-C", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"total":2`)
	require.Contains(t, recorder.Body.String(), `"agent_name":"星河数码"`)
	require.Equal(t, http.StatusBadRequest, callRefundHandler(t, GetCommissions, http.MethodGet, "/api/v1/agents/commissions?status=paid", merchantTestOwner, nil, "").Code)
	recorder = callRefundHandler(t, GetCommissionPayouts, http.MethodGet, "/api/v1/agents/commissions/payouts?q=星河", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"total":1`)
	require.Contains(t, recorder.Body.String(), `"settled_by":"`+merchantTestOwner+`"`)

	recorder = callAgentWholesale(t, GetAgentCommissions, http.MethodGet, "/api/v1/agent/commissions", "", agent)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"summary":{"locked_minor":0,"due_minor":0,"paid_minor":240}`)
	require.NotContains(t, recorder.Body.String(), `"agent_name":"星河数码"`, "an agent's own rows do not name him")
	recorder = callAgentWholesale(t, GetAgentCommissionPayouts, http.MethodGet, "/api/v1/agent/commissions/payouts", "", agent)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"payout_ref":"BANK-C-1"`)
	require.NotContains(t, recorder.Body.String(), "settled_by")

	fromDate := biztime.ToBizDateStr(*sold.PaidAt)
	toDate := biztime.ToBizDateStr(time.Now())
	recorder = callAgentWholesale(t, GetAgentSalesLedger, http.MethodGet, "/api/v1/agent/ledger/sales?app_id=line-refund&from="+
		fromDate+"&to="+toDate, "", agent)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"order_code":"`+sold.DisplayCode+`"`)
	recorder = callAgentWholesale(t, GetAgentSalesLedger, http.MethodGet, "/api/v1/agent/ledger/sales?app_id=someone-elses", "", agent)
	require.Equal(t, http.StatusForbidden, recorder.Code)

	recorder = callAgentWholesale(t, GetAgentRevenueBreak, http.MethodGet, "/api/v1/agent/ledger/revenue?app_id=line-refund&from="+
		fromDate+"&to="+toDate, "", agent)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var revenue services.RevenueBreak
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &revenue))
	require.EqualValues(t, sold.AmountMinor, revenue.Summary.ReceiptMinor, "his own sale")
	recorder = callAgentWholesale(t, GetAgentRevenueBreak, http.MethodGet, "/api/v1/agent/ledger/revenue?app_id=someone-elses", "", agent)
	require.Equal(t, http.StatusForbidden, recorder.Code)
}
