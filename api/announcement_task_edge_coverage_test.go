/******************************************************************************
 *  File: api/announcement_task_edge_coverage_test.go
 *  Description: Supplementary coverage tests for announcement_task_edge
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

package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSendAnnouncementTaskReconcilesCompletionFailure(t *testing.T) {
	env := setupCompensationAnnouncementTestEnv(t)
	require.NoError(t, env.db.AutoMigrate(&models.Announcement{}, &models.EndUser{}, &models.EnforcementRecord{}))
	task := models.AnnouncementTask{
		TaskID: "task-reconcile-handler",
		AppID:  env.app.AppID,
		UserID: env.admin.UserID,
		Title:  "Maintenance",
		Target: "all",
		Status: models.AnnouncementTaskStatusPending,
	}
	require.NoError(t, env.db.Create(&task).Error)

	recorder := invokeHandler(t, SendAnnouncementTask, http.MethodPost, "/announcements/tasks/task-reconcile-handler/send", nil, func(c *gin.Context) {
		c.Set("user_id", env.admin.UserID)
		c.Params = gin.Params{{Key: "id", Value: task.TaskID}}
	})

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	var response map[string]string
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, "发送完成状态更新失败", response["error"])

	var stored models.AnnouncementTask
	require.NoError(t, env.db.First(&stored, "task_id = ?", task.TaskID).Error)
	require.Equal(t, models.AnnouncementTaskStatusReconciling, stored.Status)
	require.Contains(t, stored.FailReason, "sent_at")

	var announcements []models.Announcement
	require.NoError(t, env.db.Where("app_id = ?", env.app.AppID).Find(&announcements).Error)
	require.Len(t, announcements, 1)
}

func TestSendAnnouncementTaskMarksExecutionFailure(t *testing.T) {
	env := setupCompensationAnnouncementTestEnv(t)
	task := models.AnnouncementTask{
		TaskID: "task-failed-handler",
		AppID:  env.app.AppID,
		UserID: env.admin.UserID,
		Title:  "Invalid target",
		Target: "unsupported",
		Status: models.AnnouncementTaskStatusPending,
	}
	require.NoError(t, env.db.Create(&task).Error)

	recorder := invokeHandler(t, SendAnnouncementTask, http.MethodPost, "/announcements/tasks/task-failed-handler/send", nil, func(c *gin.Context) {
		c.Set("user_id", env.admin.UserID)
		c.Params = gin.Params{{Key: "id", Value: task.TaskID}}
	})

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	var response map[string]string
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, strings.Contains(response["error"], "invalid target"))

	var stored models.AnnouncementTask
	require.NoError(t, env.db.First(&stored, "task_id = ?", task.TaskID).Error)
	require.Equal(t, models.AnnouncementTaskStatusFailed, stored.Status)
	require.Equal(t, "announcement task invalid target", stored.FailReason)
}

func TestSendAnnouncementTaskRejectsNonPendingTask(t *testing.T) {
	env := setupCompensationAnnouncementTestEnv(t)
	task := models.AnnouncementTask{
		TaskID: "task-completed-handler",
		AppID:  env.app.AppID,
		UserID: env.admin.UserID,
		Title:  "Already complete",
		Target: "all",
		Status: models.AnnouncementTaskStatusCompleted,
	}
	require.NoError(t, env.db.Create(&task).Error)

	recorder := invokeHandler(t, SendAnnouncementTask, http.MethodPost, "/announcements/tasks/task-completed-handler/send", nil, func(c *gin.Context) {
		c.Set("user_id", env.admin.UserID)
		c.Params = gin.Params{{Key: "id", Value: task.TaskID}}
	})

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	var response map[string]string
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, "只能发送等待中或已暂停的任务", response["error"])
}
