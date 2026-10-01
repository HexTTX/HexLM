/******************************************************************************
 *  File: api/agent_portal_authorization_coverage_test.go
 *  Description: Supplementary coverage tests for agent_portal_authorization
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAgentPortalUsersRejectAuthorizationLookupFailures(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	failAgentAppQuery(t, env.db, 2)

	response := invokeAgentPortalGet(t, env, GetAgentEndUsers, "/api/v1/agent/license/users?app_id=app-agent-card-test")
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, endUserLoadError, decodeJSONBody(t, response)["error"])
}

func TestAgentPortalTrialIssueRejectsAuthorizationLookupFailures(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	failAgentAppQuery(t, env.db, 1)

	response := invokeJSONHandler(t, IssueAgentTrialCards, http.MethodPost, "/api/v1/agent/license/cards/trial",
		map[string]any{"app_id": "app-agent-card-test", "item_code": "Days", "count": 1, "remark": "coverage"},
		func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, cardBatchLoadError, decodeJSONBody(t, response)["error"])
}
