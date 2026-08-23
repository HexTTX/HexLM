/******************************************************************************
 *  File: internal/services/announcement_service_test.go
 *  Description: Unit tests for announcement_service module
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAnnouncementServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.Announcement{},
		&models.AnnouncementReceipt{},
		&models.AnnouncementTask{},
		&models.LicenseUser{},
		&models.Session{},
	))
	require.NoError(t, db.Exec("ALTER TABLE license_users ADD COLUMN is_vip boolean DEFAULT false").Error)
	return db
}

func TestAnnouncementServiceListAndOwnership(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	items := []models.Announcement{
		{AnnouncementID: "ann-pinned", UserID: "owner-1", AppID: "app-1", Title: "Pinned", Type: models.AnnouncementTypePopup, Status: models.AnnouncementStatusPublished, Pinned: true, Priority: 1, CreatedAt: now},
		{AnnouncementID: "ann-high", UserID: "owner-1", AppID: "app-1", Title: "High", Type: models.AnnouncementTypePopup, Status: models.AnnouncementStatusPublished, Priority: 9, CreatedAt: now.Add(time.Hour)},
		{AnnouncementID: "ann-banner", UserID: "owner-1", AppID: "app-1", Title: "Banner", Type: models.AnnouncementTypeBanner, Status: models.AnnouncementStatusDraft, Priority: 10},
		{AnnouncementID: "ann-other-app", UserID: "owner-1", AppID: "app-2", Title: "Other App", Type: models.AnnouncementTypePopup, Status: models.AnnouncementStatusPublished},
		{AnnouncementID: "ann-other-owner", UserID: "owner-2", AppID: "app-1", Title: "Other Owner", Type: models.AnnouncementTypePopup, Status: models.AnnouncementStatusPublished},
	}
	for _, item := range items {
		require.NoError(t, db.Create(&item).Error)
	}

	result, err := service.ListAnnouncements("owner-1", AnnouncementFilters{
		AppID:  "app-1",
		Status: models.AnnouncementStatusPublished,
		Type:   models.AnnouncementTypePopup,
	}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 2)
	require.Equal(t, "ann-pinned", result.Items[0].AnnouncementID)
	require.Equal(t, "ann-high", result.Items[1].AnnouncementID)

	item, err := service.GetAnnouncementForUser("ann-pinned", "owner-1")
	require.NoError(t, err)
	require.Equal(t, "Pinned", item.Title)

	_, err = service.GetAnnouncementForUser("ann-other-owner", "owner-1")
	require.Error(t, err)
}

func TestAnnouncementServiceCreateUpdateDeleteAndPublish(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	item := &models.Announcement{AnnouncementID: "ann-created", UserID: "owner-1", AppID: "app-1", Title: "Created", Type: models.AnnouncementTypePopup, Status: models.AnnouncementStatusDraft}
	require.NoError(t, service.CreateAnnouncement(item))

	stored, err := service.GetAnnouncementForUser("ann-created", "owner-1")
	require.NoError(t, err)
	updated, err := service.UpdateAnnouncement(stored, map[string]interface{}{"title": "Updated", "priority": 5})
	require.NoError(t, err)
	require.Equal(t, "Updated", updated.Title)
	require.Equal(t, 5, updated.Priority)

	publishedAt := time.Date(2026, 5, 15, 11, 0, 0, 0, time.UTC)
	require.NoError(t, service.PublishAnnouncement(updated, publishedAt))
	published, err := service.GetAnnouncementForUser("ann-created", "owner-1")
	require.NoError(t, err)
	require.Equal(t, models.AnnouncementStatusPublished, published.Status)
	require.NotNil(t, published.PublishedAt)
	require.True(t, published.PublishedAt.Equal(publishedAt))

	require.NoError(t, service.DeleteAnnouncement(published))
	_, err = service.GetAnnouncementForUser("ann-created", "owner-1")
	require.Error(t, err)
}

func TestAnnouncementServiceClientListFiltersSortsAndLimits(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	expiredAt := now.Add(-time.Hour)
	futureAt := now.Add(time.Hour)
	publishedOld := now.Add(-3 * time.Hour)
	publishedNew := now.Add(-time.Hour)

	items := []models.Announcement{
		{AnnouncementID: "client-low", UserID: "owner", AppID: "app-1", Title: "Low", Status: models.AnnouncementStatusPublished, Priority: 1, PublishedAt: &publishedNew, ExpiresAt: &futureAt},
		{AnnouncementID: "client-high-old", UserID: "owner", AppID: "app-1", Title: "High Old", Status: models.AnnouncementStatusPublished, Priority: 9, PublishedAt: &publishedOld},
		{AnnouncementID: "client-high-new", UserID: "owner", AppID: "app-1", Title: "High New", Status: models.AnnouncementStatusPublished, Priority: 9, PublishedAt: &publishedNew},
		{AnnouncementID: "client-pinned", UserID: "owner", AppID: "app-1", Title: "Pinned", Status: models.AnnouncementStatusPublished, Pinned: true, Priority: 0, PublishedAt: &publishedOld},
		{AnnouncementID: "client-expired", UserID: "owner", AppID: "app-1", Title: "Expired", Status: models.AnnouncementStatusPublished, Priority: 10, PublishedAt: &publishedNew, ExpiresAt: &expiredAt},
		{AnnouncementID: "client-draft", UserID: "owner", AppID: "app-1", Title: "Draft", Status: models.AnnouncementStatusDraft, Priority: 10, PublishedAt: &publishedNew},
		{AnnouncementID: "client-other-app", UserID: "owner", AppID: "app-2", Title: "Other", Status: models.AnnouncementStatusPublished, Priority: 10, PublishedAt: &publishedNew},
	}
	for _, item := range items {
		require.NoError(t, db.Create(&item).Error)
	}
	for i := 0; i < 25; i++ {
		require.NoError(t, db.Create(&models.Announcement{
			AnnouncementID: "client-limit-" + string(rune('a'+i)),
			UserID:         "owner",
			AppID:          "app-limit",
			Title:          "Limit",
			Status:         models.AnnouncementStatusPublished,
			PublishedAt:    &publishedNew,
		}).Error)
	}

	result, err := service.ListClientAnnouncements("app-1", now)
	require.NoError(t, err)
	require.Len(t, result, 4)
	require.Equal(t, "client-pinned", result[0].AnnouncementID)
	require.Equal(t, "client-high-new", result[1].AnnouncementID)
	require.Equal(t, "client-high-old", result[2].AnnouncementID)
	require.Equal(t, "client-low", result[3].AnnouncementID)

	limited, err := service.ListClientAnnouncements("app-limit", now)
	require.NoError(t, err)
	require.Len(t, limited, 20)
}

func TestAnnouncementServiceMarkReceiptIdempotentAndCountsViews(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.Announcement{
		AnnouncementID: "ann-receipt",
		UserID:         "owner",
		AppID:          "app-1",
		Title:          "Receipt",
		Status:         models.AnnouncementStatusPublished,
		PublishedAt:    &now,
	}).Error)

	result, err := service.MarkClientAnnouncementReceipt("app-1", "user-1", "ann-receipt", false, now)
	require.NoError(t, err)
	require.True(t, result.Read)
	require.False(t, result.Confirmed)

	var announcement models.Announcement
	require.NoError(t, db.Where("announcement_id = ?", "ann-receipt").First(&announcement).Error)
	require.Equal(t, 1, announcement.ViewCount)

	result, err = service.MarkClientAnnouncementReceipt("app-1", "user-1", "ann-receipt", true, now.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, result.Confirmed)
	require.NoError(t, db.Where("announcement_id = ?", "ann-receipt").First(&announcement).Error)
	require.Equal(t, 1, announcement.ViewCount)

	_, err = service.MarkClientAnnouncementReceipt("app-1", "user-2", "missing", false, now)
	require.ErrorIs(t, err, ErrAnnouncementNotAvailable)
}

func TestAnnouncementServiceAppListsAndTaskStatus(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "app-ann-1", UserID: "owner", AppID: "app-1", Title: "One", Status: models.AnnouncementStatusPublished, Priority: 1, CreatedAt: now}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "app-ann-2", UserID: "owner", AppID: "app-1", Title: "Two", Status: models.AnnouncementStatusDraft, Priority: 9, CreatedAt: now.Add(time.Hour)}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "app-ann-other", UserID: "owner", AppID: "app-2", Title: "Other", Status: models.AnnouncementStatusPublished}).Error)

	announcements, err := service.ListAppAnnouncements("app-1", "all", 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), announcements.Total)
	require.Equal(t, "app-ann-2", announcements.Items[0].AnnouncementID)

	task1 := &models.AnnouncementTask{TaskID: "task-1", UserID: "owner", AppID: "app-1", Title: "Task 1", ScheduledAt: now.Add(time.Hour), Status: models.AnnouncementTaskStatusPending}
	task2 := &models.AnnouncementTask{TaskID: "task-2", UserID: "owner", AppID: "app-1", Title: "Task 2", ScheduledAt: now, Status: models.AnnouncementTaskStatusFailed, FailReason: "old", Progress: 50}
	taskOther := &models.AnnouncementTask{TaskID: "task-other", UserID: "owner", AppID: "app-2", Title: "Other", ScheduledAt: now, Status: models.AnnouncementTaskStatusPending}
	require.NoError(t, service.CreateAnnouncementTask(task1))
	require.NoError(t, service.CreateAnnouncementTask(task2))
	require.NoError(t, service.CreateAnnouncementTask(taskOther))

	tasks, err := service.ListAppAnnouncementTasks("app-1", "all")
	require.NoError(t, err)
	require.Len(t, tasks, 2)
	require.Equal(t, "task-2", tasks[0].TaskID)

	storedTask, err := service.GetAnnouncementTaskForUser("task-1", "owner")
	require.NoError(t, err)
	require.NoError(t, service.PauseAnnouncementTask(storedTask))
	storedTask, err = service.GetAnnouncementTaskForUser("task-1", "owner")
	require.NoError(t, err)
	require.Equal(t, models.AnnouncementTaskStatusPaused, storedTask.Status)
	require.NoError(t, service.ResumeAnnouncementTask(storedTask))

	failedTask, err := service.GetAnnouncementTaskForUser("task-2", "owner")
	require.NoError(t, err)
	require.NoError(t, service.RetryAnnouncementTask(failedTask))
	failedTask, err = service.GetAnnouncementTaskForUser("task-2", "owner")
	require.NoError(t, err)
	require.Equal(t, models.AnnouncementTaskStatusPending, failedTask.Status)
	require.Empty(t, failedTask.FailReason)
	require.Equal(t, 0, failedTask.Progress)

	require.NoError(t, service.DeleteAnnouncementTask(failedTask))
	_, err = service.GetAnnouncementTaskForUser("task-2", "owner")
	require.Error(t, err)
}

func TestAnnouncementServiceTaskTransitionsRejectStaleWrites(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	task := &models.AnnouncementTask{
		TaskID: "task-stale", UserID: "owner", AppID: "app-1",
		Status: models.AnnouncementTaskStatusCompleted,
	}
	require.NoError(t, db.Create(task).Error)

	require.ErrorIs(t, service.PauseAnnouncementTask(task), ErrAnnouncementTaskStateConflict)
	require.ErrorIs(t, service.RetryAnnouncementTask(task), ErrAnnouncementTaskStateConflict)
	require.ErrorIs(t, service.FailAnnouncementTask(task, "stale"), ErrAnnouncementTaskStateConflict)
}

func TestAnnouncementServiceReconcileTaskDoesNotReturnToPending(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	task := &models.AnnouncementTask{TaskID: "task-reconcile", UserID: "owner", AppID: "app-1", Status: models.AnnouncementTaskStatusSending}
	require.NoError(t, db.Create(task).Error)
	require.NoError(t, service.ReconcileAnnouncementTask(task, "completion failed"))

	var stored models.AnnouncementTask
	require.NoError(t, db.First(&stored, "task_id = ?", task.TaskID).Error)
	require.Equal(t, models.AnnouncementTaskStatusReconciling, stored.Status)
	require.Equal(t, "completion failed", stored.FailReason)
	require.ErrorIs(t, service.RetryAnnouncementTask(&stored), ErrAnnouncementTaskStateConflict)
}

func TestAnnouncementServiceExecuteTaskCountsTargetsAndCreatesAnnouncement(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	users := []models.LicenseUser{
		{UserID: "user-active", AppID: "app-1", Username: "active", Status: models.UserStatusActive},
		{UserID: "user-banned", AppID: "app-1", Username: "banned", Status: models.UserStatusBanned},
		{UserID: "user-vip", AppID: "app-1", Username: "vip", Status: models.UserStatusActive, VipLevel: 1},
		{UserID: "user-other", AppID: "app-2", Username: "other", Status: models.UserStatusActive},
	}
	for _, user := range users {
		require.NoError(t, db.Create(&user).Error)
	}
	require.NoError(t, db.Model(&models.LicenseUser{}).Where("user_id = ?", "user-vip").Update("is_vip", true).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-online", AppID: "app-1", UserID: "user-active", SessionToken: "token-online", Status: models.SessionStatusOnline}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-offline", AppID: "app-1", UserID: "user-vip", SessionToken: "token-offline", Status: models.SessionStatusOffline}).Error)

	allTask := &models.AnnouncementTask{TaskID: "task-all", UserID: "owner", AppID: "app-1", Title: "All", Content: "All Content", Type: models.AnnouncementTypePopup, Target: "all"}
	count, err := service.ExecuteAnnouncementTask(allTask, now)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	onlineTask := &models.AnnouncementTask{TaskID: "task-online", UserID: "owner", AppID: "app-1", Title: "Online", Type: models.AnnouncementTypeBanner, Target: "online"}
	count, err = service.ExecuteAnnouncementTask(onlineTask, now)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)

	vipTask := &models.AnnouncementTask{TaskID: "task-vip", UserID: "owner", AppID: "app-1", Title: "VIP", Type: models.AnnouncementTypePopup, Target: "vip"}
	count, err = service.ExecuteAnnouncementTask(vipTask, now)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)

	var announcements []models.Announcement
	require.NoError(t, db.Where("app_id = ? AND status = ?", "app-1", models.AnnouncementStatusPublished).Find(&announcements).Error)
	require.Len(t, announcements, 3)
	byTitle := make(map[string]models.Announcement, len(announcements))
	for _, announcement := range announcements {
		byTitle[announcement.Title] = announcement
	}
	require.Equal(t, "all", byTitle[allTask.Title].TargetUsers)
	require.Empty(t, byTitle[allTask.Title].TargetVersion)
	require.Equal(t, "online", byTitle[onlineTask.Title].TargetUsers)
	require.Empty(t, byTitle[onlineTask.Title].TargetVersion)
	require.Equal(t, "vip", byTitle[vipTask.Title].TargetUsers)
	require.Empty(t, byTitle[vipTask.Title].TargetVersion)
}

func TestAnnouncementServiceExecuteTaskPreservesCategory(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	task := &models.AnnouncementTask{
		TaskID:   "task-category",
		UserID:   "owner",
		AppID:    "app-1",
		Title:    "System notice",
		Content:  "Maintenance",
		Category: "system",
		Target:   "all",
		Type:     models.AnnouncementTypePopup,
	}

	_, err := service.ExecuteAnnouncementTask(task, time.Now())
	require.NoError(t, err)

	var announcement models.Announcement
	require.NoError(t, db.Where("title = ?", task.Title).First(&announcement).Error)
	require.Equal(t, "system", announcement.Category)
}

func TestAnnouncementServiceExecuteTaskRejectsUnknownOrIncompleteTarget(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	_, err := service.ExecuteAnnouncementTask(&models.AnnouncementTask{AppID: "app-1", Target: "unknown"}, time.Now())
	require.ErrorIs(t, err, ErrAnnouncementTaskInvalidTarget)
	_, err = service.ExecuteAnnouncementTask(&models.AnnouncementTask{AppID: "app-1", Target: "version"}, time.Now())
	require.ErrorIs(t, err, ErrAnnouncementTaskInvalidTarget)
}

func TestAnnouncementServiceExecuteTaskPersistsAudienceSnapshot(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	task := &models.AnnouncementTask{
		TaskID:        "task-audience-snapshot",
		UserID:        "owner",
		AppID:         "app-1",
		Title:         "Version notice",
		Content:       "Update required",
		Target:        "all",
		TargetVersion: "2.4.1",
		Type:          models.AnnouncementTypeBanner,
	}

	_, err := service.ExecuteAnnouncementTask(task, time.Now())
	require.NoError(t, err)

	var announcement models.Announcement
	require.NoError(t, db.Where("title = ?", task.Title).First(&announcement).Error)
	require.Equal(t, task.Target, announcement.TargetUsers)
	require.Equal(t, task.TargetVersion, announcement.TargetVersion)
}
