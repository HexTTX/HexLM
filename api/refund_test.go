package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/storeguard"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupRefundAPITest gives the merchant owner a line that allows refunds and a paid store month on
// it, collected by a WeChat config whose keys do not open, so no request leaves the machine.
func setupRefundAPITest(t *testing.T) (*gorm.DB, models.Purchase) {
	t.Helper()
	db := setupMerchantConfigAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.PayCase{}, &models.OperationLog{}, &models.RefundAsk{}, &models.StorePolicy{},
		&models.RedeemCode{}, &models.Entitlement{}, &models.EndUser{}, &models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.Edition{}, &models.PayCapBucket{}))
	storeguard.SetDefault(storeguard.New(storeguard.Options{}))
	t.Cleanup(func() { storeguard.SetDefault(nil) })
	now := time.Now()
	require.NoError(t, db.Create(&models.App{AppID: "line-refund", UserID: merchantTestOwner, Name: "绘图工坊", MarketAllowRefund: true}).Error)
	require.NoError(t, db.Create(&models.MerchantConfig{MerchantConfigID: "mc-Wech-at01", UserID: merchantTestOwner, Name: "主商户",
		PayChannel: models.PayChannelWeChat, Wallet: models.WalletWeChat, MerchantID: "1900000001", Status: models.MerchantStatusEnabled,
		CreatedAt: now, UpdatedAt: now}).Error)
	return db, paidRefundTestOrder(t, db)
}

func paidRefundTestOrder(t *testing.T, db *gorm.DB) models.Purchase {
	t.Helper()
	paidAt, merchant := time.Now().Add(-time.Hour), "mc-Wech-at01"
	outTradeNo, txn := "pt"+uuid.NewString()[:16], "4200"+uuid.NewString()[:8]
	purchase := models.Purchase{AppID: "line-refund", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		AmountMinor: 2990, Status: models.PurchaseStatusFulfilled, PayChannel: models.PayChannelWeChat, MerchantConfigID: &merchant,
		OutTradeNo: &outTradeNo, PlatformTxnID: &txn, PaidAt: &paidAt, PayStartedAt: &paidAt}
	services.PreparePurchase(&purchase, paidAt)
	require.NoError(t, db.Create(&purchase).Error)
	return purchase
}

func callRefundHandler(t *testing.T, handler gin.HandlerFunc, method, target, owner string, params gin.Params, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	if owner != "" {
		c.Set("user_id", owner)
	}
	c.Params = params
	handler(c)
	return recorder
}

func refundStepCall(t *testing.T, handler gin.HandlerFunc, id, body string) (*httptest.ResponseRecorder, services.RefundView) {
	t.Helper()
	recorder := callRefundHandler(t, handler, http.MethodPost, "/api/v1/market/refunds/"+id, merchantTestOwner, gin.Params{{Key: "id", Value: id}}, body)
	var view services.RefundView
	if recorder.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &view))
	}
	return recorder, view
}

func buyerAsks(t *testing.T, purchaseID, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callRefundHandler(t, AskStoreRefund, http.MethodPost, "/api/order/"+purchaseID+"/refund", "", gin.Params{{Key: "purchaseId", Value: purchaseID}}, body)
}

