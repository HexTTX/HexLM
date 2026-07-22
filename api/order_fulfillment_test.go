package api

import (
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestFUL011OrderStatusEndpointDeliversPaidOrderWithEntitlement(t *testing.T) {
	db := setupAPI006CacheScopeTestEnv(t)

	const (
		ownerID = "ful011-owner"
		appID   = "ful011-app"
		userID  = "ful011-user"
		orderID = "ful011-order"
	)
	require.NoError(t, db.AutoMigrate(&models.BalanceLog{}))
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  appID,
		UserID: ownerID,
		Name:   "FUL011 App",
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID:        userID,
		AppID:         appID,
		Username:      "ful011_user",
		Status:        models.UserStatusActive,
		BalanceTime:   10,
		BalancePoints: 3,
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:     orderID,
		OrderNo:     "FUL011-ORDER",
		AppID:       appID,
		UserID:      userID,
		Username:    "ful011_user",
		Status:      models.OrderStatusPaid,
		TimeValue:   7,
		PointsValue: 5,
	}).Error)

	response := invokeJSONHandler(t, UpdateOrderStatus, http.MethodPut, "/api/orders/"+orderID+"/status", map[string]any{
		"status":       models.OrderStatusDelivered,
		"admin_remark": "FUL011 manual delivery",
	}, withAPI006User(ownerID, gin.Param{Key: "id", Value: orderID}))
	require.Equal(t, http.StatusOK, response.Code)

	var storedOrder models.Order
	require.NoError(t, db.Where("order_id = ?", orderID).First(&storedOrder).Error)
	require.Equal(t, models.OrderStatusDelivered, storedOrder.Status)
	require.NotNil(t, storedOrder.DeliveredAt)
	require.Equal(t, "FUL011 manual delivery", storedOrder.AdminRemark)

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", userID, appID).First(&storedUser).Error)
	require.Equal(t, 17, storedUser.BalanceTime)
	require.Equal(t, 8, storedUser.BalancePoints)

	var balanceLog models.BalanceLog
	require.NoError(t, db.Where("related_type = ? AND related_id = ?", "order", orderID).First(&balanceLog).Error)
	require.Equal(t, models.BalanceLogTypeRecharge, balanceLog.Type)
	require.Equal(t, 7, balanceLog.TimeChange)
	require.Equal(t, 5, balanceLog.PointsChange)
}
