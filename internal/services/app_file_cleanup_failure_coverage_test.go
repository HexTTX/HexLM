package services

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestDataHostFileTaskFailureDecisions(t *testing.T) {
	t.Run("a task without an object is terminalized", func(t *testing.T) {
		env := setupAppFileCleanupTestEnv(t)
		task := &models.AppFileCleanupTask{
			AppID: "app-file-cleanup-invalid", ResourceType: models.AppFileCleanupResourceDataHostFile, ResourcePath: "person",
			Status: models.AppFileCleanupStatusPending, NextAttemptAt: env.now,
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

	t.Run("a lookup failure is retried", func(t *testing.T) {
		env := setupAppFileCleanupTestEnv(t)
		task := &models.AppFileCleanupTask{
			AppID: "app-file-cleanup-query-failure", ResourceType: models.AppFileCleanupResourceDataHostFile,
			ResourceKey: "object", ResourcePath: "person", Status: models.AppFileCleanupStatusPending, NextAttemptAt: env.now,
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

func TestDataHostFileTaskPropagatesWriteFailure(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	tx := env.db.Begin()
	require.NoError(t, tx.Error)
	require.NoError(t, tx.Rollback().Error)

	task, err := env.cleanupService.CreateDataHostFileTask(tx, "app", "person", "object")
	require.Error(t, err)
	require.Nil(t, task)
}
