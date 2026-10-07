package services

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestDataHostFileTaskRemovesTheFileOnceNoRowNamesIt(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.DataHostObject{}))
	const appID, person = "app-file-cleanup", "person-1"
	target := filepath.Join(env.storageRoot, appID, person, "object-1")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0750))
	require.NoError(t, os.WriteFile(target, []byte("sealed"), 0600))

	// A row still naming the object keeps the file.
	require.NoError(t, env.db.Create(&models.DataHostObject{ObjectID: "object-1", AppID: appID, EndUserID: person, Key: "a", SizeBytes: 1, UploadedAt: time.Now()}).Error)
	task, err := env.cleanupService.CreateDataHostFileTask(env.db, appID, person, "object-1")
	require.NoError(t, err)
	require.Equal(t, models.AppFileCleanupResourceDataHostFile, task.ResourceType)
	processed, err := env.cleanupService.ProcessTask(task.ID)
	require.NoError(t, err)
	require.True(t, processed)
	require.FileExists(t, target)

	require.NoError(t, env.db.Where("object_id = ?", "object-1").Delete(&models.DataHostObject{}).Error)
	again, err := env.cleanupService.CreateDataHostFileTask(env.db, appID, person, "object-1")
	require.Error(t, err, "one task per object")
	require.Nil(t, again)
	require.NoError(t, env.db.Model(&models.AppFileCleanupTask{}).Where("id = ?", task.ID).
		Updates(map[string]any{"status": models.AppFileCleanupStatusPending}).Error)
	processed, err = env.cleanupService.ProcessTask(task.ID)
	require.NoError(t, err)
	require.True(t, processed)
	require.NoFileExists(t, target)
}

func TestDataHostUserTaskRemovesTheIdentitysFolder(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	const appID = "app-user-cleanup"
	folder := filepath.Join(env.storageRoot, appID, "person-1")
	require.NoError(t, os.MkdirAll(folder, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "object-1"), []byte("sealed"), 0600))
	kept := filepath.Join(env.storageRoot, appID, "person-2")
	require.NoError(t, os.MkdirAll(kept, 0750))

	task, err := env.cleanupService.CreateDataHostUserTask(env.db, appID, "person-1")
	require.NoError(t, err)
	processed, err := env.cleanupService.ProcessTask(task.ID)
	require.NoError(t, err)
	require.True(t, processed)
	require.NoDirExists(t, folder)
	require.DirExists(t, kept)
}

func TestDataHostTasksRefuseUnsafeNames(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	for _, names := range [][3]string{{"../app", "p", "o"}, {"app", "p/../q", "o"}, {"app", "p", ".."}, {"app", "", "o"}} {
		_, err := env.cleanupService.CreateDataHostFileTask(env.db, names[0], names[1], names[2])
		require.ErrorIs(t, err, ErrAppFileCleanupInvalidTask, names)
	}
	_, err := env.cleanupService.CreateDataHostUserTask(env.db, "app", "..")
	require.ErrorIs(t, err, ErrAppFileCleanupInvalidTask)

	root := t.TempDir()
	target, err := appFileCleanupDataHostFile(root, "app", "person", "object")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "app", "person", "object"), target)
	_, err = appFileCleanupDataHostFile(root, "app", "person", "..\\object")
	require.ErrorIs(t, err, ErrAppFileCleanupInvalidTask)

	// A task written by hand with an unsafe identity never reaches the disk.
	task := &models.AppFileCleanupTask{AppID: "app", ResourceType: models.AppFileCleanupResourceDataHostUser, ResourceKey: "../x",
		Status: models.AppFileCleanupStatusPending, NextAttemptAt: env.now}
	require.NoError(t, env.db.Create(task).Error)
	processed, err := env.cleanupService.ProcessTask(task.ID)
	require.NoError(t, err)
	require.True(t, processed)
	require.Empty(t, env.removeAllCalls)
	require.NoError(t, env.db.First(task, "id = ?", task.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusTerminal, task.Status)
}
