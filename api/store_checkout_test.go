package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/storeguard"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type storeTestHuman struct{}

func (storeTestHuman) Ask(context.Context) (string, []byte, error) { return "q1", []byte("png"), nil }

func (storeTestHuman) Check(_ context.Context, proof string) (bool, error) {
	return proof == "q1:ok", nil
}

func setupStoreCheckoutAPITest(t *testing.T, limits config.StoreRateLimits) (*gorm.DB, string) {
	t.Helper()
	db := setupMerchantConfigAPITest(t)
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.StoreLink{}, &models.Pricing{}, &models.Coupon{}, &models.PriceSale{},
		&models.TierFeatureMap{}, &models.MerchantConfig{}, &models.SenderConfig{}, &models.Purchase{},
		&models.RedeemCode{}, &models.Agent{}, &models.Edition{}, &models.PayCapBucket{},
	))
	oldCache := kit.GlobalCacheManager()
	kit.SetGlobalCacheManager(kit.NewCacheManager(kit.NewMemoryCache(), nil))
	storeguard.SetDefault(storeguard.New(storeguard.Options{
		Human:  storeTestHuman{},
		Limits: func() config.StoreRateLimits { return limits },
	}))
	t.Cleanup(func() {
		kit.SetGlobalCacheManager(oldCache)
		storeguard.SetDefault(nil)
	})

	now := time.Now()
	ownerKey := models.StoreLinkActiveKey("line-store", nil)
	storeID := "stCheckoutTest0001"
	require.NoError(t, db.Create(&models.App{
		AppID: "line-store", UserID: merchantTestOwner, Name: "绘图工坊",
		MarketEnabled: true, PromotionEnabled: true,
	}).Error)
	require.NoError(t, db.Create(&models.StoreLink{
		StoreID: storeID, AppID: "line-store", Status: models.StoreLinkActive, ActiveKey: &ownerKey, CreatedAt: now,
	}).Error)
	require.NoError(t, db.Create(&models.Pricing{
		PriceID: "pr-month", AppID: "line-store", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		AmountMinor: 2990, Currency: models.CurrencyCNY, Channels: "Store", CreatedAt: now, UpdatedAt: now,
	}).Error)
	return db, storeID
}

func callStoreHandler(t *testing.T, handler gin.HandlerFunc, method, target, ip, proof string, params gin.Params, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if proof != "" {
		request.Header.Set(HumanProofHeader, proof)
	}
	request.RemoteAddr = ip + ":12345"
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	c.Params = params
	handler(c)
	return recorder
}

func TestQuoteStoreOrderThrottlesAndRequiresHumanCheck(t *testing.T) {
	_, storeID := setupStoreCheckoutAPITest(t, config.StoreRateLimits{
		OrderPerMinute: 6, PayPerMinute: 4, LookupMissPer10Minutes: 20, SharedExitMultiplier: 10,
	})
	params := gin.Params{{Key: "storeId", Value: storeID}}
	body := `{"item_type":"TIME","item_code":"Mont"}`

	// First two legitimate quotes (half of PayPerMinute=4) pass smoothly without CAPTCHA.
	for range 2 {
		rec := callStoreHandler(t, QuoteStoreOrder, http.MethodPost, "/api/store/"+storeID+"/quote", "198.51.100.40", "", params, body)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}

	// Third quote requires human proof; providing valid proof succeeds; fifth is rate limited.
	challenged := callStoreHandler(t, QuoteStoreOrder, http.MethodPost, "/api/store/"+storeID+"/quote", "198.51.100.40", "", params, body)
	require.Equal(t, http.StatusTooManyRequests, challenged.Code)
	var errBody storeErrorBody
	require.NoError(t, json.Unmarshal(challenged.Body.Bytes(), &errBody))
	require.EqualValues(t, termv1.Status_STATUS_HUMAN_CHECK_FAILED, errBody.Code)

	passed3 := callStoreHandler(t, QuoteStoreOrder, http.MethodPost, "/api/store/"+storeID+"/quote", "198.51.100.40", "q1:ok", params, body)
	require.Equal(t, http.StatusOK, passed3.Code, passed3.Body.String())
	passed4 := callStoreHandler(t, QuoteStoreOrder, http.MethodPost, "/api/store/"+storeID+"/quote", "198.51.100.40", "q1:ok", params, body)
	require.Equal(t, http.StatusOK, passed4.Code, passed4.Body.String())

	limited := callStoreHandler(t, QuoteStoreOrder, http.MethodPost, "/api/store/"+storeID+"/quote", "198.51.100.40", "q1:ok", params, body)
	require.Equal(t, http.StatusTooManyRequests, limited.Code)
	require.NoError(t, json.Unmarshal(limited.Body.Bytes(), &errBody))
	require.EqualValues(t, termv1.Status_STATUS_RATE_LIMITED, errBody.Code)
}

