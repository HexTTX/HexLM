/******************************************************************************
 *  File: internal/services/license_user_management_service_test.go
 *  Description: Unit tests for license_user_management_service module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupLicenseUserManagementServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.LicenseUser{}, &models.Session{}, &models.UserStorage{}, &models.BalanceLog{}))
	return db
}

func seedLicenseUserManagementApp(t *testing.T, db *gorm.DB, appID, ownerID, billingMode string) {
	t.Helper()
	require.NoError(t, db.Create(&models.App{
		AppID:       appID,
		UserID:      ownerID,
		Name:        appID,
		BillingMode: billingMode,
		Status:      "active",
	}).Error)
}

func TestLicenseUserManagementServiceGrantTrialIsAtomicAndLedgered(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	user := models.LicenseUser{UserID: "trial-user", AppID: "app-trial", Username: "trial", Status: models.UserStatusExpired, BalanceTime: 5, BalancePoints: 2}
	require.NoError(t, db.Create(&user).Error)

	updated, err := service.GrantTrial(&user, 30, 8, "admin-1", "welcome trial")
	require.NoError(t, err)
	require.Equal(t, 35, updated.BalanceTime)
	require.Equal(t, 10, updated.BalancePoints)
	require.Equal(t, models.UserStatusActive, updated.Status)
	require.True(t, updated.TrialUsed)

	var log models.BalanceLog
	require.NoError(t, db.Where("license_user_id = ?", user.UserID).First(&log).Error)
	require.Equal(t, models.BalanceLogTypeAdmin, log.Type)
	require.Equal(t, 5, log.BeforeTime)
	require.Equal(t, 35, log.AfterTime)
	require.Equal(t, 2, log.BeforePoints)
	require.Equal(t, 10, log.AfterPoints)
	require.Equal(t, "trial", log.RelatedType)
	require.Equal(t, "admin-1", log.UserID)
	require.Equal(t, "welcome trial", log.Remark)
}

func TestLicenseUserManagementServiceGrantTrialRejectsEmptyValues(t *testing.T) {
	service := NewLicenseUserManagementService(setupLicenseUserManagementServiceTestDB(t))
	_, err := service.GrantTrial(&models.LicenseUser{UserID: "trial-user"}, 0, 0, "admin-1", "")
	require.ErrorIs(t, err, ErrLicenseUserManagementTrialValues)
	_, err = service.GrantTrial(&models.LicenseUser{UserID: "trial-user"}, -1, 2, "admin-1", "")
	require.ErrorIs(t, err, ErrLicenseUserManagementTrialValues)
}

func TestLicenseUserManagementServiceListUsersFiltersAndPaginates(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-time", "owner-1", "time")
	seedLicenseUserManagementApp(t, db, "app-points", "owner-1", "points")

	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	users := []models.LicenseUser{
		{UserID: "user-old", AppID: "app-time", Username: "alpha-old", Email: "old@example.com", Status: models.UserStatusActive, BalanceTime: 10, CreatedAt: now.Add(-time.Hour)},
		{UserID: "user-new", AppID: "app-time", Username: "alpha-new", Email: "new@example.com", Status: models.UserStatusActive, BalanceTime: 10, CreatedAt: now},
		{UserID: "user-expired", AppID: "app-time", Username: "alpha-expired", Status: models.UserStatusActive, BalanceTime: 0, CreatedAt: now.Add(time.Hour)},
		{UserID: "user-points-expired", AppID: "app-points", Username: "beta-expired", Email: "alpha@example.com", Status: models.UserStatusActive, BalancePoints: 0},
		{UserID: "user-hidden", AppID: "app-time", Username: "alpha-hidden", Status: models.UserStatusHidden, BalanceTime: 10},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}

	result, err := service.ListLicenseUsers([]string{"app-time", "app-points"}, LicenseUserFilters{Status: models.UserStatusActive, Keyword: "alpha"}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "user-new", result.Items[0].UserID)

	expired, err := service.ListLicenseUsers([]string{"app-time", "app-points"}, LicenseUserFilters{Status: models.UserStatusExpired}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), expired.Total)

	defaultResult, err := service.ListLicenseUsers([]string{"app-time"}, LicenseUserFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(3), defaultResult.Total)
	for _, user := range defaultResult.Items {
		require.NotEqual(t, models.UserStatusHidden, user.Status)
	}

	for _, pagination := range [][2]int{{0, 0}, {-1, -1}, {1, maxServicePageSize + 1}} {
		result, err := service.ListLicenseUsers([]string{"app-time"}, LicenseUserFilters{}, pagination[0], pagination[1])
		require.NoError(t, err)
		require.Len(t, result.Items, 3)
	}
}

func TestLicenseUserManagementServiceLatestSessionNetworksMatchesSessionMonitorOrdering(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-network", "owner-network", "time")
	seedLicenseUserManagementApp(t, db, "app-other-network", "owner-network", "time")

	users := []models.LicenseUser{
		{UserID: "network-user", AppID: "app-network", Username: "network-user", Status: models.UserStatusActive},
		{UserID: "network-user-other-app", AppID: "app-other-network", Username: "network-user-other-app", Status: models.UserStatusActive},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}
	base := time.Date(2026, 8, 31, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]models.Session{
		{SessionID: "network-old", AppID: "app-network", UserID: "network-user", SessionToken: "token-network-old", IP: "198.51.100.10", LastHeartbeatAt: base, Status: models.SessionStatusOffline},
		{SessionID: "network-new", AppID: "app-network", UserID: "network-user", SessionToken: "token-network-new", IP: "203.0.113.7", LastHeartbeatAt: base.Add(time.Minute), Status: models.SessionStatusOnline},
		{SessionID: "network-other-app", AppID: "app-other-network", UserID: "network-user-other-app", SessionToken: "token-network-other-app", IP: "203.0.113.8", LastHeartbeatAt: base.Add(2 * time.Minute), Status: models.SessionStatusOnline},
		{SessionID: "network-unrequested", AppID: "app-other-network", UserID: "network-user", SessionToken: "token-network-unrequested", IP: "203.0.113.9", LastHeartbeatAt: base.Add(3 * time.Minute), Status: models.SessionStatusOnline},
	}).Error)

	networks, err := service.LatestSessionNetworks(users)
	require.NoError(t, err)
	require.Equal(t, "203.0.113.7", networks["network-user"].IP)
	require.Equal(t, "203.0.113.8", networks["network-user-other-app"].IP)
}

func TestLicenseUserManagementServiceRejectsDuplicateUsernameInSameApp(t *testing.T) {
	db := setupLicenseUserManagementServiceTestDB(t)
	service := NewLicenseUserManagementService(db)
	seedLicenseUserManagementApp(t, db, "app-unique", "owner-1", "time")
	seedLicenseUserManagementApp(t, db, "app-other", "owner-1", "time")

	require.NoError(t, service.CreateLicenseUser(&models.LicenseUser{
		AppID:    "app-unique",
		Username: "same-name",
		Status:   models.UserStatusActive,
	}))
	require.ErrorIs(t, service.CreateLicenseUser(&models.LicenseUser{
		AppID:    "app-unique",
		Username: "same-name",
		Status:   models.UserStatusActive,
	}), ErrLicenseUserManagementUsernameExists)
	require.NoError(t, service.CreateLicenseUser(&models.LicenseUser{
		AppID:    "app-other",
		Username: "same-name",
		Status:   models.UserStatusActive,
	}))
}
