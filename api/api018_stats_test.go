package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAPI018StatsRejectDatabaseFailures(t *testing.T) {
	tests := []struct {
		name    string
		handler gin.HandlerFunc
		table   string
		setup   func(*gin.Context, *agentPortalCardsTestEnv)
	}{
		{"admin audit", GetAgentAuditStats, "agent_audit_records", func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("user_id", env.agent.UserID) }},
		{"portal audit", GetAgentAuditStatsPortal, "agent_audit_records", func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
		{"portal sales", GetAgentSalesStats, "supply_orders", func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
		{"portal balance", GetAgentBalanceStats, "supply_orders", func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
		{"portal product", GetAgentProductStats, "products", func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
		{"portal supply orders", GetAgentSupplyOrderStats, "supply_orders", func(c *gin.Context, env *agentPortalCardsTestEnv) { c.Set("agent", &env.agent) }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := setupAgentPortalCardsTestEnv(t)
			require.NoError(t, env.db.Callback().Query().Before("gorm:query").Register("api018_stats_failure", func(tx *gorm.DB) {
				if tx.Statement.Schema != nil && tx.Statement.Schema.Table == test.table {
					_ = tx.AddError(errors.New("forced statistics query failure"))
				}
			}))

			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodGet, "/api/stats?app_id="+env.app.AppID, nil)
			test.setup(context, env)
			test.handler(context)

			require.Equal(t, http.StatusInternalServerError, response.Code)
		})
	}
}
