package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termsession"
	"hexlm/internal/termtest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// agentPortalUserEnv is one agent authorized on end-user-line, with customers from his trial batch
// next to identities that belong to the owner's store, a rival agent and a line he may not see.
type agentPortalUserEnv struct {
	db                                            *gorm.DB
	agent                                         models.Agent
	account, dog, stranger, rival, otherLineBuyer string
}

func setupAgentPortalUserAPITest(t *testing.T) *agentPortalUserEnv {
	t.Helper()
	db := setupEndUserAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}))
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "end-user-line").Update("agent_enabled", true).Error)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID: "end-user-unauthorized-line", UserID: endUserTestOwner, Name: "Unauthorized", AgentEnabled: true,
	}).Error)
	env := &agentPortalUserEnv{db: db, agent: models.Agent{
		AgentID: "portal-agent", UserID: endUserTestOwner, Name: "Portal Agent", Username: "portal_agent",
		Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"end-user-line"},
	}}
	require.NoError(t, db.Create(&env.agent).Error)

	agentID, rivalID := env.agent.AgentID, "rival-agent"
	for _, purchase := range []models.Purchase{
		{PurchaseID: "agent-trial", AppID: "end-user-line", SoldByAgentID: &agentID, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierDays},
		{PurchaseID: "rival-trial", AppID: "end-user-line", SoldByAgentID: &rivalID, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierDays},
		{PurchaseID: "owner-store", AppID: "end-user-line", Channel: models.PurchaseChannelStore, AmountMinor: 3000},
		{PurchaseID: "agent-trial-unauthorized", AppID: "end-user-unauthorized-line", SoldByAgentID: &agentID, ItemType: models.ItemTypeTime, ItemCode: models.TimeTierDays},
	} {
		seedPurchase(t, db, purchase)
	}

	env.account = createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "customer", "password": "Correct-Horse-9"})
	env.stranger = createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "stranger", "password": "Correct-Horse-9"})
	env.rival = createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "rival", "password": "Correct-Horse-9"})
	env.otherLineBuyer = createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-unauthorized-line", "user_name": "elsewhere", "password": "Correct-Horse-9"})
	env.dog = "agent-dog-user"
	now, dogID := time.Now(), "agent-dog"
	require.NoError(t, db.Create(&models.EndUser{EndUserID: env.dog, AppID: "end-user-line", Mode: models.EndUserModeHardKey, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Credential{CredentialID: "agent-dog-credential", AppID: "end-user-line", EndUserID: env.dog, DogID: &dogID, CreatedAt: now, UpdatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Entitlement{EntitlementID: "agent-dog-entitlement", AppID: "end-user-line", EndUserID: env.dog, CreatedAt: now, UpdatedAt: now}).Error)

	redeem := func(id, purchaseID, appID, endUserID string) {
		require.NoError(t, db.Create(&models.RedeemCode{
			RedeemCodeID: id, PurchaseID: purchaseID, AppID: appID, CodeHash: "hash-" + id, Kind: models.RedeemCodeKindTrial,
			CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), RedeemedByEndUserID: &endUserID, RedeemedAt: &now,
		}).Error)
	}
	redeem("card-account", "agent-trial", "end-user-line", env.account)
	redeem("card-account-store", "owner-store", "end-user-line", env.account)
	redeem("card-dog", "agent-trial", "end-user-line", env.dog)
	redeem("card-stranger", "owner-store", "end-user-line", env.stranger)
	redeem("card-rival", "rival-trial", "end-user-line", env.rival)
	redeem("card-other-line", "agent-trial-unauthorized", "end-user-unauthorized-line", env.otherLineBuyer)
	return env
}

// call runs a handler the way the agent middleware leaves the context: the agent, and the agent as
// the operator the audit log reads.
func (env *agentPortalUserEnv) call(t *testing.T, handler gin.HandlerFunc, method, path, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	agent := env.agent
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &agent)
		c.Set("user_id", agent.AgentID)
		if id != "" {
			c.Params = gin.Params{{Key: "id", Value: id}}
		}
	})
}

func TestAgentEndUserListShowsOnlyHisCustomersOnAuthorizedLines(t *testing.T) {
	env := setupAgentPortalUserAPITest(t)

	for _, path := range []string{"/agent/license/users?app_id=end-user-line", "/agent/license/users"} {
		response := env.call(t, GetAgentEndUsers, http.MethodGet, path, "", nil)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		list := decodeJSONBody(t, response)
		require.EqualValues(t, 2, list["total"], path)
		ids := []string{}
		for _, item := range list["items"].([]any) {
			ids = append(ids, item.(map[string]any)["id"].(string))
		}
		require.ElementsMatch(t, []string{env.account, env.dog}, ids, path)
	}

	filtered := decodeJSONBody(t, env.call(t, GetAgentEndUsers, http.MethodGet, "/agent/license/users?app_id=end-user-line&mode=hardkey", "", nil))
	require.EqualValues(t, 1, filtered["total"])
	require.Equal(t, http.StatusBadRequest, env.call(t, GetAgentEndUsers, http.MethodGet, "/agent/license/users?status=banned", "", nil).Code)
	for _, line := range []string{"end-user-unauthorized-line", "end-user-other-line", "missing-line"} {
		require.Equal(t, http.StatusForbidden, env.call(t, GetAgentEndUsers, http.MethodGet, "/agent/license/users?app_id="+line, "", nil).Code, line)
	}

	env.agent.AuthorizedApps = nil
	empty := decodeJSONBody(t, env.call(t, GetAgentEndUsers, http.MethodGet, "/agent/license/users", "", nil))
	require.EqualValues(t, 0, empty["total"], "an agent without lines sees nobody")
}

