package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/payment/yungou"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupPayNotifyTest(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupMerchantConfigAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.PayCase{}, &models.PayCapBucket{}))
	return db
}

func createNotifyMerchant(t *testing.T, body map[string]any) string {
	t.Helper()
	recorder := callMerchantHandler(t, CreateMerchantConfig, http.MethodPost, merchantTestOwner, nil, body)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	return decodeMerchantView(t, recorder).MerchantConfigID
}

func postPayNotify(merchantConfigID, body string, headers map[string]string) *httptest.ResponseRecorder {
	router := gin.New()
	router.POST("/pay/notify/:merchant_config_id", PayNotify)
	request := httptest.NewRequest(http.MethodPost, "/pay/notify/"+merchantConfigID, strings.NewReader(body))
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestPayNotifyBooksAYunGouPaymentAndAnswersItsWord(t *testing.T) {
	db := setupPayNotifyTest(t)
	merchantConfigID := createNotifyMerchant(t, map[string]any{
		"name": "云购微信", "pay_channel": models.PayChannelAggregator, "wallet": models.WalletWeChat,
		"merchant_id": "10000001", "merchant_key": "yungou-test-key", "daily_cap_minor": nil, "is_default": true, "enabled": true,
	})
	startedAt := time.Now().Add(-time.Minute)
	outTradeNo := "ptNotifyTest0000000001"
	purchase := models.Purchase{AppID: "line-1", Channel: models.PurchaseChannelStore, ItemType: models.ItemTypeTime,
		ItemCode: models.TimeTierMonth, AmountMinor: 2990, Status: models.PurchaseStatusCreated,
		MerchantConfigID: &merchantConfigID, PayChannel: models.PayChannelAggregator, OutTradeNo: &outTradeNo,
		PayStartedAt: &startedAt, CapState: models.CapStateHeld}
	services.PreparePurchase(&purchase, startedAt)
	require.NoError(t, db.Create(&purchase).Error)

	fields := map[string]string{"code": "1", "orderNo": "Y2026100200001", "outTradeNo": outTradeNo,
		"payNo": "4200002026100200001", "money": "29.90", "mchId": "10000001"}
	form := url.Values{}
	for key, value := range fields {
		form.Set(key, value)
	}
	form.Set("sign", yungou.Sign(fields, "yungou-test-key")+"0")
	recorder := postPayNotify(merchantConfigID, form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "FAIL", recorder.Body.String(), "a forged signature is refused so nothing is booked")

	form.Set("sign", yungou.Sign(fields, "yungou-test-key"))
	recorder = postPayNotify(merchantConfigID, form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "SUCCESS", recorder.Body.String())
	var stored models.Purchase
	require.NoError(t, db.First(&stored, "purchase_id = ?", purchase.PurchaseID).Error)
	require.Equal(t, models.PurchaseStatusPaid, stored.Status)
	require.Equal(t, "4200002026100200001", *stored.PlatformTxnID, "aggregated orders keep the official transaction number")

	recorder = postPayNotify(merchantConfigID, form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	require.Equal(t, "SUCCESS", recorder.Body.String(), "a replay is acknowledged")
}

func TestPayNotifyAnswersEachChannelsFailure(t *testing.T) {
	setupPayNotifyTest(t)
	weChatID := createNotifyMerchant(t, weChatMerchantBody(t, "微信直连", "1900000001"))
	privatePEM, publicPEM := merchantKeyPair(t)
	alipayID := createNotifyMerchant(t, map[string]any{
		"name": "支付宝直连", "pay_channel": models.PayChannelAlipay, "merchant_id": "2088000000000001", "app_id": "2021000000000001",
		"merchant_key": privatePEM, "channel_key": publicPEM, "daily_cap_minor": nil, "is_default": true, "enabled": true,
	})

	recorder := postPayNotify("mc-none-here", "{}", nil)
	require.Equal(t, http.StatusNotFound, recorder.Code)

	recorder = postPayNotify(weChatID, `{"id":"EV-1"}`, map[string]string{"Content-Type": "application/json"})
	require.Equal(t, http.StatusUnauthorized, recorder.Code, "WeChat Pay reads the status code")
	var answer map[string]string
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
	require.Equal(t, "FAIL", answer["code"])

	recorder = postPayNotify(weChatID, strings.Repeat("x", payNotifyMaxBody+1), nil)
	require.Equal(t, http.StatusRequestEntityTooLarge, recorder.Code)

	recorder = postPayNotify(alipayID, "notify_id=1&sign=bad", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "fail", recorder.Body.String(), "Alipay reads the word")
}
