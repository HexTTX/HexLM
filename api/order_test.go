package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupOrderAPITest adds console rows for a season and a month of ads to the refund test line, and
// alice as a personal identity on it.
func setupOrderAPITest(t *testing.T) (*gorm.DB, models.Purchase) {
	t.Helper()
	db, store := setupRefundAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.Pricing{}, &models.Coupon{}, &models.PriceSale{}, &models.TierFeatureMap{}, &models.Credential{}, &models.Agent{}, &models.CommissionRecord{}, &models.AgentPeriod{}))
	now := time.Now()
	for _, row := range []models.Pricing{
		{ItemType: models.ItemTypeTime, ItemCode: models.TimeTierSeason, AmountMinor: 6900, Channels: "Direct"},
		{ItemType: models.ItemTypeBizAd, ItemCode: "Ad:30", AmountMinor: 50000, Channels: "Direct"},
	} {
		row.PriceID, row.AppID, row.Currency, row.CreatedAt, row.UpdatedAt = uuid.NewString(), "line-refund", models.CurrencyCNY, now, now
		require.NoError(t, db.Create(&row).Error)
	}
	name := "alice"
	require.NoError(t, db.Create(&models.EndUser{EndUserID: "alice", AppID: "line-refund", Mode: models.EndUserModeAccount, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Credential{CredentialID: uuid.NewString(), AppID: "line-refund", EndUserID: "alice", UserName: &name,
		CreatedAt: now, UpdatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Entitlement{EntitlementID: uuid.NewString(), AppID: "line-refund", EndUserID: "alice", UpdatedAt: now}).Error)
	return db, store
}

func orderCall(t *testing.T, handler gin.HandlerFunc, method, target, owner, id, body string) (*httptest.ResponseRecorder, services.OrderView) {
	t.Helper()
	var params gin.Params
	if id != "" {
		params = gin.Params{{Key: "id", Value: id}}
	}
	recorder := callRefundHandler(t, handler, method, target, owner, params, body)
	var view services.OrderView
	if recorder.Code == http.StatusOK || recorder.Code == http.StatusCreated {
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &view))
	}
	return recorder, view
}

func TestTheOwnerMakesConsoleOrdersAndBooksTheirOfflinePayments(t *testing.T) {
	db, store := setupOrderAPITest(t)

	recorder := callRefundHandler(t, GetOrderItems, http.MethodGet, "/api/v1/market/orders/items?app_id=line-refund", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"item_code":"Ad:30"`)
	require.Contains(t, recorder.Body.String(), `"item_code":"Seas"`)
	recorder = callRefundHandler(t, GetOrderItems, http.MethodGet, "/api/v1/market/orders/items?app_id=line-refund", "someone-else", nil, "")
	require.Equal(t, http.StatusNotFound, recorder.Code)
	recorder = callRefundHandler(t, GetOrderBuyers, http.MethodGet, "/api/v1/market/orders/buyers?app_id=line-refund&q=ali", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"id":"alice"`)

	create := func(body string) (*httptest.ResponseRecorder, services.OrderView) {
		return orderCall(t, CreateOrder, http.MethodPost, "/api/v1/market/orders", merchantTestOwner, "", body)
	}
	recorder, _ = create(`{"app_id":"line-refund","buyer":"ad","advertiser":"","item_type":"BizAd","item_code":"Ad:30"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "广告主名称")
	recorder, ad := create(`{"app_id":"line-refund","buyer":"ad","advertiser":"星辰传媒","item_type":"BizAd","item_code":"Ad:30","note":"首页横幅"}`)
	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	require.Equal(t, "星辰传媒", ad.Advertiser)
	require.Equal(t, models.PurchaseStatusCreated, ad.Status)
	var logged models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", orderAuditModule, "create").Take(&logged).Error)
	require.Equal(t, ad.PurchaseID, logged.TargetID)
	recorder, season := create(`{"app_id":"line-refund","buyer":"user","end_user_id":"alice","item_type":"TIME","item_code":"Seas"}`)
	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	require.Equal(t, "alice", season.Buyer.ID)

	recorder = callRefundHandler(t, GetOrders, http.MethodGet, "/api/v1/market/orders?channel=direct", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"total":2`)
	recorder = callRefundHandler(t, GetOrders, http.MethodGet, "/api/v1/market/orders", merchantTestOwner, nil, "")
	require.Contains(t, recorder.Body.String(), `"total":3`, "the store order too")
	require.Equal(t, http.StatusBadRequest, callRefundHandler(t, GetOrders, http.MethodGet, "/api/v1/market/orders?status=nope", merchantTestOwner, nil, "").Code)

	markPaid := func(id, body string) (*httptest.ResponseRecorder, services.OrderView) {
		return orderCall(t, MarkOrderPaid, http.MethodPost, "/api/v1/market/orders/"+id+"/mark-paid", merchantTestOwner, id, body)
	}
	recorder, _ = markPaid(season.PurchaseID, `{"offline_ref":"BANK-001","confirm":"wrong"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "订单号不对")
	recorder, paid := markPaid(season.PurchaseID, `{"offline_ref":"BANK-001","confirm":"`+season.OrderCode+`"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, models.PurchaseStatusFulfilled, paid.Status)
	require.Equal(t, "BANK-001", paid.PlatformTxnID)
	var paidLog models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", orderAuditModule, "mark_paid").Take(&paidLog).Error)
	require.Contains(t, paidLog.Detail, "BANK-001")
	recorder, _ = markPaid(ad.PurchaseID, `{"offline_ref":"BANK-001","confirm":"`+ad.OrderCode+`"}`)
	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), "这个流水号已经登记过")
	recorder, _ = markPaid(store.PurchaseID, `{"offline_ref":"BANK-002","confirm":"`+store.DisplayCode+`"}`)
	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), "只有后台开的单")

	void := func(id string) (*httptest.ResponseRecorder, services.OrderView) {
		return orderCall(t, VoidOrder, http.MethodPost, "/api/v1/market/orders/"+id+"/void", merchantTestOwner, id, "")
	}
	recorder, voided := void(ad.PurchaseID)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, models.PurchaseStatusClosed, voided.Status)
	recorder, _ = void(ad.PurchaseID)
	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), "已经处理过")
	recorder, _ = orderCall(t, GetOrder, http.MethodGet, "/api/v1/market/orders/"+ad.PurchaseID, "someone-else", ad.PurchaseID, "")
	require.Equal(t, http.StatusNotFound, recorder.Code)
}
