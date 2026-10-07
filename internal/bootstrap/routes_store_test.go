package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/storeguard"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestStoreAddressMovesRetiredLinksAndServesThePage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))
	oldDB, oldConfig, oldLimiter := core.DB, config.ConfigData, kit.CurrentRateLimiter()
	t.Cleanup(func() {
		core.DB, config.ConfigData = oldDB, oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
	})
	config.ConfigData = config.DefaultConfig()
	kit.InitRateLimiter(true, "token_bucket", 1000, 1000, time.Minute)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.StoreLink{}))
	core.DB = db
	restore := setEmbeddedFrontendFSForTest(embeddedFrontendFixture())
	defer restore()

	now := time.Now()
	agent := "agent-1"
	ownerKey, agentKey := models.StoreLinkActiveKey("line-1", nil), models.StoreLinkActiveKey("line-1", &agent)
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "绘图工坊"}).Error)
	for _, link := range []models.StoreLink{
		{StoreID: "stOwnerCurrent0001", AppID: "line-1", Status: models.StoreLinkActive, ActiveKey: &ownerKey, CreatedAt: now},
		{StoreID: "stAgentCurrent0001", AppID: "line-1", AgentID: &agent, Status: models.StoreLinkActive, ActiveKey: &agentKey, CreatedAt: now},
		{StoreID: "stAgentRetired0001", AppID: "line-1", AgentID: &agent, Status: models.StoreLinkRetired, CreatedAt: now},
	} {
		require.NoError(t, db.Create(&link).Error)
	}

	router := gin.New()
	registerPublicRoutes(router)
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}

	moved := get("/store/stAgentRetired0001?from=qr")
	require.Equal(t, http.StatusMovedPermanently, moved.Code)
	require.Equal(t, "/store/stAgentCurrent0001?from=qr", moved.Header().Get("Location"))

	current := get("/store/stAgentCurrent0001")
	require.Equal(t, http.StatusOK, current.Code)
	require.Equal(t, "<html>embedded-index</html>", current.Body.String())
	require.Contains(t, current.Header().Get("Cache-Control"), "no-cache")

	unknown := get("/store/stNoSuchLink000001")
	require.Equal(t, http.StatusNotFound, unknown.Code)
	require.Equal(t, "<html>embedded-index</html>", unknown.Body.String(), "the page says the store is not there")

	// Page loads past the burst are turned away with a real 429, from a bucket of their own.
	status := 0
	for range 40 {
		if status = get("/store/stOwnerCurrent0001").Code; status == http.StatusTooManyRequests {
			break
		}
	}
	require.Equal(t, http.StatusTooManyRequests, status)
	allowed, err := kit.CurrentRateLimiter().AllowWithLimit(t.Context(), "192.0.2.1", 2*time.Second, 10)
	require.NoError(t, err)
	require.True(t, allowed, "the console's own bucket for the address is untouched")
}

