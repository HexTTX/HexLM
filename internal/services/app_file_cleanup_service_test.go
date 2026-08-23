/******************************************************************************
 *  File: internal/services/app_file_cleanup_service_test.go
 *  Description: Unit tests for app_file_cleanup_service module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type appFileCleanupTestEnv struct {
	db             *gorm.DB
	now            time.Time
	versionRoot    string
	storageRoot    string
	removeAll      func(string) error
	removeAllCalls []string
	cleanupService *AppFileCleanupService
}

func setupAppFileCleanupTestEnv(t *testing.T) *appFileCleanupTestEnv {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.AppFileCleanupTask{}))
	t.Cleanup(func() {
		sqlDB, dbErr := db.DB()
		require.NoError(t, dbErr)
		require.NoError(t, sqlDB.Close())
	})

	env := &appFileCleanupTestEnv{
		db:          db,
		now:         time.Date(2026, time.July, 22, 2, 30, 0, 0, time.UTC),
		versionRoot: filepath.Join(t.TempDir(), "versions"),
		storageRoot: filepath.Join(t.TempDir(), "storage"),
	}
	env.removeAll = func(path string) error {
		env.removeAllCalls = append(env.removeAllCalls, path)
		return os.RemoveAll(path)
	}
	env.cleanupService = newAppFileCleanupService(
		db,
		func() time.Time { return env.now },
		func(path string) error { return env.removeAll(path) },
		os.Remove,
		func() string { return env.versionRoot },
		func() string { return env.storageRoot },
	)
	return env
}

func TestAppFileCleanupServiceCreatesOneTaskForEachOwnedDirectory(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)

	tasks, err := env.cleanupService.CreateTasks(env.db, "app-cleanup")
	require.NoError(t, err)
	require.Len(t, tasks, 2)

	resourceTypes := []string{tasks[0].ResourceType, tasks[1].ResourceType}
	sort.Strings(resourceTypes)
	require.Equal(t, []string{
		models.AppFileCleanupResourceCloudStorage,
		models.AppFileCleanupResourceVersionUpload,
	}, resourceTypes)

	for _, task := range tasks {
		require.Equal(t, "app-cleanup", task.AppID)
		require.Equal(t, models.AppFileCleanupStatusPending, task.Status)
		require.Equal(t, env.now, task.NextAttemptAt)
	}

	var count int64
	require.NoError(t, env.db.Model(&models.AppFileCleanupTask{}).Where("app_id = ?", "app-cleanup").Count(&count).Error)
	require.EqualValues(t, 2, count)
}

func TestAppFileCleanupServiceProcessesOwnedDirectoriesAndTreatsMissingAsComplete(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	appID := "app-cleanup-success"
	require.NoError(t, os.MkdirAll(filepath.Join(env.versionRoot, appID), 0750))
	require.NoError(t, os.MkdirAll(filepath.Join(env.storageRoot, "apps", appID), 0750))
	require.NoError(t, os.WriteFile(filepath.Join(env.versionRoot, appID, "release.zip"), []byte("version"), 0600))

	tasks, err := env.cleanupService.CreateTasks(env.db, appID)
	require.NoError(t, err)
	for _, task := range tasks {
		processed, err := env.cleanupService.ProcessTask(task.ID)
		require.NoError(t, err)
		require.True(t, processed)
	}

	require.NoDirExists(t, filepath.Join(env.versionRoot, appID))
	require.NoDirExists(t, filepath.Join(env.storageRoot, "apps", appID))

	var completed int64
	require.NoError(t, env.db.Model(&models.AppFileCleanupTask{}).Where("status = ?", models.AppFileCleanupStatusCompleted).Count(&completed).Error)
	require.EqualValues(t, 2, completed)
}

func TestAppFileCleanupServicePersistsFailureThenRetries(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	appID := "app-cleanup-retry"
	tasks, err := env.cleanupService.CreateTasks(env.db, appID)
	require.NoError(t, err)

	forcedFailure := errors.New("directory temporarily locked")
	env.removeAll = func(string) error { return forcedFailure }
	processed, err := env.cleanupService.ProcessTask(tasks[0].ID)
	require.NoError(t, err)
	require.True(t, processed)

	var failed models.AppFileCleanupTask
	require.NoError(t, env.db.First(&failed, "id = ?", tasks[0].ID).Error)
	require.Equal(t, models.AppFileCleanupStatusFailed, failed.Status)
	require.Equal(t, 1, failed.AttemptCount)
	require.Equal(t, forcedFailure.Error(), failed.LastError)
	require.Equal(t, env.now.Add(appFileCleanupInitialRetryDelay), failed.NextAttemptAt)

	env.now = failed.NextAttemptAt
	env.removeAll = os.RemoveAll
	result, err := env.cleanupService.ProcessDueTasks(10)
	require.NoError(t, err)
	require.Equal(t, 2, result.Completed)

	require.NoError(t, env.db.First(&failed, "id = ?", tasks[0].ID).Error)
	require.Equal(t, models.AppFileCleanupStatusCompleted, failed.Status)
	require.Equal(t, 2, failed.AttemptCount)
}

func TestAppFileCleanupServiceReclaimsStaleProcessingTask(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	tasks, err := env.cleanupService.CreateTasks(env.db, "app-cleanup-stale")
	require.NoError(t, err)
	staleAt := env.now.Add(-appFileCleanupProcessingLease - time.Second)
	require.NoError(t, env.db.Model(&models.AppFileCleanupTask{}).Where("id = ?", tasks[0].ID).Updates(map[string]any{
		"status":                models.AppFileCleanupStatusProcessing,
		"processing_started_at": staleAt,
		"attempt_count":         1,
	}).Error)

	result, err := env.cleanupService.ProcessDueTasks(10)
	require.NoError(t, err)
	require.Equal(t, 2, result.Completed)

	var task models.AppFileCleanupTask
	require.NoError(t, env.db.First(&task, "id = ?", tasks[0].ID).Error)
	require.Equal(t, models.AppFileCleanupStatusCompleted, task.Status)
	require.Equal(t, 2, task.AttemptCount)
}

func TestAppFileCleanupServiceRejectsUnsafeTaskBeforeFilesystemDeletion(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	unsafeTask := models.AppFileCleanupTask{
		AppID:         "..\\outside",
		ResourceType:  models.AppFileCleanupResourceVersionUpload,
		Status:        models.AppFileCleanupStatusPending,
		NextAttemptAt: env.now,
	}
	require.NoError(t, env.db.Create(&unsafeTask).Error)

	processed, err := env.cleanupService.ProcessTask(unsafeTask.ID)
	require.NoError(t, err)
	require.True(t, processed)
	require.Empty(t, env.removeAllCalls)

	var failed models.AppFileCleanupTask
	require.NoError(t, env.db.First(&failed, "id = ?", unsafeTask.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusTerminal, failed.Status)
	require.Contains(t, failed.LastError, "unsafe")
}

func TestAppFileCleanupServiceRejectsIntermediateSymlinkEscape(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	appID := "app-cleanup-symlink-escape"
	escapeRoot := t.TempDir()
	escapeDirectory := filepath.Join(escapeRoot, appID)
	require.NoError(t, os.MkdirAll(escapeDirectory, 0750))
	sentinel := filepath.Join(escapeDirectory, "must-remain.txt")
	require.NoError(t, os.WriteFile(sentinel, []byte("outside"), 0600))

	require.NoError(t, os.MkdirAll(env.storageRoot, 0750))
	if err := os.Symlink(escapeRoot, filepath.Join(env.storageRoot, "apps")); err != nil {
		t.Skipf("symbolic links are unavailable in this test environment: %v", err)
	}

	task := models.AppFileCleanupTask{
		AppID:         appID,
		ResourceType:  models.AppFileCleanupResourceCloudStorage,
		Status:        models.AppFileCleanupStatusPending,
		NextAttemptAt: env.now,
	}
	require.NoError(t, env.db.Create(&task).Error)

	processed, err := env.cleanupService.ProcessTask(task.ID)
	require.NoError(t, err)
	require.True(t, processed)
	require.Empty(t, env.removeAllCalls)
	require.FileExists(t, sentinel)

	var failed models.AppFileCleanupTask
	require.NoError(t, env.db.First(&failed, "id = ?", task.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusTerminal, failed.Status)
	require.Contains(t, failed.LastError, "escapes root")
}

func TestAppFileCleanupServiceTerminalizesUnknownResourceType(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	task := models.AppFileCleanupTask{
		AppID:         "app-cleanup-invalid-resource",
		ResourceType:  "unknown",
		Status:        models.AppFileCleanupStatusPending,
		NextAttemptAt: env.now,
	}
	require.NoError(t, env.db.Create(&task).Error)

	processed, err := env.cleanupService.ProcessTask(task.ID)
	require.NoError(t, err)
	require.True(t, processed)

	require.NoError(t, env.db.First(&task, "id = ?", task.ID).Error)
	require.Equal(t, models.AppFileCleanupStatusTerminal, task.Status)
	require.Contains(t, task.LastError, "unknown resource type")
	result, err := env.cleanupService.ProcessDueTasks(1)
	require.NoError(t, err)
	require.Zero(t, result.Claimed)
}

func TestAppFileCleanupRetryDelayCapsLargeAttempt(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	require.Equal(t, appFileCleanupMaxRetryDelay, appFileCleanupRetryDelay(maxInt))
}

func TestAppFileCleanupServiceDoesNotClaimCompletedTaskTwice(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	tasks, err := env.cleanupService.CreateTasks(env.db, "app-cleanup-once")
	require.NoError(t, err)

	processed, err := env.cleanupService.ProcessTask(tasks[0].ID)
	require.NoError(t, err)
	require.True(t, processed)
	processed, err = env.cleanupService.ProcessTask(tasks[0].ID)
	require.NoError(t, err)
	require.False(t, processed)
	require.Len(t, env.removeAllCalls, 1)
}

func TestAppFileCleanupSchedulerProcessesDueTasksOnStartupAndStops(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	_, err := env.cleanupService.CreateTasks(env.db, "app-cleanup-scheduler")
	require.NoError(t, err)

	scheduler := newAppFileCleanupScheduler(env.cleanupService, time.Hour)
	done := make(chan struct{})
	go func() {
		scheduler.run()
		close(done)
	}()

	require.Eventually(t, func() bool {
		var completed int64
		err := env.db.Model(&models.AppFileCleanupTask{}).Where("status = ?", models.AppFileCleanupStatusCompleted).Count(&completed).Error
		return err == nil && completed == 2
	}, time.Second, time.Millisecond)

	scheduler.stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, scheduler.wait(ctx))
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup scheduler did not exit")
	}
}

func TestNewAppFileCleanupSchedulerNormalizesInvalidInterval(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	scheduler := newAppFileCleanupScheduler(env.cleanupService, 0)

	require.Equal(t, AppFileCleanupCheckInterval, scheduler.interval)
	require.Nil(t, scheduler.ticker)
}

func TestAppFileCleanupSchedulerStopWaitsForProcessing(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	_, err := env.cleanupService.CreateTasks(env.db, "app-cleanup-blocked")
	require.NoError(t, err)

	started := make(chan struct{})
	release := make(chan struct{})
	env.cleanupService.removeAll = func(string) error {
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		return nil
	}
	scheduler := newAppFileCleanupScheduler(env.cleanupService, time.Hour)
	runDone := make(chan struct{})
	go func() {
		scheduler.run()
		close(runDone)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("cleanup processing did not start")
	}

	scheduler.stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	waitDone := make(chan error, 1)
	go func() { waitDone <- scheduler.wait(ctx) }()
	select {
	case <-waitDone:
		t.Fatal("scheduler wait returned while cleanup processing was blocked")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	require.NoError(t, <-waitDone)
	select {
	case <-runDone:
	case <-time.After(time.Second):
		t.Fatal("cleanup scheduler did not stop after processing completed")
	}
}

func TestAppFileCleanupServiceBoundsSlowDeletion(t *testing.T) {
	env := setupAppFileCleanupTestEnv(t)
	tasks, err := env.cleanupService.CreateTasks(env.db, "app-cleanup-deadline")
	require.NoError(t, err)
	oldTimeout := appFileCleanupDeleteTimeout
	appFileCleanupDeleteTimeout = 20 * time.Millisecond
	t.Cleanup(func() { appFileCleanupDeleteTimeout = oldTimeout })
	env.cleanupService.removeAll = func(string) error {
		time.Sleep(100 * time.Millisecond)
		return nil
	}
	completed, err := env.cleanupService.ProcessTask(tasks[0].ID)
	require.True(t, completed)
	require.NoError(t, err)
	var stored models.AppFileCleanupTask
	require.NoError(t, env.db.First(&stored, "id = ?", tasks[0].ID).Error)
	require.Equal(t, models.AppFileCleanupStatusFailed, stored.Status)
	require.Contains(t, stored.LastError, "deadline")
}