func TestCreateStoreOrderRejectsPerUserCouponAndLimitsCouponHoarding(t *testing.T) {
	db, storeID := setupStoreCheckoutAPITest(t, config.StoreRateLimits{
		OrderPerMinute: 2, PayPerMinute: 12, LookupMissPer10Minutes: 20, SharedExitMultiplier: 10,
	})
	now := time.Now()
	perUser := int64(1)
	off := int64(500)
	_, err := services.NewPromotionService(db).CreateCoupon("line-store", services.CouponInput{
		Code: "PERUSER", Name: "限每人一次", Kind: models.CouponKindAmount, OffMinor: &off,
		PerUserLimit: &perUser, StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour),
	}, now)
	require.NoError(t, err)
	totalLimit := int64(10)
	_, err = services.NewPromotionService(db).CreateCoupon("line-store", services.CouponInput{
		Code: "PUBLIC5", Name: "公开减五元", Kind: models.CouponKindAmount, OffMinor: &off,
		TotalLimit: &totalLimit, StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour),
	}, now)
	require.NoError(t, err)

	params := gin.Params{{Key: "storeId", Value: storeID}}

	// PerUserLimit coupon on anonymous web store returns STATUS_COUPON_INVALID (59).
	rejected := callStoreHandler(t, CreateStoreOrder, http.MethodPost, "/api/store/"+storeID+"/orders", "198.51.100.41", "", params,
		`{"item_type":"TIME","item_code":"Mont","coupon_code":"PERUSER"}`)
	require.Equal(t, http.StatusUnprocessableEntity, rejected.Code)
	var errBody storeErrorBody
	require.NoError(t, json.Unmarshal(rejected.Body.Bytes(), &errBody))
	require.EqualValues(t, termv1.Status_STATUS_COUPON_INVALID, errBody.Code)

	// Public coupon succeeds up to the source's order cap, and repeated /pay on an already-started
	// order reuses its stored entry without double-holding.
	created := callStoreHandler(t, CreateStoreOrder, http.MethodPost, "/api/store/"+storeID+"/orders", "198.51.100.42", "", params,
		`{"item_type":"TIME","item_code":"Mont","coupon_code":"PUBLIC5"}`)
	require.Equal(t, http.StatusOK, created.Code, created.Body.String())
	var orderResp struct {
		PurchaseID string `json:"purchase_id"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &orderResp))

	// Pre-populate PayStartedAt and PayEntry as if gateway.Create already opened the payment,
	// then call PayStoreOrder twice: both return the existing entry without touching PayCapBucket.
	payEntryJSON, err := json.Marshal(services.StorePayEntry{
		Wallet: models.WalletWeChat, Kind: services.StorePayEntryQR,
		Content: "weixin://wxpay/existing", ExpiresAt: now.Add(15 * time.Minute),
	})
	require.NoError(t, err)
	payEntry := string(payEntryJSON)
	require.NoError(t, db.Model(&models.Purchase{}).Where("purchase_id = ?", orderResp.PurchaseID).Updates(map[string]any{
		"pay_started_at": now, "cap_state": models.CapStateHeld, "pay_entry": payEntry,
	}).Error)

	payParams := gin.Params{{Key: "purchaseId", Value: orderResp.PurchaseID}}
	for range 2 {
		payRec := callStoreHandler(t, PayStoreOrder, http.MethodPost, "/api/order/"+orderResp.PurchaseID+"/pay", "198.51.100.42", "", payParams,
			`{"wallet":"WeChat","mode":"scan"}`)
		require.Equal(t, http.StatusOK, payRec.Code, payRec.Body.String())
		require.Contains(t, payRec.Body.String(), "weixin://wxpay/existing")
	}
	var buckets int64
	require.NoError(t, db.Model(&models.PayCapBucket{}).Count(&buckets).Error)
	require.Zero(t, buckets, "repeated /pay on an existing payment must not double-hold daily cap")
}
