/******************************************************************************
 *  File: api/supply_order_conflict_test.go
 *  Description: Unit tests for supply_order_conflict module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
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
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.App{}, &models.Product{}, &models.SupplyOrder{}, &models.BalanceLog{}, &models.Card{}, &models.AgentAuditRecord{}, &models.OperationLog{}, &models.Order{}, &models.RedeemCode{}))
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
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-supply-conflict", UserID: "owner-supply-conflict", Name: "Agent One", Status: models.AgentStatusActive, AuthorizedApps: models.StringArray{"app-supply-conflict"}, DiscountRate: 100, Balance: 500}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-supply-conflict", AppID: "app-supply-conflict", Name: "Manual", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10, Status: models.ProductStatusActive}).Error)
	require.NoError(t, db.Create(&models.SupplyOrder{OrderNo: "SUP-CONFLICT", UserID: "owner-supply-conflict", AppID: "app-supply-conflict", AgentID: "agent-supply-conflict", AgentName: "Agent One", ProductName: "Manual", ProductType: models.ProductTypeTime, Quantity: 1, TotalPrice: 10, Status: models.SupplyOrderStatusPending}).Error)

	resp := invokeJSONHandler(t, CreateSupplyOrder, http.MethodPost, "/api/v1/agents/supply", map[string]any{
		"app_id":       "app-supply-conflict",
		"agent_id":     "agent-supply-conflict",
		"product_id":   "product-supply-conflict",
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

func TestRepairSupplyOrderSnapshotFreezesSameAppProductAndAudits(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-snapshot-api", UserID: "owner-snapshot-api", Name: "App"}).Error)
	order := models.SupplyOrder{
		OrderNo:        "SUP-SNAPSHOT-API",
		UserID:         "owner-snapshot-api",
		AppID:          "app-snapshot-api",
		AgentID:        "agent-snapshot-api",
		AgentName:      "Agent",
		Quantity:       1,
		Status:         models.SupplyOrderStatusFailed,
		SnapshotStatus: models.SupplyOrderSnapshotManualReview,
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&[]models.Product{
		{ProductID: "product-snapshot-api", AppID: order.AppID, Name: "Two Rebinds", Type: models.ProductTypeUnbind, CardUsageType: models.CardUsageUnbind, UnbindQuota: 2, Status: models.ProductStatusActive},
		{ProductID: "product-snapshot-api-foreign", AppID: "app-other", Name: "Foreign", Type: models.ProductTypeTime, TimeValue: 43200, Status: models.ProductStatusActive},
	}).Error)

	foreign := invokeJSONHandler(t, RepairSupplyOrderSnapshot, http.MethodPost, "/api/v1/agents/supply/"+order.OrderNo+"/snapshot", map[string]any{
		"product_id": "product-snapshot-api-foreign",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", order.UserID)
		c.Params = gin.Params{{Key: "id", Value: order.OrderNo}}
	})
	require.Equal(t, http.StatusBadRequest, foreign.Code)

	valid := invokeJSONHandler(t, RepairSupplyOrderSnapshot, http.MethodPost, "/api/v1/agents/supply/"+order.OrderNo+"/snapshot", map[string]any{
		"product_id": "product-snapshot-api",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", order.UserID)
		c.Params = gin.Params{{Key: "id", Value: order.OrderNo}}
	})
	require.Equal(t, http.StatusOK, valid.Code)

	var stored models.SupplyOrder
	require.NoError(t, db.Where("order_id = ?", order.OrderNo).First(&stored).Error)
	require.Equal(t, models.SupplyOrderSnapshotReady, stored.SnapshotStatus)
	require.Equal(t, models.SupplyOrderSnapshotSourceAdminProduct, stored.SnapshotSource)
	require.Equal(t, models.CardUsageUnbind, stored.CardUsageType)
	require.Equal(t, 2, stored.UnbindQuota)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ? AND target_id = ?", "supply_order", "repair_snapshot", order.OrderNo).First(&log).Error)
	require.True(t, log.Success)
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
	require.NoError(t, db.Create(&models.Product{ProductID: "product-portal-conflict", AppID: "app-portal-conflict", Name: "Month", Type: models.ProductTypeTime, TimeValue: 43200, Price: 10, Status: models.ProductStatusActive}).Error)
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

func TestFUL017CreateSupplyOrderRejectsOversizedQuantity(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "app-ful017-admin", UserID: "owner-ful017-admin", Name: "App"}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: "agent-ful017-admin", UserID: "owner-ful017-admin", Name: "Agent", Status: models.AgentStatusActive, DiscountRate: 100, Balance: 2000}).Error)

	resp := invokeJSONHandler(t, CreateSupplyOrder, http.MethodPost, "/api/v1/agents/supply", map[string]any{
		"app_id":       "app-ful017-admin",
		"agent_id":     "agent-ful017-admin",
		"product_name": "Manual",
		"product_type": models.ProductTypeTime,
		"quantity":     1001,
		"unit_price":   1,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-ful017-admin")
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)

	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
}

func TestDeleteSupplyOrderRejectsCompensatedFailure(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	order := models.SupplyOrder{
		OrderNo:        "SUP-DELETE-COMPENSATED",
		UserID:         "owner-delete-compensated",
		AppID:          "app-delete-compensated",
		AgentID:        "agent-delete-compensated",
		Quantity:       1,
		TotalPrice:     0,
		Status:         models.SupplyOrderStatusFailed,
		AdminRemark:    "供货订单已取消并退款",
		SnapshotStatus: models.SupplyOrderSnapshotReady,
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Create(&models.BalanceLog{
		UserID:        order.UserID,
		AppID:         order.AppID,
		LicenseUserID: order.AgentID,
		Type:          models.BalanceLogTypeCompensate,
		MoneyChange:   0,
		RelatedType:   "supply_order_cancel",
		RelatedID:     order.OrderNo,
	}).Error)

	resp := invokeJSONHandler(t, DeleteSupplyOrder, http.MethodDelete, "/api/v1/agents/supply/"+order.OrderNo, nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", order.UserID)
		c.Params = gin.Params{{Key: "id", Value: order.OrderNo}}
	})
	require.Equal(t, http.StatusBadRequest, resp.Code)

	var preserved models.SupplyOrder
	require.NoError(t, db.Where("order_id = ?", order.OrderNo).First(&preserved).Error)
	require.Equal(t, models.SupplyOrderStatusFailed, preserved.Status)
}

func TestReviewFUL025CreateSupplyOrderRejectsOutOfScopeProducts(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	ownerID := "owner-ful025-api"
	appID := "app-ful025-api"
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: ownerID, Name: "App A"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-ful025-api-other", UserID: ownerID, Name: "App B"}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        "agent-ful025-api",
		UserID:         ownerID,
		Name:           "Agent FUL-025 API",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{appID},
		DiscountRate:   100,
		Balance:        500,
	}).Error)
	require.NoError(t, db.Create(&[]models.Product{
		{ProductID: "product-ful025-api-foreign", AppID: "app-ful025-api-other", Name: "Foreign", Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusActive},
		{ProductID: "product-ful025-api-inactive", AppID: appID, Name: "Inactive", Type: models.ProductTypeTime, Price: 30, Status: models.ProductStatusInactive},
	}).Error)

	for _, productID := range []string{"product-ful025-api-foreign", "product-ful025-api-inactive", "product-ful025-api-missing"} {
		resp := invokeJSONHandler(t, CreateSupplyOrder, http.MethodPost, "/api/v1/agents/supply", map[string]any{
			"app_id":       appID,
			"agent_id":     "agent-ful025-api",
			"product_id":   productID,
			"product_name": "Forged",
			"product_type": models.ProductTypePoints,
			"quantity":     1,
			"unit_price":   1,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", ownerID)
		})

		require.Equal(t, http.StatusBadRequest, resp.Code, productID)
		require.Contains(t, resp.Body.String(), "商品不存在或已下架", productID)
	}

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-ful025-api").First(&agent).Error)
	require.Equal(t, 500.0, agent.Balance)

	var orderCount, balanceLogCount, operationLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.NoError(t, db.Model(&models.OperationLog{}).Count(&operationLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
	require.Zero(t, operationLogCount)
}

func TestReviewFUL029CreateSupplyOrderRejectsUnauthorizedAgentApp(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	ownerID := "owner-ful029-api"
	unauthorizedAppID := "app-ful029-api-unauthorized"
	require.NoError(t, db.Create(&models.App{AppID: "app-ful029-api-authorized", UserID: ownerID, Name: "Authorized"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: unauthorizedAppID, UserID: ownerID, Name: "Unauthorized"}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        "agent-ful029-api",
		UserID:         ownerID,
		Name:           "Agent FUL-029 API",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{"app-ful029-api-authorized"},
		DiscountRate:   100,
		Balance:        500,
	}).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-ful029-api", AppID: unauthorizedAppID, Name: "Foreign", Type: models.ProductTypeTime, Price: 20, Status: models.ProductStatusActive}).Error)

	resp := invokeJSONHandler(t, CreateSupplyOrder, http.MethodPost, "/api/v1/agents/supply", map[string]any{
		"app_id":     unauthorizedAppID,
		"agent_id":   "agent-ful029-api",
		"product_id": "product-ful029-api",
		"quantity":   1,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", ownerID)
	})

	require.Equal(t, http.StatusForbidden, resp.Code)
	require.Contains(t, resp.Body.String(), "代理商无权操作此应用")

	var agent models.Agent
	require.NoError(t, db.Where("agent_id = ?", "agent-ful029-api").First(&agent).Error)
	require.Equal(t, 500.0, agent.Balance)
	var orderCount, balanceLogCount, operationLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.NoError(t, db.Model(&models.OperationLog{}).Count(&operationLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
	require.Zero(t, operationLogCount)
}

func TestFUL017CreateSupplyOrderValidatesQuantityBeforeAgentOrAppLookup(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)

	resp := invokeJSONHandler(t, CreateSupplyOrder, http.MethodPost, "/api/v1/agents/supply", map[string]any{
		"app_id":       "app-ful017-missing",
		"agent_id":     "agent-ful017-missing",
		"product_name": "Manual",
		"product_type": models.ProductTypeTime,
		"quantity":     1001,
		"unit_price":   1,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner-ful017-missing")
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Contains(t, resp.Body.String(), "供货数量必须在 1 到 1000 之间")

	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
}

func TestFUL017CreateAgentSupplyOrderRejectsOversizedQuantity(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	agent := models.Agent{
		AgentID:        "agent-ful017-portal",
		UserID:         "owner-ful017-portal",
		Name:           "Agent Portal",
		Status:         models.AgentStatusActive,
		DiscountRate:   100,
		Balance:        2000,
		AuthorizedApps: models.StringArray{"app-ful017-portal"},
	}
	require.NoError(t, db.Create(&models.App{AppID: "app-ful017-portal", UserID: "owner-ful017-portal", Name: "App", Status: "active"}).Error)
	require.NoError(t, db.Create(&agent).Error)
	require.NoError(t, db.Create(&models.Product{ProductID: "product-ful017-portal", AppID: "app-ful017-portal", Name: "Month", Type: models.ProductTypeTime, Price: 1, Status: models.ProductStatusActive}).Error)

	resp := invokeJSONHandler(t, CreateAgentSupplyOrder, http.MethodPost, "/api/v1/agent/supply", map[string]any{
		"app_id":     "app-ful017-portal",
		"product_id": "product-ful017-portal",
		"quantity":   1001,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &agent)
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)

	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
}

func TestFUL017CreateAgentSupplyOrderValidatesQuantityBeforeAppAuthorization(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	agent := &models.Agent{AgentID: "agent-ful017-unauthorized", UserID: "owner-ful017-unauthorized"}

	resp := invokeJSONHandler(t, CreateAgentSupplyOrder, http.MethodPost, "/api/v1/agent/supply", map[string]any{
		"app_id":     "app-ful017-unauthorized",
		"product_id": "product-ful017-unauthorized",
		"quantity":   1001,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", agent)
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Contains(t, resp.Body.String(), "供货数量必须在 1 到 1000 之间")

	var orderCount, balanceLogCount int64
	require.NoError(t, db.Model(&models.SupplyOrder{}).Count(&orderCount).Error)
	require.NoError(t, db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	require.Zero(t, orderCount)
	require.Zero(t, balanceLogCount)
}

func TestFUL017ProcessSupplyOrderRejectsOversizedOrderBeforeCardCodeGeneration(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	order := &models.SupplyOrder{
		OrderNo:     "SUP-FUL017-API",
		UserID:      "owner-ful017-process",
		AppID:       "app-ful017-process",
		AgentID:     "agent-ful017-process",
		AgentName:   "Agent",
		ProductName: "Month",
		ProductType: models.ProductTypeTime,
		Quantity:    1001,
		Status:      models.SupplyOrderStatusPending,
	}
	require.NoError(t, db.Create(order).Error)

	resp := invokeJSONHandler(t, ProcessSupplyOrder, http.MethodPost, "/api/v1/agents/supply/"+order.OrderNo+"/process", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", order.UserID)
		c.Params = gin.Params{{Key: "id", Value: order.OrderNo}}
	})

	require.Equal(t, http.StatusBadRequest, resp.Code)

	var cardCount, auditCount, successfulOperationLogCount int64
	require.NoError(t, db.Model(&models.Card{}).Count(&cardCount).Error)
	require.NoError(t, db.Model(&models.AgentAuditRecord{}).Count(&auditCount).Error)
	require.NoError(t, db.Model(&models.OperationLog{}).Where("success = ?", true).Count(&successfulOperationLogCount).Error)
	require.Zero(t, cardCount)
	require.Zero(t, auditCount)
	require.Zero(t, successfulOperationLogCount)
}
