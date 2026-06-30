package api

import (
	"net/http"
	"strings"
	"testing"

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

func setupSupplyOrderConflictAPITest(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldCache := core.Cache
	oldConfig := config.ConfigData

	config.ConfigData = config.DefaultConfig()
	core.Cache = nil
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.App{}, &models.Product{}, &models.SupplyOrder{}, &models.BalanceLog{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
		config.ConfigData = oldConfig
	})

	return db
}

func withFixedSupplyOrderNo(t *testing.T, value string) {
	t.Helper()

	previous := services.GenerateSupplyOrderNoForService
	services.GenerateSupplyOrderNoForService = func() string {
		return value
	}
	t.Cleanup(func() {
		services.GenerateSupplyOrderNoForService = previous
	})
}

func TestCreateSupplyOrderReturnsConflictWhenOrderNoRetriesExhausted(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	withFixedSupplyOrderNo(t, "SUP-CONFLICT")
	require.NoError(t, db.Create(&models.App{AppID: "app-supply-conflict", UserID: "owner-supply-conflict", Name: "App"}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-supply-conflict", UserID: "owner-supply-conflict", Name: "Agent One", Status: models.AgentStatusActive, DiscountRate: 100, Balance: 500}).Error)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-CONFLICT", UserID: "owner-supply-conflict", AppID: "app-supply-conflict", AgentID: "agent-supply-conflict", AgentName: "Agent One", ProductName: "Manual", ProductType: models.ProductTypeTime, Quantity: 1, TotalPrice: 10, Status: models.SupplyOrderStatusPending}).Error)

	resp := invokeJSONHandler(t, CreateSupplyOrder, http.MethodPost, "/api/v1/agents/supply", map[string]any{
		"app_id":       "app-supply-conflict",
		"agent_id":     "agent-supply-conflict",
		"product_name": "Manual",
		"product_type": models.ProductTypeTime,
		"quantity":     1,
		"unit_price":   10,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-supply-conflict")
	})

	require.Equal(t, http.StatusConflict, resp.Code)
	require.Contains(t, resp.Body.String(), "订单号冲突")
}

func TestCreateAgentSupplyOrderReturnsConflictWhenOrderNoRetriesExhausted(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	withFixedSupplyOrderNo(t, "SUP-AGENT-CONFLICT")
	agent := models.Agent{
		AgentID:        "agent-portal-conflict",
		UserID:         "owner-portal-conflict",
		Name:           "Agent Portal",
		Status:         models.AgentStatusActive,
		DiscountRate:   100,
		Balance:        500,
		AuthorizedApps: models.StringArray{"app-portal-conflict"},
	}
	require.NoError(t, db.Create(&models.App{AppID: "app-portal-conflict", UserID: "owner-portal-conflict", Name: "App", Status: "active"}).Error)
	require.NoError(t, db.Create(&agent).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-portal-conflict", AppID: "app-portal-conflict", Name: "Month", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-AGENT-CONFLICT", UserID: "owner-portal-conflict", AppID: "app-portal-conflict", AgentID: "agent-portal-conflict", AgentName: "Agent Portal", ProductID: "product-portal-conflict", ProductName: "Month", ProductType: models.ProductTypeTime, Quantity: 1, TotalPrice: 10, Status: models.SupplyOrderStatusPending}).Error)

	resp := invokeJSONHandler(t, CreateAgentSupplyOrder, http.MethodPost, "/api/v1/agent/supply", map[string]any{
		"app_id":     "app-portal-conflict",
		"product_id": "product-portal-conflict",
		"quantity":   1,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &agent)
	})

	require.Equal(t, http.StatusConflict, resp.Code)
	require.Contains(t, resp.Body.String(), "订单号冲突")

	var storedAgent models.Agent
	require.NoError(t, db.Where("agent_id = ?", agent.AgentID).First(&storedAgent).Error)
	require.Equal(t, 500.0, storedAgent.Balance)
}