func TestAgentEndUserDetailAnswers404ForAnyoneElse(t *testing.T) {
	env := setupAgentPortalUserAPITest(t)

	response := env.call(t, GetAgentEndUser, http.MethodGet, "/agent/license/users/"+env.account, env.account, nil)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	profile := decodeJSONBody(t, response)
	require.Equal(t, "customer", profile["user_name"])
	require.Contains(t, profile, "hold")

	response = env.call(t, GetAgentEndUserRedemptions, http.MethodGet, "/redemptions", env.account, nil)
	require.Equal(t, http.StatusOK, response.Code)
	items := decodeJSONBody(t, response)["items"].([]any)
	require.Len(t, items, 1, "the store card he did not sell stays out")
	redemption := items[0].(map[string]any)
	require.Equal(t, "card-account", redemption["id"])
	require.Equal(t, kit.DisplayCodeOf("agent-trial"), redemption["order_no"])
	require.Equal(t, "trial_issue", redemption["source"])
	require.Equal(t, models.ItemTypeTime, redemption["item_type"])
	require.Equal(t, models.TimeTierDays, redemption["item_code"])
	require.NotContains(t, redemption, "product_name")

	for _, id := range []string{env.stranger, env.rival, env.otherLineBuyer, "missing"} {
		for _, handler := range []gin.HandlerFunc{GetAgentEndUser, GetAgentEndUserRedemptions} {
			response := env.call(t, handler, http.MethodGet, "/agent/license/users/"+id, id, nil)
			require.Equal(t, http.StatusNotFound, response.Code, id)
			require.Equal(t, endUserNotFoundError, decodeJSONBody(t, response)["error"])
		}
	}
}

func TestAgentEndUserWritesNeedTheOwnersGrant(t *testing.T) {
	env := setupAgentPortalUserAPITest(t)
	reset := func(id, password string) *httptest.ResponseRecorder {
		return env.call(t, ResetAgentEndUserPassword, http.MethodPost, "/reset-password", id, map[string]any{"new_password": password})
	}
	lostDog := func(id string) *httptest.ResponseRecorder {
		return env.call(t, ReportAgentEndUserLostDog, http.MethodPost, "/report-lost-dog", id, nil)
	}

	for _, response := range []*httptest.ResponseRecorder{reset(env.account, "Fresh-Horse-7"), lostDog(env.dog), reset("missing", "Fresh-Horse-7")} {
		require.Equal(t, http.StatusForbidden, response.Code)
		require.Equal(t, agentEndUserGrantMissing, decodeJSONBody(t, response)["error"])
	}

	env.agent.GrantedCfg = models.StringArray{models.AgentGrantUserPwdReset}
	require.Equal(t, http.StatusForbidden, lostDog(env.dog).Code, "a password grant does not cover the dog")
	require.Equal(t, http.StatusBadRequest, reset(env.account, "weak").Code, "the owner's password policy applies")
	require.Equal(t, http.StatusConflict, reset(env.dog, "Fresh-Horse-7").Code, "only account identities have a password")
	require.Equal(t, http.StatusNotFound, reset(env.stranger, "Fresh-Horse-7").Code)
	require.Equal(t, http.StatusNotFound, reset(env.rival, "Fresh-Horse-7").Code)
	require.Equal(t, http.StatusNotFound, reset(env.otherLineBuyer, "Fresh-Horse-7").Code)
	require.Equal(t, http.StatusOK, reset(env.account, "Fresh-Horse-7").Code)
	var credential models.Credential
	require.NoError(t, env.db.Where("end_user_id = ?", env.account).Take(&credential).Error)
	ok, _, err := kit.VerifyUserPass(*credential.PasswordHash, "Fresh-Horse-7")
	require.NoError(t, err)
	require.True(t, ok)

	env.agent.GrantedCfg = models.StringArray{models.AgentGrantDogSwap}
	require.Equal(t, http.StatusForbidden, reset(env.account, "Other-Horse-8").Code, "a dog grant does not cover passwords")
	require.Equal(t, http.StatusConflict, lostDog(env.account).Code, "only hardkey identities hold a dog")
	require.Equal(t, http.StatusNotFound, lostDog(env.rival).Code)
	sessionStore := seedTerminalSessions(t, models.Session{SessionID: "agent-dog-session", AppID: "end-user-line", UserID: env.dog, LastHeartbeatAt: time.Now()})
	require.Equal(t, http.StatusOK, lostDog(env.dog).Code)
	var dogCredential models.Credential
	require.NoError(t, env.db.Where("end_user_id = ?", env.dog).Take(&dogCredential).Error)
	require.Nil(t, dogCredential.DogID)
	requireSessionEnded(t, sessionStore, "agent-dog-session", termsession.EndDisconnected) // a lost dog ends its sessions
	require.Equal(t, http.StatusConflict, lostDog(env.dog).Code, "the dog is already gone")

	var logs []models.OperationLog
	require.NoError(t, env.db.Where("module = ? AND action IN ?", endUserAuditModule, []string{"reset_password", "report_lost_dog"}).Order("created_at").Find(&logs).Error)
	require.Len(t, logs, 2, "only the writes that went through are logged")
	for _, log := range logs {
		require.Equal(t, env.agent.AgentID, log.UserID, "the agent is the operator")
		require.Equal(t, "end-user-line", log.AppID)
		require.True(t, log.Success)
	}
	require.Equal(t, []string{env.account, env.dog}, []string{logs[0].TargetID, logs[1].TargetID})
}

