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
		&models.CloudFunction{},
		&models.CloudFunctionTriggerReconciliationCase{},
		&models.CloudStorage{},
	))
	return db
}

func TestCloudManagementServiceCloudFunctionListStatsCRUDRunAndStatus(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	functions := []models.CloudFunction{
		{ID: "fn-b", UserID: "owner-1", AppID: "app-1", Name: "beta", Status: "active", InvokeCount: 2, AvgDuration: 10},
		{ID: "fn-a", UserID: "owner-1", AppID: "app-1", Name: "alpha", Status: "inactive"},
		{ID: "fn-c", UserID: "owner-1", AppID: "app-2", Name: "gamma", Status: "active"},
		{ID: "fn-other", UserID: "owner-2", AppID: "app-1", Name: "delta", Status: "active"},
	}
	require.NoError(t, db.Create(&functions).Error)

	result, err := service.ListCloudFunctions("owner-1", CloudFunctionFilters{AppID: "app-1"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Equal(t, []string{"alpha", "beta"}, []string{result.Items[0].Name, result.Items[1].Name})

	stats, err := service.GetCloudFunctionStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(2), stats.Total)
	require.Equal(t, int64(1), stats.Active)
	require.Equal(t, int64(1), stats.Inactive)

	created := &models.CloudFunction{ID: "fn-created", UserID: "owner-1", AppID: "app-1", Name: "created", Status: "active", Runtime: "javascript"}
	require.NoError(t, service.CreateCloudFunction(created))
	stored, err := service.GetCloudFunctionForUser("fn-created", "owner-1")
	require.NoError(t, err)
	updated, err := service.UpdateCloudFunction(stored, map[string]interface{}{"description": "updated"})
	require.NoError(t, err)
	require.Equal(t, "updated", updated.Description)

	runTarget, err := service.GetCloudFunctionForUser("fn-b", "owner-1")
	require.NoError(t, err)
	require.NoError(t, service.RecordCloudFunctionRun(runTarget, 40, now))
	runTarget, err = service.GetCloudFunctionForUser("fn-b", "owner-1")
	require.NoError(t, err)
	require.Equal(t, 3, runTarget.InvokeCount)
	require.NotNil(t, runTarget.LastInvokedAt)
	require.True(t, runTarget.LastInvokedAt.Equal(now))
	require.InDelta(t, 20, runTarget.AvgDuration, 0.001)

	require.NoError(t, service.UpdateCloudFunctionStatus(runTarget, "inactive"))
	runTarget, err = service.GetCloudFunctionForUser("fn-b", "owner-1")
	require.NoError(t, err)
	require.Equal(t, "inactive", runTarget.Status)

	require.NoError(t, service.DeleteCloudFunction(updated))
	_, err = service.GetCloudFunctionForUser("fn-created", "owner-1")
	require.Error(t, err)
}

func TestCloudManagementServiceRejectsUnimplementedCloudFunctionTriggers(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	unsupported := &models.CloudFunction{
		ID:          "fn-unsupported-trigger",
		UserID:      "owner-1",
		AppID:       "app-1",
		Name:        "unsupported-trigger",
		Runtime:     "javascript",
		TriggerType: "schedule",
		Status:      models.CloudFunctionStatusActive,
	}
	require.Error(t, service.CreateCloudFunction(unsupported))

	manual := &models.CloudFunction{
		ID:          "fn-manual-trigger",
		UserID:      "owner-1",
		AppID:       "app-1",
		Name:        "manual-trigger",
		Runtime:     "javascript",
		TriggerType: "manual",
		Status:      models.CloudFunctionStatusActive,
	}
	require.NoError(t, service.CreateCloudFunction(manual))
	_, err := service.UpdateCloudFunction(manual, map[string]interface{}{"trigger_config": `{"topic":"user.created"}`})
	require.Error(t, err)
	var stored models.CloudFunction
	require.NoError(t, db.First(&stored, "id = ?", manual.ID).Error)
	require.Empty(t, stored.TriggerConfig)
}

func TestCloudManagementServiceListsPendingCloudFunctionTriggerReconciliationCasesByOwnerAndApp(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	now := time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC)
	cases := []models.CloudFunctionTriggerReconciliationCase{
		{CloudFunctionID: "fn-later", AppID: "app-1", UserID: "owner-1", OriginalTriggerType: "event", OriginalTriggerConfig: `{"topic":"user.created"}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending, CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute)},
		{CloudFunctionID: "fn-first", AppID: "app-1", UserID: "owner-1", OriginalTriggerType: "schedule", OriginalTriggerConfig: `{"cron":"0 * * * *"}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending, CreatedAt: now, UpdatedAt: now},
		{CloudFunctionID: "fn-resolved", AppID: "app-1", UserID: "owner-1", OriginalTriggerType: "http", OriginalTriggerConfig: `{"path":"/run"}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusResolved, CreatedAt: now.Add(-time.Minute), UpdatedAt: now.Add(-time.Minute)},
		{CloudFunctionID: "fn-other-app", AppID: "app-2", UserID: "owner-1", OriginalTriggerType: "event", OriginalTriggerConfig: `{}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending, CreatedAt: now, UpdatedAt: now},
		{CloudFunctionID: "fn-other-owner", AppID: "app-1", UserID: "owner-2", OriginalTriggerType: "event", OriginalTriggerConfig: `{}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending, CreatedAt: now, UpdatedAt: now},
	}
	require.NoError(t, db.Create(&cases).Error)

	listed, err := service.ListCloudFunctionTriggerReconciliationCases("owner-1", "app-1")
	require.NoError(t, err)
	require.Len(t, listed, 2)
	require.Equal(t, []string{"fn-first", "fn-later"}, []string{listed[0].CloudFunctionID, listed[1].CloudFunctionID})
	require.Equal(t, `{"cron":"0 * * * *"}`, listed[0].OriginalTriggerConfig)
}

func TestCloudManagementServiceResolvesCloudFunctionTriggerReconciliationWhenReenabled(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	function := &models.CloudFunction{ID: "fn-reenable", UserID: "owner-1", AppID: "app-1", Name: "reenable", Runtime: "javascript", TriggerType: models.CloudFunctionTriggerManual, Status: models.CloudFunctionStatusInactive}
	reconciliationCase := &models.CloudFunctionTriggerReconciliationCase{CloudFunctionID: function.ID, AppID: function.AppID, UserID: function.UserID, OriginalTriggerType: "schedule", OriginalTriggerConfig: `{"cron":"0 * * * *"}`, Reason: "unsupported_trigger_type", Status: models.CloudFunctionTriggerReconciliationStatusPending}
	require.NoError(t, db.Create(function).Error)
	require.NoError(t, db.Create(reconciliationCase).Error)

	require.NoError(t, service.UpdateCloudFunctionStatus(function, models.CloudFunctionStatusActive))
	var stored models.CloudFunctionTriggerReconciliationCase
	require.NoError(t, db.First(&stored, "cloud_function_id = ?", function.ID).Error)
	require.Equal(t, models.CloudFunctionTriggerReconciliationStatusResolved, stored.Status)
}

func TestCloudManagementServiceRecordCloudFunctionRunUpdatesWeightedAverage(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	function := &models.CloudFunction{
		ID:          "fn-average-duration",
		UserID:      "owner-1",
		AppID:       "app-1",
		Name:        "average-duration",
		Status:      "active",
		InvokeCount: 2,
		AvgDuration: 10,
	}
	require.NoError(t, db.Create(function).Error)

	require.NoError(t, service.RecordCloudFunctionRun(function, 40, time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC)))

	var stored models.CloudFunction
	require.NoError(t, db.First(&stored, "id = ?", function.ID).Error)
	require.Equal(t, 3, stored.InvokeCount)
	require.InDelta(t, 20, stored.AvgDuration, 0.001)
}

func TestCloudManagementServiceRecordCloudFunctionRunDoesNotLoseStaleSnapshots(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	function := &models.CloudFunction{
		ID:          "fn-concurrent-runs",
		UserID:      "owner-1",
		AppID:       "app-1",
		Name:        "concurrent-runs",
		Status:      "active",
		InvokeCount: 2,
		AvgDuration: 10,
	}
	require.NoError(t, db.Create(function).Error)

	firstSnapshot, err := service.GetCloudFunctionForUser(function.ID, function.UserID)
	require.NoError(t, err)
	secondSnapshot, err := service.GetCloudFunctionForUser(function.ID, function.UserID)
	require.NoError(t, err)
	firstRunAt := time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC)
	secondRunAt := firstRunAt.Add(time.Second)

	require.NoError(t, service.RecordCloudFunctionRun(firstSnapshot, 40, firstRunAt))
	require.NoError(t, service.RecordCloudFunctionRun(secondSnapshot, 80, secondRunAt))

	var stored models.CloudFunction
	require.NoError(t, db.First(&stored, "id = ?", function.ID).Error)
	require.Equal(t, 4, stored.InvokeCount)
	require.InDelta(t, 35, stored.AvgDuration, 0.001)
	require.NotNil(t, stored.LastInvokedAt)
	require.True(t, stored.LastInvokedAt.Equal(secondRunAt))
}

func TestCloudManagementServiceRecordCloudFunctionRunRejectsDeletedFunction(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)
	function := &models.CloudFunction{
		ID:      "fn-deleted-before-metrics",
		UserID:  "owner-1",
		AppID:   "app-1",
		Name:    "deleted-before-metrics",
		Status:  "active",
		Runtime: "javascript",
	}
	require.NoError(t, db.Create(function).Error)

	require.NoError(t, db.Delete(&models.CloudFunction{}, "id = ?", function.ID).Error)
	err := service.RecordCloudFunctionRun(function, 40, time.Date(2026, 7, 30, 10, 0, 0, 0, time.UTC))

	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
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

	function := &models.CloudFunction{ID: "fn-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "owner-boundary", Status: models.CloudFunctionStatusActive}
	storage := &models.CloudStorage{ID: "storage-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "owner-boundary", Path: "apps/app-1/owner-boundary.txt"}
	require.NoError(t, db.Create(function).Error)
	require.NoError(t, db.Create(storage).Error)

	require.ErrorIs(t, service.DeleteCloudFunction(&models.CloudFunction{ID: function.ID, UserID: "owner-2", AppID: function.AppID}), gorm.ErrRecordNotFound)
	require.ErrorIs(t, service.DeleteCloudStorageFile(&models.CloudStorage{ID: storage.ID, UserID: "owner-2", AppID: storage.AppID}), gorm.ErrRecordNotFound)

	var count int64
	require.NoError(t, db.Model(&models.CloudFunction{}).Where("id = ?", function.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Model(&models.CloudStorage{}).Where("id = ?", storage.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestCloudManagementServiceUpdateMutationsScopeOwnershipAndStatus(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	service := NewCloudManagementService(db)

	function := &models.CloudFunction{ID: "fn-update-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "original", Runtime: "javascript", Status: models.CloudFunctionStatusActive}
	storage := &models.CloudStorage{ID: "storage-update-owner-boundary", UserID: "owner-1", AppID: "app-1", Name: "original.txt", Path: "apps/app-1/update-owner-boundary.txt"}
	require.NoError(t, db.Create(function).Error)
	require.NoError(t, db.Create(storage).Error)

	_, err := service.UpdateCloudFunction(&models.CloudFunction{ID: function.ID, UserID: "owner-2", AppID: function.AppID, TriggerType: models.CloudFunctionTriggerManual, Status: function.Status}, map[string]interface{}{"name": "forged"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = service.UpdateCloudStorageFile(&models.CloudStorage{ID: storage.ID, UserID: "owner-2", AppID: storage.AppID}, map[string]interface{}{"name": "forged.txt"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.ErrorIs(t, service.UpdateCloudFunctionStatus(&models.CloudFunction{ID: function.ID, UserID: "owner-2", AppID: function.AppID, TriggerType: models.CloudFunctionTriggerManual}, models.CloudFunctionStatusInactive), gorm.ErrRecordNotFound)
	require.ErrorIs(t, service.UpdateCloudFunctionStatus(function, "unknown"), ErrCloudFunctionStatusUnsupported)

	var storedFunction models.CloudFunction
	require.NoError(t, db.First(&storedFunction, "id = ?", function.ID).Error)
	require.Equal(t, "original", storedFunction.Name)
	require.Equal(t, models.CloudFunctionStatusActive, storedFunction.Status)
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
