/******************************************************************************
 *  File: internal/services/app_file_cleanup_file_coverage_test.go
 *  Description: Coverage tests for cloud storage file cleanup tasks
 ******************************************************************************/

package services

import (
	"os"
	"path/filepath"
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

func TestAppFileCleanupServiceProcessesMatchingDeletedCloudStorageFile(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.CloudStorage{}))

	const appID = "app-file-cleanup-process"
	relativePath := "apps/" + appID + "/releases/current.zip"
	target := filepath.Join(env.storageRoot, "apps", appID, "releases", "current.zip")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0750))
	require.NoError(t, os.WriteFile(target, []byte("release"), 0600))

	item := &models.CloudStorage{
		ID:            "cloud-file-cleanup-process",
		AppID:         appID,
		Name:          "current.zip",
		Path:          relativePath,
		UserID:        "owner-file-cleanup-process",
		DeletePending: true,
		DeletedAt:     gorm.DeletedAt{Valid: true, Time: env.now},
	}
	require.NoError(t, env.db.Unscoped().Create(item).Error)
	task, err := env.cleanupService.CreateCloudStorageFileTask(env.db, item)
	require.NoError(t, err)

	processed, err := env.cleanupService.ProcessTask(task.ID)
	require.NoError(t, err)
	require.True(t, processed)
	require.NoFileExists(t, target)

	var completed models.AppFileCleanupTask
	require.NoError(t, env.db.First(&completed, "id = ?", task.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusCompleted, completed.Status)
}

func TestAppFileCleanupServiceCompletesStaleCloudStorageFileTaskWithoutDeletion(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.CloudStorage{}))

	const appID = "app-file-cleanup-stale"
	item := &models.CloudStorage{
		ID:            "cloud-file-cleanup-stale",
		AppID:         appID,
		Name:          "renamed.zip",
		Path:          "apps/" + appID + "/releases/renamed.zip",
		UserID:        "owner-file-cleanup-stale",
		DeletePending: true,
		DeletedAt:     gorm.DeletedAt{Valid: true, Time: env.now},
	}
	require.NoError(t, env.db.Unscoped().Create(item).Error)
	task := &models.AppFileCleanupTask{
		AppID:         appID,
		ResourceType:  models.AppFileCleanupResourceCloudStorageFile,
		ResourceKey:   item.ID,
		ResourcePath:  "apps/" + appID + "/releases/previous.zip",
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

	var completed models.AppFileCleanupTask
	require.NoError(t, env.db.First(&completed, "id = ?", task.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusCompleted, completed.Status)
}

func TestAppFileCleanupCloudStorageFileValidatesAppScopedRelativePath(t *testing.T) {
	root := t.TempDir()
	const appID = "app-file-cleanup-target"

	target, err := appFileCleanupCloudStorageFile(root, appID, "apps/"+appID+"/releases/current.zip")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "apps", appID, "releases", "current.zip"), target)

	for name, input := range map[string]struct {
		appID string
		path  string
	}{
		"unsafe application identifier": {appID: "../outside", path: "apps/app-file-cleanup-target/release.zip"},
		"empty file path":               {appID: appID, path: " "},
		"absolute file path":            {appID: appID, path: filepath.Join(root, "outside.zip")},
		"current directory":             {appID: appID, path: "."},
		"parent directory":              {appID: appID, path: ".."},
		"parent path escape":            {appID: appID, path: filepath.Join("..", "outside.zip")},
		"other application path":        {appID: appID, path: "apps/other-app/release.zip"},
		"application directory path":    {appID: appID, path: "apps/" + appID},
	} {
		t.Run(name, func(t *testing.T) {
			target, err := appFileCleanupCloudStorageFile(root, input.appID, input.path)
			require.ErrorIs(t, err, ErrAppFileCleanupInvalidTask)
			require.Empty(t, target)
		})
	}

	_, err = appFileCleanupCloudStorageFile("", appID, "apps/"+appID+"/release.zip")
	require.ErrorIs(t, err, ErrAppFileCleanupInvalidTask)
}

func TestAppFileCleanupServiceResolveTaskTargetKeepsFileAndDirectoryScopesSeparate(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	const appID = "app-file-cleanup-scope"

	fileTarget, err := env.cleanupService.resolveTaskTarget(&models.AppFileCleanupTask{
		AppID:        appID,
		ResourceType: models.AppFileCleanupResourceCloudStorageFile,
		ResourcePath: "apps/" + appID + "/nested/file.zip",
	})
	require.NoError(t, err)
	require.Equal(t, filepath.Join(env.storageRoot, "apps", appID, "nested", "file.zip"), fileTarget)

	directoryTarget, err := env.cleanupService.resolveTaskTarget(&models.AppFileCleanupTask{
		AppID:        appID,
		ResourceType: models.AppFileCleanupResourceCloudStorage,
	})
	require.NoError(t, err)
	require.Equal(t, filepath.Join(env.storageRoot, "apps", appID), directoryTarget)
}
