/******************************************************************************
 *  File: internal/services/app_file_cleanup_file_coverage_test.go
 *  Description: Coverage tests for cloud storage file cleanup tasks
 ******************************************************************************/

package services

import (
	"os"
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAppFileCleanupServiceCloudStorageFileTaskLifecycle(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.CloudStorage{}))

	item := &models.CloudStorage{
		ID:            "cloud-file-coverage",
		AppID:         "app-file-coverage",
		Name:          "release.zip",
		Path:          "apps/app-file-coverage/release.zip",
		UserID:        "owner-file-coverage",
		DeletePending: true,
		DeletedAt:     gorm.DeletedAt{Valid: true},
	}
	require.NoError(t, env.db.Unscoped().Create(item).Error)

	task, err := env.cleanupService.CreateCloudStorageFileTask(env.db, item)
	require.NoError(t, err)
	require.Equal(t, models.AppFileCleanupResourceCloudStorageFile, task.ResourceType)
	require.Equal(t, item.ID, task.ResourceKey)
	require.Equal(t, item.Path, task.ResourcePath)

	found, err := env.cleanupService.FindCloudStorageFileTask(item.ID)
	require.NoError(t, err)
	require.Equal(t, task.ID, found.ID)

	needed, err := env.cleanupService.cloudStorageFileCleanupNeeded(task)
	require.NoError(t, err)
	require.True(t, needed)

	require.NoError(t, env.db.Model(&models.CloudStorage{}).Unscoped().Where("id = ?", item.ID).Updates(map[string]any{
		"delete_pending": false,
	}).Error)
	needed, err = env.cleanupService.cloudStorageFileCleanupNeeded(task)
	require.NoError(t, err)
	require.False(t, needed)

	require.NoError(t, env.db.Model(&models.CloudStorage{}).Unscoped().Where("id = ?", item.ID).Updates(map[string]any{
		"delete_pending": true,
	}).Error)
	env.cleanupService.removeFile = func(string) error { return nil }
	processed, err := env.cleanupService.ProcessTask(task.ID)
	require.NoError(t, err)
	require.True(t, processed)
	var completed models.AppFileCleanupTask
	require.NoError(t, env.db.First(&completed, "id = ?", task.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusCompleted, completed.Status)

	missingTask, err := env.cleanupService.FindCloudStorageFileTask("missing-file")
	require.NoError(t, err)
	require.Nil(t, missingTask)
	_, err = env.cleanupService.FindCloudStorageFileTask(" ")
	require.ErrorIs(t, err, ErrAppFileCleanupInvalidTask)
}

func TestAppFileCleanupServiceCloudStorageFileDeletionTreatsMissingFileAsComplete(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	env.cleanupService.removeFile = func(string) error { return os.ErrNotExist }
	task := &models.AppFileCleanupTask{
		ID:           "cloud-file-delete-coverage",
		ResourceType: models.AppFileCleanupResourceCloudStorageFile,
		Status:       models.AppFileCleanupStatusProcessing,
		AttemptCount: 1,
		ResourcePath: "apps/app-file-coverage/release.zip",
		AppID:        "app-file-coverage",
	}

	require.NoError(t, env.cleanupService.removeFileWithLease(task, task.ResourcePath))
}
