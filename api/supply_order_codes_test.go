package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	supplyCodesOwner = "supply-codes-owner"
	supplyCodesLine  = "supply-codes-line"
)

// setupSupplyCodesAPITest has one agent authorized on one line of the owner, a second agent of the
// same owner, a processed supply order of the first agent and a pending one.
func setupSupplyCodesAPITest(t *testing.T) (*gorm.DB, models.Agent, models.Agent) {
	t.Helper()
	db := setupSupplyOrderConflictAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.CardFetchRecord{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: supplyCodesLine, UserID: supplyCodesOwner, Name: "Codes", AgentEnabled: true},
		{AppID: "supply-codes-other-line", UserID: "someone-else", Name: "Other", AgentEnabled: true},
	}).Error)
	agent := models.Agent{AgentID: "supply-codes-agent", UserID: supplyCodesOwner, Name: "Codes Agent", Username: "codes_agent", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{supplyCodesLine}}
	rival := models.Agent{AgentID: "supply-codes-rival", UserID: supplyCodesOwner, Name: "Rival Agent", Username: "rival_agent", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{supplyCodesLine}}
	require.NoError(t, db.Create(&agent).Error)
	require.NoError(t, db.Create(&rival).Error)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-CODES", UserID: supplyCodesOwner, AppID: supplyCodesLine, AgentID: agent.AgentID, AgentName: agent.Name, ProductName: "Month",
			ProductType: models.ProductTypeTime, CardUsageType: models.CardUsageLogin, TimeValue: 43200, Quantity: 2, TotalPrice: 20,
			Status: models.SupplyOrderStatusPending, SnapshotStatus: models.SupplyOrderSnapshotReady},
		{OrderNo: "SUP-CODES-PENDING", UserID: supplyCodesOwner, AppID: supplyCodesLine, AgentID: agent.AgentID, AgentName: agent.Name, ProductName: "Month",
			ProductType: models.ProductTypeTime, CardUsageType: models.CardUsageLogin, TimeValue: 43200, Quantity: 1, TotalPrice: 10,
			Status: models.SupplyOrderStatusPending, SnapshotStatus: models.SupplyOrderSnapshotReady},
	} {
		require.NoError(t, db.Create(&order).Error)
	}
	return db, agent, rival
}

func callAsOwner(t *testing.T, handler gin.HandlerFunc, method, path, id, owner string) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", owner)
		if id != "" {
			c.Params = gin.Params{{Key: "id", Value: id}}
		}
	})
}

func callAsAgent(t *testing.T, handler gin.HandlerFunc, method, path, id string, agent models.Agent) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &agent)
		c.Set("user_id", agent.AgentID)
		if id != "" {
			c.Params = gin.Params{{Key: "id", Value: id}}
		}
	})
}

func stringsOf(raw any) []string {
	list, _ := raw.([]any)
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = item.(string)
	}
	return out
}

func TestSupplyOrdersCarryBatchCountsAndNoCardNumbers(t *testing.T) {
	_, agent, _ := setupSupplyCodesAPITest(t)

	response := callAsOwner(t, ProcessSupplyOrder, http.MethodPost, "/process", "SUP-CODES", supplyCodesOwner)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	processed := decodeJSONBody(t, response)
	require.Equal(t, "已铸 2 张，游商在供货订单里取卡号", processed["message"])
	require.EqualValues(t, 2, processed["count"])
	require.NotContains(t, processed, "cards")

	for name, response := range map[string]*httptest.ResponseRecorder{
		"owner detail": callAsOwner(t, GetSupplyOrder, http.MethodGet, "/agents/supply/SUP-CODES", "SUP-CODES", supplyCodesOwner),
		"agent detail": callAsAgent(t, GetAgentSupplyOrder, http.MethodGet, "/agent/supply/orders/SUP-CODES", "SUP-CODES", agent),
	} {
		require.Equal(t, http.StatusOK, response.Code, name)
		body := decodeJSONBody(t, response)
		require.NotContains(t, body, "cards", name)
		require.NotEmpty(t, body["batch_id"], name)
		require.Equal(t, map[string]any{"total": 2.0, "unused": 2.0, "redeemed": 0.0, "expired": 0.0, "revoked": 0.0}, body["counts"], name)
	}

	for name, response := range map[string]*httptest.ResponseRecorder{
		"owner list": callAsOwner(t, GetSupplyOrders, http.MethodGet, "/agents/supply?app_id="+supplyCodesLine, "", supplyCodesOwner),
		"agent list": callAsAgent(t, GetAgentSupplyOrders, http.MethodGet, "/agent/supply/orders?app_id="+supplyCodesLine, "", agent),
	} {
		require.Equal(t, http.StatusOK, response.Code, name)
		items := decodeJSONBody(t, response)["items"].([]any)
		require.Len(t, items, 2, name)
		for _, raw := range items {
			item := raw.(map[string]any)
			require.NotContains(t, item, "cards", name)
			if item["order_no"] == "SUP-CODES-PENDING" {
				require.Nil(t, item["batch_id"], "an order never processed has no batch")
				require.Nil(t, item["counts"])
			} else {
				require.NotNil(t, item["counts"])
			}
		}
	}
}

