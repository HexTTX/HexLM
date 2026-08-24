/******************************************************************************
 *  File: api/order_handler_coverage_test.go
 *  Description: Coverage tests for order list and management handlers
 ******************************************************************************/

package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestOrderHandlersCoverListAndDetailBoundaries(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	const ownerID = "order-handler-coverage-owner"
	const appID = "order-handler-coverage-app"
	const orderID = "order-handler-coverage-order"

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  appID,
		UserID: ownerID,
		Name:   "Order handler coverage app",
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: orderID,
		OrderNo: "ORDER-HANDLER-COVERAGE",
		AppID:   appID,
		Status:  models.OrderStatusPending,
	}).Error)

	listResponse := invokeJSONHandler(t, GetOrders, http.MethodGet, "/api/orders?page=0&page_size=200", nil, withAPI006User(ownerID))
	require.Equal(t, http.StatusOK, listResponse.Code)
	var list OrderListResponse
	require.NoError(t, json.Unmarshal(listResponse.Body.Bytes(), &list))
	require.Equal(t, int64(1), list.Total)
	require.Len(t, list.Items, 1)

	missingResponse := invokeJSONHandler(t, GetOrder, http.MethodGet, "/api/orders/missing", nil, withAPI006User(ownerID, gin.Param{Key: "id", Value: "missing"}))
	require.Equal(t, http.StatusNotFound, missingResponse.Code)

	foreignResponse := invokeJSONHandler(t, GetOrder, http.MethodGet, "/api/orders/"+orderID, nil, withAPI006User("different-owner", gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusForbidden, foreignResponse.Code)

	detailResponse := invokeJSONHandler(t, GetOrder, http.MethodGet, "/api/orders/"+orderID, nil, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, detailResponse.Code)
}

func TestOrderHandlersCoverRemarkDeleteAndDeliveryBoundaries(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)
	const ownerID = "order-handler-write-owner"
	const appID = "order-handler-write-app"
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  appID,
		UserID: ownerID,
		Name:   "Order handler write app",
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "order-handler-paid",
		OrderNo: "ORDER-HANDLER-PAID",
		AppID:   appID,
		Status:  models.OrderStatusPaid,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "order-handler-pending",
		OrderNo: "ORDER-HANDLER-PENDING",
		AppID:   appID,
		Status:  models.OrderStatusPending,
	}).Error)

	invalidRemark := invokeJSONHandler(t, UpdateOrderRemark, http.MethodPut, "/api/orders/order-handler-paid/remark", []byte("{"), withAPI006User(ownerID, gin.Param{Key: "id", Value: "order-handler-paid"}))
	require.Equal(t, http.StatusBadRequest, invalidRemark.Code)

	remarkResponse := invokeJSONHandler(t, UpdateOrderRemark, http.MethodPut, "/api/orders/order-handler-paid/remark", map[string]any{"admin_remark": "review later"}, withAPI006User(ownerID, gin.Param{Key: "id", Value: "order-handler-paid"}))
	require.Equal(t, http.StatusOK, remarkResponse.Code)
	var paid models.Order
	require.NoError(t, db.First(&paid, "order_id = ?", "order-handler-paid").Error)
	require.Equal(t, "review later", paid.AdminRemark)

	deletePaid := invokeJSONHandler(t, DeleteOrder, http.MethodDelete, "/api/orders/order-handler-paid", nil, withAPI006User(ownerID, gin.Param{Key: "id", Value: "order-handler-paid"}))
	require.Equal(t, http.StatusBadRequest, deletePaid.Code)

	missingDelete := invokeJSONHandler(t, DeleteOrder, http.MethodDelete, "/api/orders/missing", nil, withAPI006User(ownerID, gin.Param{Key: "id", Value: "missing"}))
	require.Equal(t, http.StatusNotFound, missingDelete.Code)

	foreignDelivery := invokeJSONHandler(t, DeliverOrder, http.MethodPost, "/api/orders/order-handler-pending/deliver", nil, withAPI006User("different-owner", gin.Param{Key: "id", Value: "order-handler-pending"}))
	require.Equal(t, http.StatusForbidden, foreignDelivery.Code)

	deliverPending := invokeJSONHandler(t, DeliverOrder, http.MethodPost, "/api/orders/order-handler-pending/deliver", nil, withAPI006User(ownerID, gin.Param{Key: "id", Value: "order-handler-pending"}))
	require.Equal(t, http.StatusBadRequest, deliverPending.Code)

	deletePending := invokeJSONHandler(t, DeleteOrder, http.MethodDelete, "/api/orders/order-handler-pending", nil, withAPI006User(ownerID, gin.Param{Key: "id", Value: "order-handler-pending"}))
	require.Equal(t, http.StatusOK, deletePending.Code)

	missingDelivery := invokeJSONHandler(t, DeliverOrder, http.MethodPost, "/api/orders/missing/deliver", nil, withAPI006User(ownerID, gin.Param{Key: "id", Value: "missing"}))
	require.Equal(t, http.StatusNotFound, missingDelivery.Code)
}
