/******************************************************************************
 *  File: internal/services/announcement_task_coverage_test.go
 *  Description: Supplementary coverage tests for announcement_task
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
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestAnnouncementServiceTaskSendingAndCompletionTransitions(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	now := time.Date(2026, 8, 24, 10, 30, 0, 0, time.UTC)
	require.NoError(t, db.Exec("ALTER TABLE announcement_tasks ADD COLUMN sent_at DATETIME").Error)
	require.NoError(t, db.Exec("ALTER TABLE announcement_tasks ADD COLUMN target_count INTEGER").Error)

	task := &models.AnnouncementTask{
		TaskID: "task-send-complete",
		UserID: "owner",
		AppID:  "app-1",
		Title:  "Scheduled notice",
		Target: "all",
		Status: models.AnnouncementTaskStatusPending,
	}
	require.NoError(t, service.CreateAnnouncementTask(task))

	require.NoError(t, service.MarkAnnouncementTaskSending(task))
	var sending models.AnnouncementTask
	require.NoError(t, db.First(&sending, "task_id = ?", task.TaskID).Error)
	require.Equal(t, models.AnnouncementTaskStatusSending, sending.Status)
	require.Equal(t, 0, sending.Progress)

	require.NoError(t, service.CompleteAnnouncementTask(&sending, 12, now))
	var completed struct {
		Status      string
		Progress    int
		SentAt      time.Time
		TargetCount int64
	}
	require.NoError(t, db.Table("announcement_tasks").
		Select("status, progress, sent_at, target_count").
		Where("task_id = ?", task.TaskID).Scan(&completed).Error)
	require.Equal(t, models.AnnouncementTaskStatusCompleted, completed.Status)
	require.Equal(t, 100, completed.Progress)
	require.True(t, completed.SentAt.Equal(now))
	require.Equal(t, int64(12), completed.TargetCount)

	require.ErrorIs(t, service.MarkAnnouncementTaskSending(&sending), ErrAnnouncementTaskStateConflict)
}

func TestAnnouncementServiceExecuteTaskHandlesEmptyAudienceAndFailures(t *testing.T) {
	t.Run("online audience without sessions", func(t *testing.T) {
		db := setupAnnouncementServiceTestDB(t)
		service := NewAnnouncementService(db)
		count, err := service.ExecuteAnnouncementTask(&models.AnnouncementTask{AppID: "app-1", Target: "online"}, time.Now())
		require.NoError(t, err)
		require.Zero(t, count)
		var announcements []models.Announcement
		require.NoError(t, db.Find(&announcements).Error)
		require.Empty(t, announcements)
	})

	t.Run("version audience matches nobody yet", func(t *testing.T) {
		db := setupAnnouncementServiceTestDB(t)
		service := NewAnnouncementService(db)
		count, err := service.ExecuteAnnouncementTask(&models.AnnouncementTask{
			AppID: "app-1", Target: "version", TargetVersion: "3.7.1",
		}, time.Now())
		require.NoError(t, err)
		require.Zero(t, count)
		var announcements []models.Announcement
		require.NoError(t, db.Find(&announcements).Error)
		require.Empty(t, announcements)
	})

	t.Run("online audience query failure", func(t *testing.T) {
		db := setupAnnouncementServiceTestDB(t)
		service := NewAnnouncementService(db)
		require.NoError(t, db.Migrator().DropTable(&models.Session{}))
		_, err := service.ExecuteAnnouncementTask(&models.AnnouncementTask{AppID: "app-1", Target: "online"}, time.Now())
		require.Error(t, err)
	})

	t.Run("target count query failure", func(t *testing.T) {
		db := setupAnnouncementServiceTestDB(t)
		service := NewAnnouncementService(db)
		require.NoError(t, db.Migrator().DropTable(&models.EndUser{}))
		_, err := service.ExecuteAnnouncementTask(&models.AnnouncementTask{AppID: "app-1", Target: "all"}, time.Now())
		require.Error(t, err)
	})

	t.Run("announcement persistence failure", func(t *testing.T) {
		db := setupAnnouncementServiceTestDB(t)
		service := NewAnnouncementService(db)
		require.NoError(t, db.Create(&models.EndUser{
			EndUserID: "user-active", AppID: "app-1", Mode: models.EndUserModeAccount, CreatedAt: time.Now(),
		}).Error)
		require.NoError(t, db.Migrator().DropTable(&models.Announcement{}))
		_, err := service.ExecuteAnnouncementTask(&models.AnnouncementTask{AppID: "app-1", Target: "all"}, time.Now())
		require.Error(t, err)
	})
}
