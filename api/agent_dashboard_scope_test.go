package api

import (
	"net/http"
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
	require.NoError(t, env.db.AutoMigrate(&models.Order{}, &models.RedeemCode{}, &models.EndUser{}, &models.Session{}, &models.LoginLog{}))
	now := time.Now().UTC()
	mine, other := env.agent.AgentID, "agent-dashboard-other"
	for _, order := range []models.Order{
		{OrderID: "order-mine", OrderNo: "ORD-DASH-MINE", AppID: env.app.AppID, Source: models.OrderSourceTrialIssue, AgentID: &mine},
		{OrderID: "order-other-agent", OrderNo: "ORD-DASH-OTHER", AppID: env.app.AppID, Source: models.OrderSourceTrialIssue, AgentID: &other},
		{OrderID: "order-shop", OrderNo: "ORD-DASH-SHOP", AppID: env.app.AppID, Source: "shop"},
	} {
		require.NoError(t, env.db.Create(&order).Error)
	}
	for i, pair := range [][2]string{{"order-mine", "user-mine"}, {"order-other-agent", "user-other-agent"}, {"order-shop", "user-shop"}} {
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
		require.NoError(t, env.db.Create(&models.Session{
			SessionID: "session-" + endUserID, AppID: env.app.AppID, UserID: endUserID, SessionToken: "token-" + endUserID,
			Status: models.SessionStatusOnline, LastHeartbeatAt: lastSeen,
		}).Error)
		require.NoError(t, env.db.Create(&models.LoginLog{
			AppID: env.app.AppID, UserID: endUserID, IP: []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"}[i], CreatedAt: now.Add(-10 * time.Minute),
		}).Error)
	}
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

func TestAgentProductFiguresExcludeOtherAgentsVolume(t *testing.T) {
	env := setupAgentPortalOrderHandlerData(t)
	require.NoError(t, env.db.Create(&models.Product{
		ProductID: "product-scope", AppID: env.app.AppID, Name: "Scope", Type: models.ProductTypeTime, Price: 10,
		Status: models.ProductStatusActive, Sold: 700,
	}).Error)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-SCOPE-MINE", UserID: env.agent.UserID, AgentID: env.agent.AgentID, AppID: env.app.AppID, ProductID: "product-scope", Quantity: 5, TotalPrice: 40, Status: models.SupplyOrderStatusCompleted},
		{OrderNo: "SUP-SCOPE-OTHER", UserID: env.agent.UserID, AgentID: "agent-scope-other", AppID: env.app.AppID, ProductID: "product-scope", Quantity: 60, TotalPrice: 480, Status: models.SupplyOrderStatusCompleted},
	} {
		require.NoError(t, env.db.Create(&order).Error)
	}
	asAgent := func(c *gin.Context, _ *http.Request) { c.Set("agent", &env.agent) }

	response := invokeJSONHandler(t, GetAgentProductStats, http.MethodGet, "/api/v1/agent/products/stats?app_id="+env.app.AppID, nil, asAgent)
	require.Equal(t, http.StatusOK, response.Code)
	stats := decodeJSONBody(t, response)
	require.Equal(t, float64(5), stats["totalSold"])
	require.Equal(t, float64(40), stats["totalRevenue"])

	response = invokeJSONHandler(t, GetAgentProducts, http.MethodGet, "/api/v1/agent/products?app_id="+env.app.AppID, nil, asAgent)
	require.Equal(t, http.StatusOK, response.Code)
	items := decodeJSONBody(t, response)["items"].([]any)
	require.Len(t, items, 1)
	require.Equal(t, float64(5), items[0].(map[string]any)["sold"])
}
