package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const cardBatchTestOwner = "card-owner"

func setupCardBatchAPITest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	oldDB, oldCache, oldConfig := core.DB, core.Cache, config.ConfigData
	config.ConfigData, core.Cache = config.DefaultConfig(), nil
	require.NoError(t, kit.InitLogger("", "error", false))
	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{}, &models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.Entitlement{}, &models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{},
		&models.RedeemCode{}, &models.CoinSpend{}, &models.TimeSpend{}, &models.Purchase{}, &models.User{}, &models.Agent{}, &models.OperationLog{},
		&models.RiskSignal{}, &models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{}, &models.SeatLog{},
		&models.CloudVarEntry{}, &models.CredHostEntry{}, &models.DataHostObject{}, &models.AppFileCleanupTask{}, &models.TelemetryEvent{},
	))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB, core.Cache, config.ConfigData = oldDB, oldCache, oldConfig
	})
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "card-line", UserID: cardBatchTestOwner, Name: "Line", BillingMode: models.BillingModeTime},
		{AppID: "card-coin-line", UserID: cardBatchTestOwner, Name: "Coins", BillingMode: models.BillingModePoints},
		{AppID: "card-other-line", UserID: "someone-else", Name: "Other", BillingMode: models.BillingModeTime},
	}).Error)
	// The owner's console account, whose username names the batches the owner issues.
	require.NoError(t, db.Create(&models.User{UserID: cardBatchTestOwner, Username: "Owner", PasswordHash: "hash"}).Error)
	return db
}

// seedPurchase writes a purchase for a test to hang cards off. Unset fields default to a fulfilled
// issue purchase of one month of time; the display code is derived from the identifier.
func seedPurchase(t *testing.T, db *gorm.DB, purchase models.Purchase) models.Purchase {
	t.Helper()
	if purchase.Channel == "" {
		purchase.Channel = models.PurchaseChannelIssue
	}
	if purchase.ItemType == "" {
		purchase.ItemType, purchase.ItemCode = models.ItemTypeTime, models.TimeTierMonth
	}
	if purchase.Status == "" {
		purchase.Status = models.PurchaseStatusFulfilled
	}
	services.PreparePurchase(&purchase, time.Now())
	require.NoError(t, db.Create(&purchase).Error)
	return purchase
}

func callCardAPI(t *testing.T, handler gin.HandlerFunc, method, path string, params gin.Params, owner string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", owner)
		c.Set("username", "Owner")
		c.Params = params
	})
}

func batchParams(batchID string) gin.Params {
	return gin.Params{{Key: "id", Value: batchID}}
}

// issueTrialThroughAPI issues trial cards and returns the batch ID and the card numbers.
func issueTrialThroughAPI(t *testing.T, body map[string]any) (string, []string) {
	t.Helper()
	response := callCardAPI(t, IssueTrialCards, http.MethodPost, "/license/cards/trial", nil, cardBatchTestOwner, body)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"), "card numbers must not be cached")
	decoded := decodeJSONBody(t, response)
	codes := []string{}
	for _, code := range decoded["codes"].([]any) {
		codes = append(codes, code.(string))
	}
	return decoded["batch"].(map[string]any)["id"].(string), codes
}

