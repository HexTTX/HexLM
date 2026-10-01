package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupAgentCardAPITest authorizes one agent on card-line; the owner's store and a rival agent
// also have batches there.
func setupAgentCardAPITest(t *testing.T) (*gorm.DB, models.Agent) {
	t.Helper()
	db := setupCardBatchAPITest(t)
	require.NoError(t, db.Model(&models.App{}).Where("app_id IN ?", []string{"card-line", "card-coin-line"}).Update("agent_enabled", true).Error)
	agent := models.Agent{AgentID: "card-agent", UserID: cardBatchTestOwner, Name: "Card Agent", Username: "card_agent", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"card-line"}}
	require.NoError(t, db.Create(&agent).Error)
	return db, agent
}

func callAgentCardAPI(t *testing.T, handler gin.HandlerFunc, method, path, batchID string, agent models.Agent, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &agent)
		c.Set("user_id", agent.AgentID)
		if batchID != "" {
			c.Params = batchParams(batchID)
		}
	})
}

func TestAgentIssuesTrialCardsCreditedToHimUnderTheLineCap(t *testing.T) {
	db, agent := setupAgentCardAPITest(t)
	ownerBatch, _ := issueTrialThroughAPI(t, map[string]any{"app_id": "card-line", "item_code": "Days", "count": 3, "remark": "owner"})

	response := callAgentCardAPI(t, IssueAgentTrialCards, http.MethodPost, "/agent/license/cards/trial", "", agent,
		map[string]any{"app_id": "card-line", "item_code": "Week", "count": 2, "remark": "promo"})
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	issued := decodeJSONBody(t, response)
	require.Len(t, issued["codes"], 2)
	batch := issued["batch"].(map[string]any)
	require.Equal(t, "agent", batch["handler_kind"])
	require.Equal(t, "Card Agent", batch["handler_name"])
	var purchase models.Purchase
	require.NoError(t, db.Where("purchase_id = ?", batch["id"]).Take(&purchase).Error)
	require.NotNil(t, purchase.SoldByAgentID)
	require.Equal(t, agent.AgentID, *purchase.SoldByAgentID, "the purchase records the agent, so redeemers become his customers")
	require.Equal(t, agent.AgentID, purchase.CreatedBy)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ?", cardAuditModule, "issue_trial", purchase.PurchaseID).Take(&log).Error)
	require.Equal(t, agent.AgentID, log.UserID, "the agent is the operator")

	allowance := decodeJSONBody(t, callAgentCardAPI(t, GetAgentTrialCardAllowance, http.MethodGet, "/agent/license/cards/allowance?app_id=card-line", "", agent, nil))
	require.EqualValues(t, 5, allowance["live"], "the owner's and the agent's trial cards share one line-wide cap")

	for _, body := range []map[string]any{
		{"app_id": "card-coin-line", "item_code": "Days", "count": 1, "remark": "not his line"},
		{"app_id": "card-other-line", "item_code": "Days", "count": 1, "remark": "someone else's line"},
	} {
		require.Equal(t, http.StatusForbidden, callAgentCardAPI(t, IssueAgentTrialCards, http.MethodPost, "/", "", agent, body).Code)
	}
	require.Equal(t, http.StatusBadRequest, callAgentCardAPI(t, IssueAgentTrialCards, http.MethodPost, "/", "", agent,
		map[string]any{"app_id": "card-line", "item_code": "Days", "count": 1, "remark": " "}).Code)
	require.Equal(t, http.StatusForbidden, callAgentCardAPI(t, GetAgentTrialCardAllowance, http.MethodGet, "/agent/license/cards/allowance?app_id=card-other-line", "", agent, nil).Code)
	require.NotEmpty(t, ownerBatch)
}

