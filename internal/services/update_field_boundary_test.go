/******************************************************************************
 *  File: internal/services/update_field_boundary_test.go
 *  Description: Unit tests for update_field_boundary module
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

package services

import (
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUpdateFieldBoundaryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.CloudFunction{}))
	return db
}

func TestAPI003ServiceUpdatesRejectProtectedFields(t *testing.T) {
	db := setupUpdateFieldBoundaryTestDB(t)
	cloudFunction := &models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "fn", Status: "active"}
	require.NoError(t, db.Create(cloudFunction).Error)

	cloudService := NewCloudManagementService(db)

	_, err := cloudService.UpdateCloudFunction(cloudFunction, map[string]interface{}{"app_id": "app-victim"})
	require.Error(t, err)
	_, err = cloudService.UpdateCloudFunction(cloudFunction, map[string]interface{}{"user_id": "other-owner"})
	require.Error(t, err)

	var storedFunction models.CloudFunction
	require.NoError(t, db.First(&storedFunction, "id = ?", cloudFunction.ID).Error)
	require.Equal(t, "app-owner", storedFunction.AppID)
	require.Equal(t, "owner", storedFunction.UserID)
}
