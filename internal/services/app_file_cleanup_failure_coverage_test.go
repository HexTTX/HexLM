/******************************************************************************
 *  File: internal/services/app_file_cleanup_failure_coverage_test.go
 *  Description: Coverage tests for cloud storage cleanup failure decisions
 ******************************************************************************/

package services

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestAppFileCleanupServiceCloudStorageFileTaskFailureDecisions(t *testing.T) {
	t.Run("invalid task is terminalized", func(t *testing.T) {
		env := setupAppFileCleanupTestEnv(t)
		task := &models.AppFileCleanupTask{
			AppID:         "app-file-cleanup-invalid",
			ResourceType:  models.AppFileCleanupResourceCloudStorageFile,
			ResourcePath:  "apps/app-file-cleanup-invalid/release.zip",
			Status:        models.AppFileCleanupStatusPending,
			NextAttemptAt: env.now,
		}
		require.NoError(t, env.db.Create(task).Error)

		processed, err := env.cleanupService.ProcessTask(task.ID)
		require.NoError(t, err)
		require.True(t, processed)

		var stored models.AppFileCleanupTask
		require.NoError(t, env.db.First(&stored, "id = ?", task.ID).Error)
		require.Equal(t, models.AppFileCleanupStatusTerminal, stored.Status)
		require.Contains(t, stored.LastError, "invalid application file cleanup task")
	})

	t.Run("missing source index completes without deletion", func(t *testing.T) {
		env := setupAppFileCleanupTestEnv(t)
		require.NoError(t, env.db.AutoMigrate(&models.CloudStorage{}))
		task := &models.AppFileCleanupTask{
			AppID:         "app-file-cleanup-missing",
			ResourceType:  models.AppFileCleanupResourceCloudStorageFile,
			ResourceKey:   "missing-source-index",
			ResourcePath:  "apps/app-file-cleanup-missing/release.zip",
			Status:        models.AppFileCleanupStatusPending,
			NextAttemptAt: env.now,
		}
		require.NoError(t, env.db.Create(task).Error)

		deleted := false
		env.cleanupService.removeFile = func(string) error {
			deleted = true
			return nil
		}
		processed, err := env.cleanupService.ProcessTask(task.ID)
		require.NoError(t, err)
		require.True(t, processed)
		require.False(t, deleted)

		var stored models.AppFileCleanupTask
		require.NoError(t, env.db.First(&stored, "id = ?", task.ID).Error)
		require.Equal(t, models.AppFileCleanupStatusCompleted, stored.Status)
	})

	t.Run("source lookup failure is retried", func(t *testing.T) {
		env := setupAppFileCleanupTestEnv(t)
		task := &models.AppFileCleanupTask{
			AppID:         "app-file-cleanup-query-failure",
			ResourceType:  models.AppFileCleanupResourceCloudStorageFile,
			ResourceKey:   "source-index-query-failure",
			ResourcePath:  "apps/app-file-cleanup-query-failure/release.zip",
			Status:        models.AppFileCleanupStatusPending,
			NextAttemptAt: env.now,
		}
		require.NoError(t, env.db.Create(task).Error)

		processed, err := env.cleanupService.ProcessTask(task.ID)
		require.NoError(t, err)
		require.True(t, processed)

		var stored models.AppFileCleanupTask
		require.NoError(t, env.db.First(&stored, "id = ?", task.ID).Error)
		require.Equal(t, models.AppFileCleanupStatusFailed, stored.Status)
		require.Contains(t, stored.LastError, "no such table")
	})
}

func TestAppFileCleanupServiceCreateCloudStorageFileTaskPropagatesWriteFailure(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	tx := env.db.Begin()
	require.NoError(t, tx.Error)
	require.NoError(t, tx.Rollback().Error)

	task, err := env.cleanupService.CreateCloudStorageFileTask(tx, &models.CloudStorage{
		ID:    "cloud-file-task-write-failure",
		AppID: "app-file-task-write-failure",
		Path:  "apps/app-file-task-write-failure/release.zip",
	})
	require.Error(t, err)
	require.Nil(t, task)
}