func TestStoreBuyerRoutesAnswerInTheContractShapeAndKeepOrdersPrivate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))
	oldDB, oldConfig, oldLimiter := core.DB, config.ConfigData, kit.CurrentRateLimiter()
	t.Cleanup(func() {
		core.DB, config.ConfigData = oldDB, oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
	})
	config.ConfigData = config.DefaultConfig()
	kit.InitRateLimiter(true, "token_bucket", 1000, 1000, time.Minute)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.StoreLink{}, &models.Pricing{}, &models.Coupon{}, &models.PriceSale{}, &models.TierFeatureMap{},
		&models.MerchantConfig{}, &models.SenderConfig{}, &models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}, &models.Agent{}, &models.Edition{}))
	core.DB = db
	restore := setEmbeddedFrontendFSForTest(embeddedFrontendFixture())
	defer restore()

	now := time.Now()
	ownerKey := models.StoreLinkActiveKey("line-1", nil)
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "绘图工坊"}).Error)
	require.NoError(t, db.Create(&models.StoreLink{StoreID: "stOwnerCurrent0001", AppID: "line-1", Status: models.StoreLinkActive, ActiveKey: &ownerKey, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Pricing{PriceID: "price-1", AppID: "line-1", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		AmountMinor: 2990, Currency: models.CurrencyCNY, Channels: "Store", CreatedAt: now, UpdatedAt: now}).Error)

	router := gin.New()
	registerPublicRoutes(router)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		// Its own address: the test above drains the store bucket of the default one.
		request.RemoteAddr = "198.51.100.7:4321"
		router.ServeHTTP(recorder, request)
		return recorder
	}
	errorCode := func(recorder *httptest.ResponseRecorder) float64 {
		var body map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), recorder.Body.String())
		require.NotEmpty(t, body["message"])
		return body["code"].(float64)
	}

	view := call(http.MethodGet, "/api/store/stOwnerCurrent0001", "")
	require.Equal(t, http.StatusOK, view.Code, view.Body.String())
	require.Contains(t, view.Body.String(), `"line_name":"绘图工坊"`)
	require.NotContains(t, view.Body.String(), "line-1", "the line ID stays out of what buyers see")

	missing := call(http.MethodGet, "/api/store/stNoSuchLink000001", "")
	require.Equal(t, http.StatusNotFound, missing.Code)
	require.EqualValues(t, 50, errorCode(missing))

	malformed := call(http.MethodPost, "/api/store/stOwnerCurrent0001/orders", `{"item_type":"TIME"}`)
	require.Equal(t, http.StatusBadRequest, malformed.Code)
	require.EqualValues(t, 4, errorCode(malformed))
	unsold := call(http.MethodPost, "/api/store/stOwnerCurrent0001/orders", `{"item_type":"TIME","item_code":"Year"}`)
	require.Equal(t, http.StatusUnprocessableEntity, unsold.Code)
	require.EqualValues(t, 54, errorCode(unsold))

	quote := call(http.MethodPost, "/api/store/stOwnerCurrent0001/quote", `{"item_type":"TIME","item_code":"Mont"}`)
	require.Equal(t, http.StatusOK, quote.Code, quote.Body.String())
	require.Contains(t, quote.Body.String(), `"amount_minor":2990`)
	badCoupon := call(http.MethodPost, "/api/store/stOwnerCurrent0001/quote", `{"item_type":"TIME","item_code":"Mont","coupon_code":"NOPE1234"}`)
	require.Equal(t, http.StatusUnprocessableEntity, badCoupon.Code)
	require.EqualValues(t, 59, errorCode(badCoupon), "one code for every coupon that cannot be used")

	placed := call(http.MethodPost, "/api/store/stOwnerCurrent0001/orders", `{"item_type":"TIME","item_code":"Mont"}`)
	require.Equal(t, http.StatusOK, placed.Code, placed.Body.String())
	require.Equal(t, "no-store", placed.Header().Get("Cache-Control"))
	var created struct {
		PurchaseID string `json:"purchase_id"`
	}
	require.NoError(t, json.Unmarshal(placed.Body.Bytes(), &created))
	require.Regexp(t, `^pu[1-9A-HJ-NP-Za-km-z]{16}$`, created.PurchaseID)

	order := call(http.MethodGet, "/api/order/"+created.PurchaseID, "")
	require.Equal(t, http.StatusOK, order.Code, order.Body.String())
	for name, value := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Robots-Tag": "noindex"} {
		require.Equal(t, value, order.Header().Get(name), name)
	}
	unpaid := call(http.MethodPost, "/api/order/"+created.PurchaseID+"/pay", `{"wallet":"WeChat","mode":"scan"}`)
	require.Equal(t, http.StatusUnprocessableEntity, unpaid.Code)
	require.EqualValues(t, 55, errorCode(unpaid), "no merchant config, so this wallet cannot be used")

	page := call(http.MethodGet, "/order/"+created.PurchaseID, "")
	require.Equal(t, http.StatusOK, page.Code)
	require.Equal(t, "<html>embedded-index</html>", page.Body.String())
	for name, value := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Robots-Tag": "noindex"} {
		require.Equal(t, value, page.Header().Get(name), name)
	}
	require.Equal(t, http.StatusNotFound, call(http.MethodGet, "/order/puNoSuchOrder00001", "").Code)
	lapsed := call(http.MethodGet, "/pay/back/not-a-ticket", "")
	require.Equal(t, http.StatusNotFound, lapsed.Code)
	require.Equal(t, "no-referrer", lapsed.Header().Get("Referrer-Policy"))
}

// routeHuman asks one question whose answer is "right".
type routeHuman struct{}

