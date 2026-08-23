/******************************************************************************
 *  File: api/client_deduct_test.go
 *  Description: Unit tests for client_deduct module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClientDeductPointsRejectsInsufficientBalanceWithoutUpdatingUser(t *testing.T) {
	db, app, user, session := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientDeductPoints, http.MethodPost, "/client/deduct", map[string]any{
		"points": 99,
		"reason": "too-many-points",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
		c.Set("user", &user)
		c.Set("session", &session)
	})

	assertBusinessError(t, resp, kit.CodeInsufficientBalance, "余额不足")

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.Equal(t, 10, storedUser.BalancePoints)
}

func TestClientDeductPointsRejectsMissingSessionContext(t *testing.T) {
	_, app, _, _ := setupClientSessionTestEnv(t)

	resp := invokeJSONHandler(t, ClientDeductPoints, http.MethodPost, "/client/deduct", map[string]any{
		"points": 1,
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	assertBusinessError(t, resp, kit.CodeUserNotLogin, "用户未登录")
}
