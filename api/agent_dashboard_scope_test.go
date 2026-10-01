package api

import (
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// seedAgentDashboardScope puts three identities on the agent's line, each online and logged in
// during the last hour: one redeemed a card of the agent's trial batch, one a card of another
// agent's batch and one a card the owner's shop sold.
func seedAgentDashboardScope(t *testing.T, env *agentPortalCardsTestEnv) {
	t.Helper()
	require.NoError(t, env.db.AutoMigrate(&models.EndUser{}, &models.Session{}, &models.LoginLog{}))
	now := time.Now().UTC()
	mine, other := env.agent.AgentID, "agent-dashboard-other"
	for _, purchase := range []models.Purchase{
		{PurchaseID: "purchase-mine", AppID: env.app.AppID, SoldByAgentID: &mine},
		{PurchaseID: "purchase-other-agent", AppID: env.app.AppID, SoldByAgentID: &other},
		{PurchaseID: "purchase-shop", AppID: env.app.AppID, Channel: models.PurchaseChannelStore, AmountMinor: 3000},
	} {
		seedPurchase(t, env.db, purchase)
	}
	var sessions []models.Session
	for i, pair := range [][2]string{{"purchase-mine", "user-mine"}, {"purchase-other-agent", "user-other-agent"}, {"purchase-shop", "user-shop"}} {
		purchaseID, endUserID := pair[0], pair[1]
		redeemedAt := now.Add(-time.Hour)
		require.NoError(t, env.db.Create(&models.RedeemCode{
			RedeemCodeID: "code-" + endUserID, PurchaseID: purchaseID, AppID: env.app.AppID, CodeHash: "hash-" + endUserID,
			Kind: models.RedeemCodeKindTrial, CreatedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(time.Hour),
			RedeemedByEndUserID: &endUserID, RedeemedAt: &redeemedAt,
		}).Error)
		lastSeen := now.Add(-time.Minute)
		require.NoError(t, env.db.Create(&models.EndUser{
			EndUserID: endUserID, AppID: env.app.AppID, Mode: models.EndUserModeOneCard, CreatedAt: now.Add(-time.Hour), LastSeenAt: &lastSeen,
		}).Error)
		sessions = append(sessions, models.Session{
			SessionID: "session-" + endUserID, AppID: env.app.AppID, UserID: endUserID, LastHeartbeatAt: lastSeen,
		})
		require.NoError(t, env.db.Create(&models.LoginLog{
			AppID: env.app.AppID, UserID: endUserID, IP: []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"}[i], CreatedAt: now.Add(-10 * time.Minute),
		}).Error)
	}
	seedTerminalSessions(t, sessions...)
}

func TestAgentDashboardUserStatsCountOnlyHisCustomers(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	seedAgentDashboardScope(t, env)

	response := invokeJSONHandler(t, GetAgentUserStats, http.MethodGet, "/api/v1/agent/dashboard/user-stats?period=24h", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, map[string]any{"total_users": float64(1), "active_users": float64(1), "new_users": float64(1), "online_users": float64(1)}, decodeJSONBody(t, response))
}

func TestAgentDashboardTrendsReadOnlyHisCustomersLogins(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	seedAgentDashboardScope(t, env)

	response := invokeJSONHandler(t, GetAgentStatsTrends, http.MethodGet, "/api/v1/agent/dashboard/trends?period=1h", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	var requests, users, ips float64
	for _, point := range decodeJSONBody(t, response)["points"].([]any) {
		values := point.(map[string]any)
		requests += values["requests"].(float64)
		users += values["users"].(float64)
		ips += values["ips"].(float64)
	}
	require.Equal(t, []float64{1, 1, 1}, []float64{requests, users, ips})
}

func TestAgentDashboardStatsCountOnlyHisCustomersAndCards(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	seedAgentDashboardScope(t, env)

	response := invokeJSONHandler(t, GetAgentDashboardStats, http.MethodGet, "/api/v1/agent/dashboard/stats", nil, func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) })
	require.Equal(t, http.StatusOK, response.Code)
	stats := decodeJSONBody(t, response)
	require.ElementsMatch(t, []string{"name", "level", "commission_rate", "discount_rate", "user_count", "card_count", "app_count"}, slices.Collect(maps.Keys(stats)))
	require.Equal(t, env.agent.Name, stats["name"])
	require.EqualValues(t, 1, stats["user_count"], "only the identity who redeemed his card is his customer")
	require.EqualValues(t, 1, stats["card_count"], "cards of another agent and of the owner's store stay out")
	require.EqualValues(t, 1, stats["app_count"])
}