func TestTheBuyerAsksFromTheOrderPageAndTheOwnerAnswers(t *testing.T) {
	db, purchase := setupRefundAPITest(t)

	require.Equal(t, http.StatusBadRequest, buyerAsks(t, purchase.PurchaseID, `{"reason":""}`).Code)
	require.Equal(t, http.StatusNotFound, buyerAsks(t, "puNOSUCHORDER00000", `{"reason":"买错了"}`).Code)
	recorder := buyerAsks(t, purchase.PurchaseID, `{"reason":"买错了"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Header().Get("Cache-Control"), "no-store")
	recorder = buyerAsks(t, purchase.PurchaseID, `{"reason":"再提一次"}`)
	require.Equal(t, http.StatusUnprocessableEntity, recorder.Code)
	require.Contains(t, recorder.Body.String(), "已有退款申请在处理")

	recorder = callRefundHandler(t, GetRefunds, http.MethodGet, "/api/v1/market/refunds?status=pending", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var list struct {
		Items  []services.RefundView `json:"items"`
		Total  int64                 `json:"total"`
		Counts services.RefundCounts `json:"counts"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &list))
	require.EqualValues(t, 1, list.Total)
	require.EqualValues(t, 1, list.Counts.Pending)
	ask := list.Items[0]
	require.Equal(t, "买错了", ask.Reason)
	require.Equal(t, purchase.DisplayCode, ask.OrderCode)
	require.Equal(t, "绘图工坊", ask.AppName)
	require.Equal(t, "月卡 · 30 天", ask.ItemWords)
	require.Equal(t, http.StatusBadRequest, callRefundHandler(t, GetRefunds, http.MethodGet, "/api/v1/market/refunds?status=nope", merchantTestOwner, nil, "").Code)

	recorder, _ = refundStepCall(t, RejectRefund, ask.AskID, `{"verdict":""}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	recorder, rejected := refundStepCall(t, RejectRefund, ask.AskID, `{"verdict":"卡已经兑换过了"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, models.RefundAskRejected, rejected.Status)
	recorder, _ = refundStepCall(t, RejectRefund, ask.AskID, `{"verdict":"再驳一次"}`)
	require.Equal(t, http.StatusConflict, recorder.Code)
	var logged models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", refundAuditModule, "reject").Take(&logged).Error)
	require.Equal(t, ask.AskID, logged.TargetID)

	// Asked again and approved: the config's keys do not open, so the refund fails on the spot
	// and waits for a person, who decides not to refund.
	require.Equal(t, http.StatusOK, buyerAsks(t, purchase.PurchaseID, `{"reason":"还是想退"}`).Code)
	var second models.RefundAsk
	require.NoError(t, db.Where("purchase_id = ? AND status = ?", purchase.PurchaseID, models.RefundAskPending).Take(&second).Error)
	recorder, _ = refundStepCall(t, ApproveRefund, second.AskID, `{"confirm":"wrong"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "订单号不对")
	recorder, failed := refundStepCall(t, ApproveRefund, second.AskID, `{"confirm":"`+purchase.DisplayCode+`"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, models.RefundAskFailed, failed.Status)
	require.Contains(t, failed.FailReason, "收款配置打不开")
	recorder, declined := refundStepCall(t, DeclineRefund, second.AskID, `{"verdict":"已线下协商"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, models.RefundAskRejected, declined.Status)

	recorder = callRefundHandler(t, GetRefunds, http.MethodGet, "/api/v1/market/refunds", "someone-else", nil, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"total":0`, "another owner sees none of it")
}

func TestTheOwnerFindsOrdersAndRecordsARefundFromAPaymentCase(t *testing.T) {
	db, purchase := setupRefundAPITest(t)

	recorder := callRefundHandler(t, GetRefundOrders, http.MethodGet, "/api/v1/market/refunds/orders?order="+purchase.DisplayCode, merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var found struct {
		Items []services.RefundCandidate `json:"items"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &found))
	require.Len(t, found.Items, 1)
	require.True(t, found.Items[0].CanRefund)
	recorder = callRefundHandler(t, GetRefundOrders, http.MethodGet, "/api/v1/market/refunds/orders?order="+purchase.DisplayCode, "someone-else", nil, "")
	require.Contains(t, recorder.Body.String(), `"items":[]`)

	require.Equal(t, http.StatusBadRequest, callRefundHandler(t, StartRefund, http.MethodPost, "/api/v1/market/refunds", merchantTestOwner, nil,
		`{"purchase_id":"`+purchase.PurchaseID+`","pay_case_id":"case-1","reason":"x","confirm":"x"}`).Code, "one order or one case, not both")

	caseID := uuid.NewString()
	require.NoError(t, db.Create(&models.PayCase{PayCaseID: caseID, UserID: merchantTestOwner, MerchantConfigID: "mc-Wech-at01",
		AppID: &purchase.AppID, PurchaseID: &purchase.PurchaseID, Kind: models.PayCaseRefundMissing, FoundBy: models.PayCaseFoundByRecon,
		Status: models.PayCaseStatusOpen, OutTradeNo: *purchase.OutTradeNo, FoundAt: time.Now()}).Error)
	recorder = callRefundHandler(t, RecordRefund, http.MethodPost, "/api/v1/market/refunds/recorded", merchantTestOwner, nil,
		`{"pay_case_id":"`+caseID+`","confirm":"`+purchase.DisplayCode+`"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var recorded services.RefundView
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &recorded))
	require.Equal(t, models.RefundAskRefunded, recorded.Status)
	require.Equal(t, models.PurchaseStatusRefunded, recorded.PurchaseStatus)
	recorder = callRefundHandler(t, RecordRefund, http.MethodPost, "/api/v1/market/refunds/recorded", merchantTestOwner, nil,
		`{"pay_case_id":"`+caseID+`","confirm":"`+purchase.DisplayCode+`"}`)
	require.Equal(t, http.StatusConflict, recorder.Code)

	recorder = callRefundHandler(t, GetRefundOrders, http.MethodGet, "/api/v1/market/refunds/orders?order="+purchase.DisplayCode, merchantTestOwner, nil, "")
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &found))
	require.False(t, found.Items[0].CanRefund)
	require.Equal(t, string(services.RefundBlockRefunded), found.Items[0].Block)
	require.Equal(t, http.StatusUnprocessableEntity, buyerAsks(t, purchase.PurchaseID, `{"reason":"买错了"}`).Code)
}
