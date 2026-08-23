/******************************************************************************
 *  File: internal/services/license_user_batch_service_test.go
 *  Description: Unit tests for license_user_batch_service module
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

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupLicenseUserBatchServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}))
	return db
}

func TestLicenseUserManagementServiceCreateLicenseUsersIsAtomic(t *testing.T) {
	db := setupLicenseUserBatchServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	require.NoError(t, db.Create(&models.App{AppID: "app-batch", UserID: "owner-batch", Name: "Batch"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{AppID: "app-batch", Username: "already-exists"}).Error)

	users, err := service.CreateLicenseUsers([]models.LicenseUser{
		{AppID: "app-batch", Username: "created-before-conflict", Status: models.UserStatusActive},
		{AppID: "app-batch", Username: "already-exists", Status: models.UserStatusActive},
	})
	require.ErrorIs(t, err, ErrLicenseUserManagementUsernameExists)
	require.Nil(t, users)

	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("username = ?", "created-before-conflict").Count(&count).Error)
	require.Zero(t, count)
}

func TestLicenseUserManagementServiceCreateLicenseUsersReturnsCreatedUsers(t *testing.T) {
	db := setupLicenseUserBatchServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	require.NoError(t, db.Create(&models.App{AppID: "app-batch-success", UserID: "owner-batch", Name: "Batch"}).Error)

	users, err := service.CreateLicenseUsers([]models.LicenseUser{
		{AppID: "app-batch-success", Username: "batch-a", Status: models.UserStatusActive},
		{AppID: "app-batch-success", Username: "batch-b", Status: models.UserStatusActive},
	})
	require.NoError(t, err)
	require.Len(t, users, 2)
	require.NotEmpty(t, users[0].UserID)
	require.NotEmpty(t, users[1].UserID)

	var count int64
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("app_id = ?", "app-batch-success").Count(&count).Error)
	require.Equal(t, int64(2), count)
}

func TestLicenseUserManagementServiceCreateLicenseUsersRejectsOversizedBatch(t *testing.T) {
	db := setupLicenseUserBatchServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	users := make([]models.LicenseUser, MaxLicenseUserBatchCreateCount+1)
	for i := range users {
		users[i] = models.LicenseUser{AppID: "app-batch-large", Username: "user-" + string(rune('a'+i%26))}
	}

	_, err := service.CreateLicenseUsers(users)
	require.ErrorIs(t, err, ErrLicenseUserManagementBatchTooLarge)
}