func TestCardBatchAPIIssuesTrialCardsAndNeverShowsTheirNumbersAgain(t *testing.T) {
	db := setupCardBatchAPITest(t)

	response := callCardAPI(t, GetTrialCardAllowance, http.MethodGet, "/license/cards/allowance?app_id=card-line", nil, cardBatchTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	allowance := decodeJSONBody(t, response)
	require.EqualValues(t, 0, allowance["live"])
	require.EqualValues(t, config.GetTrialCap(), allowance["cap"])
	require.Equal(t, "time", allowance["grant_kind"])
	require.EqualValues(t, 7, allowance["redeem_ttl_days"])
	response = callCardAPI(t, GetTrialCardAllowance, http.MethodGet, "/license/cards/allowance?app_id=card-coin-line", nil, cardBatchTestOwner, nil)
	require.Equal(t, "coin", decodeJSONBody(t, response)["grant_kind"])

	for _, tc := range []struct {
		body map[string]any
		code int
		want string
	}{
		{map[string]any{"app_id": "card-line", "item_code": "Days", "count": 1, "remark": " "}, http.StatusBadRequest, "请填写用途备注"},
		{map[string]any{"app_id": "card-line", "item_code": "Life", "count": 1, "remark": "vip"}, http.StatusBadRequest, "试用卡不发永久"},
		{map[string]any{"app_id": "card-line", "item_code": "Coin-Cstm:10", "count": 1, "remark": "vip"}, http.StatusBadRequest, "计费方式"},
		{map[string]any{"app_id": "card-line", "item_code": "Days", "count": 1001, "remark": "vip"}, http.StatusBadRequest, ""},
		{map[string]any{"app_id": "card-other-line", "item_code": "Days", "count": 1, "remark": "vip"}, http.StatusForbidden, ""},
	} {
		response := callCardAPI(t, IssueTrialCards, http.MethodPost, "/license/cards/trial", nil, cardBatchTestOwner, tc.body)
		require.Equal(t, tc.code, response.Code, "%v: %s", tc.body, response.Body.String())
		require.Contains(t, response.Body.String(), tc.want)
	}

	batchID, codes := issueTrialThroughAPI(t, map[string]any{"app_id": "card-line", "item_code": "Week", "count": 3, "remark": "补偿停服"})
	require.Len(t, codes, 3)
	coinBatch, _ := issueTrialThroughAPI(t, map[string]any{"app_id": "card-coin-line", "item_code": "Coin-Cstm:50", "count": 1, "remark": "活动"})
	require.NotEmpty(t, coinBatch)

	response = callCardAPI(t, GetTrialCardAllowance, http.MethodGet, "/license/cards/allowance?app_id=card-line", nil, cardBatchTestOwner, nil)
	require.EqualValues(t, 3, decodeJSONBody(t, response)["live"])

	response = callCardAPI(t, GetCardBatches, http.MethodGet, "/license/cards?app_id=card-line&source=trial_issue", nil, cardBatchTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	list := decodeJSONBody(t, response)
	require.EqualValues(t, 1, list["total"])
	item := list["items"].([]any)[0].(map[string]any)
	require.Equal(t, batchID, item["id"])
	require.Equal(t, "Owner", item["handler_name"])
	require.EqualValues(t, 3, item["counts"].(map[string]any)["unused"])
	require.Equal(t, "trial_issue", item["source"])
	require.Equal(t, models.ItemTypeTime, item["item_type"])
	require.Equal(t, models.TimeTierWeek, item["item_code"])
	require.NotContains(t, item, "product_name")

	// The batch is a zero-amount issue purchase, fulfilled at once and made by the operator.
	var purchase models.Purchase
	require.NoError(t, db.Where("purchase_id = ?", batchID).Take(&purchase).Error)
	require.Equal(t, purchase.DisplayCode, item["order_no"])
	require.Equal(t, models.PurchaseChannelIssue, purchase.Channel)
	require.Equal(t, models.PurchaseStatusFulfilled, purchase.Status)
	require.Zero(t, purchase.AmountMinor)
	require.EqualValues(t, 3, purchase.Quantity)
	require.Equal(t, "补偿停服", purchase.Note)
	require.Equal(t, cardBatchTestOwner, purchase.CreatedBy)
	require.Nil(t, purchase.SoldByAgentID)
	var coinItemType string
	require.NoError(t, db.Model(&models.Purchase{}).Where("purchase_id = ?", coinBatch).Pluck("item_type", &coinItemType).Error)
	require.Equal(t, models.ItemTypeCoin, coinItemType)

	response = callCardAPI(t, GetCardBatch, http.MethodGet, "/license/cards/"+batchID, batchParams(batchID), cardBatchTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "补偿停服", decodeJSONBody(t, response)["remark"])
	response = callCardAPI(t, GetCardBatchCards, http.MethodGet, "/license/cards/"+batchID+"/cards", batchParams(batchID), cardBatchTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Len(t, decodeJSONBody(t, response)["items"], 3)
	for _, code := range codes {
		require.NotContains(t, list, code)
		require.NotContains(t, response.Body.String(), code, "the batch page never shows a card number")
		require.NotContains(t, response.Body.String(), strings.ReplaceAll(code, "-", ""))
	}

	var issued int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND target_id = ?", "card", "issue_trial", batchID).Count(&issued).Error)
	require.EqualValues(t, 1, issued)
	var detail string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("target_id = ?", batchID).Pluck("detail", &detail).Error)
	require.Contains(t, detail, "补偿停服")
	for _, code := range codes {
		require.NotContains(t, detail, code, "the audit log never records card numbers")
	}
}

func TestCardBatchAPIRevokesByNumberByCardAndByBatch(t *testing.T) {
	db := setupCardBatchAPITest(t)
	batchID, codes := issueTrialThroughAPI(t, map[string]any{"app_id": "card-line", "item_code": "Days", "count": 3, "remark": "测试"})
	var orderNo string
	require.NoError(t, db.Model(&models.Purchase{}).Where("purchase_id = ?", batchID).Pluck("display_code", &orderNo).Error)
	require.NotEmpty(t, orderNo)

	response := callCardAPI(t, LookupCard, http.MethodPost, "/license/cards/lookup", nil, cardBatchTestOwner, map[string]any{"code": strings.ToLower(codes[0])})
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	lookup := decodeJSONBody(t, response)
	require.Equal(t, "unused", lookup["card"].(map[string]any)["state"])
	require.Equal(t, batchID, lookup["batch"].(map[string]any)["id"])
	response = callCardAPI(t, LookupCard, http.MethodPost, "/license/cards/lookup", nil, "someone-else", map[string]any{"code": codes[0]})
	require.Equal(t, http.StatusNotFound, response.Code, "another owner cannot find the card")
	response = callCardAPI(t, LookupCard, http.MethodPost, "/license/cards/lookup", nil, "someone-else", map[string]any{"app_id": "card-line", "code": codes[0]})
	require.Equal(t, http.StatusForbidden, response.Code)

	response = callCardAPI(t, RevokeCardByCode, http.MethodPost, "/license/cards/revoke-code", nil, cardBatchTestOwner, map[string]any{"app_id": "card-line", "code": codes[0]})
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.EqualValues(t, 1, decodeJSONBody(t, response)["revoked"])
	response = callCardAPI(t, RevokeCardByCode, http.MethodPost, "/license/cards/revoke-code", nil, cardBatchTestOwner, map[string]any{"app_id": "card-line", "code": codes[0]})
	require.Equal(t, http.StatusConflict, response.Code)

	response = callCardAPI(t, GetCardBatchCards, http.MethodGet, "/license/cards/"+batchID+"/cards?state=unused", batchParams(batchID), cardBatchTestOwner, nil)
	unused := decodeJSONBody(t, response)["items"].([]any)
	require.Len(t, unused, 2)
	cardID := unused[0].(map[string]any)["id"].(string)
	cardParams := gin.Params{{Key: "id", Value: batchID}, {Key: "card_id", Value: cardID}}
	response = callCardAPI(t, RevokeBatchCard, http.MethodPost, "/license/cards/"+batchID+"/cards/"+cardID+"/revoke", cardParams, cardBatchTestOwner, nil)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	response = callCardAPI(t, RevokeBatchCard, http.MethodPost, "/license/cards/"+batchID+"/cards/"+cardID+"/revoke", cardParams, cardBatchTestOwner, nil)
	require.Equal(t, http.StatusConflict, response.Code)
	missing := gin.Params{{Key: "id", Value: batchID}, {Key: "card_id", Value: "missing"}}
	response = callCardAPI(t, RevokeBatchCard, http.MethodPost, "/license/cards/"+batchID+"/cards/missing/revoke", missing, cardBatchTestOwner, nil)
	require.Equal(t, http.StatusNotFound, response.Code)

	response = callCardAPI(t, RevokeCardBatch, http.MethodPost, "/license/cards/"+batchID+"/revoke", batchParams(batchID), "someone-else", map[string]any{"confirm": orderNo})
	require.Equal(t, http.StatusForbidden, response.Code)
	response = callCardAPI(t, RevokeCardBatch, http.MethodPost, "/license/cards/"+batchID+"/revoke", batchParams(batchID), cardBatchTestOwner, map[string]any{"confirm": "wrong"})
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = callCardAPI(t, RevokeCardBatch, http.MethodPost, "/license/cards/"+batchID+"/revoke", batchParams(batchID), cardBatchTestOwner, map[string]any{"confirm": orderNo})
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.EqualValues(t, 1, decodeJSONBody(t, response)["revoked"], "only the card still out there is revoked")
	response = callCardAPI(t, RevokeCardBatch, http.MethodPost, "/license/cards/"+batchID+"/revoke", batchParams(batchID), cardBatchTestOwner, map[string]any{"confirm": orderNo})
	require.Equal(t, http.StatusConflict, response.Code)

	response = callCardAPI(t, GetCardBatch, http.MethodGet, "/license/cards/"+batchID, batchParams(batchID), cardBatchTestOwner, nil)
	require.EqualValues(t, 3, decodeJSONBody(t, response)["counts"].(map[string]any)["revoked"])
	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", "card").Order("created_at").Pluck("action", &actions).Error)
	require.Equal(t, []string{"issue_trial", "revoke_card", "revoke_card", "revoke_batch"}, actions)
}

func TestCardBatchAPIRejectsBadFiltersAndForeignBatches(t *testing.T) {
	setupCardBatchAPITest(t)
	batchID, _ := issueTrialThroughAPI(t, map[string]any{"app_id": "card-line", "item_code": "Days", "count": 1, "remark": "测试"})

	response := callCardAPI(t, GetCardBatches, http.MethodGet, "/license/cards?app_id=card-line&source=gift", nil, cardBatchTestOwner, nil)
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = callCardAPI(t, GetCardBatches, http.MethodGet, "/license/cards?app_id=card-other-line", nil, cardBatchTestOwner, nil)
	require.Equal(t, http.StatusForbidden, response.Code)
	response = callCardAPI(t, GetCardBatchCards, http.MethodGet, "/license/cards/"+batchID+"/cards?state=lost", batchParams(batchID), cardBatchTestOwner, nil)
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = callCardAPI(t, GetCardBatch, http.MethodGet, "/license/cards/"+batchID, batchParams(batchID), "someone-else", nil)
	require.Equal(t, http.StatusForbidden, response.Code)
	response = callCardAPI(t, GetCardBatch, http.MethodGet, "/license/cards/missing", batchParams("missing"), cardBatchTestOwner, nil)
	require.Equal(t, http.StatusNotFound, response.Code)
}
