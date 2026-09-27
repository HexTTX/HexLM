/******************************************************************************
 *  File: internal/services/cloud_management_cleanup_coverage_test.go
 *  Description: Supplementary coverage tests for cloud_management_cleanup
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDeleteCloudStorageFileAndQueueCleanupPersistsRetryIntent(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.AppFileCleanupTask{}))
	service := NewCloudManagementService(db)
	item := &models.CloudStorage{
		ID:     "storage-cleanup-intent",
		UserID: "owner-1",
		AppID:  "app-1",
		Name:   "release.zip",
		Path:   "apps/app-1/release.zip",
	}
	require.NoError(t, db.Create(item).Error)

	task, err := service.DeleteCloudStorageFileAndQueueCleanup(item)
	require.NoError(t, err)
	require.Equal(t, models.AppFileCleanupResourceCloudStorageFile, task.ResourceType)
	require.Equal(t, item.ID, task.ResourceKey)
	require.Equal(t, item.Path, task.ResourcePath)
	require.Equal(t, models.AppFileCleanupStatusPending, task.Status)

	_, err = service.GetCloudStorageFileForUser(item.ID, item.UserID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	deleted, err := service.GetCloudStorageFileForUserIncludingDeleted(item.ID, item.UserID)
	require.NoError(t, err)
	require.True(t, deleted.DeletedAt.Valid)
	require.True(t, deleted.DeletePending)

	var storedTask models.AppFileCleanupTask
	require.NoError(t, db.First(&storedTask, "id = ?", task.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusPending, storedTask.Status)

	_, err = service.DeleteCloudStorageFileAndQueueCleanup(item)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestDeleteCloudStorageFileAndQueueCleanupRollsBackInvalidTask(t *testing.T) {
	db := setupCloudManagementServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.AppFileCleanupTask{}))
	service := NewCloudManagementService(db)
	item := &models.CloudStorage{
		ID:     "storage-cleanup-invalid-task",
		UserID: "owner-1",
		AppID:  "app-1",
		Name:   "invalid-path.txt",
		Path:   " ",
	}
	require.NoError(t, db.Create(item).Error)

	task, err := service.DeleteCloudStorageFileAndQueueCleanup(item)
	require.ErrorIs(t, err, ErrAppFileCleanupInvalidTask)
	require.Nil(t, task)

	var stored models.CloudStorage
	require.NoError(t, db.First(&stored, "id = ?", item.ID).Error)
	require.False(t, stored.DeletedAt.Valid)
	require.False(t, stored.DeletePending)
	var taskCount int64
	require.NoError(t, db.Model(&models.AppFileCleanupTask{}).Count(&taskCount).Error)
	require.Zero(t, taskCount)
}