func TestAgentEndUserDogSwapNeedsTheDogGrant(t *testing.T) {
	env := setupAgentPortalUserAPITest(t)
	replacement, err := termtest.NewSoftDog(termcrypto.DogKeyEd25519)
	require.NoError(t, err)
	swap := func(id string) *httptest.ResponseRecorder {
		return env.call(t, SwapAgentEndUserDog, http.MethodPost, "/swap-dog", id,
			map[string]any{"serial": "hk-new", "key_ver": "ed25519", "public_key": replacement.PublicKey})
	}

	require.Equal(t, http.StatusForbidden, swap(env.dog).Code, "no grant, no swap")
	env.agent.GrantedCfg = models.StringArray{models.AgentGrantDogSwap}
	require.Equal(t, http.StatusNotFound, swap(env.rival).Code, "another agent's customer stays out of reach")
	require.Equal(t, http.StatusConflict, swap(env.account).Code, "an account holds no dog")
	sessionStore := seedTerminalSessions(t, models.Session{SessionID: "agent-dog-session", AppID: "end-user-line", UserID: env.dog, LastHeartbeatAt: time.Now()})
	response := swap(env.dog)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "HK-NEW", decodeJSONBody(t, response)["serial"])
	var credential models.Credential
	require.NoError(t, env.db.Where("end_user_id = ?", env.dog).Take(&credential).Error)
	require.Equal(t, replacement.PublicKey, *credential.DogID)
	requireSessionEnded(t, sessionStore, "agent-dog-session", termsession.EndDisconnected)
	var audit models.OperationLog
	require.NoError(t, env.db.Where("action = ? AND target_id = ?", "swap_dog", env.dog).Take(&audit).Error)
	require.Equal(t, env.agent.AgentID, audit.UserID, "the agent is the operator")
}

func TestAgentEndUserLevelReadsLikeTheOwnersForHisCustomersOnly(t *testing.T) {
	env := setupAgentPortalUserAPITest(t)
	policy := services.DefaultLevelPolicy("end-user-line")
	require.NoError(t, env.db.Create(&policy).Error)
	require.NoError(t, env.db.Model(&models.EndUser{}).Where("end_user_id = ?", env.account).Updates(map[string]any{"level": 2, "level_points": 400}).Error)
	require.NoError(t, env.db.Create(&models.LevelLedger{LedgerID: "ledger-1", AppID: "end-user-line", EndUserID: env.account,
		SettleDay: time.Date(2026, 10, 4, 16, 0, 0, 0, time.UTC), Earned: 12, Balance: 400, Level: 2}).Error)

	owner := callEndUserAPI(t, GetEndUserLevel, http.MethodGet, "/level", env.account, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, owner.Code, owner.Body.String())
	agent := env.call(t, GetAgentEndUserLevel, http.MethodGet, "/level", env.account, nil)
	require.Equal(t, http.StatusOK, agent.Code, agent.Body.String())
	require.JSONEq(t, owner.Body.String(), agent.Body.String(), "the agent reads what the owner reads")
	level := decodeJSONBody(t, agent)
	require.Equal(t, true, level["enabled"])
	require.EqualValues(t, 2, level["level"])
	require.EqualValues(t, 660, level["next_gap"], "the gentle third level starts at 1060")
	require.Len(t, level["ledger"], 1)

	for _, id := range []string{env.stranger, env.rival, env.otherLineBuyer, "missing"} {
		response := env.call(t, GetAgentEndUserLevel, http.MethodGet, "/level", id, nil)
		require.Equal(t, http.StatusNotFound, response.Code, id)
	}
}

func TestAgentEndUserHandlersRejectMissingAgent(t *testing.T) {
	setupAgentPortalUserAPITest(t)
	for _, handler := range []gin.HandlerFunc{GetAgentEndUsers, GetAgentEndUser, GetAgentEndUserRedemptions, GetAgentEndUserLevel, ResetAgentEndUserPassword, ReportAgentEndUserLostDog, SwapAgentEndUserDog} {
		response := invokeJSONHandler(t, handler, http.MethodGet, "/agent/license/users", nil, nil)
		require.Equal(t, http.StatusUnauthorized, response.Code)
	}
}
