package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTheOwnerAndTheAgentReadWhereTheAgentStands(t *testing.T) {
	db, agent := setupWholesaleAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.AgentProgram{}))
	ladder := models.AgentRateLadder{{RateBps: 500}, {ThresholdMinor: 100000, RateBps: 800, KeepMinor: 60000}}
	require.NoError(t, db.Model(&models.AgentTerms{}).Where("agent_id = ?", agent.AgentID).Update("rate_ladder", ladder).Error)
	lastMonth := time.Now().AddDate(0, -1, 0)
	require.NoError(t, db.Create(&models.AgentPeriod{PeriodID: uuid.NewString(), AgentID: agent.AgentID, Currency: models.CurrencyCNY,
		NetGMVMinor: 150000, Grade: 2, NextRateBps: 800, PeriodStart: time.Date(lastMonth.Year(), lastMonth.Month(), 1, 0, 0, 0, 0, time.Local),
		CreatedAt: time.Now()}).Error)

	recorder := callRefundHandler(t, GetAgentGrades, http.MethodGet, "/api/v1/agents/grades", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"agent_id":"ws-api"`)
	require.Contains(t, recorder.Body.String(), `"grade":2`)
	require.Contains(t, recorder.Body.String(), `"rate_bps":800`)
	require.Contains(t, recorder.Body.String(), `"zero_streak_limit":3`)
	require.Equal(t, http.StatusBadRequest, callRefundHandler(t, GetAgentGrades, http.MethodGet, "/api/v1/agents/grades?kind=Boss", merchantTestOwner, nil, "").Code)

	recorder = callRefundHandler(t, GetAgentGradePeriods, http.MethodGet, "/api/v1/agents/grades/ws-api/periods", merchantTestOwner,
		gin.Params{{Key: "id", Value: "ws-api"}}, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"net_gmv_minor":150000`)
	recorder = callRefundHandler(t, GetAgentGradePeriods, http.MethodGet, "/api/v1/agents/grades/x/periods", merchantTestOwner,
		gin.Params{{Key: "id", Value: "someone-elses"}}, "")
	require.Equal(t, http.StatusNotFound, recorder.Code)

	recorder = callAgentWholesale(t, GetAgentPortalGrade, http.MethodGet, "/api/v1/agent/grade", "", agent)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"downline_minor":0`)
	require.Contains(t, recorder.Body.String(), `"ladder":[`)
	require.Contains(t, recorder.Body.String(), `"period_id":""`, "an agent's own periods carry no identifiers")
}
