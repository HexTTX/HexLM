/******************************************************************************
 *  File: api/order_app_scope_test.go
 *  Description: Unit tests for order_app_scope module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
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
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type ful005OrderAppScopeTestEnv struct {
	db       *gorm.DB
	ownerID  string
	appA     models.App
	appB     models.App
	productA models.Product
	productB models.Product
	userA    models.LicenseUser
	userB    models.LicenseUser
}

func setupFUL005OrderAppScopeTestEnv(t *testing.T) *ful005OrderAppScopeTestEnv {
	t.Helper()

	oldDB := core.DB
	oldCoreCache := core.Cache
	oldGlobalCache := kit.GlobalCache
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	oldGinMode := gin.Mode()
	var db *gorm.DB

	t.Cleanup(func() {
		defer func() {
			core.DB = oldDB
			core.Cache = oldCoreCache
			kit.GlobalCache = oldGlobalCache
			kit.Logger = oldLogger
			kit.SugaredLogger = oldSugaredLogger
			gin.SetMode(oldGinMode)
		}()

		if db != nil {
			sqlDB, err := db.DB()
			if err != nil {
				t.Errorf("get FUL005 test database handle: %v", err)
			} else if err := sqlDB.Close(); err != nil {
				t.Errorf("close FUL005 test database: %v", err)
			}
		}
	})

	gin.SetMode(gin.TestMode)
	core.Cache = nil
	kit.GlobalCache = nil
	require.NoError(t, kit.InitLogger("", "error", false))

	var err error
	db, err = gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Product{},
		&models.LicenseUser{},
		&models.Order{},
		&models.BalanceLog{},
		&models.OperationLog{},
	))
	core.DB = db

	env := &ful005OrderAppScopeTestEnv{
		db:      db,
		ownerID: "owner-ful005",
		appA: models.App{
			AppID:  "app-ful005-a",
			UserID: "owner-ful005",
			Name:   "FUL005 App A",
			Status: "active",
		},
		appB: models.App{
			AppID:  "app-ful005-b",
			UserID: "owner-ful005",
			Name:   "FUL005 App B",
			Status: "active",
		},
		productA: models.Product{
			ProductID: "product-ful005-a",
			AppID:     "app-ful005-a",
			Name:      "FUL005 Product A",
			Type:      models.ProductTypeTime,
			TimeValue: 3,
			Price:     10,
			Stock:     29,
			Sold:      3,
			Status:    models.ProductStatusActive,
		},
		productB: models.Product{
			ProductID: "product-ful005-b",
			AppID:     "app-ful005-b",
			Name:      "FUL005 Product B",
			Type:      models.ProductTypeTime,
			TimeValue: 5,
			Price:     20,
			Stock:     17,
			Sold:      5,
			Status:    models.ProductStatusActive,
		},
		userA: models.LicenseUser{
			UserID:        "user-ful005-a",
			AppID:         "app-ful005-a",
			Username:      "ful005_user_a",
			Status:        models.UserStatusActive,
			BalanceTime:   11,
			BalancePoints: 2,
		},
		userB: models.LicenseUser{
			UserID:        "user-ful005-b",
			AppID:         "app-ful005-b",
			Username:      "ful005_user_b",
			Status:        models.UserStatusActive,
			BalanceTime:   17,
			BalancePoints: 4,
		},
	}

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&env.appA).Error)
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&env.appB).Error)
	require.NoError(t, db.Create(&env.productA).Error)
	require.NoError(t, db.Create(&env.productB).Error)
	require.NoError(t, db.Create(&env.userA).Error)
	require.NoError(t, db.Create(&env.userB).Error)

	return env
}

func assertFUL005CreateOrderRejectedWithoutSideEffects(t *testing.T, env *ful005OrderAppScopeTestEnv) {
	t.Helper()

	var orderCount int64
	require.NoError(t, env.db.Model(&models.Order{}).Count(&orderCount).Error)
	assert.Zero(t, orderCount, "rejected request must not create an order")

	for _, expectedUser := range []models.LicenseUser{env.userA, env.userB} {
		var actualUser models.LicenseUser
		require.NoError(t, env.db.Where("user_id = ? AND app_id = ?", expectedUser.UserID, expectedUser.AppID).First(&actualUser).Error)
		assert.Equal(t, expectedUser.BalanceTime, actualUser.BalanceTime, "rejected request must not change time balance for %s", expectedUser.UserID)
		assert.Equal(t, expectedUser.BalancePoints, actualUser.BalancePoints, "rejected request must not change points balance for %s", expectedUser.UserID)
		assert.Equal(t, expectedUser.Username, actualUser.Username, "rejected request must not change username for %s", expectedUser.UserID)
		assert.Equal(t, expectedUser.Status, actualUser.Status, "rejected request must not change status for %s", expectedUser.UserID)
	}

	for _, expectedProduct := range []models.Product{env.productA, env.productB} {
		var actualProduct models.Product
		require.NoError(t, env.db.Where("product_id = ?", expectedProduct.ProductID).First(&actualProduct).Error)
		assert.Equal(t, expectedProduct.AppID, actualProduct.AppID, "rejected request must not change product app for %s", expectedProduct.ProductID)
		assert.Equal(t, expectedProduct.Stock, actualProduct.Stock, "rejected request must not change stock for %s", expectedProduct.ProductID)
		assert.Equal(t, expectedProduct.Sold, actualProduct.Sold, "rejected request must not change sold count for %s", expectedProduct.ProductID)
		assert.Equal(t, expectedProduct.Status, actualProduct.Status, "rejected request must not change status for %s", expectedProduct.ProductID)
	}

	for _, expectedApp := range []models.App{env.appA, env.appB} {
		var actualApp models.App
		require.NoError(t, env.db.Session(&gorm.Session{SkipHooks: true}).Where("app_id = ?", expectedApp.AppID).First(&actualApp).Error)
		assert.Equal(t, expectedApp.AppID, actualApp.AppID)
		assert.Equal(t, expectedApp.UserID, actualApp.UserID, "rejected request must not change owner for %s", expectedApp.AppID)
		assert.Equal(t, expectedApp.Name, actualApp.Name, "rejected request must not change name for %s", expectedApp.AppID)
		assert.Equal(t, expectedApp.Status, actualApp.Status, "rejected request must not change status for %s", expectedApp.AppID)
	}

	var balanceLogCount int64
	require.NoError(t, env.db.Model(&models.BalanceLog{}).Count(&balanceLogCount).Error)
	assert.Zero(t, balanceLogCount, "rejected request must not create any balance logs")

	var successfulAuditCount int64
	require.NoError(t, env.db.Model(&models.OperationLog{}).Where("success = ?", true).Count(&successfulAuditCount).Error)
	assert.Zero(t, successfulAuditCount, "rejected request must not create successful operation logs")
}

func TestFUL005CreateOrderRejectsOutOfScopeReferences(t *testing.T) {
	tests := []struct {
		name    string
		request func(*ful005OrderAppScopeTestEnv) map[string]any
	}{
		{
			name: "cross_app_product",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{
					"app_id":     env.appA.AppID,
					"product_id": env.productB.ProductID,
					"user_id":    env.userA.UserID,
				}
			},
		},
		{
			name: "cross_app_user_with_forged_username",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{
					"app_id":     env.appA.AppID,
					"product_id": env.productA.ProductID,
					"user_id":    env.userB.UserID,
					"username":   "forged-app-a-username",
				}
			},
		},
		{
			name: "unknown_product",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{
					"app_id":     env.appA.AppID,
					"product_id": "missing-product-ful005",
					"user_id":    env.userA.UserID,
				}
			},
		},
		{
			name: "unknown_user",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{
					"app_id":     env.appA.AppID,
					"product_id": env.productA.ProductID,
					"user_id":    "missing-user-ful005",
					"username":   "forged-missing-user",
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := setupFUL005OrderAppScopeTestEnv(t)
			resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", tt.request(env), func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", env.ownerID)
			})

			assert.Equal(t, http.StatusBadRequest, resp.Code)
			assertFUL005CreateOrderRejectedWithoutSideEffects(t, env)
		})
	}
}

func TestFUL005CreateOrderPreservesOptionalReferenceBehavior(t *testing.T) {
	t.Run("manual_product_without_product_id", func(t *testing.T) {
		env := setupFUL005OrderAppScopeTestEnv(t)
		resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
			"app_id":       env.appA.AppID,
			"user_id":      env.userA.UserID,
			"product_name": "FUL005 Manual Product",
			"product_type": models.ProductTypeCombo,
			"time_value":   9,
			"points_value": 6,
			"quantity":     1,
			"unit_price":   12.5,
			"total_amount": 12.5,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", env.ownerID)
		})

		require.Equal(t, http.StatusOK, resp.Code)
		var orderCount int64
		require.NoError(t, env.db.Model(&models.Order{}).Count(&orderCount).Error)
		require.Equal(t, int64(1), orderCount)
		var order models.Order
		require.NoError(t, env.db.Where("app_id = ?", env.appA.AppID).First(&order).Error)
		assert.Empty(t, order.ProductID)
		assert.Equal(t, env.userA.UserID, order.UserID)
		assert.Equal(t, "FUL005 Manual Product", order.ProductName)
		assert.Equal(t, models.ProductTypeCombo, order.ProductType)
		assert.Equal(t, 9, order.TimeValue)
		assert.Equal(t, 6, order.PointsValue)
	})

	t.Run("product_order_without_user_id", func(t *testing.T) {
		env := setupFUL005OrderAppScopeTestEnv(t)
		resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
			"app_id":     env.appA.AppID,
			"product_id": env.productA.ProductID,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", env.ownerID)
		})

		require.Equal(t, http.StatusOK, resp.Code)
		var orderCount int64
		require.NoError(t, env.db.Model(&models.Order{}).Count(&orderCount).Error)
		require.Equal(t, int64(1), orderCount)
		var order models.Order
		require.NoError(t, env.db.Where("app_id = ?", env.appA.AppID).First(&order).Error)
		assert.Equal(t, env.productA.ProductID, order.ProductID)
		assert.Empty(t, order.UserID)
		assert.Equal(t, env.productA.Name, order.ProductName)
		assert.Equal(t, env.productA.TimeValue, order.TimeValue)
	})

	t.Run("user_id_controls_username", func(t *testing.T) {
		env := setupFUL005OrderAppScopeTestEnv(t)
		const explicitUsername = "ful005_explicit_username"
		resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
			"app_id":     env.appA.AppID,
			"product_id": env.productA.ProductID,
			"user_id":    env.userA.UserID,
			"username":   explicitUsername,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", env.ownerID)
		})

		require.Equal(t, http.StatusOK, resp.Code)
		var orderCount int64
		require.NoError(t, env.db.Model(&models.Order{}).Count(&orderCount).Error)
		require.Equal(t, int64(1), orderCount)

		var order models.Order
		require.NoError(t, env.db.First(&order).Error)
		assert.Equal(t, env.appA.AppID, order.AppID)
		assert.Equal(t, env.productA.ProductID, order.ProductID)
		assert.Equal(t, env.userA.UserID, order.UserID)
		assert.Equal(t, env.userA.Username, order.Username)

		var successfulLogs []models.OperationLog
		require.NoError(t, env.db.Where("success = ?", true).Find(&successfulLogs).Error)
		require.Len(t, successfulLogs, 1)
		assert.Equal(t, "order", successfulLogs[0].Module)
		assert.Equal(t, "create", successfulLogs[0].Action)
		assert.Equal(t, env.appA.AppID, successfulLogs[0].AppID)
	})
}

func TestCreateOrderRejectsUnsafeOrForgedAmounts(t *testing.T) {
	tests := []struct {
		name    string
		request func(*ful005OrderAppScopeTestEnv) map[string]any
	}{
		{
			name: "negative quantity",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{"app_id": env.appA.AppID, "product_id": env.productA.ProductID, "quantity": -1}
			},
		},
		{
			name: "fractional quantity",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{"app_id": env.appA.AppID, "product_id": env.productA.ProductID, "quantity": 1.5}
			},
		},
		{
			name: "negative unit price",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{"app_id": env.appA.AppID, "product_id": env.productA.ProductID, "unit_price": -1}
			},
		},
		{
			name: "forged product price",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{"app_id": env.appA.AppID, "product_id": env.productA.ProductID, "unit_price": 99}
			},
		},
		{
			name: "mismatched total",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{"app_id": env.appA.AppID, "product_id": env.productA.ProductID, "total_amount": 9}
			},
		},
		{
			name: "explicit zero total",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{"app_id": env.appA.AppID, "product_id": env.productA.ProductID, "total_amount": 0}
			},
		},
		{
			name: "amount outside portable storage range",
			request: func(env *ful005OrderAppScopeTestEnv) map[string]any {
				return map[string]any{"app_id": env.appA.AppID, "product_name": "Manual Product", "product_type": models.ProductTypeTime, "unit_price": 100000000}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := setupFUL005OrderAppScopeTestEnv(t)
			resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", tt.request(env), func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", env.ownerID)
			})
			require.Equal(t, http.StatusBadRequest, resp.Code)
			assertFUL005CreateOrderRejectedWithoutSideEffects(t, env)
		})
	}
}

func TestCreateOrderPersistsCanonicalServerCalculatedAmount(t *testing.T) {
	env := setupFUL005OrderAppScopeTestEnv(t)
	resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
		"app_id":     env.appA.AppID,
		"product_id": env.productA.ProductID,
		"quantity":   2,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", env.ownerID)
	})
	require.Equal(t, http.StatusOK, resp.Code)

	var order models.Order
	require.NoError(t, env.db.Where("app_id = ?", env.appA.AppID).First(&order).Error)
	assert.Equal(t, 2.0, order.Quantity)
	assert.Equal(t, 10.0, order.UnitPrice)
	assert.Equal(t, 20.0, order.TotalAmount)
	assert.Equal(t, int64(2000), order.TotalAmountMinor)
	assert.Equal(t, "CNY", order.Currency)
}

func TestCreateOrderAcceptsCanonicalExplicitAmounts(t *testing.T) {
	env := setupFUL005OrderAppScopeTestEnv(t)
	resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
		"app_id":       env.appA.AppID,
		"product_id":   env.productA.ProductID,
		"quantity":     2,
		"unit_price":   10.0,
		"total_amount": 20.0,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", env.ownerID)
	})
	require.Equal(t, http.StatusOK, resp.Code)

	var order models.Order
	require.NoError(t, env.db.Where("app_id = ?", env.appA.AppID).First(&order).Error)
	assert.Equal(t, 2.0, order.Quantity)
	assert.Equal(t, 10.0, order.UnitPrice)
	assert.Equal(t, 20.0, order.TotalAmount)
	assert.Equal(t, int64(2000), order.TotalAmountMinor)
	assert.Equal(t, "CNY", order.Currency)
}

func TestCreateOrderUsesUsernameFromAuthorizedUserID(t *testing.T) {
	env := setupFUL005OrderAppScopeTestEnv(t)
	secondUser := models.LicenseUser{
		UserID:   "user-ful005-a-second",
		AppID:    env.appA.AppID,
		Username: "ful005_user_a_second",
		Status:   models.UserStatusActive,
	}
	require.NoError(t, env.db.Create(&secondUser).Error)

	resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
		"app_id":     env.appA.AppID,
		"product_id": env.productA.ProductID,
		"user_id":    env.userA.UserID,
		"username":   secondUser.Username,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", env.ownerID)
	})
	require.Equal(t, http.StatusOK, resp.Code)

	var order models.Order
	require.NoError(t, env.db.Where("app_id = ?", env.appA.AppID).First(&order).Error)
	assert.Equal(t, env.userA.UserID, order.UserID)
	assert.Equal(t, env.userA.Username, order.Username)
}

func TestValidateManualOrderAmountsRejectsNonFiniteInputs(t *testing.T) {
	for _, req := range []CreateOrderRequest{
		{Quantity: float64Pointer(math.NaN())},
		{Quantity: float64Pointer(math.Inf(1))},
		{UnitPrice: float64Pointer(math.Inf(1))},
		{TotalAmount: float64Pointer(math.NaN())},
	} {
		_, _, _, _, err := validateManualOrderAmounts(&req, nil)
		require.Error(t, err)
	}
}

func float64Pointer(value float64) *float64 {
	return &value
}

func TestFUL005CreateOrderNormalizesPermanentEntitlements(t *testing.T) {
	t.Run("rejects permanent manual non-time order", func(t *testing.T) {
		env := setupFUL005OrderAppScopeTestEnv(t)
		resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
			"app_id":       env.appA.AppID,
			"product_name": "Invalid permanent points",
			"product_type": models.ProductTypePoints,
			"is_permanent": true,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", env.ownerID)
		})

		require.Equal(t, http.StatusBadRequest, resp.Code)
		assertFUL005CreateOrderRejectedWithoutSideEffects(t, env)
	})

	t.Run("uses the permanent product snapshot", func(t *testing.T) {
		env := setupFUL005OrderAppScopeTestEnv(t)
		require.NoError(t, env.db.Model(&models.Product{}).
			Where("product_id = ?", env.productA.ProductID).
			Updates(map[string]any{
				"name":         "FUL005 Permanent Product",
				"time_value":   0,
				"points_value": 0,
				"is_permanent": true,
			}).Error)

		resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
			"app_id":       env.appA.AppID,
			"product_id":   env.productA.ProductID,
			"product_name": "Overridden name",
			"product_type": models.ProductTypePoints,
			"time_value":   1440,
			"points_value": 10,
			"is_permanent": false,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", env.ownerID)
		})

		require.Equal(t, http.StatusOK, resp.Code)
		var order models.Order
		require.NoError(t, env.db.Where("product_id = ?", env.productA.ProductID).First(&order).Error)
		assert.Equal(t, "FUL005 Permanent Product", order.ProductName)
		assert.Equal(t, models.ProductTypeTime, order.ProductType)
		assert.Zero(t, order.TimeValue)
		assert.Zero(t, order.PointsValue)
		assert.True(t, order.IsPermanent)
	})
}

func TestFUL005CreateOrderReturnsInternalServerErrorForReferenceLookupFailure(t *testing.T) {
	tests := []struct {
		name         string
		table        string
		callbackName string
		errorMessage string
	}{
		{
			name:         "product_lookup_failure",
			table:        "products",
			callbackName: "ful005:product_lookup_failure",
			errorMessage: "FUL005 product lookup infrastructure failure",
		},
		{
			name:         "license_user_lookup_failure",
			table:        "license_users",
			callbackName: "ful005:license_user_lookup_failure",
			errorMessage: "FUL005 license user lookup infrastructure failure",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := setupFUL005OrderAppScopeTestEnv(t)
			injected := false
			injectedErr := errors.New(tt.errorMessage)
			require.NoError(t, env.db.Callback().Query().Before("gorm:query").Register(tt.callbackName, func(tx *gorm.DB) {
				if !injected && tx.Statement != nil && tx.Statement.Table == tt.table {
					injected = true
					_ = tx.AddError(injectedErr)
				}
			}))
			t.Cleanup(func() {
				if err := env.db.Callback().Query().Remove(tt.callbackName); err != nil {
					t.Errorf("remove FUL005 query callback %q: %v", tt.callbackName, err)
				}
			})

			resp := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
				"app_id":     env.appA.AppID,
				"product_id": env.productA.ProductID,
				"user_id":    env.userA.UserID,
				"username":   "ful005_explicit_username",
			}, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", env.ownerID)
			})

			assert.True(t, injected, "test callback must inject the reference lookup failure")
			assert.Equal(t, http.StatusInternalServerError, resp.Code)
			assert.NotContains(t, resp.Body.String(), injectedErr.Error())
			assertFUL005CreateOrderRejectedWithoutSideEffects(t, env)
		})
	}
}

func TestFUL023CreateOrderRejectsNonPendingInitialStatuses(t *testing.T) {
	statuses := []string{
		models.OrderStatusPaid,
		models.OrderStatusRecharging,
		models.OrderStatusDelivered,
		models.OrderStatusCompleted,
		models.OrderStatusRefunding,
		models.OrderStatusRefunded,
		models.OrderStatusRefundFailed,
		models.OrderStatusCancelled,
		"unknown",
	}

	for _, status := range statuses {
		t.Run(status, func(t *testing.T) {
			env := setupFUL005OrderAppScopeTestEnv(t)
			response := invokeJSONHandler(t, CreateOrder, http.MethodPost, "/api/v1/orders", map[string]any{
				"app_id": env.appA.AppID,
				"status": status,
			}, func(c *gin.Context, _ *http.Request) {
				c.Set("user_id", env.ownerID)
			})

			assert.Equal(t, http.StatusBadRequest, response.Code)
			assert.Contains(t, response.Body.String(), models.OrderStatusPending)
			assertFUL005CreateOrderRejectedWithoutSideEffects(t, env)
		})
	}
}
