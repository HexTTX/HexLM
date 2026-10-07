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
)

// appealAPIEnv is the agent portal fixture with one appeal filed by the agent's customer against
// an over-quota restriction.
func setupAppealAPITest(t *testing.T) (*agentPortalUserEnv, *models.Appeal) {
	t.Helper()
	env := setupAgentPortalUserAPITest(t)
	require.NoError(t, env.db.AutoMigrate(&models.Appeal{}, &models.RiskSignal{}, &models.PushMessage{}, &models.ReachSceneText{}, &models.User{}))
	now, owner := time.Now(), env.account
	ends := now.Add(24 * time.Hour)
	require.NoError(t, env.db.Create(&models.EnforcementRecord{RecordID: "quota-1", EndUserID: &owner, AppID: "end-user-line", Action: models.EnforceRestrictDevice,
		TriggeredByTag: models.EnforceTagQuotaAbuse, OccurredAt: now, ExpiresAt: &ends, Status: models.EnforceStatusActive}).Error)
	appeal, err := services.NewAppealService(env.db).Submit("end-user-line", owner, "quota-1", "家里两台电脑在用", now)
	require.NoError(t, err)
	return env, appeal
}

func callAppealAPI(t *testing.T, handler gin.HandlerFunc, method, target, code, owner string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, target, body, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", owner)
		if code != "" {
			c.Params = gin.Params{{Key: "code", Value: code}}
		}
	})
}

func TestTheOwnerAcceptsResolvesAndRepliesToAnAppeal(t *testing.T) {
	env, appeal := setupAppealAPITest(t)

	list := callAppealAPI(t, GetAppeals, http.MethodGet, "/license/appeals?app_id=end-user-line&stage=accept", "", endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	require.EqualValues(t, 1, decodeJSONBody(t, list)["total"])
	require.Equal(t, http.StatusForbidden, callAppealAPI(t, GetAppeals, http.MethodGet, "/license/appeals?app_id=end-user-other-line", "", endUserTestOwner, nil).Code)

	detail := callAppealAPI(t, GetAppeal, http.MethodGet, "/", appeal.DisplayCode, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, detail.Code, detail.Body.String())
	require.Equal(t, "家里两台电脑在用", decodeJSONBody(t, detail)["reason"])
	require.Equal(t, http.StatusNotFound, callAppealAPI(t, GetAppeal, http.MethodGet, "/", appeal.DisplayCode, "someone-else", nil).Code)

	require.Equal(t, http.StatusConflict, callAppealAPI(t, ResolveAppeal, http.MethodPost, "/", appeal.DisplayCode, endUserTestOwner, map[string]any{"verdict": "approved"}).Code, "accept first")
	accepted := callAppealAPI(t, AcceptAppeal, http.MethodPost, "/", appeal.DisplayCode, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, accepted.Code, accepted.Body.String())
	require.Equal(t, services.AppealStageResolve, decodeJSONBody(t, accepted)["stage"])
	require.Equal(t, http.StatusBadRequest, callAppealAPI(t, ResolveAppeal, http.MethodPost, "/", appeal.DisplayCode, endUserTestOwner, map[string]any{"verdict": "maybe"}).Code)
	resolved := callAppealAPI(t, ResolveAppeal, http.MethodPost, "/", appeal.DisplayCode, endUserTestOwner, map[string]any{"verdict": "approved"})
	require.Equal(t, http.StatusOK, resolved.Code, resolved.Body.String())
	replied := callAppealAPI(t, ReplyAppeal, http.MethodPost, "/", appeal.DisplayCode, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, replied.Code, replied.Body.String())
	require.Equal(t, services.AppealStageDone, decodeJSONBody(t, replied)["stage"])

	var actions []string
	require.NoError(t, env.db.Model(&models.OperationLog{}).Where("target_id = ?", appeal.AppealID).Order("created_at").Pluck("action", &actions).Error)
	require.Equal(t, []string{"appeal_accept", "appeal_resolve", "appeal_reply"}, actions)
}

func TestAnAgentTakesUpHisCustomersAppealsOnlyWithTheGrant(t *testing.T) {
	env, appeal := setupAppealAPITest(t)
	require.Equal(t, http.StatusForbidden, env.call(t, GetAgentAppeals, http.MethodGet, "/agent/license/appeals", "", nil).Code)

	env.agent.GrantedCfg = models.StringArray{models.AgentGrantAppealIntake}
	list := env.call(t, GetAgentAppeals, http.MethodGet, "/agent/license/appeals", "", nil)
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	require.EqualValues(t, 1, decodeJSONBody(t, list)["total"])
	accept := invokeJSONHandler(t, AcceptAgentAppeal, http.MethodPost, "/", nil, func(c *gin.Context, _ *http.Request) {
		agent := env.agent
		c.Set("agent", &agent)
		c.Set("user_id", agent.AgentID)
		c.Params = gin.Params{{Key: "code", Value: appeal.DisplayCode}}
	})
	require.Equal(t, http.StatusOK, accept.Code, accept.Body.String())
	require.Equal(t, env.agent.Name, decodeJSONBody(t, accept)["accepted_by"], "the agent is named as who took it up")
}
