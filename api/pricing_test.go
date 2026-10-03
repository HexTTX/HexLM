package api

import (
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPricingAPIKeepsThePriceListForTheOwner(t *testing.T) {
	db := setupEndUserAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.StoreLink{}))
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "end-user-line").Update("billing_mode", models.BillingModeTime).Error)
	call := func(handler gin.HandlerFunc, method, path, owner string, params gin.Params, body any) map[string]any {
		t.Helper()
		response := callEnterpriseAPI(t, handler, method, path, owner, params, body)
		result := decodeJSONBody(t, response)
		result["_code"] = float64(response.Code)
		return result
	}

	created := call(CreatePrice, http.MethodPost, "/", endUserTestOwner, nil, map[string]any{
		"app_id": "end-user-line", "item_type": "TIME", "item_code": "Mont", "amount_minor": 2990, "channels": []string{"InApp", "Store"},
	})
	require.EqualValues(t, http.StatusCreated, created["_code"], created)
	require.Equal(t, []any{"Store", "InApp"}, created["channels"])
	require.Equal(t, "CNY", created["currency"])
	require.Empty(t, created["edition_id"])
	id := created["price_id"].(string)

	for _, tc := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{"app_id": "end-user-line", "item_type": "TIME", "item_code": "Mont", "amount_minor": 100}, http.StatusConflict},
		{map[string]any{"app_id": "end-user-line", "item_type": "COIN", "item_code": "King:10", "amount_minor": 100}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "item_type": "TIME", "item_code": "Fortnight", "amount_minor": 100}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "item_type": "TIME", "item_code": "Week", "amount_minor": 0}, http.StatusBadRequest},
		{map[string]any{"app_id": "end-user-line", "item_type": "TIME", "item_code": "Week", "amount_minor": 100, "channels": []string{"Mall"}}, http.StatusBadRequest},
	} {
		response := callEnterpriseAPI(t, CreatePrice, http.MethodPost, "/", endUserTestOwner, nil, tc.body)
		require.Equal(t, tc.code, response.Code, "%v: %s", tc.body, response.Body.String())
	}
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, CreatePrice, http.MethodPost, "/", "someone-else", nil,
		map[string]any{"app_id": "end-user-line", "item_type": "TIME", "item_code": "Week", "amount_minor": 100}).Code)

	sold := call(CreatePrice, http.MethodPost, "/", endUserTestOwner, nil, map[string]any{
		"app_id": "end-user-line", "item_type": "FeatCode", "item_code": "Feat:ocr", "amount_minor": 990,
	})
	require.EqualValues(t, http.StatusCreated, sold["_code"], sold)
	require.Empty(t, sold["channels"], "a row with no entries is kept, off sale")

	listed := call(GetPrices, http.MethodGet, "/?app_id=end-user-line", endUserTestOwner, nil, nil)
	require.Len(t, listed["items"].([]any), 2)
	require.EqualValues(t, 100, listed["max_rows"])
	require.Equal(t, "time", listed["billing_mode"])
	require.Equal(t, []any{"TIME", "ReBind", "Freeze", "FeatCode", "BizAd"}, listed["item_types"])
	require.Equal(t, []any{"ocr"}, listed["feat_codes"])
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GetPrices, http.MethodGet, "/?app_id=end-user-line", "someone-else", nil, nil).Code)

	updated := call(UpdatePrice, http.MethodPut, "/", endUserTestOwner, gin.Params{{Key: "id", Value: id}}, map[string]any{
		"item_code": "Year", "amount_minor": 1990, "channels": []string{"Direct"},
	})
	require.EqualValues(t, http.StatusOK, updated["_code"], updated)
	require.Equal(t, "Mont", updated["item_code"], "the item of a row never changes")
	require.EqualValues(t, 1990, updated["amount_minor"])
	require.Equal(t, http.StatusNotFound, callEnterpriseAPI(t, UpdatePrice, http.MethodPut, "/", "someone-else", gin.Params{{Key: "id", Value: id}},
		map[string]any{"amount_minor": 1}).Code, "another owner's row answers like a missing one")

	tiers := call(UpdateTierFeatures, http.MethodPut, "/", endUserTestOwner, nil, map[string]any{
		"app_id": "end-user-line", "tiers": map[string][]string{"Mont": {"vip"}},
	})
	require.EqualValues(t, http.StatusOK, tiers["_code"], tiers)
	require.Equal(t, []any{"vip"}, tiers["tiers"].(map[string]any)["Mont"])
	require.Equal(t, []any{"ocr", "vip"}, tiers["feat_codes"])
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, UpdateTierFeatures, http.MethodPut, "/", "someone-else", nil,
		map[string]any{"app_id": "end-user-line", "tiers": map[string][]string{}}).Code)
	read := call(GetTierFeatures, http.MethodGet, "/?app_id=end-user-line", endUserTestOwner, nil, nil)
	require.Len(t, read["tiers"].(map[string]any), 7)
	require.EqualValues(t, 20, read["max_codes_per_tier"])

	codes := call(GetLineFeatCodes, http.MethodGet, "/", endUserTestOwner, gin.Params{{Key: "sid", Value: "end-user-line"}}, nil)
	require.EqualValues(t, http.StatusOK, codes["_code"], codes)
	require.Equal(t, []any{"ocr", "vip"}, codes["feat_codes"])

	require.Equal(t, http.StatusOK, callEnterpriseAPI(t, DeletePrice, http.MethodDelete, "/", endUserTestOwner, gin.Params{{Key: "id", Value: id}}, nil).Code)
	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", pricingAuditModule).Order("created_at").Pluck("action", &actions).Error)
	require.Equal(t, []string{"create", "create", "update", "update", "delete"}, actions)
	var detail string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ?", pricingAuditModule, "delete").Pluck("detail", &detail).Error)
	require.Equal(t, "删除价目 Mont ¥19.90", detail)
}
