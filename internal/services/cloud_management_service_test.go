/******************************************************************************
 *  File: internal/services/cloud_management_service_test.go
 *  Description: Unit tests for cloud_management_service module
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
	"fmt"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupCloudManagementServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"-"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.CloudStorage{},
	))
	return db
}

func TestCloudManagementServiceCloudStorageListStatsDeleteUpdatePathCreateAndListByApp(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	files := []models.CloudStorage{
		{ID: "file-old", UserID: "owner-1", AppID: "app-1", Name: "old.png", Path: "apps/app-1/old.png", Category: "image", Size: 10, CreatedAt: now.Add(-time.Hour)},
		{ID: "file-new", UserID: "owner-1", AppID: "app-1", Name: "new.pdf", Path: "apps/app-1/new.pdf", Category: "document", Size: 30, CreatedAt: now},
		{ID: "file-other-app", UserID: "owner-1", AppID: "app-2", Name: "other.png", Path: "apps/app-2/other.png", Category: "image", Size: 50, CreatedAt: now},
		{ID: "file-other-owner", UserID: "owner-2", AppID: "app-1", Name: "other-owner.png", Path: "apps/app-1/other-owner.png", Category: "image", Size: 70, CreatedAt: now},
	}
	require.NoError(t, db.Create(&files).Error)
	require.NoError(t, db.Create(&models.CloudStorage{
		ID:       "file-a-foreign-path",
		UserID:   "owner-2",
		AppID:    "app-2",
		Name:     "foreign-duplicate.pdf",
		Path:     "apps/app-1/new.pdf",
		Category: "document",
		Size:     1,
	}).Error)

	result, err := service.ListCloudStorageFiles("owner-1", CloudStorageFilters{AppID: "app-1", Category: "all", Keyword: "pdf"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "file-new", result.Items[0].ID)

	imageResult, err := service.ListCloudStorageFiles("owner-1", CloudStorageFilters{Category: "image"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), imageResult.Total)
	require.Equal(t, "file-other-app", imageResult.Items[0].ID)

	stats, err := service.GetCloudStorageStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.TotalCount)
	require.Equal(t, int64(40), stats.TotalSize)

	pathItem, err := service.GetCloudStorageByPath("owner-1", "app-1", "apps/app-1/new.pdf")
	require.NoError(t, err)
	require.Equal(t, "file-new", pathItem.ID)
	require.Equal(t, "owner-1", pathItem.UserID)
	require.Equal(t, "app-1", pathItem.AppID)

	created := &models.CloudStorage{ID: "file-created", UserID: "owner-1", AppID: "app-1", Name: "created.txt", Path: "apps/app-1/created.txt", Category: "document", Size: 5}
	require.NoError(t, service.CreateCloudStorageFile(created))
	appFiles, err := service.ListCloudStorageByApp("owner-1", "app-1")
	require.NoError(t, err)
	require.Len(t, appFiles, 3)

	stored, err := service.GetCloudStorageFileForUser("file-created", "owner-1")
	require.NoError(t, err)
	updated, err := service.UpdateCloudStorageFile(stored, map[string]interface{}{"name": "renamed.txt", "category": "other"})
	require.NoError(t, err)
	require.Equal(t, "renamed.txt", updated.Name)
	require.Equal(t, "other", updated.Category)

	require.NoError(t, service.DeleteCloudStorageFile(updated))
	_, err = service.GetCloudStorageFileForUser("file-created", "owner-1")
	require.Error(t, err)
}

func TestCloudManagementServiceDeleteMutationsScopeOwnership(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	storage := &models.CloudStorage{ID: "storage-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "owner-boundary", Path: "apps/app-1/owner-boundary.txt"}
	require.NoError(t, db.Create(storage).Error)

	require.ErrorIs(t, service.DeleteCloudStorageFile(&models.CloudStorage{ID: storage.ID, UserID: "owner-2", AppID: storage.AppID}), gorm.ErrRecordNotFound)

	var count int64
	require.NoError(t, db.Model(&models.CloudStorage{}).Where("id = ?", storage.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestCloudManagementServiceUpdateMutationsScopeOwnership(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	storage := &models.CloudStorage{ID: "storage-update-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "original.txt", Path: "apps/app-1/update-owner-boundary.txt"}
	require.NoError(t, db.Create(storage).Error)

	_, err := service.UpdateCloudStorageFile(&models.CloudStorage{ID: storage.ID, UserID: "owner-2", AppID: storage.AppID}, map[string]interface{}{"name": "forged.txt"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var storedStorage models.CloudStorage
	require.NoError(t, db.First(&storedStorage, "id = ?", storage.ID).Error)
	require.Equal(t, "original.txt", storedStorage.Name)
}

func TestCloudManagementServiceEnsureCloudStorageFileConvergesConcurrentIndexes(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)

	start := make(chan struct{})
	errs := make(chan error, 2)
	created := make(chan bool, 2)
	var workers sync.WaitGroup
	for _, id := range []string{"storage-concurrent-a", "storage-concurrent-b"} {
		workers.Add(1)
		go func(id string) {
			defer workers.Done()
			<-start
			added, err := service.EnsureCloudStorageFile(&models.CloudStorage{
				ID:       id,
				UserID:   "owner-1",
				AppID:    "app-1",
				Name:     "report.txt",
				Path:     "apps/app-1/report.txt",
				Category: "document",
				Size:     12,
			})
			created <- added
			errs <- err
		}(id)
	}
	close(start)
	workers.Wait()
	close(errs)
	close(created)

	for err := range errs {
		require.NoError(t, err)
	}
	var createCount int
	for added := range created {
		if added {
			createCount++
		}
	}
	require.Equal(t, 1, createCount)

	var count int64
	require.NoError(t, db.Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ? AND path = ?", "owner-1", "app-1", "apps/app-1/report.txt").
		Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestCloudManagementServiceEnsureCloudStorageFileRestoresDeletedIndex(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)

	deleted := &models.CloudStorage{
		ID:       "storage-deleted",
		UserID:   "owner-1",
		AppID:    "app-1",
		Name:     "old-name.txt",
		Path:     "apps/app-1/report.txt",
		Category: "document",
		Size:     1,
	}
	require.NoError(t, db.Create(deleted).Error)
	require.NoError(t, db.Delete(deleted).Error)

	created, err := service.EnsureCloudStorageFile(&models.CloudStorage{
		ID:       "storage-recreated",
		UserID:   "owner-1",
		AppID:    "app-1",
		Name:     "report.txt",
		Path:     "apps/app-1/report.txt",
		Category: "document",
		Size:     12,
	})
	require.NoError(t, err)
	require.True(t, created)

	var restored models.CloudStorage
	require.NoError(t, db.Where("user_id = ? AND app_id = ? AND path = ?", "owner-1", "app-1", "apps/app-1/report.txt").First(&restored).Error)
	require.Equal(t, "storage-deleted", restored.ID)
	require.Equal(t, "report.txt", restored.Name)
	require.EqualValues(t, 12, restored.Size)

	var allRows int64
	require.NoError(t, db.Unscoped().Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ? AND path = ?", "owner-1", "app-1", "apps/app-1/report.txt").
		Count(&allRows).Error)
	require.EqualValues(t, 1, allRows)
}

func TestCloudManagementServiceEnsureCloudStorageFileCountsConcurrentRestoreOnce(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)

	deleted := &models.CloudStorage{ID: "storage-concurrent-deleted", UserID: "owner-1", AppID: "app-1", Name: "old-report.txt", Path: "apps/app-1/report.txt", Category: "document"}
	require.NoError(t, db.Create(deleted).Error)
	require.NoError(t, db.Delete(deleted).Error)

	updatesStarted := make(chan struct{}, 2)
	releaseUpdates := make(chan struct{})
	releaseUpdatesOnce := sync.Once{}
	release := func() { releaseUpdatesOnce.Do(func() { close(releaseUpdates) }) }
	t.Cleanup(release)
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test:pause-cloud-storage-restore-update", func(tx *gorm.DB) {
		if tx.Statement.Table != "cloud_storage" {
			return
		}
		updatesStarted <- struct{}{}
		<-releaseUpdates
	}))

	start := make(chan struct{})
	results := make(chan bool, 2)
	errs := make(chan error, 2)
	var workers sync.WaitGroup
	for _, id := range []string{"storage-restore-a", "storage-restore-b"} {
		workers.Add(1)
		go func(id string) {
			defer workers.Done()
			<-start
			added, err := service.EnsureCloudStorageFile(&models.CloudStorage{ID: id, UserID: "owner-1", AppID: "app-1", Name: "report.txt", Path: "apps/app-1/report.txt", Category: "document", Size: 12})
			results <- added
			errs <- err
		}(id)
	}
	close(start)
	for range 2 {
		select {
		case <-updatesStarted:
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent restore updates did not both reach the synchronization point")
		}
	}
	release()
	workers.Wait()
	close(results)
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	var addedCount int
	for added := range results {
		if added {
			addedCount++
		}
	}
	require.Equal(t, 1, addedCount)
}

func TestCloudManagementServiceReconcileMissingCloudStorageFilesProcessesAllBatches(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	const staleCount = 50001
	staleUpdatedAt := time.Now().Add(-time.Hour).UTC()
	items := make([]models.CloudStorage, 0, staleCount)
	for i := 0; i < staleCount; i++ {
		items = append(items, models.CloudStorage{
			ID:        fmt.Sprintf("storage-stale-%05d", i),
			UserID:    "owner-1",
			AppID:     "app-1",
			Name:      fmt.Sprintf("stale-%05d.txt", i),
			Path:      fmt.Sprintf("apps/app-1/stale-%05d.txt", i),
			Category:  "document",
			UpdatedAt: staleUpdatedAt,
		})
	}
	require.NoError(t, db.CreateInBatches(items, 1000).Error)

	removed, err := service.ReconcileMissingCloudStorageFiles("owner-1", "app-1", map[string]struct{}{}, time.Now().UTC())
	require.NoError(t, err)
	require.EqualValues(t, staleCount, removed)

	var remaining int64
	require.NoError(t, db.Model(&models.CloudStorage{}).
		Where("user_id = ? AND app_id = ?", "owner-1", "app-1").
		Count(&remaining).Error)
	require.Zero(t, remaining)
}

func TestCloudManagementServiceReconcileMissingCloudStorageFilesPreservesIndexConfirmedAfterScanStarted(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)
	scanStartedAt := time.Now().UTC()

	record := models.CloudStorage{
		ID:        "storage-confirmed-after-scan",
		UserID:    "owner-1",
		AppID:     "app-1",
		Name:      "report.txt",
		Path:      "apps/app-1/report.txt",
		Category:  "document",
		UpdatedAt: scanStartedAt.Add(-time.Hour),
	}
	require.NoError(t, db.Create(&record).Error)

	added, err := service.EnsureCloudStorageFile(&models.CloudStorage{
		ID:       "storage-confirmation-request",
		UserID:   record.UserID,
		AppID:    record.AppID,
		Name:     record.Name,
		Path:     record.Path,
		Category: record.Category,
	})
	require.NoError(t, err)
	require.False(t, added)

	removed, err := service.ReconcileMissingCloudStorageFiles(record.UserID, record.AppID, map[string]struct{}{}, scanStartedAt)
	require.NoError(t, err)
	require.Zero(t, removed)

	var remaining int64
	require.NoError(t, db.Model(&models.CloudStorage{}).Where("id = ?", record.ID).Count(&remaining).Error)
	require.Equal(t, int64(1), remaining)
}

func TestCloudManagementServiceEnsureCloudStorageFileRestoresIndexDeletedDuringReconciliation(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_cloud_storage_owner_app_path ON cloud_storage(user_id, app_id, path)").Error)
	service := NewCloudManagementService(db)

	item := &models.CloudStorage{
		ID:        "storage-deleted-during-reconciliation",
		UserID:    "owner-1",
		AppID:     "app-1",
		Name:      "report.txt",
		Path:      "apps/app-1/report.txt",
		Category:  "document",
		UpdatedAt: time.Now().Add(-time.Hour).UTC(),
	}
	require.NoError(t, db.Create(item).Error)

	scanStartedAt := time.Now().UTC()
	require.NoError(t, db.Where("id = ? AND updated_at <= ?", item.ID, scanStartedAt).Delete(&models.CloudStorage{}).Error)

	added, err := service.EnsureCloudStorageFile(item)
	require.NoError(t, err)
	require.True(t, added)

	var restored models.CloudStorage
	require.NoError(t, db.Where("id = ?", item.ID).First(&restored).Error)
	require.False(t, restored.DeletedAt.Valid)
}
