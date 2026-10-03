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

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupWholesaleAPITest adds a month card sold wholesale to the order test line and a wholesaler,
// ws-api, who buys there at 80% from ten cards.
func setupWholesaleAPITest(t *testing.T) (*gorm.DB, models.Agent) {
	t.Helper()
	db, _ := setupOrderAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.AgentTerms{}, &models.CardFetchRecord{}, &models.StoreLink{}))
	now := time.Now()
	row := models.Pricing{PriceID: uuid.NewString(), AppID: "line-refund", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
		AmountMinor: 2990, Currency: models.CurrencyCNY, Channels: "Store,Wholesale", CreatedAt: now, UpdatedAt: now}
	require.NoError(t, db.Create(&row).Error)
	agent := models.Agent{AgentID: "ws-api", UserID: merchantTestOwner, Name: "星河数码", Username: "ws_api", Kind: models.AgentKindWholesaler,
		Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"line-refund"}}
	require.NoError(t, db.Create(&agent).Error)
	discount, minQty := int64(8000), int64(10)
	require.NoError(t, db.Create(&models.AgentTerms{AgentID: agent.AgentID, WholesaleDiscountBps: &discount, WholesaleMinQty: &minQty, UpdatedAt: now}).Error)
	return db, agent
}

func callAgentWholesale(t *testing.T, handler gin.HandlerFunc, method, target, id string, agent models.Agent) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(""))
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	c.Set("agent", &agent)
	c.Set("user_id", agent.AgentID)
	if id != "" {
		c.Params = gin.Params{{Key: "id", Value: id}}
	}
	handler(c)
	return recorder
}