func (routeHuman) Ask(context.Context) (string, []byte, error) { return "q", []byte("png"), nil }

func (routeHuman) Check(_ context.Context, proof string) (bool, error) {
	return proof == "q:right", nil
}

func TestStoreGuardAsksPastHalfAndRefusesAtTheLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))
	oldDB, oldConfig, oldLimiter, oldCache := core.DB, config.ConfigData, kit.CurrentRateLimiter(), kit.GlobalCacheManager()
	t.Cleanup(func() {
		core.DB, config.ConfigData = oldDB, oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
		kit.SetGlobalCacheManager(oldCache)
		storeguard.SetDefault(nil)
	})
	// Found orders are remembered in the shared cache.
	kit.SetGlobalCacheManager(kit.NewCacheManager(kit.NewMemoryCache(), nil))
	config.ConfigData = config.DefaultConfig()
	kit.InitRateLimiter(true, "token_bucket", 1000, 1000, time.Minute)
	storeguard.SetDefault(storeguard.New(storeguard.Options{Human: routeHuman{}, Limits: func() config.StoreRateLimits {
		return config.StoreRateLimits{OrderPerMinute: 2, PayPerMinute: 12, LookupMissPer10Minutes: 4, SharedExitMultiplier: 10}
	}}))
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.StoreLink{}, &models.Pricing{}, &models.Coupon{}, &models.PriceSale{}, &models.TierFeatureMap{},
		&models.MerchantConfig{}, &models.SenderConfig{}, &models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}, &models.Agent{}, &models.Edition{}))
	core.DB = db
	restore := setEmbeddedFrontendFSForTest(embeddedFrontendFixture())
	defer restore()

	now := time.Now()
	ownerKey := models.StoreLinkActiveKey("line-1", nil)
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "绘图工坊"}).Error)
	require.NoError(t, db.Create(&models.StoreLink{StoreID: "stOwnerCurrent0001", AppID: "line-1", Status: models.StoreLinkActive, ActiveKey: &ownerKey, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Pricing{PriceID: "price-1", AppID: "line-1", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		AmountMinor: 2990, Currency: models.CurrencyCNY, Channels: "Store", CreatedAt: now, UpdatedAt: now}).Error)

	router := gin.New()
	registerPublicRoutes(router)
	call := func(method, path, proof string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		body := ""
		if method == http.MethodPost {
			body = `{"item_type":"TIME","item_code":"Mont"}`
		}
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if proof != "" {
			request.Header.Set("X-Human-Proof", proof)
		}
		request.RemoteAddr = "198.51.100.9:4321"
		router.ServeHTTP(recorder, request)
		return recorder
	}
	type storeError struct {
		Code   int            `json:"code"`
		Detail map[string]any `json:"detail"`
	}
	refusal := func(recorder *httptest.ResponseRecorder) storeError {
		var body storeError
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), recorder.Body.String())
		return body
	}

	placed := call(http.MethodPost, "/api/store/stOwnerCurrent0001/orders", "")
	require.Equal(t, http.StatusOK, placed.Code, placed.Body.String())
	var created struct {
		PurchaseID string `json:"purchase_id"`
	}
	require.NoError(t, json.Unmarshal(placed.Body.Bytes(), &created))
	asked := call(http.MethodPost, "/api/store/stOwnerCurrent0001/orders", "")
	require.Equal(t, http.StatusTooManyRequests, asked.Code)
	require.Equal(t, 66, refusal(asked).Code, "the second of two orders a minute needs an answer")
	require.Equal(t, map[string]any{"humanId": "q", "humanImage": "cG5n"}, refusal(asked).Detail)
	require.Equal(t, 66, refusal(call(http.MethodPost, "/api/store/stOwnerCurrent0001/orders", "q:wrong")).Code)
	require.Equal(t, http.StatusOK, call(http.MethodPost, "/api/store/stOwnerCurrent0001/orders", "q:right").Code)
	full := call(http.MethodPost, "/api/store/stOwnerCurrent0001/orders", "q:right")
	require.Equal(t, 64, refusal(full).Code)
	require.NotEmpty(t, full.Header().Get("Retry-After"))
	_, err = time.Parse(time.RFC3339, refusal(full).Detail["retryAfter"].(string))
	require.NoError(t, err)

	// Two misses of four: the page still says 404, then leaves the lookup to the API.
	require.Equal(t, http.StatusNotFound, call(http.MethodGet, "/order/puNoSuchOrder00001", "").Code)
	require.Equal(t, http.StatusNotFound, call(http.MethodGet, "/pay/back/not-a-ticket", "").Code)
	require.Equal(t, http.StatusOK, call(http.MethodGet, "/order/puNoSuchOrder00002", "").Code)
	require.Equal(t, 66, refusal(call(http.MethodGet, "/api/order/puNoSuchOrder00002", "")).Code)
	require.Equal(t, 50, refusal(call(http.MethodGet, "/api/order/puNoSuchOrder00002", "q:right")).Code)
	require.Equal(t, 50, refusal(call(http.MethodGet, "/api/order/puNoSuchOrder00003", "q:right")).Code)

	// Four misses: refused until the window ends, but the buyer's own order keeps answering.
	require.Equal(t, 64, refusal(call(http.MethodGet, "/api/order/puNoSuchOrder00004", "q:right")).Code)
	require.Equal(t, http.StatusTooManyRequests, call(http.MethodGet, "/order/puNoSuchOrder00004", "").Code)
	require.Equal(t, http.StatusTooManyRequests, call(http.MethodGet, "/pay/back/not-a-ticket", "").Code)
	require.Equal(t, http.StatusOK, call(http.MethodGet, "/api/order/"+created.PurchaseID, "").Code)
	require.Equal(t, http.StatusOK, call(http.MethodGet, "/order/"+created.PurchaseID, "").Code)
}

