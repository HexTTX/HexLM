/******************************************************************************
 *  File: api/compensation_announcement_test.go
 *  Description: Unit tests for compensation_announcement module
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

package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type compensationAnnouncementTestEnv struct {
	db       *gorm.DB
	admin    models.User
	app      models.App
	user     models.LicenseUser
	otherApp models.App
}

func setupCompensationAnnouncementTestEnv(t *testing.T) *compensationAnnouncementTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldConfig := config.ConfigData
	oldSecret := kit.SecretKey
	oldInstalled := core.IsRuntimeInstalled()

	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
		kit.SecretKey = oldSecret
		core.SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	config.ConfigData.JWT.Version = 1
	kit.SecretKey = []byte(config.ConfigData.JWT.Secret)
	core.SetRuntimeInstalled(true)
	require.NoError(t, kit.InitLogger("", "error", false))

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.User{},
		&models.App{},
		&models.LicenseUser{},
		&models.Agent{},
		&models.BalanceLog{},
		&models.CompensationRecord{},
		&models.UnbindLog{},
		&models.AnnouncementTask{},
	))
	core.DB = db

	admin := models.User{
		UserID:   "admin-001",
		Username: "admin",
		Role:     models.UserRoleAdmin,
	}
	require.NoError(t, db.Create(&admin).Error)

	app := models.App{
		AppID:          "app-001",
		UserID:         admin.UserID,
		Name:           "Test App",
		Status:         "active",
		EncryptionMode: "plain",
	}
	require.NoError(t, db.Create(&app).Error)

	otherApp := models.App{
		AppID:          "app-002",
		UserID:         admin.UserID,
		Name:           "Test App 2",
		Status:         "active",
		EncryptionMode: "plain",
	}
	require.NoError(t, db.Create(&otherApp).Error)

	user := models.LicenseUser{
		UserID:        "license-user-001",
		AppID:         app.AppID,
		Username:      "alice",
		Status:        models.UserStatusActive,
		BalanceTime:   10,
		BalancePoints: 5,
		DeviceID:      "DEVICE-001",
	}
	require.NoError(t, db.Create(&user).Error)

	return &compensationAnnouncementTestEnv{
		db:       db,
		admin:    admin,
		app:      app,
		user:     user,
		otherApp: otherApp,
	}
}

func invokeHandler(t *testing.T, handler gin.HandlerFunc, method, path string, body any, setup func(*gin.Context)) *httptest.ResponseRecorder {
	t.Helper()

	var reqBody []byte
	var err error
	if body != nil {
		reqBody, err = json.Marshal(body)
		require.NoError(t, err)
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = req
	if setup != nil {
		setup(c)
	}

	handler(c)
	return recorder
}

func TestUpdateAnnouncementTaskStatusUsesTaskID(t *testing.T) {
	env := setupCompensationAnnouncementTestEnv(t)

	task := models.AnnouncementTask{
		TaskID:      "task-001",
		AppID:       env.app.AppID,
		Title:       "公告任务",
		Content:     "内容",
		ScheduledAt: env.user.CreatedAt,
		Status:      models.AnnouncementTaskStatusPending,
		UserID:      env.admin.UserID,
	}
	require.NoError(t, env.db.Create(&task).Error)

	recorder := invokeHandler(t, UpdateAnnouncementTaskStatus, http.MethodPut, "/announcements/tasks/task-001/pause", nil, func(c *gin.Context) {
		c.Set("user_id", env.admin.UserID)
		c.Params = gin.Params{
			{Key: "id", Value: task.TaskID},
			{Key: "action", Value: "pause"},
		}
	})

	require.Equal(t, http.StatusOK, recorder.Code)

	var updated models.AnnouncementTask
	require.NoError(t, env.db.Where("task_id = ?", task.TaskID).First(&updated).Error)
	assert.Equal(t, models.AnnouncementTaskStatusPaused, updated.Status)
}

func TestGetAgentLedgerReturnsOnlyAgentMoneyLogs(t *testing.T) {
	env := setupCompensationAnnouncementTestEnv(t)
	agent := models.Agent{AgentID: "agent-ledger-1", UserID: env.admin.UserID, Name: "Alpha Agent", Username: "alpha_agent"}
	require.NoError(t, env.db.Create(&agent).Error)
	require.NoError(t, env.db.Create(&[]models.BalanceLog{
		{LogID: "ledger-agent-recharge", UserID: env.admin.UserID, AppID: "", LicenseUserID: agent.AgentID, Username: agent.Name, Type: models.BalanceLogTypeRecharge, MoneyChange: 100, BeforeMoney: 10, AfterMoney: 110, Remark: "top up"},
		{LogID: "ledger-agent-consume", UserID: env.admin.UserID, AppID: env.app.AppID, LicenseUserID: agent.AgentID, Username: agent.Name, Type: models.BalanceLogTypeConsume, MoneyChange: -30, BeforeMoney: 110, AfterMoney: 80, RelatedID: "SUP-001"},
		{LogID: "ledger-license-user", UserID: env.admin.UserID, AppID: env.app.AppID, LicenseUserID: env.user.UserID, Username: env.user.Username, Type: models.BalanceLogTypeRecharge, TimeChange: 60, PointsChange: 10},
	}).Error)

	recorder := invokeHandler(t, GetAgentLedger, http.MethodGet, "/agents/ledger?keyword=SUP-001&type=consume", nil, func(c *gin.Context) {
		c.Set("user_id", env.admin.UserID)
	})

	require.Equal(t, http.StatusOK, recorder.Code)
	var payload AgentLedgerListResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	require.Equal(t, int64(1), payload.Total)
	require.Len(t, payload.Items, 1)
	assert.Equal(t, "ledger-agent-consume", payload.Items[0].LogID)
	assert.Equal(t, -30.0, payload.Items[0].MoneyChange)
}

func TestApproveUnbindLogClearsDeviceByUserIDAndAppID(t *testing.T) {
	env := setupCompensationAnnouncementTestEnv(t)

	unbind := models.UnbindLog{
		UnbindLogID:   "unbind-001",
		AppID:         env.app.AppID,
		LicenseUserID: env.user.UserID,
		Username:      env.user.Username,
		Status:        models.UnbindLogStatusPending,
		UserID:        env.admin.UserID,
	}
	require.NoError(t, env.db.Create(&unbind).Error)

	recorder := invokeHandler(t, ApproveUnbindLog, http.MethodPut, "/logs/unbind/unbind-001/approve", nil, func(c *gin.Context) {
		c.Set("user_id", env.admin.UserID)
		c.Params = gin.Params{{Key: "id", Value: unbind.UnbindLogID}}
	})

	require.Equal(t, http.StatusOK, recorder.Code)

	var updatedUser models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", env.user.UserID).First(&updatedUser).Error)
	assert.Equal(t, "", updatedUser.DeviceID)
}