func TestTheOwnerOpensAWholesaleOrderAndBooksItsPayment(t *testing.T) {
	db, agent := setupWholesaleAPITest(t)

	recorder := callRefundHandler(t, GetWholesaleBuyers, http.MethodGet, "/api/v1/agents/wholesale/buyers", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"id":"ws-api"`)
	recorder = callRefundHandler(t, GetWholesaleItems, http.MethodGet, "/api/v1/agents/wholesale/items?agent_id=ws-api&app_id=line-refund", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"unit_minor":2392`)

	create := func(body string) *httptest.ResponseRecorder {
		return callRefundHandler(t, CreateWholesaleOrder, http.MethodPost, "/api/v1/agents/wholesale", merchantTestOwner, nil, body)
	}
	recorder = create(`{"agent_id":"ws-api","app_id":"line-refund","item_type":"TIME","item_code":"Mont","packs":9}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "张数不到他的起订量")
	recorder = create(`{"agent_id":"ws-api","app_id":"line-refund","item_type":"TIME","item_code":"Mont","packs":20,"price":1}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, "the price is never taken from the request")
	recorder = create(`{"agent_id":"ws-api","app_id":"line-refund","item_type":"TIME","item_code":"Mont","packs":20,"note":"首批"}`)
	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	var order services.WholesaleOrder
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &order))
	require.Equal(t, "Created", order.Status)
	require.EqualValues(t, 20, order.Cards)
	require.EqualValues(t, 2392*20, order.AmountMinor)
	require.Equal(t, "星河数码", order.BuyerAgentName)
	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", orderAuditModule, "create").First(&log).Error)
	require.Contains(t, log.Detail, "开批发单: 订单 "+order.OrderCode+"，游商 星河数码，月卡 · 30 天 × 20 张，¥478.40")

	recorder = callRefundHandler(t, GetWholesaleOrders, http.MethodGet, "/api/v1/agents/wholesale?status=created&q=星河", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"total":1`)
	require.Equal(t, http.StatusBadRequest, callRefundHandler(t, GetWholesaleOrders, http.MethodGet, "/api/v1/agents/wholesale?status=refunded", merchantTestOwner, nil, "").Code)

	// The payment is booked through the order page's step, which mints the cards.
	paid, view := orderCall(t, MarkOrderPaid, http.MethodPost, "/api/v1/market/orders/"+order.PurchaseID+"/mark-paid", merchantTestOwner, order.PurchaseID,
		`{"offline_ref":"BANK-WS-API","confirm":"`+order.OrderCode+`"}`)
	require.Equal(t, http.StatusOK, paid.Code, paid.Body.String())
	require.Equal(t, "Fulfilled", view.Status)
	require.EqualValues(t, 20, view.CardTotal)
	require.Equal(t, "ws-api", view.BuyerAgentID)

	// The wholesaler fetches his numbers; the owner sees the fetch.
	recorder = callAgentWholesale(t, GetAgentWholesaleOrders, http.MethodGet, "/api/v1/agent/wholesale/orders?app_id=line-refund", "", agent)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"total":1`)
	recorder = callAgentWholesale(t, FetchAgentWholesaleCodes, http.MethodPost, "/api/v1/agent/wholesale/orders/"+order.PurchaseID+"/codes", order.PurchaseID, agent)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	var fetched struct {
		Codes []string `json:"codes"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &fetched))
	require.Len(t, fetched.Codes, 20)
	recorder = callRefundHandler(t, GetWholesaleFetches, http.MethodGet, "/api/v1/agents/wholesale/fetches?q=星河", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"count":20`)
	require.NotContains(t, recorder.Body.String(), fetched.Codes[0], "the record never holds a number")

	recorder = callAgentWholesale(t, GetAgentWholesalePrices, http.MethodGet, "/api/v1/agent/wholesale/prices?app_id=line-refund", "", agent)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"discount_bps":8000`)
	require.Contains(t, recorder.Body.String(), `"unit_minor":2392`)
}

func TestWholesaleHandlersKeepToTheirScope(t *testing.T) {
	db, agent := setupWholesaleAPITest(t)
	purchase, err := services.NewWholesaleService(db).Create(services.WholesaleCreateInput{OwnerID: merchantTestOwner, AgentID: "ws-api", AppID: "line-refund",
		ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth, Packs: 10}, time.Now())
	require.NoError(t, err)

	recorder := callAgentWholesale(t, FetchAgentWholesaleCodes, http.MethodPost, "/api/v1/agent/wholesale/orders/x/codes", purchase.PurchaseID, agent)
	require.Equal(t, http.StatusConflict, recorder.Code, "no cards before the payment is booked")
	require.Contains(t, recorder.Body.String(), "还没登记收款")

	stranger := models.Agent{AgentID: "other-agent", UserID: merchantTestOwner, Name: "别人", Username: "other_agent", Kind: models.AgentKindWholesaler,
		Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"line-refund"}}
	require.NoError(t, db.Create(&stranger).Error)
	recorder = callAgentWholesale(t, FetchAgentWholesaleCodes, http.MethodPost, "/api/v1/agent/wholesale/orders/x/codes", purchase.PurchaseID, stranger)
	require.Equal(t, http.StatusNotFound, recorder.Code)
	recorder = callAgentWholesale(t, GetAgentWholesalePrices, http.MethodGet, "/api/v1/agent/wholesale/prices?app_id=other-line", "", agent)
	require.Equal(t, http.StatusForbidden, recorder.Code)
	recorder = callAgentWholesale(t, GetAgentWholesalePrices, http.MethodGet, "/api/v1/agent/wholesale/prices", "", agent)
	require.Equal(t, http.StatusBadRequest, recorder.Code)

	recorder = callRefundHandler(t, GetWholesaleOrders, http.MethodGet, "/api/v1/agents/wholesale", "someone-else", nil, "")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"total":0`)
	recorder = callRefundHandler(t, GetWholesaleItems, http.MethodGet, "/api/v1/agents/wholesale/items?agent_id=ws-api&app_id=line-refund", "someone-else", nil, "")
	require.Equal(t, http.StatusBadRequest, recorder.Code, "another owner's agent is no buyer")

	// A deleted wholesaler's order cannot be booked; the owner voids it.
	require.NoError(t, db.Delete(&models.Agent{}, "agent_id = ?", "ws-api").Error)
	paid, _ := orderCall(t, MarkOrderPaid, http.MethodPost, "/api/v1/market/orders/"+purchase.PurchaseID+"/mark-paid", merchantTestOwner, purchase.PurchaseID,
		`{"offline_ref":"BANK-WS-GONE","confirm":"`+purchase.DisplayCode+`"}`)
	require.Equal(t, http.StatusConflict, paid.Code)
	require.Contains(t, paid.Body.String(), "买家游商已经删掉了")
}