func TestStoreNoticeIsReadByStoreAddressAndItsPictureByName(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))
	oldDB, oldConfig, oldLimiter := core.DB, config.ConfigData, kit.CurrentRateLimiter()
	t.Cleanup(func() {
		core.DB, config.ConfigData = oldDB, oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
		_ = os.RemoveAll(services.StoreNoticeImageDir("line-notice"))
	})
	config.ConfigData = config.DefaultConfig()
	kit.InitRateLimiter(true, "token_bucket", 1000, 1000, time.Minute)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.StoreLink{}, &models.StoreNotice{}))
	core.DB = db

	ownerKey := models.StoreLinkActiveKey("line-notice", nil)
	require.NoError(t, db.Create(&models.App{AppID: "line-notice", UserID: "owner-1", Name: "绘图工坊"}).Error)
	require.NoError(t, db.Create(&models.StoreLink{StoreID: "stNoticeStore00001", AppID: "line-notice", Status: models.StoreLinkActive,
		ActiveKey: &ownerKey, CreatedAt: time.Now()}).Error)
	name, err := services.NewStoreNoticeImageName("png")
	require.NoError(t, err)
	_, err = services.NewStoreNoticeService(db).Save(models.StoreNotice{AppID: "line-notice", Enabled: true, Content: "售后七天",
		ContactEnabled: true, ContactMode: models.StoreNoticeContactUpload, ContactValue: services.StoreNoticeImagePrefix + name})
	require.NoError(t, err)
	dir := services.StoreNoticeImageDir("line-notice")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0, 0, 0}, 0o640))

	router := gin.New()
	registerPublicRoutes(router)
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.RemoteAddr = "198.51.100.10:4321"
		router.ServeHTTP(recorder, request)
		return recorder
	}

	notice := get("/api/store/stNoticeStore00001/notice")
	require.Equal(t, http.StatusOK, notice.Code, notice.Body.String())
	require.JSONEq(t, `{"content":"<p>售后七天</p>","contact":{"mode":"upload","label":"联系客服","value":"/api/store/notice-image/`+name+`"}}`, notice.Body.String())
	require.Equal(t, http.StatusNotFound, get("/api/store/stNoSuchLink000001/notice").Code)

	picture := get("/api/store/notice-image/" + name)
	require.Equal(t, http.StatusOK, picture.Code)
	require.Equal(t, "image/png", picture.Header().Get("Content-Type"))
	require.Equal(t, "public, max-age=300", picture.Header().Get("Cache-Control"))
	for _, path := range []string{"/api/store/notice-image/" + strings.Repeat("b", 32) + ".png", "/api/store/notice-image/..%2F" + name} {
		require.Equal(t, http.StatusNotFound, get(path).Code, path)
	}
}
