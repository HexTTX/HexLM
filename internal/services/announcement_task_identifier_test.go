/******************************************************************************
 *  File: internal/services/announcement_task_identifier_test.go
 *  Description: Unit tests for announcement_task_identifier
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-25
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

func TestAnnouncementServiceCreatesAddressableTaskID(t *testing.T) {
	db := setupAnnouncementServiceTestDB(t)
	service := NewAnnouncementService(db)
	task := &models.AnnouncementTask{
		UserID:      "owner",
		AppID:       "app-1",
		Title:       "Scheduled notice",
		ScheduledAt: time.Now(),
		Status:      models.AnnouncementTaskStatusPending,
	}

	require.NoError(t, service.CreateAnnouncementTask(task))
	require.NotEmpty(t, task.TaskID)

	stored, err := service.GetAnnouncementTaskForUser(task.TaskID, task.UserID)
	require.NoError(t, err)
	require.Equal(t, task.TaskID, stored.TaskID)

	require.NoError(t, db.Model(&models.AnnouncementTask{}).
		Where("task_id = ?", task.TaskID).
		Update("status", models.AnnouncementTaskStatusFailed).Error)
	require.NoError(t, service.RetryAnnouncementTask(task))
	retried, err := service.GetAnnouncementTaskForUser(task.TaskID, task.UserID)
	require.NoError(t, err)
	require.Equal(t, task.TaskID, retried.TaskID)
	require.Equal(t, models.AnnouncementTaskStatusPending, retried.Status)

	duplicate := &models.AnnouncementTask{
		TaskID:      task.TaskID,
		UserID:      task.UserID,
		AppID:       task.AppID,
		Title:       "Duplicate task",
		ScheduledAt: time.Now(),
		Status:      models.AnnouncementTaskStatusPending,
	}
	require.Error(t, service.CreateAnnouncementTask(duplicate))
	var taskCount int64
	require.NoError(t, db.Model(&models.AnnouncementTask{}).Count(&taskCount).Error)
	require.Equal(t, int64(1), taskCount)
}