func TestAgentFetchesRedeemableCodesAndEachFetchIsAudited(t *testing.T) {
	db, agent, rival := setupSupplyCodesAPITest(t)
	require.Equal(t, http.StatusOK, callAsOwner(t, ProcessSupplyOrder, http.MethodPost, "/process", "SUP-CODES", supplyCodesOwner).Code)
	fetch := func(as models.Agent, orderNo string) *httptest.ResponseRecorder {
		return callAsAgent(t, FetchAgentSupplyOrderCodes, http.MethodPost, "/agent/supply/orders/"+orderNo+"/codes", orderNo, as)
	}

	response := fetch(agent, "SUP-CODES")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	first := decodeJSONBody(t, response)
	codes := stringsOf(first["codes"])
	require.Len(t, codes, 2)
	require.EqualValues(t, 2, first["count"])

	again := decodeJSONBody(t, fetch(agent, "SUP-CODES"))
	require.Equal(t, codes, stringsOf(again["codes"]), "unredeemed cards can be fetched again")

	_, err := services.NewOrderRedeemCodeService(db).RevokeByCode(supplyCodesLine, codes[0], time.Now())
	require.NoError(t, err)
	third := decodeJSONBody(t, fetch(agent, "SUP-CODES"))
	require.Equal(t, []string{codes[1]}, stringsOf(third["codes"]), "a revoked card is not given out")

	require.Equal(t, http.StatusConflict, fetch(agent, "SUP-CODES-PENDING").Code, "an unprocessed order has no cards to fetch")
	require.Equal(t, http.StatusNotFound, fetch(rival, "SUP-CODES").Code, "another agent's order reads as missing")
	require.Equal(t, http.StatusNotFound, callAsAgent(t, GetAgentSupplyOrder, http.MethodGet, "/", "SUP-CODES", rival).Code)
	unauthorized := agent
	unauthorized.AuthorizedApps = models.StringArray{"supply-codes-other-line"}
	require.Equal(t, http.StatusNotFound, fetch(unauthorized, "SUP-CODES").Code, "an order on a line he lost reads as missing")

	var records []models.CardFetchRecord
	require.NoError(t, db.Order("created_at, card_count DESC").Find(&records).Error)
	require.Len(t, records, 3)
	for _, record := range records {
		require.Equal(t, supplyCodesOwner, record.UserID)
		require.Equal(t, agent.AgentID, record.AgentID)
		require.Equal(t, "SUP-CODES", record.SupplyOrderNo)
		require.Equal(t, first["batch_id"], record.PurchaseID)
	}
	var logs []models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "supply_order", "fetch_codes").Find(&logs).Error)
	require.Len(t, logs, 3)
	for _, log := range logs {
		require.Equal(t, agent.AgentID, log.UserID, "the agent is the operator")
		require.NotContains(t, log.Detail, codes[0])
		require.NotContains(t, log.Detail, codes[1])
	}
}

func TestOwnerListsCardFetchRecords(t *testing.T) {
	db, agent, _ := setupSupplyCodesAPITest(t)
	base := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.CardFetchRecord{
		{FetchID: "fetch-1", CreatedAt: base, UserID: supplyCodesOwner, AppID: supplyCodesLine, AgentID: agent.AgentID, AgentName: "Codes Agent", SupplyOrderNo: "SUP-A", PurchaseID: "order-a", ProductName: "Month", CardCount: 5},
		{FetchID: "fetch-2", CreatedAt: base.Add(time.Hour), UserID: supplyCodesOwner, AppID: supplyCodesLine, AgentID: "supply-codes-rival", AgentName: "Rival Agent", SupplyOrderNo: "SUP-B", PurchaseID: "order-b", ProductName: "Week", CardCount: 1},
		{FetchID: "fetch-other", CreatedAt: base, UserID: "someone-else", AppID: "supply-codes-other-line", AgentID: "x", AgentName: "Codes Agent", SupplyOrderNo: "SUP-A", PurchaseID: "order-x", CardCount: 9},
	}).Error)
	list := func(query, owner string) (int, map[string]any) {
		response := callAsOwner(t, GetCardFetchRecords, http.MethodGet, "/agents/audit"+query, "", owner)
		if response.Code != http.StatusOK {
			return response.Code, nil
		}
		return response.Code, decodeJSONBody(t, response)
	}

	code, body := list("?app_id="+supplyCodesLine, supplyCodesOwner)
	require.Equal(t, http.StatusOK, code)
	require.EqualValues(t, 2, body["total"])
	items := body["items"].([]any)
	newest := items[0].(map[string]any)
	require.Equal(t, "SUP-B", newest["supply_order_no"], "newest first")
	require.Equal(t, "order-b", newest["batch_id"])
	require.EqualValues(t, 1, newest["count"])
	require.NotContains(t, newest, "user_id")

	_, body = list("?keyword=codes", supplyCodesOwner)
	require.EqualValues(t, 1, body["total"], "the keyword matches the agent's name")
	_, body = list("?keyword=SUP-B", supplyCodesOwner)
	require.EqualValues(t, 1, body["total"], "or the supply order number")
	_, body = list("", "someone-else")
	require.EqualValues(t, 1, body["total"], "every owner sees only his own records")
	code, _ = list("?app_id=supply-codes-other-line", supplyCodesOwner)
	require.Equal(t, http.StatusForbidden, code)
}
