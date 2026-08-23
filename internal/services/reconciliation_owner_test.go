/******************************************************************************
 *  File: internal/services/reconciliation_owner_test.go
 *  Description: Unit tests for reconciliation_owner module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestReconcileSingleOrderForOwnerRejectsOrderFromAnotherApplication(t *testing.T) {
	db := setupReconciliationTestDB(t)
	require.NoError(t, db.Create(&models.App{AppID: "reconcile-owner-app", UserID: "owner-a", Name: "Owner app"}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID: "reconcile-owner-order", OrderNo: "RECONCILE-OWNER-ORDER", AppID: "reconcile-owner-app",
		Status: models.OrderStatusPending, CreatedAt: time.Now().Add(-time.Hour),
	}).Error)

	service := NewReconciliationService(db)
	result, err := service.ReconcileSingleOrderForOwner("owner-b", "RECONCILE-OWNER-ORDER")
	require.Nil(t, result)
	require.ErrorIs(t, err, ErrReconciliationOrderNotFound)
	require.Contains(t, err.Error(), "RECONCILE-OWNER-ORDER")
}