func TestAgentSeesOnlyHisOwnBatchesAndCards(t *testing.T) {
	db, agent := setupAgentCardAPITest(t)
	ownerBatch, ownerCodes := issueTrialThroughAPI(t, map[string]any{"app_id": "card-line", "item_code": "Days", "count": 1, "remark": "owner"})
	issued := decodeJSONBody(t, callAgentCardAPI(t, IssueAgentTrialCards, http.MethodPost, "/", "", agent,
		map[string]any{"app_id": "card-line", "item_code": "Days", "count": 2, "remark": "promo"}))
	agentBatch := issued["batch"].(map[string]any)["id"].(string)
	agentCode := issued["codes"].([]any)[0].(string)
	rivalID := "rival-agent"
	seedPurchase(t, db, models.Purchase{PurchaseID: "rival-trial", AppID: "card-line", SoldByAgentID: &rivalID})
	require.NoError(t, db.Create(&models.RedeemCode{RedeemCodeID: "rival-card", PurchaseID: "rival-trial", AppID: "card-line", CodeHash: "rival-hash", Kind: models.RedeemCodeKindTrial, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}).Error)

	for _, path := range []string{"/agent/license/cards?app_id=card-line", "/agent/license/cards", "/agent/license/cards?source=trial_issue"} {
		body := decodeJSONBody(t, callAgentCardAPI(t, GetAgentCardBatches, http.MethodGet, path, "", agent, nil))
		require.EqualValues(t, 1, body["total"], path)
		require.Equal(t, agentBatch, body["items"].([]any)[0].(map[string]any)["id"], path)
	}
	wholesale := decodeJSONBody(t, callAgentCardAPI(t, GetAgentCardBatches, http.MethodGet, "/agent/license/cards?source=wholesale", "", agent, nil))
	require.EqualValues(t, 0, wholesale["total"])
	require.Equal(t, http.StatusForbidden, callAgentCardAPI(t, GetAgentCardBatches, http.MethodGet, "/agent/license/cards?app_id=card-coin-line", "", agent, nil).Code)

	response := callAgentCardAPI(t, GetAgentCardBatch, http.MethodGet, "/", agentBatch, agent, nil)
	require.Equal(t, http.StatusOK, response.Code)
	cards := decodeJSONBody(t, callAgentCardAPI(t, GetAgentCardBatchCards, http.MethodGet, "/", agentBatch, agent, nil))["items"].([]any)
	require.Len(t, cards, 2)
	require.NotContains(t, response.Body.String(), agentCode, "card numbers are not shown again")
	for _, other := range []string{ownerBatch, "rival-trial", "missing"} {
		for _, handler := range []gin.HandlerFunc{GetAgentCardBatch, GetAgentCardBatchCards} {
			response := callAgentCardAPI(t, handler, http.MethodGet, "/", other, agent, nil)
			require.Equal(t, http.StatusNotFound, response.Code, other)
			require.Equal(t, cardBatchNotFoundError, decodeJSONBody(t, response)["error"])
		}
	}

	lookup := callAgentCardAPI(t, LookupAgentCard, http.MethodPost, "/agent/license/cards/lookup", "", agent, map[string]any{"app_id": "card-line", "code": agentCode})
	require.Equal(t, http.StatusOK, lookup.Code, lookup.Body.String())
	require.Equal(t, agentBatch, decodeJSONBody(t, lookup)["batch"].(map[string]any)["id"])
	for _, code := range []string{ownerCodes[0], "not-a-card"} {
		response := callAgentCardAPI(t, LookupAgentCard, http.MethodPost, "/", "", agent, map[string]any{"code": code})
		require.Equal(t, http.StatusNotFound, response.Code, code)
		require.Equal(t, agentCardNotFoundError, decodeJSONBody(t, response)["error"])
	}
	require.Equal(t, http.StatusForbidden, callAgentCardAPI(t, LookupAgentCard, http.MethodPost, "/", "", agent, map[string]any{"app_id": "card-other-line", "code": agentCode}).Code)
}

func TestAgentCardHandlersRejectMissingAgent(t *testing.T) {
	setupAgentCardAPITest(t)
	for _, handler := range []gin.HandlerFunc{GetAgentCardBatches, GetAgentTrialCardAllowance, IssueAgentTrialCards, LookupAgentCard, GetAgentCardBatch, GetAgentCardBatchCards} {
		response := invokeJSONHandler(t, handler, http.MethodGet, "/agent/license/cards", nil, nil)
		require.Equal(t, http.StatusUnauthorized, response.Code)
	}
}
