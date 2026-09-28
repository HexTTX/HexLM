/******************************************************************************
 *  File: api/supply_order_handler_coverage_test.go
 *  Description: Supplementary coverage tests for supply_order_handler
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"net/http/httptest"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSupplyOrderHandlersListStatsAndReadOwnedOrders(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	ownerID := "supply-handler-owner"
	appID := "supply-handler-app"
	agentID := "supply-handler-agent"
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: ownerID, Name: "Supply App"}).Error)
	require.NoError(t, db.Create(&models.Agent{AgentID: agentID, UserID: ownerID, Name: "Supply Agent", Status: models.AgentStatusActive}).Error)
	require.NoError(t, db.Create([]models.SupplyOrder{
		{OrderNo: "SUP-HANDLER-1", UserID: ownerID, AppID: appID, AgentID: agentID, AgentName: "Supply Agent", Quantity: 2, UnitPrice: 5, TotalPrice: 10, Status: models.SupplyOrderStatusPending},
		{OrderNo: "SUP-HANDLER-2", UserID: ownerID, AppID: appID, AgentID: agentID, AgentName: "Supply Agent", Quantity: 1, UnitPrice: 7, TotalPrice: 7, Status: models.SupplyOrderStatusCompleted},
	}).Error)

	invoke := func(handler gin.HandlerFunc, method, path string, id string) *httptest.ResponseRecorder {
		return invokeJSONHandler(t, handler, method, path, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", ownerID)
			if id != "" {
				c.Params = gin.Params{{Key: "id", Value: id}}
			}
		})
	}
	response := invoke(GetSupplyOrders, http.MethodGet, "/supply/orders?app_id="+appID+"&status=pending&page=0&page_size=200", "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["total"])
	response = invoke(GetSupplyOrderStats, http.MethodGet, "/supply/orders/stats?app_id="+appID, "")
	require.Equal(t, http.StatusOK, response.Code)
	stats := decodeJSONBody(t, response)
	require.Equal(t, float64(2), stats["total"])
	require.Equal(t, float64(1), stats["pending"])
	response = invoke(GetSupplyOrder, http.MethodGet, "/supply/orders/SUP-HANDLER-1", "SUP-HANDLER-1")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "SUP-HANDLER-1", decodeJSONBody(t, response)["order_no"])
	response = invoke(GetSupplyOrder, http.MethodGet, "/supply/orders/missing", "missing")
	require.Equal(t, http.StatusNotFound, response.Code)
}

func TestSupplyOrderHandlersRejectInvalidLifecycleRequests(t *testing.T) {
	db := setupSupplyOrderConflictAPITest(t)
	ownerID := "supply-lifecycle-owner"
	appID := "supply-lifecycle-app"
	require.NoError(t, db.Create(&models.App{AppID: appID, UserID: ownerID, Name: "Lifecycle"}).Error)
	for _, order := range []models.SupplyOrder{
		{OrderNo: "SUP-LIFECYCLE-PROCESSING", UserID: ownerID, AppID: appID, AgentID: "agent", Quantity: 1, Status: models.SupplyOrderStatusProcessing},
		{OrderNo: "SUP-LIFECYCLE-REVIEW", UserID: ownerID, AppID: appID, AgentID: "agent", Quantity: 1, Status: models.SupplyOrderStatusPending, SnapshotStatus: models.SupplyOrderSnapshotManualReview},
	} {
		require.NoError(t, db.Create(&order).Error)
	}
	invoke := func(handler gin.HandlerFunc, path, id string) *httptest.ResponseRecorder {
		return invokeJSONHandler(t, handler, http.MethodPost, path, nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", ownerID)
			c.Params = gin.Params{{Key: "id", Value: id}}
		})
	}
	response := invoke(ProcessSupplyOrder, "/supply/orders/SUP-LIFECYCLE-PROCESSING/process", "SUP-LIFECYCLE-PROCESSING")
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invoke(ProcessSupplyOrder, "/supply/orders/SUP-LIFECYCLE-REVIEW/process", "SUP-LIFECYCLE-REVIEW")
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invoke(CancelSupplyOrder, "/supply/orders/SUP-LIFECYCLE-PROCESSING/cancel", "SUP-LIFECYCLE-PROCESSING")
	require.Equal(t, http.StatusBadRequest, response.Code)

	for _, order := range []*models.SupplyOrder{
		{Status: models.SupplyOrderStatusPending, SnapshotStatus: models.SupplyOrderSnapshotReady, Quantity: 1, ProductType: models.ProductTypeTime, TimeValue: 60},
		{Status: models.SupplyOrderStatusCompleted, SnapshotStatus: models.SupplyOrderSnapshotReady, Quantity: 1},
		{Status: models.SupplyOrderStatusPending, SnapshotStatus: models.SupplyOrderSnapshotManualReview, Quantity: 1},
		{Status: models.SupplyOrderStatusPending, SnapshotStatus: models.SupplyOrderSnapshotReady, Quantity: 0},
	} {
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		require.False(t, validateProcessSupplyOrder(c, order))
		require.Equal(t, http.StatusBadRequest, response.Code)
	}
}
