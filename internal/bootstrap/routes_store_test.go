package bootstrap

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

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
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.StoreLink{}, &models.Pricing{}, &models.TierFeatureMap{},
		&models.MerchantConfig{}, &models.SenderConfig{}, &models.Purchase{}, &models.RedeemCode{}, &models.Agent{}))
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
