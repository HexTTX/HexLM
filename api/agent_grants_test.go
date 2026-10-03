package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCreateAgentStoresValidatedGrants(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	create := func(username string, grants any) *httptest.ResponseRecorder {
		body := map[string]any{"name": "Grant Agent", "username": username, "password": "Agent123x"}
		if grants != nil {
			body["granted_cfg"] = grants
		}
		return invokeAdminAgentHandler(t, env, http.MethodPost, "/agents", "/agents", body, CreateAgent)
	}

	w := create("grant_agent", []string{models.AgentGrantDogSwap, " UserPwdReset ", models.AgentGrantDogSwap})
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, []any{models.AgentGrantUserPwdReset, models.AgentGrantDogSwap}, decodeJSONBody(t, w)["granted_cfg"], "trimmed, deduplicated, in a fixed order")
	var stored models.Agent
	require.NoError(t, env.db.Where("username = ?", "grant_agent").First(&stored).Error)
	require.Equal(t, models.StringArray{models.AgentGrantUserPwdReset, models.AgentGrantDogSwap}, stored.GrantedCfg)

	w = create("default_agent", nil)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Equal(t, []any{}, decodeJSONBody(t, w)["granted_cfg"], "grants default to off")

	for _, grants := range [][]string{{"UserErase"}, {"ManualHold"}, {""}, {"userpwdreset"}} {
		w := create("rejected_agent", grants)
		require.Equal(t, http.StatusBadRequest, w.Code, grants)
		require.Contains(t, w.Body.String(), "委托权限无效")
	}
	var rejected int64
	require.NoError(t, env.db.Model(&models.Agent{}).Where("username = ?", "rejected_agent").Count(&rejected).Error)
	require.Zero(t, rejected)
}

func TestUpdateAgentChangesGrantsOnlyWhenSent(t *testing.T) {
	env := prepareAgentHandlerCoverageEnv(t)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID: "agent-grant-update", UserID: env.admin.UserID, Name: "Grant Update", Username: "agent_grant_update",
		PasswordHash: "hash", Status: models.AgentStatusActive, GrantedCfg: models.StringArray{models.AgentGrantDogSwap},
	}).Error)
	update := func(body map[string]any) *httptest.ResponseRecorder {
		return invokeAdminAgentHandler(t, env, http.MethodPut, "/agents/:id", "/agents/agent-grant-update", body, UpdateAgent)
	}
	grants := func() models.StringArray {
		var agent models.Agent
		require.NoError(t, env.db.Where("agent_id = ?", "agent-grant-update").First(&agent).Error)
		return agent.GrantedCfg
	}

	require.Equal(t, http.StatusOK, update(map[string]any{"remark": "no grants in the body"}).Code)
	require.Equal(t, models.StringArray{models.AgentGrantDogSwap}, grants())

	w := update(map[string]any{"granted_cfg": []string{models.AgentGrantUserPwdReset}})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, []any{models.AgentGrantUserPwdReset}, decodeJSONBody(t, w)["granted_cfg"])
	require.Equal(t, models.StringArray{models.AgentGrantUserPwdReset}, grants())

	w = update(map[string]any{"granted_cfg": []string{"CardRevoke"}, "remark": "rejected"})
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Equal(t, models.StringArray{models.AgentGrantUserPwdReset}, grants(), "a rejected update changes nothing")

	require.Equal(t, http.StatusOK, update(map[string]any{"granted_cfg": []string{}}).Code)
	require.Empty(t, grants(), "an empty list switches every grant off")
}

func TestAgentProfileAndLoginCarryGrants(t *testing.T) {
	env := setupAuthTestEnv(t)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID: "agent-profile-grants", UserID: env.admin.UserID, Name: "Profile Grants", Username: "agent_profile_grants",
		PasswordHash: "hash", Status: models.AgentStatusActive, GrantedCfg: models.StringArray{models.AgentGrantUserPwdReset},
	}).Error)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID: "agent-profile-no-grants", UserID: env.admin.UserID, Name: "Profile No Grants", Username: "agent_profile_no_grants",
		PasswordHash: "hash", Status: models.AgentStatusActive,
	}).Error)
	require.NoError(t, env.db.Model(&models.Agent{}).Where("agent_id = ?", "agent-profile-no-grants").Update("granted_cfg", nil).Error)

	profile := func(agentID, username string) map[string]any {
		token, err := kit.GenerateToken(agentID, username, models.UserRoleAgent)
		require.NoError(t, err)
		r := gin.New()
		r.GET("/auth/me", GetProfile)
		req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		return decodeJSONBody(t, w)
	}
	require.Equal(t, []any{models.AgentGrantUserPwdReset}, profile("agent-profile-grants", "agent_profile_grants")["granted_cfg"])
	require.Equal(t, models.AgentKindPromoter, profile("agent-profile-grants", "agent_profile_grants")["agent_kind"])
	require.Equal(t, []any{}, profile("agent-profile-no-grants", "agent_profile_no_grants")["granted_cfg"], "a NULL column reads as no grants")

	stored := models.Agent{GrantedCfg: models.StringArray{models.AgentGrantDogSwap}}
	require.Equal(t, []string{models.AgentGrantDogSwap}, agentGrantedCfgView(&stored))
	require.Equal(t, []string{}, agentGrantedCfgView(&models.Agent{}))
	require.Equal(t, []string{}, agentGrantedCfgView(nil))
}

func TestAgentLoginCarriesGrantsAndAdminLoginDoesNot(t *testing.T) {
	env := setupAuthTestEnv(t)
	passwordHash, err := kit.HashPassword("Agent123x")
	require.NoError(t, err)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID: "agent-login-grants", UserID: env.admin.UserID, Name: "Login Grants", Username: "agent_login_grants",
		PasswordHash: passwordHash, Status: models.AgentStatusActive, GrantedCfg: models.StringArray{models.AgentGrantDogSwap},
	}).Error)
	login := func(username, password string) map[string]any {
		w := invokeJSONHandler(t, Login, http.MethodPost, "/auth/login", map[string]any{"username": username, "password": password}, nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		return decodeJSONBody(t, w)["user"].(map[string]any)
	}

	agent := login("agent_login_grants", "Agent123x")
	require.Equal(t, models.UserRoleAgent, agent["role"])
	require.Equal(t, []any{models.AgentGrantDogSwap}, agent["granted_cfg"])
	require.Equal(t, models.AgentKindPromoter, agent["agent_kind"], "the agent menu shows wholesale prices to wholesalers only")
	admin := login("admin", "Admin123")
	require.NotContains(t, admin, "granted_cfg")
	require.NotContains(t, admin, "agent_kind")
}
