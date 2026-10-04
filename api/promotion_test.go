package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTheOwnerKeepsCouponsAndSalesOfHisLines(t *testing.T) {
	db, _ := setupOrderAPITest(t)
	row := models.Pricing{PriceID: uuid.NewString(), AppID: "line-refund", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, AmountMinor: 990,
		Currency: models.CurrencyCNY, Channels: "Store,InApp", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	require.NoError(t, db.Create(&row).Error)
	start, end := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), time.Now().Add(24*time.Hour).UTC().Format(time.RFC3339)
	withID := func(id string) gin.Params { return gin.Params{{Key: "id", Value: id}} }

	recorder := callRefundHandler(t, CreateCoupon, http.MethodPost, "/api/v1/market/coupons", merchantTestOwner, nil,
		`{"app_id":"line-refund","code":"save5","name":"减五元","kind":"Amount","off_minor":500,"start_at":"`+start+`","end_at":"`+end+`"}`)
	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	var coupon services.CouponView
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &coupon))
	require.Equal(t, "SAVE5", coupon.Code)
	require.Equal(t, services.PromotionStateActive, coupon.State)
	recorder = callRefundHandler(t, CreateCoupon, http.MethodPost, "/api/v1/market/coupons", merchantTestOwner, nil,
		`{"app_id":"line-refund","code":"SAVE5","name":"重复","kind":"Amount","off_minor":500,"start_at":"`+start+`","end_at":"`+end+`"}`)
	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), "已经有这个券码")
	recorder = callRefundHandler(t, CreateCoupon, http.MethodPost, "/api/v1/market/coupons", "someone-else", nil,
		`{"app_id":"line-refund","code":"MINE","name":"x","kind":"Amount","off_minor":500,"start_at":"`+start+`","end_at":"`+end+`"}`)
	require.Equal(t, http.StatusForbidden, recorder.Code, "another owner's line")

	recorder = callRefundHandler(t, GetCoupons, http.MethodGet, "/api/v1/market/coupons?app_id=line-refund&q=save", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"code":"SAVE5"`)
	require.Contains(t, recorder.Body.String(), `"promotion_enabled":`)
	recorder = callRefundHandler(t, PauseCoupon, http.MethodPost, "/api/v1/market/coupons/"+coupon.CouponID+"/pause", merchantTestOwner, withID(coupon.CouponID), "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"state":"paused"`)
	recorder = callRefundHandler(t, PauseCoupon, http.MethodPost, "/api/v1/market/coupons/"+coupon.CouponID+"/pause", "someone-else", withID(coupon.CouponID), "")
	require.Equal(t, http.StatusNotFound, recorder.Code, "another owner's coupon reads as missing")
	recorder = callRefundHandler(t, DeleteCoupon, http.MethodDelete, "/api/v1/market/coupons/"+coupon.CouponID, merchantTestOwner, withID(coupon.CouponID), "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", promotionAuditModule, "delete_coupon").Take(&log).Error)
	require.Contains(t, log.Detail, "SAVE5")

	recorder = callRefundHandler(t, CreateSale, http.MethodPost, "/api/v1/market/sales", merchantTestOwner, nil,
		`{"app_id":"line-refund","name":"国庆八折","rate_bps":8000,"price_ids":["`+row.PriceID+`"],"start_at":"`+start+`","end_at":"`+end+`"}`)
	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	var sale services.SaleView
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &sale))
	recorder = callRefundHandler(t, CreateSale, http.MethodPost, "/api/v1/market/sales", merchantTestOwner, nil,
		`{"app_id":"line-refund","name":"全场九折","rate_bps":9000,"start_at":"`+start+`","end_at":"`+end+`"}`)
	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), "国庆八折")
	recorder = callRefundHandler(t, UpdateSale, http.MethodPut, "/api/v1/market/sales/"+sale.SaleID, merchantTestOwner, withID(sale.SaleID),
		`{"name":"改名","rate_bps":7000,"start_at":"`+start+`","end_at":"`+end+`"}`)
	require.Equal(t, http.StatusConflict, recorder.Code, "a sale that began only ends early")
	recorder = callRefundHandler(t, EndSale, http.MethodPost, "/api/v1/market/sales/"+sale.SaleID+"/end", merchantTestOwner, withID(sale.SaleID), "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"state":"ended"`)
	recorder = callRefundHandler(t, GetSales, http.MethodGet, "/api/v1/market/sales?app_id=line-refund", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"name":"国庆八折"`)
}
