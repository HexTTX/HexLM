/******************************************************************************
 *  File: internal/services/app_version_service_test.go
 *  Description: Unit tests for app_version_service module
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
	"errors"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAppVersionServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.AppVersion{}))
	return db
}

func TestAppVersionServiceListVersions(t *testing.T) {
	db := setupAppVersionServiceTestDB(t)
	service := NewAppVersionService(db)
	now := time.Now()

	versions := []models.AppVersion{
		{ID: "version-1", AppID: "app-1", UserID: "admin-1", Version: "1.0.0", VersionCode: 10000, VersionKey: "key-version-1", Platform: "all", Status: models.AppVersionStatusActive, SortOrder: 2, CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now},
		{ID: "version-2", AppID: "app-1", UserID: "admin-1", Version: "1.1.0", VersionCode: 10100, VersionKey: "key-version-2", Platform: "windows", Status: models.AppVersionStatusActive, SortOrder: 1, CreatedAt: now.Add(-1 * time.Hour), UpdatedAt: now},
		{ID: "version-3", AppID: "app-1", UserID: "admin-1", Version: "1.2.0", VersionCode: 10200, VersionKey: "key-version-3", Platform: "macos", Status: models.AppVersionStatusInactive, SortOrder: 3, CreatedAt: now, UpdatedAt: now},
		{ID: "version-other", AppID: "app-2", UserID: "admin-1", Version: "9.0.0", VersionCode: 90000, VersionKey: "key-version-other", Platform: "windows", Status: models.AppVersionStatusActive, SortOrder: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "version-other-all", AppID: "app-2", UserID: "admin-1", Version: "9.0.1", VersionCode: 90100, VersionKey: "key-version-other-all", Platform: "all", Status: models.AppVersionStatusActive, SortOrder: 1, CreatedAt: now, UpdatedAt: now},
	}
	require.NoError(t, db.Create(&versions).Error)

	items, total, err := service.ListVersions(AppVersionListParams{
		AppID:    "app-1",
		UserID:   "admin-1",
		Platform: "windows",
		Status:   models.AppVersionStatusActive,
		Page:     1,
		PageSize: 10,
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, items, 2)
	require.Equal(t, "version-2", items[0].ID)
	require.Equal(t, "version-1", items[1].ID)
}

func TestAppVersionServiceGetAndVersionExists(t *testing.T) {
	db := setupAppVersionServiceTestDB(t)
	service := NewAppVersionService(db)
	require.NoError(t, db.Create(&models.AppVersion{
		ID:          "version-get",
		AppID:       "app-get",
		UserID:      "admin-get",
		Version:     "2.0.0",
		VersionCode: 20000,
		VersionKey:  "key-version-get",
		Status:      models.AppVersionStatusActive,
	}).Error)

	version, err := service.GetVersionForUser("version-get", "admin-get")
	require.NoError(t, err)
	require.Equal(t, "2.0.0", version.Version)

	_, err = service.GetVersionForUser("version-get", "other-admin")
	require.Error(t, err)

	exists, err := service.VersionExists("app-get", "2.0.0")
	require.NoError(t, err)
	require.True(t, exists)

	exists, err = service.VersionExists("app-get", "2.1.0")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestAppVersionServiceCreateUpdateDelete(t *testing.T) {
	db := setupAppVersionServiceTestDB(t)
	service := NewAppVersionService(db)
	now := time.Now()
	version := &models.AppVersion{
		ID:          "version-create",
		AppID:       "app-create",
		UserID:      "admin-create",
		Version:     "3.0.0",
		VersionCode: 30000,
		VersionKey:  "key-version-create",
		Title:       "old title",
		Status:      models.AppVersionStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	require.NoError(t, service.CreateVersion(version))

	require.NoError(t, service.UpdateVersion(version, map[string]interface{}{
		"title":      "new title",
		"status":     models.AppVersionStatusInactive,
		"updated_at": now.Add(time.Hour),
	}))

	reloaded, err := service.ReloadVersion("version-create")
	require.NoError(t, err)
	require.Equal(t, "new title", reloaded.Title)
	require.Equal(t, models.AppVersionStatusInactive, reloaded.Status)

	require.NoError(t, service.DeleteVersion(reloaded))

	_, err = service.GetVersionForUser("version-create", "admin-create")
	require.Error(t, err)
}

func TestAppVersionServiceCreateRejectsDuplicateVersions(t *testing.T) {
	db := setupAppVersionServiceTestDB(t)
	service := NewAppVersionService(db)

	first := &models.AppVersion{
		ID: "version-duplicate-first", AppID: "app-duplicate", UserID: "admin-duplicate",
		Version: "1.0.0", VersionKey: "key-duplicate-first", Status: models.AppVersionStatusActive,
	}
	second := &models.AppVersion{
		ID: "version-duplicate-second", AppID: "app-duplicate", UserID: "admin-duplicate",
		Version: "1.0.0", VersionKey: "key-duplicate-second", Status: models.AppVersionStatusActive,
	}

	require.NoError(t, service.CreateVersion(first))
	require.ErrorIs(t, service.CreateVersion(second), ErrAppVersionAlreadyExists)

	var count int64
	require.NoError(t, db.Model(&models.AppVersion{}).Where("app_id = ? AND version = ?", "app-duplicate", "1.0.0").Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestAppVersionServiceCreateMapsWriteTimeDuplicateError(t *testing.T) {
	db := setupAppVersionServiceTestDB(t)
	service := NewAppVersionService(db)

	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("test:app-version-duplicate", func(tx *gorm.DB) {
		_ = tx.AddError(gorm.ErrDuplicatedKey)
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Create().Remove("test:app-version-duplicate"))
	})

	err := service.CreateVersion(&models.AppVersion{
		ID: "version-write-time-duplicate", AppID: "app-write-time-duplicate", UserID: "admin-write-time-duplicate",
		Version: "1.0.0", VersionKey: "key-write-time-duplicate", Status: models.AppVersionStatusActive,
	})

	require.ErrorIs(t, err, ErrAppVersionAlreadyExists)
}

func TestIsAppVersionDuplicateErrorRecognizesSupportedDatabaseErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "gorm duplicate key", err: gorm.ErrDuplicatedKey, want: true},
		{name: "sqlite app version constraint", err: errors.New("UNIQUE constraint failed: app_versions.app_id, app_versions.version"), want: true},
		{name: "postgres named constraint", err: errors.New("duplicate key value violates unique constraint \"idx_app_versions_app_version\""), want: true},
		{name: "unrelated unique constraint", err: errors.New("UNIQUE constraint failed: users.username"), want: false},
		{name: "unrelated database error", err: errors.New("database is locked"), want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, isAppVersionDuplicateError(test.err))
		})
	}
}

func TestAppVersionServiceSortValidationAndUpdate(t *testing.T) {
	db := setupAppVersionServiceTestDB(t)
	service := NewAppVersionService(db)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.AppVersion{
		{ID: "sort-1", AppID: "app-sort", UserID: "admin-sort", Version: "1.0.0", VersionCode: 10000, VersionKey: "key-sort-1", Status: models.AppVersionStatusActive, SortOrder: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "sort-2", AppID: "app-sort", UserID: "admin-sort", Version: "1.1.0", VersionCode: 10100, VersionKey: "key-sort-2", Status: models.AppVersionStatusActive, SortOrder: 2, CreatedAt: now, UpdatedAt: now},
		{ID: "sort-other-app", AppID: "app-other", UserID: "admin-sort", Version: "9.0.0", VersionCode: 90000, VersionKey: "key-sort-other-app", Status: models.AppVersionStatusActive, SortOrder: 1, CreatedAt: now, UpdatedAt: now},
	}).Error)

	err := service.ValidateSameAppVersionOrders("admin-sort", []AppVersionSortOrder{
		{ID: "sort-1", SortOrder: 20},
		{ID: "sort-2", SortOrder: 10},
	})
	require.NoError(t, err)

	err = service.ValidateSameAppVersionOrders("admin-sort", []AppVersionSortOrder{
		{ID: "sort-1", SortOrder: 20},
		{ID: "sort-other-app", SortOrder: 10},
	})
	require.True(t, errors.Is(err, ErrAppVersionSortMixedApps))

	require.NoError(t, service.UpdateVersionSort("admin-sort", AppVersionSortOrder{ID: "sort-1", SortOrder: 20}, now.Add(time.Hour)))

	updated, err := service.GetVersionForUser("sort-1", "admin-sort")
	require.NoError(t, err)
	require.Equal(t, 20, updated.SortOrder)
}

func TestAppVersionServiceSortBatchValidatesAndUpdatesAtomically(t *testing.T) {
	db := setupAppVersionServiceTestDB(t)
	service := NewAppVersionService(db)
	now := time.Now()
	require.NoError(t, db.Create(&[]models.AppVersion{
		{ID: "batch-sort-1", AppID: "batch-app", UserID: "batch-admin", Version: "1.0.0", VersionKey: "key-1"},
		{ID: "batch-sort-2", AppID: "other-app", UserID: "batch-admin", Version: "1.0.0", VersionKey: "key-2"},
	}).Error)

	err := service.UpdateVersionSortBatch("batch-admin", []AppVersionSortOrder{
		{ID: "batch-sort-1", SortOrder: 10},
		{ID: "batch-sort-2", SortOrder: 20},
	}, now)
	require.ErrorIs(t, err, ErrAppVersionSortMixedApps)
	var version models.AppVersion
	require.NoError(t, db.First(&version, "id = ?", "batch-sort-1").Error)
	require.Equal(t, 0, version.SortOrder)
}

func TestAppVersionServiceNormalizesListPagination(t *testing.T) {
	db := setupAppVersionServiceTestDB(t)
	service := NewAppVersionService(db)
	_, _, err := service.ListVersions(AppVersionListParams{AppID: "missing", UserID: "missing", Page: 0, PageSize: 0})
	require.NoError(t, err)
}
