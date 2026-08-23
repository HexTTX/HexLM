/******************************************************************************
 *  File: internal/services/client_public_query_service_test.go
 *  Description: Unit tests for client_public_query_service module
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
	"context"
	"errors"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupClientPublicQueryServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Announcement{}, &models.AppVersion{}))
	return db
}

func TestClientPublicQueryServiceGetLoginAnnouncementsFiltersAndOrders(t *testing.T) {
	db := setupClientPublicQueryServiceTestDB(t)
	service := NewClientPublicQueryService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	expiredAt := now.Add(-time.Minute)
	futureAt := now.Add(time.Hour)
	publishedOld := now.Add(-2 * time.Hour)
	publishedNew := now.Add(-time.Hour)
	appID := "app-login-announcements"

	items := []models.Announcement{
		{AppID: appID, UserID: "admin", Title: "low-priority", Status: models.AnnouncementStatusPublished, TriggerType: "login", Priority: 1, PublishedAt: &publishedNew, ExpiresAt: &futureAt},
		{AppID: appID, UserID: "admin", Title: "high-old", Status: models.AnnouncementStatusPublished, TriggerType: "login", Priority: 9, PublishedAt: &publishedOld},
		{AppID: appID, UserID: "admin", Title: "high-new", Status: models.AnnouncementStatusPublished, TriggerType: "login", Priority: 9, PublishedAt: &publishedNew},
		{AppID: appID, UserID: "admin", Title: "expired", Status: models.AnnouncementStatusPublished, TriggerType: "login", Priority: 10, PublishedAt: &publishedNew, ExpiresAt: &expiredAt},
		{AppID: appID, UserID: "admin", Title: "draft", Status: models.AnnouncementStatusDraft, TriggerType: "login", Priority: 10, PublishedAt: &publishedNew},
		{AppID: appID, UserID: "admin", Title: "wrong-trigger", Status: models.AnnouncementStatusPublished, TriggerType: "idle", Priority: 10, PublishedAt: &publishedNew},
		{AppID: "other-app", UserID: "admin", Title: "other-app", Status: models.AnnouncementStatusPublished, TriggerType: "login", Priority: 10, PublishedAt: &publishedNew},
	}
	require.NoError(t, db.Create(&items).Error)

	result := service.GetLoginAnnouncements(context.Background(), appID, now)
	require.Len(t, result, 3)
	require.Equal(t, "high-new", result[0].Title)
	require.Equal(t, "high-old", result[1].Title)
	require.Equal(t, "low-priority", result[2].Title)
}

func TestClientPublicQueryServiceGetLoginAnnouncementsLimitsToFive(t *testing.T) {
	db := setupClientPublicQueryServiceTestDB(t)
	service := NewClientPublicQueryService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	appID := "app-login-announcements-limit"

	for i := 0; i < 7; i++ {
		publishedAt := now.Add(time.Duration(i) * time.Minute)
		require.NoError(t, db.Create(&models.Announcement{
			AppID:       appID,
			UserID:      "admin",
			Title:       "announcement",
			Status:      models.AnnouncementStatusPublished,
			TriggerType: "login",
			Priority:    i,
			PublishedAt: &publishedAt,
		}).Error)
	}

	result := service.GetLoginAnnouncements(context.Background(), appID, now)
	require.Len(t, result, 5)
	require.Equal(t, 6, result[0].Priority)
	require.Equal(t, 2, result[4].Priority)
}

func TestClientPublicQueryServiceGetLoginAnnouncementsAppliesAudience(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Announcement{}, &models.LicenseUser{}, &models.Session{}))
	service := NewClientPublicQueryService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	for _, item := range []models.Announcement{
		{AnnouncementID: "aud-all", AppID: "app-aud", UserID: "admin", Title: "all", Status: models.AnnouncementStatusPublished, TriggerType: "login", TargetUsers: "all", PublishedAt: &now},
		{AnnouncementID: "aud-vip", AppID: "app-aud", UserID: "admin", Title: "vip", Status: models.AnnouncementStatusPublished, TriggerType: "login", TargetUsers: "vip", PublishedAt: &now},
		{AnnouncementID: "aud-version", AppID: "app-aud", UserID: "admin", Title: "version", Status: models.AnnouncementStatusPublished, TriggerType: "login", TargetUsers: "version", TargetVersion: "2.0.0", PublishedAt: &now},
	} {
		require.NoError(t, db.Create(&item).Error)
	}
	require.NoError(t, db.Create(&models.LicenseUser{UserID: "user-vip", AppID: "app-aud", Username: "vip", Status: models.UserStatusActive, VipLevel: 1}).Error)
	result := service.GetLoginAnnouncementsForAudience(context.Background(), "app-aud", now, ClientAnnouncementAudience{UserID: "user-vip", Version: "2.0.0"})
	require.Len(t, result, 3)
	public := service.GetLoginAnnouncements(context.Background(), "app-aud", now)
	require.Len(t, public, 1)
	require.Equal(t, "aud-all", public[0].AnnouncementID)
}

func TestClientPublicQueryServiceFindLatestClientVersionFiltersPlatform(t *testing.T) {
	db := setupClientPublicQueryServiceTestDB(t)
	service := NewClientPublicQueryService(db)
	appID := "app-client-version"
	publishedAt := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	versions := []models.AppVersion{
		{AppID: appID, UserID: "admin", Version: "1.0.0", VersionCode: 100, Status: models.AppVersionStatusActive, Platform: "all", Title: "all", VersionKey: "version-key-all", PublishedAt: &publishedAt},
		{AppID: appID, UserID: "admin", Version: "1.1.0", VersionCode: 110, Status: models.AppVersionStatusActive, Platform: "windows", Title: "windows", VersionKey: "version-key-windows", ForceUpdate: true, MinVersion: "1.0.0", PublishedAt: &publishedAt},
		{AppID: appID, UserID: "admin", Version: "1.2.0", VersionCode: 120, Status: models.AppVersionStatusActive, Platform: "macos", Title: "macos", VersionKey: "version-key-macos", PublishedAt: &publishedAt},
		{AppID: appID, UserID: "admin", Version: "2.0.0", VersionCode: 200, Status: models.AppVersionStatusInactive, Platform: "windows", Title: "inactive", VersionKey: "version-key-inactive", PublishedAt: &publishedAt},
		{AppID: "other-app", UserID: "admin", Version: "9.0.0", VersionCode: 900, Status: models.AppVersionStatusActive, Platform: "windows", Title: "other", VersionKey: "version-key-other", PublishedAt: &publishedAt},
	}
	require.NoError(t, db.Create(&versions).Error)

	windowsVersion, err := service.FindLatestClientVersion(context.Background(), appID, "windows")
	require.NoError(t, err)
	require.Equal(t, "1.1.0", windowsVersion.Version)
	require.True(t, windowsVersion.ForceUpdate)
	require.Equal(t, "1.0.0", windowsVersion.MinVersion)

	allVersion, err := service.FindLatestClientVersion(context.Background(), appID, "all")
	require.NoError(t, err)
	require.Equal(t, "1.2.0", allVersion.Version)
}

func TestClientPublicQueryServiceFindLatestClientVersionPrefersExactPlatformAtSameVersionCode(t *testing.T) {
	db := setupClientPublicQueryServiceTestDB(t)
	service := NewClientPublicQueryService(db)
	publishedAt := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	versions := []models.AppVersion{
		{AppID: "app-platform-priority", UserID: "admin", Version: "1.2.0", VersionCode: 120, Status: models.AppVersionStatusActive, Platform: "all", Title: "universal", VersionKey: "version-key-universal", PublishedAt: &publishedAt},
		{AppID: "app-platform-priority", UserID: "admin", Version: "1.2.0-windows", VersionCode: 120, Status: models.AppVersionStatusActive, Platform: "windows", Title: "windows", VersionKey: "version-key-windows-priority", PublishedAt: &publishedAt},
	}
	require.NoError(t, db.Create(&versions).Error)

	version, err := service.FindLatestClientVersion(context.Background(), "app-platform-priority", "windows")
	require.NoError(t, err)
	require.Equal(t, "windows", version.Title)
}

func TestClientPublicQueryServiceFindLatestClientVersionReturnsNotFound(t *testing.T) {
	db := setupClientPublicQueryServiceTestDB(t)
	service := NewClientPublicQueryService(db)

	_, err := service.FindLatestClientVersion(context.Background(), "missing-app", "windows")
	require.True(t, errors.Is(err, ErrClientVersionNotFound))
}

func TestClientPublicQueryServiceFindLatestVersionHonorsCanceledContext(t *testing.T) {
	service := NewClientPublicQueryService(setupClientPublicQueryServiceTestDB(t))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := service.FindLatestClientVersion(ctx, "app-public", "windows")
	require.ErrorIs(t, err, context.Canceled)
}
