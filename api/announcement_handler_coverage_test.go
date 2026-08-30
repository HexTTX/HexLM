/******************************************************************************
 *  File: api/announcement_handler_coverage_test.go
 *  Description: Supplementary coverage tests for announcement_handler
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type announcementHandlerCoverageEnv struct {
	db  *gorm.DB
	app models.App
}

func setupAnnouncementHandlerCoverageEnv(t *testing.T) *announcementHandlerCoverageEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))
	oldDB := core.DB
	oldConfig := config.ConfigData
	oldSecret := kit.SecretKey
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		kit.SecretKey = oldSecret
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Path = t.TempDir() + "/data.db"
	core.DB = nil
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Announcement{}, &models.AnnouncementTask{}, &models.AnnouncementReceipt{}, &models.LicenseUser{}, &models.OperationLog{}))
	app := models.App{AppID: "announcement-app", UserID: "announcement-owner", Name: "Announcement App", Status: "active"}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
	core.DB = db
	return &announcementHandlerCoverageEnv{db: db, app: app}
}

func invokeAnnouncementHandler(t *testing.T, handler gin.HandlerFunc, method, path string, body any, userID string) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
		if userID != "" {
			c.Set("user_id", userID)
		}
	})
}

func invokeAnnouncementIDHandler(t *testing.T, handler gin.HandlerFunc, method, path, id string, body any, userID string) *httptest.ResponseRecorder {
	t.Helper()
	return invokeJSONHandler(t, handler, method, path, body, func(c *gin.Context, _ *http.Request) {
		c.Params = gin.Params{{Key: "id", Value: id}}
		if userID != "" {
			c.Set("user_id", userID)
		}
	})
}

func TestAnnouncementHandlersListAndReadOwnedItems(t *testing.T) {
	env := setupAnnouncementHandlerCoverageEnv(t)
	require.NoError(t, env.db.Create([]models.Announcement{
		{AnnouncementID: "announcement-published", AppID: env.app.AppID, UserID: env.app.UserID, Title: "Published", Status: models.AnnouncementStatusPublished, Type: models.AnnouncementTypeBanner, Priority: 10, Pinned: true},
		{AnnouncementID: "announcement-draft", AppID: env.app.AppID, UserID: env.app.UserID, Title: "Draft", Status: models.AnnouncementStatusDraft},
		{AnnouncementID: "announcement-other", AppID: env.app.AppID, UserID: "other-owner", Title: "Other", Status: models.AnnouncementStatusPublished},
	}).Error)

	response := invokeAnnouncementHandler(t, GetAnnouncements, http.MethodGet, "/announcements?status=published&page=0&page_size=200", nil, env.app.UserID)
	require.Equal(t, http.StatusOK, response.Code)
	var list AnnouncementListResponse
	require.NoError(t, jsonUnmarshal(response, &list))
	require.Equal(t, int64(1), list.Total)
	require.Len(t, list.Items, 1)
	require.Equal(t, "announcement-published", list.Items[0].AnnouncementID)

	response = invokeAnnouncementIDHandler(t, GetAnnouncement, http.MethodGet, "/announcements/announcement-published", "announcement-published", nil, env.app.UserID)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "Published", decodeJSONBody(t, response)["title"])

	response = invokeAnnouncementIDHandler(t, GetAnnouncement, http.MethodGet, "/announcements/missing", "missing", nil, env.app.UserID)
	require.Equal(t, http.StatusNotFound, response.Code)
}

func TestAnnouncementCreateUpdatePublishAndDelete(t *testing.T) {
	env := setupAnnouncementHandlerCoverageEnv(t)
	create := map[string]any{
		"app_id": env.app.AppID, "title": "New announcement", "content": "Content",
		"expires_at": "2026-12-31T23:30", "pinned": true,
	}
	response := invokeAnnouncementHandler(t, CreateAnnouncement, http.MethodPost, "/announcements", create, env.app.UserID)
	require.Equal(t, http.StatusOK, response.Code)
	created := decodeJSONBody(t, response)
	id := created["id"].(string)
	require.Equal(t, "popup", created["type"])
	require.Equal(t, "user", created["category"])
	require.Equal(t, "draft", created["status"])

	response = invokeAnnouncementIDHandler(t, UpdateAnnouncement, http.MethodPatch, "/announcements/"+id, id, map[string]any{"title": "Updated", "status": "published"}, env.app.UserID)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "Updated", decodeJSONBody(t, response)["title"])

	response = invokeAnnouncementIDHandler(t, PublishAnnouncement, http.MethodPost, "/announcements/"+id+"/publish", id, nil, env.app.UserID)
	require.Equal(t, http.StatusOK, response.Code)

	response = invokeAnnouncementIDHandler(t, DeleteAnnouncement, http.MethodDelete, "/announcements/"+id, id, nil, env.app.UserID)
	require.Equal(t, http.StatusOK, response.Code)
	var deleted models.Announcement
	require.NoError(t, env.db.Unscoped().First(&deleted, "announcement_id = ?", id).Error)
	require.True(t, deleted.DeletedAt.Valid)
}

func TestAnnouncementHandlersRejectInvalidInputAndOwnership(t *testing.T) {
	env := setupAnnouncementHandlerCoverageEnv(t)
	response := invokeAnnouncementHandler(t, CreateAnnouncement, http.MethodPost, "/announcements", map[string]any{"app_id": env.app.AppID}, env.app.UserID)
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeAnnouncementHandler(t, CreateAnnouncement, http.MethodPost, "/announcements", map[string]any{"app_id": "other-app", "title": "No"}, env.app.UserID)
	require.Equal(t, http.StatusForbidden, response.Code)

	require.NoError(t, env.db.Create(&models.Announcement{AnnouncementID: "announcement-owned", AppID: env.app.AppID, UserID: env.app.UserID, Title: "Owned"}).Error)
	response = invokeAnnouncementIDHandler(t, UpdateAnnouncement, http.MethodPatch, "/announcements/announcement-owned", "announcement-owned", map[string]any{}, env.app.UserID)
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeAnnouncementIDHandler(t, DeleteAnnouncement, http.MethodDelete, "/announcements/announcement-owned", "announcement-owned", nil, "other-owner")
	require.Equal(t, http.StatusNotFound, response.Code)
	response = invokeAnnouncementHandler(t, CreateAnnouncement, http.MethodPost, "/announcements", map[string]any{"app_id": env.app.AppID, "title": "Bad expiry", "expires_at": "not-a-date"}, env.app.UserID)
	require.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAnnouncementClientHandlersRequireContextAndReportAvailability(t *testing.T) {
	env := setupAnnouncementHandlerCoverageEnv(t)
	response := invokeAnnouncementHandler(t, ClientGetAnnouncements, http.MethodGet, "/client/announcements", nil, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(200), decodeJSONBody(t, response)["code"])

	response = httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPost, "/client/announcements/missing/read", nil)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	ClientMarkAnnouncementRead(c)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(200), decodeJSONBody(t, response)["code"])

	now := time.Now()
	require.NoError(t, env.db.Create(&models.Announcement{AnnouncementID: "announcement-client", AppID: env.app.AppID, UserID: env.app.UserID, Title: "Client", Status: models.AnnouncementStatusPublished, PublishedAt: &now}).Error)
	response = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodGet, "/client/announcements", nil)
	c.Set("app_db_id", env.app.AppID)
	ClientGetAnnouncements(c)
	require.Equal(t, http.StatusOK, response.Code)
}

func TestAnnouncementTaskHandlersCoverLifecycle(t *testing.T) {
	env := setupAnnouncementHandlerCoverageEnv(t)
	ownerID := env.app.UserID
	base := time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC)
	require.NoError(t, env.db.Create([]models.AnnouncementTask{
		{TaskID: "task-list-pending", AppID: env.app.AppID, UserID: ownerID, Title: "Pending", ScheduledAt: base, Status: models.AnnouncementTaskStatusPending},
		{TaskID: "task-retry-failed", AppID: env.app.AppID, UserID: ownerID, Title: "Failed", ScheduledAt: base, Status: models.AnnouncementTaskStatusFailed},
	}).Error)

	response := invokeAnnouncementIDHandler(t, GetAppAnnouncementTasks, http.MethodGet,
		"/apps/announcement-app/announcement-tasks", env.app.AppID, nil, ownerID)
	require.Equal(t, http.StatusOK, response.Code)
	require.Len(t, decodeJSONBody(t, response)["items"], 2)

	response = invokeAnnouncementHandler(t, CreateAnnouncementTask, http.MethodPost, "/announcements/tasks", map[string]any{
		"app_id": env.app.AppID, "title": "Scheduled", "content": "Body", "scheduled_at": "2026-08-27T13:00",
	}, ownerID)
	require.Equal(t, http.StatusOK, response.Code)
	createdID := decodeJSONBody(t, response)["id"].(string)

	response = invokeJSONHandler(t, UpdateAnnouncementTaskStatus, http.MethodPut,
		"/announcements/tasks/"+createdID+"/pause", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", ownerID)
			c.Params = gin.Params{{Key: "id", Value: createdID}, {Key: "action", Value: "pause"}}
		})
	require.Equal(t, http.StatusOK, response.Code)
	response = invokeJSONHandler(t, UpdateAnnouncementTaskStatus, http.MethodPut,
		"/announcements/tasks/"+createdID+"/resume", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", ownerID)
			c.Params = gin.Params{{Key: "id", Value: createdID}, {Key: "action", Value: "resume"}}
		})
	require.Equal(t, http.StatusOK, response.Code)

	response = invokeAnnouncementIDHandler(t, RetryAnnouncementTask, http.MethodPost,
		"/announcements/tasks/task-retry-failed/retry", "task-retry-failed", nil, ownerID)
	require.Equal(t, http.StatusOK, response.Code)
	response = invokeAnnouncementIDHandler(t, DeleteAnnouncementTask, http.MethodDelete,
		"/announcements/tasks/"+createdID, createdID, nil, ownerID)
	require.Equal(t, http.StatusOK, response.Code)

	response = invokeAnnouncementHandler(t, CreateAnnouncementTask, http.MethodPost, "/announcements/tasks", map[string]any{
		"app_id": env.app.AppID, "title": "Legacy format", "scheduled_at": "2026-08-27 14:00:00",
	}, ownerID)
	require.Equal(t, http.StatusOK, response.Code)
}

func TestAnnouncementTaskHandlersRejectInvalidTransitions(t *testing.T) {
	env := setupAnnouncementHandlerCoverageEnv(t)
	ownerID := env.app.UserID
	require.NoError(t, env.db.Create(&models.AnnouncementTask{
		TaskID: "task-completed-transition", AppID: env.app.AppID, UserID: ownerID, Title: "Complete",
		ScheduledAt: time.Now(), Status: models.AnnouncementTaskStatusCompleted,
	}).Error)
	response := invokeAnnouncementIDHandler(t, RetryAnnouncementTask, http.MethodPost,
		"/announcements/tasks/task-completed-transition/retry", "task-completed-transition", nil, ownerID)
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeJSONHandler(t, UpdateAnnouncementTaskStatus, http.MethodPut,
		"/announcements/tasks/task-completed-transition/pause", nil, func(c *gin.Context, _ *http.Request) {
			c.Set("user_id", ownerID)
			c.Params = gin.Params{{Key: "id", Value: "task-completed-transition"}, {Key: "action", Value: "pause"}}
		})
	require.Equal(t, http.StatusBadRequest, response.Code)
	response = invokeAnnouncementIDHandler(t, DeleteAnnouncementTask, http.MethodDelete,
		"/announcements/tasks/missing", "missing", nil, ownerID)
	require.Equal(t, http.StatusNotFound, response.Code)
}

func jsonUnmarshal(response *httptest.ResponseRecorder, target any) error {
	return json.Unmarshal(response.Body.Bytes(), target)
}
